package tabmodel

import (
	"database/sql"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/izll/agent-session-manager-desktop/session"
	"github.com/izll/agent-session-manager-desktop/tokenusage"

	_ "modernc.org/sqlite"
)

// useAgentDirs points Gemini's and Cursor's directories at a test's own.
func useAgentDirs(t *testing.T, dirs agentDirs) {
	t.Helper()
	saved := otherAgentDirs
	otherAgentDirs = func() agentDirs { return dirs }
	t.Cleanup(func() { otherAgentDirs = saved })
}

func writeFile(t *testing.T, path string, data []byte, modTime time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if !modTime.IsZero() {
		if err := os.Chtimes(path, modTime, modTime); err != nil {
			t.Fatal(err)
		}
	}
}

// Gemini's .jsonl holds whole messages, "$set" rewrites of the message list and
// "$patch" updates to messages already written; the last answer's model is the
// tab's, in whichever shape it came.
func TestTheLatestGeminiModel(t *testing.T) {
	got, ok := latestGeminiModel(jsonl(
		`{"sessionId":"g","projectHash":"x","startTime":"2026-12-01T10:00:00Z"}`,
		`{"id":"a1","timestamp":"2026-12-01T10:00:05Z","type":"gemini","content":"hi","model":"gemini-3-pro-preview"}`,
		`{"id":"u2","timestamp":"2026-12-01T10:01:00Z","type":"user","content":"more"}`,
		`{"$set":{"lastUpdated":"2026-12-01T10:01:00Z"}}`,
	))
	if !ok || got.Model != "gemini-3-pro-preview" || got.At != "2026-12-01T10:00:05Z" || got.Effort != "" {
		t.Fatalf("a message line: %+v, %v", got, ok)
	}
	got, ok = latestGeminiModel(jsonl(
		`{"id":"a1","timestamp":"2026-12-01T10:00:05Z","type":"gemini","content":"hi","model":"gemini-3-pro-preview"}`,
		`{"$set":{"messages":[{"id":"u1","type":"user","content":"x"},{"id":"a2","timestamp":"2026-12-01T10:02:00Z","type":"gemini","model":"gemini-3-flash-preview"},{"id":"i3","type":"info","content":"ok"}]}}`,
	))
	if !ok || got.Model != "gemini-3-flash-preview" || got.At != "2026-12-01T10:02:00Z" {
		t.Fatalf("a $set of messages: %+v, %v", got, ok)
	}
	got, ok = latestGeminiModel(jsonl(
		`{"id":"a1","timestamp":"2026-12-01T10:00:05Z","type":"gemini","content":"hi","model":"gemini-3-pro-preview"}`,
		`{"$patch":{"updates":[{"id":"a1","content":"hi again"},{"id":"a1","model":"gemini-3-flash-lite"}]}}`,
		`{"$patch":{"updates":[{"id":"u1","content":"edited"}]}}`,
	))
	if !ok || got.Model != "gemini-3-flash-lite" {
		t.Fatalf("a $patch: %+v, %v", got, ok)
	}
	if _, ok := latestGeminiModel(jsonl(
		`{"sessionId":"g"}`,
		`{"id":"u1","type":"user","content":"the word \"model\" in a prompt"}`,
		`not json`,
	)); ok {
		t.Fatal("a chat with no answer named a model")
	}
}

// The old whole-file chat (session-*.json) names the model the same way.
func TestTheLatestGeminiModelInAWholeFileChat(t *testing.T) {
	got, ok := latestGeminiModelInChat([]byte(`{
  "sessionId": "g",
  "messages": [
    {"id": "a1", "timestamp": "2026-09-01T10:00:00Z", "type": "gemini", "model": "gemini-2.5-pro"},
    {"id": "a2", "timestamp": "2026-09-01T10:05:00Z", "type": "gemini", "model": "gemini-3-flash-preview"},
    {"id": "u3", "timestamp": "2026-09-01T10:06:00Z", "type": "user", "content": "x"}
  ]
}`))
	if !ok || got.Model != "gemini-3-flash-preview" || got.At != "2026-09-01T10:05:00Z" {
		t.Fatalf("got %+v, %v", got, ok)
	}
}

// Cursor names its model with the effort on the end; the badge shows them apart.
// "default" is Cursor's auto.
func TestCursorModelNameAndEffort(t *testing.T) {
	for in, want := range map[string][2]string{
		"cursor-grok-4.5-high":        {"cursor-grok-4.5", "high"},
		"gpt-5.6-sol-medium":          {"gpt-5.6-sol", "medium"},
		"gpt-5.6-sol-xhigh":           {"gpt-5.6-sol", "xhigh"},
		"claude-opus-5-thinking-high": {"claude-opus-5-thinking", "high"},
		"claude-opus-5-thinking-max":  {"claude-opus-5-thinking", "max"},
		"gpt-5.6-low":                 {"gpt-5.6", "low"},
		"composer-2.5-fast":           {"composer-2.5-fast", ""},
		"claude-sonnet-5-thinking":    {"claude-sonnet-5-thinking", ""},
		"default":                     {"auto", ""},
		"high":                        {"high", ""},
	} {
		model, effort := cursorModelAndEffort(in)
		if model != want[0] || effort != want[1] {
			t.Errorf("%q: %q, %q; want %q, %q", in, model, effort, want[0], want[1])
		}
	}
}

// seedCursorStore makes a store as cursor-agent keeps it: JSON and binary blobs
// with no time on them, and the chat's metadata hex-encoded under "0".
func seedCursorStore(t *testing.T, path string, meta string, blobs ...[]byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, stmt := range []string{
		`PRAGMA journal_mode=WAL`,
		`CREATE TABLE blobs (id TEXT PRIMARY KEY, data BLOB)`,
		`CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT)`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO meta VALUES ('0', ?)`, hex.EncodeToString([]byte(meta))); err != nil {
		t.Fatal(err)
	}
	for i, blob := range blobs {
		if _, err := db.Exec(`INSERT INTO blobs VALUES (?, ?)`, strings.Repeat("b", i+1), blob); err != nil {
			t.Fatal(err)
		}
	}
}

func cursorAnswer(model string) []byte {
	return []byte(`{"role":"assistant","content":[{"type":"reasoning","text":"…","providerOptions":{"cursor":{"modelName":"` +
		model + `"}}},{"type":"text","text":"done"}],"id":"1","providerOptions":{"cursor":{"modelProviderMessageId":"m"}}}`)
}

// The last answer's model is the highest row that names one: blobs have no time.
// Binary blobs and answers without a model are passed over.
func TestTheLatestCursorModel(t *testing.T) {
	path := filepath.Join(t.TempDir(), "store.db")
	seedCursorStore(t, path, `{"agentId":"c","lastUsedModel":"default"}`,
		cursorAnswer("gpt-5.6-sol-medium"),
		[]byte(`{"role":"user","content":"hi"}`),
		cursorAnswer("cursor-grok-4.5-high"),
		[]byte("\x0a\x20\x9c\xe3binary \"modelName\":\"not-this\""),
		[]byte(`{"role":"tool","content":[]}`),
	)
	got := readCursorModel(path)
	if got.Model != "cursor-grok-4.5" || got.Effort != "high" {
		t.Fatalf("got %+v", got)
	}

	// No answer yet: what the chat was last set to, and "default" is auto.
	empty := filepath.Join(t.TempDir(), "store.db")
	seedCursorStore(t, empty, `{"agentId":"c","lastUsedModel":"default"}`, []byte(`{"role":"user","content":"hi"}`))
	if got := readCursorModel(empty); got.Model != "auto" || got.Effort != "" {
		t.Fatalf("only the default known: %+v", got)
	}
}

// The store is cursor-agent's own, open while it runs: it is read through a
// connection that cannot write, and nothing about it changes by being read.
func TestTheCursorStoreIsOnlyRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "store.db")
	seedCursorStore(t, path, `{"lastUsedModel":"default"}`, cursorAnswer("gpt-5.6-sol-medium"))
	db, err := sql.Open("sqlite", readOnlyStoreDSN(path))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`INSERT INTO meta VALUES ('x', 'y')`); err == nil {
		t.Fatal("a write went through the read-only connection")
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := readCursorModel(path); got.Model != "gpt-5.6-sol" {
		t.Fatalf("got %+v", got)
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatal("reading the store changed it")
	}
}

// A store that is not a database, or not there, reads as no model: never a crash.
func TestABrokenCursorStoreHasNoModel(t *testing.T) {
	dir := t.TempDir()
	broken := filepath.Join(dir, "store.db")
	writeFile(t, broken, []byte("not a database at all"), time.Time{})
	if got := readCursorModel(broken); got.Model != "" {
		t.Fatalf("broken: %+v", got)
	}
	if got := readCursorModel(filepath.Join(dir, "missing", "store.db")); got.Model != "" {
		t.Fatalf("missing: %+v", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "missing")); !os.IsNotExist(err) {
		t.Fatal("reading a missing store created something")
	}
}

// A long Gemini turn can write more than the tail after its answer: the answer is
// still found, from further back, and only within a bound.
func TestAGeminiAnswerFarBackIsFound(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session-2026-12-01T10-00-abcdef12.jsonl")
	filler := `{"id":"t","timestamp":"2026-12-01T10:00:06Z","type":"info","content":"` + strings.Repeat("x", 1000) + `"}` + "\n"
	log := `{"sessionId":"abcdef12-0000-4000-8000-000000000000"}` + "\n" +
		`{"id":"a1","timestamp":"2026-12-01T10:00:05Z","type":"gemini","model":"gemini-3-pro-preview"}` + "\n" +
		strings.Repeat(filler, int(LogTail/1000)+500)
	writeFile(t, path, []byte(log), time.Time{})
	if got := readGeminiModel(path); got.Model != "gemini-3-pro-preview" {
		t.Fatalf("got %+v", got)
	}
}

// Gemini and Cursor tabs read their model from their own stores: Gemini's newest
// chat file with the tab's id (an id's first eight characters can be shared),
// Cursor's chat directory named after it.
func TestForInstanceReadsGeminiAndCursorTabs(t *testing.T) {
	home := t.TempDir()
	dirs := agentDirs{Gemini: filepath.Join(home, ".gemini"), Cursor: filepath.Join(home, ".cursor")}
	useAgentDirs(t, dirs)
	roots := tokenusage.Roots{Claude: filepath.Join(home, ".claude"), Codex: filepath.Join(home, ".codex")}

	const geminiID = "abcdef12-1111-4111-8111-111111111111"
	const otherID = "abcdef12-2222-4222-8222-222222222222"
	chats := filepath.Join(dirs.Gemini, "tmp", "work", "chats")
	now := time.Now()
	writeFile(t, filepath.Join(chats, "session-2026-09-01T10-00-abcdef12.json"),
		[]byte(`{"sessionId":"`+geminiID+`","messages":[{"id":"a","timestamp":"2026-09-01T10:00:00Z","type":"gemini","model":"gemini-2.5-pro"}]}`),
		now.Add(-2*time.Hour))
	writeFile(t, filepath.Join(chats, "session-2026-12-01T10-00-abcdef12.jsonl"), jsonl(
		`{"sessionId":"`+geminiID+`","startTime":"2026-12-01T10:00:00Z"}`,
		`{"id":"a","timestamp":"2026-12-01T10:00:05Z","type":"gemini","model":"gemini-3-flash-preview"}`),
		now.Add(-time.Hour))
	// Newer, and its name matches, but another chat's.
	writeFile(t, filepath.Join(chats, "session-2026-12-02T10-00-abcdef12.jsonl"), jsonl(
		`{"sessionId":"`+otherID+`"}`,
		`{"id":"a","type":"gemini","model":"gemini-other"}`),
		now)

	const chatID = "385b089e-050b-434f-9c45-aebba4a88e73"
	seedCursorStore(t, filepath.Join(dirs.Cursor, "chats", "516c57c51c6f70e245b4b787ee4a7516", chatID, "store.db"),
		`{"lastUsedModel":"default"}`, cursorAnswer("claude-opus-5-thinking-high"))

	inst := &session.Instance{ID: "s", Name: "s", Path: "/work", Agent: session.AgentGemini,
		Status: session.StatusStopped, ResumeSessionID: geminiID,
		FollowedWindows: []session.FollowedWindow{
			{ID: "c", Index: 1, Name: "cursor", Agent: session.AgentCursor, ResumeSessionID: chatID},
			{ID: "n", Index: 2, Name: "no chat", Agent: session.AgentCursor, ResumeSessionID: "../../etc"},
			{ID: "g", Index: 3, Name: "gemini, unknown", Agent: session.AgentGemini, ResumeSessionID: "99999999-0000-4000-8000-000000000000"},
		}}
	if got := ForInstance(inst, 0, roots); got.Model != "gemini-3-flash-preview" || got.Effort != "" || got.Conversation != geminiID {
		t.Errorf("gemini tab: %+v", got)
	}
	if got := ForInstance(inst, 1, roots); got.Model != "claude-opus-5-thinking" || got.Effort != "high" || got.Conversation != chatID {
		t.Errorf("cursor tab: %+v", got)
	}
	if got := ForInstance(inst, 2, roots); got.Model != "" {
		t.Errorf("an unsafe id was looked up: %+v", got)
	}
	if got := ForInstance(inst, 3, roots); got.Model != "" {
		t.Errorf("a chat that is not there: %+v", got)
	}
}
