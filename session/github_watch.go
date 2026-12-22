package session

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// GitHubWatch is one repository's subscription: Issues and Prs are "all" (every
// new one), "mine" (assigned to the user or mentioning them) or "" (off); Reviews
// tells a review requested from the user. Own tells the user's own issues and pull
// requests too, as anyone else's; otherwise what they opened is not told.
type GitHubWatch struct {
	Issues  string `json:"issues,omitempty"`
	Prs     string `json:"prs,omitempty"`
	Reviews bool   `json:"reviews,omitempty"`
	Own     bool   `json:"own,omitempty"`
}

// githubWatchesFile is what github_watch.json holds.
type githubWatchesFile struct {
	Repos map[string]GitHubWatch `json:"repos"`
}

// GitHubWatchesPath is where the subscriptions are kept: one file for the app, not
// one per project, as a repository is told about whichever project is open.
func (s *Storage) GitHubWatchesPath() string {
	return filepath.Join(s.configDir, "github_watch.json")
}

// GitHubWatchStatePath is where the GitHub watcher keeps what it has already told:
// the newest issue and pull request number seen per repository. Shared by every
// project, as a repository is.
func (s *Storage) GitHubWatchStatePath() string {
	return filepath.Join(s.configDir, "github_watch_state.json")
}

// GitHubWatches is what the user is told about, by repository, read fresh.
func (s *Storage) GitHubWatches() (map[string]GitHubWatch, error) {
	var watches map[string]GitHubWatch
	err := s.withGitHubWatchesLock(func() (err error) {
		watches, err = s.loadGitHubWatchesLocked()
		return err
	})
	return watches, err
}

// UpdateGitHubWatches changes the subscriptions and keeps them, whole, in one write.
func (s *Storage) UpdateGitHubWatches(update func(map[string]GitHubWatch)) error {
	return s.withGitHubWatchesLock(func() error {
		watches, err := s.loadGitHubWatchesLocked()
		if err != nil {
			return err
		}
		update(watches)
		return s.saveGitHubWatchesLocked(watches)
	})
}

// withGitHubWatchesLock holds the subscriptions in this process and against the
// app's other windows, each its own process: read, change and write is one step.
func (s *Storage) withGitHubWatchesLock(action func() error) error {
	s.githubWatchMu.Lock()
	defer s.githubWatchMu.Unlock()
	return withCrossProcessFileLock(s.GitHubWatchesPath()+".lock", action)
}

// loadGitHubWatchesLocked reads the file. Before there is one, the subscriptions an
// earlier build kept in the active project's settings are moved into it, once.
func (s *Storage) loadGitHubWatchesLocked() (map[string]GitHubWatch, error) {
	data, err := readFileAtMost(s.GitHubWatchesPath(), maxCanonicalStorageBytes)
	if os.IsNotExist(err) {
		return s.migrateGitHubWatchesLocked()
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read GitHub subscriptions: %w", err)
	}
	var file githubWatchesFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("failed to parse GitHub subscriptions: %w", err)
	}
	if file.Repos == nil {
		file.Repos = map[string]GitHubWatch{}
	}
	return file.Repos, nil
}

// migrateGitHubWatchesLocked takes the old per-project "github_watch" of the active
// project and writes the app's file, empty if there was none, so it happens once.
func (s *Storage) migrateGitHubWatchesLocked() (map[string]GitHubWatch, error) {
	var old struct {
		Settings *struct {
			GitHubWatch map[string]GitHubWatch `json:"github_watch"`
		} `json:"settings"`
	}
	s.mu.Lock()
	data, err := readFileAtMost(s.configPath, maxCanonicalStorageBytes)
	s.mu.Unlock()
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}
	if err == nil {
		// A project file that does not parse is not this migration's to judge.
		_ = json.Unmarshal(data, &old)
	}
	watches := map[string]GitHubWatch{}
	if old.Settings != nil {
		for repo, watch := range old.Settings.GitHubWatch {
			watches[repo] = watch
		}
	}
	if err := s.saveGitHubWatchesLocked(watches); err != nil {
		return nil, err
	}
	return watches, nil
}

func (s *Storage) saveGitHubWatchesLocked(watches map[string]GitHubWatch) error {
	if watches == nil {
		watches = map[string]GitHubWatch{}
	}
	data, err := json.MarshalIndent(githubWatchesFile{Repos: watches}, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFileAtomic(s.GitHubWatchesPath(), data, 0o600); err != nil {
		return fmt.Errorf("failed to save GitHub subscriptions: %w", err)
	}
	return nil
}

// GitHubNotificationsPath is where what the GitHub watcher told is listed.
func (s *Storage) GitHubNotificationsPath() string {
	return filepath.Join(s.configDir, "github_notifications.json")
}
