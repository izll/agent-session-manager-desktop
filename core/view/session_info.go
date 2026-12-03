package view

import (
	"time"

	"github.com/izll/agent-session-manager-desktop/session"
)

// ServerNamer names a server for display. The server list lives in storage the
// caller owns, so the caller resolves it.
type ServerNamer interface {
	// ServerDisplayName is empty for this computer (serverID ""), so a local
	// session carries no marker.
	ServerDisplayName(serverID string) string
}

// ServerNamerFunc lets a plain function, or a method value, be a ServerNamer.
type ServerNamerFunc func(serverID string) string

// ServerDisplayName calls f.
func (f ServerNamerFunc) ServerDisplayName(serverID string) string { return f(serverID) }

// InstanceToSessionInfo describes a session for the frontend.
//
// For a running local session it also corrects inst.MainWindowStopped when the
// main pane has died, which is why it takes the instance itself.
func InstanceToSessionInfo(inst *session.Instance, namer ServerNamer) SessionInfo {
	mainStopped := inst.MainWindowStopped
	// Auto-detect dead main pane from tmux (handles pre-existing sessions)
	//
	// Skipped for a session on a server: this is a probe per session on a path
	// the session list walks in full, and the answer only corrects state for
	// sessions that predate the app's own bookkeeping. Paying a round trip per
	// remote session for it made an ordinary list refresh wait on the network.
	// A remote session's parked main window is reported by the poller instead.
	if inst.Status == session.StatusRunning && !mainStopped && inst.ServerID == "" {
		if inst.IsMainWindowDead() {
			mainStopped = true
			inst.MainWindowStopped = true
		}
	}
	return SessionInfo{
		ID:                 inst.ID,
		Name:               inst.Name,
		Path:               inst.Path,
		DiffDir:            inst.DiffDir,
		Status:             string(inst.Status),
		Agent:              string(inst.Agent),
		Color:              inst.Color,
		BgColor:            inst.BgColor,
		FullRowColor:       inst.FullRowColor,
		GroupID:            inst.GroupID,
		AutoYes:            inst.AutoYes,
		HideStatusLine:     inst.HideStatusLine,
		GitHubCounts:       inst.GitHubCounts,
		Notes:              inst.Notes,
		MainTabNotes:       inst.MainTabNotes,
		Favorite:           inst.Favorite,
		ResumeSessionID:    inst.ResumeSessionID,
		ServerID:           inst.ServerID,
		ServerName:         namer.ServerDisplayName(inst.ServerID),
		TabServerNames:     TabServerNames(inst, namer),
		FollowedWindows:    inst.FollowedWindows,
		MainWindowStopped:  mainStopped,
		UpdatedAt:          FormatSessionTimestamp(LastActivityTime(inst)),
		TabOrder:           inst.GetTabOrder(),
		ExtraArgs:          inst.ExtraArgs,
		TabTextColor:       inst.TabTextColor,
		TabBackgroundColor: inst.TabBackgroundColor,
		TerminalTheme:      inst.TerminalTheme,
		TerminalFontSize:   inst.TerminalFontSize,
		HideViewBar:        inst.HideViewBar,
		HideStatusBar:      inst.HideStatusBar,
		ViewOrder:          inst.ViewOrder,
		MainWindowIndex:    inst.GetMainWindowIndex(),
		LastWindowIndex:    inst.LastWindowIndex,
		IsGitRepo:          inst.IsGitRepo(),
	}
}

// TabServerNames names the machines this session's tabs run on.
//
// Only the tabs that sit somewhere other than the session itself: a name on
// every tab of a local session would be noise, and the session already carries
// its own.
func TabServerNames(inst *session.Instance, namer ServerNamer) map[int]string {
	var names map[int]string
	for _, window := range inst.FollowedWindows {
		if window.ServerID == "" || window.ServerID == inst.ServerID {
			continue
		}
		if names == nil {
			names = make(map[int]string, 2)
		}
		names[window.Index] = namer.ServerDisplayName(window.ServerID)
	}
	return names
}

// FormatSessionTimestamp renders a session's last-activity time for the
// frontend, or "" when it has none — a zero time formatted would read as the
// year 1, and sort as the oldest thing on the list.
func FormatSessionTimestamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339)
}

// LastActivityTime is what the sidebar's activity ordering sorts on: when an
// agent here was last seen working or a terminal tab last printed, falling back to when the session was last
// started or stopped.
//
// The fallback matters for a session that has not run since the app started —
// nothing has observed it working, and without it every such session would
// collapse into one undated group at the bottom.
func LastActivityTime(inst *session.Instance) time.Time {
	if inst.LastActiveAt.After(inst.UpdatedAt) {
		return inst.LastActiveAt
	}
	return inst.UpdatedAt
}
