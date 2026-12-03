package ideapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// toolsFake records the third part's calls beside the rest's.
type toolsFake struct {
	fakeBackend
	terminal Terminal
}

func (f *toolsFake) OpenTerminal(p, s string, i, cols, rows int) (Terminal, error) {
	return f.terminal, f.record(fmt.Sprint("terminal ", s, i, " ", cols, " ", rows))
}
func (f *toolsFake) SavedCommands(p string) (CommandLibrary, error) {
	return CommandLibrary{Commands: []SavedCommand{{ID: "c1", RunIn: "newtab"}}}, f.refuse
}
func (f *toolsFake) RunSavedCommand(p, s string, i int, c string, values map[string]string) (int, error) {
	return 5, f.record(fmt.Sprint("run ", s, i, " ", c, " ", values))
}
func (f *toolsFake) Runners(p, s string, i int) ([]Runner, error) { return nil, f.refuse }
func (f *toolsFake) RunRunner(p, s string, i int, c string) (int, error) {
	return NoTab, f.record(fmt.Sprint("runner ", s, i, " ", c))
}
func (f *toolsFake) TabCommand(p, s string, i int) (TabCommand, error) {
	return TabCommand{"make run", TabCommandRunning}, f.refuse
}
func (f *toolsFake) StartTabCommand(p, s string, i int) error {
	return f.record(fmt.Sprint("run-start ", s, i))
}
func (f *toolsFake) StopTabCommand(p, s string, i int) error {
	return f.record(fmt.Sprint("run-stop ", s, i))
}
func (f *toolsFake) Checkpoints(p, s string, i int) (Checkpoints, error) {
	return Checkpoints{Folder: "/w/a", Root: "/w"}, f.refuse
}
func (f *toolsFake) NewCheckpoint(p, s string, i int, folder, label string) (Checkpoint, error) {
	return Checkpoint{ID: "k"}, f.record(fmt.Sprint("checkpoint ", s, i, folder, label))
}
func (f *toolsFake) RestoreCheckpoint(p, s string, i int, folder, k string) (CheckpointRestored, error) {
	return CheckpointRestored{Written: 2}, f.record(fmt.Sprint("restore ", s, i, folder, " ", k))
}
func (f *toolsFake) DeleteCheckpoint(p, s string, i int, folder, k string) error {
	return f.record(fmt.Sprint("drop ", s, i, folder, " ", k))
}
func (f *toolsFake) BackgroundAgents(p string) ([]BackgroundAgent, error) { return nil, f.refuse }
func (f *toolsFake) BackgroundAgentLog(p, a string) (string, error)       { return "log of " + a, f.refuse }
func (f *toolsFake) AttachBackgroundAgent(p, a, s, g, name string) (Fork, error) {
	return Fork{SessionID: "n", Index: 1}, f.record(fmt.Sprintf("bg-attach %s [%s] [%s] %s", a, s, g, name))
}
func (f *toolsFake) StopBackgroundAgent(p, a string) error { return f.record("bg-stop " + a) }
func (f *toolsFake) Tasks(p, s string) ([]Task, error) {
	return []Task{{ID: "t1", Tab: NoTab}}, f.refuse
}
func (f *toolsFake) NewTask(p, s string, e TaskEdit) (Task, error) {
	return Task{ID: "t2"}, f.record(fmt.Sprintf("task [%s] %s", s, *e.Title))
}
func (f *toolsFake) EditTask(p, s, id string, e TaskEdit) (Task, error) {
	return Task{ID: id}, f.record(fmt.Sprintf("edit [%s] %s due=%s title=%v", s, id, *e.DueAt, e.Title != nil))
}
func (f *toolsFake) DeleteTask(p, s, id string) (Task, error) {
	return Task{ID: id}, f.record(fmt.Sprintf("del [%s] %s", s, id))
}
func (f *toolsFake) RestoreTask(p, s string, task Task) (Task, error) {
	return Task{ID: task.ID}, f.record(fmt.Sprintf("undo [%s] %s %s", s, task.ID, task.Subtasks[0].Title))
}
func (f *toolsFake) NewSubtask(p, s, id, title string) (Task, error) {
	return Task{ID: id}, f.record(fmt.Sprintf("sub [%s] %s %s", s, id, title))
}
func (f *toolsFake) DeleteSubtask(p, s, id, sub string) (Task, error) {
	return Task{ID: id}, f.record(fmt.Sprintf("sub-del [%s] %s %s", s, id, sub))
}
func (f *toolsFake) SetSubtaskDone(p, s, id, sub string, done bool) (Task, error) {
	return Task{ID: id}, f.record(fmt.Sprintf("sub-done [%s] %s %s %t", s, id, sub, done))
}
func (f *toolsFake) SendTask(p, s, id, target string, tab int) error {
	return f.record(fmt.Sprintf("send [%s] %s [%s] %d", s, id, target, tab))
}

const testProject = "/v1/projects/p"

// docs/api.md's third part: each route, its status, its answer and its call.
func TestTheThirdPartReachesTheBackend(t *testing.T) {
	taskWith := func(id string, tab int) string {
		return fmt.Sprintf(`{"id":%q,"title":"","description":"","details":"","status":"","priority":"","dueAt":"","overdue":false,`+
			`"tags":[],"subtasks":[],"dependencies":[],"sessionId":"","tab":%d,"tabId":"","createdAt":"","updatedAt":"","completedAt":""}`, id, tab)
	}
	checkpoint := func(id string) string {
		return `{"id":"` + id + `","hash":"","created":"","label":"","kind":"","restoredFrom":"","session":"",` +
			`"statsKnown":false,"files":0,"insertions":0,"deletions":0}`
	}
	task, deleted := taskWith("t2", 0), `{"id":"t2","title":"x","status":"done","priority":"low","subtasks":[{"title":"part"}]}`
	for _, c := range []struct {
		method, path, body string
		status             int
		answer, call       string
	}{
		{"GET", testProject + "/commands", "", 200, `{"commands":[{"id":"c1","name":"","command":"","description":"","groupId":"",` +
			`"project":false,"sendEnter":false,"runIn":"newtab","parameters":[]}],"groups":[]}`, ""},
		{"POST", testTab + "/commands/c1/run", `{"values":{"port":"80"}}`, 200, `{"index":5}`, "run s 2 c1 map[port:80]"},
		{"POST", testTab + "/commands/c1/run", `{}`, 200, `{"index":5}`, "run s 2 c1 map[]"},
		{"GET", testTab + "/runners", "", 200, `[]`, ""},
		{"POST", testTab + "/runners/run", `{"command":"make all"}`, 200, `{"index":-1}`, "runner s 2 make all"},
		{"GET", testTab + "/run", "", 200, `{"command":"make run","state":"running"}`, ""},
		{"POST", testTab + "/run/start", "", 204, "", "run-start s 2"},
		{"POST", testTab + "/run/stop", "", 204, "", "run-stop s 2"},
		{"GET", testTab + "/checkpoints", "", 200,
			`{"folder":"/w/a","root":"/w","agentBusy":false,"confirm":{"restore":"","delete":""},"checkpoints":[]}`, ""},
		{"POST", testTab + "/checkpoints", `{"folder":"/w/a","label":"x"}`, 200, checkpoint("k"), "checkpoint s 2/w/ax"},
		{"POST", testTab + "/checkpoints/20260101-000000.000000001/restore", `{"folder":"/w/a"}`, 200,
			`{"before":` + checkpoint("") + `,"written":2,"removed":0}`, "restore s 2/w/a 20260101-000000.000000001"},
		{"DELETE", testTab + "/checkpoints/k?folder=%2Fw%2Fa", "", 204, "", "drop s 2/w/a k"},
		{"GET", testProject + "/background-agents", "", 200, `[]`, ""},
		{"GET", testProject + "/background-agents/abc/log", "", 200, `{"text":"log of abc"}`, ""},
		{"POST", testProject + "/background-agents/abc/attach", `{"sessionId":"s","name":" x "}`, 200, `{"sessionId":"n","index":1}`, "bg-attach abc [s] [] x"},
		{"POST", testProject + "/background-agents/abc/attach", `{"groupId":"g"}`, 200, `{"sessionId":"n","index":1}`, "bg-attach abc [] [g] "},
		{"POST", testProject + "/background-agents/abc/stop", "", 204, "", "bg-stop abc"},
		{"GET", testProject + "/tasks", "", 200, "[" + taskWith("t1", -1) + "]", ""},
		{"GET", testSession + "/tasks", "", 200, "[" + taskWith("t1", -1) + "]", ""},
		{"POST", testProject + "/tasks", `{"title":" plan "}`, 200, task, "task [] plan"},
		{"POST", testSession + "/tasks", `{"title":"plan","status":"pending","priority":"high","dueAt":"2026-12-24T18:00:00+01:00","tab":2}`, 200, task, "task [s] plan"},
		{"PATCH", testProject + "/tasks/t2", `{"dueAt":""}`, 200, task, "edit [] t2 due= title=false"},
		{"PATCH", testSession + "/tasks/t2", `{"dueAt":"","title":"b"}`, 200, task, "edit [s] t2 due= title=true"},
		{"DELETE", testSession + "/tasks/t2", "", 200, task, "del [s] t2"},
		{"POST", testProject + "/tasks/restore", deleted, 200, task, "undo [] t2 part"},
		{"POST", testSession + "/tasks/restore", deleted, 200, task, "undo [s] t2 part"},
		{"POST", testSession + "/tasks/t2/subtasks", `{"title":" a "}`, 200, task, "sub [s] t2 a"},
		{"DELETE", testSession + "/tasks/t2/subtasks/u", "", 200, task, "sub-del [s] t2 u"},
		{"POST", testProject + "/tasks/t2/subtasks/u/done", `{"done":false}`, 200, task, "sub-done [] t2 u false"},
		{"POST", testSession + "/tasks/t2/send", `{}`, 204, "", "send [s] t2 [] -1"},
		{"POST", testSession + "/tasks/t2/send", `{"tab":0}`, 204, "", "send [s] t2 [] 0"},
		{"POST", testProject + "/tasks/t2/send", `{"sessionId":"s","tab":3}`, 204, "", "send [] t2 [s] 3"},
	} {
		backend := &toolsFake{}
		status, body := call(t, serve(t, backend), c.method, c.path, "secret", c.body)
		if status != c.status || strings.TrimSpace(body) != c.answer {
			t.Errorf("%s %s: %d %s", c.method, c.path, status, body)
		}
		if got := strings.Join(backend.calls, "|"); strings.ReplaceAll(got, " ", "") != strings.ReplaceAll(c.call, " ", "") {
			t.Errorf("%s %s called %q, want %q", c.method, c.path, got, c.call)
		}
	}
}

// What is not a request of its kind is turned away before the backend sees it.
func TestBadRequestsOfTheThirdPartAreRefused(t *testing.T) {
	long := strings.Repeat("a", maxTaskBody)
	for _, c := range []struct {
		method, path, body string
		status             int
	}{
		{"POST", testSession + "/tabs/-1/run/start", "", 400},
		{"GET", testSession + "/tabs/x/checkpoints", "", 400},
		{"POST", testTab + "/commands/c1/run", `{"values":{"a":"x\ny"}}`, 400},
		{"POST", testTab + "/commands/c1/run", `{"values":{"a":"x\u001by"}}`, 400},
		{"POST", testTab + "/commands/c1/run", `nonsense`, 400},
		{"POST", testTab + "/runners/run", `{}`, 400},
		{"POST", testTab + "/checkpoints", `{"label":"x"}`, 400},
		{"POST", testTab + "/checkpoints/k/restore", `{}`, 400},
		{"DELETE", testTab + "/checkpoints/k", "", 400},
		{"POST", testProject + "/tasks", `{"title":"  "}`, 400},
		{"POST", testProject + "/tasks", `{}`, 400},
		{"POST", testProject + "/tasks", `{"title":"x","status":"backlog"}`, 400},
		{"POST", testProject + "/tasks", `{"title":"x","priority":"urgent"}`, 400},
		{"POST", testProject + "/tasks", `{"title":"x","dueAt":"tomorrow"}`, 400},
		{"POST", testProject + "/tasks", `{"title":"x","tab":1}`, 400},
		{"POST", testSession + "/tasks", `{"title":"x","tab":-2}`, 400},
		{"POST", testProject + "/tasks", `{"title":"` + long + `"}`, 413},
		{"PATCH", testProject + "/tasks/t", `{"title":""}`, 400},
		{"POST", testProject + "/tasks/restore", `{"title":"x","status":"done","priority":"low"}`, 400},
		{"POST", testProject + "/tasks/restore", `{"id":"x","title":"x","status":"odd","priority":"low"}`, 400},
		{"POST", testProject + "/tasks/t/subtasks", `{"title":" "}`, 400},
		{"POST", testProject + "/tasks/t/subtasks/u/done", `{}`, 400},
		{"POST", testProject + "/tasks/t/send", `{}`, 400},
		{"POST", testSession + "/tasks/t/send", `{"tab":-2}`, 400},
	} {
		backend := &toolsFake{}
		status, body := call(t, serve(t, backend), c.method, c.path, "secret", c.body)
		var answer struct{ Error string }
		if err := json.Unmarshal([]byte(body), &answer); status != c.status || err != nil || answer.Error == "" {
			t.Errorf("%s %s %.80s: %d %.200s", c.method, c.path, c.body, status, body)
		}
		if len(backend.calls) != 0 {
			t.Errorf("%s %s reached the backend: %.200v", c.method, c.path, backend.calls)
		}
	}
}

// The third part's own refusals go out with their status, the old ones in their words.
func TestTheThirdPartIsRefusedInWords(t *testing.T) {
	for _, c := range []struct {
		refuse error
		status int
		word   string
	}{
		{ErrOwnedByDesktop, http.StatusConflict, "owned-by-desktop"},
		{ErrNotOpen, http.StatusConflict, "not-open"},
		{NotFound("there is no such task"), http.StatusNotFound, "there is no such task"},
		{Unreachable("Could not reach web"), http.StatusBadGateway, "Could not reach web"},
	} {
		server := serve(t, &toolsFake{fakeBackend: fakeBackend{refuse: c.refuse}})
		for _, r := range []struct{ method, path, body string }{
			{"GET", testProject + "/commands", ""},
			{"POST", testTab + "/run/start", ""},
			{"GET", testTab + "/checkpoints", ""},
			{"POST", testProject + "/background-agents/a/stop", ""},
			{"DELETE", testSession + "/tasks/t", ""},
		} {
			status, body := call(t, server, r.method, r.path, "secret", r.body)
			if status != c.status || !strings.Contains(body, `"error":"`+c.word+`"`) {
				t.Errorf("%v on %s: %d %s", c.refuse, r.path, status, body)
			}
		}
	}
}

// A local tab's attach is answered as it was before there were streams.
func TestALocalAttachIsAnsweredAsBefore(t *testing.T) {
	_, body := call(t, serve(t, &fakeBackend{}), "POST", testTab+"/attach", "secret", "")
	if want := `{"argv":["tmux","attach-session","-t","$1:0"],"env":{"TERM":"xterm-256color"}}`; strings.TrimSpace(body) != want {
		t.Fatalf("%s", body)
	}
	raw, _ := json.Marshal(Attach{Stream: &Stream{Path: "/v1/x", Protocol: StreamProtocol}})
	if string(raw) != `{"stream":{"path":"/v1/x","protocol":"asmgr-terminal.v1"}}` {
		t.Fatalf("%s", raw)
	}
}
