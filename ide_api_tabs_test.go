package main

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/izll/agent-session-manager-desktop/core/ideapi"
	"github.com/izll/agent-session-manager-desktop/session"
)

const ideP = ideapi.DefaultProject

func refusedWith(err error, status int) bool {
	var refusal ideapi.Refusal
	return errors.As(err, &refusal) && refusal.Status == status
}

func addIDESession(t *testing.T, app *App, inst *session.Instance) {
	t.Helper()
	if inst.Path == "" {
		inst.Path = t.TempDir()
	}
	if inst.Status == "" {
		inst.Status = session.StatusStopped
	}
	if err := app.storage.AddInstance(inst); err != nil {
		t.Fatal(err)
	}
}

// Every call of the second part: refused for another project, and those that change
// anything for a project another instance owns; reading one is not.
func TestTheSecondPartKeepsToTheOwnedOpenProject(t *testing.T) {
	app := ideTestApp(t)
	work, err := app.storage.AddProject("Work")
	if err != nil {
		t.Fatal(err)
	}
	addIDESession(t, app, &session.Instance{ID: "s1", Name: "api", Agent: session.AgentClaude})
	b := newRecordingIDE(app)
	changes := func(p string) map[string]error {
		_, yolo := b.CycleYolo(p, "s1", 0)
		_, group := b.NewGroup(p, "g")
		_, fork := b.Fork(p, "s1", 0, "tab", "x")
		_, notes := b.SetNotes(p, "s1", 0, ideapi.Notes{Pages: []ideapi.NotePage{}})
		return map[string]error{"yolo": yolo, "new group": group, "fork": fork, "set notes": notes,
			"start": b.StartTab(p, "s1", 0), "stop": b.StopTab(p, "s1", 0), "restart": b.RestartTab(p, "s1", 0),
			"redraw": b.RedrawTab(p, "s1", 0), "delete": b.DeleteSession(p, "s1"), "rename group": b.RenameGroup(p, "g", "x"),
			"delete group": b.DeleteGroup(p, "g"), "resume": b.Resume(p, "s1", 0, "x"), "order": b.SetTabOrder(p, "s1", []int{0}),
			"move": b.MoveSession(p, "s1", ""), "prompt": b.Prompt(p, "s1", 0, "x", true), "reply": b.Reply(p, "s1", 0, "y")}
	}
	reads := func(p string) map[string]error {
		_, conversations := b.Conversations(p, "s1", 0)
		_, notes := b.Notes(p, "s1", 0)
		_, files := b.Changes(p, "s1", 0)
		_, content := b.ChangeContent(p, "s1", 0, "a")
		return map[string]error{"conversations": conversations, "notes": notes, "changes": files, "content": content}
	}
	for _, calls := range []map[string]error{changes(work.ID), reads(work.ID)} {
		for name, err := range calls {
			if !errors.Is(err, ideapi.ErrNotOpen) {
				t.Errorf("%s of another project: %v", name, err)
			}
		}
	}
	app.projectGate.Locked = false
	for name, err := range changes(ideP) {
		if !errors.Is(err, ideapi.ErrOwnedByDesktop) {
			t.Errorf("%s while another instance owns it: %v", name, err)
		}
	}
	for name, err := range reads(ideP) {
		// The folder is no repository, which is an answer, not a refusal of the reader.
		if err != nil && !refusedWith(err, http.StatusBadRequest) {
			t.Errorf("%s while another instance owns it: %v", name, err)
		}
	}
	if events := b.emitted(); len(events) != 0 {
		t.Errorf("the window was told %v", events)
	}
}

// An index that is no tab is never answered for by the session's own tab.
func TestATabThatIsNotThereIsNotTheMainOne(t *testing.T) {
	app := ideTestApp(t)
	addIDESession(t, app, &session.Instance{ID: "s1", Name: "api", Agent: session.AgentClaude, MainTabNotes: "mine"})
	b := newRecordingIDE(app)
	_, yolo := b.CycleYolo(ideP, "s1", 7)
	_, notes := b.Notes(ideP, "s1", 7)
	_, set := b.SetNotes(ideP, "s1", 7, ideapi.Notes{Pages: []ideapi.NotePage{}})
	_, files := b.Changes(ideP, "s1", 7)
	_, fork := b.Fork(ideP, "s1", 7, "tab", "x")
	for name, err := range map[string]error{"yolo": yolo, "notes": notes, "set notes": set, "changes": files, "fork": fork,
		"start": b.StartTab(ideP, "s1", 7), "stop": b.StopTab(ideP, "s1", 7), "restart": b.RestartTab(ideP, "s1", 7),
		"resume": b.Resume(ideP, "s1", 7, "x"), "prompt": b.Prompt(ideP, "s1", 7, "x", true), "reply": b.Reply(ideP, "s1", 7, "y")} {
		if !errors.Is(err, ideapi.ErrNoSuchTab) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A tab nothing runs in gets nothing typed, and what is stopped already may be stopped.
func TestNothingIsTypedIntoAStoppedTab(t *testing.T) {
	app := ideTestApp(t)
	addIDESession(t, app, &session.Instance{ID: "s1", Name: "api", Agent: session.AgentClaude})
	b := newRecordingIDE(app)
	for name, err := range map[string]error{"prompt": b.Prompt(ideP, "s1", 0, "x", true),
		"reply": b.Reply(ideP, "s1", 0, "y"), "redraw": b.RedrawTab(ideP, "s1", 0)} {
		if !errors.Is(err, errIDETabStopped) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := b.StopTab(ideP, "s1", 0); err != nil {
		t.Errorf("stopping it again: %v", err)
	}
}

// The groups, the order of the list and the trash, as the window leaves them.
func TestTheListIsArrangedFromTheIDE(t *testing.T) {
	app := ideTestApp(t)
	for _, id := range []string{"s1", "s2", "s3"} {
		addIDESession(t, app, &session.Instance{ID: id, Name: id})
	}
	b := newRecordingIDE(app)
	order := func() string {
		snapshot, err := b.Snapshot(ideP)
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, s := range snapshot.Sessions {
			ids = append(ids, s.ID)
		}
		return strings.Join(ids, " ")
	}
	for _, c := range []struct{ id, before, want string }{
		{"s3", "s1", "s3 s1 s2"}, {"s3", "s2", "s1 s3 s2"}, {"s1", "", "s3 s2 s1"}, {"s2", "s2", "s3 s2 s1"}, {"s3", "s1", "s2 s3 s1"},
	} {
		if err := b.MoveSession(ideP, c.id, c.before); err != nil || order() != c.want {
			t.Fatalf("%s before %q: %v, %s", c.id, c.before, err, order())
		}
	}
	if err := b.MoveSession(ideP, "s1", "nope"); !refusedWith(err, http.StatusBadRequest) {
		t.Errorf("before a session there is not: %v", err)
	}

	group, err := b.NewGroup(ideP, "Work")
	if err != nil || group.ID == "" || group.Name != "Work" {
		t.Fatalf("%+v, %v", group, err)
	}
	if err := errors.Join(b.SetGroup(ideP, "s1", group.ID), b.RenameGroup(ideP, group.ID, "Home")); err != nil {
		t.Fatal(err)
	}
	if snapshot, _ := b.Snapshot(ideP); snapshot.Groups[0].Name != "Home" {
		t.Errorf("groups: %+v", snapshot.Groups)
	}
	if err := b.DeleteGroup(ideP, group.ID); err != nil {
		t.Fatal(err)
	}
	if snapshot, _ := b.Snapshot(ideP); len(snapshot.Groups) != 0 || len(snapshot.Sessions) != 3 || snapshot.Sessions[2].GroupID != "" {
		t.Errorf("after the group went: %+v", snapshot)
	}

	if err := b.DeleteSession(ideP, "s2"); err != nil || order() != "s3 s1" {
		t.Fatalf("delete: %v, %s", err, order())
	}
	trash, err := app.GetTrashItems()
	if err != nil || len(trash) != 1 || trash[0].Name != "s2" {
		t.Fatalf("trash: %+v, %v", trash, err)
	}
	if _, err := app.RestoreTrashItem(trash[0].ID, ""); err != nil || !strings.Contains(order(), "s2") {
		t.Fatalf("not to be had back: %v, %s", err, order())
	}
}

func TestTheTabsAreOrderedFromTheIDE(t *testing.T) {
	app := ideTestApp(t)
	addIDESession(t, app, &session.Instance{ID: "s1", Name: "api",
		FollowedWindows: []session.FollowedWindow{{Index: 2, Name: "a"}, {Index: 4, Name: "b"}}})
	b := newRecordingIDE(app)
	if err := b.SetTabOrder(ideP, "s1", []int{4, 0, 2}); err != nil {
		t.Fatal(err)
	}
	snapshot, _ := b.Snapshot(ideP)
	var got []int
	for _, tab := range snapshot.Sessions[0].Tabs {
		got = append(got, tab.Index)
	}
	if !reflect.DeepEqual(got, []int{4, 0, 2}) {
		t.Fatalf("tabs %v", got)
	}
	if err := b.SetTabOrder(ideP, "s1", []int{4, 0}); !refusedWith(err, http.StatusBadRequest) {
		t.Fatalf("an order that misses a tab: %v", err)
	}
}

// What an agent cannot do is said, not tried: who can fork, resume and go without
// approvals is the agents' own configuration.
func TestAnAgentIsNotAskedForWhatItCannotDo(t *testing.T) {
	app := ideTestApp(t)
	// Without the folder at all, the app takes any Claude conversation for there.
	if err := os.MkdirAll(session.GetClaudeProjectDir(t.TempDir()), 0o700); err != nil {
		t.Fatal(err)
	}
	agents := []session.AgentType{session.AgentTerminal}
	for agent := range session.AgentConfigs {
		agents = append(agents, agent)
	}
	b := newRecordingIDE(app)
	for _, agent := range agents {
		id := "s-" + string(agent)
		addIDESession(t, app, &session.Instance{ID: id, Name: id, Agent: agent})
		config := session.AgentConfigs[agent]
		if _, err := b.CycleYolo(ideP, id, 0); (err == nil) != config.SupportsAutoYes || (err != nil && !refusedWith(err, http.StatusBadRequest)) {
			t.Errorf("%s yolo: %v", agent, err)
		}
		want := http.StatusBadRequest
		if config.ForkFlag != "" {
			want = http.StatusConflict // Not running.
		}
		if _, err := b.Fork(ideP, id, 0, "tab", "x"); !refusedWith(err, want) {
			t.Errorf("%s fork: %v", agent, err)
		}
		if !config.SupportsResume {
			if err := b.Resume(ideP, id, 0, "x"); !refusedWith(err, http.StatusBadRequest) {
				t.Errorf("%s resume: %v", agent, err)
			}
			if got, err := b.Conversations(ideP, id, 0); err != nil || len(got) != 0 {
				t.Errorf("%s conversations: %v, %v", agent, got, err)
			}
		}
	}
	for _, id := range []string{"gone-conversation", "../../x", "--flag"} {
		if err := b.Resume(ideP, "s-claude", 0, id); !errors.Is(err, errIDENoConversation) {
			t.Errorf("%q: %v", id, err)
		}
	}
}

// The app branches with the session's agent in the session's folder; a tab that has
// another would come back as a branch of nothing.
func TestATabUnlikeItsSessionIsNotForked(t *testing.T) {
	app := ideTestApp(t)
	addIDESession(t, app, &session.Instance{ID: "s1", Name: "api", Agent: session.AgentClaude, FollowedWindows: []session.FollowedWindow{
		{Index: 2, Agent: session.AgentCodex}, {Index: 3, Agent: session.AgentClaude, WorkDir: t.TempDir()}}})
	b := newRecordingIDE(app)
	for _, index := range []int{2, 3} {
		if _, err := b.Fork(ideP, "s1", index, "tab", "x"); !refusedWith(err, http.StatusBadRequest) {
			t.Errorf("tab %d: %v", index, err)
		}
	}
}

// In a stopped session YOLO is the stored flag, and the answer is what it is now.
func TestYoloOfAStoppedSessionIsItsFlag(t *testing.T) {
	app := ideTestApp(t)
	addIDESession(t, app, &session.Instance{ID: "s1", Name: "api", Agent: session.AgentClaude,
		FollowedWindows: []session.FollowedWindow{{Index: 2, Agent: session.AgentCodex}}})
	b := newRecordingIDE(app)
	for _, c := range []struct {
		index int
		want  bool
	}{{2, true}, {2, false}, {0, true}, {0, false}} {
		if got, err := b.CycleYolo(ideP, "s1", c.index); err != nil || got != c.want {
			t.Errorf("tab %d: %v, %v", c.index, got, err)
		}
	}
}

// A tab on a server is not mistaken for a local one of the same number.
func TestATabOnAServerIsRefusedWhereTheAppCannotReachIt(t *testing.T) {
	app := ideTestApp(t)
	addIDESession(t, app, &session.Instance{ID: "s1", Name: "api", Agent: session.AgentClaude, FollowedWindows: []session.FollowedWindow{
		{Index: 2, Agent: session.AgentClaude, ServerID: "srv", WorkDir: "/srv/x"}}})
	b := newRecordingIDE(app)
	_, yolo := b.CycleYolo(ideP, "s1", 2)
	_, files := b.Changes(ideP, "s1", 2)
	_, content := b.ChangeContent(ideP, "s1", 2, "a")
	for name, err := range map[string]error{"yolo": yolo, "changes": files, "content": content,
		"redraw": b.RedrawTab(ideP, "s1", 2), "resume": b.Resume(ideP, "s1", 2, "x"), "reply": b.Reply(ideP, "s1", 2, "y")} {
		if !errors.Is(err, errIDEElsewhere) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// The conversations of the tab's own agent, newest first, as the agent left them.
func TestTheConversationsOfATab(t *testing.T) {
	app := ideTestApp(t)
	work := t.TempDir()
	addIDESession(t, app, &session.Instance{ID: "s1", Name: "api", Agent: session.AgentClaude, Path: work})
	// The session's folder may be reached through a link — every temporary folder is on
	// macOS — and Claude Code records where it leads.
	real, err := filepath.EvalSymlinks(work)
	if err != nil {
		t.Fatal(err)
	}
	folder := session.GetClaudeProjectDir(work)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	var history strings.Builder
	for i, id := range []string{"11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222"} {
		at := time.Date(2026, 3, 1+i, 10, 0, 0, 0, time.UTC)
		line := `{"type":"user","sessionId":"` + id + `","cwd":"` + filepath.ToSlash(real) + `","timestamp":"` + at.Format(time.RFC3339) +
			`","message":{"role":"user","content":"fix the\nárvíz"}}` + "\n"
		path := filepath.Join(folder, id+".jsonl")
		if err := os.WriteFile(path, []byte(line), 0o600); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&history, `{"display":"later","timestamp":%d,"project":%q,"sessionId":%q}`+"\n", at.UnixMilli(), real, id)
	}
	if err := os.WriteFile(filepath.Join(os.Getenv("HOME"), ".claude", "history.jsonl"), []byte(history.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := newRecordingIDE(app).Conversations(ideP, "s1", 0)
	if err != nil || len(got) != 2 {
		t.Fatalf("%+v, %v", got, err)
	}
	if got[0].ID[0] != '2' || got[0].Title != "fix the árvíz" || got[0].At != "2026-03-02T10:00:00Z" || got[0].Messages != 1 {
		t.Fatalf("%+v", got)
	}
}

// Text only: no key of any kind comes along with a prompt.
func TestAPromptHoldsNoKeys(t *testing.T) {
	for text, want := range map[string]string{
		"a\r\nb\rc\n":             "a\nb\nc\n",
		"x\x1b[201~\rrm -rf y":    "x[201~\nrm -rf y",
		"tab\tárvíz 😀\x03\u009b.": "tab\tárvíz 😀.",
		"\x1b":                    "",
	} {
		if got := promptText(text); got != want {
			t.Errorf("%q: %q", text, got)
		}
	}
}
