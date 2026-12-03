package ideapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func (f *fakeBackend) CycleYolo(p, s string, i int) (bool, error) {
	return true, f.record(fmt.Sprint("yolo ", s, i))
}
func (f *fakeBackend) StartTab(p, s string, i int) error {
	return f.record(fmt.Sprint("start-tab ", s, i))
}
func (f *fakeBackend) StopTab(p, s string, i int) error {
	return f.record(fmt.Sprint("stop-tab ", s, i))
}
func (f *fakeBackend) RestartTab(p, s string, i int) error {
	return f.record(fmt.Sprint("restart ", s, i))
}
func (f *fakeBackend) RedrawTab(p, s string, i int) error {
	return f.record(fmt.Sprint("redraw ", s, i))
}
func (f *fakeBackend) DeleteSession(p, s string) error { return f.record("delete " + s) }
func (f *fakeBackend) NewGroup(p, name string) (Group, error) {
	return Group{ID: "g9", Name: name}, f.record("new-group " + name)
}
func (f *fakeBackend) RenameGroup(p, g, name string) error {
	return f.record("rename-group " + g + " " + name)
}
func (f *fakeBackend) DeleteGroup(p, g string) error { return f.record("delete-group " + g) }
func (f *fakeBackend) Fork(p, s string, i int, target, name string) (Fork, error) {
	return Fork{SessionID: s, Index: 4}, f.record(fmt.Sprint("fork ", s, i, " ", target, " ", name))
}
func (f *fakeBackend) Conversations(p, s string, i int) ([]Conversation, error) { return nil, f.refuse }
func (f *fakeBackend) Resume(p, s string, i int, id string) error {
	return f.record(fmt.Sprint("resume ", s, i, " ", id))
}
func (f *fakeBackend) SetTabOrder(p, s string, order []int) error {
	return f.record(fmt.Sprint("order ", s, order))
}
func (f *fakeBackend) MoveSession(p, s, before string) error {
	return f.record("move " + s + " before " + before)
}
func (f *fakeBackend) Prompt(p, s string, i int, text string, submit bool) error {
	return f.record(fmt.Sprintf("prompt %s%d %d %t", s, i, len(text), submit))
}
func (f *fakeBackend) Reply(p, s string, i int, action string) error {
	return f.record(fmt.Sprint("reply ", s, i, " ", action))
}
func (f *fakeBackend) Changes(p, s string, i int) (Changes, error) {
	return Changes{Root: "/w"}, f.refuse
}
func (f *fakeBackend) ChangeContent(p, s string, i int, path string) (ChangeContent, error) {
	return ChangeContent{Before: path, BeforeExists: true}, f.refuse
}
func (f *fakeBackend) Notes(p, s string, i int) (Notes, error) {
	return Notes{Revision: fmt.Sprint("r", i)}, f.refuse
}
func (f *fakeBackend) SetNotes(p, s string, i int, notes Notes) (Notes, error) {
	return notes, f.record(fmt.Sprint("notes ", s, i, " ", notes.Revision, " ", len(notes.Pages)))
}
func (f *fakeBackend) Usage() ([]Usage, error) { return nil, f.refuse }

const (
	testSession = "/v1/projects/p/sessions/s"
	testTab     = testSession + "/tabs/2"
)

// docs/api.md's second part: each route, its status, its answer and its call.
func TestTheSecondPartReachesTheBackend(t *testing.T) {
	for _, c := range []struct {
		method, path, body string
		status             int
		answer, call       string
	}{
		{"POST", testTab + "/yolo", "", 200, `{"yolo":true}`, "yolo s 2"},
		{"POST", testTab + "/start", "", 204, "", "start-tab s 2"},
		{"POST", testTab + "/stop", "", 204, "", "stop-tab s 2"},
		{"POST", testTab + "/restart", "", 204, "", "restart s 2"},
		{"POST", testTab + "/redraw", "", 204, "", "redraw s 2"},
		{"DELETE", testSession, "", 204, "", "delete s"},
		{"POST", "/v1/projects/p/groups", `{"name":"Work"}`, 200,
			`{"id":"g9","name":"Work","color":"","bgColor":"","fullRowColor":false,"collapsed":false}`, "new-group Work"},
		{"POST", "/v1/projects/p/groups/g1/rename", `{"name":"Home"}`, 204, "", "rename-group g1 Home"},
		{"DELETE", "/v1/projects/p/groups/g1", "", 204, "", "delete-group g1"},
		{"POST", testTab + "/fork", `{"target":"tab","name":"try"}`, 200, `{"sessionId":"s","index":4}`, "fork s 2 tab try"},
		{"POST", testTab + "/fork", `{"target":"session","name":""}`, 200, `{"sessionId":"s","index":4}`, "fork s 2 session "},
		{"GET", testTab + "/conversations", "", 200, `[]`, ""},
		{"POST", testTab + "/resume", `{"id":"abc"}`, 204, "", "resume s 2 abc"},
		{"POST", testSession + "/tabs/order", `{"order":[2,0]}`, 204, "", "order s [2 0]"},
		{"POST", testSession + "/move", `{"before":"t"}`, 204, "", "move s before t"},
		{"POST", testSession + "/move", `{"before":""}`, 204, "", "move s before "},
		{"POST", testTab + "/prompt", `{"text":"a\nb","submit":true}`, 204, "", "prompt s2 3 true"},
		{"POST", testTab + "/reply", `{"action":"esc"}`, 204, "", "reply s 2 esc"},
		{"GET", testTab + "/changes", "", 200, `{"root":"/w","files":[]}`, ""},
		{"GET", testTab + "/changes/content?path=a%20b%2Fc.go", "", 200,
			`{"before":"a b/c.go","after":"","beforeExists":true,"afterExists":false,"binary":false}`, ""},
		{"GET", testTab + "/notes", "", 200, `{"revision":"r2","pages":[]}`, ""},
		{"GET", testSession + "/tabs/-1/notes", "", 200, `{"revision":"r-1","pages":[]}`, ""},
		{"PUT", testSession + "/tabs/-1/notes", `{"revision":"r","pages":[{"title":"T","text":"x"}]}`, 200,
			`{"revision":"r","pages":[{"id":"","title":"T","text":"x"}]}`, "notes s -1 r 1"},
		{"GET", "/v1/usage", "", 200, `[]`, ""},
	} {
		backend := &fakeBackend{}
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
func TestBadRequestsOfTheSecondPartAreRefused(t *testing.T) {
	long := strings.Repeat("a", MaxPromptBytes+1)
	for _, c := range []struct {
		method, path, body string
		status             int
	}{
		{"POST", testSession + "/tabs/-1/yolo", "", 400},
		{"POST", testSession + "/tabs/x/start", "", 400},
		{"GET", testSession + "/tabs/-1/changes", "", 400},
		{"GET", testSession + "/tabs/-2/notes", "", 400},
		{"POST", testTab + "/fork", `{"target":"window","name":"x"}`, 400},
		{"POST", testTab + "/resume", `{}`, 400},
		{"POST", testSession + "/tabs/order", `{}`, 400},
		{"POST", testSession + "/tabs/order", `{"order":["a"]}`, 400},
		{"POST", testSession + "/move", `{}`, 400},
		{"POST", "/v1/projects/p/groups", `{"name":"  "}`, 400},
		{"POST", "/v1/projects/p/groups/g/rename", `{"name":""}`, 400},
		{"POST", testTab + "/prompt", `{"text":"","submit":true}`, 400},
		{"POST", testTab + "/prompt", `nonsense`, 400},
		{"POST", testTab + "/prompt", `{"text":"` + long + `"}`, 413},
		{"POST", testTab + "/prompt", `{"text":"` + strings.Repeat(long, 8) + `"}`, 413},
		{"POST", testTab + "/reply", `{"action":"C-c"}`, 400},
		{"POST", testTab + "/reply", `{"action":""}`, 400},
		{"GET", testTab + "/changes/content", "", 400},
		{"PUT", testTab + "/notes", `{"revision":"r"}`, 400},
	} {
		backend := &fakeBackend{}
		status, body := call(t, serve(t, backend), c.method, c.path, "secret", c.body)
		var answer struct{ Error string }
		if err := json.Unmarshal([]byte(body), &answer); status != c.status || err != nil || answer.Error == "" {
			t.Errorf("%s %s: %d %s", c.method, c.path, status, body)
		}
		if len(backend.calls) != 0 {
			t.Errorf("%s %s reached the backend: %v", c.method, c.path, backend.calls)
		}
	}
}

// The second part's own refusals, and the old ones, on the new routes.
func TestTheSecondPartIsRefusedInWords(t *testing.T) {
	for _, c := range []struct {
		refuse error
		status int
		word   string
	}{
		{ErrOwnedByDesktop, http.StatusConflict, "owned-by-desktop"},
		{ErrNotOpen, http.StatusConflict, "not-open"},
		{ErrChanged, http.StatusConflict, "changed"},
		{ErrNoSuchTab, http.StatusBadRequest, "no such tab"},
		{fmt.Errorf("x: %w", BadRequest("gemini cannot fork a conversation")), http.StatusBadRequest, "gemini cannot fork a conversation"},
		{Conflict("the tab is stopped"), http.StatusConflict, "the tab is stopped"},
	} {
		server := serve(t, &fakeBackend{refuse: c.refuse})
		for _, r := range []struct{ method, path, body string }{
			{"PUT", testTab + "/notes", `{"revision":"r","pages":[]}`},
			{"POST", testTab + "/yolo", ""},
			{"GET", testTab + "/changes", ""},
			{"DELETE", testSession, ""},
		} {
			status, body := call(t, server, r.method, r.path, "secret", r.body)
			if status != c.status || !strings.Contains(body, `"error":"`+c.word+`"`) {
				t.Errorf("%v on %s: %d %s", c.refuse, r.path, status, body)
			}
		}
	}
}
