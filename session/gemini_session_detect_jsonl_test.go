package session

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Since 2026-09-22 Gemini CLI writes its chats as session-*.jsonl: a metadata line
// first, then messages and $set / $patch updates. A detector that only knew
// session-*.json never found a new tab's chat, so the tab could not be resumed.
func TestDetectGeminiSessionIDReadsJSONLChats(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // os.UserHomeDir reads this on Windows
	projectPath := filepath.Join(home, "work")
	hash := sha256.Sum256([]byte(projectPath))
	chats := filepath.Join(home, ".gemini", "tmp", hex.EncodeToString(hash[:]), "chats")
	if err := os.MkdirAll(chats, 0o755); err != nil {
		t.Fatal(err)
	}
	const older = "11111111-1111-4111-8111-111111111111"
	const newer = "22222222-2222-4222-8222-222222222222"
	write := func(name, content string, age time.Duration) {
		path := filepath.Join(chats, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		when := time.Now().Add(-age)
		if err := os.Chtimes(path, when, when); err != nil {
			t.Fatal(err)
		}
	}
	write("session-2026-09-01T10-00-11111111.json", `{"sessionId":"`+older+`","messages":[]}`, time.Hour)
	write("session-2026-12-01T10-00-22222222.jsonl",
		`{"sessionId":"`+newer+`","projectHash":"x","startTime":"2026-12-01T10:00:00Z"}`+"\n"+
			`{"id":"m1","timestamp":"2026-12-01T10:00:01Z","type":"user","content":"hi"}`+"\n"+
			`{"$set":{"lastUpdated":"2026-12-01T10:00:02Z"}}`+"\n", time.Minute)

	if got := DetectGeminiSessionID(projectPath); got != newer {
		t.Fatalf("newest chat, a .jsonl: got %q", got)
	}
	if got := DetectGeminiSessionID(projectPath, newer); got != older {
		t.Fatalf("with the .jsonl's id taken: got %q", got)
	}
}

// A .jsonl whose id is only in a $set update still names its chat; one with no id
// at all, or not a UUID, names none.
func TestExtractGeminiSessionIDFromJSONLUpdates(t *testing.T) {
	dir := t.TempDir()
	const id = "33333333-3333-4333-8333-333333333333"
	cases := map[string]string{
		`{"$set":{"sessionId":"` + id + `"}}` + "\n":                                                    id,
		`{"id":"m1","type":"user","content":"x"}` + "\n" + `{"$set":{"sessionId":"` + id + `"}}` + "\n": id,
		`{"id":"m1","type":"user","content":"x"}` + "\n":                                                "",
		`{"sessionId":"not-a-uuid"}` + "\n":                                                             "",
		"not json\n":                                                                                    "",
	}
	n := 0
	for content, want := range cases {
		n++
		path := filepath.Join(dir, "session-"+string(rune('a'+n))+".jsonl")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := extractGeminiSessionID(path); got != want {
			t.Errorf("%q: got %q, want %q", content, got, want)
		}
	}
}
