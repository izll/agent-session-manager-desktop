//go:build !windows

package actions

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/izll/agent-session-manager-desktop/core/projectgate"
	"github.com/izll/agent-session-manager-desktop/session"
)

// privateTmux points the session package at a tmux server of this test's own,
// so nothing here reaches the user's sessions. It returns a way to ask it.
func privateTmux(t *testing.T) func(args ...string) (string, error) {
	t.Helper()
	real, err := exec.LookPath("tmux")
	if err != nil {
		t.Skip("tmux is not installed")
	}
	dir := t.TempDir()
	shim := filepath.Join(dir, "tmux")
	script := "#!/bin/sh\nexec '" + real + "' -S '" + filepath.Join(dir, "s") + "' -f /dev/null \"$@\"\n"
	if err := os.WriteFile(shim, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	previous := session.TmuxBinary()
	t.Setenv("TMUX", "")
	session.SetTmuxBinary(shim)
	t.Cleanup(func() {
		_ = exec.Command(shim, "kill-server").Run()
		session.SetTmuxBinary(previous)
	})
	return func(args ...string) (string, error) {
		output, err := exec.Command(shim, args...).CombinedOutput()
		return strings.TrimSpace(string(output)), err
	}
}

// testDeps is a store under a home of this test's own, owned by a gate that
// admits its mutations, so nothing here reaches the user's configuration.
func testDeps(t *testing.T) (Deps, *projectgate.Gate) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("SHELL", "/bin/sh")
	storage, err := session.NewStorage()
	if err != nil {
		t.Fatal(err)
	}
	gate := &projectgate.Gate{Locked: true}
	active := func() (string, bool) { return storage.GetActiveProjectID(), true }
	return Deps{Storage: storage, Begin: GateBegin(gate, active)}, gate
}

// What the IDE does with a session, start to finish, against a real
// multiplexer: the store and tmux agree after every step.
func TestASessionsLifecycle(t *testing.T) {
	tmux := privateTmux(t)
	deps, _ := testDeps(t)
	var stopped []string
	deps.SessionStopped = func(_, sessionID string) { stopped = append(stopped, sessionID) }
	project := deps.Storage.GetActiveProjectID()

	inst, err := CreateSession(deps, NewSession{Name: "work", Path: t.TempDir(), Agent: session.AgentTerminal}, project)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := deps.Storage.GetInstance(inst.ID); err != nil {
		t.Fatalf("the created session was not stored: %v", err)
	}
	if _, err := tmux("has-session", "-t", inst.TmuxSessionName()); err == nil {
		t.Fatal("creating a session started it")
	}

	if err := StartSession(deps, inst.ID, project); err != nil {
		t.Fatal(err)
	}
	if _, err := tmux("has-session", "-t", inst.TmuxSessionName()); err != nil {
		t.Fatalf("the started session is not running: %v", err)
	}

	tab, err := CreateTab(deps, NewTab{SessionID: inst.ID, Name: "logs"}, project)
	if err != nil {
		t.Fatal(err)
	}
	if name, err := tmux("display-message", "-p", "-t", inst.TmuxSessionName()+":"+strconv.Itoa(tab), "#{window_name}"); err != nil || name != "logs" {
		t.Fatalf("the new tab's window: %q, %v", name, err)
	}
	if err := RenameTab(deps, inst.ID, tab, "build", project); err != nil {
		t.Fatal(err)
	}
	stored, _ := deps.Storage.GetInstance(inst.ID)
	if record := stored.GetFollowedWindowRecord(tab); record == nil || record.Name != "build" {
		t.Fatalf("the renamed tab in the store: %+v", record)
	}
	if name, _ := tmux("display-message", "-p", "-t", inst.TmuxSessionName()+":"+strconv.Itoa(tab), "#{window_name}"); name != "build" {
		t.Fatalf("the renamed tab in tmux: %q", name)
	}

	if err := CloseTab(deps, inst.ID, tab, project); err != nil {
		t.Fatal(err)
	}
	stored, _ = deps.Storage.GetInstance(inst.ID)
	if stored.GetFollowedWindowRecord(tab) != nil {
		t.Fatal("the closed tab is still stored")
	}

	if err := RenameSession(deps, inst.ID, "renamed", project); err != nil {
		t.Fatal(err)
	}
	if err := StopSession(deps, inst.ID, project); err != nil {
		t.Fatal(err)
	}
	if _, err := tmux("has-session", "-t", inst.TmuxSessionName()); err == nil {
		t.Error("the stopped session still runs")
	}
	if len(stopped) != 1 || stopped[0] != inst.ID {
		t.Errorf("the owner was not told of the stop: %v", stopped)
	}
	stored, _ = deps.Storage.GetInstance(inst.ID)
	if stored.Name != "renamed" || stored.Status == session.StatusRunning {
		t.Errorf("stored after stop: name %q status %v", stored.Name, stored.Status)
	}
}

// A process that does not own the project, or a request made for another
// project, changes nothing.
func TestActionsPassTheGate(t *testing.T) {
	deps, gate := testDeps(t)
	inst := &session.Instance{ID: "s1", Name: "before", Path: t.TempDir(), Status: session.StatusStopped}
	if err := deps.Storage.AddInstance(inst); err != nil {
		t.Fatal(err)
	}
	if err := RenameSession(deps, "s1", "elsewhere", "another-project"); err == nil {
		t.Error("a rename meant for another project landed in this one")
	}
	gate.Locked = false
	if err := RenameSession(deps, "s1", "observer", deps.Storage.GetActiveProjectID()); err == nil {
		t.Error("an observer renamed the owner's session")
	}
	if stored, _ := deps.Storage.GetInstance("s1"); stored.Name != "before" {
		t.Errorf("name = %q", stored.Name)
	}
}

// A tab on a server needs a connection the caller makes; without one it would
// be made against this computer's multiplexer.
func TestARemoteTabNeedsARoute(t *testing.T) {
	deps := Deps{Begin: func(string) (func(), error) {
		t.Fatal("refused only after taking the gate")
		return nil, nil
	}}
	if _, err := CreateTab(deps, NewTab{SessionID: "s1", ServerID: "srv"}, ""); !errors.Is(err, ErrRemoteTab) {
		t.Fatalf("err = %v", err)
	}
}
