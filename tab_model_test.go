package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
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

// The effort an answer was made with is logged beside it; one set since, with /effort,
// is the newer word, as a /model switch is for the model.
func TestTheEffortIsTheLastWordToo(t *testing.T) {
	answer := `{"type":"assistant","timestamp":"2026-12-02T09:00:00Z","effort":"high","message":{"model":"claude-opus-5-5"}}`
	got, _ := latestClaudeModel(jsonl(answer))
	if got.Model != "claude-opus-5-5" || got.Effort != "high" {
		t.Fatalf("an answer: %+v", got)
	}
	got, _ = latestClaudeModel(jsonl(answer,
		`{"type":"user","timestamp":"2026-12-02T09:05:00Z","message":{"role":"user","content":"<local-command-stdout>Set effort level to max (this session only): Maximum capability with deepest reasoning</local-command-stdout>"}}`))
	if got.Model != "claude-opus-5-5" || got.Effort != "max" {
		t.Fatalf("after /effort: %+v", got)
	}
	got, _ = latestClaudeModel(jsonl(answer,
		`{"type":"user","timestamp":"2026-12-02T09:05:00Z","message":{"role":"user","content":"<local-command-stdout>Effort level set to auto</local-command-stdout>"}}`))
	if got.Effort != "auto" {
		t.Fatalf("auto: %+v", got)
	}
	// A model switch after the answer: its effort is still the answer's.
	got, _ = latestClaudeModel(jsonl(answer,
		`{"type":"user","timestamp":"2026-12-02T09:06:00Z","message":{"role":"user","content":"<local-command-stdout>Set model to `+"`Fable 5`"+`</local-command-stdout>"}}`))
	if got.Model != "Fable 5" || !got.Switched || got.Effort != "high" {
		t.Fatalf("a model switch: %+v", got)
	}
	// A log from before efforts were logged: no effort, and the model as before.
	got, _ = latestClaudeModel(jsonl(`{"type":"assistant","timestamp":"2026-12-02T09:00:00Z","message":{"model":"claude-opus-4-8"}}`))
	if got.Model != "claude-opus-4-8" || got.Effort != "" {
		t.Fatalf("an old log: %+v", got)
	}
}

// Some versions log the switched-to name in bold, with the terminal's own codes.
func TestSwitchedModelNameWithoutTerminalCodes(t *testing.T) {
	got, ok := switchedModelName("<local-command-stdout>Set model to \x1b[1mFable 5\x1b[22m and saved as your default for new sessions</local-command-stdout>")
	if !ok || got != "Fable 5" {
		t.Fatalf("got %q, %v", got, ok)
	}
}

func TestTheLatestCodexEffort(t *testing.T) {
	got, _ := latestCodexModel(jsonl(
		`{"timestamp":"2026-12-02T14:11:00Z","type":"turn_context","payload":{"model":"gpt-6.2-sol","effort":"medium"}}`,
		`{"timestamp":"2026-12-02T14:12:00Z","type":"turn_context","payload":{"model":"gpt-6.2-sol","effort":"high"}}`,
	))
	if got.Model != "gpt-6.2-sol" || got.Effort != "high" {
		t.Fatalf("got %+v", got)
	}
}

// Codex names its model and effort only at a turn's start, and one turn can write
// megabytes after it: the last turn's start is found however far back it is, and the
// log is not read in full again each time — only what was added since.
func TestACodexTurnStartFarBackIsFound(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rollout-x.jsonl")
	filler := `{"timestamp":"2026-12-02T14:12:00Z","type":"response_item","payload":{"type":"message","content":"` + strings.Repeat("x", 1000) + `"}}` + "\n"
	log := `{"timestamp":"2026-12-02T14:11:00Z","type":"turn_context","payload":{"model":"gpt-6.2-sol","effort":"high"}}` + "\n" +
		strings.Repeat(filler, int(modelLogTail/1000)+500)
	if err := os.WriteFile(path, []byte(log), 0o600); err != nil {
		t.Fatal(err)
	}
	codexModels.Delete(path)
	if got := readCodexModel(path); got.Model != "gpt-6.2-sol" || got.Effort != "high" {
		t.Fatalf("far back: %+v", got)
	}
	// A new turn added: read from where it was left.
	file, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	file.WriteString(`{"timestamp":"2026-12-02T14:20:00Z","type":"turn_context","payload":{"model":"gpt-6.2-sol","effort":"low"}}` + "\n")
	file.Close()
	if got := readCodexModel(path); got.Effort != "low" {
		t.Fatalf("after a new turn: %+v", got)
	}
	if kept, _ := codexModels.Load(path); kept.(codexModelRead).offset != int64(len(log))+int64(len(`{"timestamp":"2026-12-02T14:20:00Z","type":"turn_context","payload":{"model":"gpt-6.2-sol","effort":"low"}}`+"\n")) {
		t.Fatalf("not read up to the end: %+v", kept)
	}
}
