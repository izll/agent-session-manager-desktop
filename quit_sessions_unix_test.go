//go:build !windows

package main

import (
	"strings"
	"testing"

	"github.com/izll/agent-session-manager-desktop/session"
)

// Stopped on quit, a session comes back as it would after a reboot — even with the
// multiplexer still running for the user's own sessions, which is what would
// otherwise read as "ended on its own" and drop it.
func TestQuitStopsLocalSessionsSoTheyAreOfferedAgain(t *testing.T) {
	app, tmux, _ := backgroundTestApp(t)
	if _, err := tmux("new-session", "-d", "-s", "users-own", "sleep 60"); err != nil {
		t.Fatal(err)
	}
	if plan := app.QuitPlan(); plan.Running != 1 || plan.Mode != "" {
		t.Fatalf("plan before = %+v", plan)
	}

	if stopped := app.stopSessionsForQuit(); stopped != 1 {
		t.Fatalf("stopped = %d", stopped)
	}

	sessions, _ := tmux("list-sessions", "-F", "#{session_name}")
	if strings.Contains(string(sessions), "cmds") || !strings.Contains(string(sessions), "users-own") {
		t.Fatalf("sessions after = %q", sessions)
	}
	if saved, _ := app.storage.GetInstance("cmds"); saved.Status != session.StatusStopped {
		t.Errorf("status = %v", saved.Status)
	}
	work, err := app.GetInterruptedWork()
	if err != nil || len(work.Sessions) != 1 || work.Sessions[0].ID != "cmds" {
		t.Fatalf("offered after the quit: %+v, %v", work, err)
	}
	if app.runningForQuit() != 0 {
		t.Error("still counted as running")
	}
}

// A server's sessions are not this machine's to stop: a reboot here leaves them
// running too.
func TestQuitLeavesServerSessionsAlone(t *testing.T) {
	app, tmux, _ := backgroundTestApp(t)
	remote := &session.Instance{ID: "far", Name: "far", Path: "/srv", ServerID: "srv1", Status: session.StatusRunning}
	if err := app.storage.AddInstance(remote); err != nil {
		t.Fatal(err)
	}
	// The same name running here must not make it this computer's.
	if _, err := tmux("new-session", "-d", "-s", remote.TmuxSessionName(), "sleep 60"); err != nil {
		t.Fatal(err)
	}
	if got := app.runningForQuit(); got != 1 {
		t.Fatalf("running = %d, want only the local one", got)
	}
	app.stopSessionsForQuit()
	if saved, _ := app.storage.GetInstance("far"); saved.Status != session.StatusRunning {
		t.Errorf("the server's session was touched: %v", saved.Status)
	}
}
