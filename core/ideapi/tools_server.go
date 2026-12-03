package ideapi

import (
	"net/http"
	"slices"
	"strings"
	"time"
)

// maxTaskBody is a task with everything in it; its details may hold a whole plan.
const maxTaskBody = 1 << 20

func (s *server) toolsRoutes(mux *http.ServeMux) {
	const project = "/v1/projects/{p}"
	const session = project + "/sessions/{s}"
	const tab = session + "/tabs/{i}"
	mux.HandleFunc("GET "+tab+"/stream", s.handleStream)
	mux.HandleFunc("GET "+project+"/commands", s.handleCommands)
	mux.HandleFunc("POST "+tab+"/commands/{c}/run", s.handleRunCommand)
	mux.HandleFunc("GET "+tab+"/runners", s.handleRunners)
	mux.HandleFunc("POST "+tab+"/runners/run", s.handleRunRunner)
	mux.HandleFunc("GET "+tab+"/run", s.handleTabCommand)
	mux.HandleFunc("POST "+tab+"/run/start", onTab(s.backend.StartTabCommand))
	mux.HandleFunc("POST "+tab+"/run/stop", onTab(s.backend.StopTabCommand))
	mux.HandleFunc("GET "+tab+"/checkpoints", s.handleCheckpoints)
	mux.HandleFunc("POST "+tab+"/checkpoints", s.handleNewCheckpoint)
	mux.HandleFunc("POST "+tab+"/checkpoints/{c}/restore", s.handleRestoreCheckpoint)
	mux.HandleFunc("DELETE "+tab+"/checkpoints/{c}", s.handleDeleteCheckpoint)
	mux.HandleFunc("GET "+project+"/background-agents", s.handleBackgroundAgents)
	mux.HandleFunc("GET "+project+"/background-agents/{a}/log", s.handleBackgroundAgentLog)
	mux.HandleFunc("POST "+project+"/background-agents/{a}/attach", s.handleAttachBackgroundAgent)
	mux.HandleFunc("POST "+project+"/background-agents/{a}/stop", s.handleStopBackgroundAgent)
	// The project's own list and a session's are the same kind of list: without
	// {s} the session is "".
	for _, owner := range []string{project, session} {
		tasks := owner + "/tasks"
		mux.HandleFunc("GET "+tasks, s.handleTasks)
		mux.HandleFunc("POST "+tasks, s.handleNewTask)
		mux.HandleFunc("POST "+tasks+"/restore", s.handleRestoreTask)
		mux.HandleFunc("PATCH "+tasks+"/{t}", s.handleEditTask)
		mux.HandleFunc("DELETE "+tasks+"/{t}", s.handleDeleteTask)
		mux.HandleFunc("POST "+tasks+"/{t}/send", s.handleSendTask)
		mux.HandleFunc("POST "+tasks+"/{t}/subtasks", s.handleNewSubtask)
		mux.HandleFunc("DELETE "+tasks+"/{t}/subtasks/{u}", s.handleDeleteSubtask)
		mux.HandleFunc("POST "+tasks+"/{t}/subtasks/{u}/done", s.handleSubtaskDone)
	}
}

func (s *server) handleCommands(w http.ResponseWriter, r *http.Request) {
	library, err := s.backend.SavedCommands(r.PathValue("p"))
	library.Commands = nonNil(library.Commands)
	library.Groups = nonNil(library.Groups)
	for i := range library.Commands {
		library.Commands[i].Parameters = nonNil(library.Commands[i].Parameters)
	}
	reply(w, library, err)
}

// replyTab answers where a command runs: a tab's index, or NoTab.
func replyTab(w http.ResponseWriter, index int, err error) {
	reply(w, map[string]int{"index": index}, err)
}

// handleRunCommand refuses a value the window's one-line fields could not hold: typed
// into a shell, a line break in one runs what comes before it.
func (s *server) handleRunCommand(w http.ResponseWriter, r *http.Request) {
	index, ok := tabIndex(w, r)
	var body struct{ Values map[string]string }
	if !ok || !readBody(w, r, &body) {
		return
	}
	for name, value := range body.Values {
		if strings.ContainsFunc(value, isControl) {
			writeError(w, http.StatusBadRequest, "the value of "+name+" has a line break or another control character in it")
			return
		}
	}
	tab, err := s.backend.RunSavedCommand(r.PathValue("p"), r.PathValue("s"), index, r.PathValue("c"), body.Values)
	replyTab(w, tab, err)
}

func isControl(r rune) bool { return r < 0x20 || r >= 0x7f && r <= 0x9f }

func (s *server) handleRunners(w http.ResponseWriter, r *http.Request) {
	if index, ok := tabIndex(w, r); ok {
		runners, err := s.backend.Runners(r.PathValue("p"), r.PathValue("s"), index)
		reply(w, nonNil(runners), err)
	}
}

func (s *server) handleRunRunner(w http.ResponseWriter, r *http.Request) {
	index, ok := tabIndex(w, r)
	var body struct{ Command string }
	if !ok || !readBody(w, r, &body) {
		return
	}
	if body.Command == "" {
		writeError(w, http.StatusBadRequest, "which command is not said")
		return
	}
	tab, err := s.backend.RunRunner(r.PathValue("p"), r.PathValue("s"), index, body.Command)
	replyTab(w, tab, err)
}

func (s *server) handleTabCommand(w http.ResponseWriter, r *http.Request) {
	if index, ok := tabIndex(w, r); ok {
		command, err := s.backend.TabCommand(r.PathValue("p"), r.PathValue("s"), index)
		reply(w, command, err)
	}
}

func (s *server) handleCheckpoints(w http.ResponseWriter, r *http.Request) {
	if index, ok := tabIndex(w, r); ok {
		checkpoints, err := s.backend.Checkpoints(r.PathValue("p"), r.PathValue("s"), index)
		checkpoints.Checkpoints = nonNil(checkpoints.Checkpoints)
		reply(w, checkpoints, err)
	}
}

// hasFolder refuses a change that does not say which tree it is meant for.
func hasFolder(w http.ResponseWriter, folder string) bool {
	if folder == "" {
		writeError(w, http.StatusBadRequest, "which folder is not said: it comes with the list of checkpoints")
	}
	return folder != ""
}

func (s *server) handleNewCheckpoint(w http.ResponseWriter, r *http.Request) {
	index, ok := tabIndex(w, r)
	var body struct{ Folder, Label string }
	if !ok || !readBody(w, r, &body) || !hasFolder(w, body.Folder) {
		return
	}
	checkpoint, err := s.backend.NewCheckpoint(r.PathValue("p"), r.PathValue("s"), index, body.Folder, body.Label)
	reply(w, checkpoint, err)
}

func (s *server) handleRestoreCheckpoint(w http.ResponseWriter, r *http.Request) {
	index, ok := tabIndex(w, r)
	var body struct{ Folder string }
	if !ok || !readBody(w, r, &body) || !hasFolder(w, body.Folder) {
		return
	}
	restored, err := s.backend.RestoreCheckpoint(r.PathValue("p"), r.PathValue("s"), index, body.Folder, r.PathValue("c"))
	reply(w, restored, err)
}

func (s *server) handleDeleteCheckpoint(w http.ResponseWriter, r *http.Request) {
	index, ok := tabIndex(w, r)
	folder := r.URL.Query().Get("folder")
	if ok && hasFolder(w, folder) {
		done(w, s.backend.DeleteCheckpoint(r.PathValue("p"), r.PathValue("s"), index, folder, r.PathValue("c")))
	}
}

func (s *server) handleBackgroundAgents(w http.ResponseWriter, r *http.Request) {
	agents, err := s.backend.BackgroundAgents(r.PathValue("p"))
	reply(w, nonNil(agents), err)
}

func (s *server) handleBackgroundAgentLog(w http.ResponseWriter, r *http.Request) {
	text, err := s.backend.BackgroundAgentLog(r.PathValue("p"), r.PathValue("a"))
	reply(w, map[string]string{"text": text}, err)
}

func (s *server) handleAttachBackgroundAgent(w http.ResponseWriter, r *http.Request) {
	var body struct{ SessionID, GroupID, Name string }
	if !readBody(w, r, &body) {
		return
	}
	at, err := s.backend.AttachBackgroundAgent(r.PathValue("p"), r.PathValue("a"), body.SessionID, body.GroupID, strings.TrimSpace(body.Name))
	reply(w, at, err)
}

func (s *server) handleStopBackgroundAgent(w http.ResponseWriter, r *http.Request) {
	done(w, s.backend.StopBackgroundAgent(r.PathValue("p"), r.PathValue("a")))
}

// completeTask gives a task's lists as empty rather than null, as complete does.
func completeTask(t Task) Task {
	t.Tags = nonNil(t.Tags)
	t.Subtasks = nonNil(t.Subtasks)
	t.Dependencies = nonNil(t.Dependencies)
	return t
}

func replyTask(w http.ResponseWriter, task Task, err error) {
	reply(w, completeTask(task), err)
}

func (s *server) handleTasks(w http.ResponseWriter, r *http.Request) {
	tasks, err := s.backend.Tasks(r.PathValue("p"), r.PathValue("s"))
	tasks = nonNil(tasks)
	for i := range tasks {
		tasks[i] = completeTask(tasks[i])
	}
	reply(w, tasks, err)
}

// readTaskEdit reads an edit and refuses one a list could not show: the app stores
// what it is given.
func readTaskEdit(w http.ResponseWriter, r *http.Request) (TaskEdit, bool) {
	var edit TaskEdit
	if !readBodyUpTo(w, r, maxTaskBody, http.StatusRequestEntityTooLarge, &edit) {
		return edit, false
	}
	if edit.Title != nil {
		*edit.Title = strings.TrimSpace(*edit.Title)
	}
	wrong := ""
	switch {
	case edit.Title != nil && *edit.Title == "":
		wrong = "a task needs a title"
	case edit.Status != nil && !slices.Contains(TaskStatuses, *edit.Status):
		wrong = "status is one of " + strings.Join(TaskStatuses, ", ")
	case edit.Priority != nil && !slices.Contains(TaskPriorities, *edit.Priority):
		wrong = "priority is one of " + strings.Join(TaskPriorities, ", ")
	case edit.DueAt != nil && *edit.DueAt != "" && !isTime(*edit.DueAt):
		wrong = "dueAt is a time like 2026-12-24T18:00:00+01:00, or empty for none"
	case edit.Tab != nil && r.PathValue("s") == "":
		wrong = "a task of the project belongs to no tab"
	case edit.Tab != nil && *edit.Tab < NoTab:
		wrong = ErrNoSuchTab.Error()
	}
	if wrong != "" {
		writeError(w, http.StatusBadRequest, wrong)
	}
	return edit, wrong == ""
}

func isTime(value string) bool {
	_, err := time.Parse(time.RFC3339, value)
	return err == nil
}

func (s *server) handleNewTask(w http.ResponseWriter, r *http.Request) {
	edit, ok := readTaskEdit(w, r)
	if !ok {
		return
	}
	if edit.Title == nil {
		writeError(w, http.StatusBadRequest, "a task needs a title")
		return
	}
	task, err := s.backend.NewTask(r.PathValue("p"), r.PathValue("s"), edit)
	replyTask(w, task, err)
}

func (s *server) handleEditTask(w http.ResponseWriter, r *http.Request) {
	if edit, ok := readTaskEdit(w, r); ok {
		task, err := s.backend.EditTask(r.PathValue("p"), r.PathValue("s"), r.PathValue("t"), edit)
		replyTask(w, task, err)
	}
}

func (s *server) handleDeleteTask(w http.ResponseWriter, r *http.Request) {
	task, err := s.backend.DeleteTask(r.PathValue("p"), r.PathValue("s"), r.PathValue("t"))
	replyTask(w, task, err)
}

// handleRestoreTask takes back what a delete answered. Its size is not held to that of
// an edit: what was deleted may have grown by many of those, or in the window.
func (s *server) handleRestoreTask(w http.ResponseWriter, r *http.Request) {
	var task Task
	if !readBodyUpTo(w, r, 16*maxTaskBody, http.StatusRequestEntityTooLarge, &task) {
		return
	}
	if task.ID == "" || !slices.Contains(TaskStatuses, task.Status) || !slices.Contains(TaskPriorities, task.Priority) {
		writeError(w, http.StatusBadRequest, "that is not a deleted task")
		return
	}
	restored, err := s.backend.RestoreTask(r.PathValue("p"), r.PathValue("s"), task)
	replyTask(w, restored, err)
}

func (s *server) handleSendTask(w http.ResponseWriter, r *http.Request) {
	body := struct {
		SessionID string
		Tab       int
	}{Tab: NoTab}
	if !readBody(w, r, &body) {
		return
	}
	switch {
	case r.PathValue("s") == "" && body.SessionID == "":
		writeError(w, http.StatusBadRequest, "which session to send it to is not said")
	case body.Tab < NoTab:
		writeError(w, http.StatusBadRequest, ErrNoSuchTab.Error())
	default:
		done(w, s.backend.SendTask(r.PathValue("p"), r.PathValue("s"), r.PathValue("t"), body.SessionID, body.Tab))
	}
}

func (s *server) handleNewSubtask(w http.ResponseWriter, r *http.Request) {
	var body struct{ Title string }
	if !readBody(w, r, &body) {
		return
	}
	title := strings.TrimSpace(body.Title)
	if title == "" {
		writeError(w, http.StatusBadRequest, "a subtask needs a title")
		return
	}
	task, err := s.backend.NewSubtask(r.PathValue("p"), r.PathValue("s"), r.PathValue("t"), title)
	replyTask(w, task, err)
}

func (s *server) handleDeleteSubtask(w http.ResponseWriter, r *http.Request) {
	task, err := s.backend.DeleteSubtask(r.PathValue("p"), r.PathValue("s"), r.PathValue("t"), r.PathValue("u"))
	replyTask(w, task, err)
}

// handleSubtaskDone sets, where the window toggles: asking twice must not undo it.
func (s *server) handleSubtaskDone(w http.ResponseWriter, r *http.Request) {
	var body struct{ Done *bool }
	if !readBody(w, r, &body) {
		return
	}
	if body.Done == nil {
		writeError(w, http.StatusBadRequest, "bad request body")
		return
	}
	task, err := s.backend.SetSubtaskDone(r.PathValue("p"), r.PathValue("s"), r.PathValue("t"), r.PathValue("u"), *body.Done)
	replyTask(w, task, err)
}
