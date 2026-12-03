package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/izll/agent-session-manager-desktop/core/ideapi"
	"github.com/izll/agent-session-manager-desktop/session"
)

// The changes of a tab that works in a folder below the repository's top: named from
// the root that is answered, and read by those names.
func TestTheChangesOfATabAreReadFromTheirRoot(t *testing.T) {
	app := ideTestApp(t)
	repo := gitBranchListRepo(t)
	sub := filepath.Join(repo, "sub")
	write := func(name, text string) {
		t.Helper()
		path := filepath.Join(repo, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("sub/old.txt", "1\n2\n")
	write("sub/gone.txt", "bye\n")
	dashboardGit(t, repo, "add", ".")
	dashboardGit(t, repo, "commit", "-m", "two")
	write("sub/old.txt", "1\nzwei\n")
	write("new.txt", "new\n")
	if err := os.Remove(filepath.Join(sub, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	addIDESession(t, app, &session.Instance{ID: "s1", Name: "api", Path: sub})
	b := newRecordingIDE(app)
	got, err := b.Changes(ideP, "s1", 0)
	if err != nil {
		t.Fatal(err)
	}
	root, _ := filepath.EvalSymlinks(got.Root)
	wantRoot, _ := filepath.EvalSymlinks(repo)
	byPath := map[string]ideapi.Change{}
	for _, f := range got.Files {
		byPath[f.Path] = f
	}
	want := map[string]ideapi.Change{
		"sub/old.txt":  {Path: "sub/old.txt", Status: "modified", Added: 1, Removed: 1},
		"sub/gone.txt": {Path: "sub/gone.txt", Status: "deleted", Removed: 1},
		"new.txt":      {Path: "new.txt", Status: "added", Added: 1},
	}
	if root != wantRoot || !reflect.DeepEqual(byPath, want) {
		t.Fatalf("%+v", got)
	}
	content, err := b.ChangeContent(ideP, "s1", 0, "sub/old.txt")
	if err != nil || content != (ideapi.ChangeContent{Before: "1\n2\n", After: "1\nzwei\n", BeforeExists: true, AfterExists: true}) {
		t.Fatalf("%+v, %v", content, err)
	}
	for _, path := range []string{"../x", "/etc/passwd", "sub/../../x"} {
		if _, err := b.ChangeContent(ideP, "s1", 0, path); !refusedWith(err, http.StatusBadRequest) {
			t.Errorf("%s: %v", path, err)
		}
	}
}

// A note written from the IDE is the one the window has, told to it with its pages;
// one written to what is no longer there is refused and changes nothing.
func TestANoteIsStoredOnlyOverWhatWasRead(t *testing.T) {
	app := ideTestApp(t)
	addIDESession(t, app, &session.Instance{ID: "s1", Name: "api", Notes: "the session's", MainTabNotes: "the tab's",
		FollowedWindows: []session.FollowedWindow{{Index: 2, Notes: "the second's"}}})
	b := newRecordingIDE(app)
	for index, text := range map[int]string{ideapi.SessionNotes: "the session's", 0: "the tab's", 2: "the second's"} {
		read, err := b.Notes(ideP, "s1", index)
		if err != nil || len(read.Pages) != 1 || read.Pages[0] != (ideapi.NotePage{ID: "page-1", Text: text}) {
			t.Fatalf("%d: %+v, %v", index, read, err)
		}
		saved, err := b.SetNotes(ideP, "s1", index, ideapi.Notes{Revision: read.Revision,
			Pages: append(read.Pages, ideapi.NotePage{Title: " New  page ", Text: "more"})})
		if err != nil || len(saved.Pages) != 2 || saved.Pages[1].ID == "" || saved.Pages[1].Title != "New page" || saved.Revision == read.Revision {
			t.Fatalf("%d: %+v, %v", index, saved, err)
		}
		if again, _ := b.Notes(ideP, "s1", index); !reflect.DeepEqual(again, saved) {
			t.Fatalf("%d: read %+v, was told %+v", index, again, saved)
		}
		window, err := app.GetTabNotePages("s1", index)
		if err != nil || len(window) != 2 || window[1].Text != "more" {
			t.Fatalf("%d: the window has %+v, %v", index, window, err)
		}
		// The window types in the meantime.
		window[0].Text += "!"
		if err := app.SetTabNotePages("s1", index, window, ""); err != nil {
			t.Fatal(err)
		}
		if _, err := b.SetNotes(ideP, "s1", index, ideapi.Notes{Revision: saved.Revision, Pages: []ideapi.NotePage{}}); !errors.Is(err, ideapi.ErrChanged) {
			t.Fatalf("%d: over the window's: %v", index, err)
		}
		if now, _ := app.GetTabNotePages("s1", index); !reflect.DeepEqual(now, window) {
			t.Fatalf("%d: the refused one was stored: %+v", index, now)
		}
	}
	events := b.emitted()
	if len(events) != 6 || events[1] != ideSessionsChangedEvent || !strings.HasPrefix(events[0], ideNotesChangedEvent+" ") {
		t.Fatalf("the window was told %v", events)
	}
	var told ideNotesChanged
	if err := json.Unmarshal([]byte(strings.TrimPrefix(events[0], ideNotesChangedEvent+" ")), &told); err != nil ||
		told.SessionID != "s1" || len(told.Pages) != 2 || told.Pages[1].ID == "" {
		t.Fatalf("%+v, %v", told, err)
	}
}

// Of many writing to the same revision one wins, and an emptied note has its revision.
func TestOneOfManyWritersWins(t *testing.T) {
	app := ideTestApp(t)
	addIDESession(t, app, &session.Instance{ID: "s1", Name: "api"})
	b := newRecordingIDE(app)
	empty, err := b.Notes(ideP, "s1", 0)
	if err != nil || empty.Revision == "" || len(empty.Pages) != 0 {
		t.Fatalf("%+v, %v", empty, err)
	}
	var wg sync.WaitGroup
	results := make([]error, 8)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, results[i] = b.SetNotes(ideP, "s1", 0, ideapi.Notes{Revision: empty.Revision,
				Pages: []ideapi.NotePage{{Text: strings.Repeat("x", i+1)}}})
		}()
	}
	wg.Wait()
	won := 0
	for _, err := range results {
		if err == nil {
			won++
		} else if !errors.Is(err, ideapi.ErrChanged) {
			t.Error(err)
		}
	}
	if won != 1 {
		t.Fatalf("%d writers won", won)
	}
	now, _ := b.Notes(ideP, "s1", 0)
	if back, err := b.SetNotes(ideP, "s1", 0, ideapi.Notes{Revision: now.Revision, Pages: []ideapi.NotePage{}}); err != nil || back.Revision != empty.Revision {
		t.Fatalf("emptied: %+v, %v", back, err)
	}
	many := ideapi.Notes{Revision: empty.Revision, Pages: make([]ideapi.NotePage, 5000)}
	if _, err := b.SetNotes(ideP, "s1", 0, many); !refusedWith(err, http.StatusBadRequest) {
		t.Fatalf("more pages than are kept: %v", err)
	}
}

// The rings that are on and have a figure, in the API's own terms.
func TestTheUsageIsTheAppsRings(t *testing.T) {
	rings := &UsageRings{ShowFiveHour: true, ShowSevenDay: true,
		Claude: &ClaudeUsageInfo{Available: true, FiveHour: ClaudeUsageWindow{12.5, "2026-12-03T15:00:00.123456+01:00"}, SevenDay: ClaudeUsageWindow{Utilization: 140}},
		Codex:  &CodexUsageInfo{Available: true, Primary: &CodexUsageWindow{UsedPercent: 40, WindowMinutes: 10079, ResetsAt: 1796310000}},
		Gemini: &GeminiUsageInfo{Error: "gemini is not configured"}}
	want := []ideapi.Usage{
		{Agent: "claude", Window: "5h", Percent: 12.5, ResetsAt: "2026-12-03T14:00:00Z"},
		{Agent: "claude", Window: "7d", Percent: 100},
		{Agent: "codex", Window: "7d", Percent: 40, ResetsAt: "2026-12-03T15:00:00Z"},
	}
	if got := usageOf(rings); !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
	rings.ShowSevenDay = false
	if got := usageOf(rings); len(got) != 2 {
		t.Fatalf("a ring that is off: %+v", got)
	}
	for minutes, label := range map[int]string{0: "", 299: "5h", 300: "5h", 1440: "1d", 10080: "7d", 90: "90m"} {
		if got := windowLabel(minutes); got != label {
			t.Errorf("%d minutes: %q", minutes, got)
		}
	}
}

// A client that polls does not make the app ask each time, an empty answer included.
func TestTheUsageIsNotFetchedForEveryRequest(t *testing.T) {
	b := newRecordingIDE(ideTestApp(t))
	fetched := 0
	b.usage.fetch = func() *UsageRings { fetched++; return &UsageRings{} }
	for range 3 {
		if got, err := b.Usage(); err != nil || len(got) != 0 {
			t.Fatalf("%v, %v", got, err)
		}
	}
	if fetched != 1 {
		t.Fatalf("fetched %d times", fetched)
	}
	// With no ring switched on the app itself asks nobody.
	b.usage = ideUsage{}
	if got, err := b.Usage(); err != nil || len(got) != 0 {
		t.Fatalf("%v, %v", got, err)
	}
}
