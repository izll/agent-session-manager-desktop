package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/izll/agent-session-manager-desktop/core/ideapi"
	"github.com/izll/agent-session-manager-desktop/session"
)

// What the IDE shows of a tab beside its terminal: the code it changed, its notes, and
// the usage rings.

// Changes are what is not committed yet where the tab's diff looks, as the window's
// diff opens on.
func (b *ideBackend) Changes(project, id string, index int) (out ideapi.Changes, err error) {
	err = b.read(project, func() error {
		inst, err := b.diffInstance(id, index)
		if err != nil {
			return err
		}
		files, err := inst.GetFullDiffFileList()
		if err != nil {
			return err
		}
		out.Root = inst.BrowseRoot
		for _, f := range files {
			out.Files = append(out.Files, ideapi.Change{Path: f.Path, OldPath: f.OldPath, Status: f.Status,
				Added: f.Added, Removed: f.Removed, Binary: f.Binary})
		}
		return nil
	})
	return out, err
}

func (b *ideBackend) ChangeContent(project, id string, index int, path string) (out ideapi.ChangeContent, err error) {
	err = b.read(project, func() error {
		inst, err := b.diffInstance(id, index)
		if err != nil {
			return err
		}
		sides, err := inst.UncommittedSides(path)
		if errors.Is(err, session.ErrOutsideDiffRoot) {
			return ideapi.BadRequest(err.Error())
		}
		if err != nil {
			return err
		}
		out = ideapi.ChangeContent(*sides)
		return nil
	})
	return out, err
}

// diffInstance is the tab's session rooted at the top of the work tree its diff folder
// is in. Git names files from there, whichever folder below it is asked, so it is the
// one root their paths are relative to.
func (b *ideBackend) diffInstance(id string, index int) (*session.Instance, error) {
	tab, err := b.tab(id, index)
	if err != nil {
		return nil, err
	}
	if tab.remote() {
		return nil, errIDEElsewhere
	}
	folder := b.app.GetDiffFolder(id, index).Path
	top, cancel := session.GitCommandTimed("-C", folder, "rev-parse", "--show-toplevel")
	defer cancel()
	out, err := top.Output()
	root := strings.TrimRight(string(out), "\r\n")
	if err != nil || root == "" {
		return nil, ideapi.BadRequest(fmt.Sprintf("%s is not in a git repository", folder))
	}
	tab.inst.BrowseRoot = root
	return tab.inst, nil
}

// noteTab checks that index names a note: the app keeps the note of any index it has
// no record of as the main tab's.
func (b *ideBackend) noteTab(id string, index int) (*session.Instance, error) {
	if index == ideapi.SessionNotes {
		return b.app.storage.GetInstance(id)
	}
	tab, err := b.tab(id, index)
	return tab.inst, err
}

func (b *ideBackend) Notes(project, id string, index int) (out ideapi.Notes, err error) {
	err = b.read(project, func() error {
		inst, err := b.noteTab(id, index)
		if err != nil {
			return err
		}
		out = notesOf(noteSlot(inst, index).Pages())
		return nil
	})
	return out, err
}

// ideNotesChanged tells the window which note is now what. The pages come with it: read
// back later, they could be the window's own, saved over them in the meantime.
type ideNotesChanged struct {
	ProjectID string             `json:"projectId"`
	SessionID string             `json:"sessionId"`
	WindowIdx int                `json:"windowIdx"`
	Pages     []session.NotePage `json:"pages"`
}

// SetNotes stores a note if it is still the one the IDE changed. Checked, stored and
// told to the window in one admission: the window's next save of the same note then
// comes after the window has heard, and cannot undo this unseen.
func (b *ideBackend) SetNotes(project, id string, index int, notes ideapi.Notes) (out ideapi.Notes, err error) {
	pages := make([]session.NotePage, len(notes.Pages))
	for i, p := range notes.Pages {
		pages[i] = session.NotePage(p)
	}
	if len(session.NormalizeNotePages(pages)) < len(pages) {
		return out, ideapi.BadRequest("the note has too many pages")
	}
	err = b.change(project, func(pid string) error {
		done, err := b.app.beginExpectedProjectMutation(pid)
		if err != nil {
			return err
		}
		defer done()
		inst, err := b.noteTab(id, index)
		if err != nil {
			return err
		}
		slot := noteSlot(inst, index)
		if notesOf(slot.Pages()).Revision != notes.Revision {
			return ideapi.ErrChanged
		}
		slot.SetPages(pages)
		if err := b.app.storage.UpdateInstance(inst); err != nil {
			return err
		}
		// As they will be read: new pages have their IDs, titles are tidied.
		stored := nonNilNotePages(slot.Pages())
		out = notesOf(stored)
		b.emit(ideNotesChangedEvent, ideNotesChanged{ProjectID: pid, SessionID: id, WindowIdx: index, Pages: stored})
		return nil
	})
	return out, err
}

// notesOf is a note with the revision that stands for it: a hash of all that is in it.
func notesOf(pages []session.NotePage) ideapi.Notes {
	notes := ideapi.Notes{Pages: make([]ideapi.NotePage, len(pages))}
	for i, p := range pages {
		notes.Pages[i] = ideapi.NotePage(p)
	}
	// Strings in a list: this cannot fail.
	raw, _ := json.Marshal(notes.Pages)
	sum := sha256.Sum256(raw)
	notes.Revision = hex.EncodeToString(sum[:])
	return notes
}

// ideUsage keeps the rings' last answer. The app's own cache holds a good answer for a
// minute but not a failed one, and a client that polls would then ask Anthropic every
// time, waiting for the timeout each time too.
type ideUsage struct {
	mu   sync.Mutex
	at   time.Time
	last []ideapi.Usage
	// fetch replaces the app's rings in tests.
	fetch func() *UsageRings
}

// Usage is the app's usage rings, those switched on in its settings only.
func (b *ideBackend) Usage() ([]ideapi.Usage, error) {
	b.usage.mu.Lock()
	defer b.usage.mu.Unlock()
	if !b.usage.at.IsZero() && time.Since(b.usage.at) < usageCacheTTL {
		return b.usage.last, nil
	}
	fetch := b.usage.fetch
	if fetch == nil {
		fetch = b.app.GetUsageRings
	}
	b.usage.last = usageOf(fetch())
	b.usage.at = time.Now()
	return b.usage.last, nil
}

func usageOf(rings *UsageRings) []ideapi.Usage {
	var out []ideapi.Usage
	add := func(agent session.AgentType, window string, percent float64, resets string) {
		out = append(out, ideapi.Usage{Agent: string(agent), Window: window, Percent: math.Max(0, math.Min(100, percent)), ResetsAt: resets})
	}
	if c := rings.Claude; c != nil && c.Available {
		if rings.ShowFiveHour {
			add(session.AgentClaude, "5h", c.FiveHour.Utilization, sameTime(c.FiveHour.ResetsAt))
		}
		if rings.ShowSevenDay {
			add(session.AgentClaude, "7d", c.SevenDay.Utilization, sameTime(c.SevenDay.ResetsAt))
		}
	}
	if c := rings.Codex; c != nil && c.Available && c.Primary != nil {
		resets := ""
		if c.Primary.ResetsAt > 0 {
			resets = ideTime(time.Unix(c.Primary.ResetsAt, 0))
		}
		add(session.AgentCodex, windowLabel(c.Primary.WindowMinutes), c.Primary.UsedPercent, resets)
	}
	if g := rings.Gemini; g != nil && g.Available {
		add(session.AgentGemini, "1d", g.UsedPercent, sameTime(g.ResetsAt))
	}
	return out
}

// sameTime rewrites an RFC 3339 time as the API writes them.
func sameTime(value string) string {
	at, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return ""
	}
	return ideTime(at)
}

// windowLabel is a window's length in its largest whole unit. Codex reports some a
// minute short (299, 10079), hence the rounding.
func windowLabel(minutes int) string {
	const hour, day = 60, 24 * 60
	rounded := (minutes + 2) / 5 * 5
	switch {
	case rounded <= 0:
		return ""
	case rounded%day == 0:
		return fmt.Sprintf("%dd", rounded/day)
	case rounded%hour == 0:
		return fmt.Sprintf("%dh", rounded/hour)
	}
	return fmt.Sprintf("%dm", rounded)
}
