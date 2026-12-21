package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStashSaveListApplyPopDrop(t *testing.T) {
	repo, run := opsRepo(t)
	app, project := opsApp(t, repo)

	writeOpsFile(t, repo, "first.txt", "changed\n")
	run("add", "first.txt")
	run("commit", "-qm", "track first")
	writeOpsFile(t, repo, "first.txt", "changed again\n")
	writeOpsFile(t, repo, "untracked.txt", "new\n")
	if err := app.GitStashSave(opsSession, -1, repo, project, "my work"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(repo, "untracked.txt")); !os.IsNotExist(err) {
		t.Fatal("the untracked file was left out of the stash")
	}
	if status := strings.TrimSpace(run("status", "--porcelain")); status != "" {
		t.Fatalf("work tree after the save: %q", status)
	}

	writeOpsFile(t, repo, "second.txt", "second\n")
	if err := app.GitStashSave(opsSession, -1, repo, project, ""); err != nil {
		t.Fatal(err)
	}

	stashes, err := app.ListGitStashes(opsSession, -1, repo)
	if err != nil {
		t.Fatal(err)
	}
	if len(stashes) != 2 {
		t.Fatalf("stashes = %+v, want two", stashes)
	}
	if stashes[0].Ref != "stash@{0}" || stashes[1].Ref != "stash@{1}" {
		t.Fatalf("refs = %q, %q", stashes[0].Ref, stashes[1].Ref)
	}
	if stashes[1].Message != "my work" || stashes[1].Branch != "main" || stashes[1].Created == "" {
		t.Fatalf("the named stash = %+v", stashes[1])
	}

	// Apply keeps the stash; pop takes it.
	if err := app.GitStashApply(opsSession, -1, repo, project, "stash@{1}", stashHash(run, "stash@{1}")); err != nil {
		t.Fatal(err)
	}
	if text, _ := os.ReadFile(filepath.Join(repo, "untracked.txt")); string(text) != "new\n" {
		t.Fatalf("untracked.txt after apply = %q", text)
	}
	if list, _ := app.ListGitStashes(opsSession, -1, repo); len(list) != 2 {
		t.Fatalf("apply took the stash: %+v", list)
	}
	run("stash", "push", "-q", "-u", "-m", "scratch")
	run("stash", "drop", "-q")

	if err := app.GitStashPop(opsSession, -1, repo, project, "stash@{1}", stashHash(run, "stash@{1}")); err != nil {
		t.Fatal(err)
	}
	if text, _ := os.ReadFile(filepath.Join(repo, "first.txt")); string(text) != "changed again\n" {
		t.Fatalf("first.txt after pop = %q", text)
	}
	if list, _ := app.ListGitStashes(opsSession, -1, repo); len(list) != 1 {
		t.Fatalf("after the pop: %+v, want one left", list)
	}

	if err := app.GitStashDrop(opsSession, -1, repo, project, "stash@{0}", stashHash(run, "stash@{0}")); err != nil {
		t.Fatal(err)
	}
	if list, _ := app.ListGitStashes(opsSession, -1, repo); len(list) != 0 {
		t.Fatalf("after the drop: %+v", list)
	}
	if _, err := os.Stat(filepath.Join(repo, "second.txt")); !os.IsNotExist(err) {
		t.Fatal("dropping put the stash's file back")
	}
}

func TestStashSaveWithNothingToSave(t *testing.T) {
	repo, _ := opsRepo(t)
	app, project := opsApp(t, repo)

	if err := app.GitStashSave(opsSession, -1, repo, project, "empty"); err == nil ||
		err.Error() != "error.gitNothingToStash" {
		t.Fatalf("error = %v, want error.gitNothingToStash", err)
	}
}

func TestStashRefRejected(t *testing.T) {
	repo, _ := opsRepo(t)
	app, project := opsApp(t, repo)
	writeOpsFile(t, repo, "x.txt", "x\n")
	if err := app.GitStashSave(opsSession, -1, repo, project, ""); err != nil {
		t.Fatal(err)
	}

	for _, ref := range []string{"stash@{0}; rm", "--index", "stash@{-1}", "HEAD", "", "stash@{0}\n"} {
		for name, op := range map[string]func(string) error{
			"apply": func(r string) error { return app.GitStashApply(opsSession, -1, repo, project, r, "") },
			"pop":   func(r string) error { return app.GitStashPop(opsSession, -1, repo, project, r, "") },
			"drop":  func(r string) error { return app.GitStashDrop(opsSession, -1, repo, project, r, "") },
		} {
			if err := op(ref); err == nil || !strings.HasPrefix(err.Error(), "error.gitBadStashRef") {
				t.Errorf("%s %q: error = %v, want error.gitBadStashRef", name, ref, err)
			}
		}
	}
	if list, _ := app.ListGitStashes(opsSession, -1, repo); len(list) != 1 {
		t.Fatalf("the stash went: %+v", list)
	}
}

// stashHash is the commit a stash reference names now.
func stashHash(run func(...string) string, ref string) string {
	return strings.TrimSpace(run("rev-parse", "--verify", ref))
}

func TestParseStashList(t *testing.T) {
	output := "stash@{0}\x00" + strings.Repeat("a", 40) + "\x00On main: my work\x002026-12-14T10:00:00+01:00\n" +
		"stash@{1}\x00" + strings.Repeat("b", 40) + "\x00WIP on feature/x: abc1234 subject: with colon\x002026-12-13T10:00:00+01:00\n" +
		"garbage\n"
	stashes := parseStashList(output)
	if len(stashes) != 2 {
		t.Fatalf("stashes = %+v", stashes)
	}
	if stashes[0].Branch != "main" || stashes[0].Message != "my work" || stashes[0].Hash != strings.Repeat("a", 40) {
		t.Errorf("first = %+v", stashes[0])
	}
	if stashes[1].Branch != "feature/x" || stashes[1].Message != "abc1234 subject: with colon" {
		t.Errorf("second = %+v", stashes[1])
	}
}

// A stash is acted on as the one listed, not as whatever now sits at its
// position: a stash saved since moves the others down.
func TestStashActionsRefuseAStashThatMoved(t *testing.T) {
	repo, run := opsRepo(t)
	app, project := opsApp(t, repo)
	writeOpsFile(t, repo, "older.txt", "older\n")
	if err := app.GitStashSave(opsSession, -1, repo, project, "first"); err != nil {
		t.Fatal(err)
	}
	listed, err := app.ListGitStashes(opsSession, -1, repo)
	if err != nil || len(listed) != 1 {
		t.Fatalf("stashes = %+v, %v", listed, err)
	}
	old := listed[0]
	if want := stashHash(run, "stash@{0}"); old.Hash != want {
		t.Fatalf("listed hash = %q, want %q", old.Hash, want)
	}
	writeOpsFile(t, repo, "second.txt", "second\n")
	if err := app.GitStashSave(opsSession, -1, repo, project, "second"); err != nil {
		t.Fatal(err)
	}

	for name, op := range map[string]func() error{
		"apply": func() error { return app.GitStashApply(opsSession, -1, repo, project, old.Ref, old.Hash) },
		"pop":   func() error { return app.GitStashPop(opsSession, -1, repo, project, old.Ref, old.Hash) },
		"drop":  func() error { return app.GitStashDrop(opsSession, -1, repo, project, old.Ref, old.Hash) },
	} {
		if err := op(); err == nil || !strings.HasPrefix(err.Error(), "error.gitStashMoved") {
			t.Errorf("%s of a moved stash: error = %v, want error.gitStashMoved", name, err)
		}
	}
	if list, _ := app.ListGitStashes(opsSession, -1, repo); len(list) != 2 {
		t.Fatalf("stashes after the refusals: %+v", list)
	}
	if _, err := os.Stat(filepath.Join(repo, "second.txt")); !os.IsNotExist(err) {
		t.Fatal("the newer stash was applied in the old one's place")
	}

	if err := app.GitStashDrop(opsSession, -1, repo, project, "stash@{1}", old.Hash); err != nil {
		t.Fatalf("dropping it where it is now: %v", err)
	}
	if list, _ := app.ListGitStashes(opsSession, -1, repo); len(list) != 1 || list[0].Message != "second" {
		t.Fatalf("stashes = %+v, want only second", list)
	}
}
