package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/izll/agent-session-manager-desktop/core/projectgate"
	"github.com/izll/agent-session-manager-desktop/session"
)

// opsSession is the id of the one session opsApp stores.
const opsSession = "ops"

// opsApp is an app with one stopped session working in repo, owning its
// project, and an empty busy guard: no test here reads the user's tmux.
func opsApp(t *testing.T, repo string) (*App, string) {
	t.Helper()
	storage := guardedTestStorage(t)
	inst := &session.Instance{ID: opsSession, Name: "ops", Path: repo, Status: session.StatusStopped}
	if err := storage.AddInstance(inst); err != nil {
		t.Fatal(err)
	}
	fakeWorkingTabs(t, nil, nil)
	return &App{storage: storage, projectGate: projectgate.Gate{Locked: true}}, storage.GetActiveProjectID()
}

func writeOpsFile(t *testing.T, repo, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(repo, name), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func currentBranchOf(run func(...string) string) string {
	return strings.TrimSpace(run("branch", "--show-current"))
}

// conflictingBranches leaves repo on main with a branch "other" whose change
// to shared.txt conflicts with main's.
func conflictingBranches(t *testing.T, repo string, run func(...string) string) {
	t.Helper()
	writeOpsFile(t, repo, "shared.txt", "base\n")
	run("add", "shared.txt")
	run("commit", "-qm", "base")
	run("switch", "-q", "-c", "other")
	writeOpsFile(t, repo, "shared.txt", "other\n")
	run("commit", "-qam", "other")
	run("switch", "-q", "main")
	writeOpsFile(t, repo, "shared.txt", "main\n")
	run("commit", "-qam", "main")
}

func TestSwitchBranch(t *testing.T) {
	repo, run := opsRepo(t)
	run("branch", "other")
	app, project := opsApp(t, repo)

	result, err := app.GitSwitchBranch(opsSession, -1, repo, project, "other", false)
	if err != nil {
		t.Fatal(err)
	}
	if got := currentBranchOf(run); got != "other" {
		t.Fatalf("on %q after the switch, want other", got)
	}
	if result.Branch != "other" || result.Stashed {
		t.Fatalf("result = %+v, want branch other, nothing stashed", result)
	}
}

// git refuses to carry a change the other branch would overwrite; the refusal
// names the file, so the interface can offer to stash it.
func TestSwitchRefusedForLocalChanges(t *testing.T) {
	repo, run := opsRepo(t)
	conflictingBranches(t, repo, run)
	writeOpsFile(t, repo, "shared.txt", "edited on main\n")
	app, project := opsApp(t, repo)

	_, err := app.GitSwitchBranch(opsSession, -1, repo, project, "other", false)
	if err == nil {
		t.Fatal("the switch went through over a local change")
	}
	if !strings.HasPrefix(err.Error(), "error.gitSwitchLocalChanges|") {
		t.Fatalf("error = %q, want error.gitSwitchLocalChanges|…", err)
	}
	if !strings.Contains(err.Error(), "shared.txt") {
		t.Fatalf("error = %q does not name the file", err)
	}
	if got := currentBranchOf(run); got != "main" {
		t.Fatalf("on %q after a refused switch", got)
	}
	if text, _ := os.ReadFile(filepath.Join(repo, "shared.txt")); string(text) != "edited on main\n" {
		t.Fatalf("the local change was lost: %q", text)
	}
}

func TestStashAndSwitch(t *testing.T) {
	repo, run := opsRepo(t)
	conflictingBranches(t, repo, run)
	writeOpsFile(t, repo, "shared.txt", "edited on main\n")
	writeOpsFile(t, repo, "new.txt", "untracked\n")
	app, project := opsApp(t, repo)

	result, err := app.GitSwitchBranch(opsSession, -1, repo, project, "other", true)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Stashed || result.Branch != "other" {
		t.Fatalf("result = %+v, want stashed and on other", result)
	}
	if got := currentBranchOf(run); got != "other" {
		t.Fatalf("on %q, want other", got)
	}
	stashes, err := app.ListGitStashes(opsSession, -1, repo)
	if err != nil {
		t.Fatal(err)
	}
	if len(stashes) != 1 || !strings.Contains(stashes[0].Message, "asmgr: before switching to other") {
		t.Fatalf("stashes = %+v, want the one made before switching", stashes)
	}
	if _, err := os.Stat(filepath.Join(repo, "new.txt")); !os.IsNotExist(err) {
		t.Fatal("the untracked file was not stashed with the rest")
	}
}

func TestCreateBranchRejectsABadName(t *testing.T) {
	repo, run := opsRepo(t)
	app, project := opsApp(t, repo)

	for _, name := range []string{"a..b", "-x", "", "HEAD"} {
		if _, err := app.GitCreateBranch(opsSession, -1, repo, project, name); err == nil ||
			!strings.HasPrefix(err.Error(), "error.gitBadBranchName") {
			t.Errorf("GitCreateBranch(%q) error = %v, want error.gitBadBranchName", name, err)
		}
	}
	if branches := strings.TrimSpace(run("branch", "--format=%(refname:short)")); branches != "main" {
		t.Fatalf("branches after the refusals: %q", branches)
	}

	result, err := app.GitCreateBranch(opsSession, -1, repo, project, "feature/x")
	if err != nil {
		t.Fatal(err)
	}
	if result.Branch != "feature/x" || currentBranchOf(run) != "feature/x" {
		t.Fatalf("result = %+v, on %q; want the new branch", result, currentBranchOf(run))
	}
	if _, err := app.GitCreateBranch(opsSession, -1, repo, project, "main"); err == nil ||
		!strings.HasPrefix(err.Error(), "error.gitBranchExists|main") {
		t.Fatalf("creating an existing branch: error = %v, want error.gitBranchExists|main", err)
	}
}

// remoteWithBranch is a clone of a server that has a branch "feature" the
// clone has fetched but never checked out.
func remoteWithBranch(t *testing.T) (string, func(...string) string) {
	t.Helper()
	hermeticGit(t)
	server := unpushedServer(t)
	other, runOther := cloneOf(t, server)
	runOther("switch", "-q", "-c", "feature")
	commit(t, runOther, other, "feature-1")
	runOther("push", "-q", "origin", "feature")
	repo, run := cloneOf(t, server)
	run("fetch", "-q", "origin")
	return repo, run
}

func TestCheckoutRemoteBranchTracks(t *testing.T) {
	repo, run := remoteWithBranch(t)
	app, project := opsApp(t, repo)

	result, err := app.GitCheckoutRemoteBranch(opsSession, -1, repo, project, "origin/feature")
	if err != nil {
		t.Fatal(err)
	}
	if result.Branch != "feature" || currentBranchOf(run) != "feature" {
		t.Fatalf("result = %+v, on %q; want feature", result, currentBranchOf(run))
	}
	if upstream := strings.TrimSpace(run("rev-parse", "--abbrev-ref", "feature@{upstream}")); upstream != "origin/feature" {
		t.Fatalf("upstream = %q, want origin/feature", upstream)
	}
}

func TestCheckoutRemoteBranchRefusesAnExistingLocal(t *testing.T) {
	repo, run := remoteWithBranch(t)
	run("branch", "feature")
	app, project := opsApp(t, repo)

	_, err := app.GitCheckoutRemoteBranch(opsSession, -1, repo, project, "origin/feature")
	if err == nil || err.Error() != "error.gitBranchExists|feature" {
		t.Fatalf("error = %v, want error.gitBranchExists|feature", err)
	}
	if currentBranchOf(run) == "feature" {
		t.Fatal("switched to the existing local branch anyway")
	}
	if _, err := app.GitCheckoutRemoteBranch(opsSession, -1, repo, project, "origin/nosuch"); err == nil {
		t.Fatal("checked out a remote branch that does not exist")
	}
}

// Every operation that rewrites the work tree waits for a working agent;
// listing and dropping stashes do not touch it.
func TestGuardedOperationsRefuseAWorkingAgent(t *testing.T) {
	repo, run := opsRepo(t)
	conflictingBranches(t, repo, run)
	app, project := opsApp(t, repo)
	writeOpsFile(t, repo, "note.txt", "stash me\n")
	if err := app.GitStashSave(opsSession, -1, repo, project, "kept"); err != nil {
		t.Fatal(err)
	}
	fakeWorkingTabs(t, []TabActivity{
		{SessionName: "Alpha", TabName: "claude", Dir: repo, Activity: "busy", Readable: true},
	}, nil)

	working := func(name string, err error) {
		t.Helper()
		if err == nil || !strings.HasPrefix(err.Error(), "error.gitAgentWorking|") {
			t.Errorf("%s with a busy agent: error = %v, want error.gitAgentWorking", name, err)
		}
	}
	_, err := app.GitSwitchBranch(opsSession, -1, repo, project, "other", false)
	working("switch", err)
	_, err = app.GitCreateBranch(opsSession, -1, repo, project, "fresh")
	working("create", err)
	_, err = app.GitMerge(opsSession, -1, repo, project, "other", currentBranchOf(run))
	working("merge", err)
	working("stash save", app.GitStashSave(opsSession, -1, repo, project, ""))
	working("stash apply", app.GitStashApply(opsSession, -1, repo, project, "stash@{0}", stashHash(run, "stash@{0}")))
	working("stash pop", app.GitStashPop(opsSession, -1, repo, project, "stash@{0}", stashHash(run, "stash@{0}")))
	if mergeInProgress(repo) {
		t.Fatal("the merge ran")
	}

	stashes, err := app.ListGitStashes(opsSession, -1, repo)
	if err != nil || len(stashes) != 1 {
		t.Fatalf("listing with a busy agent: %+v, %v", stashes, err)
	}
	if err := app.GitStashDrop(opsSession, -1, repo, project, "stash@{0}", stashHash(run, "stash@{0}")); err != nil {
		t.Fatalf("dropping with a busy agent: %v", err)
	}

	// Aborting a merge rewrites files too.
	fakeWorkingTabs(t, nil, nil)
	if result, err := app.GitMerge(opsSession, -1, repo, project, "other", currentBranchOf(run)); err != nil || result.Merged {
		t.Fatalf("merge = %+v, %v; want a conflict", result, err)
	}
	fakeWorkingTabs(t, []TabActivity{
		{SessionName: "Alpha", TabName: "claude", Dir: repo, Activity: "waiting", Readable: true},
	}, nil)
	working("merge abort", app.GitMergeAbort(opsSession, -1, repo, project))
	if !mergeInProgress(repo) {
		t.Fatal("the merge was aborted under a waiting agent")
	}
}

// After an operation the badge and the branch list are read afresh, not
// served from the few seconds' cache.
func TestOperationsForgetTheCachedBranch(t *testing.T) {
	repo, run := opsRepo(t)
	run("branch", "other")
	app, project := opsApp(t, repo)
	if info := app.getGitBranchAtPath(repo); info.Branch != "main" {
		t.Fatalf("badge = %+v", info)
	}
	app.listGitBranchesAtPath(repo)

	if _, err := app.GitSwitchBranch(opsSession, -1, repo, project, "other", false); err != nil {
		t.Fatal(err)
	}
	if info := app.getGitBranchAtPath(repo); info.Branch != "other" {
		t.Fatalf("badge after the switch = %q, want other", info.Branch)
	}
	for _, branch := range app.listGitBranchesAtPath(repo).Branches {
		if branch.Current && branch.Name != "other" {
			t.Fatalf("the branch list still marks %q current", branch.Name)
		}
	}
}

func TestSwitchRefusalParsesTheFiles(t *testing.T) {
	output := "error: Your local changes to the following files would be overwritten by checkout:\n" +
		"\tshared.txt\n\tdir/b.txt\n" +
		"Please commit your changes or stash them before you switch branches.\nAborting\n"
	files, ok := switchLocalChanges(output)
	if !ok || strings.Join(files, ",") != "shared.txt,dir/b.txt" {
		t.Fatalf("files = %q (%v)", files, ok)
	}
	untracked := "error: The following untracked working tree files would be overwritten by checkout:\n" +
		"\tnew.txt\nPlease move or remove them before you switch branches.\nAborting\n"
	if files, ok := switchLocalChanges(untracked); !ok || strings.Join(files, ",") != "new.txt" {
		t.Fatalf("untracked files = %q (%v)", files, ok)
	}
	if _, ok := switchLocalChanges("fatal: invalid reference: nosuch\n"); ok {
		t.Fatal("an unrelated failure was taken for local changes")
	}
}

// The guard watches the whole repository, not only the tab's folder: an agent
// in a sibling folder or at the top works in the same work tree.
func TestGuardCoversTheWholeRepository(t *testing.T) {
	repo, run := opsRepo(t)
	run("branch", "other")
	repo, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	front, back := filepath.Join(repo, "frontend"), filepath.Join(repo, "backend")
	for _, dir := range []string{front, back} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	app, project := opsApp(t, front)

	for _, busy := range []string{back, repo} {
		fakeWorkingTabs(t, []TabActivity{
			{SessionName: "Alpha", TabName: "claude", Dir: busy, Activity: "busy", Readable: true},
		}, nil)
		_, err := app.GitSwitchBranch(opsSession, -1, front, project, "other", false)
		if err == nil || !strings.HasPrefix(err.Error(), "error.gitAgentWorking|") {
			t.Errorf("busy agent in %s: error = %v, want error.gitAgentWorking", busy, err)
		}
	}
	if got := currentBranchOf(run); got != "main" {
		t.Fatalf("switched to %q under a working agent", got)
	}
}

// A switch that fails after the changes were stashed for it puts them back:
// the user asked to switch, not to have their work put away.
func TestAFailedStashAndSwitchPutsTheChangesBack(t *testing.T) {
	repo, run := opsRepo(t)
	conflictingBranches(t, repo, run)
	// "other" is checked out in a second work tree, so it cannot be here.
	run("worktree", "add", "-q", filepath.Join(t.TempDir(), "wt"), "other")
	writeOpsFile(t, repo, "shared.txt", "edited on main\n")
	writeOpsFile(t, repo, "new.txt", "untracked\n")
	app, project := opsApp(t, repo)

	_, err := app.GitSwitchBranch(opsSession, -1, repo, project, "other", true)
	if err == nil {
		t.Fatal("switched to a branch checked out elsewhere")
	}
	if got := currentBranchOf(run); got != "main" {
		t.Fatalf("on %q, want main", got)
	}
	if text, _ := os.ReadFile(filepath.Join(repo, "shared.txt")); string(text) != "edited on main\n" {
		t.Fatalf("shared.txt = %q, the change was not put back", text)
	}
	if text, _ := os.ReadFile(filepath.Join(repo, "new.txt")); string(text) != "untracked\n" {
		t.Fatalf("new.txt = %q, the untracked file was not put back", text)
	}
	if list := strings.TrimSpace(run("stash", "list")); list != "" {
		t.Fatalf("the stash was left: %q", list)
	}
}

// When the changes cannot be put back either, the user is told where they are.
func TestAFailedStashAndSwitchNamesTheStashItCouldNotPutBack(t *testing.T) {
	repo, run := opsRepo(t)
	conflictingBranches(t, repo, run)
	run("worktree", "add", "-q", filepath.Join(t.TempDir(), "wt"), "other")
	writeOpsFile(t, repo, "shared.txt", "edited on main\n")
	app, project := opsApp(t, repo)
	original := popStashBack
	popStashBack = func(context.Context, string, string) error { return errors.New("conflict") }
	t.Cleanup(func() { popStashBack = original })

	_, err := app.GitSwitchBranch(opsSession, -1, repo, project, "other", true)
	if err == nil || !strings.HasPrefix(err.Error(), "error.gitSwitchStashKept|asmgr: before switching to other|") {
		t.Fatalf("error = %v, want error.gitSwitchStashKept naming the stash", err)
	}
	if !strings.Contains(err.Error(), "other") || strings.Count(err.Error(), "|") != 2 {
		t.Fatalf("error = %q, want the stash and git's words as two values", err)
	}
	if list := strings.TrimSpace(run("stash", "list")); !strings.Contains(list, "asmgr: before switching to other") {
		t.Fatalf("the stash is not there: %q", list)
	}
}
