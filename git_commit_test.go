package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/izll/agent-session-manager-desktop/session"
)

// committedFiles lists the paths a commit changed against its first parent.
func committedFiles(run func(...string) string, rev string) []string {
	out := strings.TrimSpace(run("diff-tree", "--no-commit-id", "--name-only", "-r", "--root", rev))
	if out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}

func stagedNames(run func(...string) string) string {
	return strings.TrimSpace(run("diff", "--cached", "--name-only"))
}

// One file ticked while another was staged by hand: the commit holds the
// ticked one alone, and the other is still staged afterwards, uncommitted.
func TestCommitOnlyTheTickedFiles(t *testing.T) {
	repo, run := opsRepo(t)
	writeRepoFile(t, repo, "a.txt", "a\n")
	writeRepoFile(t, repo, "b.txt", "b\n")
	run("add", "a.txt", "b.txt")
	run("commit", "-qm", "base")
	writeRepoFile(t, repo, "a.txt", "a changed\n")
	writeRepoFile(t, repo, "b.txt", "b changed\n")
	run("add", "b.txt")

	result, err := gitCommitAtPath(syncCtx(t), repo, "only a", []string{"a.txt"}, false, false)
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	if result.Hash != headOf(run, "HEAD") {
		t.Fatalf("hash = %q, HEAD is %q", result.Hash, headOf(run, "HEAD"))
	}
	if got := committedFiles(run, "HEAD"); len(got) != 1 || got[0] != "a.txt" {
		t.Fatalf("the commit changed %v, want a.txt alone", got)
	}
	if got := stagedNames(run); got != "b.txt" {
		t.Fatalf("staged after the commit = %q, want b.txt still staged", got)
	}
	if got := strings.TrimSpace(run("show", "HEAD:b.txt")); got != "b" {
		t.Fatalf("b.txt in the commit = %q, want the old text", got)
	}
}

func TestCommitAddsATickedNewFile(t *testing.T) {
	repo, run := opsRepo(t)
	writeRepoFile(t, repo, "dir/new file.txt", "new\n")
	writeRepoFile(t, repo, "left.txt", "not ticked\n")

	if _, err := gitCommitAtPath(syncCtx(t), repo, "add it", []string{"dir/new file.txt"}, false, false); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if got := committedFiles(run, "HEAD"); len(got) != 1 || got[0] != "dir/new file.txt" {
		t.Fatalf("the commit changed %v, want the new file alone", got)
	}
	if out := run("status", "--porcelain"); !strings.Contains(out, "?? left.txt") {
		t.Fatalf("the unticked new file is no longer untracked: %q", out)
	}
}

// A path is a path, not a pattern: a file named "*.txt" does not commit every
// text file.
func TestCommitTakesPathsLiterally(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows file names cannot hold *")
	}
	repo, run := opsRepo(t)
	writeRepoFile(t, repo, "*.txt", "star\n")
	writeRepoFile(t, repo, "other.txt", "other\n")

	if _, err := gitCommitAtPath(syncCtx(t), repo, "star", []string{"*.txt"}, false, false); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if got := committedFiles(run, "HEAD"); len(got) != 1 || got[0] != "*.txt" {
		t.Fatalf("the commit changed %v, want *.txt alone", got)
	}
}

// The list's paths are the repository's, wherever in it the tab works.
func TestCommitFromASubfolderUsesTheRepositoryPaths(t *testing.T) {
	repo, run := opsRepo(t)
	writeRepoFile(t, repo, "pkg/inner.txt", "inner\n")
	writeRepoFile(t, repo, "top.txt", "top\n")

	if _, err := gitCommitAtPath(syncCtx(t), filepath.Join(repo, "pkg"), "both", []string{"pkg/inner.txt", "top.txt"}, false, false); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if got := committedFiles(run, "HEAD"); len(got) != 2 {
		t.Fatalf("the commit changed %v, want both files", got)
	}
}

func TestCommitRefusesAnEmptyMessage(t *testing.T) {
	repo, run := opsRepo(t)
	before := headOf(run, "HEAD")
	writeRepoFile(t, repo, "a.txt", "a\n")

	for _, message := range []string{"", "  \n\t"} {
		_, err := gitCommitAtPath(syncCtx(t), repo, message, []string{"a.txt"}, false, false)
		if err == nil || err.Error() != "error.gitCommitNoMessage" {
			t.Fatalf("message %q: err = %v, want error.gitCommitNoMessage", message, err)
		}
	}
	if _, err := gitCommitAtPath(syncCtx(t), repo, "files?", nil, false, false); err == nil || err.Error() != "error.gitCommitNoFiles" {
		t.Fatalf("no paths: err = %v, want error.gitCommitNoFiles", err)
	}
	if headOf(run, "HEAD") != before {
		t.Fatal("a refused commit made a commit")
	}
}

// A hook that refuses: git's words come back, and the index is as it was —
// the hand-staged file still staged, the ticked new file not left behind in it.
func TestAFailedCommitLeavesTheIndexAsItWas(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the hook is a shell script")
	}
	repo, run := opsRepo(t)
	writeRepoFile(t, repo, "a.txt", "a\n")
	run("add", "a.txt")
	run("commit", "-qm", "base")
	writeRepoFile(t, repo, "a.txt", "a changed\n")
	writeRepoFile(t, repo, "staged.txt", "staged\n")
	run("add", "staged.txt")
	writeRepoFile(t, repo, "fresh.txt", "fresh\n")
	hook := filepath.Join(repo, ".git", "hooks", "pre-commit")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\necho 'lint says no' >&2\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	before := run("ls-files", "--stage")
	head := headOf(run, "HEAD")

	_, err := gitCommitAtPath(syncCtx(t), repo, "refused", []string{"a.txt", "fresh.txt"}, false, false)
	if err == nil {
		t.Fatal("the hook's refusal was not reported")
	}
	if !strings.HasPrefix(err.Error(), "error.gitOpFailed|") || !strings.Contains(err.Error(), "lint says no") {
		t.Fatalf("err = %q, want git's (the hook's) words", err)
	}
	if headOf(run, "HEAD") != head {
		t.Fatal("a commit was made despite the hook")
	}
	if after := run("ls-files", "--stage"); after != before {
		t.Fatalf("the index changed:\nbefore %q\nafter  %q", before, after)
	}
	if out := run("status", "--porcelain"); !strings.Contains(out, "?? fresh.txt") {
		t.Fatalf("the new file was left staged: %q", out)
	}
}

// commitTestMerge leaves repo in a merge of "other" into main that stopped on
// shared.txt.
func commitTestMerge(t *testing.T, repo string, run func(...string) string) {
	t.Helper()
	writeRepoFile(t, repo, "shared.txt", "base\n")
	run("add", "shared.txt")
	run("commit", "-qm", "base")
	run("switch", "-q", "-c", "other")
	writeRepoFile(t, repo, "shared.txt", "other\n")
	run("commit", "-qam", "other")
	run("switch", "-q", "main")
	writeRepoFile(t, repo, "shared.txt", "main\n")
	run("commit", "-qam", "main")
	if out, err := exec.Command("git", "-C", repo, "merge", "--no-edit", "other").CombinedOutput(); err == nil {
		t.Fatalf("the merge did not conflict: %s", out)
	}
}

func TestCommitDuringAMergeConcludesIt(t *testing.T) {
	repo, run := opsRepo(t)
	commitTestMerge(t, repo, run)
	writeRepoFile(t, repo, "shared.txt", "resolved\n")
	run("add", "shared.txt")

	// The paths are ignored: a merge is concluded whole.
	result, err := gitCommitAtPath(syncCtx(t), repo, "merge other", []string{"nothing-ticked.txt"}, true, false)
	if err != nil {
		t.Fatalf("commit merge: %v", err)
	}
	parents := strings.Fields(run("rev-list", "--parents", "-n", "1", "HEAD"))
	if len(parents) != 3 {
		t.Fatalf("HEAD has %d parents, want a merge commit with 2", len(parents)-1)
	}
	if result.Hash != parents[0] {
		t.Fatalf("hash = %q, HEAD is %q", result.Hash, parents[0])
	}
	if mergeInProgress(repo) {
		t.Fatal("the merge is still in progress")
	}
	if got := strings.TrimSpace(run("log", "-1", "--format=%s")); got != "merge other" {
		t.Fatalf("message = %q", got)
	}
}

func TestCommitDuringAMergeRefusesWhileConflicted(t *testing.T) {
	repo, run := opsRepo(t)
	commitTestMerge(t, repo, run)
	head := headOf(run, "HEAD")

	_, err := gitCommitAtPath(syncCtx(t), repo, "too early", nil, true, false)
	if err == nil || !strings.HasPrefix(err.Error(), "error.gitMergeConflicts|") || !strings.Contains(err.Error(), "shared.txt") {
		t.Fatalf("err = %v, want error.gitMergeConflicts naming shared.txt", err)
	}
	if headOf(run, "HEAD") != head || !mergeInProgress(repo) {
		t.Fatal("the refused commit changed the merge")
	}

	state, err := gitCommitStateAtPath(syncCtx(t), repo)
	if err != nil {
		t.Fatal(err)
	}
	if !state.Merging || len(state.Conflicts) != 1 || state.Conflicts[0] != "shared.txt" {
		t.Fatalf("state = %+v, want merging with shared.txt conflicted", state)
	}
}

func TestCommitAndPushPushes(t *testing.T) {
	hermeticGit(t)
	server := unpushedServer(t)
	repo, run := cloneOf(t, server)
	writeRepoFile(t, repo, "a.txt", "pushed with the commit\n")

	result, err := gitCommitAtPath(syncCtx(t), repo, "and push", []string{"a.txt"}, false, true)
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	if !result.Pushed || result.PushError != "" {
		t.Fatalf("result = %+v, want pushed", result)
	}
	remote := strings.TrimSpace(gitRunner(t, server)("rev-parse", "HEAD"))
	if remote != result.Hash || headOf(run, "HEAD") != result.Hash {
		t.Fatalf("the server is at %s, the commit is %s", remote, result.Hash)
	}
}

// Behind its upstream: the push is not tried — it would be refused — and the
// commit stays.
func TestCommitAndPushWhenBehindKeepsTheCommit(t *testing.T) {
	hermeticGit(t)
	mine, runMine, theirs, runTheirs := syncPair(t)
	commit(t, runTheirs, theirs, "theirs")
	runTheirs("push", "-q", "origin", "HEAD")
	runMine("fetch", "-q")
	serverHead := headOf(runMine, "@{u}")
	writeRepoFile(t, mine, "mine.txt", "mine\n")

	result, err := gitCommitAtPath(syncCtx(t), mine, "mine", []string{"mine.txt"}, false, true)
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	if result.Pushed || result.PushError != "error.gitBehind" {
		t.Fatalf("result = %+v, want not pushed, error.gitBehind", result)
	}
	if result.Hash == "" || headOf(runMine, "HEAD") != result.Hash {
		t.Fatal("the commit was not kept")
	}
	if headOf(runMine, "@{u}") != serverHead {
		t.Fatal("something was pushed")
	}
}

func TestCommitAndPushWithoutUpstream(t *testing.T) {
	repo, _ := opsRepo(t)
	writeRepoFile(t, repo, "a.txt", "a\n")

	result, err := gitCommitAtPath(syncCtx(t), repo, "local", []string{"a.txt"}, false, true)
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	if result.Pushed || result.PushError != "error.gitNoUpstream" || result.Hash == "" {
		t.Fatalf("result = %+v, want committed, not pushed, error.gitNoUpstream", result)
	}
}

// A commit is not a rewrite of anyone's files: a busy agent in the same
// repository does not stop it.
func TestCommitIsNotStoppedByAWorkingAgent(t *testing.T) {
	repo, run := opsRepo(t)
	repo, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	fakeWorkingTabs(t, []TabActivity{
		{SessionName: "Busy", TabName: "claude", Dir: repo, Activity: "busy", Readable: true},
	}, nil)
	app := checkpointTestApp(t, &session.Instance{ID: "c", Name: "c", Path: repo, Status: session.StatusStopped})
	writeRepoFile(t, repo, "a.txt", "a\n")
	before := headOf(run, "HEAD")

	result, err := app.GitCommit("c", -1, repo, app.storage.GetActiveProjectID(), "under a busy agent", []string{"a.txt"}, false, false)
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	if result.Hash == before || headOf(run, "HEAD") != result.Hash {
		t.Fatal("no commit was made")
	}
}

func TestGitCommitRefusesARootThatIsNotTheTabs(t *testing.T) {
	repo, run := opsRepo(t)
	other, _ := opsRepo(t)
	app := checkpointTestApp(t, &session.Instance{ID: "c", Name: "c", Path: repo, Status: session.StatusStopped})
	writeRepoFile(t, other, "a.txt", "a\n")
	before := headOf(run, "HEAD")

	if _, err := app.GitCommit("c", -1, other, app.storage.GetActiveProjectID(), "elsewhere", []string{"a.txt"}, false, false); err == nil {
		t.Fatal("a commit in a folder that is not the tab's was accepted")
	}
	if headOf(run, "HEAD") != before {
		t.Fatal("a commit was made")
	}
}

func TestCommitStateOutsideAMerge(t *testing.T) {
	repo, _ := opsRepo(t)
	state, err := gitCommitStateAtPath(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	if state.Merging || len(state.Conflicts) != 0 {
		t.Fatalf("state = %+v, want no merge", state)
	}
}

// A file moved: ticking its new path with the old one commits the whole move,
// not an added copy beside a deletion left behind.
func TestCommitATickedRenameMovesTheFile(t *testing.T) {
	repo, run := opsRepo(t)
	writeRepoFile(t, repo, "old.txt", "moving\n")
	run("add", "old.txt")
	run("commit", "-qm", "base")
	if err := os.Rename(filepath.Join(repo, "old.txt"), filepath.Join(repo, "new.txt")); err != nil {
		t.Fatal(err)
	}

	if _, err := gitCommitAtPath(syncCtx(t), repo, "move", []string{"new.txt", "old.txt"}, false, false); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if out := strings.TrimSpace(run("status", "--porcelain")); out != "" {
		t.Fatalf("left uncommitted: %q", out)
	}
	if got := strings.TrimSpace(run("ls-tree", "--name-only", "HEAD")); got != "first.txt\nnew.txt" {
		t.Fatalf("HEAD holds %q", got)
	}
}

// The commit is made in the mode the box showed, or not at all: ticks sent
// into a merge would be ignored, a merge commit asked for with none in
// progress would commit every change.
func TestCommitRefusesAModeTheRepositoryIsNotIn(t *testing.T) {
	repo, run := opsRepo(t)
	writeRepoFile(t, repo, "a.txt", "a\n")
	writeRepoFile(t, repo, "b.txt", "b\n")
	head := headOf(run, "HEAD")
	_, err := gitCommitAtPath(syncCtx(t), repo, "merge?", []string{"a.txt"}, true, false)
	if err == nil || err.Error() != "error.gitCommitModeChanged" {
		t.Fatalf("merge commit with no merge: error = %v, want error.gitCommitModeChanged", err)
	}
	if headOf(run, "HEAD") != head {
		t.Fatal("a commit was made")
	}

	merging, runMerging := opsRepo(t)
	commitTestMerge(t, merging, runMerging)
	writeRepoFile(t, merging, "shared.txt", "resolved\n")
	runMerging("add", "shared.txt")
	head = headOf(runMerging, "HEAD")
	_, err = gitCommitAtPath(syncCtx(t), merging, "ticked", []string{"shared.txt"}, false, false)
	if err == nil || err.Error() != "error.gitCommitModeChanged" {
		t.Fatalf("ticked files during a merge: error = %v, want error.gitCommitModeChanged", err)
	}
	if headOf(runMerging, "HEAD") != head || !mergeInProgress(merging) {
		t.Fatal("the merge was concluded with ticks it ignores")
	}
}

// What someone else staged while the commit was being made stays staged when
// it fails: putting the index back touches the commit's own paths only.
func TestAFailedCommitKeepsWhatOthersStaged(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the hooks are shell scripts")
	}
	repo, run := opsRepo(t)
	writeRepoFile(t, repo, "a.txt", "a\n")
	writeRepoFile(t, repo, "other.txt", "other\n")
	run("add", "a.txt", "other.txt")
	run("commit", "-qm", "base")
	writeRepoFile(t, repo, "a.txt", "a changed\n")
	writeRepoFile(t, repo, "other.txt", "other changed\n")
	writeRepoFile(t, repo, "fresh.txt", "fresh\n")
	hooks := filepath.Join(repo, ".git", "hooks")
	if err := os.WriteFile(filepath.Join(hooks, "pre-commit"), []byte("#!/bin/sh\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	// Someone — an agent — stages other.txt the first moment it can, which
	// is after the commit's own first touch of the index.
	marker := filepath.Join(repo, ".git", "other-staged")
	stager := "#!/bin/sh\n[ -n \"$STAGING\" ] && exit 0\n[ -e " + marker + " ] && exit 0\n" +
		"STAGING=1 git add other.txt && touch " + marker + "\n"
	if err := os.WriteFile(filepath.Join(hooks, "post-index-change"), []byte(stager), 0o700); err != nil {
		t.Fatal(err)
	}

	if _, err := gitCommitAtPath(syncCtx(t), repo, "refused", []string{"a.txt", "fresh.txt"}, false, false); err == nil {
		t.Fatal("the hook's refusal was not reported")
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("other.txt was never staged during the commit; the test did not test anything")
	}
	if got := stagedNames(run); got != "other.txt" {
		t.Fatalf("staged after the failed commit = %q, want other.txt alone", got)
	}
}
