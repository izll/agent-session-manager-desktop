package main

import (
	"context"
	"github.com/izll/agent-session-manager-desktop/core/projectgate"
	"strings"
	"testing"
)

// The sidebar filter is remembered like the sort order is: through the
// settings, so it survives a restart.
func TestSidebarFilterSettingsRoundTrip(t *testing.T) {
	storage := guardedTestStorage(t)
	app := &App{storage: storage, projectGate: projectgate.Gate{Locked: true}}

	oldMouse, oldShell := applyRuntimeMouseCopy, applyRuntimeTerminalShell
	applyRuntimeMouseCopy = func(context.Context, bool) {}
	applyRuntimeTerminalShell = func(string) {}
	t.Cleanup(func() { applyRuntimeMouseCopy, applyRuntimeTerminalShell = oldMouse, oldShell })

	for _, tc := range []struct {
		hide       bool
		days, want int
	}{
		{true, 7, 7},
		{false, 1, 1},
		{true, 30, 30},
		{false, 0, 0},
		// Not a choice the menu offers: stored as no window rather than as a
		// filter nobody can see or turn off.
		{true, 3, 0},
		{false, -1, 0},
	} {
		if err := app.SaveSettings(SettingsInfo{SidebarHideInactive: tc.hide, SidebarActiveWithinDays: tc.days}, ""); err != nil {
			t.Fatal(err)
		}
		got, err := app.GetSettings()
		if err != nil {
			t.Fatal(err)
		}
		if got.SidebarHideInactive != tc.hide || got.SidebarActiveWithinDays != tc.want {
			t.Errorf("saved hide=%v days=%d, read back hide=%v days=%d (want days=%d)",
				tc.hide, tc.days, got.SidebarHideInactive, got.SidebarActiveWithinDays, tc.want)
		}
	}
}

// The folded favourites section is remembered the same way, and saving another
// setting does not unfold it.
func TestFavoritesCollapsedSettingsRoundTrip(t *testing.T) {
	storage := guardedTestStorage(t)
	app := &App{storage: storage, projectGate: projectgate.Gate{Locked: true}}

	oldMouse, oldShell := applyRuntimeMouseCopy, applyRuntimeTerminalShell
	applyRuntimeMouseCopy = func(context.Context, bool) {}
	applyRuntimeTerminalShell = func(string) {}
	t.Cleanup(func() { applyRuntimeMouseCopy, applyRuntimeTerminalShell = oldMouse, oldShell })

	fresh, err := app.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if fresh.FavoritesCollapsed {
		t.Fatal("the favourites section starts folded; it should start open")
	}
	for _, collapsed := range []bool{true, false, true} {
		if err := app.SaveSettings(SettingsInfo{FavoritesCollapsed: collapsed, SortByActivity: true}, ""); err != nil {
			t.Fatal(err)
		}
		got, err := app.GetSettings()
		if err != nil {
			t.Fatal(err)
		}
		if got.FavoritesCollapsed != collapsed {
			t.Errorf("saved favoritesCollapsed=%v, read back %v", collapsed, got.FavoritesCollapsed)
		}
	}
}

// Copying cleans Claude Code's wrap and margin unless asked not to: off by default,
// so settings saved before the option keep the cleaning, and remembered when on.
func TestCopyKeepLayoutSettingRoundTrip(t *testing.T) {
	storage := guardedTestStorage(t)
	app := &App{storage: storage, projectGate: projectgate.Gate{Locked: true}}

	oldMouse, oldShell := applyRuntimeMouseCopy, applyRuntimeTerminalShell
	applyRuntimeMouseCopy = func(context.Context, bool) {}
	applyRuntimeTerminalShell = func(string) {}
	t.Cleanup(func() { applyRuntimeMouseCopy, applyRuntimeTerminalShell = oldMouse, oldShell })

	if got, err := app.GetSettings(); err != nil || got.TerminalCopyKeepLayout {
		t.Fatalf("default: %v, %v", got.TerminalCopyKeepLayout, err)
	}
	for _, keep := range []bool{true, false} {
		if err := app.SaveSettings(SettingsInfo{TerminalCopyKeepLayout: keep}, ""); err != nil {
			t.Fatal(err)
		}
		if got, _ := app.GetSettings(); got.TerminalCopyKeepLayout != keep {
			t.Errorf("saved %v, read back %v", keep, got.TerminalCopyKeepLayout)
		}
	}
}

// Which agents' tabs are cleaned: Claude and Codex until chosen otherwise, and an
// empty choice stays empty rather than falling back to them.
func TestCopyCleanAgentsSettingRoundTrip(t *testing.T) {
	storage := guardedTestStorage(t)
	app := &App{storage: storage, projectGate: projectgate.Gate{Locked: true}}

	oldMouse, oldShell := applyRuntimeMouseCopy, applyRuntimeTerminalShell
	applyRuntimeMouseCopy = func(context.Context, bool) {}
	applyRuntimeTerminalShell = func(string) {}
	t.Cleanup(func() { applyRuntimeMouseCopy, applyRuntimeTerminalShell = oldMouse, oldShell })

	got, err := app.GetSettings()
	if err != nil || strings.Join(got.TerminalCopyCleanAgents, ",") != "claude,codex" {
		t.Fatalf("default: %v, %v", got.TerminalCopyCleanAgents, err)
	}
	for _, agents := range [][]string{{"gemini"}, {}, {"claude", "aider"}} {
		if err := app.SaveSettings(SettingsInfo{TerminalCopyCleanAgents: agents}, ""); err != nil {
			t.Fatal(err)
		}
		got, _ := app.GetSettings()
		if got.TerminalCopyCleanAgents == nil || strings.Join(got.TerminalCopyCleanAgents, ",") != strings.Join(agents, ",") {
			t.Errorf("saved %v, read back %v", agents, got.TerminalCopyCleanAgents)
		}
	}
}
