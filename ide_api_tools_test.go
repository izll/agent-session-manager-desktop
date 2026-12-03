package main

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/izll/agent-session-manager-desktop/core/ideapi"
	"github.com/izll/agent-session-manager-desktop/core/view"
	"github.com/izll/agent-session-manager-desktop/session"
)

// toolsApp is an app with a session in a folder of its own, and no task list cached.
func toolsApp(t *testing.T, tabs ...session.FollowedWindow) (*recordingIDE, *session.Instance) {
	t.Helper()
	app := ideTestApp(t)
	taskManagerMu.Lock()
	cached := taskManagerCache
	taskManagerCache = map[string]*session.TaskManager{}
	taskManagerMu.Unlock()
	t.Cleanup(func() {
		taskManagerMu.Lock()
		taskManagerCache = cached
		taskManagerMu.Unlock()
	})
	inst := &session.Instance{ID: "s1", Name: "api", Path: resolvedTempDir(t), Status: session.StatusStopped,
		Agent: session.AgentClaude, FollowedWindows: tabs}
	if err := app.storage.AddInstance(inst); err != nil {
		t.Fatal(err)
	}
	return newRecordingIDE(app), inst
}

func wantStatus(t *testing.T, what string, err error, status int, words string) {
	t.Helper()
	var refusal ideapi.Refusal
	if !errors.As(err, &refusal) || refusal.Status != status || !strings.Contains(refusal.Message, words) {
		t.Errorf("%s: %v", what, err)
	}
}

// The window's own sentences, with what each means for the one who asked; every key given
// a meaning, or shown, is one the window has.
func TestTheIDEIsToldInTheWindowsWords(t *testing.T) {
	for key := range refusalStatus {
		if englishTexts()[key] == "" {
			t.Errorf("%s: the window has no such sentence", key)
		}
	}
	for _, key := range []string{"restoreMessage", "restoreStopAgent", "restoreAgentBusy", "deleteMessage"} {
		if englishTexts()["checkpoints."+key] == "" {
			t.Errorf("checkpoints.%s: the window has no such sentence", key)
		}
	}
	wantStatus(t, "filled in", ideRefusal(errors.New("error.couldNotReachServer|web|timeout")), 502, "Could not reach web: timeout")
	if other := errors.New("disk full"); ideRefusal(other) != other || ideRefusal(nil) != nil {
		t.Error("another error was changed")
	}
}

// Every part is held to the open project, and every change to the one who owns it.
func TestTheThirdPartIsHeldToTheProject(t *testing.T) {
	b, inst := toolsApp(t)
	calls := func(project string) (reads, changes map[string]error) {
		reads, changes = map[string]error{}, map[string]error{}
		_, reads["commands"] = b.SavedCommands(project)
		_, reads["runners"] = b.Runners(project, "s1", 0)
		_, reads["tab command"] = b.TabCommand(project, "s1", 0)
		_, reads["tasks"] = b.Tasks(project, "s1")
		_, reads["log"] = b.BackgroundAgentLog(project, "nope")
		_, changes["run"] = b.RunSavedCommand(project, "s1", 0, "c", nil)
		_, changes["run runner"] = b.RunRunner(project, "s1", 0, "make")
		changes["start"] = b.StartTabCommand(project, "s1", 0)
		changes["stop"] = b.StopTabCommand(project, "s1", 0)
		_, changes["checkpoint"] = b.NewCheckpoint(project, "s1", 0, inst.Path, "")
		_, changes["restore"] = b.RestoreCheckpoint(project, "s1", 0, inst.Path, "x")
		changes["delete checkpoint"] = b.DeleteCheckpoint(project, "s1", 0, inst.Path, "x")
		_, changes["attach agent"] = b.AttachBackgroundAgent(project, "abcdef", "", "", "")
		changes["stop agent"] = b.StopBackgroundAgent(project, "abcdef")
		_, changes["new task"] = b.NewTask(project, "", ideapi.TaskEdit{Title: ptrTo("x")})
		_, changes["edit task"] = b.EditTask(project, "", "x", ideapi.TaskEdit{})
		_, changes["delete task"] = b.DeleteTask(project, "", "x")
		_, changes["restore task"] = b.RestoreTask(project, "", ideapi.Task{ID: "x"})
		_, changes["subtask"] = b.NewSubtask(project, "", "x", "y")
		_, changes["delete subtask"] = b.DeleteSubtask(project, "", "x", "y")
		_, changes["done"] = b.SetSubtaskDone(project, "", "x", "y", true)
		changes["send"] = b.SendTask(project, "s1", "x", "", 0)
		return reads, changes
	}
	reads, changes := calls("other")
	for name, err := range reads {
		if !errors.Is(err, ideapi.ErrNotOpen) {
			t.Errorf("%s of another project: %v", name, err)
		}
	}
	for name, err := range changes {
		if !errors.Is(err, ideapi.ErrNotOpen) {
			t.Errorf("%s in another project: %v", name, err)
		}
	}
	b.app.projectGate.Locked = false
	reads, changes = calls(ideP)
	for name, err := range reads {
		if errors.Is(err, ideapi.ErrOwnedByDesktop) {
			t.Errorf("%s is only read: %v", name, err)
		}
	}
	for name, err := range changes {
		if !errors.Is(err, ideapi.ErrOwnedByDesktop) {
			t.Errorf("%s, not the owner: %v", name, err)
		}
	}
	if events := b.emitted(); len(events) != 0 {
		t.Errorf("the window was told %v", events)
	}
}

func ptrTo[T any](value T) *T { return &value }

// The project's own commands come first, each with what it asks for.
func TestTheIDEListsTheSavedCommands(t *testing.T) {
	b, _ := toolsApp(t)
	work, err := b.app.storage.AddProject("Work")
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Open(work.ID); err != nil {
		t.Fatal(err)
	}
	group, err := b.app.SaveCommandGroup("", "Ops")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.app.SaveCommand("", "logs", "tail {{lines:-n 100}} {{file}}", "the log", group, true, session.RunInNewTab); err != nil {
		t.Fatal(err)
	}
	if _, err := b.app.SaveProjectCommand("", "build", "make", "", "", false, session.RunInBackground); err != nil {
		t.Fatal(err)
	}
	library, err := b.SavedCommands(work.ID)
	if err != nil || len(library.Commands) != 2 || len(library.Groups) != 1 || library.Groups[0].ID != group {
		t.Fatalf("%+v, %v", library, err)
	}
	build, logs := library.Commands[0], library.Commands[1]
	if build.Name != "build" || !build.Project || build.RunIn != "background" || len(build.Parameters) != 0 {
		t.Errorf("%+v", build)
	}
	want := []ideapi.CommandParameter{{Name: "lines", Default: "-n 100"}, {Name: "file"}}
	if logs.Project || !logs.SendEnter || logs.GroupID != group || !reflect.DeepEqual(logs.Parameters, want) {
		t.Errorf("%+v", logs)
	}
}

// What cannot run is refused before anything is started.
func TestACommandThatCannotRunIsRefused(t *testing.T) {
	b, inst := toolsApp(t, session.FollowedWindow{Index: 2, Name: "run", Agent: session.AgentTerminal, RunCommand: "make run"},
		session.FollowedWindow{Index: 3, Agent: session.AgentTerminal})
	if err := os.WriteFile(filepath.Join(inst.Path, "Makefile"), []byte("all:\n\ttrue\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	typed, _ := b.app.SaveCommand("", "a", "rm {{path}}", "", "", true, session.RunInCurrent)
	opened, _ := b.app.SaveCommand("", "b", "make", "", "", true, session.RunInNewTab)
	run := func(id string, index int, values map[string]string) error {
		at, err := b.RunSavedCommand(ideP, "s1", index, id, values)
		if at != ideapi.NoTab {
			t.Errorf("a tab: %d", at)
		}
		return err
	}
	wantStatus(t, "no command", run("nope", 2, nil), http.StatusNotFound, "no such command")
	wantStatus(t, "no value", run(typed, 2, nil), http.StatusBadRequest, "still missing a value for: path")
	wantStatus(t, "a stopped tab", run(typed, 2, map[string]string{"path": "x"}), http.StatusConflict, "the tab is stopped")
	wantStatus(t, "a stopped session", run(opened, 2, nil), http.StatusConflict, "the session is not running")
	if err := run(opened, 7, nil); !errors.Is(err, ideapi.ErrNoSuchTab) {
		t.Errorf("no tab: %v", err)
	}

	runners, err := b.Runners(ideP, "s1", 2)
	if err != nil || len(runners) != 1 || runners[0] != (ideapi.Runner{Tool: "make", Name: "make all", Command: "make all", RunIn: "newtab"}) {
		t.Fatalf("%+v, %v", runners, err)
	}
	_, err = b.RunRunner(ideP, "s1", 2, "make all; rm -rf /")
	wantStatus(t, "not suggested", err, http.StatusNotFound, "does not suggest")
	_, err = b.RunRunner(ideP, "s1", 2, "make all")
	wantStatus(t, "a runner in a stopped session", err, http.StatusConflict, "the session is not running")

	if command, err := b.TabCommand(ideP, "s1", 2); err != nil || command != (ideapi.TabCommand{Command: "make run", State: "stopped"}) {
		t.Errorf("%+v, %v", command, err)
	}
	if command, err := b.TabCommand(ideP, "s1", 3); err != nil || command != (ideapi.TabCommand{}) {
		t.Errorf("%+v, %v", command, err)
	}
	wantStatus(t, "no command of its own", b.StartTabCommand(ideP, "s1", 3), http.StatusBadRequest, "no command of its own")
	wantStatus(t, "in a stopped session", b.StartTabCommand(ideP, "s1", 2), http.StatusConflict, "the session is not running")
	if events := b.emitted(); len(events) != 0 {
		t.Errorf("the window was told %v", events)
	}
}

// A checkpoint from the IDE is the window's: taken, listed, restored with one taken
// first, and deleted.
func TestTheIDETakesAndRestoresCheckpoints(t *testing.T) {
	b, inst := toolsApp(t, session.FollowedWindow{Index: 2, Agent: session.AgentCodex, ServerID: "srv", WorkDir: "/srv/x"})
	_, err := b.Checkpoints(ideP, "s1", 0)
	wantStatus(t, "no repository", err, http.StatusBadRequest, "need a git repository")
	_, err = b.Checkpoints(ideP, "s1", 2)
	wantStatus(t, "a server", err, http.StatusBadRequest, "this one runs on a server")

	repo := checkpointTestRepo(t)
	inst.Path = filepath.Join(repo, "sub")
	writeRepoFile(t, repo, "sub/a.txt", "one\n")
	if err := b.app.storage.UpdateInstance(inst); err != nil {
		t.Fatal(err)
	}
	listed, err := b.Checkpoints(ideP, "s1", 0)
	if err != nil || listed.Folder != inst.Path || filepath.Clean(listed.Root) != repo || len(listed.Checkpoints) != 0 || listed.AgentBusy {
		t.Fatalf("%+v, %v", listed, err)
	}
	if !strings.Contains(listed.Confirm.Restore, "Stopping the agent first is safer") || !strings.Contains(listed.Confirm.Delete, "cannot be undone") {
		t.Errorf("%+v", listed.Confirm)
	}
	made, err := b.NewCheckpoint(ideP, "s1", 0, listed.Folder, " before\nthe refactor ")
	if err != nil || made.Label != "before the refactor" || made.Kind != "manual" || made.Session != "api" {
		t.Fatalf("%+v, %v", made, err)
	}
	if at, err := time.Parse(time.RFC3339, made.Created); err != nil || time.Since(at) > time.Minute {
		t.Errorf("created %q", made.Created)
	}
	writeRepoFile(t, repo, "sub/a.txt", "two\n")
	writeRepoFile(t, repo, "new.txt", "x\n")

	// An agent at work is in what the user is asked, not a refusal.
	b.last = view.SidebarUpdate{TabStatuses: map[string][]view.TabStatusInfo{"s1": {{WindowIdx: 0, Agent: "claude", Activity: "busy"}}}}
	listed, err = b.Checkpoints(ideP, "s1", 0)
	if err != nil || len(listed.Checkpoints) != 1 || !listed.Checkpoints[0].StatsKnown || listed.Checkpoints[0].Files != 2 {
		t.Fatalf("%+v, %v", listed, err)
	}
	if !listed.AgentBusy || !strings.Contains(listed.Confirm.Restore, "working right now") {
		t.Errorf("%+v", listed)
	}
	_, err = b.RestoreCheckpoint(ideP, "s1", 0, t.TempDir(), made.ID)
	wantStatus(t, "another folder", err, http.StatusConflict, "working directory changed")
	_, err = b.RestoreCheckpoint(ideP, "s1", 0, listed.Folder, "20000101-000000.000000000")
	wantStatus(t, "no checkpoint", err, http.StatusNotFound, "no longer exists")
	if _, err := b.RestoreCheckpoint(ideP, "s1", 5, listed.Folder, made.ID); !errors.Is(err, ideapi.ErrNoSuchTab) {
		t.Errorf("no tab: %v", err)
	}

	restored, err := b.RestoreCheckpoint(ideP, "s1", 0, listed.Folder, made.ID)
	if err != nil || restored.Written != 1 || restored.Removed != 1 || restored.Before.Kind != "beforeRestore" || restored.Before.RestoredFrom != made.ID {
		t.Fatalf("%+v, %v", restored, err)
	}
	if content, _ := os.ReadFile(filepath.Join(inst.Path, "a.txt")); string(content) != "one\n" {
		t.Errorf("%q", content)
	}
	// The way back is the one it took.
	if _, err := b.RestoreCheckpoint(ideP, "s1", 0, listed.Folder, restored.Before.ID); err != nil {
		t.Fatal(err)
	}
	if content, _ := os.ReadFile(filepath.Join(repo, "new.txt")); string(content) != "x\n" {
		t.Errorf("not undone: %q", content)
	}
	if err := b.DeleteCheckpoint(ideP, "s1", 0, listed.Folder, made.ID); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, "deleted twice", b.DeleteCheckpoint(ideP, "s1", 0, listed.Folder, made.ID), http.StatusNotFound, "no longer exists")
	if events := b.emitted(); len(events) != 0 {
		t.Errorf("the window loads its sessions again for %v", events)
	}
}

// A terminal at work is no agent.
func TestOnlyAnAgentAtWorkWarnsOfARestore(t *testing.T) {
	pass := func(agent, activity string) view.SidebarUpdate {
		return view.SidebarUpdate{TabStatuses: map[string][]view.TabStatusInfo{"s1": {{Agent: agent, Activity: activity}}}}
	}
	if agentWorks(pass("terminal", "busy"), "s1") || agentWorks(pass("claude", "idle"), "s1") || agentWorks(pass("claude", "busy"), "s2") {
		t.Error("warns of nobody")
	}
	if !agentWorks(pass("claude", "busy"), "s1") || !agentWorks(view.SidebarUpdate{Activities: map[string]string{"s1": "busy"}}, "s1") {
		t.Error("does not warn")
	}
}

// A task from the IDE is the window's: made whole, changed in part, its parts ticked off,
// deleted and brought back as it was.
func TestTheIDEKeepsTheTasks(t *testing.T) {
	b, inst := toolsApp(t, session.FollowedWindow{ID: "tab-2", Index: 2, Name: "codex", Agent: session.AgentCodex})
	due := "2020-12-24T18:00:00+01:00"
	task, err := b.NewTask(ideP, "s1", ideapi.TaskEdit{Title: ptrTo("plan"), Description: ptrTo("d"), Details: ptrTo("long"),
		Status: ptrTo("blocked"), Priority: ptrTo("high"), Tags: ptrTo([]string{"ops"}), DueAt: ptrTo(due), Tab: ptrTo(2)})
	if err != nil {
		t.Fatal(err)
	}
	if task.Title != "plan" || task.Description != "d" || task.Details != "long" || task.Status != "blocked" || task.Priority != "high" ||
		!reflect.DeepEqual(task.Tags, []string{"ops"}) || task.DueAt != "2020-12-24T17:00:00Z" || !task.Overdue ||
		task.SessionID != "s1" || task.Tab != 2 || task.TabID != "tab-2" || task.CompletedAt != "" {
		t.Fatalf("%+v", task)
	}
	plain, err := b.NewTask(ideP, "s1", ideapi.TaskEdit{Title: ptrTo("plain")})
	if err != nil || plain.Status != "pending" || plain.Priority != "medium" || plain.Tab != ideapi.NoTab || plain.DueAt != "" || plain.Overdue {
		t.Fatalf("%+v, %v", plain, err)
	}
	// As the window stores it, and as it reads it.
	stored, err := b.app.GetTasks("s1")
	if err != nil || len(stored) != 2 || stored[1].Status != string(session.TaskStatusBacklog) || stored[0].TabID != "tab-2" {
		t.Fatalf("%+v, %v", stored, err)
	}

	task, err = b.EditTask(ideP, "s1", task.ID, ideapi.TaskEdit{DueAt: ptrTo(""), Status: ptrTo("done"), Tab: ptrTo(ideapi.NoTab)})
	if err != nil || task.DueAt != "" || task.Status != "done" || task.CompletedAt == "" || task.Tab != ideapi.NoTab || task.TabID != "" ||
		task.Title != "plan" || task.Details != "long" || task.Priority != "high" {
		t.Fatalf("%+v, %v", task, err)
	}
	if _, err := b.EditTask(ideP, "s1", task.ID, ideapi.TaskEdit{Tab: ptrTo(9)}); !errors.Is(err, ideapi.ErrNoSuchTab) {
		t.Errorf("no tab: %v", err)
	}

	task, err = b.NewSubtask(ideP, "s1", task.ID, "part")
	if err != nil || len(task.Subtasks) != 1 || task.Subtasks[0].Title != "part" || task.Subtasks[0].Status != "pending" {
		t.Fatalf("%+v, %v", task, err)
	}
	part := task.Subtasks[0].ID
	for _, done := range []bool{true, true, false, true} {
		task, err = b.SetSubtaskDone(ideP, "s1", task.ID, part, done)
		if err != nil || task.Subtasks[0].Done != done {
			t.Fatalf("%t: %+v, %v", done, task, err)
		}
	}
	_, err = b.SetSubtaskDone(ideP, "s1", task.ID, "nope", true)
	wantStatus(t, "no subtask", err, http.StatusNotFound, "no such subtask")

	deleted, err := b.DeleteTask(ideP, "s1", task.ID)
	if err != nil || !reflect.DeepEqual(deleted, task) {
		t.Fatalf("%+v, %v", deleted, err)
	}
	_, err = b.DeleteTask(ideP, "s1", task.ID)
	wantStatus(t, "deleted twice", err, http.StatusNotFound, "no such task")
	back, err := b.RestoreTask(ideP, "s1", deleted)
	if err != nil || !reflect.DeepEqual(back, deleted) {
		t.Fatalf("%+v\n%+v, %v", back, deleted, err)
	}
	_, err = b.RestoreTask(ideP, "s1", deleted)
	wantStatus(t, "restored twice", err, http.StatusConflict, "there already")
	if task, err = b.DeleteSubtask(ideP, "s1", task.ID, part); err != nil || len(task.Subtasks) != 0 {
		t.Fatalf("%+v, %v", task, err)
	}

	// Another writer's changes are seen: an agent may keep the list too.
	other := session.NewTaskManager(inst.Path)
	if err := other.Load(); err != nil {
		t.Fatal(err)
	}
	if err := other.MoveTask(plain.ID, session.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}
	listed, err := b.Tasks(ideP, "s1")
	if err != nil || len(listed) != 2 || listed[0].ID != plain.ID || listed[0].Status != "in-progress" {
		t.Fatalf("%+v, %v", listed, err)
	}
	if events := b.emitted(); len(events) == 0 || events[0] != ideSessionsChangedEvent {
		t.Errorf("the window was told %v", events)
	}
}

// The project's list belongs to no session; and a session's is not the app's while Task
// Master keeps it.
func TestTheProjectsTasksAreApart(t *testing.T) {
	b, inst := toolsApp(t)
	task, err := b.NewTask(ideP, "", ideapi.TaskEdit{Title: ptrTo("release")})
	if err != nil || task.SessionID != "" || task.Tab != ideapi.NoTab {
		t.Fatalf("%+v, %v", task, err)
	}
	if _, err := os.Stat(filepath.Join(inst.Path, ".taskmaster")); !os.IsNotExist(err) {
		t.Errorf("in the session's folder: %v", err)
	}
	deleted, err := b.DeleteTask(ideP, "", task.ID)
	if err != nil {
		t.Fatal(err)
	}
	deleted.SessionID, deleted.TabID = "s1", "main"
	if back, err := b.RestoreTask(ideP, "", deleted); err != nil || back.SessionID != "" || back.TabID != "" {
		t.Fatalf("%+v, %v", back, err)
	}
	if err := b.app.storage.UpdateSettings(func(s *session.Settings) { s.TaskMasterEnabled = true }); err != nil {
		t.Fatal(err)
	}
	_, err = b.Tasks(ideP, "s1")
	wantStatus(t, "Task Master", err, http.StatusConflict, "Task Master is on")
	if listed, err := b.Tasks(ideP, ""); err != nil || len(listed) != 1 {
		t.Fatalf("%+v, %v", listed, err)
	}
}
