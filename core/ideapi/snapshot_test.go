package ideapi

import (
	"testing"

	"github.com/izll/agent-session-manager-desktop/core/view"
	"github.com/izll/agent-session-manager-desktop/session"
)

// The snapshot: the sessions as stored, each tab with what the sweep saw;
// a session not running, or a tab stopped, is stopped whatever was last read.
func TestTheSnapshotJoinsStorageAndTheSweep(t *testing.T) {
	running := &session.Instance{ID: "a", Name: "api", Path: "/w/api", Agent: session.AgentClaude,
		Status: session.StatusRunning, GroupID: "g1", Favorite: true,
		FollowedWindows: []session.FollowedWindow{
			{Index: 2, Name: "tests", Agent: session.AgentTerminal},
			{Index: 3, Name: "old", Agent: session.AgentCodex, Stopped: true},
		}}
	stopped := &session.Instance{ID: "b", Name: "web", Agent: session.AgentCodex}
	update := view.SidebarUpdate{TabStatuses: map[string][]view.TabStatusInfo{
		"a": {
			{WindowIdx: 0, Activity: "waiting", StatusLine: "Do you want to proceed?"},
			{WindowIdx: 2, Activity: "busy", SpinnerText: "npm test"},
			{WindowIdx: 3, Activity: "busy"},
		},
		"b": {{WindowIdx: 0, Activity: "busy"}},
	}}
	got := BuildSnapshot("p", true, []*session.Instance{running, stopped},
		[]*session.Group{{ID: "g1", Name: "Work", Color: "#fff"}}, update, nil, nil)

	if got.Project != "p" || !got.ReadOnly || len(got.Groups) != 1 || got.Groups[0].Name != "Work" {
		t.Fatalf("snapshot: %+v", got)
	}
	a := got.Sessions[0]
	if !a.Running || !a.Favorite || a.GroupID != "g1" || a.Agent != "claude" || len(a.Tabs) != 3 {
		t.Fatalf("session a: %+v", a)
	}
	if a.Tabs[0].Index != 0 || a.Tabs[0].Name != "api" || a.Tabs[0].State != "waiting" || a.Tabs[0].StatusLine != "Do you want to proceed?" {
		t.Errorf("main tab: %+v", a.Tabs[0])
	}
	// Busy with no status line: its spinner says what it is doing.
	if a.Tabs[1].State != "busy" || a.Tabs[1].StatusLine != "npm test" || a.Tabs[1].Agent != "terminal" {
		t.Errorf("terminal tab: %+v", a.Tabs[1])
	}
	if a.Tabs[2].State != "stopped" {
		t.Errorf("a stopped tab: %+v", a.Tabs[2])
	}
	b := got.Sessions[1]
	if b.Running || b.Tabs[0].State != "stopped" {
		t.Errorf("a stopped session: %+v", b)
	}
}

// The tabs in the order the user dragged them into.
func TestTabsFollowTheTabOrder(t *testing.T) {
	inst := &session.Instance{ID: "a", Name: "api", Status: session.StatusRunning, TabOrder: []int{2, 0},
		FollowedWindows: []session.FollowedWindow{{Index: 2, Name: "tests"}}}
	got := BuildSnapshot("p", false, []*session.Instance{inst}, nil, view.SidebarUpdate{}, nil, nil)
	if tabs := got.Sessions[0].Tabs; len(tabs) != 2 || tabs[0].Index != 2 || tabs[1].Index != 0 || tabs[0].State != "idle" {
		t.Fatalf("tabs: %+v", tabs)
	}
}

// What model a tab runs, and at what effort, for the tabs that run one.
func TestLiveTabsCarryTheirModel(t *testing.T) {
	inst := &session.Instance{ID: "a", Name: "api", Agent: session.AgentClaude, Status: session.StatusRunning,
		FollowedWindows: []session.FollowedWindow{{Index: 2, Name: "old", Agent: session.AgentCodex, Stopped: true}}}
	models := func(sessionID string, index int) (string, string) {
		return "claude-opus-5-5", "high"
	}
	tabs := BuildSnapshot("p", false, []*session.Instance{inst}, nil, view.SidebarUpdate{}, models, nil).Sessions[0].Tabs
	if tabs[0].Model != "claude-opus-5-5" || tabs[0].Effort != "high" {
		t.Fatalf("live tab: %+v", tabs[0])
	}
	if tabs[1].Model != "" {
		t.Fatalf("a stopped tab runs no model: %+v", tabs[1])
	}
}

// How the desktop app colours and shows its list: the plugin draws it the same way.
func TestTheSnapshotCarriesTheListsLook(t *testing.T) {
	inst := &session.Instance{ID: "a", Name: "api", Status: session.StatusRunning,
		Color: "#FF6B6B", BgColor: "#000000", FullRowColor: true, HideStatusLine: true,
		TabTextColor: "auto", TabBackgroundColor: "#4B0082",
		FollowedWindows: []session.FollowedWindow{{Index: 2, Name: "tests", TextColor: "#FFFFFF", BackgroundColor: "#006400", HideStatusLine: true}}}
	update := view.SidebarUpdate{TabStatuses: map[string][]view.TabStatusInfo{"a": {{WindowIdx: 0, Activity: "busy", Yolo: true}}}}
	settings := &session.Settings{HideStatusLines: true, CompactList: true}
	got := BuildSnapshot("p", false, []*session.Instance{inst},
		[]*session.Group{{ID: "g", Name: "Work", BgColor: "#6BCB77", FullRowColor: true}}, update, nil, settings)
	a := got.Sessions[0]
	if a.Color != "#FF6B6B" || a.BgColor != "#000000" || !a.FullRowColor {
		t.Errorf("session colours: %+v", a)
	}
	if main := a.Tabs[0]; main.TextColor != "auto" || main.BgColor != "#4B0082" || !main.HideStatusLine || !main.Yolo {
		t.Errorf("main tab: %+v", main)
	}
	if tab := a.Tabs[1]; tab.TextColor != "#FFFFFF" || tab.BgColor != "#006400" || !tab.HideStatusLine || tab.Yolo {
		t.Errorf("followed tab: %+v", tab)
	}
	if g := got.Groups[0]; g.BgColor != "#6BCB77" || !g.FullRowColor {
		t.Errorf("group: %+v", g)
	}
	if !got.Settings.HideStatusLines || !got.Settings.CompactList {
		t.Errorf("settings: %+v", got.Settings)
	}
}
