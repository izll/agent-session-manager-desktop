//go:build !windows

package main

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/izll/agent-session-manager-desktop/core/ideapi"
	"github.com/izll/agent-session-manager-desktop/session"
)

func eventually(t *testing.T, what string, is func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !is(); time.Sleep(30 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal(what)
		}
	}
}

// fakeAgent puts a program of that name on the PATH: it writes down how it was started
// and waits, as an agent does.
func fakeAgent(t *testing.T, name string) (started func() string) {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "log")
	script := "#!/bin/sh\necho \"$@\" >> '" + log + "'\nstty raw -echo\nprintf '\\033[?2004h'\nexec cat -v\n"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return func() string {
		data, _ := os.ReadFile(log)
		return string(data)
	}
}

// A tab's life from the IDE, on the test's own multiplexer.
func TestATabIsStoppedAndStartedFromTheIDE(t *testing.T) {
	app := ideTestApp(t)
	tmux := appTestTmux(t)
	b := newRecordingIDE(app)
	created, err := b.NewSession(ideP, "api", t.TempDir(), "terminal")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.StopSession(created.ID, "") })
	tab, err := b.NewTab(ideP, created.ID, "terminal", "")
	if err != nil {
		t.Fatal(err)
	}
	inst, err := app.storage.GetInstance(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	pid := func() string {
		return tmux("display-message", "-p", "-t", inst.TmuxSessionName()+":"+strconv.Itoa(tab.Index), "#{pane_pid}")
	}
	running := func() bool { on, err := inst.TabRunning(tab.Index); return err == nil && on }
	first := pid()
	if err := b.StartTab(ideP, created.ID, tab.Index); err != nil || pid() != first {
		t.Fatalf("starting a tab that runs: %v, %s then %s", err, first, pid())
	}
	if err := b.RestartTab(ideP, created.ID, tab.Index); err != nil {
		t.Fatal(err)
	}
	if pid() == first {
		t.Fatal("not restarted")
	}
	if err := b.RedrawTab(ideP, created.ID, tab.Index); err != nil {
		t.Fatal(err)
	}
	if err := b.StopTab(ideP, created.ID, tab.Index); err != nil {
		t.Fatal(err)
	}
	eventually(t, "still running after the stop", func() bool { return !running() })
	snapshot, _ := b.Snapshot(ideP)
	if s := snapshot.Sessions[0]; s.Tabs[1].State != "stopped" || s.Tabs[0].State == "stopped" {
		t.Fatalf("%+v", s.Tabs)
	}
	for name, err := range map[string]error{"prompt": b.Prompt(ideP, created.ID, tab.Index, "x", true),
		"reply": b.Reply(ideP, created.ID, tab.Index, "enter"), "redraw": b.RedrawTab(ideP, created.ID, tab.Index)} {
		if !errors.Is(err, errIDETabStopped) {
			t.Errorf("%s into a stopped tab: %v", name, err)
		}
	}
	if err := b.StartTab(ideP, created.ID, tab.Index); err != nil {
		t.Fatal(err)
	}
	eventually(t, "not started", running)

	// The session stopped whole: one tab alone is started, the other is left.
	if err := b.Stop(ideP, created.ID); err != nil {
		t.Fatal(err)
	}
	if err := b.StartTab(ideP, created.ID, tab.Index); err != nil {
		t.Fatal(err)
	}
	snapshot, _ = b.Snapshot(ideP)
	if s := snapshot.Sessions[0]; !s.Running || s.Tabs[0].State != "stopped" || s.Tabs[1].State == "stopped" {
		t.Fatalf("%+v", s)
	}
}

// Into a running agent: typed and left there, sent, and answered with one key — and a
// shell is not given lines it would run.
func TestAnAgentIsTypedToFromTheIDE(t *testing.T) {
	app := ideTestApp(t)
	tmux := appTestTmux(t)
	fakeAgent(t, "aider")
	b := newRecordingIDE(app)
	created, err := b.NewSession(ideP, "api", t.TempDir(), "aider")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.StopSession(created.ID, "") })
	shell, err := b.NewTab(ideP, created.ID, "terminal", "")
	if err != nil {
		t.Fatal(err)
	}
	inst, _ := app.storage.GetInstance(created.ID)
	index := created.Tabs[0].Index
	screen := func() string {
		return tmux("capture-pane", "-p", "-J", "-t", inst.TmuxSessionName()+":"+strconv.Itoa(index))
	}
	// The pane is raw once it no longer echoes; only then is a prompt one paste.
	eventually(t, "the agent never started", func() bool {
		return tmux("display-message", "-p", "-t", inst.TmuxSessionName()+":"+strconv.Itoa(index), "#{pane_current_command}") == "cat"
	})
	events := len(b.emitted())
	if err := b.Prompt(ideP, created.ID, index, "one\r\ntwo", false); err != nil {
		t.Fatal(err)
	}
	eventually(t, "not typed as one paste", func() bool { return strings.Contains(screen(), "^[[200~one^Mtwo^[[201~") })
	time.Sleep(200 * time.Millisecond)
	if strings.Contains(screen(), "201~^M") {
		t.Fatalf("sent unasked: %s", screen())
	}
	if err := b.Prompt(ideP, created.ID, index, "three", true); err != nil {
		t.Fatal(err)
	}
	eventually(t, "not sent", func() bool { return strings.Contains(screen(), "201~three^M") })
	for action, key := range map[string]string{"enter": "^M", "esc": "^[", "y": "y^M", "n": "n^M", "1": "1", "2": "2", "3": "3"} {
		before := screen()
		if err := b.Reply(ideP, created.ID, index, action); err != nil {
			t.Fatalf("%s: %v", action, err)
		}
		eventually(t, action+" was not pressed", func() bool { return screen() == before+key })
	}
	if len(b.emitted()) != events {
		t.Error("the window loads its list again for a key pressed")
	}
	if err := b.Prompt(ideP, created.ID, shell.Index, "ls\nrm x", false); !errors.Is(err, errIDELinesInShell) {
		t.Fatalf("lines into a shell: %v", err)
	}
}

// The branch and the resumed conversation are started as the agent wants them.
func TestAConversationIsForkedAndResumedFromTheIDE(t *testing.T) {
	app := ideTestApp(t)
	appTestTmux(t)
	started := fakeAgent(t, "claude")
	b := newRecordingIDE(app)
	work := t.TempDir()
	created, err := b.NewSession(ideP, "api", work, "claude")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.StopSession(created.ID, "") })
	index := created.Tabs[0].Index
	inst, _ := app.storage.GetInstance(created.ID)
	source := inst.ResumeSessionID

	fork, err := b.Fork(ideP, created.ID, index, ideapi.ForkToTab, "try")
	if err != nil || fork.SessionID != created.ID || fork.Index == index {
		t.Fatalf("%+v, %v", fork, err)
	}
	eventually(t, "no branch was started: "+started(), func() bool { return strings.Contains(started(), "--resume "+source+" --fork-session") })
	apart, err := b.Fork(ideP, created.ID, index, ideapi.ForkToSession, "apart")
	if err != nil || apart.SessionID == created.ID {
		t.Fatalf("%+v, %v", apart, err)
	}
	t.Cleanup(func() { _ = app.StopSession(apart.SessionID, "") })
	snapshot, _ := b.Snapshot(ideP)
	if len(snapshot.Sessions) != 2 || len(snapshot.Sessions[0].Tabs) != 2 || snapshot.Sessions[0].Tabs[1].Name != "try" {
		t.Fatalf("%+v", snapshot.Sessions)
	}

	folder := session.GetClaudeProjectDir(work)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	const other = "33333333-3333-4333-8333-333333333333"
	if err := b.Resume(ideP, created.ID, index, other); !refusedWith(err, http.StatusBadRequest) {
		t.Fatalf("a conversation there is not: %v", err)
	}
	line := `{"type":"user","sessionId":"` + other + `","cwd":"` + work + `","message":{"role":"user","content":"hi"}}` + "\n"
	if err := os.WriteFile(filepath.Join(folder, other+".jsonl"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	count := func() int { return strings.Count(started(), "--resume "+other) }
	if err := b.Resume(ideP, created.ID, index, other); err != nil {
		t.Fatal(err)
	}
	eventually(t, "a running tab was not restarted on it", func() bool { return count() == 1 })
	if err := b.Stop(ideP, created.ID); err != nil {
		t.Fatal(err)
	}
	if err := b.Resume(ideP, created.ID, fork.Index, other); err != nil {
		t.Fatal(err)
	}
	eventually(t, "a tab of a stopped session was not started on it", func() bool { return count() >= 2 })
}

// The YOLO button of a running agent other than Claude restarts it with the flag.
func TestYoloOfARunningAgentIsWhatItWasRestartedWith(t *testing.T) {
	app := ideTestApp(t)
	appTestTmux(t)
	started := fakeAgent(t, "aider")
	b := newRecordingIDE(app)
	created, err := b.NewSession(ideP, "api", t.TempDir(), "aider")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.StopSession(created.ID, "") })
	if on, err := b.CycleYolo(ideP, created.ID, created.Tabs[0].Index); err != nil || !on {
		t.Fatalf("%v, %v", on, err)
	}
	eventually(t, "not restarted with it", func() bool { return strings.Contains(started(), "--yes") })
}

// Claude's is the mode its pane shows after the key, not the flag it started with.
func TestYoloOfARunningClaudeIsWhatItsPaneShows(t *testing.T) {
	app := ideTestApp(t)
	tmux := appTestTmux(t)
	dir := t.TempDir()
	// Shift+Tab, three bytes, steps through the modes: default, accept edits, bypass.
	script := `#!/bin/sh
stty raw -echo
at=0
while :; do
  # In place, as the agent does: a cleared screen would go into the history.
  printf '\r\033[K'
  case $at in 0) printf '? for shortcuts';; 1) printf 'accept edits on (shift+tab to cycle)';; 2) printf 'bypass permissions on (shift+tab to cycle)';; esac
  dd bs=1 count=3 >/dev/null 2>&1
  at=$(( (at + 1) % 3 ))
done
`
	if err := os.WriteFile(filepath.Join(dir, "claude"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	b := newRecordingIDE(app)
	created, err := b.NewSession(ideP, "api", t.TempDir(), "claude")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.StopSession(created.ID, "") })
	index := created.Tabs[0].Index
	inst, _ := app.storage.GetInstance(created.ID)
	eventually(t, "the agent never started", func() bool {
		return strings.Contains(tmux("capture-pane", "-p", "-t", inst.TmuxSessionName()+":"+strconv.Itoa(index)), "shortcuts")
	})
	for step, want := range []bool{false, true, false} {
		if got, err := b.CycleYolo(ideP, created.ID, index); err != nil || got != want {
			t.Fatalf("step %d: %v, %v", step, got, err)
		}
	}
}
