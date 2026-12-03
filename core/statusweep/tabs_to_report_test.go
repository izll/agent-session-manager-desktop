package statusweep

import (
	"reflect"
	"testing"

	"github.com/izll/agent-session-manager-desktop/core/view"
)

func windows(tabs []view.TabStatusInfo) []int {
	var idx []int
	for _, tab := range tabs {
		idx = append(idx, tab.WindowIdx)
	}
	return idx
}

var (
	agent0 = view.TabStatusInfo{WindowIdx: 0, Agent: "claude", Activity: "busy"}
	agent1 = view.TabStatusInfo{WindowIdx: 1, Agent: "codex", Activity: "waiting"}
	shell  = view.TabStatusInfo{WindowIdx: 2, Agent: "terminal"}
	runner = view.TabStatusInfo{WindowIdx: 3, Agent: "terminal", RunCommand: "make", RunState: "running"}
)

// The sessions a pass can meet, as the pass reads their tabs.
var passSessions = map[string]sessionResult{
	"one agent":       {instID: "a", tabs: []view.TabStatusInfo{agent0, shell}},
	"two agents":      {instID: "b", tabs: []view.TabStatusInfo{agent0, agent1, shell}},
	"agents, runner":  {instID: "c", tabs: []view.TabStatusInfo{agent0, runner, agent1}},
	"nothing read":    {instID: "d"},
	"only a terminal": {instID: "e", tabs: []view.TabStatusInfo{shell}},
	"only runners":    {instID: "f", tabs: []view.TabStatusInfo{shell, runner}},
}

// By default a session's tabs are sent only when it has more than one agent
// tab, and then only those; AllTabs sends every tab of any session.
func TestTabsToReport(t *testing.T) {
	for name, test := range map[string]struct {
		allTabs bool
		want    []int
	}{
		"one agent":           {false, nil},
		"two agents":          {false, []int{0, 1}},
		"agents, runner":      {false, []int{0, 1}},
		"only a terminal":     {false, nil},
		"nothing read":        {false, nil},
		"all/one agent":       {true, []int{0, 2}},
		"all/two agents":      {true, []int{0, 1, 2}},
		"all/nothing read":    {true, nil},
		"all/only a terminal": {true, []int{2}},
		"all/agents, runner":  {true, []int{0, 3, 1}},
	} {
		sr := passSessions[name]
		if test.allTabs {
			sr = passSessions[name[len("all/"):]]
		}
		got := tabsToReport(sr, test.allTabs)
		if (got == nil) != (test.want == nil) || !reflect.DeepEqual(windows(got), test.want) {
			t.Errorf("%s: sent %v, want %v", name, windows(got), test.want)
		}
	}
}

// passOf builds TabStatuses as Sweep does from the sessions read.
func passOf(allTabs bool) view.SidebarUpdate {
	u := view.SidebarUpdate{ProjectID: "p", Activities: map[string]string{"a": "busy"},
		TabStatuses: map[string][]view.TabStatusInfo{}}
	for _, sr := range passSessions {
		if tabs := tabsToReport(sr, allTabs); tabs != nil {
			u.TabStatuses[sr.instID] = tabs
		}
	}
	return u
}

// One sweep with every tab serves the sidebar too: filtered, it is exactly the
// pass the sidebar was sent before, field for field.
func TestForSidebarIsThePassWithoutAllTabs(t *testing.T) {
	if got, want := ForSidebar(passOf(true)), passOf(false); !reflect.DeepEqual(got, want) {
		t.Fatalf("filtered %+v\nwant %+v", got.TabStatuses, want.TabStatuses)
	}
	every := passOf(true)
	before := len(every.TabStatuses)
	ForSidebar(every)
	if len(every.TabStatuses) != before {
		t.Fatal("filtering changed the pass it was given; the IDE reads that one")
	}
}
