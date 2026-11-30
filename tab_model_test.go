package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"asmgr-desktop/session"
)

func jsonl(lines ...string) []byte {
	out := ""
	for _, line := range lines {
		out += line + "\n"
	}
	return []byte(out)
}

// The model is the last thing the log says about it: the last answer's, or a /model
// switch after it — seen on pedexpert, switched three minutes after its last answer.
func TestTheLatestClaudeModelIsTheLastWord(t *testing.T) {
	log := jsonl(
		`{"type":"assistant","timestamp":"2026-11-30T09:22:07Z","message":{"model":"claude-opus-4-8","role":"assistant"}}`,
		`{"type":"user","timestamp":"2026-11-30T09:25:32Z","message":{"role":"user","content":"<local-command-stdout>Set model to `+"`Opus 5.5`"+` and saved as your default for new sessions</local-command-stdout>"}}`,
	)
	got, ok := latestClaudeModel(log)
	if !ok || got.Model != "Opus 5.5" || !got.Switched || got.At != "2026-11-30T09:25:32Z" {
		t.Fatalf("after a switch: %+v, %v", got, ok)
	}
	got, ok = latestClaudeModel(log[:len(jsonl(`{"type":"assistant","timestamp":"2026-11-30T09:22:07Z","message":{"model":"claude-opus-4-8","role":"assistant"}}`))])
	if !ok || got.Model != "claude-opus-4-8" || got.Switched {
		t.Fatalf("an answer: %+v, %v", got, ok)
	}
}

// A spawned agent's answers are in the same log, often on another model; the tab's is
// the main thread's. Nor is a synthetic answer one.
func TestSubagentAndSyntheticAnswersAreNotTheTabsModel(t *testing.T) {
	got, ok := latestClaudeModel(jsonl(
		`{"type":"assistant","timestamp":"2026-11-30T09:00:00Z","message":{"model":"claude-opus-5-5"}}`,
		`{"type":"assistant","isSidechain":true,"timestamp":"2026-11-30T09:01:00Z","message":{"model":"claude-haiku-5-5"}}`,
		`{"type":"assistant","timestamp":"2026-11-30T09:02:00Z","message":{"model":"<synthetic>"}}`,
		`not json at all`,
	))
	if !ok || got.Model != "claude-opus-5-5" {
		t.Fatalf("got %+v, %v", got, ok)
	}
	if _, ok := latestClaudeModel(jsonl(`{"type":"user","message":{"content":"hello"}}`)); ok {
		t.Fatal("a log with no answer named a model")
	}
}

func TestSwitchedModelName(t *testing.T) {
	for in, want := range map[string]string{
		"<local-command-stdout>Set model to `Opus 5.5` and saved as your default for new sessions</local-command-stdout>": "Opus 5.5",
		"<local-command-stdout>Set model to sonnet (claude-sonnet-5-5)</local-command-stdout>":                            "sonnet (claude-sonnet-5-5)",
	} {
		if got, ok := switchedModelName(in); !ok || got != want {
			t.Errorf("%q: %q, %v", in, got, ok)
		}
	}
	if _, ok := switchedModelName("<local-command-stdout>Kept model as Opus 5.5</local-command-stdout>"); ok {
		t.Error("not a switch")
	}
}

func TestTheLatestCodexModel(t *testing.T) {
	got, ok := latestCodexModel(jsonl(
		`{"timestamp":"2026-11-29T16:40:00Z","type":"turn_context","payload":{"model":"gpt-6.1-sol"}}`,
		`{"timestamp":"2026-11-29T16:47:00Z","type":"turn_context","payload":{"model":"gpt-6.2-sol"}}`,
		`{"timestamp":"2026-11-29T16:48:00Z","type":"event_msg","payload":{"type":"token_count"}}`,
	))
	if !ok || got.Model != "gpt-6.2-sol" || got.At != "2026-11-29T16:47:00Z" {
		t.Fatalf("got %+v, %v", got, ok)
	}
}

// After /resume the process is on another conversation than the one stored: the live
// process under the tab's pane says which.
func TestTheConversationOfAPaneIsItsLiveProcesss(t *testing.T) {
	processes := []claudeProcess{{pid: 300, conversationID: "elsewhere"}, {pid: 210, conversationID: "resumed"}}
	parent := map[int]int{210: 200, 200: 100, 300: 1}
	if got := conversationOfPane(100, processes, parent); got != "resumed" {
		t.Fatalf("got %q", got)
	}
	if got := conversationOfPane(999, processes, parent); got != "" {
		t.Fatalf("no process under the pane: %q", got)
	}
}

// From the app: a tab whose process cannot be seen falls back to its stored
// conversation, and its model is read from that log.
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
	write(filepath.Join(home, ".claude", "projects", "-work", "conv-1.jsonl"), jsonl(
		`{"type":"assistant","timestamp":"2026-11-30T08:00:00Z","message":{"model":"claude-fable-5-1"}}`))
	write(filepath.Join(home, ".codex", "sessions", "2026", "11", "30", "rollout-2026-11-30T08-00-00-codex-1.jsonl"), jsonl(
		`{"timestamp":"2026-11-30T08:00:00Z","type":"turn_context","payload":{"model":"gpt-6.2-sol"}}`))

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
	app := &App{storage: storage, projectLocked: true}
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
}
