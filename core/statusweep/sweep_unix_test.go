//go:build !windows

package statusweep

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/izll/agent-session-manager-desktop/core/projectgate"
	"github.com/izll/agent-session-manager-desktop/session"
)

// privateTmux points the session package at a tmux server of this test's own,
// so nothing here reaches the user's sessions.
func privateTmux(t *testing.T) func(args ...string) {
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
	return func(args ...string) {
		t.Helper()
		if output, err := exec.Command(shim, args...).CombinedOutput(); err != nil {
			t.Fatalf("tmux %v: %v: %s", args, err, output)
		}
	}
}

// isolatedStorage is a store under a home of this test's own, so nothing here
// reaches the user's configuration.
func isolatedStorage(t *testing.T) *session.Storage {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	storage, err := session.NewStorage()
	if err != nil {
		t.Fatal(err)
	}
	return storage
}

// The desktop sidebar lists a session's tabs only when it has more than one
// agent, and is sent nothing else; a client that shows every tab asks for
// AllTabs and gets each session's tabs in full, terminals included.
func TestAllTabsSendsEveryTabOfEverySession(t *testing.T) {
	run := privateTmux(t)
	storage := isolatedStorage(t)
	multi := &session.Instance{
		ID: "multi", Name: "multi", Path: t.TempDir(), Status: session.StatusRunning, Agent: session.AgentAider,
		FollowedWindows: []session.FollowedWindow{
			{ID: "a", Index: 1, Agent: session.AgentAider, Name: "second"},
			{ID: "t", Index: 2, Agent: session.AgentTerminal, Name: "shell"},
		},
	}
	single := &session.Instance{ID: "single", Name: "single", Path: t.TempDir(), Status: session.StatusRunning, Agent: session.AgentAider}
	for _, inst := range []*session.Instance{multi, single} {
		if err := storage.AddInstance(inst); err != nil {
			t.Fatal(err)
		}
		run("new-session", "-d", "-s", inst.TmuxSessionName(), "cat")
	}
	run("new-window", "-d", "-t", multi.TmuxSessionName()+":1", "cat")
	run("new-window", "-d", "-t", multi.TmuxSessionName()+":2", "cat")
	ctx := context.Background()

	sidebar := (&Sweeper{Storage: storage, Gate: &projectgate.Gate{}, Readings: &TabReadings{}}).Sweep(ctx)
	if got := windows(sidebar.TabStatuses["multi"]); len(got) != 2 || got[0] != 0 || got[1] != 1 {
		t.Errorf("multi-agent session sent tabs %v, want its agent tabs [0 1]", got)
	}
	if tabs, sent := sidebar.TabStatuses["single"]; sent {
		t.Errorf("single-agent session sent tabs %+v", tabs)
	}
	if sidebar.Activities["single"] == "" || sidebar.Activities["multi"] == "" {
		t.Fatalf("activities = %v", sidebar.Activities)
	}

	every := (&Sweeper{Storage: storage, Gate: &projectgate.Gate{}, Readings: &TabReadings{}, AllTabs: true}).Sweep(ctx)
	if got := windows(every.TabStatuses["multi"]); len(got) != 3 || got[0] != 0 || got[1] != 1 || got[2] != 2 {
		t.Errorf("AllTabs sent tabs %v for the multi-agent session, want [0 1 2]", got)
	}
	if terminal := every.TabStatuses["multi"]; len(terminal) == 3 && terminal[2].Agent != string(session.AgentTerminal) {
		t.Errorf("third tab = %+v, want the terminal", terminal[2])
	}
	if got := windows(every.TabStatuses["single"]); len(got) != 1 || got[0] != 0 {
		t.Errorf("AllTabs sent tabs %v for the single-agent session, want [0]", got)
	}
	// Only agent tabs are observed for the statistics, whatever is sent.
	for _, observation := range every.Observations {
		if observation.Agent == string(session.AgentTerminal) {
			t.Errorf("terminal tab observed: %+v", observation)
		}
	}
}

// Run sweeps on its tick, and not while Paused says so.
func TestRunSkipsTicksWhilePaused(t *testing.T) {
	privateTmux(t)
	sweeper := &Sweeper{Storage: isolatedStorage(t), Gate: &projectgate.Gate{}, Readings: &TabReadings{}}
	var paused atomic.Bool
	paused.Store(true)
	sweeper.Paused = paused.Load
	var passes atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		sweeper.Run(ctx, func(Update) { passes.Add(1) })
	}()

	time.Sleep(Interval + Interval/2)
	if got := passes.Load(); got != 0 {
		t.Fatalf("%d passes while paused", got)
	}
	paused.Store(false)
	deadline := time.Now().Add(3 * Interval)
	for passes.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if passes.Load() == 0 {
		t.Fatal("no pass after the pause ended")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run did not return when its context ended")
	}
}
