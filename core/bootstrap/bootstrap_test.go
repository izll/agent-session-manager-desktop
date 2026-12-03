package bootstrap

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/izll/agent-session-manager-desktop/core/projectgate"
	"github.com/izll/agent-session-manager-desktop/session"
)

// isolate gives the test a home and a multiplexer of its own, and puts back
// what Init changes for the whole process.
func isolate(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("TMUX_TMPDIR", home)
	t.Setenv("TMUX", "")
	t.Setenv("PATH", os.Getenv("PATH"))
	debug, refresh := session.DebugLogging, refreshPatterns
	refreshPatterns = func() {}
	t.Cleanup(func() { session.DebugLogging, refreshPatterns = debug, refresh })
	return home
}

func TestInitOpensStorageAfterTheOwnersHooks(t *testing.T) {
	home := isolate(t)
	configDir := filepath.Join(home, ".config")
	var hookSawDebug, hookSawStorage bool
	storage, err := Init(Options{Debug: true, BeforeStorage: func() {
		hookSawDebug = session.DebugLogging
		entries, _ := os.ReadDir(configDir)
		hookSawStorage = len(entries) > 0
	}})
	if err != nil {
		t.Fatal(err)
	}
	if storage == nil || !strings.HasPrefix(storage.StartSizePath(), home) {
		t.Fatalf("storage is not the one in this home: %v", storage)
	}
	if !hookSawDebug {
		t.Error("the hook ran before debug logging was set")
	}
	if hookSawStorage {
		t.Error("storage was opened before the owner's hooks were in place, so a " +
			"session could be read before it is routed")
	}
}

// Init repairs PATH before anything shells out: a GUI launch on macOS inherits
// an empty one, and tmux and the agents would be invisible. Checked in the
// source, because on other systems the repair is a no-op with nothing to see.
func TestInitRepairsPathFirst(t *testing.T) {
	data, err := os.ReadFile("bootstrap.go")
	if err != nil {
		t.Fatal(err)
	}
	source := strings.ReplaceAll(string(data), "\r\n", "\n")
	at := strings.Index(source, "func Init(")
	if at < 0 {
		t.Fatal("Init is gone; this test needs rewriting")
	}
	body := source[at:]
	body = body[:strings.Index(body, "\n}\n")]

	repair := strings.Index(body, "session.EnsureToolPath()")
	if repair < 0 {
		t.Fatal("Init does not repair PATH")
	}
	for _, later := range []string{"opts.BeforeStorage()", "refreshPatterns()", "session.NewStorage()",
		"session.ConfigureStartSize(storage.StartSizePath())", "session.ConfigureClipboardForwarding()"} {
		at := strings.Index(body, later)
		if at < 0 {
			t.Errorf("Init no longer calls %s", later)
			continue
		}
		if at < repair {
			t.Errorf("%s runs before PATH is repaired", later)
		}
	}
}

// The first process on a project owns it, and the gate then lets its
// mutations through.
func TestClaimProjectOwnsAFreeProject(t *testing.T) {
	isolate(t)
	storage, err := Init(Options{})
	if err != nil {
		t.Fatal(err)
	}
	var gate projectgate.Gate
	ClaimProject(storage, &gate)
	if !gate.Locked || gate.OtherInstancePID != 0 {
		t.Fatalf("first claim: locked=%v other=%d", gate.Locked, gate.OtherInstancePID)
	}
	t.Cleanup(storage.UnlockProject)
	done, err := gate.BeginMutation()
	if err != nil {
		t.Fatalf("the owner may not mutate: %v", err)
	}
	done()
}
