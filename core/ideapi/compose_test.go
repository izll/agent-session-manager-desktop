package ideapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// composeFake answers the third part's calls and records what they were called with.
type composeFake struct {
	fakeBackend
}

func (f *composeFake) record(format string, args ...any) error {
	return f.fakeBackend.record(fmt.Sprintf(format, args...))
}

func asJSON(value any) string {
	raw, _ := json.Marshal(value)
	return string(raw)
}

func (f *composeFake) Agents() ([]AgentChoice, error) { return nil, f.refuse }
func (f *composeFake) FolderConversations(p, agent, folder string) ([]FolderConversation, error) {
	return []FolderConversation{{Conversation: Conversation{ID: "c"}, OpenIn: "api"}}, f.record("conversations %s %s", agent, folder)
}
func (f *composeFake) PlanWorktree(folder, name, branch string) (WorktreePlan, error) {
	return WorktreePlan{Folder: "/w", Branch: "b"}, f.record("plan %s %s %s", folder, name, branch)
}
func (f *composeFake) ComposeSession(p string, s NewSession) (Session, error) {
	return Session{ID: "n"}, f.record("compose %s", asJSON(s))
}
func (f *composeFake) ComposeTab(p, s string, tab NewTab) (Tab, error) {
	return Tab{Index: 4}, f.record("compose-tab %s %s", s, asJSON(tab))
}
func (f *composeFake) Templates() ([]Template, error) { return []Template{{ID: "t1"}}, f.refuse }
func (f *composeFake) SessionFromTemplate(p, template string, use TemplateUse) (Session, error) {
	return Session{ID: "n"}, f.record("from-template %s %s", template, asJSON(use))
}
func (f *composeFake) SaveTemplate(p, s, name string, keepPath bool) (Template, error) {
	return Template{ID: "t2", Name: name}, f.record("save-template %s %s %v", s, name, keepPath)
}
func (f *composeFake) ExtraArgs(p, s string, i int) (string, error) { return "--a", f.refuse }
func (f *composeFake) SetExtraArgs(p, s string, i int, args string) error {
	return f.record("args %s %d %s", s, i, args)
}
func (f *composeFake) SetStatusLineHidden(p, s string, i int, hidden bool) error {
	return f.record("hidden %s %d %v", s, i, hidden)
}
func (f *composeFake) DiffFolders(p, s string, i int) ([]DiffFolder, error) { return nil, f.refuse }
func (f *composeFake) ChangesIn(p, s string, i int, view DiffView) (Changes, error) {
	return Changes{Root: view.Folder}, f.record("changes %d %s", i, asJSON(view))
}
func (f *composeFake) ChangeContentIn(p, s string, i int, view DiffView, path string) (ChangeContent, error) {
	return ChangeContent{}, f.record("content %d %s %s", i, asJSON(view), path)
}
func (f *composeFake) MoveTargets(p, s string, i int) (MoveTargets, error) {
	return MoveTargets{}, f.refuse
}
func (f *composeFake) MoveTab(p, s string, i int, to TabMove) (Moved, error) {
	return Moved{SessionID: "t", Index: 1}, f.record("move %s %d %s", s, i, asJSON(to))
}
func (f *composeFake) MergeTargets(p, s string) ([]MoveTarget, error) { return nil, f.refuse }
func (f *composeFake) MergeSession(p, s, into string) (Moved, error) {
	return Moved{SessionID: into}, f.record("merge %s %s", s, into)
}
func (f *composeFake) Trash(p string) ([]TrashItem, error) { return nil, f.refuse }
func (f *composeFake) RestoreTrash(p, item string) (Restored, error) {
	return Restored{SessionID: "s"}, f.record("restore %s", item)
}
func (f *composeFake) NewProject(name string) (Project, error) {
	return Project{ID: "q", Name: name}, f.record("project %s", name)
}

// The third part: each route, its status, its answer and its call.
func TestTheComposeRoutesReachTheBackend(t *testing.T) {
	const moved = `{"sessionId":"t","sessionName":"","index":1,"tabsMoved":0,"tasksMoved":0}`
	for _, c := range []struct {
		method, path, body string
		status             int
		answer, call       string
	}{
		{"GET", "/v1/agents", "", 200, `[]`, ""},
		{"GET", "/v1/projects/p/conversations?agent=claude&folder=%2Fw%20x", "", 200,
			`[{"id":"c","title":"","at":"","messages":0,"openIn":"api"}]`, "conversations claude /w x"},
		{"GET", "/v1/worktree-plan?folder=/w&name=n&branch=b", "", 200, `{"folder":"/w","branch":"b"}`, "plan /w n b"},
		{"GET", "/v1/templates", "", 200,
			`[{"id":"t1","name":"","description":"","sessionName":"","path":"","agent":"","command":"","yolo":false,"extraArgs":"","tabs":[]}]`, ""},
		{"POST", "/v1/projects/p/templates/t1/sessions", `{"name":"n","path":"/w","groupId":"g","start":false}`, 200, "",
			`from-template t1 {"name":"n","path":"/w","groupId":"g","start":false}`},
		{"POST", testSession + "/template", `{"name":"T","keepPath":true}`, 200, "", "save-template s T true"},
		{"GET", testTab + "/args", "", 200, `{"extraArgs":"--a"}`, ""},
		{"PUT", testTab + "/args", `{"extraArgs":" --b "}`, 204, "", "args s 2 --b"},
		{"PUT", testTab + "/args", `{"extraArgs":""}`, 204, "", "args s 2 "},
		{"POST", testTab + "/status-line", `{"hidden":true}`, 204, "", "hidden s 2 true"},
		{"GET", testTab + "/changes/folders", "", 200, `[]`, ""},
		{"GET", testTab + "/changes?scope=session", "", 200, `{"root":"","files":[]}`, `changes 2 {"Scope":"session","Folder":""}`},
		{"GET", testTab + "/changes?folder=/x", "", 200, `{"root":"/x","files":[]}`, `changes 2 {"Scope":"uncommitted","Folder":"/x"}`},
		{"GET", testTab + "/changes/content?path=a&scope=session&folder=/x", "", 200, "", `content 2 {"Scope":"session","Folder":"/x"} a`},
		// Asking for what is the default is the old call.
		{"GET", testTab + "/changes?scope=uncommitted&folder=", "", 200, `{"root":"/w","files":[]}`, ""},
		{"GET", testTab + "/move-targets", "", 200, `{"onlyTab":false,"newSession":"","sessions":[]}`, ""},
		{"POST", testTab + "/move", `{"target":"session","sessionId":"t"}`, 200, moved, `move s 2 {"target":"session","sessionId":"t","name":""}`},
		{"POST", testTab + "/move", `{"target":"new","name":"x"}`, 200, moved, `move s 2 {"target":"new","sessionId":"","name":"x"}`},
		{"GET", testSession + "/merge-targets", "", 200, `[]`, ""},
		{"POST", testSession + "/merge", `{"into":"t"}`, 200, "", "merge s t"},
		{"GET", "/v1/projects/p/trash", "", 200, `[]`, ""},
		{"POST", "/v1/projects/p/trash/x/restore", "", 200, `{"sessionId":"s","index":0}`, "restore x"},
		{"POST", "/v1/projects", `{"name":" Work "}`, 200,
			`{"id":"q","name":"Work","active":false,"readOnly":false,"owner":""}`, "project Work"},
	} {
		backend := &composeFake{}
		status, body := call(t, serve(t, backend), c.method, c.path, "secret", c.body)
		if status != c.status || (c.answer != "" && strings.TrimSpace(body) != c.answer) {
			t.Errorf("%s %s: %d %s", c.method, c.path, status, body)
		}
		if got := strings.Join(backend.calls, "|"); got != c.call {
			t.Errorf("%s %s called %q, want %q", c.method, c.path, got, c.call)
		}
	}
}

// The two old creations go to the old calls unless something new is asked of them.
func TestAPlainCreationIsTheOldOne(t *testing.T) {
	for _, c := range []struct{ path, body, call string }{
		{"/v1/projects/p/sessions", `{"name":"x","path":"/w","agent":"claude"}`, "new x /w claude"},
		{"/v1/projects/p/sessions", `{"name":"x","path":"/w","agent":"claude","extraArgs":"","yolo":false}`, "new x /w claude"},
		{"/v1/projects/p/sessions", `{"name":"x","path":"/w","agent":"claude","yolo":true}`, "compose"},
		{"/v1/projects/p/sessions", `{"name":"x","path":"/w","agent":"claude","start":false}`, "compose"},
		// Without its command the old call would start nothing, or a shell.
		{"/v1/projects/p/sessions", `{"name":"x","path":"/w","agent":"custom"}`, "compose"},
		{testSession + "/tabs", `{"agent":"codex","name":""}`, "tab s codex"},
		{testSession + "/tabs", `{"agent":"codex","folder":"/w"}`, "compose-tab"},
		{testSession + "/tabs", `{"agent":"custom"}`, "compose-tab"},
	} {
		backend := &composeFake{}
		status, body := call(t, serve(t, backend), "POST", c.path, "secret", c.body)
		if status != 200 || len(backend.calls) != 1 || !strings.HasPrefix(backend.calls[0], c.call) {
			t.Errorf("%s: %d %s called %q", c.body, status, body, backend.calls)
		}
	}
}

// What is not a request of its kind is turned away before the backend sees it.
func TestBadComposeRequestsAreRefused(t *testing.T) {
	for _, c := range []struct{ method, path, body string }{
		{"GET", "/v1/projects/p/conversations?agent=claude", ""},
		{"GET", "/v1/projects/p/conversations?folder=/w", ""},
		{"GET", "/v1/worktree-plan", ""},
		{"GET", testTab + "/changes?scope=month", ""},
		{"GET", testTab + "/changes/content?path=a&scope=month", ""},
		{"GET", testTab + "/changes/content?scope=session", ""},
		{"GET", testSession + "/tabs/-1/changes/folders", ""},
		{"PUT", testTab + "/args", `{}`},
		{"POST", testTab + "/status-line", `{}`},
		{"POST", testTab + "/move", `{}`},
		{"POST", testTab + "/move", `{"target":"session"}`},
		{"POST", testTab + "/move", `{"target":"trash"}`},
		{"POST", testSession + "/merge", `{}`},
		{"POST", "/v1/projects", `{"name":" "}`},
		{"POST", "/v1/projects/p/sessions", `{"name":"` + strings.Repeat("a", 70<<10) + `"}`},
	} {
		backend := &composeFake{}
		status, body := call(t, serve(t, backend), c.method, c.path, "secret", c.body)
		var answer struct{ Error string }
		if err := json.Unmarshal([]byte(body), &answer); status != http.StatusBadRequest || err != nil || answer.Error == "" {
			t.Errorf("%s %s: %d %s", c.method, c.path, status, body)
		}
		if len(backend.calls) != 0 {
			t.Errorf("%s %s reached the backend: %v", c.method, c.path, backend.calls)
		}
	}
}
