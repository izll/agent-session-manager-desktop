//go:build !windows

package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/izll/agent-session-manager-desktop/core/attach"
	"github.com/izll/agent-session-manager-desktop/core/ideapi"
	"github.com/izll/agent-session-manager-desktop/core/view"
	"github.com/izll/agent-session-manager-desktop/session"
)

// A session's life from the IDE, on the test's own multiplexer: made and started, a
// tab added, a terminal attached through an _ide_ mirror, renamed, the tab closed,
// stopped.
func TestASessionsLifeFromTheIDE(t *testing.T) {
	app := ideTestApp(t)
	tmux := appTestTmux(t)
	b := newRecordingIDE(app)
	p := ideapi.DefaultProject

	created, err := b.NewSession(p, "api", t.TempDir(), "terminal")
	if err != nil {
		t.Fatal(err)
	}
	if !created.Running || created.Name != "api" {
		t.Fatalf("created: %+v", created)
	}
	tab, err := b.NewTab(p, created.ID, "terminal", "")
	if err != nil || tab.Index <= 0 || tab.Name != "Terminal" {
		t.Fatalf("tab: %+v, %v", tab, err)
	}
	snapshot, err := b.Snapshot(p)
	if err != nil || len(snapshot.Sessions) != 1 || len(snapshot.Sessions[0].Tabs) != 2 {
		t.Fatalf("snapshot: %+v, %v", snapshot, err)
	}

	attached, err := b.Attach(p, created.ID, tab.Index)
	if err != nil {
		t.Fatal(err)
	}
	if attached.Argv[0] != session.TmuxBinary() || !strings.Contains(strings.Join(attached.Argv, " "), "attach-session") {
		t.Fatalf("argv: %v", attached.Argv)
	}
	if attached.Env["TERM"] == "" {
		t.Fatalf("env: %v", attached.Env)
	}
	if sessions := tmux("list-sessions", "-F", "#{session_name}"); !strings.Contains(sessions, attach.IDEInfix) {
		t.Fatalf("no mirror: %s", sessions)
	}
	// Nobody attached, past the grace: the mirror goes, the session stays.
	attach.ReapIDEMirrors(context.Background(), attach.Local, time.Now().Add(time.Hour))
	if sessions := tmux("list-sessions", "-F", "#{session_name}"); strings.Contains(sessions, attach.IDEInfix) ||
		!strings.Contains(sessions, created.ID) {
		t.Fatalf("after the reap: %s", sessions)
	}

	if err := b.Rename(p, created.ID, "api2"); err != nil {
		t.Fatal(err)
	}
	if err := b.CloseTab(p, created.ID, tab.Index); err != nil {
		t.Fatal(err)
	}
	if err := b.Stop(p, created.ID); err != nil {
		t.Fatal(err)
	}
	snapshot, _ = b.Snapshot(p)
	if s := snapshot.Sessions[0]; s.Name != "api2" || s.Running || len(s.Tabs) != 1 {
		t.Fatalf("at the end: %+v", s)
	}
	if err := b.Start(p, created.ID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.StopSession(created.ID, "") })
	if events := b.emitted(); len(events) != 6 {
		t.Fatalf("the window was told %v", events)
	}
}

// A subscriber hears a pass only when something it shows changed — every tab of it,
// terminals included, which the sidebar is not sent.
func TestIDESubscribersHearChangedPassesOnly(t *testing.T) {
	app := ideTestApp(t)
	tmux := appTestTmux(t)
	inst := &session.Instance{ID: "s1", Name: "api", Path: t.TempDir(), Status: session.StatusRunning,
		Agent: session.AgentClaude, FollowedWindows: []session.FollowedWindow{{Index: 2, Name: "sh", Agent: session.AgentTerminal}}}
	if err := app.storage.AddInstance(inst); err != nil {
		t.Fatal(err)
	}
	// Running is what tmux says.
	tmux("new-session", "-d", "-s", inst.TmuxSessionName(), "sleep", "60")
	b := newRecordingIDE(app)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go b.run(ctx)
	changes, stop := b.Subscribe(ideapi.DefaultProject)
	defer stop()

	pass := func(main, shell string) view.SidebarUpdate {
		return view.SidebarUpdate{TabStatuses: map[string][]view.TabStatusInfo{"s1": {
			{WindowIdx: 0, Agent: "claude", Activity: main},
			{WindowIdx: 2, Agent: "terminal", Activity: shell},
		}}}
	}
	states := func(s ideapi.Snapshot) string {
		var out []string
		for _, tab := range s.Sessions[0].Tabs {
			out = append(out, tab.State)
		}
		return strings.Join(out, ",")
	}
	next := func() string {
		t.Helper()
		select {
		case s := <-changes:
			return states(s)
		case <-time.After(5 * time.Second):
			t.Fatal("nothing heard")
		}
		return ""
	}
	b.observe(pass("busy", "busy"))
	if got := next(); got != "busy,busy" {
		t.Fatalf("heard %s", got)
	}
	b.observe(pass("busy", "busy"))
	time.Sleep(50 * time.Millisecond)
	b.observe(pass("waiting", "idle"))
	if got := next(); got != "waiting,idle" {
		t.Fatalf("heard %s", got)
	}
	select {
	case s := <-changes:
		t.Fatalf("an unchanged pass was sent: %s", states(s))
	case <-time.After(100 * time.Millisecond):
	}
}
