package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/izll/agent-session-manager-desktop/core/attach"
	"github.com/izll/agent-session-manager-desktop/core/ideapi"
	"github.com/izll/agent-session-manager-desktop/core/tabmodel"
	"github.com/izll/agent-session-manager-desktop/core/view"
	"github.com/izll/agent-session-manager-desktop/session"
)

// The JetBrains plugin's way in (core/ideapi), served by this app itself — with its
// window or headless — so the project has one owner. A separate process used to serve
// it, and the two fought over the project's lock.
//
// It serves the project the app has open and nothing else: the plugin follows the
// app, and opening another project from the IDE switches the app, window included.
// Its status comes from the sidebar's own sweep, made with every tab; no second sweep
// runs for it.

// The events that tell the window about what the IDE did.
const (
	// ideProjectSwitchedEvent: the IDE opened another project; the window follows.
	ideProjectSwitchedEvent = "project:switched"
	// ideSessionsChangedEvent: the IDE changed the sessions; the window's list,
	// loaded only on events, loads again.
	ideSessionsChangedEvent = "sessions:changed"
	// ideNotesChangedEvent: the IDE stored a note; a window showing it takes it
	// over, and one with unsaved text in it keeps both.
	ideNotesChangedEvent = "notes:changed"
)

// ideReapInterval is how often the IDE's abandoned mirrors are looked for. Often:
// a mirror that outlives its session keeps the agent in it running until it goes.
// One list-sessions call each time.
const ideReapInterval = 3 * time.Second

// ideAttachTimeout bounds making a mirror ready for an IDE terminal.
const ideAttachTimeout = 10 * time.Second

var (
	// errIDEAttachRefused: the gate turned the attach away, as it does while
	// the project switches or the app closes.
	errIDEAttachRefused = errors.New("the project is switching or closing; try again")
)

// ideBackend is the API's view of the app. A type of its own, not methods on App:
// every exported App method becomes a binding of the window.
type ideBackend struct {
	app    *App
	models *tabmodel.Cache
	// emit tells the window; replaced in tests.
	emit func(name string, data ...any)
	// passes holds the latest sweep, nudges a request to publish after a
	// change made here; both replace rather than queue, so neither the sweep
	// nor a call waits on the publisher.
	passes chan view.SidebarUpdate
	nudges chan struct{}

	usage ideUsage

	insight ideInsight

	mu      sync.Mutex
	last    view.SidebarUpdate
	sent    *ideapi.Snapshot
	subs    map[int]ideSubscriber
	nextSub int
}

type ideSubscriber struct {
	project string
	ch      chan ideapi.Snapshot
}

func newIDEBackend(app *App) *ideBackend {
	return &ideBackend{
		app:    app,
		models: tabmodel.NewCache(),
		emit:   func(name string, data ...any) { emitEvent(app.ctx, name, data...) },
		passes: make(chan view.SidebarUpdate, 1),
		nudges: make(chan struct{}, 1),
		subs:   map[int]ideSubscriber{},
	}
}

// observe takes one sweep with every tab. It never blocks the sweep: an older
// pass not yet published is dropped for this one.
func (b *ideBackend) observe(u view.SidebarUpdate) {
	select {
	case <-b.passes:
	default:
	}
	select {
	case b.passes <- u:
	default:
	}
}

func (b *ideBackend) nudge() {
	select {
	case b.nudges <- struct{}{}:
	default:
	}
}

// run publishes until ctx ends.
func (b *ideBackend) run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case u := <-b.passes:
			b.mu.Lock()
			b.last = u
			b.mu.Unlock()
			b.publish()
		case <-b.nudges:
			b.publish()
		}
	}
}

// publish sends the open project's snapshot to its subscribers, when it differs
// from the last one sent. Nothing is built while nobody listens. A subscriber that
// does not keep up misses snapshots; the next one is whole anyway.
func (b *ideBackend) publish() {
	b.mu.Lock()
	listening := len(b.subs) > 0
	b.mu.Unlock()
	if !listening {
		return
	}
	snapshot, instances, err := b.current()
	if err != nil {
		return
	}
	b.send(snapshot)
	// After sending and outside the lock: the first read of an agent's log takes
	// a while, and the list shows without it. What it reads goes out with the
	// next pass.
	b.models.Refresh(instances, time.Now())
}

func (b *ideBackend) send(snapshot ideapi.Snapshot) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.endStreamsLocked(snapshot.Project)
	if b.sent != nil && reflect.DeepEqual(*b.sent, snapshot) {
		return
	}
	b.sent = &snapshot
	for _, sub := range b.subs {
		select {
		case sub.ch <- snapshot:
		default:
		}
	}
}

// endStreamsLocked closes the streams of every project but open: what comes next
// is another project's, and a client must not take it for the one it asked for.
func (b *ideBackend) endStreamsLocked(open string) {
	for id, sub := range b.subs {
		if sub.project != open {
			close(sub.ch)
			delete(b.subs, id)
		}
	}
}

// current builds the open project's snapshot from storage and the last sweep of it.
func (b *ideBackend) current() (ideapi.Snapshot, []*session.Instance, error) {
	storage := b.app.storage
	active := storage.GetActiveProjectID()
	instances, groups, settings, err := storage.LoadAllWithSettings()
	if err != nil {
		return ideapi.Snapshot{}, nil, err
	}
	// Switched while loading: what was loaded may be either project's.
	if storage.GetActiveProjectID() != active {
		return ideapi.Snapshot{}, nil, ideapi.ErrNotOpen
	}
	b.mu.Lock()
	pass := b.last
	b.mu.Unlock()
	if pass.ProjectID != active {
		pass = view.SidebarUpdate{}
	}
	readOnly := !b.app.GetLockStatus().Locked
	snapshot := ideapi.BuildSnapshot(ideapi.ProjectID(active), readOnly, instances, groups, pass, b.models.Of, settings)
	ideapi.AddInsight(&snapshot, instances, pass, settings, b.app.serverDisplayName)
	return snapshot, instances, nil
}

// open refuses every project but the one the app has open.
func (b *ideBackend) open(project string) error {
	if b.app.storage.GetActiveProjectID() != ideapi.StorageID(project) {
		return ideapi.ErrNotOpen
	}
	return nil
}

// writable is open, and refuses a change while another instance owns the project.
func (b *ideBackend) writable(project string) error {
	if err := b.open(project); err != nil {
		return err
	}
	if !b.app.GetLockStatus().Locked {
		return ideapi.ErrOwnedByDesktop
	}
	return nil
}

// change makes a change through the app's own method, pinned to project, and tells
// the window and the subscribers about it.
func (b *ideBackend) change(project string, do func(expectedProjectID string) error) error {
	if err := b.writable(project); err != nil {
		return err
	}
	if err := do(ideapi.StorageID(project)); err != nil {
		return ideRefusal(err)
	}
	b.emit(ideSessionsChangedEvent)
	b.nudge()
	return nil
}

// Projects lists every project, the unnamed one first, as the window does.
func (b *ideBackend) Projects() ([]ideapi.Project, error) {
	data, err := b.app.storage.LoadProjects()
	if err != nil {
		return nil, err
	}
	active := b.app.storage.GetActiveProjectID()
	lock := b.app.GetLockStatus()
	out := []ideapi.Project{b.projectOf("", "Default", active, lock)}
	for _, p := range data.Projects {
		out = append(out, b.projectOf(p.ID, p.Name, active, lock))
	}
	return out, nil
}

// projectOf describes a project. The open one is read-only when this instance does
// not own it; another is, when some other instance has it open.
func (b *ideBackend) projectOf(id, name, active string, lock LockStatusInfo) ideapi.Project {
	project := ideapi.Project{ID: ideapi.ProjectID(id), Name: name, Active: id == active, Owner: "desktop"}
	if project.Active {
		project.ReadOnly = !lock.Locked
	} else if locked, pid := b.app.storage.IsProjectLocked(id); locked && pid != os.Getpid() {
		project.ReadOnly = true
	}
	return project
}

// Open switches the app to project, as picking it in the window does, and the window
// follows.
func (b *ideBackend) Open(project string) error {
	id := ideapi.StorageID(project)
	if b.app.storage.GetActiveProjectID() == id {
		return nil
	}
	if id != "" {
		data, err := b.app.storage.LoadProjects()
		if err != nil {
			return err
		}
		known := false
		for _, p := range data.Projects {
			known = known || p.ID == id
		}
		if !known {
			return ideapi.ErrNoSuchProject
		}
	}
	if err := b.app.SelectProject(id); err != nil {
		return err
	}
	b.emit(ideProjectSwitchedEvent, map[string]string{"projectId": id})
	b.mu.Lock()
	b.endStreamsLocked(project)
	b.mu.Unlock()
	return nil
}

// Snapshot answers from the last sweep: the sidebar's runs every second.
func (b *ideBackend) Snapshot(project string) (ideapi.Snapshot, error) {
	if err := b.open(project); err != nil {
		return ideapi.Snapshot{}, err
	}
	snapshot, instances, err := b.current()
	if err != nil {
		return ideapi.Snapshot{}, err
	}
	if snapshot.Project != project {
		return ideapi.Snapshot{}, ideapi.ErrNotOpen
	}
	// The models come with a later snapshot: reading every agent's log takes
	// seconds the first time, and the list should not wait for them.
	go b.models.Refresh(instances, time.Now())
	return snapshot, nil
}

// Subscribe streams project's snapshots while it is the open one.
func (b *ideBackend) Subscribe(project string) (<-chan ideapi.Snapshot, func()) {
	ch := make(chan ideapi.Snapshot, 4)
	if err := b.open(project); err != nil {
		close(ch)
		return ch, func() {}
	}
	b.mu.Lock()
	id := b.nextSub
	b.nextSub++
	b.subs[id] = ideSubscriber{project: project, ch: ch}
	b.mu.Unlock()
	var once sync.Once
	return ch, func() {
		once.Do(func() {
			b.mu.Lock()
			defer b.mu.Unlock()
			if _, ok := b.subs[id]; ok {
				delete(b.subs, id)
				close(ch)
			}
		})
	}
}

// NewSession makes a session and starts it: from the IDE, one asks for a session to
// work in, not for an entry in a list.
func (b *ideBackend) NewSession(project, name, path, agent string) (ideapi.Session, error) {
	var out ideapi.Session
	err := b.change(project, func(pid string) error {
		info, err := b.app.CreateSession(name, path, agent, false, "", pid)
		if err != nil {
			return err
		}
		if err := b.app.StartSession(info.ID, pid); err != nil {
			return err
		}
		inst, err := b.app.storage.GetInstance(info.ID)
		if err != nil {
			return err
		}
		out = ideapi.SessionOf(inst, nil, nil)
		return nil
	})
	return out, err
}

func (b *ideBackend) Start(project, id string) error {
	return b.change(project, func(pid string) error { return b.app.StartSession(id, pid) })
}

func (b *ideBackend) Stop(project, id string) error {
	return b.change(project, func(pid string) error { return b.app.StopSession(id, pid) })
}

func (b *ideBackend) Rename(project, id, name string) error {
	return b.change(project, func(pid string) error { return b.app.RenameSession(id, name, pid) })
}

// NewTab adds an agent tab, or a terminal for agent "terminal". A tab with no name is
// called after what runs in it.
func (b *ideBackend) NewTab(project, id, agent, name string) (ideapi.Tab, error) {
	terminal := agent == string(session.AgentTerminal)
	if name == "" {
		name = agent
		if terminal {
			name = "Terminal"
		}
	}
	var out ideapi.Tab
	err := b.change(project, func(pid string) error {
		index, err := b.app.CreateTab(id, !terminal, agent, name, "", "", pid)
		if err != nil {
			return err
		}
		out = ideapi.Tab{Index: index, Name: name, Agent: agent, State: "idle"}
		return nil
	})
	return out, err
}

func (b *ideBackend) CloseTab(project, id string, index int) error {
	return b.change(project, func(pid string) error { return b.app.CloseTab(id, index, pid) })
}

func (b *ideBackend) RenameTab(project, id string, index int, name string) error {
	return b.change(project, func(pid string) error { return b.app.RenameTab(id, index, name, pid) })
}

func (b *ideBackend) SetTabColor(project, id string, index int, textColor, bgColor string) error {
	return b.change(project, func(pid string) error {
		return b.app.SetTabColor(id, index, textColor, bgColor, pid)
	})
}

func (b *ideBackend) SetSessionColor(project, id string, colors ideapi.Colors) error {
	return b.change(project, func(pid string) error {
		return b.app.SetSessionColor(id, colors.Color, colors.BgColor, colors.FullRow, pid)
	})
}

// SetFavorite sets the mark, where the window only toggles it: the IDE says what it
// shows, and asking twice must not take the mark off again.
func (b *ideBackend) SetFavorite(project, id string, favorite bool) error {
	return b.change(project, func(pid string) error {
		done, err := b.app.beginExpectedProjectMutation(pid)
		if err != nil {
			return err
		}
		defer done()
		inst, err := b.app.storage.GetInstance(id)
		if err != nil || inst.Favorite == favorite {
			return err
		}
		inst.Favorite = favorite
		return b.app.storage.UpdateInstance(inst)
	})
}

func (b *ideBackend) SetGroup(project, id, group string) error {
	return b.change(project, func(pid string) error { return b.app.AssignToGroup(id, group, pid) })
}

func (b *ideBackend) SetGroupColor(project, group string, colors ideapi.Colors) error {
	return b.change(project, func(pid string) error {
		return b.app.SetGroupColor(group, colors.Color, colors.BgColor, colors.FullRow, pid)
	})
}

// SetGroupCollapsed sets the state, where the window only toggles it, for the same
// reason as SetFavorite. Checked and toggled in one admission, so no other change
// lands between the two.
func (b *ideBackend) SetGroupCollapsed(project, group string, collapsed bool) error {
	return b.change(project, func(pid string) error {
		done, err := b.app.beginExpectedProjectMutation(pid)
		if err != nil {
			return err
		}
		defer done()
		groups, err := b.app.storage.GetGroups()
		if err != nil {
			return err
		}
		for _, g := range groups {
			if g.ID == group {
				if g.Collapsed == collapsed {
					return nil
				}
				return b.app.storage.ToggleGroupCollapsed(group)
			}
		}
		return fmt.Errorf("no group %s", group)
	})
}

// Attach makes a mirror of the tab for an IDE terminal and says how to attach to it.
// The mirror is the IDE's own (_ide_): the window's cleanup leaves it alone, so the
// tab can be watched and typed into in both side by side. Only the owner attaches,
// as in the window: two owners' clients would fight over the same windows.
func (b *ideBackend) Attach(project, id string, index int) (ideapi.Attach, error) {
	if err := b.writable(project); err != nil {
		return ideapi.Attach{}, err
	}
	inst, err := b.app.storage.GetInstance(id)
	if err != nil {
		return ideapi.Attach{}, err
	}
	if inst.ServerID != "" || inst.ServerForWindow(index) != "" {
		return b.attachElsewhere(project, id, index)
	}
	done, ok := b.app.beginTerminalAttach(ideapi.StorageID(project))
	if !ok {
		return ideapi.Attach{}, errIDEAttachRefused
	}
	defer done()
	ctx, cancel := context.WithTimeout(context.Background(), ideAttachTimeout)
	defer cancel()
	environ := os.Environ()
	ready, err := attach.Prepare(ctx, inst.TmuxSessionName(), index, attach.IDEInfix, environ)
	if err != nil {
		return ideapi.Attach{}, err
	}
	cmd := ready.Command(context.Background())
	argv := append([]string{cmd.Path}, cmd.Args[1:]...)
	return ideapi.Attach{Argv: argv, Env: envAdded(environ, cmd.Env)}, nil
}

// attachNeeds are the variables an attach cannot do without: what tmux draws for, in which
// encoding, and where its server's socket is.
var attachNeeds = map[string]bool{"TERM": true, "LANG": true, "LC_ALL": true, "TMUX_TMPDIR": true}

// envAdded is what the IDE's terminal is given on top of its own environment: what env sets
// beyond environ, and what the attach needs even where this app already had it. The IDE was
// started by something else — from the desktop, without a TERM — and tmux then refuses to
// attach.
func envAdded(environ, env []string) map[string]string {
	had := map[string]bool{}
	for _, kv := range environ {
		had[kv] = true
	}
	out := map[string]string{}
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok && (!had[kv] || attachNeeds[k]) {
			out[k] = v
		}
	}
	return out
}

// Shutdown ends a headless app. A window is the user's to close.
func (b *ideBackend) Shutdown() error {
	quit := b.app.quitHeadless
	if quit == nil {
		return ideapi.ErrNotHeadless
	}
	// After the answer: the server waits for this request on its way down.
	go quit()
	return nil
}

// ideService is the running API: its server, its discovery file, and the loops
// that publish snapshots and reap mirrors.
type ideService struct {
	backend *ideBackend
	server  *http.Server
	file    ideapi.File
	cancel  context.CancelFunc
	wg      sync.WaitGroup
}

// startIDEAPI serves the API on loopback and writes the file the plugin finds it by.
// A failure is logged and the app runs on without it.
func (a *App) startIDEAPI(headless bool) {
	service, err := startIDEService(a, headless)
	if err != nil {
		log.Printf("[ide] not serving the IDE: %v", err)
		return
	}
	a.ide = service
	log.Printf("[ide] serving the IDE on %s (%s)", service.server.Addr, service.file.Path)
}

func startIDEService(app *App, headless bool) (*ideService, error) {
	dir, err := ideapi.Folder()
	if err != nil {
		return nil, err
	}
	token, err := newIDEToken()
	if err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	port := listener.Addr().(*net.TCPAddr).Port
	file, err := ideapi.Write(dir, ideapi.Info{
		PID: os.Getpid(), Port: port, Token: token, Version: Version, API: ideapi.APIVersion, Headless: headless,
	})
	if err != nil {
		listener.Close()
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &ideService{backend: newIDEBackend(app), file: file, cancel: cancel}
	s.server = &http.Server{
		Addr:              listener.Addr().String(),
		Handler:           ideapi.NewServer(s.backend, token, Version),
		ReadHeaderTimeout: 10 * time.Second,
		// Requests end with the service: an event stream would otherwise
		// hold the server's shutdown until its client went.
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	s.wg.Add(3)
	go func() {
		defer s.wg.Done()
		if err := s.server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("[ide] server stopped: %v", err)
		}
	}()
	go func() {
		defer s.wg.Done()
		s.backend.run(ctx)
	}()
	go func() {
		defer s.wg.Done()
		reapIDEMirrorsEvery(ctx, app, ideReapInterval)
	}()
	return s, nil
}

// reapIDEMirrorsEvery removes the IDE terminals' mirrors once their client has
// gone, while this instance owns its project: the owner is whom the plugin's
// terminals came from.
func reapIDEMirrorsEvery(ctx context.Context, app *App, every time.Duration) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			if app.GetLockStatus().Locked {
				reapCtx, cancel := context.WithTimeout(ctx, ideAttachTimeout)
				attach.ReapIDEMirrors(reapCtx, attach.Local, now)
				cancel()
			}
		}
	}
}

// stop removes the discovery file first, so no client finds a server going away,
// then ends the streams, the server and the loops.
func (s *ideService) stop() {
	s.file.Remove()
	s.cancel()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := s.server.Shutdown(ctx); err != nil {
		s.server.Close()
	}
	s.wg.Wait()
}

// stopIDEAPI ends the API, if it runs.
func (a *App) stopIDEAPI() {
	if a.ide != nil {
		a.ide.stop()
	}
}

// observeForIDE hands a sweep with every tab to the API, if it runs.
func (a *App) observeForIDE(u view.SidebarUpdate) {
	if a.ide != nil {
		a.ide.backend.observe(u)
	}
}

func newIDEToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
