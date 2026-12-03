package main

import (
	"cmp"
	"strings"
	"time"

	"github.com/izll/agent-session-manager-desktop/core/ideapi"
	"github.com/izll/agent-session-manager-desktop/session"
)

// The task lists for the IDE: the project's own, and a session's, which every session in
// the same folder shares. They are the app's lists; with Task Master on, a session's is
// Task Master's, which only the window shows.

var (
	errIDETaskMaster   = ideapi.Conflict("Task Master is on: the session's tasks are in its list, which is shown in the app's window only")
	errIDENoTask       = ideapi.NotFound("there is no such task")
	errIDENoSubtask    = ideapi.NotFound("there is no such subtask")
	errIDETaskThere    = ideapi.Conflict("the task is there already")
	errIDETaskTerminal = ideapi.Conflict("that tab is a terminal: choose one with an agent to send the task to")
)

// ideTasks is a list as a request found it. inst is nil for the project's own.
type ideTasks struct {
	*session.TaskManager
	inst *session.Instance
}

// tasks opens a list, as it is on disk now: an agent may write it too.
func (b *ideBackend) tasks(id string) (ideTasks, error) {
	list, scope := ideTasks{}, ProjectTasksScope
	if id != "" {
		inst, err := b.app.storage.GetInstance(id)
		if err != nil {
			return list, err
		}
		if b.app.taskMasterEnabled() {
			return list, errIDETaskMaster
		}
		list.inst, scope = inst, id
	}
	manager, err := b.app.getTaskManager(scope)
	if err != nil {
		return list, ideRefusal(err)
	}
	list.TaskManager = manager
	return list, manager.Load()
}

// find is a task of the list, or a refusal.
func (l ideTasks) find(task string) (*session.Task, error) {
	found, err := l.GetTask(task)
	if err != nil {
		return nil, errIDENoTask
	}
	return found, nil
}

// answer is a task as it is after a change.
func (l ideTasks) answer(task string) (ideapi.Task, error) {
	found, err := l.find(task)
	if err != nil {
		return ideapi.Task{}, err
	}
	return l.shown(*found), nil
}

// shown is a task as the API has it. The stored words that are not the window's are
// read as the window reads them.
func (l ideTasks) shown(t session.Task) ideapi.Task {
	out := ideapi.Task{
		ID: t.ID, Title: t.Title, Description: t.Description, Details: t.Details,
		Status: shownStatus(t.Status), Priority: shownPriority(t.Priority), Overdue: t.Overdue(time.Now()),
		Tags: t.Tags, Dependencies: t.Dependencies, SessionID: t.SessionID, Tab: ideapi.NoTab, TabID: t.TabID,
		CreatedAt: ideTime(t.CreatedAt), UpdatedAt: ideTime(t.UpdatedAt), DueAt: ideTimeOf(t.DueAt), CompletedAt: ideTimeOf(t.CompletedAt),
	}
	if l.inst != nil && t.SessionID == l.inst.ID {
		if index, _, ok := l.inst.WindowForTabID(t.TabID); ok {
			out.Tab = index
		}
	}
	for _, s := range t.Subtasks {
		status := shownStatus(s.Status)
		if s.Done {
			status = string(session.TaskStatusDone)
		}
		out.Subtasks = append(out.Subtasks, ideapi.Subtask{ID: s.ID, Title: s.Title, Description: s.Description,
			Details: s.Details, Status: status, Done: status == string(session.TaskStatusDone), CreatedAt: ideTime(s.CreatedAt)})
	}
	return out
}

func ideTimeOf(at *time.Time) string {
	if at == nil {
		return ""
	}
	return ideTime(*at)
}

// ideStatusOpen is what the window calls a task nobody started; the list keeps it as
// "backlog".
const ideStatusOpen = "pending"

func shownStatus(status session.TaskStatus) string {
	for _, known := range ideapi.TaskStatuses {
		if string(status) == known {
			return known
		}
	}
	return ideStatusOpen
}

func shownPriority(priority session.TaskPriority) string {
	for _, known := range ideapi.TaskPriorities {
		if string(priority) == known {
			return known
		}
	}
	return string(session.TaskPriorityMedium)
}

func storedStatus(status string) session.TaskStatus {
	if status == ideStatusOpen {
		return session.TaskStatusBacklog
	}
	return session.TaskStatus(status)
}

func (b *ideBackend) Tasks(project, id string) (out []ideapi.Task, err error) {
	err = b.read(project, func() error {
		list, err := b.tasks(id)
		if err != nil {
			return err
		}
		for _, t := range list.GetTasks() {
			out = append(out, list.shown(t))
		}
		return nil
	})
	return out, err
}

// onTasks makes a change to a list in one admission, so that nothing the window does
// comes between what it reads and what it writes, and answers the task it names.
func (b *ideBackend) onTasks(project, id string, do func(list ideTasks) (task string, err error)) (out ideapi.Task, err error) {
	err = b.change(project, func(pid string) error {
		done, err := b.app.beginExpectedProjectMutation(pid)
		if err != nil {
			return err
		}
		defer done()
		list, err := b.tasks(id)
		if err != nil {
			return err
		}
		task, err := do(list)
		if err != nil {
			return err
		}
		out, err = list.answer(task)
		return err
	})
	return out, err
}

// updates is an edit as the list takes one. A tab brings its session along, as in the
// window: its ID means nothing without.
func (l ideTasks) updates(edit ideapi.TaskEdit) (map[string]interface{}, error) {
	out := map[string]interface{}{}
	for name, value := range map[string]*string{"title": edit.Title, "description": edit.Description,
		"details": edit.Details, "priority": edit.Priority, "dueAt": edit.DueAt} {
		if value != nil {
			out[name] = *value
		}
	}
	if edit.Status != nil {
		out["status"] = string(storedStatus(*edit.Status))
	}
	if edit.Tags != nil {
		out["tags"] = *edit.Tags
	}
	if edit.Tab != nil && l.inst != nil {
		out["tabId"] = ""
		if *edit.Tab != ideapi.NoTab {
			id, err := tabIDOf(l.inst, *edit.Tab)
			if err != nil {
				return nil, err
			}
			out["tabId"], out["sessionId"] = id, l.inst.ID
		}
	}
	return out, nil
}

func tabIDOf(inst *session.Instance, index int) (string, error) {
	if fw := yoloTab(inst, index); fw != nil {
		return fw.ID, nil
	}
	if index == inst.GetMainWindowIndex() {
		return session.MainTabID, nil
	}
	return "", ideapi.ErrNoSuchTab
}

// NewTask makes a task with all it is to have. Two writes, as the list has them: a task
// the second of which failed is taken back.
func (b *ideBackend) NewTask(project, id string, edit ideapi.TaskEdit) (ideapi.Task, error) {
	return b.onTasks(project, id, func(list ideTasks) (string, error) {
		title, description, priority, tags := *edit.Title, "", string(session.TaskPriorityMedium), []string{}
		if edit.Description != nil {
			description = *edit.Description
		}
		if edit.Priority != nil {
			priority = *edit.Priority
		}
		if edit.Tags != nil {
			tags = append(tags, *edit.Tags...)
		}
		rest, err := list.updates(ideapi.TaskEdit{Details: edit.Details, Status: edit.Status, DueAt: edit.DueAt, Tab: edit.Tab})
		if err != nil {
			return "", err
		}
		made, err := list.CreateTaskForSession(title, description, session.TaskPriority(priority), tags, id)
		if err != nil || len(rest) == 0 {
			return idOf(made), err
		}
		if err := list.UpdateTask(made.ID, rest); err != nil {
			_ = list.TaskManager.DeleteTask(made.ID)
			return "", err
		}
		return made.ID, nil
	})
}

func idOf(task *session.Task) string {
	if task == nil {
		return ""
	}
	return task.ID
}

func (b *ideBackend) EditTask(project, id, task string, edit ideapi.TaskEdit) (ideapi.Task, error) {
	return b.onTasks(project, id, func(list ideTasks) (string, error) {
		found, err := list.find(task)
		if err != nil {
			return "", err
		}
		updates, err := list.updates(edit)
		if err != nil || len(updates) == 0 {
			return task, err
		}
		// The list would set the time it was done anew.
		if edit.Status != nil && *edit.Status == shownStatus(found.Status) {
			delete(updates, "status")
		}
		return task, list.UpdateTask(task, updates)
	})
}

// DeleteTask answers the whole task: handed to RestoreTask, it is the window's undo.
func (b *ideBackend) DeleteTask(project, id, task string) (out ideapi.Task, err error) {
	err = b.change(project, func(pid string) error {
		done, err := b.app.beginExpectedProjectMutation(pid)
		if err != nil {
			return err
		}
		defer done()
		list, err := b.tasks(id)
		if err != nil {
			return err
		}
		if out, err = list.answer(task); err != nil {
			return err
		}
		return list.TaskManager.DeleteTask(task)
	})
	return out, err
}

// RestoreTask puts a deleted task back under its own ID, which other tasks may depend on.
func (b *ideBackend) RestoreTask(project, id string, task ideapi.Task) (ideapi.Task, error) {
	return b.onTasks(project, id, func(list ideTasks) (string, error) {
		if _, err := list.find(task.ID); err == nil {
			return "", errIDETaskThere
		}
		return task.ID, list.TaskManager.RestoreTask(storedTask(task, id))
	})
}

// storedTask is a task as the list keeps it. One of the project's belongs to no session.
func storedTask(t ideapi.Task, id string) session.Task {
	out := session.Task{ID: t.ID, Title: t.Title, Description: t.Description, Details: t.Details,
		Status: storedStatus(t.Status), Priority: session.TaskPriority(t.Priority),
		Tags: append([]string{}, t.Tags...), Dependencies: append([]string{}, t.Dependencies...), Subtasks: []session.Subtask{},
		CreatedAt: timeOf(t.CreatedAt), UpdatedAt: timeOf(t.UpdatedAt)}
	if id != "" {
		out.SessionID, out.TabID = t.SessionID, t.TabID
	}
	if at := timeOf(t.DueAt); !at.IsZero() {
		out.DueAt = &at
	}
	if at := timeOf(t.CompletedAt); !at.IsZero() {
		out.CompletedAt = &at
	}
	for _, s := range t.Subtasks {
		status := storedStatus(cmp.Or(s.Status, ideStatusOpen))
		if s.Done {
			status = session.TaskStatusDone
		}
		out.Subtasks = append(out.Subtasks, session.Subtask{ID: s.ID, Title: s.Title, Description: s.Description,
			Details: s.Details, Status: status, Done: status == session.TaskStatusDone, CreatedAt: timeOf(s.CreatedAt)})
	}
	return out
}

// timeOf reads a time of the API's; what is none is the zero time.
func timeOf(value string) time.Time {
	at, _ := time.Parse(time.RFC3339, value)
	return at
}

func (b *ideBackend) NewSubtask(project, id, task, title string) (ideapi.Task, error) {
	return b.onTasks(project, id, func(list ideTasks) (string, error) {
		if _, err := list.find(task); err != nil {
			return "", err
		}
		_, err := list.AddSubtask(task, title)
		return task, err
	})
}

// onSubtask changes a subtask that is there.
func (b *ideBackend) onSubtask(project, id, task, subtask string, do func(list ideTasks, found session.Subtask) error) (ideapi.Task, error) {
	return b.onTasks(project, id, func(list ideTasks) (string, error) {
		found, err := list.find(task)
		if err != nil {
			return "", err
		}
		for _, s := range found.Subtasks {
			if s.ID == subtask {
				return task, do(list, s)
			}
		}
		return "", errIDENoSubtask
	})
}

func (b *ideBackend) DeleteSubtask(project, id, task, subtask string) (ideapi.Task, error) {
	return b.onSubtask(project, id, task, subtask, func(list ideTasks, _ session.Subtask) error {
		return list.TaskManager.DeleteSubtask(task, subtask)
	})
}

func (b *ideBackend) SetSubtaskDone(project, id, task, subtask string, done bool) (ideapi.Task, error) {
	return b.onSubtask(project, id, task, subtask, func(list ideTasks, found session.Subtask) error {
		if found.Done == done {
			return nil
		}
		return list.ToggleSubtask(task, subtask)
	})
}

// SendTask types a task into an agent as the window does: into the tab it is given to,
// else into the one asked for. With neither, it is the session's own tab, where the
// window would take the one on screen. The list stays as it is.
func (b *ideBackend) SendTask(project, id, task, target string, index int) error {
	return b.act(project, func(pid string) error {
		target := cmp.Or(id, target)
		list, err := b.tasks(id)
		if err != nil {
			return err
		}
		found, err := list.find(task)
		if err != nil {
			return err
		}
		if list.inst != nil {
			if at, _, ok := list.inst.WindowForTabID(assignedTabIn(id, found.SessionID, found.TabID)); ok {
				index = at
			}
		}
		if index == ideapi.NoTab {
			inst, err := b.app.storage.GetInstance(target)
			if err != nil {
				return err
			}
			index = inst.GetMainWindowIndex()
		}
		// Before the gate: the connection to a server may have to be made first.
		if _, err := b.tabReached(target, index); err != nil {
			return err
		}
		done, err := b.app.beginExpectedProjectMutation(pid)
		if err != nil {
			return err
		}
		defer done()
		tab, err := b.tab(target, index)
		if err != nil {
			return err
		}
		// A shell would run the task's text, line by line.
		if tab.agent == session.AgentTerminal {
			return errIDETaskTerminal
		}
		if err := tab.live(); err != nil {
			return ideRefusal(err)
		}
		prompt, err := list.FormatTaskForAgent(task)
		if err != nil {
			return errIDENoTask
		}
		return tab.inst.SendPromptToWindowWithSubmit(strings.TrimRight(promptText(prompt), "\n"), index, true)
	})
}
