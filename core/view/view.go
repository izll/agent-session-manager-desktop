// Package view holds what a frontend is sent about projects, sessions, groups
// and tabs, so the desktop window and a headless daemon describe them the same
// way.
//
// The desktop app does not alias these types: Wails names a type's TypeScript
// namespace after the Go package that defines it, and an alias is invisible to
// that reflection, so the bindings would turn main.SessionInfo into
// view.SessionInfo. It declares its own types over these instead, which
// convert for free.
package view

import "github.com/izll/agent-session-manager-desktop/session"

// ProjectInfo represents project data for frontend
type ProjectInfo struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	IsLocked bool   `json:"isLocked"`
}

// SessionInfo represents session data for frontend
type SessionInfo struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Path            string `json:"path"`
	DiffDir         string `json:"diffDir"` // Folder the diff shows instead of Path; empty when none
	Status          string `json:"status"`
	Agent           string `json:"agent"`
	Color           string `json:"color"`
	BgColor         string `json:"bgColor"`
	FullRowColor    bool   `json:"fullRowColor"`
	GroupID         string `json:"groupId"`
	AutoYes         bool   `json:"autoYes"`
	HideStatusLine  bool   `json:"hideStatusLine"`
	GitHubCounts    string `json:"githubCounts"`
	Notes           string `json:"notes"`
	MainTabNotes    string `json:"mainTabNotes"`
	Favorite        bool   `json:"favorite"`
	ResumeSessionID string `json:"resumeSessionId"`
	// ServerID names the machine this session runs on; empty is this computer.
	ServerID string `json:"serverId,omitempty"`
	// ServerName is the display name, so the sidebar can mark a session
	// without looking every server up itself.
	ServerName string `json:"serverName,omitempty"`
	// TabServerNames maps a tab's window index to the display name of the
	// machine it runs on, for the tabs that run somewhere other than the
	// session itself. Kept beside the tabs rather than inside FollowedWindow,
	// which is stored on disk and must not carry a name that can change.
	TabServerNames    map[int]string           `json:"tabServerNames,omitempty"`
	FollowedWindows   []session.FollowedWindow `json:"followedWindows"`
	MainWindowStopped bool                     `json:"mainWindowStopped"`
	// UpdatedAt is when this session last did anything, for the activity
	// ordering in the sidebar. RFC3339, empty when never recorded.
	UpdatedAt          string `json:"updatedAt,omitempty"`
	TabOrder           []int  `json:"tabOrder"`
	ExtraArgs          string `json:"extraArgs"`
	TabTextColor       string `json:"tabTextColor"`
	TabBackgroundColor string `json:"tabBackgroundColor"`
	TerminalTheme      string `json:"terminalTheme"`
	TerminalFontSize   int    `json:"terminalFontSize"`
	HideViewBar        int    `json:"hideViewBar"`
	HideStatusBar      int    `json:"hideStatusBar"`
	// ViewOrder is the main window's own view bar order; empty follows the
	// global one.
	ViewOrder []string `json:"viewOrder"`
	// The main window isn't always index 0, so the frontend needs it to map a
	// tab back to the session-level palette.
	MainWindowIndex int `json:"mainWindowIndex"`
	LastWindowIndex int `json:"lastWindowIndex"`
	// IsGitRepo drives whether the diff tab is offered at all — outside a
	// repository it could only ever report "not a git repository".
	IsGitRepo bool `json:"isGitRepo"`
}

// GroupInfo represents group data for frontend
type GroupInfo struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Collapsed    bool   `json:"collapsed"`
	Color        string `json:"color"`
	BgColor      string `json:"bgColor"`
	FullRowColor bool   `json:"fullRowColor"`
}

// GroupInfoOf describes a stored group.
func GroupInfoOf(g *session.Group) GroupInfo {
	return GroupInfo{
		ID:           g.ID,
		Name:         g.Name,
		Collapsed:    g.Collapsed,
		Color:        g.Color,
		BgColor:      g.BgColor,
		FullRowColor: g.FullRowColor,
	}
}

// TabStatusInfo contains per-tab status information for multi-agent sessions
type TabStatusInfo struct {
	WindowIdx   int    `json:"windowIdx"`
	Agent       string `json:"agent"`
	Name        string `json:"name"`
	Activity    string `json:"activity"`
	StatusLine  string `json:"statusLine"`
	SpinnerText string `json:"spinnerText"`
	// Yolo: live bypass-permissions (real YOLO) state read from the pane status
	// bar, so the sidebar follows a Shift+Tab toggle inside Claude, not just the
	// stored launch flag. "auto mode" is NOT yolo and reports false here.
	Yolo bool `json:"yolo"`
	// YoloNotInEffect: YOLO was asked for this tab, but the agent's own record
	// says it is not in effect — Codex's background server ignores the flag.
	// Shown as a warning badge rather than no badge, which would read as "not
	// asked for".
	YoloNotInEffect bool `json:"yoloNotInEffect,omitempty"`
	// Unreachable says this tab's machine did not answer for it.
	//
	// Separate from "no activity": a tab on a server that cannot be reached is
	// not idle, and showing it as idle claims to know something about work
	// that is running out of sight. The pane says so instead of picking one of
	// the idle placeholders.
	Unreachable bool `json:"unreachable,omitempty"`
	// Missing says this tab's server answered but holds no window for it.
	//
	// Not an error: the server's multiplexer keeps running on its own, and
	// after this computer restarts a session the tab is simply waiting to be
	// started, which recreates its window there. Without this the pane could
	// only say that attaching failed.
	Missing bool `json:"missing,omitempty"`
	// HideStatusLine: per-tab user preference — the session list omits this
	// tab's status line row when set.
	HideStatusLine bool `json:"hideStatusLine"`
	// RunCommand is the build or server command this tab is the home of,
	// empty for every other tab. Its presence is what gives the tab a ▶/■
	// control, so an agent or plain terminal tab is untouched.
	RunCommand string `json:"runCommand,omitempty"`
	// RunState is how that command is doing: "running", "stopped" (it
	// finished or was never started) or "failed" (it exited non-zero).
	// Empty when the tab is not a runner.
	RunState string `json:"runState,omitempty"`
	// Update: the agent's own notice that a newer version is waiting, read
	// from the same capture as Activity. A blocking one also makes Activity
	// "waiting".
	Update *session.UpdateNotice `json:"update,omitempty"`
}

// TabAvailability says a tab cannot be shown right now, and why.
type TabAvailability struct {
	WindowIdx   int  `json:"windowIdx"`
	Unreachable bool `json:"unreachable,omitempty"`
	Missing     bool `json:"missing,omitempty"`
}

// SidebarUpdate is one status sweep over the active project's sessions: what
// each is doing and what its tabs say, keyed by session ID.
type SidebarUpdate struct {
	ProjectID    string                     `json:"projectId"`
	Activities   map[string]string          `json:"activities"`
	StatusLines  map[string]string          `json:"statusLines"`
	SpinnerTexts map[string]string          `json:"spinnerTexts"`
	TabStatuses  map[string][]TabStatusInfo `json:"tabStatuses"`
	// TabAvailability lists, per session, the tabs that are unreachable or
	// missing on their server — every such tab, whatever it runs.
	//
	// Kept apart from TabStatuses, which by default carries only agent tabs
	// and only for sessions with more than one: the pane of a terminal tab,
	// or of the one agent tab a session has, read its unreachable and missing
	// marks from there and so never saw them.
	TabAvailability map[string][]TabAvailability `json:"tabAvailability"`
	// LastActive carries the activity-ordering timestamps, because the session
	// list itself is only reloaded on events (startup, dialogs). Without this
	// the sidebar showed a live activity dot on a session that the ordering
	// still placed by its startup-time snapshot.
	LastActive map[string]string `json:"lastActive"`
	// ConversationsChanged: a tab was found on another conversation than the one
	// recorded, as after /resume, and the record was updated. The session list holds
	// the recorded one, so it has to be loaded again to show it.
	ConversationsChanged bool `json:"conversationsChanged,omitempty"`
}
