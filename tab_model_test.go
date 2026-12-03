package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/izll/agent-session-manager-desktop/core/projectgate"
	"github.com/izll/agent-session-manager-desktop/session"
)

// From the app: a tab whose process cannot be seen falls back to its stored
// conversation, and its model is read from that log. The reading itself is
// tested in core/tabmodel; this checks the binding still reaches it.
func TestGetTabModelReadsTheTabsLog(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	t.Setenv("CODEX_HOME", filepath.Join(home, ".codex"))
	write := func(path string, data []byte) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(home, ".claude", "projects", "-work", "conv-1.jsonl"),
		[]byte(`{"type":"assistant","timestamp":"2026-11-30T08:00:00Z","message":{"model":"claude-fable-5-1"}}`+"\n"))
	write(filepath.Join(home, ".codex", "sessions", "2026", "11", "30", "rollout-2026-11-30T08-00-00-codex-1.jsonl"),
		[]byte(`{"timestamp":"2026-11-30T08:00:00Z","type":"turn_context","payload":{"model":"gpt-6.2-sol"}}`+"\n"))

	app := checkpointTestApp(t, &session.Instance{ID: "s", Name: "s", Path: "/work", Agent: session.AgentClaude,
		Status: session.StatusStopped, ResumeSessionID: "conv-1",
		FollowedWindows: []session.FollowedWindow{{ID: "c", Index: 1, Name: "codex", Agent: session.AgentCodex, ResumeSessionID: "codex-1"}}})
	if got := app.GetTabModel("s", 0); got.Model != "claude-fable-5-1" || got.Conversation != "conv-1" {
		t.Errorf("claude tab: %+v", got)
	}
	if got := app.GetTabModel("s", 1); got.Model != "gpt-6.2-sol" {
		t.Errorf("codex tab: %+v", got)
	}
	if got := app.GetTabModel("s", 7); got.Model != "" {
		t.Errorf("no such tab: %+v", got)
	}
}

// How the status bar shows the tab's model: highlighted unless chosen otherwise.
func TestStatusModelDisplaySettingRoundTrip(t *testing.T) {
	storage := guardedTestStorage(t)
	app := &App{storage: storage, projectGate: projectgate.Gate{Locked: true}}
	oldMouse, oldShell := applyRuntimeMouseCopy, applyRuntimeTerminalShell
	applyRuntimeMouseCopy = func(context.Context, bool) {}
	applyRuntimeTerminalShell = func(string) {}
	t.Cleanup(func() { applyRuntimeMouseCopy, applyRuntimeTerminalShell = oldMouse, oldShell })

	for in, want := range map[string]string{"plain": "plain", "off": "off", "": "", "nonsense": ""} {
		if err := app.SaveSettings(SettingsInfo{StatusModelDisplay: in}, ""); err != nil {
			t.Fatal(err)
		}
		if got, _ := app.GetSettings(); got.StatusModelDisplay != want {
			t.Errorf("saved %q, read back %q", in, got.StatusModelDisplay)
		}
	}
	// The effort beside it shows unless hidden.
	for _, hide := range []bool{true, false} {
		if err := app.SaveSettings(SettingsInfo{StatusHideEffort: hide}, ""); err != nil {
			t.Fatal(err)
		}
		if got, _ := app.GetSettings(); got.StatusHideEffort != hide {
			t.Errorf("saved %v, read back %v", hide, got.StatusHideEffort)
		}
	}
}
