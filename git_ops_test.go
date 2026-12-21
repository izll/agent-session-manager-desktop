package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/izll/agent-session-manager-desktop/session"
)

// fakeWorkingTabs makes the guard see these tabs instead of the app's sessions.
func fakeWorkingTabs(t *testing.T, tabs []TabActivity, err error) {
	t.Helper()
	original := workingTabs
	workingTabs = func(context.Context, *App) ([]TabActivity, error) { return tabs, err }
	t.Cleanup(func() { workingTabs = original })
}

// hermeticGit keeps the user's own git configuration — signing, hooks, an
// editor — out of a test's repositories.
func hermeticGit(t *testing.T) {
	t.Helper()
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "gitconfig"))
}

// opsRepo is a fresh repository with one commit on main.
func opsRepo(t *testing.T) (string, func(...string) string) {
	t.Helper()
	hermeticGit(t)
	repo := t.TempDir()
	run := gitRunner(t, repo)
	run("init", "-q", "-b", "main")
	run("config", "user.name", "Test")
	run("config", "user.email", "test@example.com")
	commit(t, run, repo, "first")
	return repo, run
}

func TestGuardRefusesABusyTabInTheWorkTree(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "pkg")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	fakeWorkingTabs(t, []TabActivity{
		{SessionName: "Alpha", TabName: "claude", Dir: sub, Activity: "busy", Readable: true},
		{SessionName: "Beta", TabName: "codex", Dir: root, Activity: "idle", Readable: true},
	}, nil)

	err := (&App{}).guardWorkTree(context.Background(), root)
	if err == nil {
		t.Fatal("a busy agent in the work tree did not stop the operation")
	}
	if !strings.HasPrefix(err.Error(), "error.gitAgentWorking|") {
		t.Fatalf("error = %q, want error.gitAgentWorking|…", err)
	}
	if !strings.Contains(err.Error(), "Alpha › claude (busy)") {
		t.Fatalf("error = %q, does not name the session and tab", err)
	}
	if strings.Contains(err.Error(), "Beta") {
		t.Fatalf("error = %q names an idle tab", err)
	}
}

// An agent stopped at a permission prompt is in the middle of its task, and a
// session of another project in the same folder is as much affected.
func TestGuardCountsWaitingInAnyProject(t *testing.T) {
	root := t.TempDir()
	fakeWorkingTabs(t, []TabActivity{
		{SessionName: "Elsewhere", TabName: "gemini", Dir: root, Activity: "waiting", Readable: true},
	}, nil)

	err := (&App{}).guardWorkTree(context.Background(), root)
	if err == nil || !strings.HasPrefix(err.Error(), "error.gitAgentWorking|") {
		t.Fatalf("error = %v, want error.gitAgentWorking", err)
	}
	if !strings.Contains(err.Error(), "Elsewhere › gemini (waiting)") {
		t.Fatalf("error = %q, does not name the waiting tab", err)
	}
}

func TestGuardIgnoresTabsOutsideTheWorkTree(t *testing.T) {
	root := filepath.FromSlash("/x/repo")
	fakeWorkingTabs(t, []TabActivity{
		{SessionName: "Sibling", TabName: "claude", Dir: filepath.FromSlash("/x/repo2"), Activity: "busy", Readable: true},
		{SessionName: "Parent", TabName: "claude", Dir: filepath.FromSlash("/x"), Activity: "busy", Readable: true},
		{SessionName: "Unreadable", TabName: "claude", Dir: filepath.FromSlash("/y"), Readable: false},
		{SessionName: "Nowhere", TabName: "claude", Dir: "", Activity: "busy", Readable: true},
	}, nil)

	if err := (&App{}).guardWorkTree(context.Background(), root); err != nil {
		t.Fatalf("tabs outside %s stopped the operation: %v", root, err)
	}
}

func TestGuardIgnoresIdleTabs(t *testing.T) {
	root := t.TempDir()
	fakeWorkingTabs(t, []TabActivity{
		{SessionName: "Alpha", TabName: "claude", Dir: root, Activity: "idle", Readable: true},
	}, nil)

	if err := (&App{}).guardWorkTree(context.Background(), root); err != nil {
		t.Fatalf("an idle tab stopped the operation: %v", err)
	}
}

// A running tab whose screen cannot be read may be working: the guard errs on
// the side of the agent's work.
func TestGuardRefusesAnUnreadableTab(t *testing.T) {
	root := t.TempDir()
	fakeWorkingTabs(t, []TabActivity{
		{SessionName: "Alpha", TabName: "codex", Dir: root, Activity: "idle", Readable: false},
	}, nil)

	err := (&App{}).guardWorkTree(context.Background(), root)
	if err == nil {
		t.Fatal("an unreadable tab in the work tree did not stop the operation")
	}
	if err.Error() != "error.gitAgentUnknown|Alpha › codex" {
		t.Fatalf("error = %q, want error.gitAgentUnknown|Alpha › codex", err)
	}
}

// The tab list itself failing is not "nobody is working".
func TestGuardRefusesWhenTheTabsCannotBeListed(t *testing.T) {
	fakeWorkingTabs(t, nil, errors.New("the multiplexer did not answer"))

	err := (&App{}).guardWorkTree(context.Background(), t.TempDir())
	if err == nil || !strings.HasPrefix(err.Error(), "error.gitAgentCheckFailed|") {
		t.Fatalf("error = %v, want error.gitAgentCheckFailed", err)
	}
}

// A repository opened through a symlink is the same work tree as its real
// path, which is what a pane reports.
func TestGuardSeesThroughSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	real := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	fakeWorkingTabs(t, []TabActivity{
		{SessionName: "Alpha", TabName: "claude", Dir: real, Activity: "busy", Readable: true},
	}, nil)

	if err := (&App{}).guardWorkTree(context.Background(), link); err == nil {
		t.Fatal("a busy tab in the real path was not seen through the symlinked root")
	}
}

func TestMergeInProgress(t *testing.T) {
	repo, run := opsRepo(t)
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, "shared.txt"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("base\n")
	run("add", "shared.txt")
	run("commit", "-qm", "base")
	run("switch", "-q", "-c", "other")
	write("other\n")
	run("commit", "-qam", "other")
	run("switch", "-q", "main")
	write("main\n")
	run("commit", "-qam", "main")

	if mergeInProgress(repo) {
		t.Fatal("merge in progress before any merge")
	}
	if out, err := exec.Command("git", "-C", repo, "merge", "--no-edit", "other").CombinedOutput(); err == nil {
		t.Fatalf("the merge did not conflict: %s", out)
	}
	if !mergeInProgress(repo) {
		t.Fatal("a conflicting merge is not reported as in progress")
	}
	run("merge", "--abort")
	if mergeInProgress(repo) {
		t.Fatal("still in progress after merge --abort")
	}
}

// git commit without -m asks for an editor. It must fail at once, not wait for
// one that nobody will ever close — whatever editor the environment names.
func TestRunGitOpNeverWaitsForAnEditor(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the hanging editor is a shell script")
	}
	repo, _ := opsRepo(t)
	hang := filepath.Join(t.TempDir(), "hang.sh")
	if err := os.WriteFile(hang, []byte("#!/bin/sh\nsleep 600\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_EDITOR", hang)
	t.Setenv("VISUAL", hang)
	t.Setenv("EDITOR", hang)
	if err := os.WriteFile(filepath.Join(repo, "staged.txt"), []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitRunner(t, repo)("add", "staged.txt")

	start := time.Now()
	_, err := runGitOp(context.Background(), repo, "commit")
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("a commit with no message succeeded")
	}
	if !strings.HasPrefix(err.Error(), "error.gitOpFailed|") {
		t.Fatalf("error = %q, want error.gitOpFailed|…", err)
	}
	if elapsed > 10*time.Second {
		t.Fatalf("the commit took %s: it waited for the editor", elapsed)
	}
}

// git's own words travel in the detail, without the separator that would cut
// them short in the interface.
func TestRunGitOpFailureCarriesGitsWords(t *testing.T) {
	repo, _ := opsRepo(t)

	_, err := runGitOp(context.Background(), repo, "switch", "--end-of-options", "no|such")
	if err == nil {
		t.Fatal("switching to a branch that does not exist succeeded")
	}
	key, detail, found := strings.Cut(err.Error(), "|")
	if key != "error.gitOpFailed" || !found {
		t.Fatalf("error = %q, want error.gitOpFailed|…", err)
	}
	if strings.Contains(detail, "|") || !strings.Contains(detail, "no¦such") {
		t.Fatalf("detail = %q, want git's message with the separator replaced", detail)
	}
}

func TestRunGitOpReturnsTheOutput(t *testing.T) {
	repo, _ := opsRepo(t)

	output, err := runGitOp(context.Background(), repo, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(output) != "main" {
		t.Fatalf("output = %q, want main", output)
	}
}

func TestGitOpEnvSwitchesThePromptsOff(t *testing.T) {
	env := gitOpEnv([]string{"PATH=/bin", "GIT_EDITOR=vim", "LC_ALL=hu_HU.UTF-8", "GIT_TERMINAL_PROMPT=1"})
	want := map[string]string{
		"PATH": "/bin", "GIT_EDITOR": "true", "LC_ALL": "C",
		"GIT_TERMINAL_PROMPT": "0", "GIT_MERGE_AUTOEDIT": "no",
	}
	seen := map[string]int{}
	for _, entry := range env {
		name, value, _ := strings.Cut(entry, "=")
		seen[name]++
		if expected, ok := want[name]; ok && value != expected {
			t.Errorf("%s=%s, want %s", name, value, expected)
		}
	}
	for name := range want {
		if seen[name] != 1 {
			t.Errorf("%s appears %d times", name, seen[name])
		}
	}
}

func TestGitOpLimit(t *testing.T) {
	if got := gitOpLimit([]string{"commit", "-m", "x"}); got != 60*time.Second {
		t.Errorf("commit limit = %s, want 60s", got)
	}
	if got := gitOpLimit([]string{"switch", "main"}); got != 30*time.Second {
		t.Errorf("switch limit = %s, want 30s", got)
	}
}

// The listing every tab is found from: session, window, whether it is the
// session's own window, and where its pane is.
func TestParseLiveWindows(t *testing.T) {
	output := "s1\t0\t1\t/work/a\ns1\t2\t\t/work/b\ns2\t1\t\t\ngarbage\n\ns3\tx\t\t/y\n"
	live := parseLiveWindows(output)
	if len(live) != 2 {
		t.Fatalf("sessions = %v, want s1 and s2", live)
	}
	if w := live["s1"][0]; !w.main || w.path != "/work/a" {
		t.Errorf("s1:0 = %+v", w)
	}
	if w := live["s1"][2]; w.main || w.path != "/work/b" {
		t.Errorf("s1:2 = %+v", w)
	}
	if _, ok := live["s2"][1]; !ok {
		t.Errorf("s2:1 missing")
	}
}

// Only agent tabs whose window is running on this computer are read.
func TestAgentTabsOf(t *testing.T) {
	dir := t.TempDir()
	inst := &session.Instance{
		Name: "Alpha", Path: dir, Agent: session.AgentClaude,
		FollowedWindows: []session.FollowedWindow{
			{Index: 1, Agent: session.AgentCodex, Name: "codex"},
			{Index: 2, Agent: session.AgentTerminal, Name: "shell"},
			{Index: 3, Agent: session.AgentGemini, Name: "stopped", Stopped: true},
			{Index: 4, Agent: session.AgentGemini, Name: "not running"},
			{Index: 5, Agent: session.AgentTerminal, Name: "build", RunCommand: "make"},
			{Index: 6, Agent: session.AgentClaude, Name: "remote", ServerID: "srv"},
			{Index: 7, Agent: session.AgentClaude, Name: "elsewhere", WorkDir: "/configured"},
		},
	}
	live := map[int]liveWindow{
		0: {main: true, path: dir}, 1: {}, 2: {}, 3: {}, 5: {}, 6: {}, 7: {path: "/gone/away"},
	}
	tabs := agentTabsOf(inst, live)
	got := map[string]string{}
	for _, tab := range tabs {
		got[tab.name] = tab.dir
	}
	want := map[string]string{"claude": dir, "codex": dir, "elsewhere": "/configured"}
	if len(got) != len(want) {
		t.Fatalf("tabs = %v, want %v", got, want)
	}
	for name, wantDir := range want {
		if got[name] != wantDir {
			t.Errorf("%s dir = %q, want %q (all: %v)", name, got[name], wantDir, got)
		}
	}
}

// Without a marker the main window is the running one no followed tab claims.
func TestAgentTabsOfFindsAnUnmarkedMainWindow(t *testing.T) {
	inst := &session.Instance{
		Name: "Alpha", Path: t.TempDir(), Agent: session.AgentTerminal,
		FollowedWindows: []session.FollowedWindow{{Index: 1, Agent: session.AgentCodex, Name: "codex"}},
	}
	tabs := agentTabsOf(inst, map[int]liveWindow{3: {}, 1: {}})
	if len(tabs) != 1 || tabs[0].name != "codex" {
		t.Fatalf("tabs = %+v, want only codex (the main window is a terminal)", tabs)
	}

	inst.Agent = session.AgentClaude
	tabs = agentTabsOf(inst, map[int]liveWindow{3: {}, 1: {}})
	if len(tabs) != 2 || tabs[0].index != 3 {
		t.Fatalf("tabs = %+v, want window 3 as the main tab, then codex", tabs)
	}
}

// fakeTmux answers the guard's multiplexer calls: the window listing, the
// snapshot (nothing) and each tab's screen (busy). No test reads real tmux.
func fakeTmux(t *testing.T, listing string, listErr error) {
	t.Helper()
	list, snapshot, read := listLiveWindowsOutput, snapshotLocalWindows, readTabActivity
	listLiveWindowsOutput = func(context.Context) ([]byte, error) { return []byte(listing), listErr }
	snapshotLocalWindows = func(context.Context, []*session.Instance) {}
	readTabActivity = func(context.Context, *session.Instance, int) (session.SessionActivity, bool) {
		return session.ActivityBusy, true
	}
	t.Cleanup(func() { listLiveWindowsOutput, snapshotLocalWindows, readTabActivity = list, snapshot, read })
}

// storeSession adds a stopped session working in dir to a project of storage.
func storeSession(t *testing.T, storage *session.Storage, projectID, id, dir string) {
	t.Helper()
	if err := storage.SetActiveProject(projectID); err != nil {
		t.Fatal(err)
	}
	inst := &session.Instance{ID: id, Name: id, Path: dir, Agent: session.AgentClaude, Status: session.StatusStopped}
	if err := storage.AddInstance(inst); err != nil {
		t.Fatal(err)
	}
}

// The guard reaches every project's sessions and those in none, not only the
// active project's; a session the multiplexer does not run is not read.
func TestWorkingTabsCoverEveryProject(t *testing.T) {
	storage := guardedTestStorage(t)
	alpha, err := storage.AddProject("Alpha")
	if err != nil {
		t.Fatal(err)
	}
	beta, err := storage.AddProject("Beta")
	if err != nil {
		t.Fatal(err)
	}
	dirs := map[string]string{"loose": t.TempDir(), "in-alpha": t.TempDir(), "in-beta": t.TempDir(), "stopped": t.TempDir()}
	storeSession(t, storage, "", "loose", dirs["loose"])
	storeSession(t, storage, alpha.ID, "in-alpha", dirs["in-alpha"])
	storeSession(t, storage, beta.ID, "in-beta", dirs["in-beta"])
	storeSession(t, storage, beta.ID, "stopped", dirs["stopped"])
	if err := storage.SetActiveProject(alpha.ID); err != nil {
		t.Fatal(err)
	}
	var listing strings.Builder
	for _, id := range []string{"loose", "in-alpha", "in-beta"} {
		listing.WriteString(id + "\t0\t1\t" + dirs[id] + "\n")
	}
	listing.WriteString("not-ours\t0\t1\t/elsewhere\n")
	fakeTmux(t, listing.String(), nil)

	tabs, err := (&App{storage: storage}).localWorkingTabs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]TabActivity{}
	for _, tab := range tabs {
		got[tab.SessionName] = tab
	}
	if len(got) != 3 || len(tabs) != 3 {
		t.Fatalf("tabs = %+v, want loose, in-alpha and in-beta once each", tabs)
	}
	for _, id := range []string{"loose", "in-alpha", "in-beta"} {
		tab, ok := got[id]
		if !ok {
			t.Fatalf("%s was not read (tabs: %+v)", id, tabs)
		}
		if tab.Dir != dirs[id] || tab.Activity != "busy" || !tab.Readable {
			t.Errorf("%s = %+v, want busy in %s", id, tab, dirs[id])
		}
	}
}

// A listing that fails is "nobody works" only when the multiplexer clearly
// says no server runs; anything else is not knowing, and refuses.
func TestWorkingTabsRefuseAnUnclearListingFailure(t *testing.T) {
	storage := guardedTestStorage(t)
	app := &App{storage: storage}

	fakeTmux(t, "", errors.New("exit status 1"))
	if _, err := app.localWorkingTabs(context.Background()); err == nil {
		t.Fatal("a failed listing was taken for nobody working")
	}
	if err := app.guardWorkTree(context.Background(), t.TempDir()); err == nil ||
		!strings.HasPrefix(err.Error(), "error.gitAgentCheckFailed|") {
		t.Fatalf("guard error = %v, want error.gitAgentCheckFailed", err)
	}

	for _, stderr := range []string{
		"no server running on /tmp/tmux-1000/default\n",
		"error connecting to /tmp/tmux-1000/default (No such file or directory)\n",
	} {
		fakeTmux(t, "", &exec.ExitError{Stderr: []byte(stderr)})
		if tabs, err := app.localWorkingTabs(context.Background()); err != nil || len(tabs) != 0 {
			t.Errorf("%q: tabs = %+v, err = %v; want none and no error", stderr, tabs, err)
		}
	}
}

// A project whose sessions cannot be loaded may hold the working agent.
func TestWorkingTabsRefuseAProjectThatCannotBeLoaded(t *testing.T) {
	storage := guardedTestStorage(t)
	broken, err := storage.AddProject("Broken")
	if err != nil {
		t.Fatal(err)
	}
	storeSession(t, storage, broken.ID, "inside", t.TempDir())
	if err := storage.SetActiveProject(""); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(os.Getenv("HOME"), ".config", "agent-session-manager-desktop", "projects", broken.ID, "sessions.json")
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("the project's sessions file is not where expected: %v", err)
	}
	if err := os.WriteFile(file, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	app := &App{storage: storage}

	if _, err := app.instancesOfEveryProject(); err == nil {
		t.Fatal("a project that could not be loaded was left out silently")
	}
	fakeTmux(t, "inside\t0\t1\t/x\n", nil)
	if err := app.guardWorkTree(context.Background(), t.TempDir()); err == nil ||
		!strings.HasPrefix(err.Error(), "error.gitAgentCheckFailed|") {
		t.Fatalf("guard error = %v, want error.gitAgentCheckFailed", err)
	}
}

// A commit that runs out of time is stopped the way git can clean up after:
// asked first, killed only if it does not go. Killed outright, it left
// .git/index.lock behind, and every git command after it failed.
func TestATimedOutCommitLeavesNoIndexLock(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the hook is a shell script")
	}
	repo, run := opsRepo(t)
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run("add", "a.txt")
	run("commit", "-qm", "a")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("a changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	hook := filepath.Join(repo, ".git", "hooks", "pre-commit")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\nsleep 30\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	limit := gitOpCommitTimeout
	gitOpCommitTimeout = time.Second
	t.Cleanup(func() { gitOpCommitTimeout = limit })

	start := time.Now()
	// --only, as the Diff view commits: git holds the index locked while the
	// hook runs.
	_, err := runGitOp(context.Background(), repo, "commit", "--only", "-m", "slow hook", "--", "a.txt")
	if err == nil || !strings.Contains(err.Error(), "stopped after") {
		t.Fatalf("err = %v, want the time limit's", err)
	}
	if elapsed := time.Since(start); elapsed > 20*time.Second {
		t.Fatalf("stopping took %s", elapsed)
	}
	locks, _ := filepath.Glob(filepath.Join(repo, ".git", "*.lock"))
	if len(locks) > 0 {
		t.Fatalf("locks left behind: %v", locks)
	}
}
