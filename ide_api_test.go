package main

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/izll/agent-session-manager-desktop/core/attach"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/izll/agent-session-manager-desktop/core/ideapi"
	"github.com/izll/agent-session-manager-desktop/core/projectgate"
	"github.com/izll/agent-session-manager-desktop/session"
)

// ideTestApp is an app that owns the default project, in a home of its own and
// beside a multiplexer socket folder of its own: nothing here reaches the user's
// storage or tmux server. A project switch's mouse bindings are not applied.
func ideTestApp(t *testing.T) *App {
	t.Helper()
	storage := guardedTestStorage(t)
	t.Setenv("TMUX_TMPDIR", t.TempDir())
	t.Setenv("TMUX", "")
	mouseCopy := applyRuntimeMouseCopy
	applyRuntimeMouseCopy = func(context.Context, bool) {}
	t.Cleanup(func() { applyRuntimeMouseCopy = mouseCopy })
	if err := storage.LockProjectForUse(""); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(storage.UnlockProject)
	return &App{storage: storage, projectGate: projectgate.Gate{Locked: true}, servers: newServerPool()}
}

// recordingIDE is the app's IDE backend with its window events recorded.
type recordingIDE struct {
	*ideBackend
	mu     sync.Mutex
	events []string
}

func newRecordingIDE(app *App) *recordingIDE {
	r := &recordingIDE{ideBackend: newIDEBackend(app)}
	r.emit = func(name string, data ...any) {
		r.mu.Lock()
		defer r.mu.Unlock()
		if len(data) > 0 {
			payload, _ := json.Marshal(data[0])
			name += " " + string(payload)
		}
		r.events = append(r.events, name)
	}
	return r
}

func (r *recordingIDE) emitted() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.events...)
}

// Every project, the open one marked; one another instance has open is read-only.
func TestTheIDESeesEveryProjectAndWhichIsOpen(t *testing.T) {
	app := ideTestApp(t)
	work, err := app.storage.AddProject("Work")
	if err != nil {
		t.Fatal(err)
	}
	b := newRecordingIDE(app)
	got, err := b.Projects()
	if err != nil || len(got) != 2 {
		t.Fatalf("%+v, %v", got, err)
	}
	if got[0].ID != ideapi.DefaultProject || !got[0].Active || got[0].ReadOnly {
		t.Errorf("the open project: %+v", got[0])
	}
	if got[1].ID != work.ID || got[1].Name != "Work" || got[1].Active || got[1].ReadOnly {
		t.Errorf("another project: %+v", got[1])
	}

	lock := filepath.Join(os.Getenv("HOME"), ".config", "agent-session-manager-desktop", "project-locks", work.ID+".lock")
	if err := os.MkdirAll(filepath.Dir(lock), 0o700); err != nil {
		t.Fatal(err)
	}
	// Some other live process holds it: this test's parent.
	if err := os.WriteFile(lock, []byte(strconv.Itoa(os.Getppid())), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, _ := b.Projects(); !got[1].ReadOnly {
		t.Errorf("a project open elsewhere is not read-only: %+v", got[1])
	}
	app.projectGate.Locked = false
	if got, _ := b.Projects(); !got[0].ReadOnly || !got[0].Active {
		t.Errorf("the open project, owned by another instance: %+v", got[0])
	}
}

// Only the open project is served; the rest are refused in a word, without a change.
func TestTheIDEIsServedTheOpenProjectOnly(t *testing.T) {
	app := ideTestApp(t)
	work, _ := app.storage.AddProject("Work")
	b := newRecordingIDE(app)
	if _, err := b.Snapshot(work.ID); !errors.Is(err, ideapi.ErrNotOpen) {
		t.Errorf("snapshot: %v", err)
	}
	for name, err := range map[string]error{
		"start":    b.Start(work.ID, "s"),
		"rename":   b.Rename(work.ID, "s", "x"),
		"favorite": b.SetFavorite(work.ID, "s", true),
	} {
		if !errors.Is(err, ideapi.ErrNotOpen) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := b.Attach(work.ID, "s", 0); !errors.Is(err, ideapi.ErrNotOpen) {
		t.Errorf("attach: %v", err)
	}
	changes, stop := b.Subscribe(work.ID)
	defer stop()
	if _, open := <-changes; open {
		t.Error("a stream of a project not open was kept open")
	}
	if events := b.emitted(); len(events) != 0 {
		t.Errorf("the window was told %v", events)
	}
}

// A second instance watches: it lists and snapshots, and every change is refused in
// the word the plugin knows.
func TestTheIDEOnlyWatchesAProjectAnotherInstanceOwns(t *testing.T) {
	app := ideTestApp(t)
	inst := &session.Instance{ID: "s1", Name: "api", Path: t.TempDir(), Status: session.StatusStopped}
	if err := app.storage.AddInstance(inst); err != nil {
		t.Fatal(err)
	}
	app.projectGate.Locked = false
	b := newRecordingIDE(app)
	snapshot, err := b.Snapshot(ideapi.DefaultProject)
	if err != nil || !snapshot.ReadOnly || len(snapshot.Sessions) != 1 {
		t.Fatalf("%+v, %v", snapshot, err)
	}
	for name, err := range map[string]error{
		"start":     b.Start(ideapi.DefaultProject, "s1"),
		"color":     b.SetSessionColor(ideapi.DefaultProject, "s1", ideapi.Colors{Color: "#fff"}),
		"close tab": b.CloseTab(ideapi.DefaultProject, "s1", 1),
	} {
		if !errors.Is(err, ideapi.ErrOwnedByDesktop) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := b.Attach(ideapi.DefaultProject, "s1", 0); !errors.Is(err, ideapi.ErrOwnedByDesktop) {
		t.Errorf("attach: %v", err)
	}
}

// The list's edits land where the window reads them, as the window's own do; the
// window is told to load its list again. Favourite and collapsed are set, not
// toggled: asking twice leaves them as asked.
func TestTheIDEsEditsAreTheWindows(t *testing.T) {
	app := ideTestApp(t)
	inst := &session.Instance{ID: "s1", Name: "api", Path: t.TempDir(), Status: session.StatusStopped,
		FollowedWindows: []session.FollowedWindow{{Index: 2, Name: "tests", Agent: session.AgentTerminal}}}
	if err := app.storage.AddInstance(inst); err != nil {
		t.Fatal(err)
	}
	group, err := app.storage.AddGroup("Work")
	if err != nil {
		t.Fatal(err)
	}
	b := newRecordingIDE(app)
	p := ideapi.DefaultProject
	must := func(what string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	}
	must("colour", b.SetSessionColor(p, "s1", ideapi.Colors{Color: "#FF6B6B", BgColor: "#000000", FullRow: true}))
	must("favourite", b.SetFavorite(p, "s1", true))
	must("favourite again", b.SetFavorite(p, "s1", true))
	must("group", b.SetGroup(p, "s1", group.ID))
	must("group colour", b.SetGroupColor(p, group.ID, ideapi.Colors{Color: "#6BCB77"}))
	must("collapse", b.SetGroupCollapsed(p, group.ID, true))
	must("collapse again", b.SetGroupCollapsed(p, group.ID, true))
	must("tab colour", b.SetTabColor(p, "s1", 2, "auto", "#4B0082"))
	if err := b.SetGroupCollapsed(p, "nope", true); err == nil {
		t.Error("a group that does not exist was collapsed")
	}

	snapshot, err := b.Snapshot(p)
	must("snapshot", err)
	s := snapshot.Sessions[0]
	if s.Color != "#FF6B6B" || s.BgColor != "#000000" || !s.FullRowColor || !s.Favorite || s.GroupID != group.ID {
		t.Errorf("session: %+v", s)
	}
	if g := snapshot.Groups[0]; g.Color != "#6BCB77" || !g.Collapsed {
		t.Errorf("group: %+v", g)
	}
	if tab := s.Tabs[1]; tab.TextColor != "auto" || tab.BgColor != "#4B0082" {
		t.Errorf("tab: %+v", tab)
	}
	if events := b.emitted(); len(events) != 8 || events[0] != ideSessionsChangedEvent {
		t.Errorf("the window was told %v", events)
	}
	must("uncollapse", b.SetGroupCollapsed(p, group.ID, false))
	must("unfavourite", b.SetFavorite(p, "s1", false))
	snapshot, _ = b.Snapshot(p)
	if snapshot.Sessions[0].Favorite || snapshot.Groups[0].Collapsed {
		t.Errorf("not set back: %+v %+v", snapshot.Sessions[0], snapshot.Groups[0])
	}
}

// Opening another project from the IDE switches the app, and the window follows;
// the old project's streams end. An unknown project is said to be one.
func TestOpeningAProjectFromTheIDESwitchesTheApp(t *testing.T) {
	app := ideTestApp(t)
	work, _ := app.storage.AddProject("Work")
	b := newRecordingIDE(app)
	old, stop := b.Subscribe(ideapi.DefaultProject)
	defer stop()

	if err := b.Open("nope"); !errors.Is(err, ideapi.ErrNoSuchProject) {
		t.Fatalf("unknown project: %v", err)
	}
	if err := b.Open(work.ID); err != nil {
		t.Fatal(err)
	}
	if got := app.storage.GetActiveProjectID(); got != work.ID {
		t.Fatalf("the app is on %q", got)
	}
	if !app.GetLockStatus().Locked {
		t.Fatal("the app does not own the project it switched to")
	}
	if events := b.emitted(); len(events) != 1 || events[0] != ideProjectSwitchedEvent+` {"projectId":"`+work.ID+`"}` {
		t.Fatalf("the window was told %v", events)
	}
	if _, open := <-old; open {
		t.Fatal("the old project's stream was kept open")
	}
	if _, err := b.Snapshot(work.ID); err != nil {
		t.Fatalf("the new project is not served: %v", err)
	}
	if err := b.Open(work.ID); err != nil || len(b.emitted()) != 1 {
		t.Fatalf("opening the open project again: %v, %v", err, b.emitted())
	}
	if err := b.Open(ideapi.DefaultProject); err != nil || app.storage.GetActiveProjectID() != "" {
		t.Fatalf("back to the default: %v, on %q", err, app.storage.GetActiveProjectID())
	}
}

// The IDE's terminal is told only what the attach adds to its own environment.
func TestTheAttachEnvironmentIsWhatItAdds(t *testing.T) {
	got := envAdded([]string{"HOME=/h", "TERM=dumb"}, []string{"HOME=/h", "TERM=dumb", "TERM=xterm-256color", "LANG=en_US.UTF-8"})
	if len(got) != 2 || got["TERM"] != "xterm-256color" || got["LANG"] != "en_US.UTF-8" {
		t.Fatalf("got %v", got)
	}
}

// Only a headless app may be ended from the IDE, and it answers before it goes.
func TestOnlyAHeadlessAppShutsDownFromTheIDE(t *testing.T) {
	app := ideTestApp(t)
	b := newRecordingIDE(app)
	if err := b.Shutdown(); !errors.Is(err, ideapi.ErrNotHeadless) {
		t.Fatalf("a window: %v", err)
	}
	quit := make(chan struct{})
	app.quitHeadless = func() { close(quit) }
	if err := b.Shutdown(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-quit:
	case <-time.After(5 * time.Second):
		t.Fatal("not ended")
	}
}

// The service, as startup runs it: the file the plugin finds it by, a server behind
// the token, and nothing left of either once it stops.
func TestTheIDEServiceIsFoundAndGoesAway(t *testing.T) {
	app := ideTestApp(t)
	app.startIDEAPI(true)
	if app.ide == nil {
		t.Fatal("not started")
	}
	dir, _ := ideapi.Folder()
	info, ok := ideapi.Read(dir, os.Getpid())
	if !ok || !info.Headless || info.API != ideapi.APIVersion || len(info.Token) != 64 {
		t.Fatalf("discovery: %+v, %v", info, ok)
	}
	get := func(path, token string) (int, string) {
		req, _ := http.NewRequest("GET", "http://127.0.0.1:"+strconv.Itoa(info.Port)+path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(body)
	}
	if status, _ := get("/v1/projects", "wrong"); status != http.StatusUnauthorized {
		t.Fatalf("without the token: %d", status)
	}
	if status, body := get("/v1/projects", info.Token); status != 200 || !strings.Contains(body, `"active":true`) {
		t.Fatalf("projects: %d %s", status, body)
	}
	// An event stream open while it stops must not hold the stop.
	req, _ := http.NewRequest("GET", "http://127.0.0.1:"+strconv.Itoa(info.Port)+"/v1/projects/default/events", nil)
	req.Header.Set("Authorization", "Bearer "+info.Token)
	stream, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Body.Close()

	stopped := make(chan struct{})
	go func() { app.stopIDEAPI(); close(stopped) }()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("the stop waited on the event stream")
	}
	if _, ok := ideapi.Read(dir, os.Getpid()); ok {
		t.Fatal("the discovery file was left behind")
	}
	if _, err := http.Get("http://127.0.0.1:" + strconv.Itoa(info.Port) + "/v1/version"); err == nil {
		t.Fatal("still serving")
	}
}

// The IDE's environment is not the app's. Started from a terminal the app has TERM itself;
// an IDE started from the desktop has none, and tmux refuses to attach without one. What an
// attach needs is sent even where the app already had it.
func TestAnAttachSendsWhatItNeedsWhateverTheAppWasStartedFrom(t *testing.T) {
	environ := []string{"HOME=/h", "TERM=xterm-256color", "LANG=en_US.UTF-8", "TMUX_TMPDIR=/run/t"}
	got := envAdded(environ, attach.Env(environ))
	want := map[string]string{"TERM": "xterm-256color", "LANG": "en_US.UTF-8", "LC_ALL": "en_US.UTF-8", "TMUX_TMPDIR": "/run/t"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
}
