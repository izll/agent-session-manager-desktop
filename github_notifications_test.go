package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/izll/agent-session-manager-desktop/core/projectgate"
)

func TestToldItemsAreRecorded(t *testing.T) {
	gh := newFakeGitHub(t)
	gh.addIssue("o/r", ghIssue(1, "someone", "old"))
	storage := guardedTestStorage(t)
	app := &App{storage: storage, projectGate: projectgate.Gate{Locked: true}}
	w, rec := testWatcher(t, storage.GitHubWatchStatePath())
	w.notices = app.gitHubNotices()
	settings := watching("o/r", GitHubWatch{Issues: "all"})
	w.check(context.Background(), settings)
	if notices, err := app.ListGitHubNotifications(); err != nil || len(notices) != 0 {
		t.Fatalf("the silent first look recorded %+v (%v)", notices, err)
	}

	gh.addIssue("o/r", ghIssue(2, "someone", "It breaks"))
	gh.addIssue("o/r", ghIssue(3, "someone", "It breaks again"))
	before := time.Now().Add(-time.Second)
	w.check(context.Background(), settings)

	notices, err := app.ListGitHubNotifications()
	if err != nil {
		t.Fatal(err)
	}
	if len(notices) != 2 || notices[0].Number != 3 || notices[1].Number != 2 {
		t.Fatalf("recorded %+v, want 3 then 2, newest first", notices)
	}
	told := rec.told()
	if len(told) != 2 {
		t.Fatalf("told %+v", told)
	}
	// The toast and the list name one notice by one id.
	if told[0].ID == "" || told[0].ID != notices[1].ID || told[1].ID != notices[0].ID || notices[0].ID == notices[1].ID {
		t.Fatalf("ids differ: told %+v, recorded %+v", told, notices)
	}
	n := notices[1]
	if n.Repo != "o/r" || n.Kind != "issue" || n.Title != "It breaks" || n.URL != "https://github.com/o/r/issues/2" || n.Read {
		t.Fatalf("recorded %+v", n)
	}
	at, err := time.Parse(time.RFC3339, n.At)
	if err != nil || at.Before(before) || at.After(time.Now().Add(time.Second)) {
		t.Fatalf("recorded at %q (%v)", n.At, err)
	}
	if got := rec.changes(); got < 1 {
		t.Fatalf("notices-changed was not told after recording")
	}
	// The file is the user's alone.
	if info, err := os.Stat(storage.GitHubNotificationsPath()); err != nil {
		t.Fatal(err)
	} else if info.Mode().Perm()&0o077 != 0 && runtime.GOOS != "windows" {
		t.Fatalf("notifications file mode %v, want 0600", info.Mode().Perm())
	}
}

func TestNoticesKeepTheNewestHundred(t *testing.T) {
	store := githubNotices{path: filepath.Join(t.TempDir(), "github_notifications.json")}
	var first GitHubNotice
	for n := 1; n <= 101; n++ {
		notice, err := store.record(GitHubNewItem{Repo: "o/r", Kind: "issue", Number: n, Title: fmt.Sprintf("issue %d", n)}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if n == 1 {
			first = notice
		}
		if n == 50 {
			if _, err := store.markRead(notice.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	notices, err := store.list()
	if err != nil {
		t.Fatal(err)
	}
	if len(notices) != githubNoticesKept || githubNoticesKept != 100 {
		t.Fatalf("kept %d, want 100", len(notices))
	}
	if notices[0].Number != 101 || notices[len(notices)-1].Number != 2 {
		t.Fatalf("kept %d..%d, want 101..2", notices[0].Number, notices[len(notices)-1].Number)
	}
	for _, notice := range notices {
		if notice.ID == first.ID {
			t.Fatal("the oldest was kept")
		}
	}
	if unread := unreadNotices(notices); unread != 99 {
		t.Fatalf("unread %d, want 99", unread)
	}
}

func unreadNotices(notices []GitHubNotice) int {
	unread := 0
	for _, notice := range notices {
		if !notice.Read {
			unread++
		}
	}
	return unread
}

func TestMarkReadAndMarkAll(t *testing.T) {
	storage := guardedTestStorage(t)
	app := &App{storage: storage, projectGate: projectgate.Gate{Locked: true}}
	store := app.gitHubNotices()
	var ids []string
	for n := 1; n <= 3; n++ {
		notice, err := store.record(GitHubNewItem{Repo: "o/r", Kind: "pr", Number: n}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, notice.ID)
	}
	if err := app.MarkGitHubNotificationRead(ids[1]); err != nil {
		t.Fatal(err)
	}
	notices, _ := app.ListGitHubNotifications()
	if unreadNotices(notices) != 2 || !notices[1].Read || notices[1].ID != ids[1] {
		t.Fatalf("after marking one: %+v", notices)
	}
	// An id no longer kept is nothing to mark, not a failure.
	if err := app.MarkGitHubNotificationRead("gone"); err != nil {
		t.Fatalf("unknown id: %v", err)
	}
	if err := app.MarkAllGitHubNotificationsRead(); err != nil {
		t.Fatal(err)
	}
	notices, _ = app.ListGitHubNotifications()
	if len(notices) != 3 || unreadNotices(notices) != 0 {
		t.Fatalf("after marking all: %+v", notices)
	}
	// No file yet is an empty list, not an error.
	empty := &App{storage: guardedTestStorage(t)}
	if notices, err := empty.ListGitHubNotifications(); err != nil || notices == nil || len(notices) != 0 {
		t.Fatalf("no file: %#v, %v", notices, err)
	}
}

func TestBurstKeepsMore(t *testing.T) {
	gh := newFakeGitHub(t)
	gh.addIssue("o/r", ghIssue(1, "someone", "old"))
	statePath := filepath.Join(t.TempDir(), "github_watch_state.json")
	w, rec := testWatcher(t, statePath)
	settings := watching("o/r", GitHubWatch{Issues: "all"})
	w.check(context.Background(), settings)
	for n := 2; n <= 9; n++ {
		gh.addIssue("o/r", ghIssue(n, "someone", fmt.Sprintf("issue %d", n)))
	}
	w.check(context.Background(), settings)

	notices, err := w.notices.list()
	if err != nil {
		t.Fatal(err)
	}
	if len(notices) != 5 || len(rec.told()) != 5 {
		t.Fatalf("recorded %+v", notices)
	}
	if notices[0].Number != 9 || notices[0].More != 3 {
		t.Fatalf("the last of the burst is %+v, want #9 and 3 more", notices[0])
	}
	for _, notice := range notices[1:] {
		if notice.More != 0 {
			t.Fatalf("%+v carries more", notice)
		}
	}
	// A floor stays a floor.
	notice, err := w.notices.record(GitHubNewItem{Repo: "o/r", Kind: "pr", Number: 400, More: 295, MoreAtLeast: true}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	notices, _ = w.notices.list()
	if notices[0].ID != notice.ID || notices[0].More != 295 || !notices[0].MoreAtLeast {
		t.Fatalf("recorded %+v", notices[0])
	}
}

// noticesOtherProcessEnv names the file the other process records into; set, the
// test below is that other process.
const noticesOtherProcessEnv = "ASMGR_TEST_GITHUB_NOTICES_OTHER"

const noticesPerProcess = 40

// TestGitHubNoticesOtherProcess is another window of the app, recording while
// TestTwoProcessesRecordAtOnce does: skipped unless run by it.
func TestGitHubNoticesOtherProcess(t *testing.T) {
	path := os.Getenv(noticesOtherProcessEnv)
	if path == "" {
		t.Skip("only run by TestTwoProcessesRecordAtOnce")
	}
	store := githubNotices{path: path}
	for n := 1; n <= noticesPerProcess; n++ {
		if _, err := store.record(GitHubNewItem{Repo: "o/other", Kind: "issue", Number: n, Title: "other"}, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTwoProcessesRecordAtOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "github_notifications.json")
	store := githubNotices{path: path}
	var seeded []string
	for n := 1; n <= 10; n++ {
		notice, err := store.record(GitHubNewItem{Repo: "o/seed", Kind: "issue", Number: n}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		seeded = append(seeded, notice.ID)
	}

	other := exec.Command(os.Args[0], "-test.run=^TestGitHubNoticesOtherProcess$", "-test.count=1")
	other.Env = append(os.Environ(), noticesOtherProcessEnv+"="+path)
	var output strings.Builder
	other.Stdout, other.Stderr = &output, &output
	if err := other.Start(); err != nil {
		t.Fatal(err)
	}
	// Meanwhile this one records its own, and marks the older ones read.
	var done sync.WaitGroup
	done.Add(2)
	go func() {
		defer done.Done()
		for n := 1; n <= noticesPerProcess; n++ {
			if _, err := store.record(GitHubNewItem{Repo: "o/this", Kind: "pr", Number: n, Title: "this"}, time.Now()); err != nil {
				t.Error(err)
			}
		}
	}()
	go func() {
		defer done.Done()
		for _, id := range seeded {
			if _, err := store.markRead(id); err != nil {
				t.Error(err)
			}
		}
	}()
	done.Wait()
	if err := other.Wait(); err != nil {
		t.Fatalf("the other process: %v\n%s", err, output.String())
	}

	notices, err := store.list()
	if err != nil {
		t.Fatal(err)
	}
	count := map[string]int{}
	ids := map[string]bool{}
	for _, notice := range notices {
		count[notice.Repo]++
		ids[notice.ID] = true
		if notice.Repo == "o/seed" && !notice.Read {
			t.Errorf("seed #%d lost its read flag", notice.Number)
		}
		if notice.Repo != "o/seed" && notice.Read {
			t.Errorf("%s #%d is read", notice.Repo, notice.Number)
		}
	}
	if count["o/seed"] != 10 || count["o/this"] != noticesPerProcess || count["o/other"] != noticesPerProcess {
		t.Fatalf("kept %v, want 10 seeds and %d of each process", count, noticesPerProcess)
	}
	if len(ids) != len(notices) {
		t.Fatalf("%d ids for %d notices", len(ids), len(notices))
	}
}
