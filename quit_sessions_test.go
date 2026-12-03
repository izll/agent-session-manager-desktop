package main

import (
	"context"
	"github.com/izll/agent-session-manager-desktop/core/projectgate"
	"slices"
	"testing"
)

// A project another live window holds is that window's to close.
func TestProjectsToCloseOnQuit(t *testing.T) {
	locks := map[string]int{"mine": 100, "theirs": 200}
	locked := func(id string) (bool, int) {
		pid, ok := locks[id]
		return ok, pid
	}
	got := projectsToCloseOnQuit([]string{"", "mine", "theirs", "free"}, locked, 100)
	if !slices.Equal(got, []string{"", "mine", "free"}) {
		t.Fatalf("got %v", got)
	}
}

// Every close is held for the window to ask, until the answer has been given: the
// window decides what to ask, so the close itself never stops anything.
func TestEveryCloseIsHeldUntilAnswered(t *testing.T) {
	quitConfirmed.Store(false)
	t.Cleanup(func() { quitConfirmed.Store(false) })
	app := &App{storage: guardedTestStorage(t)}
	if !app.beforeClose(headlessContext(context.Background())) {
		t.Fatal("a close went through unasked")
	}
	quitConfirmed.Store(true)
	if app.beforeClose(headlessContext(context.Background())) {
		t.Fatal("an answered close was held again")
	}
}

func TestQuitStopsSessionsSettingRoundTrip(t *testing.T) {
	storage := guardedTestStorage(t)
	app := &App{storage: storage, projectGate: projectgate.Gate{Locked: true}}
	oldMouse, oldShell := applyRuntimeMouseCopy, applyRuntimeTerminalShell
	applyRuntimeMouseCopy = func(context.Context, bool) {}
	applyRuntimeTerminalShell = func(string) {}
	t.Cleanup(func() { applyRuntimeMouseCopy, applyRuntimeTerminalShell = oldMouse, oldShell })

	if got, _ := app.GetSettings(); got.QuitStopsSessions != "" {
		t.Fatalf("default = %q, want asking", got.QuitStopsSessions)
	}
	for _, mode := range []string{"stop", "keep", ""} {
		if err := app.SaveSettings(SettingsInfo{QuitStopsSessions: mode}, ""); err != nil {
			t.Fatal(err)
		}
		if got, _ := app.GetSettings(); got.QuitStopsSessions != mode {
			t.Errorf("saved %q, read back %q", mode, got.QuitStopsSessions)
		}
	}
}
