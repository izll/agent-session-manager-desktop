package ideapi

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeBackend struct {
	ToolsBackend
	// Nil: compose_test.go has a fake of its own.
	ComposeBackend
	mu     sync.Mutex
	calls  []string
	feed   chan Snapshot
	refuse error
	InsightBackend
}

func (f *fakeBackend) record(call string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call)
	return f.refuse
}

func (f *fakeBackend) Projects() ([]Project, error) {
	return []Project{{ID: "p", Name: "Default", Active: true, Owner: "desktop"}, {ID: "q", Name: "Work", ReadOnly: true, Owner: "desktop"}}, nil
}
func (f *fakeBackend) Snapshot(p string) (Snapshot, error) {
	return Snapshot{Project: p, Sessions: []Session{{ID: "s", Name: "api", Tabs: []Tab{{Index: 0, State: "waiting"}}}}}, nil
}
func (f *fakeBackend) Subscribe(p string) (<-chan Snapshot, func()) { return f.feed, func() {} }
func (f *fakeBackend) NewSession(p, name, path, agent string) (Session, error) {
	return Session{ID: "new", Name: name, Path: path, Agent: agent}, f.record("new " + name + " " + path + " " + agent)
}
func (f *fakeBackend) Start(p, s string) error        { return f.record("start " + s) }
func (f *fakeBackend) Stop(p, s string) error         { return f.record("stop " + s) }
func (f *fakeBackend) Rename(p, s, name string) error { return f.record("rename " + s + " " + name) }
func (f *fakeBackend) NewTab(p, s, agent, name string) (Tab, error) {
	return Tab{Index: 3, Agent: agent}, f.record("tab " + s + " " + agent)
}
func (f *fakeBackend) CloseTab(p, s string, i int) error { return f.record("close " + s) }
func (f *fakeBackend) SetSessionColor(p, s string, c Colors) error {
	return f.record("color " + s + " " + c.Color + " " + c.BgColor + " " + strconv.FormatBool(c.FullRow))
}
func (f *fakeBackend) SetFavorite(p, s string, on bool) error {
	return f.record("favorite " + s + " " + strconv.FormatBool(on))
}
func (f *fakeBackend) SetGroup(p, s, g string) error { return f.record("group " + s + " " + g) }
func (f *fakeBackend) SetGroupColor(p, g string, c Colors) error {
	return f.record("group-color " + g + " " + c.Color)
}
func (f *fakeBackend) SetGroupCollapsed(p, g string, on bool) error {
	return f.record("collapsed " + g + " " + strconv.FormatBool(on))
}
func (f *fakeBackend) RenameTab(p, s string, i int, name string) error {
	return f.record("rename-tab " + s + " " + strconv.Itoa(i) + " " + name)
}
func (f *fakeBackend) SetTabColor(p, s string, i int, text, bg string) error {
	return f.record("tab-color " + s + " " + strconv.Itoa(i) + " " + text + " " + bg)
}
func (f *fakeBackend) Open(p string) error { return f.record("open " + p) }
func (f *fakeBackend) Shutdown() error     { return f.record("shutdown") }
func (f *fakeBackend) Attach(p, s string, i int) (Attach, error) {
	return Attach{Argv: []string{"tmux", "attach-session", "-t", "$1:0"}, Env: map[string]string{"TERM": "xterm-256color"}}, nil
}

func serve(t *testing.T, backend Backend) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(NewServer(backend, "secret", "0.1.0"))
	t.Cleanup(server.Close)
	return server
}

func call(t *testing.T, server *httptest.Server, method, path, token, body string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(method, server.URL+path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out strings.Builder
	buf := make([]byte, 4096)
	for {
		n, err := res.Body.Read(buf)
		out.Write(buf[:n])
		if err != nil {
			break
		}
	}
	return res.StatusCode, out.String()
}

// Nothing without the token: the app runs sessions on the user's machine.
func TestEveryRequestNeedsTheToken(t *testing.T) {
	server := serve(t, &fakeBackend{})
	for _, token := range []string{"", "wrong"} {
		if status, _ := call(t, server, "GET", "/v1/projects", token, ""); status != http.StatusUnauthorized {
			t.Errorf("token %q: %d", token, status)
		}
	}
	if status, body := call(t, server, "GET", "/v1/version", "secret", ""); status != 200 || !strings.Contains(body, `"api":1`) {
		t.Errorf("version: %d %s", status, body)
	}
}

// The shapes docs/api.md promises, which the plugin reads.
func TestTheSnapshotHasTheDocumentedShape(t *testing.T) {
	server := serve(t, &fakeBackend{})
	status, body := call(t, server, "GET", "/v1/projects/p/snapshot", "secret", "")
	if status != 200 {
		t.Fatalf("%d %s", status, body)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err)
	}
	session := got["sessions"].([]any)[0].(map[string]any)
	tab := session["tabs"].([]any)[0].(map[string]any)
	if got["project"] != "p" || session["name"] != "api" || tab["state"] != "waiting" || got["readOnly"] != false {
		t.Fatalf("shape: %s", body)
	}
	if _, has := got["groups"]; !has {
		t.Fatal("groups missing; an empty list is expected, not nothing")
	}
}

func TestActionsReachTheBackend(t *testing.T) {
	backend := &fakeBackend{}
	server := serve(t, backend)
	for _, c := range []struct {
		method, path, body string
		want               int
	}{
		{"POST", "/v1/projects/p/sessions", `{"name":"x","path":"/w/x","agent":"claude"}`, 200},
		{"POST", "/v1/projects/p/sessions/s/start", "", 204},
		{"POST", "/v1/projects/p/sessions/s/stop", "", 204},
		{"POST", "/v1/projects/p/sessions/s/rename", `{"name":"y"}`, 204},
		{"POST", "/v1/projects/p/sessions/s/tabs", `{"agent":"codex","name":""}`, 200},
		{"DELETE", "/v1/projects/p/sessions/s/tabs/2", "", 204},
	} {
		if status, body := call(t, server, c.method, c.path, "secret", c.body); status != c.want {
			t.Errorf("%s %s: %d %s", c.method, c.path, status, body)
		}
	}
	want := []string{"new x /w/x claude", "start s", "stop s", "rename s y", "tab s codex", "close s"}
	if strings.Join(backend.calls, "|") != strings.Join(want, "|") {
		t.Fatalf("calls: %v", backend.calls)
	}
	status, body := call(t, server, "POST", "/v1/projects/p/sessions/s/tabs/0/attach", "secret", "")
	if status != 200 || !strings.Contains(body, `"argv":["tmux","attach-session","-t","$1:0"]`) {
		t.Fatalf("attach: %d %s", status, body)
	}
}

// Another instance owns the project: 409 and a word the plugin knows.
func TestAChangeTheDesktopOwnsIsRefusedInWords(t *testing.T) {
	server := serve(t, &fakeBackend{refuse: ErrOwnedByDesktop})
	status, body := call(t, server, "POST", "/v1/projects/p/sessions/s/stop", "secret", "")
	if status != http.StatusConflict || !strings.Contains(body, `"error":"owned-by-desktop"`) {
		t.Fatalf("%d %s", status, body)
	}
	server = serve(t, &fakeBackend{refuse: errors.New("tmux is not installed")})
	if status, body := call(t, server, "POST", "/v1/projects/p/sessions/s/start", "secret", ""); status != 500 || !strings.Contains(body, "tmux is not installed") {
		t.Fatalf("%d %s", status, body)
	}
	if status, _ := call(t, server, "DELETE", "/v1/projects/p/sessions/s/tabs/x", "secret", ""); status != 400 {
		t.Fatalf("a tab that is no number: %d", status)
	}
}

// The event stream: the current snapshot at once, then every change.
func TestTheEventStreamSendsSnapshots(t *testing.T) {
	feed := make(chan Snapshot, 1)
	server := serve(t, &fakeBackend{feed: feed})
	req, _ := http.NewRequest("GET", server.URL+"/v1/projects/p/events", nil)
	req.Header.Set("Authorization", "Bearer secret")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("type %q", res.Header.Get("Content-Type"))
	}
	feed <- Snapshot{Project: "p", ReadOnly: true}
	lines := bufio.NewScanner(res.Body)
	var events []string
	deadline := time.After(5 * time.Second)
	for len(events) < 2 {
		done := make(chan bool, 1)
		go func() { done <- lines.Scan() }()
		select {
		case ok := <-done:
			if !ok {
				t.Fatalf("stream ended: %v", events)
			}
			if strings.HasPrefix(lines.Text(), "data: ") {
				events = append(events, lines.Text())
			}
		case <-deadline:
			t.Fatalf("got %v", events)
		}
	}
	if !strings.Contains(events[0], `"name":"api"`) || !strings.Contains(events[1], `"readOnly":true`) {
		t.Fatalf("events: %v", events)
	}
}

// What the session list can change, as the desktop app's menus do.
func TestListChangesReachTheBackend(t *testing.T) {
	backend := &fakeBackend{}
	server := serve(t, backend)
	for _, c := range []struct{ path, body string }{
		{"/v1/projects/p/sessions/s/color", `{"color":"#FF6B6B","bgColor":"#000000","fullRow":true}`},
		{"/v1/projects/p/sessions/s/favorite", `{"favorite":true}`},
		{"/v1/projects/p/sessions/s/group", `{"groupId":"g1"}`},
		{"/v1/projects/p/groups/g1/color", `{"color":"#6BCB77"}`},
		{"/v1/projects/p/groups/g1/collapsed", `{"collapsed":true}`},
		{"/v1/projects/p/sessions/s/tabs/2/rename", `{"name":"tests"}`},
		{"/v1/projects/p/sessions/s/tabs/2/color", `{"textColor":"auto","bgColor":"#4B0082"}`},
	} {
		if status, body := call(t, server, "POST", c.path, "secret", c.body); status != 204 {
			t.Errorf("%s: %d %s", c.path, status, body)
		}
	}
	want := []string{"color s #FF6B6B #000000 true", "favorite s true", "group s g1", "group-color g1 #6BCB77",
		"collapsed g1 true", "rename-tab s 2 tests", "tab-color s 2 auto #4B0082"}
	if strings.Join(backend.calls, "|") != strings.Join(want, "|") {
		t.Fatalf("calls: %v", backend.calls)
	}
}

// Every refusal the plugin acts on comes as a word of its own, with its status.
func TestRefusalsAreWordsWithTheirStatus(t *testing.T) {
	for _, c := range []struct {
		refuse error
		status int
		word   string
	}{
		{ErrNotOpen, http.StatusConflict, "not-open"},
		{ErrNoSuchProject, http.StatusNotFound, "no-such-project"},
		{ErrNotHeadless, http.StatusForbidden, "not-headless"},
		{fmt.Errorf("opening it: %w", ErrNotOpen), http.StatusConflict, "not-open"},
	} {
		server := serve(t, &fakeBackend{refuse: c.refuse})
		status, body := call(t, server, "POST", "/v1/projects/p/sessions/s/start", "secret", "")
		if status != c.status || !strings.Contains(body, `"error":"`+c.word+`"`) {
			t.Errorf("%v: %d %s", c.refuse, status, body)
		}
	}
}

// Switching the app's project, and ending a headless app, from the IDE.
func TestOpenAndShutdownReachTheBackend(t *testing.T) {
	backend := &fakeBackend{}
	server := serve(t, backend)
	if status, body := call(t, server, "POST", "/v1/projects/work/open", "secret", ""); status != 204 {
		t.Fatalf("open: %d %s", status, body)
	}
	if status, body := call(t, server, "POST", "/v1/shutdown", "secret", ""); status != 204 {
		t.Fatalf("shutdown: %d %s", status, body)
	}
	if status, _ := call(t, server, "POST", "/v1/shutdown", "", ""); status != http.StatusUnauthorized {
		t.Fatalf("a shutdown without the token: %d", status)
	}
	if strings.Join(backend.calls, "|") != "open work|shutdown" {
		t.Fatalf("calls: %v", backend.calls)
	}
}

// The projects, the open one marked: the plugin offers to open the others.
func TestTheProjectsSayWhichIsOpen(t *testing.T) {
	server := serve(t, &fakeBackend{})
	status, body := call(t, server, "GET", "/v1/projects", "secret", "")
	var got []map[string]any
	if err := json.Unmarshal([]byte(body), &got); status != 200 || err != nil || len(got) != 2 {
		t.Fatalf("%d %s %v", status, body, err)
	}
	if got[0]["active"] != true || got[1]["active"] != false || got[1]["readOnly"] != true || got[0]["owner"] != "desktop" {
		t.Fatalf("projects: %s", body)
	}
}
