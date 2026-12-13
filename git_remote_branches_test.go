package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/izll/agent-session-manager-desktop/session"
)

// commitDated commits a file with a fixed date, so "newest first" does not
// depend on two commits landing in different seconds.
func commitDated(t *testing.T, dir, name, date string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name+".txt"), []byte(name+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", name + ".txt"}, {"commit", "-qm", name}} {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
}

// remoteBranchesSetup is a bare server with main (as its default branch) and
// feature, a clone of it the session works in, and a second clone that
// moves the server under it. The session's app is returned with its root.
func remoteBranchesSetup(t *testing.T) (app *App, sessionID, mine string, runMine func(...string) string, theirs string, runTheirs func(...string) string) {
	t.Helper()
	storage := guardedTestStorage(t)

	server := t.TempDir()
	gitRunner(t, server)("init", "-q", "--bare", "--initial-branch=main")
	seed := filepath.Join(t.TempDir(), "seed")
	if out, err := exec.Command("git", "clone", "-q", server, seed).CombinedOutput(); err != nil {
		t.Fatalf("clone: %v: %s", err, out)
	}
	runSeed := gitRunner(t, seed)
	runSeed("config", "user.name", "Test")
	runSeed("config", "user.email", "test@example.com")
	runSeed("checkout", "-q", "-b", "main")
	commitDated(t, seed, "first", "2026-01-01T10:00:00Z")
	runSeed("push", "-q", "origin", "main")
	runSeed("checkout", "-q", "-b", "feature")
	commitDated(t, seed, "feature-work", "2026-02-01T10:00:00Z")
	runSeed("push", "-q", "origin", "feature")

	mine, runMine = cloneOf(t, server)
	theirs, runTheirs = cloneOf(t, server)

	inst := &session.Instance{ID: "remote-branches", Name: "remote", Path: mine, Status: session.StatusStopped}
	if err := storage.AddInstance(inst); err != nil {
		t.Fatal(err)
	}
	return &App{storage: storage}, inst.ID, mine, runMine, theirs, runTheirs
}

func remoteBranchNames(list GitRemoteBranchList) []string {
	names := []string{}
	for _, branch := range list.Branches {
		names = append(names, branch.Name)
	}
	return names
}

func listRemoteBranches(t *testing.T, app *App, sessionID, root string) GitRemoteBranchList {
	t.Helper()
	list, err := app.ListGitRemoteBranches(sessionID, -1, root)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

// The remote's branches come newest first, the one the local main tracks
// among them (it is where fetched commits can be read), and origin/HEAD —
// only a pointer to one of the others — left out.
func TestRemoteBranchesListedNewestFirstWithoutHEAD(t *testing.T) {
	app, id, mine, runMine, _, _ := remoteBranchesSetup(t)
	runMine("remote", "set-head", "origin", "main")
	if !strings.Contains(runMine("for-each-ref", "refs/remotes/"), "refs/remotes/origin/HEAD") {
		t.Fatal("the clone has no origin/HEAD to leave out")
	}

	list := listRemoteBranches(t, app, id, mine)
	if !list.Repository {
		t.Fatal("a clone was not read as a repository")
	}
	if got := strings.Join(remoteBranchNames(list), ","); got != "origin/feature,origin/main" {
		t.Fatalf("remote branches = %s, want origin/feature,origin/main", got)
	}
	for _, branch := range list.Branches {
		if branch.Remote != "origin" || branch.Hash == "" || branch.Committed == "" {
			t.Errorf("incomplete entry %+v", branch)
		}
	}
	if list.Truncated {
		t.Error("two branches reported as truncated")
	}
}

// A remote named with a slash is still told apart from its branch's name.
func TestRemoteBranchesKeepASlashedRemoteName(t *testing.T) {
	app, id, mine, runMine, _, _ := remoteBranchesSetup(t)
	server := strings.TrimSpace(runMine("remote", "get-url", "origin"))
	runMine("remote", "add", "team/main", server)
	runMine("fetch", "-q", "team/main")

	list := listRemoteBranches(t, app, id, mine)
	found := false
	for _, branch := range list.Branches {
		if branch.Name == "team/main/feature" {
			found = true
			if branch.Remote != "team/main" {
				t.Errorf("remote of %s = %q, want team/main", branch.Name, branch.Remote)
			}
		}
	}
	if !found {
		t.Fatalf("team/main/feature not listed: %v", remoteBranchNames(list))
	}
}

// A branch pushed by somebody else appears after a fetch, and the time of
// the fetch is told.
func TestFetchBringsNewRemoteBranches(t *testing.T) {
	app, id, mine, _, theirs, runTheirs := remoteBranchesSetup(t)
	runTheirs("checkout", "-q", "-b", "late")
	commitDated(t, theirs, "late-work", "2026-03-01T10:00:00Z")
	runTheirs("push", "-q", "origin", "late")

	before := listRemoteBranches(t, app, id, mine)
	if strings.Contains(strings.Join(remoteBranchNames(before), ","), "origin/late") {
		t.Fatal("origin/late listed before any fetch")
	}
	if before.FetchedAt != "" {
		t.Errorf("a clone never fetched says it fetched at %s", before.FetchedAt)
	}

	results, err := app.FetchGitRemotes(id, -1, mine)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Remote != "origin" || results[0].Error != "" {
		t.Fatalf("fetch results = %+v", results)
	}

	after := listRemoteBranches(t, app, id, mine)
	if names := remoteBranchNames(after); len(names) == 0 || names[0] != "origin/late" {
		t.Fatalf("after the fetch: %v, want origin/late first", names)
	}
	if after.FetchedAt == "" {
		t.Error("the time of the fetch is not told")
	}
}

// A branch deleted on the server is gone from the list after a fetch, rather
// than lingering as if it were still there.
func TestFetchPrunesDeletedBranches(t *testing.T) {
	app, id, mine, _, _, runTheirs := remoteBranchesSetup(t)
	runTheirs("push", "-q", "origin", "--delete", "feature")

	if _, err := app.FetchGitRemotes(id, -1, mine); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(remoteBranchNames(listRemoteBranches(t, app, id, mine)), ","); got != "origin/main" {
		t.Fatalf("after the fetch: %s, want origin/main only", got)
	}
}

// One remote that cannot be reached says so in its own row; the others are
// fetched all the same. "backup" sorts before "origin", so a failure that
// stopped the loop would leave origin unfetched.
func TestFetchFailureIsPerRemote(t *testing.T) {
	app, id, mine, runMine, theirs, runTheirs := remoteBranchesSetup(t)
	runMine("remote", "add", "backup", "file:///nonexistent/asmgr-test-remote")
	runTheirs("checkout", "-q", "-b", "late")
	commitDated(t, theirs, "late-work", "2026-03-01T10:00:00Z")
	runTheirs("push", "-q", "origin", "late")

	results, err := app.FetchGitRemotes(id, -1, mine)
	if err != nil {
		t.Fatal(err)
	}
	byRemote := map[string]string{}
	for _, result := range results {
		byRemote[result.Remote] = result.Error
	}
	if len(results) != 2 {
		t.Fatalf("fetch results = %+v, want one per remote", results)
	}
	if byRemote["backup"] == "" {
		t.Error("the unreachable remote's failure is not told")
	}
	if byRemote["origin"] != "" {
		t.Errorf("origin failed: %s", byRemote["origin"])
	}
	if !strings.Contains(strings.Join(remoteBranchNames(listRemoteBranches(t, app, id, mine)), ","), "origin/late") {
		t.Error("origin was not fetched after the other remote failed")
	}
}

// A remote branch reads like a local one in the history.
func TestHistoryOfARemoteBranch(t *testing.T) {
	_, _, mine, _, _, _ := remoteBranchesSetup(t)
	page, err := getGitHistoryAtPath(mine, "origin/feature", 0)
	if err != nil {
		t.Fatal(err)
	}
	subjects := []string{}
	for _, c := range page.Commits {
		subjects = append(subjects, c.Subject)
	}
	if got := strings.Join(subjects, ","); got != "feature-work,first" {
		t.Fatalf("history of origin/feature = %s", got)
	}
}

// A tab on a server works in a checkout there; the folder of the same name on
// this computer is another one. Nothing of it is listed, and nothing fetched.
func TestRemoteBranchesOfATabOnAServer(t *testing.T) {
	app, id, mine, _, _, _ := remoteBranchesSetup(t)
	inst, err := app.storage.GetInstance(id)
	if err != nil {
		t.Fatal(err)
	}
	inst.ServerID = "server-1"
	if err := app.storage.UpdateInstance(inst); err != nil {
		t.Fatal(err)
	}

	list := listRemoteBranches(t, app, id, mine)
	if list.Repository || len(list.Branches) != 0 {
		t.Errorf("a server tab listed %+v", list)
	}
	if _, err := app.FetchGitRemotes(id, -1, mine); err == nil {
		t.Error("a server tab's folder on this computer was fetched")
	}
}

// Both calls take the root the dialog was opened on and nothing else.
func TestRemoteBranchCallsRejectPathsOutsideTheSession(t *testing.T) {
	app, id, _, _, _, _ := remoteBranchesSetup(t)
	other := t.TempDir()
	if _, err := app.ListGitRemoteBranches(id, -1, other); err == nil {
		t.Error("ListGitRemoteBranches accepted an arbitrary frontend path")
	}
	if _, err := app.FetchGitRemotes(id, -1, other); err == nil {
		t.Error("FetchGitRemotes accepted an arbitrary frontend path")
	}
}
