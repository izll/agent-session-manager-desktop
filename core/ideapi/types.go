// Package ideapi is the HTTP interface the JetBrains plugin talks to: loopback
// only, behind a per-launch token, JSON for calls and server-sent events for
// snapshots. The desktop app serves it, with its window or headless
// (asmgr-desktop --serve), and is the one owner of the project it serves: a
// separate process serving the IDE used to take the project's lock from the
// window, or be refused it.
//
// The package is the protocol only — shapes, routes, the snapshot built from
// what the app stores and sweeps, and the discovery file a client finds the
// server by. What the calls do is the Backend's.
package ideapi

import (
	"errors"
	"net/http"
)

// The error words a client is answered with, as {"error": "<word>"}.
var (
	// ErrOwnedByDesktop: another desktop instance owns the project; it can be
	// watched here, not changed. 409.
	ErrOwnedByDesktop = errors.New("owned-by-desktop")
	// ErrNotOpen: the project is not the one the app has open. Only the open
	// one is served; POST /v1/projects/{p}/open switches. 409.
	ErrNotOpen = errors.New("not-open")
	// ErrNoSuchProject: there is no project by that id. 404.
	ErrNoSuchProject = errors.New("no-such-project")
	// ErrNotHeadless: only a headless instance may be shut down from the IDE;
	// a window belongs to the user sitting at it. 403.
	ErrNotHeadless = errors.New("not-headless")
	// ErrChanged: what the client edits was changed since it read it. 409.
	ErrChanged = errors.New("changed")
	// ErrNoSuchTab: the session has no tab of that index. 400.
	ErrNoSuchTab = errors.New("no such tab")
)

// Refusal is a request turned away for a reason only a sentence can say, with
// the status it goes out with.
type Refusal struct {
	Status  int
	Message string
}

func (r Refusal) Error() string { return r.Message }

// BadRequest refuses what can never be done as asked. 400.
func BadRequest(message string) error { return Refusal{http.StatusBadRequest, message} }

// Conflict refuses what cannot be done as things stand now. 409.
func Conflict(message string) error { return Refusal{http.StatusConflict, message} }

// DefaultProject names the storage's unnamed project ("" there), which a URL
// cannot.
const DefaultProject = "default"

// StorageID is the storage's id of an API project id.
func StorageID(project string) string {
	if project == DefaultProject {
		return ""
	}
	return project
}

// ProjectID is the API's id of a storage project id.
func ProjectID(storageID string) string {
	if storageID == "" {
		return DefaultProject
	}
	return storageID
}

// Project is one of the user's projects.
type Project struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Active: the project the app has open, the only one served.
	Active bool `json:"active"`
	// ReadOnly: another instance owns it; Owner says what kind.
	ReadOnly bool   `json:"readOnly"`
	Owner    string `json:"owner"`
}

// Colors is how a row is coloured, as the desktop app's colour dialog sets it: Color the
// name's ("" none, "auto" contrast, "#RRGGBB", "gradient-<name>", "gradient-custom:#A,#B"),
// BgColor a chip behind the name — or, with FullRow, a tint over the whole row.
type Colors struct {
	Color   string `json:"color"`
	BgColor string `json:"bgColor"`
	FullRow bool   `json:"fullRow"`
}

// Group is a group of sessions, as the desktop app's list has them.
type Group struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Color        string `json:"color"`
	BgColor      string `json:"bgColor"`
	FullRowColor bool   `json:"fullRowColor"`
	Collapsed    bool   `json:"collapsed"`
}

// Settings are the desktop app's list settings the plugin follows.
type Settings struct {
	HideStatusLines bool `json:"hideStatusLines"`
	CompactList     bool `json:"compactList"`
	ShowAgentIcons  bool `json:"showAgentIcons"`
}

// Tab is one tab of a session and what it is doing.
type Tab struct {
	Index      int    `json:"index"`
	Name       string `json:"name"`
	Agent      string `json:"agent"`
	State      string `json:"state"` // busy, waiting, idle, stopped
	StatusLine string `json:"statusLine"`
	Model      string `json:"model"`
	Effort     string `json:"effort"`
	// Yolo: the agent runs without asking for approvals.
	Yolo bool `json:"yolo"`
	// TextColor and BgColor colour the tab in the strip ("auto" text: contrast).
	TextColor string `json:"textColor"`
	BgColor   string `json:"bgColor"`
	// HideStatusLine: the user hid this tab's line in the session list.
	HideStatusLine bool `json:"hideStatusLine"`
	// Server is the name of the server the tab runs on; "" is this computer.
	Server string `json:"server"`
	// Update is the agent's own update notice; nil without one, or when the app's list
	// does not show them.
	Update *TabUpdate `json:"update"`
}

// Session is a session with its tabs.
type Session struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	Agent    string `json:"agent"`
	Running  bool   `json:"running"`
	GroupID  string `json:"groupId"`
	Favorite bool   `json:"favorite"`
	Color    string `json:"color"`
	BgColor  string `json:"bgColor"`
	// FullRowColor: BgColor tints the whole row rather than a chip behind the name.
	FullRowColor bool  `json:"fullRowColor"`
	Tabs         []Tab `json:"tabs"`
	// Server is the name of the server the session is on; "" is this computer.
	Server string `json:"server"`
	// Resumed: it continues an earlier conversation, and the app's list marks that.
	Resumed bool `json:"resumed"`
}

// Snapshot is one project's sessions. ReadOnly: another instance owns it.
type Snapshot struct {
	Project  string    `json:"project"`
	ReadOnly bool      `json:"readOnly"`
	Groups   []Group   `json:"groups"`
	Sessions []Session `json:"sessions"`
	Settings Settings  `json:"settings"`
}

// Attach is what a terminal runs to show a tab.
type Attach struct {
	Argv []string          `json:"argv,omitempty"`
	Env  map[string]string `json:"env,omitempty"`
	// Stream comes instead of both for a tab on a server.
	Stream *Stream `json:"stream,omitempty"`
}

// Where a fork of a conversation goes.
const (
	ForkToTab     = "tab"
	ForkToSession = "session"
)

// Fork is where a forked conversation runs.
type Fork struct {
	SessionID string `json:"sessionId"`
	Index     int    `json:"index"`
}

// Conversation is one a tab can be restarted on.
type Conversation struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// At is when it was last used, RFC 3339; "" when the agent does not say.
	At       string `json:"at"`
	Messages int    `json:"messages"`
}

// Change is one changed file.
type Change struct {
	Path string `json:"path"`
	// OldPath is set for a renamed file only.
	OldPath string `json:"oldPath"`
	Status  string `json:"status"` // added, modified, deleted, renamed
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
	Binary  bool   `json:"binary"`
}

// Changes are the changed files where a tab works, their paths relative to Root.
type Changes struct {
	Root  string   `json:"root"`
	Files []Change `json:"files"`
}

// ChangeContent is a changed file whole, before and after. Binary: it is, or is too
// large to show, and both texts are empty.
type ChangeContent struct {
	Before       string `json:"before"`
	After        string `json:"after"`
	BeforeExists bool   `json:"beforeExists"`
	AfterExists  bool   `json:"afterExists"`
	Binary       bool   `json:"binary"`
}

// SessionNotes is the tab index that names the session's own note.
const SessionNotes = -1

// NotePage is one page of a note. One sent without an ID is new and is given one.
type NotePage struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

// Notes is a whole note. Revision stands for its content: sent back with a change,
// it says what the change was made to.
type Notes struct {
	Revision string     `json:"revision"`
	Pages    []NotePage `json:"pages"`
}

// Usage is one of the app's usage rings.
type Usage struct {
	Agent string `json:"agent"`
	// Window is how long the allowance lasts: "5h", "7d", "1d".
	Window string `json:"window"`
	// Percent is how much of it is used, 0 to 100.
	Percent float64 `json:"percent"`
	// ResetsAt is RFC 3339, or "" when not known.
	ResetsAt string `json:"resetsAt"`
}

// Backend is what the server serves: the sessions and what can be done to them.
type Backend interface {
	ToolsBackend
	ComposeBackend
	Projects() ([]Project, error)
	// Open makes project the one the app has open, as picking it in the
	// window does.
	Open(project string) error
	Snapshot(project string) (Snapshot, error)
	// Subscribe sends a snapshot on every change; stop ends it. The channel
	// closes when the project is no longer the open one.
	Subscribe(project string) (changes <-chan Snapshot, stop func())
	NewSession(project, name, path, agent string) (Session, error)
	Start(project, session string) error
	Stop(project, session string) error
	Rename(project, session, name string) error
	NewTab(project, session, agent, name string) (Tab, error)
	CloseTab(project, session string, index int) error
	Attach(project, session string, index int) (Attach, error)
	SetSessionColor(project, session string, colors Colors) error
	SetFavorite(project, session string, favorite bool) error
	// SetGroup moves a session into a group; "" takes it out of every group.
	SetGroup(project, session, group string) error
	SetGroupColor(project, group string, colors Colors) error
	SetGroupCollapsed(project, group string, collapsed bool) error
	RenameTab(project, session string, index int, name string) error
	SetTabColor(project, session string, index int, textColor, bgColor string) error
	// CycleYolo does what the window's YOLO button does and answers what the tab
	// is on afterwards.
	CycleYolo(project, session string, index int) (yolo bool, err error)
	StartTab(project, session string, index int) error
	StopTab(project, session string, index int) error
	RestartTab(project, session string, index int) error
	RedrawTab(project, session string, index int) error
	// DeleteSession puts a session into the app's trash.
	DeleteSession(project, session string) error
	NewGroup(project, name string) (Group, error)
	RenameGroup(project, group, name string) error
	// DeleteGroup leaves the group's sessions, in no group.
	DeleteGroup(project, group string) error
	// Fork branches the tab's conversation; target is ForkToTab or ForkToSession.
	Fork(project, session string, index int, target, name string) (Fork, error)
	// Conversations are those the tab could resume, newest first.
	Conversations(project, session string, index int) ([]Conversation, error)
	Resume(project, session string, index int, conversation string) error
	// SetTabOrder takes every tab's index, in the order wanted.
	SetTabOrder(project, session string, order []int) error
	// MoveSession puts a session before another in the list; "" is the end.
	MoveSession(project, session, before string) error
	// Prompt types text into the tab; submit also sends it.
	Prompt(project, session string, index int, text string, submit bool) error
	// Reply is one of ReplyActions.
	Reply(project, session string, index int, action string) error
	Changes(project, session string, index int) (Changes, error)
	ChangeContent(project, session string, index int, path string) (ChangeContent, error)
	// Notes and SetNotes take SessionNotes for the session's own note.
	Notes(project, session string, index int) (Notes, error)
	// SetNotes stores pages made to revision, or refuses with ErrChanged.
	SetNotes(project, session string, index int, notes Notes) (Notes, error)
	Usage() ([]Usage, error)
	// Shutdown ends a headless app, after the answer has gone out; anything
	// else refuses with ErrNotHeadless.
	Shutdown() error
	InsightBackend
}
