//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/izll/agent-session-manager-desktop/core/ideapi"
	"github.com/izll/agent-session-manager-desktop/session"
)

// A session with everything the dialog has, on the test's own multiplexer: started in
// its own checkout, with its arguments, in its group.
func TestASessionIsComposedFromTheIDE(t *testing.T) {
	app := ideTestApp(t)
	appTestTmux(t)
	started := fakeAgent(t, "aider")
	b := newRecordingIDE(app)
	repo := gitBranchListRepo(t)
	group, err := b.NewGroup(ideP, "Work")
	if err != nil {
		t.Fatal(err)
	}
	made, err := b.ComposeSession(ideP, ideapi.NewSession{Name: "api", Path: repo, Agent: "aider", ExtraArgs: "--model 'a b'",
		Yolo: true, Worktree: true, Branch: "feature/x", GroupID: group.ID})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.StopSession(made.ID, "") })
	if !made.Running || made.GroupID != group.ID || sameFolder(made.Path, repo) {
		t.Fatalf("%+v", made)
	}
	if branch := strings.TrimSpace(dashboardGit(t, made.Path, "branch", "--show-current")); branch != "feature/x" {
		t.Errorf("on %s", branch)
	}
	eventually(t, "not started as asked: "+started(), func() bool {
		return strings.Contains(started(), "--yes") && strings.Contains(started(), "--model a b")
	})

	custom, err := b.ComposeSession(ideP, ideapi.NewSession{Path: repo, Agent: "custom", Command: "cat -v"})
	if err != nil || custom.Name != filepath.Base(repo) || !custom.Running {
		t.Fatalf("%+v, %v", custom, err)
	}
	t.Cleanup(func() { _ = app.StopSession(custom.ID, "") })
	no := false
	if idle, err := b.ComposeSession(ideP, ideapi.NewSession{Name: "later", Path: repo, Agent: "terminal", Start: &no}); err != nil || idle.Running {
		t.Fatalf("%+v, %v", idle, err)
	}
}

// A session that was made but did not start is in the window's list, and said to be.
func TestASessionThatDoesNotStartIsTold(t *testing.T) {
	app := ideTestApp(t)
	appTestTmux(t)
	b := newRecordingIDE(app)
	dir := t.TempDir()
	_, err := b.makeSession(ideP, "", "", nil, func(pid string) (string, error) {
		info, err := app.CreateSession("api", dir, "terminal", false, "", pid)
		if err != nil {
			return "", err
		}
		// Gone between the two.
		return info.ID, app.storage.RemoveInstance(info.ID)
	})
	if !refusedWith(err, 409) || !strings.Contains(err.Error(), "made, but did not start") || len(b.emitted()) != 1 {
		t.Fatalf("%v, the window was told %v", err, b.emitted())
	}
}

// A tab with the dialog's options: its folder, its arguments, its own checkout, the
// conversation it goes on with.
func TestATabIsComposedFromTheIDE(t *testing.T) {
	app := ideTestApp(t)
	tmux := appTestTmux(t)
	started := fakeAgent(t, "claude")
	b := newRecordingIDE(app)
	repo, other := gitBranchListRepo(t), resolvedTempDir(t)
	created, err := b.NewSession(ideP, "api", repo, "terminal")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.StopSession(created.ID, "") })
	record := func(index int) *session.FollowedWindow {
		inst, err := app.storage.GetInstance(created.ID)
		if err != nil {
			t.Fatal(err)
		}
		return inst.GetFollowedWindowRecord(index)
	}

	shell, err := b.ComposeTab(ideP, created.ID, ideapi.NewTab{Agent: "terminal", Folder: other})
	if err != nil || shell.Name != "Terminal" || shell.State != "idle" {
		t.Fatalf("%+v, %v", shell, err)
	}
	inst, _ := app.storage.GetInstance(created.ID)
	if at := tmux("display-message", "-p", "-t", inst.TmuxSessionName()+":"+strconv.Itoa(shell.Index), "#{pane_start_path}"); !sameFolder(at, other) {
		t.Errorf("started in %s", at)
	}

	const conversation = "33333333-3333-4333-8333-333333333333"
	folder := session.GetClaudeProjectDir(repo)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	line := `{"type":"user","sessionId":"` + conversation + `","cwd":"` + repo + `","message":{"role":"user","content":"hi"}}` + "\n"
	if err := os.WriteFile(filepath.Join(folder, conversation+".jsonl"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	resumed, err := b.ComposeTab(ideP, created.ID, ideapi.NewTab{Agent: "claude", Name: "go on", ExtraArgs: "--verbose", ResumeID: conversation})
	if err != nil || resumed.Name != "go on" || resumed.Agent != "claude" {
		t.Fatalf("%+v, %v", resumed, err)
	}
	eventually(t, "not on the conversation: "+started(), func() bool { return strings.Contains(started(), "--resume "+conversation+" --verbose") })
	if fw := record(resumed.Index); fw.WorkDir != "" || fw.ExtraArgs != "--verbose" {
		t.Errorf("%+v", fw)
	}

	apart, err := b.ComposeTab(ideP, created.ID, ideapi.NewTab{Agent: "custom", Command: "cat", Name: "apart", Worktree: true, Branch: "side"})
	if err != nil {
		t.Fatal(err)
	}
	if fw := record(apart.Index); fw.WorktreeBranch != "side" || fw.CustomCommand != "cat" || sameFolder(fw.WorktreeDir, repo) {
		t.Errorf("%+v", fw)
	}
	folders, err := b.DiffFolders(ideP, created.ID, apart.Index)
	if err != nil || len(folders) != 2 || folders[0].Kind != "tab" || folders[0].Branch != "side" || folders[1].Branch != "main" {
		t.Errorf("%+v, %v", folders, err)
	}

	for name, req := range map[string]ideapi.NewTab{
		"a terminal's worktree": {Agent: "terminal", Worktree: true},
		"no repository":         {Agent: "claude", Worktree: true, Folder: other},
		"no conversation":       {Agent: "claude", ResumeID: "44444444-4444-4444-8444-444444444444"},
		"no command":            {Agent: "custom"},
		"no folder":             {Agent: "claude", Folder: filepath.Join(other, "gone")},
	} {
		if _, err := b.ComposeTab(ideP, created.ID, req); !refusedWith(err, 400) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A running tab into another session, out into a new one, and a session into another.
func TestTabsMoveBetweenSessionsFromTheIDE(t *testing.T) {
	app := ideTestApp(t)
	tmux := appTestTmux(t)
	b := newRecordingIDE(app)
	one, err := b.NewSession(ideP, "one", t.TempDir(), "terminal")
	if err != nil {
		t.Fatal(err)
	}
	two, err := b.NewSession(ideP, "two", t.TempDir(), "terminal")
	if err != nil {
		t.Fatal(err)
	}
	tab, err := b.NewTab(ideP, one.ID, "terminal", "sh")
	if err != nil {
		t.Fatal(err)
	}
	pid := func(id string, index int) string {
		inst, err := app.storage.GetInstance(id)
		if err != nil {
			t.Fatal(err)
		}
		return tmux("display-message", "-p", "-t", inst.TmuxSessionName()+":"+strconv.Itoa(index), "#{pane_pid}")
	}
	process := pid(one.ID, tab.Index)
	before := len(b.emitted())
	moved, err := b.MoveTab(ideP, one.ID, tab.Index, ideapi.TabMove{Target: ideapi.MoveToSession, SessionID: two.ID})
	if err != nil || moved.SessionID != two.ID || moved.SessionName != "two" || moved.TabsMoved != 1 || pid(two.ID, moved.Index) != process {
		t.Fatalf("%+v, %v", moved, err)
	}
	apart, err := b.MoveTab(ideP, two.ID, moved.Index, ideapi.TabMove{Target: ideapi.MoveToNew, Name: "apart"})
	if err != nil || apart.SessionName != "apart" || pid(apart.SessionID, apart.Index) != process {
		t.Fatalf("%+v, %v", apart, err)
	}
	if targets, err := b.MergeTargets(ideP, apart.SessionID); err != nil || len(targets) != 2 || targets[0].Refusal != "" {
		t.Fatalf("%+v, %v", targets, err)
	}
	merged, err := b.MergeSession(ideP, apart.SessionID, one.ID)
	if err != nil || merged.SessionID != one.ID || merged.TabsMoved != 1 || pid(one.ID, merged.Index) != process {
		t.Fatalf("%+v, %v", merged, err)
	}
	if snapshot, _ := b.Snapshot(ideP); len(snapshot.Sessions) != 2 || len(snapshot.Sessions[0].Tabs) != 2 {
		t.Errorf("%+v", snapshot.Sessions)
	}
	if events := b.emitted()[before:]; len(events) != 3 {
		t.Errorf("the window was told %v", events)
	}
}
