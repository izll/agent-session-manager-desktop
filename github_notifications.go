package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"github.com/izll/agent-session-manager-desktop/session"
)

// The list of what the GitHub watcher told (github_watch.go), kept so a toast closed
// or missed is still there: the header's bell. App-wide, like the subscriptions, and
// on disk, so it outlives a restart and holds what came while no window was looking.
// Every window of the app is its own process and may record or mark at once: each
// change is read, changed and written under the file's lock.

// GitHubNotice is one item told, as listed: the github:new-item event's item, when it
// came, and whether the user has seen it. ID is the event's too, so the toast and the
// list agree on which is which.
type GitHubNotice struct {
	ID          string `json:"id"`
	Repo        string `json:"repo"`
	Kind        string `json:"kind"`
	Number      int    `json:"number"`
	Title       string `json:"title"`
	URL         string `json:"url"`
	More        int    `json:"more"`
	MoreAtLeast bool   `json:"moreAtLeast"`
	At          string `json:"at"`
	Read        bool   `json:"read"`
}

// githubNoticesKept is how many are kept, the newest.
const githubNoticesKept = 100

// githubNoticesChanged is the event after any change of the list.
const githubNoticesChanged = "github:notices-changed"

// githubNoticesFile is what github_notifications.json holds: newest first.
type githubNoticesFile struct {
	Notices []GitHubNotice `json:"notices"`
}

// githubNotices is the list on disk.
type githubNotices struct {
	path string
}

// githubNoticesMu holds the list within this process; the file's lock holds it
// against the app's other windows.
var githubNoticesMu sync.Mutex

func (a *App) gitHubNotices() *githubNotices {
	return &githubNotices{path: a.storage.GitHubNotificationsPath()}
}

// ListGitHubNotifications is what was told, newest first.
func (a *App) ListGitHubNotifications() ([]GitHubNotice, error) {
	return a.gitHubNotices().list()
}

// MarkGitHubNotificationRead marks one as seen. One no longer kept is nothing to mark.
func (a *App) MarkGitHubNotificationRead(id string) error {
	changed, err := a.gitHubNotices().markRead(id)
	if changed {
		emitEvent(a.ctx, githubNoticesChanged)
	}
	return err
}

// MarkAllGitHubNotificationsRead marks every one as seen.
func (a *App) MarkAllGitHubNotificationsRead() error {
	changed, err := a.gitHubNotices().markAllRead()
	if changed {
		emitEvent(a.ctx, githubNoticesChanged)
	}
	return err
}

// record lists one item told, newest first, the oldest beyond the kept ones dropped.
func (n *githubNotices) record(item GitHubNewItem, at time.Time) (GitHubNotice, error) {
	id, err := newGitHubNoticeID()
	if err != nil {
		return GitHubNotice{}, err
	}
	notice := GitHubNotice{ID: id, Repo: item.Repo, Kind: item.Kind, Number: item.Number, Title: item.Title,
		URL: item.URL, More: item.More, MoreAtLeast: item.MoreAtLeast, At: at.UTC().Format(time.RFC3339)}
	err = n.update(func(notices []GitHubNotice) ([]GitHubNotice, bool) {
		notices = append([]GitHubNotice{notice}, notices...)
		return notices[:min(len(notices), githubNoticesKept)], true
	})
	if err != nil {
		return GitHubNotice{}, err
	}
	return notice, nil
}

// list is the notices, newest first; never nil.
func (n *githubNotices) list() ([]GitHubNotice, error) {
	var notices []GitHubNotice
	err := n.locked(func() error {
		var err error
		notices, err = n.load()
		return err
	})
	if notices == nil {
		notices = []GitHubNotice{}
	}
	return notices, err
}

// markRead marks the notice with id read, and says whether that changed anything.
func (n *githubNotices) markRead(id string) (bool, error) {
	changed := false
	err := n.update(func(notices []GitHubNotice) ([]GitHubNotice, bool) {
		for i := range notices {
			if notices[i].ID == id && !notices[i].Read {
				notices[i].Read, changed = true, true
			}
		}
		return notices, changed
	})
	return changed, err
}

// markAllRead marks every notice read, and says whether that changed anything.
func (n *githubNotices) markAllRead() (bool, error) {
	changed := false
	err := n.update(func(notices []GitHubNotice) ([]GitHubNotice, bool) {
		for i := range notices {
			if !notices[i].Read {
				notices[i].Read, changed = true, true
			}
		}
		return notices, changed
	})
	return changed, err
}

// update reads the list, changes it and, if change says it did, writes it back,
// all under the lock: another window's change in between is not lost.
func (n *githubNotices) update(change func([]GitHubNotice) ([]GitHubNotice, bool)) error {
	return n.locked(func() error {
		notices, err := n.load()
		if err != nil {
			return err
		}
		notices, write := change(notices)
		if !write {
			return nil
		}
		data, err := json.MarshalIndent(githubNoticesFile{Notices: notices}, "", "  ")
		if err != nil {
			return err
		}
		if err := session.WriteFileAtomic(n.path, data, 0o600); err != nil {
			return fmt.Errorf("failed to save GitHub notifications: %w", err)
		}
		return nil
	})
}

func (n *githubNotices) locked(action func() error) error {
	githubNoticesMu.Lock()
	defer githubNoticesMu.Unlock()
	return session.WithCrossProcessFileLock(n.path+".lock", action)
}

// load reads the list. A missing file is an empty list; so is a broken one, said in
// the log: a list that cannot be read must not stop the next item being recorded.
func (n *githubNotices) load() ([]GitHubNotice, error) {
	data, err := os.ReadFile(n.path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read GitHub notifications: %w", err)
	}
	var file githubNoticesFile
	if err := json.Unmarshal(data, &file); err != nil {
		log.Printf("[github-watch] the notification list could not be read, starting it again: %v", err)
		return nil, nil
	}
	return file.Notices, nil
}

// newGitHubNoticeID is a random id: a time is not unique on every platform.
func newGitHubNoticeID() (string, error) {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}
