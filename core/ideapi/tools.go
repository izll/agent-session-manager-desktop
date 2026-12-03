package ideapi

import (
	"io"
	"net/http"
)

// The third part of docs/api.md: what surrounds a tab in the window — the terminal of
// one on a server, the saved commands, the checkpoints, Claude Code's background agents
// and the tasks.

// NotFound refuses what names nothing there is. 404.
func NotFound(message string) error { return Refusal{http.StatusNotFound, message} }

// Unreachable refuses what needed the tab's server, which did not answer. 502.
func Unreachable(message string) error { return Refusal{http.StatusBadGateway, message} }

// Stream is how the terminal of a tab on a server is opened: no command on this
// computer shows it, so the app passes its bytes on.
type Stream struct {
	// Path is on this API, opened as a WebSocket with the same token.
	Path string `json:"path"`
	// Protocol names what is said over it; a client that does not know it
	// cannot open the terminal.
	Protocol string `json:"protocol"`
}

// Terminal is a tab's terminal on a server, attached.
type Terminal interface {
	io.ReadWriteCloser
	Resize(cols, rows int) error
	// Ended closes when the app ends the attach — the project is switched, the
	// app closes — which a Read may not notice until the network gives up.
	Ended() <-chan struct{}
}

// NoTab stands where a tab's index would, for no tab.
const NoTab = -1

// CommandLibrary is the saved commands: the open project's own first, then the shared
// ones, each most used first.
type CommandLibrary struct {
	Commands []SavedCommand      `json:"commands"`
	Groups   []SavedCommandGroup `json:"groups"`
}

type SavedCommandGroup struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type SavedCommand struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Command     string `json:"command"`
	Description string `json:"description"`
	GroupID     string `json:"groupId"`
	// Project: kept with the open project; otherwise shared by all.
	Project bool `json:"project"`
	// SendEnter only matters for a command typed into the tab ("current"): without
	// it the command is left there for the user to send.
	SendEnter bool `json:"sendEnter"`
	// RunIn is "current", "newtab" or "background".
	RunIn      string             `json:"runIn"`
	Parameters []CommandParameter `json:"parameters"`
}

// CommandParameter is a {{name}} or {{name:default}} in a command.
type CommandParameter struct {
	Name    string `json:"name"`
	Default string `json:"default"`
}

// Runner is a command the files of a tab's folder suggest.
type Runner struct {
	Tool    string `json:"tool"`
	Name    string `json:"name"`
	Command string `json:"command"`
	RunIn   string `json:"runIn"`
	// Saved: the library has it already.
	Saved bool `json:"saved"`
}

// How a tab's own command is doing.
const (
	TabCommandRunning = "running"
	TabCommandStopped = "stopped"
	TabCommandFailed  = "failed"
)

// TabCommand is the command a tab is the home of. Both are "" for a tab with none.
type TabCommand struct {
	Command string `json:"command"`
	State   string `json:"state"`
}

// Checkpoint is a saved state of a work tree.
type Checkpoint struct {
	ID      string `json:"id"`
	Hash    string `json:"hash"`
	Created string `json:"created"`
	Label   string `json:"label"`
	// Kind is "manual", or "beforeRestore" for one a restore took of what it replaced.
	Kind string `json:"kind"`
	// RestoredFrom is, on a "beforeRestore" one, the checkpoint then restored.
	RestoredFrom string `json:"restoredFrom"`
	Session      string `json:"session"`
	// How far it is from the files now; nothing is known without StatsKnown.
	StatsKnown bool `json:"statsKnown"`
	Files      int  `json:"files"`
	Insertions int  `json:"insertions"`
	Deletions  int  `json:"deletions"`
}

// Checkpoints are those of the repository a tab works in.
type Checkpoints struct {
	// Folder is the tab's. Sent back with every change, it says which tree the
	// user was looking at: a tab may since have moved into another.
	Folder string `json:"folder"`
	// Root is the top of the work tree, all of which a checkpoint covers.
	Root string `json:"root"`
	// AgentBusy: an agent of the session works right now.
	AgentBusy   bool              `json:"agentBusy"`
	Confirm     CheckpointConfirm `json:"confirm"`
	Checkpoints []Checkpoint      `json:"checkpoints"`
}

// CheckpointConfirm is what the window says before it does either, for the IDE to say too.
type CheckpointConfirm struct {
	Restore string `json:"restore"`
	Delete  string `json:"delete"`
}

// CheckpointRestored says what a restore did. Before is the checkpoint it took first,
// which undoes it.
type CheckpointRestored struct {
	Before  Checkpoint `json:"before"`
	Written int        `json:"written"`
	Removed int        `json:"removed"`
}

// BackgroundAgent is a Claude Code agent that runs with no terminal.
type BackgroundAgent struct {
	ID string `json:"id"`
	// Conversation is the one it works on.
	Conversation string `json:"conversation"`
	PID          int    `json:"pid"`
	Folder       string `json:"folder"`
	Name         string `json:"name"`
	// Status is in Claude Code's own words.
	Status    string `json:"status"`
	StartedAt string `json:"startedAt"`
}

// What a task can be: the window's words.
var (
	TaskStatuses   = []string{"pending", "in-progress", "done", "blocked", "deferred"}
	TaskPriorities = []string{"low", "medium", "high", "critical"}
)

// Task is a task of a session's list or of the project's. Times are RFC 3339, "" for none.
type Task struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Details     string `json:"details"`
	Status      string `json:"status"`
	Priority    string `json:"priority"`
	DueAt       string `json:"dueAt"`
	// Overdue: past DueAt and not done.
	Overdue  bool      `json:"overdue"`
	Tags     []string  `json:"tags"`
	Subtasks []Subtask `json:"subtasks"`
	// Dependencies are tasks of the same list.
	Dependencies []string `json:"dependencies"`
	// SessionID is whose task it is: sessions in one folder share a list.
	SessionID string `json:"sessionId"`
	// Tab is the index of the tab it is given to in the session asked about, or
	// NoTab. TabID is how the list keeps it, and stays when the tab is gone.
	Tab         int    `json:"tab"`
	TabID       string `json:"tabId"`
	CreatedAt   string `json:"createdAt"`
	UpdatedAt   string `json:"updatedAt"`
	CompletedAt string `json:"completedAt"`
}

type Subtask struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Details     string `json:"details"`
	Status      string `json:"status"`
	Done        bool   `json:"done"`
	CreatedAt   string `json:"createdAt"`
}

// TaskEdit is what a task is to have; what is nil is left as it is.
type TaskEdit struct {
	Title       *string   `json:"title"`
	Description *string   `json:"description"`
	Details     *string   `json:"details"`
	Status      *string   `json:"status"`
	Priority    *string   `json:"priority"`
	Tags        *[]string `json:"tags"`
	// DueAt is RFC 3339; "" takes the deadline off.
	DueAt *string `json:"dueAt"`
	// Tab gives a session's task to one of its tabs; NoTab takes it back.
	Tab *int `json:"tab"`
}

// ToolsBackend is the part of Backend behind the third part's routes.
type ToolsBackend interface {
	// OpenTerminal attaches to a tab on a server. A size of 0 is none.
	OpenTerminal(project, session string, index, cols, rows int) (Terminal, error)

	SavedCommands(project string) (CommandLibrary, error)
	// RunSavedCommand runs a command where the library says, and answers the new
	// tab's index, or NoTab.
	RunSavedCommand(project, session string, index int, command string, values map[string]string) (tab int, err error)
	Runners(project, session string, index int) ([]Runner, error)
	// RunRunner runs one of Runners, named by its command line.
	RunRunner(project, session string, index int, command string) (tab int, err error)
	TabCommand(project, session string, index int) (TabCommand, error)
	StartTabCommand(project, session string, index int) error
	StopTabCommand(project, session string, index int) error

	Checkpoints(project, session string, index int) (Checkpoints, error)
	NewCheckpoint(project, session string, index int, folder, label string) (Checkpoint, error)
	RestoreCheckpoint(project, session string, index int, folder, checkpoint string) (CheckpointRestored, error)
	DeleteCheckpoint(project, session string, index int, folder, checkpoint string) error

	BackgroundAgents(project string) ([]BackgroundAgent, error)
	BackgroundAgentLog(project, agent string) (string, error)
	// AttachBackgroundAgent shows an agent in a new tab of session, or with
	// session "" in a session of its own, in group.
	AttachBackgroundAgent(project, agent, session, group, name string) (Fork, error)
	StopBackgroundAgent(project, agent string) error

	// Tasks and what follows take session "" for the project's own list.
	Tasks(project, session string) ([]Task, error)
	NewTask(project, session string, task TaskEdit) (Task, error)
	EditTask(project, session, task string, edit TaskEdit) (Task, error)
	// DeleteTask answers the task as it was, for RestoreTask to take back.
	DeleteTask(project, session, task string) (Task, error)
	RestoreTask(project, session string, task Task) (Task, error)
	NewSubtask(project, session, task, title string) (Task, error)
	DeleteSubtask(project, session, task, subtask string) (Task, error)
	SetSubtaskDone(project, session, task, subtask string, done bool) (Task, error)
	// SendTask types a task into an agent and sends it. target is the session of
	// a project's task; tab is for a task given to none, or NoTab for the
	// session's own.
	SendTask(project, session, task, target string, tab int) error
}
