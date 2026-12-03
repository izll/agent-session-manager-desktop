//go:build !windows

package attach

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/izll/agent-session-manager-desktop/session"
)

// privateTmux points the session package at a tmux server of this test's own,
// so nothing here reaches the user's sessions. It returns a way to ask it.
func privateTmux(t *testing.T) func(args ...string) string {
	t.Helper()
	real, err := exec.LookPath("tmux")
	if err != nil {
		t.Skip("tmux is not installed")
	}
	dir := t.TempDir()
	shim := filepath.Join(dir, "tmux")
	script := "#!/bin/sh\nexec '" + real + "' -S '" + filepath.Join(dir, "s") + "' -f /dev/null \"$@\"\n"
	if err := os.WriteFile(shim, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	previous := session.TmuxBinary()
	t.Setenv("TMUX", "")
	session.SetTmuxBinary(shim)
	t.Cleanup(func() {
		_ = exec.Command(shim, "kill-server").Run()
		session.SetTmuxBinary(previous)
	})
	return func(args ...string) string {
		t.Helper()
		output, err := exec.Command(shim, args...).CombinedOutput()
		if err != nil {
			t.Fatalf("tmux %v: %v: %s", args, err, output)
		}
		return strings.TrimSpace(string(output))
	}
}

// What a daemon does with one call: a mirror of its own, holding only the
// tab's window, an attach aimed at it, and a release that takes the mirror and
// nothing else.
func TestPrepareMakesAnIDEMirrorOfTheTab(t *testing.T) {
	tmux := privateTmux(t)
	tmux("new-session", "-d", "-s", "asm_claude_work_1", "-x", "80", "-y", "24")
	tmux("new-window", "-t", "asm_claude_work_1:3")

	ctx := context.Background()
	a, err := Prepare(ctx, "asm_claude_work_1", 3, IDEInfix, []string{"HOME=/h"})
	if err != nil {
		t.Fatal(err)
	}
	if base, ok := MirrorBase(a.Mirror, IDEInfix); !ok || base != "asm_claude_work_1" {
		t.Fatalf("mirror %q is not an IDE mirror of the session", a.Mirror)
	}
	if windows := tmux("list-windows", "-t", a.Mirror, "-F", "#{window_index}"); windows != "3" {
		t.Errorf("the mirror holds windows %q, want only 3", windows)
	}
	if status := tmux("show-options", "-v", "-t", a.Mirror, "status"); status != "off" {
		t.Errorf("status = %q", status)
	}
	if !strings.HasPrefix(a.Target, "$") || a.Window != 3 {
		t.Errorf("attach target %s:%d, want the mirror's id and window 3", a.Target, a.Window)
	}
	if want := []string{"attach-session", "-t", a.Target + ":3"}; strings.Join(a.Args, " ") != strings.Join(want, " ") {
		t.Errorf("args %q", a.Args)
	}
	if cmd := a.Command(ctx); cmd.Path != session.TmuxBinary() || !strings.Contains(strings.Join(cmd.Env, " "), "LC_ALL=en_US.UTF-8") {
		t.Errorf("command %v env %v", cmd.Path, cmd.Env)
	}

	a.Release(ctx)
	sessions := tmux("list-sessions", "-F", "#{session_name}")
	if sessions != "asm_claude_work_1" {
		t.Errorf("after release: %q", sessions)
	}
}

func TestPrepareRefusesAWindowThatIsGone(t *testing.T) {
	tmux := privateTmux(t)
	tmux("new-session", "-d", "-s", "asm_claude_work_1")
	if _, err := Prepare(context.Background(), "asm_claude_work_1", 8, IDEInfix, nil); err == nil {
		t.Fatal("prepared an attach to a window that does not exist")
	}
	if sessions := tmux("list-sessions", "-F", "#{session_name}"); sessions != "asm_claude_work_1" {
		t.Errorf("a refused attach left %q", sessions)
	}
}

// On a real multiplexer: a mirror whose session was killed under it — what the
// desktop's stop does — goes, while a fresh one of a live session stays until the
// grace is over, and the session itself is never touched.
func TestReapIDEMirrorsOnARealServer(t *testing.T) {
	tmux := privateTmux(t)
	tmux("new-session", "-d", "-s", "asm_terminal_live_1")
	tmux("new-session", "-d", "-s", "asm_terminal_gone_2")
	ctx := context.Background()
	live, err := Prepare(ctx, "asm_terminal_live_1", 0, IDEInfix, nil)
	if err != nil {
		t.Fatal(err)
	}
	gone, err := Prepare(ctx, "asm_terminal_gone_2", 0, IDEInfix, nil)
	if err != nil {
		t.Fatal(err)
	}
	tmux("kill-session", "-t", "asm_terminal_gone_2")
	if !strings.Contains(tmux("list-sessions", "-F", "#{session_name}"), gone.Mirror) {
		t.Fatal("the test needs the window to survive in the mirror")
	}

	ReapIDEMirrors(ctx, Local, time.Now())
	sessions := tmux("list-sessions", "-F", "#{session_name}")
	if strings.Contains(sessions, gone.Mirror) || !strings.Contains(sessions, live.Mirror) {
		t.Fatalf("after a reap now: %q", sessions)
	}
	ReapIDEMirrors(ctx, Local, time.Now().Add(time.Hour))
	if sessions := tmux("list-sessions", "-F", "#{session_name}"); sessions != "asm_terminal_live_1" {
		t.Fatalf("after the grace: %q", sessions)
	}
}
