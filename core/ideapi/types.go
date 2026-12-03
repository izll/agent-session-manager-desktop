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

import "errors"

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
)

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
	Argv []string          `json:"argv"`
	Env  map[string]string `json:"env"`
}

// Backend is what the server serves: the sessions and what can be done to them.
type Backend interface {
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
	// Shutdown ends a headless app, after the answer has gone out; anything
	// else refuses with ErrNotHeadless.
	Shutdown() error
}
