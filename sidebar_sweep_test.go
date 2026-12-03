package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/izll/agent-session-manager-desktop/core/view"
	"github.com/izll/agent-session-manager-desktop/session"
)

// The desktop's sweep runs on the app's own state: its gate, the tab readings
// kept between passes, and the paces of what it saves. A sweeper over fresh
// copies would read every tab in full each tick, or save on every one.
func TestTheSweepIsWiredToTheAppsState(t *testing.T) {
	app := NewApp()
	sweeper := app.statusSweeper()
	if sweeper.Gate != &app.projectGate {
		t.Error("the sweep does not pin the app's own project gate")
	}
	if sweeper.Readings != &app.tabReadings {
		t.Error("the sweep does not keep its tab readings on the app")
	}
	if sweeper.Recorder == nil {
		t.Error("the sweep keeps no record of what is running")
	}
	if !sweeper.AllTabs {
		t.Error("the sweep reads every tab only for the sidebar; the IDE, which lists terminals too, gets none of them")
	}
	now := time.Now()
	if sweeper.TerminalDirsDue == nil || !sweeper.TerminalDirsDue(now) {
		t.Fatal("the first terminal-directory save was held back")
	}
	if app.statusSweeper().TerminalDirsDue(now.Add(time.Second)) {
		t.Error("terminal directories are not paced by the app's throttle")
	}
}

// The emitter still pauses while the user types.
func TestTheSidebarSweepPausesWhileTyping(t *testing.T) {
	body := functionBody(t, readSourceFile(t, "app.go"), "func (a *App) startPreviewPolling(")
	if !strings.Contains(body, "sweeper.Paused = func() bool {") ||
		!strings.Contains(body, "a.lastTypingSignal") ||
		!strings.Contains(body, "typingCooldown") {
		t.Error("the sidebar sweep no longer pauses while the user types")
	}
	if !strings.Contains(body, "a.rememberSidebarSnapshot(data)") ||
		!strings.Contains(body, `emitEvent(a.ctx, "sidebar:update", data)`) {
		t.Error("a pass is no longer cached for the other readers and emitted")
	}
}

// The sweep reads every tab, for the IDE; the sidebar, and every reader of its
// cache, is sent what it always was. The IDE gets the pass whole.
func TestTheSidebarIsSentThePassWithoutAllTabs(t *testing.T) {
	source := readSourceFile(t, "app.go")
	poll := functionBody(t, source, "func (a *App) startPreviewPolling(")
	if !strings.Contains(poll, "data := sidebarUpdateOf(statusweep.ForSidebar(pass.SidebarUpdate))") {
		t.Error("the sidebar is sent every tab of every session")
	}
	if !strings.Contains(poll, "a.observeForIDE(pass.SidebarUpdate)") {
		t.Error("the IDE is not handed the sweep")
	}
	now := functionBody(t, source, "func (a *App) getSidebarUpdates(")
	if !strings.Contains(now, "statusweep.ForSidebar(") {
		t.Error("a sweep made on demand reaches the sidebar unfiltered")
	}
}

// The frontend is sent the same JSON whichever type a pass is held in.
func TestASidebarUpdateConvertsWithoutLosingAField(t *testing.T) {
	update := view.SidebarUpdate{
		ProjectID:    "p",
		Activities:   map[string]string{"s": "busy"},
		StatusLines:  map[string]string{"s": "line"},
		SpinnerTexts: map[string]string{"s": "spin"},
		TabStatuses: map[string][]view.TabStatusInfo{"s": {
			{WindowIdx: 0, Agent: "claude", Name: "main", Activity: "busy", Yolo: true},
			{WindowIdx: 2, Agent: "codex", RunCommand: "make", RunState: "failed", Update: &session.UpdateNotice{}},
		}},
		TabAvailability:      map[string][]view.TabAvailability{"s": {{WindowIdx: 2, Missing: true}}},
		LastActive:           map[string]string{"s": "2026-12-02T10:00:00Z"},
		ConversationsChanged: true,
	}
	want, err := json.Marshal(update)
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.Marshal(sidebarUpdateOf(update))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("converted:\n%s\nwant:\n%s", got, want)
	}
	// Empty is sent as empty, not as null.
	empty, _ := json.Marshal(sidebarUpdateOf(view.SidebarUpdate{
		TabStatuses: map[string][]view.TabStatusInfo{}, TabAvailability: map[string][]view.TabAvailability{},
	}))
	if !strings.Contains(string(empty), `"tabStatuses":{}`) || !strings.Contains(string(empty), `"tabAvailability":{}`) {
		t.Fatalf("empty maps changed: %s", empty)
	}
}
