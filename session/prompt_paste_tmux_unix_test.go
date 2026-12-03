//go:build !windows

package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// rawPane runs a program that asks for bracketed paste, as an agent does, and writes
// down every byte it is given.
func rawPane(t *testing.T, id string) (inst *Instance, typed func() string, tmux func(args ...string) ([]byte, error)) {
	t.Helper()
	tmux = isolatedTmux(t)
	out := filepath.Join(t.TempDir(), "typed")
	inst = &Instance{ID: id, Name: id, Path: t.TempDir(), Status: StatusRunning}
	script := `stty raw -echo; printf '\033[?2004h'; printf ready; exec cat > '` + out + `'`
	if _, err := tmux("new-session", "-d", "-s", inst.TmuxSessionName(), "-x", "80", "-y", "24", script); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		screen, _ := tmux("capture-pane", "-p", "-t", inst.TmuxSessionName()+":0")
		if strings.Contains(string(screen), "ready") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the pane never got ready")
		}
		time.Sleep(20 * time.Millisecond)
	}
	return inst, func() string {
		data, _ := os.ReadFile(out)
		return string(data)
	}, tmux
}

func waitTyped(t *testing.T, typed func() string, want string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for typed() != want {
		if time.Now().After(deadline) {
			got := typed()
			if len(got) > 200 {
				got = got[:200]
			}
			t.Fatalf("typed %d bytes %q, want %d", len(typed()), got, len(want))
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// Lines go in as one paste and wait there; only submit presses Enter.
func TestAPromptOfLinesIsOnePasteAndIsNotSentUnlessAsked(t *testing.T) {
	inst, typed, tmux := rawPane(t, "prompt-lines")
	if err := inst.SendPromptToWindowWithSubmit("one\ntwo", 0, false); err != nil {
		t.Fatal(err)
	}
	pasted := "\x1b[200~one\rtwo\x1b[201~"
	waitTyped(t, typed, pasted)
	time.Sleep(200 * time.Millisecond)
	waitTyped(t, typed, pasted)
	if err := inst.SendPromptToWindowWithSubmit("three", 0, true); err != nil {
		t.Fatal(err)
	}
	waitTyped(t, typed, pasted+"three\r")
	if buffers, _ := tmux("list-buffers"); strings.TrimSpace(string(buffers)) != "" {
		t.Fatalf("the prompt was left in a buffer: %s", buffers)
	}
}

// What a command line would cut short or read as something else: a text longer than
// the multiplexer takes as an argument, one that looks like an option, and one ending
// in the semicolon that ends a tmux command.
func TestAPromptArrivesWhole(t *testing.T) {
	for id, text := range map[string]string{
		"prompt-long":   strings.Repeat("0123456789abcde\n", 20000),
		"prompt-option": "-t is what I typed",
		"prompt-ends":   "int x = 1;",
	} {
		t.Run(id, func(t *testing.T) {
			inst, typed, _ := rawPane(t, id)
			if err := inst.SendPromptToWindowWithSubmit(text, 0, false); err != nil {
				t.Fatal(err)
			}
			waitTyped(t, typed, "\x1b[200~"+strings.ReplaceAll(text, "\n", "\r")+"\x1b[201~")
		})
	}
}

// A window that is not there must not be answered for by another, and one whose
// program has ended is there but not running.
func TestATabRunsOnlyWhileItsOwnPaneDoes(t *testing.T) {
	inst, _, tmux := rawPane(t, "tab-running")
	name := inst.TmuxSessionName()
	if _, err := tmux("new-window", "-d", "-t", name+":3", "sleep 60"); err != nil {
		t.Fatal(err)
	}
	if _, err := tmux("set-option", "-w", "-t", name+":3", "remain-on-exit", "on"); err != nil {
		t.Fatal(err)
	}
	for index, want := range map[int]bool{0: true, 3: true, 7: false} {
		if got, err := inst.TabRunning(index); err != nil || got != want {
			t.Errorf("%d: %v, %v", index, got, err)
		}
	}
	if _, err := tmux("respawn-pane", "-k", "-t", name+":3", "--", "true"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		if got, err := inst.TabRunning(3); err == nil && !got {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("an ended program counts as running")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if got, err := (&Instance{ID: "no-such", Path: "/"}).TabRunning(0); err == nil || got {
		t.Fatalf("no session to ask: %v, %v", got, err)
	}
}
