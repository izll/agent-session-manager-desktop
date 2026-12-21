package main

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestMergeFastForward(t *testing.T) {
	repo, run := opsRepo(t)
	run("switch", "-q", "-c", "other")
	tip := commit(t, run, repo, "ahead")
	run("switch", "-q", "main")
	app, project := opsApp(t, repo)

	result, err := app.GitMerge(opsSession, -1, repo, project, "other", currentBranchOf(run))
	if err != nil {
		t.Fatal(err)
	}
	if !result.Merged || !result.FastForward || len(result.Conflicts) != 0 {
		t.Fatalf("result = %+v, want a fast-forward", result)
	}
	if head := headOf(run, "HEAD"); head != tip {
		t.Fatalf("HEAD = %s, want %s", head, tip)
	}
}

func TestMergeMakesACommit(t *testing.T) {
	repo, run := opsRepo(t)
	run("switch", "-q", "-c", "other")
	commit(t, run, repo, "theirs")
	run("switch", "-q", "main")
	commit(t, run, repo, "ours")
	app, project := opsApp(t, repo)

	result, err := app.GitMerge(opsSession, -1, repo, project, "other", currentBranchOf(run))
	if err != nil {
		t.Fatal(err)
	}
	if !result.Merged || result.FastForward {
		t.Fatalf("result = %+v, want a merge commit", result)
	}
	if parents := strings.Fields(run("rev-list", "--parents", "-n", "1", "HEAD")); len(parents) != 3 {
		t.Fatalf("HEAD has %d parents, want 2", len(parents)-1)
	}
	if mergeInProgress(repo) {
		t.Fatal("a finished merge is reported in progress")
	}
}

// A remote-tracking branch can be merged by its remote name.
func TestMergeARemoteBranch(t *testing.T) {
	repo, run := remoteWithBranch(t)
	app, project := opsApp(t, repo)

	result, err := app.GitMerge(opsSession, -1, repo, project, "origin/feature", currentBranchOf(run))
	if err != nil {
		t.Fatal(err)
	}
	if !result.Merged || headOf(run, "HEAD") != headOf(run, "origin/feature") {
		t.Fatalf("result = %+v; HEAD not at origin/feature", result)
	}
	if _, err := app.GitMerge(opsSession, -1, repo, project, "nosuch", currentBranchOf(run)); err == nil {
		t.Fatal("merged a branch that does not exist")
	}
	if _, err := app.GitMerge(opsSession, -1, repo, project, "-s", currentBranchOf(run)); err == nil {
		t.Fatal("an option was taken as a branch")
	}
}

func TestConflictingMergeIsLeftInProgress(t *testing.T) {
	repo, run := opsRepo(t)
	conflictingBranches(t, repo, run)
	app, project := opsApp(t, repo)

	result, err := app.GitMerge(opsSession, -1, repo, project, "other", currentBranchOf(run))
	if err != nil {
		t.Fatal(err)
	}
	if result.Merged || strings.Join(result.Conflicts, ",") != "shared.txt" {
		t.Fatalf("result = %+v, want shared.txt conflicted", result)
	}
	if !mergeInProgress(repo) {
		t.Fatal("the conflicted merge was not left in progress")
	}
}

func TestMergeAbort(t *testing.T) {
	repo, run := opsRepo(t)
	conflictingBranches(t, repo, run)
	before := headOf(run, "HEAD")
	app, project := opsApp(t, repo)
	if _, err := app.GitMerge(opsSession, -1, repo, project, "other", currentBranchOf(run)); err != nil {
		t.Fatal(err)
	}

	if err := app.GitMergeAbort(opsSession, -1, repo, project); err != nil {
		t.Fatal(err)
	}
	if mergeInProgress(repo) || headOf(run, "HEAD") != before {
		t.Fatal("the merge was not aborted")
	}
	if status := strings.TrimSpace(run("status", "--porcelain")); status != "" {
		t.Fatalf("work tree after the abort: %q", status)
	}
}

// A merge left in progress — by this app or by anyone — is finished or
// aborted before anything else moves the work tree.
func TestNothingRunsDuringAMerge(t *testing.T) {
	repo, run := opsRepo(t)
	conflictingBranches(t, repo, run)
	run("branch", "spare")
	app, project := opsApp(t, repo)
	writeOpsFile(t, repo, "loose.txt", "x\n")
	if err := app.GitStashSave(opsSession, -1, repo, project, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := app.GitMerge(opsSession, -1, repo, project, "other", currentBranchOf(run)); err != nil {
		t.Fatal(err)
	}

	refused := func(name string, err error) {
		t.Helper()
		if !errors.Is(err, errMergeInProgress) {
			t.Errorf("%s during a merge: error = %v, want errMergeInProgress", name, err)
		}
	}
	_, err := app.GitSwitchBranch(opsSession, -1, repo, project, "spare", false)
	refused("switch", err)
	_, err = app.GitSwitchBranch(opsSession, -1, repo, project, "spare", true)
	refused("stash and switch", err)
	_, err = app.GitCreateBranch(opsSession, -1, repo, project, "fresh")
	refused("create", err)
	_, err = app.GitCheckoutRemoteBranch(opsSession, -1, repo, project, "origin/x")
	refused("check out", err)
	_, err = app.GitMerge(opsSession, -1, repo, project, "spare", currentBranchOf(run))
	refused("merge", err)
	refused("stash save", app.GitStashSave(opsSession, -1, repo, project, ""))
	refused("stash apply", app.GitStashApply(opsSession, -1, repo, project, "stash@{0}", stashHash(run, "stash@{0}")))
	refused("stash pop", app.GitStashPop(opsSession, -1, repo, project, "stash@{0}", stashHash(run, "stash@{0}")))

	if list, _ := app.ListGitStashes(opsSession, -1, repo); len(list) != 1 {
		t.Fatalf("stashes = %+v", list)
	}
	if !mergeInProgress(repo) || currentBranchOf(run) != "main" {
		t.Fatal("the merge state changed")
	}
}

func TestTheBadgeKnowsAMergeIsInProgress(t *testing.T) {
	repo, run := opsRepo(t)
	conflictingBranches(t, repo, run)

	if info, _ := readGitBranch(context.Background(), repo); info.Merging {
		t.Fatal("the badge reports a merge before there is one")
	}
	app, project := opsApp(t, repo)
	if _, err := app.GitMerge(opsSession, -1, repo, project, "other", currentBranchOf(run)); err != nil {
		t.Fatal(err)
	}
	if info := app.getGitBranchAtPath(repo); !info.Merging || info.Branch != "main" {
		t.Fatalf("badge = %+v, want merging on main", info)
	}
}

// "Merge into main" merges into main: a branch switched in a terminal since
// the history was read is not merged into instead.
func TestMergeRefusesWhenTheCurrentBranchChanged(t *testing.T) {
	repo, run := opsRepo(t)
	run("switch", "-q", "-c", "other")
	commit(t, run, repo, "theirs")
	run("switch", "-q", "-c", "elsewhere", "main")
	before := headOf(run, "HEAD")
	app, project := opsApp(t, repo)

	_, err := app.GitMerge(opsSession, -1, repo, project, "other", "main")
	if err == nil || err.Error() != "error.gitMergeBranchChanged|main" {
		t.Fatalf("error = %v, want error.gitMergeBranchChanged|main", err)
	}
	if headOf(run, "HEAD") != before {
		t.Fatal("merged into the wrong branch")
	}
}
