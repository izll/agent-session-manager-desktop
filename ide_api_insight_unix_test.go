//go:build !windows

package main

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/izll/agent-session-manager-desktop/core/ideapi"
	"github.com/izll/agent-session-manager-desktop/session"
)

// What a restart took comes back from the IDE, on the test's own multiplexer, and what
// its terminal then shows is found in that tab.
func TestInterruptedWorkComesBackAndIsFound(t *testing.T) {
	app := ideTestApp(t)
	tmux := appTestTmux(t)
	inst := &session.Instance{ID: "asm_terminal_api_1", Name: "api", Agent: session.AgentTerminal, FollowedWindows: []session.FollowedWindow{
		{ID: "t", Index: 1, Name: "sh", Agent: session.AgentTerminal}}}
	addIDESession(t, app, inst)
	seedRunning(t, app.storage, map[string]session.RunningRecord{inst.ID: {Tabs: []string{session.MainTabID, "t"}, Multiplexer: "10 100"}})
	b := newRecordingIDE(app)
	work, err := b.Interrupted(ideP)
	if err != nil || len(work.Sessions) != 1 || work.Sessions[0].ReopenTabs != 2 {
		t.Fatalf("%+v, %v", work, err)
	}
	t.Cleanup(func() { _ = app.StopSession(inst.ID, "") })
	got, err := b.ReopenInterrupted(ideP, []string{inst.ID})
	if err != nil || !reflect.DeepEqual(got, []ideapi.Reopened{{ID: inst.ID, OK: true}}) {
		t.Fatalf("%+v, %v", got, err)
	}
	if events := b.emitted(); !reflect.DeepEqual(events, []string{ideSessionsChangedEvent}) {
		t.Errorf("the window was told %v", events)
	}
	if again, err := b.Interrupted(ideP); err != nil || len(again.Sessions) != 0 {
		t.Errorf("a session that runs is offered: %+v, %v", again, err)
	}
	snapshot, err := b.Snapshot(ideP)
	if err != nil || !snapshot.Sessions[0].Running || len(snapshot.Sessions[0].Tabs) != 2 {
		t.Fatalf("%+v, %v", snapshot, err)
	}
	stored, _ := app.storage.GetInstance(inst.ID)
	tab := stored.FollowedWindows[0].Index
	// The two halves make the word only once the shell has run it.
	if err := b.Prompt(ideP, inst.ID, tab, "echo nee''dle", true); err != nil {
		t.Fatal(err)
	}
	pane := stored.TmuxSessionName() + ":1"
	for deadline := time.Now().Add(5 * time.Second); !strings.Contains(tmux("capture-pane", "-p", "-t", pane), "\nneedle"); {
		if time.Now().After(deadline) {
			t.Fatalf("the terminal shows %q", tmux("capture-pane", "-p", "-t", pane))
		}
		time.Sleep(50 * time.Millisecond)
	}
	found, err := b.Search(t.Context(), ideP, ideapi.SearchQuery{Text: "needle", Limit: 5})
	if err != nil || len(found.Hits) != 1 {
		t.Fatalf("%+v, %v", found, err)
	}
	if hit := found.Hits[0]; hit.Kind != ideapi.HitTerminal || hit.Open != ideapi.OpenTab || hit.SessionID != inst.ID || hit.Index != tab || hit.ConversationID != "" {
		t.Errorf("%+v", hit)
	}
	text, err := b.SearchText(t.Context(), ideP, found.Hits[0].ID)
	if err != nil || text.Partial || !strings.Contains(text.Text, "needle") {
		t.Errorf("%+v, %v", text, err)
	}
}

// Asked about a running session, git is read where its shell has gone to.
func TestTheGitStateFollowsTheShell(t *testing.T) {
	app := ideTestApp(t)
	tmux := appTestTmux(t)
	repo := gitBranchListRepo(t)
	b := newRecordingIDE(app)
	made, err := b.NewSession(ideP, "api", t.TempDir(), "terminal")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.StopSession(made.ID, "") })
	inst, _ := app.storage.GetInstance(made.ID)
	index := made.Tabs[0].Index
	tmux("respawn-pane", "-k", "-c", repo, "-t", inst.TmuxSessionName(), "sleep 60")
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		got, err := b.GitStates(t.Context(), ideP, []ideapi.TabRef{{SessionID: made.ID, Index: index}})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) == 1 && got[0].Repository {
			if got[0].Branch != "main" || got[0].Upstream != "" || got[0].UnpushedKnown {
				t.Errorf("%+v", got[0])
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%+v", got)
		}
	}
}
