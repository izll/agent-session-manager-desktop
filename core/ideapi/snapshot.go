package ideapi

import (
	"github.com/izll/agent-session-manager-desktop/core/view"
	"github.com/izll/agent-session-manager-desktop/session"
)

// ModelsFunc tells the model and effort a session's tab runs, as far as is known.
type ModelsFunc func(sessionID string, index int) (model, effort string)

// BuildSnapshot joins the sessions as stored with what the last sweep saw of their
// tabs — a sweep with every tab (statusweep.Sweeper.AllTabs), or terminal tabs show
// idle whatever they do. A session that is not running, or a tab stopped, is stopped
// whatever was last read. models may be nil: the tabs then carry no model.
func BuildSnapshot(project string, readOnly bool, instances []*session.Instance, groups []*session.Group, u view.SidebarUpdate, models ModelsFunc, settings *session.Settings) Snapshot {
	snapshot := Snapshot{Project: project, ReadOnly: readOnly, Groups: []Group{}, Sessions: []Session{}}
	if settings != nil {
		snapshot.Settings = Settings{HideStatusLines: settings.HideStatusLines, CompactList: settings.CompactList, ShowAgentIcons: settings.ShowAgentIcons}
	}
	for _, g := range groups {
		snapshot.Groups = append(snapshot.Groups, Group{ID: g.ID, Name: g.Name, Color: g.Color, BgColor: g.BgColor,
			FullRowColor: g.FullRowColor, Collapsed: g.Collapsed})
	}
	for _, inst := range instances {
		snapshot.Sessions = append(snapshot.Sessions, SessionOf(inst, u.TabStatuses[inst.ID], models))
	}
	return snapshot
}

// SessionOf is one session as a snapshot holds it, each tab as read says of it.
func SessionOf(inst *session.Instance, read []view.TabStatusInfo, models ModelsFunc) Session {
	running := inst.Status == session.StatusRunning
	out := Session{
		ID: inst.ID, Name: inst.Name, Path: inst.Path, Agent: string(inst.Agent), Running: running,
		GroupID: inst.GroupID, Favorite: inst.Favorite, Color: inst.Color, BgColor: inst.BgColor,
		FullRowColor: inst.FullRowColor, Tabs: []Tab{},
	}
	seen := map[int]view.TabStatusInfo{}
	for _, status := range read {
		seen[status.WindowIdx] = status
	}
	tabs := map[int]Tab{}
	mainIdx := inst.GetMainWindowIndex()
	main := tabOf(mainIdx, inst.Name, string(inst.Agent), running && !inst.MainWindowStopped, seen)
	main.TextColor, main.BgColor, main.HideStatusLine = inst.TabTextColor, inst.TabBackgroundColor, inst.HideStatusLine
	tabs[mainIdx] = main
	for _, fw := range inst.FollowedWindows {
		agent := string(fw.Agent)
		if agent == "" {
			agent = string(inst.Agent)
		}
		tab := tabOf(fw.Index, fw.Name, agent, running && !fw.Stopped, seen)
		tab.TextColor, tab.BgColor, tab.HideStatusLine = fw.TextColor, fw.BackgroundColor, fw.HideStatusLine
		tabs[fw.Index] = tab
	}
	if models != nil {
		for idx, tab := range tabs {
			if tab.State != "stopped" && tab.Agent != string(session.AgentTerminal) {
				tab.Model, tab.Effort = models(inst.ID, idx)
				tabs[idx] = tab
			}
		}
	}
	// In the order the user dragged them into; a tab the order misses comes after.
	placed := map[int]bool{}
	for _, idx := range inst.GetTabOrder() {
		if tab, ok := tabs[idx]; ok && !placed[idx] {
			out.Tabs = append(out.Tabs, tab)
			placed[idx] = true
		}
	}
	for _, idx := range append([]int{mainIdx}, followedIndexes(inst)...) {
		if !placed[idx] {
			out.Tabs = append(out.Tabs, tabs[idx])
			placed[idx] = true
		}
	}
	return out
}

func followedIndexes(inst *session.Instance) []int {
	out := make([]int, 0, len(inst.FollowedWindows))
	for _, fw := range inst.FollowedWindows {
		out = append(out, fw.Index)
	}
	return out
}

func tabOf(index int, name, agent string, live bool, seen map[int]view.TabStatusInfo) Tab {
	tab := Tab{Index: index, Name: name, Agent: agent, State: "stopped"}
	if !live {
		return tab
	}
	tab.State = "idle"
	if status, ok := seen[index]; ok {
		switch status.Activity {
		case "busy", "waiting":
			tab.State = status.Activity
		}
		tab.StatusLine = status.StatusLine
		tab.Yolo = status.Yolo
		if tab.StatusLine == "" && tab.State == "busy" {
			tab.StatusLine = status.SpinnerText
		}
	}
	return tab
}
