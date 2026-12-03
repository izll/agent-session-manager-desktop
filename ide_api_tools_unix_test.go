//go:build !windows

package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/izll/agent-session-manager-desktop/core/ideapi"
	"github.com/izll/agent-session-manager-desktop/session"
)

// runningSession is a session on the test's own multiplexer, beside the one of toolsApp,
// which is stopped.
func runningSession(t *testing.T, agent string) (*recordingIDE, ideapi.Session, string) {
	t.Helper()
	b, _ := toolsApp(t)
	b.app.ctx = t.Context()
	appTestTmux(t)
	work := resolvedTempDir(t)
	created, err := b.NewSession(ideP, "web", work, agent)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.app.StopSession(created.ID, "") })
	return b, created, work
}

func fileAppears(t *testing.T, path string) {
	t.Helper()
	eventually(t, path+" was not made", func() bool { _, err := os.Stat(path); return err == nil })
}

// A saved command runs where the library says: in the tab, in a new one, or in none.
func TestASavedCommandRunsWhereItSays(t *testing.T) {
	b, created, work := runningSession(t, "terminal")
	save := func(name, command, target string) string {
		id, err := b.app.SaveCommand("", name, command, "", "", true, target)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	main, events := created.Tabs[0].Index, len(b.emitted())
	at, err := b.RunSavedCommand(ideP, created.ID, main, save("here", "touch {{file}}", "current"), map[string]string{"file": "here.txt"})
	if err != nil || at != ideapi.NoTab {
		t.Fatalf("%d, %v", at, err)
	}
	fileAppears(t, filepath.Join(work, "here.txt"))
	at, err = b.RunSavedCommand(ideP, created.ID, main, save("behind", "touch behind.txt", "background"), nil)
	if err != nil || at != ideapi.NoTab {
		t.Fatalf("%d, %v", at, err)
	}
	fileAppears(t, filepath.Join(work, "behind.txt"))
	if len(b.emitted()) != events {
		t.Error("the window loads its list again though no tab came")
	}
	at, err = b.RunSavedCommand(ideP, created.ID, main, save("beside", "touch beside.txt", "newtab"), nil)
	if err != nil || at == ideapi.NoTab {
		t.Fatalf("%d, %v", at, err)
	}
	fileAppears(t, filepath.Join(work, "beside.txt"))
	snapshot, _ := b.Snapshot(ideP)
	if len(b.emitted()) == events || len(snapshot.Sessions) != 2 {
		t.Fatalf("%v, %+v", b.emitted(), snapshot.Sessions)
	}
	if tabs := snapshot.Sessions[1].Tabs; len(tabs) != 2 || tabs[1].Index != at || tabs[1].Name != "beside" {
		t.Fatalf("%+v", tabs)
	}
	// And one the folder suggests, without saving it.
	if err := os.WriteFile(filepath.Join(work, "package.json"), []byte(`{"scripts":{"x":"true"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if at, err := b.RunRunner(ideP, created.ID, main, "npm run x"); err != nil || at == ideapi.NoTab {
		t.Fatalf("%d, %v", at, err)
	}
	if library, _ := b.SavedCommands(ideP); len(library.Commands) != 3 {
		t.Errorf("the library was changed: %+v", library.Commands)
	}
}

// ▶ and ■ from the IDE.
func TestATabsCommandIsStartedAndStoppedFromTheIDE(t *testing.T) {
	b, created, _ := runningSession(t, "terminal")
	tab, err := b.NewTab(ideP, created.ID, "terminal", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := b.app.SetTabRunCommand(created.ID, tab.Index, "sleep 300", ""); err != nil {
		t.Fatal(err)
	}
	state := func() string {
		command, err := b.TabCommand(ideP, created.ID, tab.Index)
		if err != nil || command.Command != "sleep 300" {
			t.Fatalf("%+v, %v", command, err)
		}
		return command.State
	}
	// A shell still reading its rc files has something running in it, now and then.
	eventually(t, "running before it was started", func() bool { return state() == ideapi.TabCommandStopped })
	eventually(t, "not started", func() bool { return b.StartTabCommand(ideP, created.ID, tab.Index) == nil })
	eventually(t, "not running", func() bool { return state() == ideapi.TabCommandRunning })
	if err := b.StartTabCommand(ideP, created.ID, tab.Index); !errors.Is(err, errIDECommandRuns) {
		t.Fatalf("started twice: %v", err)
	}
	if err := b.StopTabCommand(ideP, created.ID, tab.Index); err != nil || state() != ideapi.TabCommandStopped {
		t.Fatalf("%v, %s", err, state())
	}
	if err := b.StopTabCommand(ideP, created.ID, tab.Index); err != nil {
		t.Fatalf("stopped twice: %v", err)
	}
}

// A task goes to the tab it is given to, else to the one asked for, else the session's
// own; never into a shell.
func TestATaskIsSentToAnAgent(t *testing.T) {
	fakeAgent(t, "aider")
	b, created, _ := runningSession(t, "aider")
	main := created.Tabs[0].Index
	second, err := b.NewTab(ideP, created.ID, "aider", "")
	if err != nil {
		t.Fatal(err)
	}
	shell, err := b.NewTab(ideP, created.ID, "terminal", "")
	if err != nil {
		t.Fatal(err)
	}
	inst, _ := b.app.storage.GetInstance(created.ID)
	shows := func(index int, text string) func() bool {
		return func() bool {
			out, _ := exec.Command(session.TmuxBinary(), "capture-pane", "-p", "-J", "-t", inst.TmuxSessionName()+":"+strconv.Itoa(index)).Output()
			return strings.Contains(string(out), text)
		}
	}
	for _, index := range []int{main, second.Index} {
		target := inst.TmuxSessionName() + ":" + strconv.Itoa(index)
		eventually(t, "the agent never started", func() bool {
			out, _ := exec.Command(session.TmuxBinary(), "display-message", "-p", "-t", target, "#{pane_current_command}").Output()
			return strings.TrimSpace(string(out)) == "cat"
		})
	}
	title := func(text string) ideapi.TaskEdit { return ideapi.TaskEdit{Title: ptrTo(text)} }
	plain, err := b.NewTask(ideP, created.ID, title("plain\x1b[201~one"))
	if err != nil {
		t.Fatal(err)
	}
	events := len(b.emitted())
	if err := b.SendTask(ideP, created.ID, plain.ID, "", ideapi.NoTab); err != nil {
		t.Fatal(err)
	}
	eventually(t, "not in the session's own tab", shows(main, "## Task: plain[201~one"))
	if err := b.SendTask(ideP, created.ID, plain.ID, "", second.Index); err != nil {
		t.Fatal(err)
	}
	eventually(t, "not in the tab asked for", shows(second.Index, "## Task: plain"))
	given := title("given")
	given.Tab = ptrTo(second.Index)
	task, err := b.NewTask(ideP, created.ID, given)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.SendTask(ideP, created.ID, task.ID, "", main); err != nil {
		t.Fatal(err)
	}
	eventually(t, "not in the tab it is given to", shows(second.Index, "## Task: given"))
	own, err := b.NewTask(ideP, "", title("release"))
	if err != nil {
		t.Fatal(err)
	}
	if err := b.SendTask(ideP, "", own.ID, created.ID, main); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the project's task was not sent", shows(main, "## Task: release"))
	if err := b.SendTask(ideP, created.ID, plain.ID, "", shell.Index); !errors.Is(err, errIDETaskTerminal) {
		t.Errorf("into a shell: %v", err)
	}
	if len(b.emitted()) != events+2 {
		t.Errorf("the window loads its list again for a task sent: %v", b.emitted())
	}
	if err := b.StopTab(ideP, created.ID, second.Index); err != nil {
		t.Fatal(err)
	}
	if err := b.SendTask(ideP, created.ID, task.ID, "", main); !errors.Is(err, errIDETabStopped) {
		t.Errorf("to a stopped tab: %v", err)
	}
	wantStatus(t, "no task", b.SendTask(ideP, created.ID, "nope", "", main), http.StatusNotFound, "no such task")
}

// Claude Code's background agents: listed, read, shown in a tab or a session, stopped —
// by a claude of the test's own.
func TestTheIDEsBackgroundAgents(t *testing.T) {
	attached := fakeAgent(t, "claude")
	b, created, work := runningSession(t, "terminal")
	asked := filepath.Join(t.TempDir(), "asked")
	previous := backgroundAgentCommand
	t.Cleanup(func() { backgroundAgentCommand = previous })
	backgroundAgentCommand = func(ctx context.Context, _ string, args ...string) *exec.Cmd {
		return session.CommandContext(ctx, "sh", append([]string{"-c", `echo "$@" >> '` + asked + `'
case "$1" in
agents) echo '[{"id":"c8b1c191","sessionId":"c8b1c191-1","pid":7,"kind":"background","cwd":"` + work + `","name":"fix","status":"working","startedAt":1767225600000},{"id":"aaaaaaaa","kind":"interactive"}]' ;;
logs) echo "log of $2" ;;
esac`, "claude"}, args...)...)
	}
	agents, err := b.BackgroundAgents(ideP)
	want := ideapi.BackgroundAgent{ID: "c8b1c191", Conversation: "c8b1c191-1", PID: 7, Folder: work, Name: "fix", Status: "working", StartedAt: "2026-01-01T00:00:00Z"}
	if err != nil || len(agents) != 1 || agents[0] != want {
		t.Fatalf("%+v, %v", agents, err)
	}
	if text, err := b.BackgroundAgentLog(ideP, "c8b1c191"); err != nil || text != "log of c8b1c191\n" {
		t.Fatalf("%q, %v", text, err)
	}
	_, err = b.AttachBackgroundAgent(ideP, "bbbbbbbb", created.ID, "", "")
	wantStatus(t, "one that ended", err, http.StatusNotFound, "no such background agent")
	_, err = b.BackgroundAgentLog(ideP, "--help")
	wantStatus(t, "no id", err, http.StatusNotFound, "no such background agent")
	_, err = b.AttachBackgroundAgent(ideP, "c8b1c191", "", "nope", "")
	wantStatus(t, "no group", err, http.StatusNotFound, "no such group")

	tab, err := b.AttachBackgroundAgent(ideP, "c8b1c191", created.ID, "", "")
	if err != nil || tab.SessionID != created.ID || tab.Index == created.Tabs[0].Index {
		t.Fatalf("%+v, %v", tab, err)
	}
	group, err := b.NewGroup(ideP, "Work")
	if err != nil {
		t.Fatal(err)
	}
	own, err := b.AttachBackgroundAgent(ideP, "c8b1c191", "", group.ID, "shown")
	if err != nil || own.SessionID == created.ID {
		t.Fatalf("%+v, %v", own, err)
	}
	t.Cleanup(func() { _ = b.app.StopSession(own.SessionID, "") })
	eventually(t, "not attached twice: "+attached(), func() bool { return strings.Count(attached(), "attach c8b1c191") == 2 })
	if inst, err := b.app.storage.GetInstance(own.SessionID); err != nil || inst.Name != "shown" || inst.Path != work || inst.GroupID != group.ID {
		t.Fatalf("%+v, %v", inst, err)
	}
	if err := b.StopBackgroundAgent(ideP, "c8b1c191"); err != nil {
		t.Fatal(err)
	}
	if log, _ := os.ReadFile(asked); !strings.HasSuffix(string(log), "stop c8b1c191\n") {
		t.Fatalf("claude was asked: %s", log)
	}
	if err := b.Stop(ideP, created.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := b.AttachBackgroundAgent(ideP, "c8b1c191", created.ID, "", ""); !errors.Is(err, errIDENotRunning) {
		t.Fatalf("into a stopped session: %v", err)
	}
}
