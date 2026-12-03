package main

import (
	"strings"
	"testing"

	"github.com/izll/agent-session-manager-desktop/core/tabmodel"
)

func TestADuplicateIsNamedByItsTabs(t *testing.T) {
	processes := []tabmodel.ClaudeProcess{{PID: 10, ConversationID: "aaa"}, {PID: 11, ConversationID: "aaa"}, {PID: 12, ConversationID: "bbb"}, {PID: 13, ConversationID: "ccc"}, {PID: 14, ConversationID: "ccc"}}
	panes := parsePaneListing("100\twork_gui_2_99\t2\tweb\n" +
		"100\twork\t2\tweb\n" +
		"200\twork\t6\tcrawling\n" +
		"300\tother\t0\tclaude\n")
	if panes[100].session != "work" {
		t.Fatalf("the mirror's entry won: %+v", panes[100])
	}
	// Whichever comes first.
	if other := parsePaneListing("100\twork\t2\tweb\n100\twork_gui_2_99\t2\tweb\n"); other[100].session != "work" {
		t.Fatalf("the mirror's entry won: %+v", other[100])
	}
	parent := tabmodel.ParseParents(" 10 100\n 11 50\n 50 200\n 12 300\n 13 1\n 14 1\n")
	places := placesOf([]int{10, 11, 13, 14}, panes, parent)
	describe := func(pane paneAt) tabPlace {
		place := tabPlace{name: pane.session + " › " + pane.name}
		if pane.session == "work" {
			place.sessionID = "work-id"
		}
		return place
	}
	got := findDuplicateConversations(processes, places, describe, "outside")
	if len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	if got[0].ConversationID != "aaa" || strings.Join(got[0].Places, ",") != "work › web,work › crawling" {
		t.Fatalf("aaa: %+v", got[0])
	}
	// The tabs to mark, by the base session's window index.
	if len(got[0].Tabs) != 2 || got[0].Tabs[0] != (DuplicateTab{"work-id", 2, 0}) || got[0].Tabs[1] != (DuplicateTab{"work-id", 6, 1}) {
		t.Fatalf("tabs: %+v", got[0].Tabs)
	}
	if len(got[1].Tabs) != 0 {
		t.Fatalf("tabs outside the app: %+v", got[1].Tabs)
	}
	// Claude started outside the app counts too, as it writes to the same history.
	if strings.Join(got[1].Places, ",") != "outside,outside" {
		t.Fatalf("ccc: %+v", got[1])
	}
}

func TestADuplicateIsReportedOnceUntilItChanges(t *testing.T) {
	first := []DuplicateConversation{{ConversationID: "a", Places: []string{"x", "y"}}}
	same := []DuplicateConversation{{ConversationID: "a", Places: []string{"x", "y"}}}
	moved := []DuplicateConversation{{ConversationID: "a", Places: []string{"x", "z"}}}
	if duplicatesKey(first) != duplicatesKey(same) || duplicatesKey(first) == duplicatesKey(moved) || duplicatesKey(nil) == duplicatesKey(first) {
		t.Fatal("keys")
	}
}

// The IDE plugin's mirrors (_ide_) are mirrors too: a pane seen through one is still
// the session's own tab, and named by the session.
func TestAnIDEMirrorIsNotTakenForTheSession(t *testing.T) {
	if panes := parsePaneListing("100\twork_ide_2_99\t2\tweb\n100\twork\t2\tweb\n"); panes[100].session != "work" {
		t.Fatalf("the IDE mirror's entry won: %+v", panes[100])
	}
	for name, want := range map[string]string{"work_gui_2_99": "work", "work_ide_2_99": "work", "work": "work"} {
		if got := sessionOfPane(name); got != want {
			t.Errorf("%s: got %s", name, got)
		}
	}
}
