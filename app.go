package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/izll/agent-session-manager-desktop/core/actions"
	"github.com/izll/agent-session-manager-desktop/core/attach"
	"github.com/izll/agent-session-manager-desktop/core/bootstrap"
	"github.com/izll/agent-session-manager-desktop/core/projectgate"
	"github.com/izll/agent-session-manager-desktop/core/statusweep"
	"github.com/izll/agent-session-manager-desktop/core/view"
	"github.com/izll/agent-session-manager-desktop/mcp"
	"github.com/izll/agent-session-manager-desktop/mobile"
	"github.com/izll/agent-session-manager-desktop/passwords"
	"github.com/izll/agent-session-manager-desktop/remote"
	"github.com/izll/agent-session-manager-desktop/session"
	"github.com/izll/agent-session-manager-desktop/session/filters"
	"github.com/izll/agent-session-manager-desktop/updater"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// App struct holds the application state
type App struct {
	ctx               context.Context
	storage           *session.Storage
	historyIndex      *session.HistoryIndex
	historyMu         sync.Mutex
	portableImportMu  sync.Mutex
	portableImports   map[string]portableImportSnapshot
	portableImportIDs []string
	ptys              map[string]*ptySession
	ptyMu             sync.RWMutex
	ptyDrainDone      chan struct{}
	// projectGate pins the active project for each operation, and records
	// whether this instance owns its lock (core/projectgate). A named field,
	// not an embedding: the gate's exported methods would become Wails
	// bindings.
	projectGate projectgate.Gate
	// terminalDirSaves paces how often the sidebar poll saves where the
	// terminal tabs are. See terminalDirSaveInterval.
	terminalDirSaves eventThrottle
	// runningSaves paces the poll's record of what is running, and
	// runningStops keeps it from undoing a stop made while a pass was out
	// (interrupted_work.go).
	runningSaves eventThrottle
	runningStops runningStops
	termServer   *TerminalServer
	// servers holds one live connection per remote machine, shared by every
	// session that runs there.
	servers *serverPool
	// The last completed sidebar sweep, shared by every reader so one pass
	// over the servers serves them all.
	sidebarSnapshotMu sync.RWMutex
	sidebarSnapshot   SidebarUpdate
	sidebarSnapshotAt time.Time
	// connecting deduplicates background dials, so routing a hundred sessions
	// does not queue a hundred connections to the same server.
	connecting        sync.Map
	dictation         *DictationService
	activityStats     *ActivityStatsRecorder
	previewCancel     context.CancelFunc
	previewWG         sync.WaitGroup
	attentionMu       sync.Mutex
	attentionCancel   context.CancelFunc
	attentionWG       sync.WaitGroup
	githubWatch       githubWatchRunner
	orphanCleanupMu   sync.Mutex
	orphanCleanupStop context.CancelFunc
	orphanCleanupWG   sync.WaitGroup
	updateCheckMu     sync.Mutex
	updateCheckStop   context.CancelFunc
	updateCheckWG     sync.WaitGroup
	// Set once an update is installed. This process is still the old binary,
	// so a later check would find the same release and advertise it again.
	updateInstalled     atomic.Bool
	updateInstallMu     sync.Mutex
	updateInstallCancel context.CancelFunc
	updateInstalling    bool
	updateShuttingDown  bool
	updateCriticalWG    sync.WaitGroup
	tmuxWorkMu          sync.Mutex
	tmuxWorkCtx         context.Context
	tmuxWorkStop        context.CancelFunc
	tmuxWorkWG          sync.WaitGroup
	lastTypingSignal    int64 // unix nano timestamp of last typing signal
	// deletedFiles holds files deleted from the file browser while the
	// deletion can be undone (deleted_files.go).
	deletedFiles        deletedFileHolds
	tokenUsage          tokenUsageState
	passwordsMu         sync.Mutex
	passwords           *passwords.Manager
	cancelPasswordFetch context.CancelFunc
	tabReadings         statusweep.TabReadings
	background          backgroundJobs
	// backgroundFailed replaces the event in tests.
	backgroundFailed func(BackgroundCommandFailure)
	duplicatesMu     sync.Mutex
	mobileMu         sync.Mutex
	mobileServer     *mobile.Server
	mobileDevices    *mobile.Devices
	mobilePort       int
	duplicates       []DuplicateConversation
	// mobileOff keeps the phone's page off whatever the settings say, as
	// --serve --no-mobile asks.
	mobileOff bool
	// ide serves the IDE plugin (ide_api.go); nil when it could not start.
	ide *ideService
	// quitHeadless ends a headless run; nil with a window, which the IDE may
	// not close.
	quitHeadless func()
}

type eventThrottle struct {
	mu       sync.Mutex
	last     time.Time
	interval time.Duration
}

func (t *eventThrottle) allow(now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.last.IsZero() && now.Sub(t.last) < t.interval {
		return false
	}
	t.last = now
	return true
}

// ptySession represents an active PTY connection
type ptySession struct {
	// ptmx is a PTY master on Unix and a pipe pair on Windows — see
	// session.StartTerminal. Only Read/Write/Close are used on it.
	ptmx      session.TerminalStream
	cmd       *exec.Cmd
	session   *session.Instance
	windowID  int
	projectID string
	cancel    context.CancelFunc
}

// NewApp creates a new App application struct
func NewApp() *App {
	return &App{
		ptys:             make(map[string]*ptySession),
		servers:          newServerPool(),
		terminalDirSaves: eventThrottle{interval: terminalDirSaveInterval},
		runningSaves:     eventThrottle{interval: runningRecordInterval},
	}
}

// startup is called when the app starts
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx

	// PATH, debug logging, the detection patterns, storage, the start size and
	// clipboard forwarding: what a headless daemon needs as well, so it lives in
	// core/bootstrap. What follows it here is the desktop's own.
	storage, err := bootstrap.Init(bootstrap.Options{
		// Verbose logs in a dev build, or in any build started with --debug /
		// ASMGR_DEBUG=1 — so a user hitting a bug can produce a diagnostic log
		// without installing a different binary.
		Debug:         isDevMode || debugEnabled,
		BeforeStorage: func() { a.beforeStorage(ctx) },
	})
	if err != nil {
		logStartupError(ctx, fmt.Sprintf("Failed to initialize storage: %v", err))
		return
	}
	a.storage = storage
	go purgeStaleDeletedFiles(storage.DeletedFilesDir(), time.Now())
	// The GitHub subscriptions were once kept in the active project's settings; the
	// first read moves them to the app's own file. Read now, before anything saves
	// the project's settings without the old field.
	if _, err := storage.GitHubWatches(); err != nil {
		log.Printf("[github-watch] could not read the subscriptions: %v", err)
	}

	// Single-instance-per-project guard. Two GUIs on the same project attach
	// to the same tmux sessions and rip each other's ptys out
	// ("read /dev/ptmx: input/output error"), silently killing tabs. Try to
	// claim the active project's lock; if another live instance holds it,
	// record the holder's PID so the frontend can warn instead of stomping
	// the tmux state. We DON'T abort startup — the UI is still usable for
	// read-only browsing — but terminal attaches are gated on a.projectGate.Locked.
	//
	// A headless instance holding the project stood in for a window; this
	// window takes over from it instead of opening read-only.
	if !windowless(ctx) {
		a.takeProjectFromHeadless(ctx)
	}
	bootstrap.ClaimProject(a.storage, &a.projectGate)

	// After the lock, not before it.
	//
	// The mouse-copy half of this is gated on a.projectGate.Locked — only the lock
	// owner may rewrite tmux key tables, which are server-wide and shared with
	// whatever else is attached. Called before the claim, that gate was always
	// shut, so the setting silently never applied at start-up: a binding left
	// by an earlier run stayed in force, and a fresh install kept copy-on-select
	// on for someone who never asked for it. SelectProject has always had this
	// order right; only start-up was inverted.
	a.applyActiveProjectRuntimeSettings()

	statsRecorder, err := NewActivityStatsRecorder()
	if err != nil {
		logStartupError(ctx, fmt.Sprintf("Failed to initialize activity statistics: %v", err))
	} else {
		a.activityStats = statsRecorder
	}

	// Start WebSocket terminal server for low-latency terminal I/O
	a.termServer = NewTerminalServer(storage, 9753)
	// The terminal server reaches back for the connection pool when a session
	// lives on a server. Set here rather than passed to the constructor, which
	// tests call without an app.
	a.termServer.app = a
	a.termServer.typingSignal = &a.lastTypingSignal
	a.termServer.beginAttach = a.beginTerminalAttach
	if err := a.termServer.Start(); err != nil {
		logStartupError(ctx, fmt.Sprintf("Failed to start terminal server: %v", err))
	}

	// Attention notifications (desktop/ntfy when an agent starts waiting).
	// Backend-side so it keeps working while the window is unfocused.
	if err := desktopNotificationInitialize(ctx); err != nil {
		log.Printf("[notify] native desktop notification initialization failed: %v", err)
	}
	a.startAttentionWatcher(ctx)
	a.startGitHubWatcher(ctx)
	a.startTokenUsageWatcher()

	// Set dictation callbacks (instance created in main.go). There is none without a
	// window, as with --serve: dictation types into the window's terminals.
	if a.dictation != nil {
		a.dictation.SetTerminalServer(a.termServer)
		a.dictation.SetStateChangeCallback(func(listening bool) {
			emitEvent(ctx, "dictation:state", listening)
		})
		a.dictation.SetErrorCallback(func(title, message string) {
			emitEvent(ctx, "dictation:error", map[string]string{
				"title":   title,
				"message": message,
			})
		})
		// Throttle voice level events to ~10Hz for smooth UI without flooding Wails events
		voiceEvents := eventThrottle{interval: 80 * time.Millisecond}
		a.dictation.SetVoiceLevelCallback(func(level float64) {
			if !voiceEvents.allow(time.Now()) {
				return
			}
			emitEvent(ctx, "dictation:voiceLevel", level)
		})
		a.dictation.SetInterimTextCallback(func(text string) {
			emitEvent(ctx, "dictation:interimText", text)
		})
		a.dictation.SetFieldTextCallback(func(text string) {
			emitEvent(ctx, "dictation:fieldText", text)
		})
		a.dictation.SetFieldDeleteCallback(func(count int) {
			emitEvent(ctx, "dictation:fieldDelete", count)
		})
	}

	// Clean up orphaned GUI tmux sessions from previous runs. This owns tmux
	// processes and a project read lock, so shutdown must be able to cancel and
	// reap it before releasing project ownership.
	a.startOrphanCleanup(ctx)
	go a.watchTabsClosingOnExit(ctx)
	go a.watchDuplicateConversations(ctx)
	go a.watchBackgroundJobs(ctx)
	// After the project lock above: only its owner may let a phone in.
	a.startMobileIfEnabled()
	// Before the sweep, which feeds it. With the window and without: whichever
	// owns the project serves the IDE.
	a.startIDEAPI(windowless(ctx))
	// Resize/redraw maintenance is deliberately asynchronous so terminal resize
	// events do not stall the UI. Give it an application-owned lifecycle: the
	// workers touch tmux and retain project ownership, so shutdown must cancel
	// and reap them before terminal/project teardown.
	a.startTmuxMaintenance(ctx)

	// Start preview polling in background
	previewCtx, previewCancel := context.WithCancel(ctx)
	a.previewCancel = previewCancel
	a.previewWG.Add(1)
	go func() {
		defer a.previewWG.Done()
		a.startPreviewPolling(previewCtx)
	}()

	// Pull remote agent filters periodically. Hard-coded URL + host
	// allowlist; refuses to run until session/filters/remote.go has a
	// real RemoteFiltersURL set, so this is a no-op for now.
	filters.StartRemoteUpdater(ctx)

	a.startAutoCheckForUpdate(ctx)
}

// beforeStorage is the desktop's part of start-up that has to precede the
// first session read from disk. PATH is already repaired when it runs.
func (a *App) beforeStorage(ctx context.Context) {
	// Sessions that run on a server need their commands pointed there as soon
	// as they are read from disk — before the sidebar polls them, before the
	// terminal attaches. Installed here rather than called from each place
	// that loads one, because every place that forgets is a session quietly
	// managed against the wrong machine.
	session.RouteInstance = func(inst *session.Instance) {
		if err := a.routeSessionCommands(inst); err != nil {
			log.Printf("[servers] session %s stays unreachable: %v", inst.Name, err)
		}
	}

	// A Codex conversation continued through its background server runs without
	// YOLO; the user is told and offered to stop the server.
	session.SetCodexDaemonHeldHandler(func(notice session.CodexDaemonHeldNotice) {
		emitEvent(ctx, codexDaemonHeldEvent, a.codexDaemonHeldPayload(notice))
	})

	// Clear the "before" files left by external diffs. Done here rather than
	// when each editor closes: we never learn when that is, and deleting one
	// while its editor is still starting shows an empty pane.
	go sweepDiffTempDirs()

	if debugEnabled {
		log.Printf("[debug] verbose logging enabled (version %s)", Version)
	}

	// Clear what the last update could not delete while it was still running.
	// Nothing holds those files open now, so this is the moment they can go.
	updater.CleanStaleUpdateFiles()
}

func (a *App) startAutoCheckForUpdate(parent context.Context) {
	a.updateCheckMu.Lock()
	defer a.updateCheckMu.Unlock()
	if a.updateCheckStop != nil {
		return
	}
	ctx, cancel := context.WithCancel(parent)
	a.updateCheckStop = cancel
	a.updateCheckWG.Add(1)
	go func() {
		defer a.updateCheckWG.Done()
		a.autoCheckForUpdate(ctx)
	}()
}

func (a *App) stopAutoCheckForUpdate() {
	a.updateCheckMu.Lock()
	defer a.updateCheckMu.Unlock()
	if a.updateCheckStop == nil {
		return
	}
	a.updateCheckStop()
	a.updateCheckWG.Wait()
	a.updateCheckStop = nil
}

// How the automatic update check is paced. The check itself is throttled by
// updater.CheckInterval; the recheck only asks whether that time has come, so
// an app left open for days still hears of a release without extra requests.
var (
	updateCheckFirstDelay = 30 * time.Second
	updateCheckRecheck    = time.Hour
	// One round of the loop; a variable so a test can count the rounds
	// without reaching GitHub.
	updateCheckRound = (*App).checkForUpdateIfDue
	// The network half of a round, a variable for the same reason.
	refreshAvailableUpdate = updater.RefreshAvailableUpdateContext
)

// autoCheckForUpdate looks for a new release shortly after launch and then
// again whenever updater.CheckInterval has passed, for as long as the app
// runs. It only ever notifies — installing stays a deliberate action in the
// update dialog.
func (a *App) autoCheckForUpdate(ctx context.Context) {
	// Let the window finish coming up first; a release check is never urgent.
	select {
	case <-time.After(updateCheckFirstDelay):
	case <-ctx.Done():
		return
	}
	ticker := time.NewTicker(updateCheckRecheck)
	defer ticker.Stop()
	for {
		updateCheckRound(a, ctx)
		select {
		case <-ticker.C:
		case <-ctx.Done():
			return
		}
	}
}

func (a *App) checkForUpdateIfDue(ctx context.Context) {
	if a.updateInstalled.Load() || !updater.ShouldCheckForUpdate() {
		return
	}
	latest, err := refreshAvailableUpdate(ctx, Version)
	if a.updateInstalled.Load() {
		// Installed while the request was out; the refresh has just cached
		// the release again.
		updater.ClearAvailableUpdate()
		return
	}
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		log.Printf("[update] automatic check failed: %v", err)
		return
	}
	if latest == "" {
		return
	}
	if ctx.Err() != nil {
		return
	}

	log.Printf("[update] %s available (running %s)", latest, Version)
	emitEvent(ctx, "update:available", map[string]string{
		"version": latest,
		"current": Version,
	})
}

// IsDevMode returns whether the app is running in dev mode
func (a *App) IsDevMode() bool {
	return isDevMode
}

// shutdown is called when the app is closing
func (a *App) shutdown(ctx context.Context) {
	a.stopMobile()
	// First, like the phone: its calls go through everything torn down below.
	a.stopIDEAPI()
	// Installing the replacement executable is a transaction that must not be
	// interrupted by our own process teardown. Close the gate before stopping
	// other services so no new Wails update request can race this shutdown, and
	// wait for an already-running install to finish its final swap/rollback.
	a.stopUpdateInstall()

	// A project switch transfers an OS-level ownership lock. Serialize the
	// complete transfer with teardown and permanently close the project gate;
	// otherwise an in-flight SelectProject can acquire a new project lock after
	// shutdown has already released the old one.
	a.beginProjectShutdown()
	defer a.endProjectShutdown()

	// Stop every background storage/tmux reader before releasing the project
	// lock or removing terminal mirrors. Both pollers capture panes and read the
	// active project; letting either survive into teardown races the resources
	// shutdown is about to invalidate.
	a.stopAutoCheckForUpdate()
	a.stopAttentionWatcher()
	a.stopGitHubWatcher()
	a.stopTokenUsage()
	a.stopPasswords()
	desktopNotificationCleanup(ctx)
	a.stopPreviewPolling()
	a.stopOrphanCleanup()
	a.stopTmuxMaintenance()
	// A deletion still undoable when the app closes is final.
	a.deletedFiles.discardAll()
	session.FlushStartSize()
	// Dictation owns audio/hotkey goroutines whose callbacks can write to the
	// terminal and emit frontend events. Drain and detach them before stopping
	// the TerminalServer or releasing the active project's ownership.
	if a.dictation != nil {
		a.dictation.Shutdown()
	}
	legacyPTYCtx, cancelLegacyPTY := context.WithTimeout(context.Background(), 10*time.Second)
	if err := a.closeAllLegacyPTYs(legacyPTYCtx); err != nil {
		log.Printf("[terminal] legacy PTY shutdown did not complete cleanly: %v", err)
	}
	cancelLegacyPTY()
	if a.termServer != nil {
		stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if err := a.termServer.Stop(stopCtx); err != nil {
			log.Printf("[terminal] shutdown did not complete cleanly: %v", err)
		}
		cancel()
	}
	// Close the server connections after the terminals that were using them,
	// and before the project lock is released: a helper process ending is what
	// tells the far end nobody is listening. The tmux sessions there carry on,
	// which is the whole point of running them on a server.
	if a.servers != nil {
		a.servers.closeAll()
	}
	// An MCP client may still be inside its npx/startup handshake while its
	// Wails request holds the project read lock. Cancel and reap those starts
	// before waiting for exclusive project teardown; doing this at the end made
	// shutdown wait for the full external startup timeout (or forever if npx
	// itself wedged).
	stopAllTaskMasters()

	a.projectGate.Mu.Lock()
	// Persist Codex-generated conversation IDs before releasing the project
	// lock or cleaning up GUI mirrors. The base tmux sessions intentionally
	// survive app shutdown, so this is what makes a later reboot resume the
	// exact conversation.
	if a.projectGate.Locked {
		a.persistActiveProjectCodexResumeIDs("shutdown")
		a.persistActiveProjectCursorResumeIDs("shutdown")
		a.persistActiveProjectAntigravityResumeIDs("shutdown")
		// Mirrors belong to the project lock owner. Remove them before dropping
		// ownership so the guard in cleanupAllGUISessions remains meaningful.
		cleanupCtx, cancel := context.WithTimeout(context.Background(), session.TmuxCommandTimeout)
		a.cleanupAllGUISessions(cleanupCtx)
		cancel()
	}

	// Release the project lock only if WE hold it — a second instance that
	// failed to acquire it must not delete the real owner's lock file.
	if a.projectGate.Locked {
		a.storage.UnlockProject()
		a.projectGate.Locked = false
	}
	a.projectGate.Mu.Unlock()
	if a.activityStats != nil {
		if err := a.activityStats.Close(); err != nil {
			log.Printf("[statistics] failed to flush: %v", err)
		}
	}

}

// stopPreviewPolling cancels and reaps the sidebar polling goroutine. It is
// deliberately separate from shutdown's project teardown so the ordering is
// explicit and testable: the poller reads storage, captures tmux panes, writes
// statistics and emits events, none of which may continue after the active
// project's lock and mirrors are released.
func (a *App) stopPreviewPolling() {
	if a.previewCancel == nil {
		return
	}
	a.previewCancel()
	a.previewWG.Wait()
	a.previewCancel = nil
}

// stopAllTaskMasters stops and reaps every cached MCP child. The values are
// copied out before Stop so no potentially blocking process shutdown runs while
// the global lock is held.
func stopAllTaskMasters() {
	drainTaskMasters(true)
}

// drainTaskMasters cancels in-flight starts and reaps every cached provider.
// Project switches use a temporary gate and reopen it before returning;
// shutdown and an explicit feature disable keep it closed.
func drainTaskMasters(keepStartsBlocked bool) {
	taskMasterMu.Lock()
	taskMasterDrainEpoch++
	epoch := taskMasterDrainEpoch
	wasBlocked := taskMasterStartsBlocked
	// Close the registration gate before looking at in-flight starts. Without
	// this, a caller that observed the old enabled setting could register just
	// after the loop saw an empty map and leave a new npx child behind.
	taskMasterStartsBlocked = true
	taskMasterMu.Unlock()
	for {
		taskMasterMu.RLock()
		starts := make([]*taskMasterStart, 0, len(taskMasterStarts))
		for _, start := range taskMasterStarts {
			starts = append(starts, start)
		}
		taskMasterMu.RUnlock()
		if len(starts) == 0 {
			break
		}
		// The candidate is published before Start enters the external npx
		// handshake. Stop closes its pipes/processDone and makes Start return
		// promptly instead of forcing shutdown to wait out every startup phase.
		for _, start := range starts {
			if start.cancel != nil {
				start.cancel()
			}
			if start.tm != nil {
				_ = start.tm.Stop()
			}
		}
		for _, start := range starts {
			<-start.done
		}
	}
	taskMasterMu.Lock()
	taskMasters := make([]*mcp.TaskMaster, 0, len(taskMasterCache))
	for path, tm := range taskMasterCache {
		taskMasters = append(taskMasters, tm)
		delete(taskMasterCache, path)
	}
	// A project switch may only reopen a gate that it closed itself. If a
	// feature-disable or shutdown drain had already closed it, reopening here
	// would allow a late TaskMaster RPC to launch npx during teardown.
	if !keepStartsBlocked && !wasBlocked && taskMasterDrainEpoch == epoch {
		taskMasterStartsBlocked = false
	}
	taskMasterMu.Unlock()
	for _, tm := range taskMasters {
		_ = tm.Stop()
	}
}

// projectSwitchDrainTaskMasters is a seam for verifying the project-switch
// lock ordering. It must run before projectGate.Mu is taken for writing so it can
// cancel provider calls that still own a project read lock.
var projectSwitchDrainTaskMasters = func() {
	drainTaskMasters(false)
}

var cleanupTmuxList = func(ctx context.Context) ([]byte, error) {
	commandCtx, cancel := context.WithTimeout(ctx, session.TmuxCommandTimeout)
	defer cancel()
	return session.TmuxCommandContext(commandCtx, "list-sessions", "-F", "#{session_name}").Output()
}

var cleanupTmuxKill = func(ctx context.Context, name string) error {
	commandCtx, cancel := context.WithTimeout(ctx, session.TmuxCommandTimeout)
	defer cancel()
	return session.TmuxCommandContext(commandCtx, "kill-session", "-t", name).Run()
}

var resizeTerminalTmux = func(ctx context.Context, target, sessionName string) {
	workCtx, cancel := context.WithTimeout(ctx, session.TmuxCommandTimeout)
	defer cancel()
	_ = session.TmuxCommandContext(workCtx, "resize-window", "-t", target, "-A").Run()
	_ = session.RefreshSessionClientsContext(workCtx, sessionName)
}

func runBoundedTmuxCommand(ctx context.Context, args ...string) error {
	commandCtx, cancel := context.WithTimeout(ctx, session.TmuxCommandTimeout)
	defer cancel()
	return session.TmuxCommandContext(commandCtx, args...).Run()
}

func (a *App) lifecycleContext() context.Context {
	if a.ctx != nil {
		return a.ctx
	}
	return context.Background()
}

func (a *App) startOrphanCleanup(parent context.Context) {
	a.orphanCleanupMu.Lock()
	defer a.orphanCleanupMu.Unlock()
	if a.orphanCleanupStop != nil {
		return
	}
	ctx, cancel := context.WithCancel(parent)
	a.orphanCleanupStop = cancel
	a.orphanCleanupWG.Add(1)
	go func() {
		defer a.orphanCleanupWG.Done()
		a.cleanupOrphanedGUISessions(ctx)
	}()
}

func (a *App) stopOrphanCleanup() {
	a.orphanCleanupMu.Lock()
	defer a.orphanCleanupMu.Unlock()
	if a.orphanCleanupStop == nil {
		return
	}
	a.orphanCleanupStop()
	a.orphanCleanupWG.Wait()
	a.orphanCleanupStop = nil
}

// cleanupOrphanedGUISessions removes GUI linked tmux sessions that belong to
// sessions that are no longer running (e.g. from a previous app crash).
func (a *App) cleanupOrphanedGUISessions(ctx context.Context) {
	// Startup launches this sweep in a goroutine. Pin the active project for
	// the whole scan so a simultaneous project switch cannot turn an ownership
	// check for project A into a tmux cleanup based on project B's sessions.
	a.projectGate.Mu.RLock()
	defer a.projectGate.Mu.RUnlock()
	// Only the project owner may sweep mirrors. A second instance's "running"
	// set is built from ITS view of storage and would classify the owner's
	// live mirrors as orphaned, killing them and dropping the owner's
	// terminals. Non-owners created no mirrors, so there is nothing to reap.
	if !a.projectGate.Locked {
		return
	}

	out, err := cleanupTmuxList(ctx)
	if err != nil || len(out) == 0 {
		return
	}

	// Build two sets from THIS project's storage: every session we own
	// (mine) and which of those are running. A mirror is reaped only when its
	// base session is ours AND not running — a mirror whose base belongs to
	// another PROJECT (loaded from a different sessions.json) is invisible
	// here and must be left alone, or closing one project would kill another
	// project's live terminals.
	instances, _, _, _ := a.storage.LoadAllWithSettings()
	mine := make(map[string]bool)
	running := make(map[string]bool)
	for _, inst := range instances {
		mine[inst.ID] = true
		if inst.Status == session.StatusRunning {
			running[inst.ID] = true
		}
	}

	// Only the desktop's own mirrors: another front end's (attach.IDEInfix)
	// are its to reap, even when their base session is ours.
	for _, mirror := range attach.Mirrors(string(out), attach.DesktopInfix) {
		if mine[mirror.Base] && !running[mirror.Base] {
			_ = cleanupTmuxKill(ctx, mirror.Name)
		}
	}
}

// cleanupAllGUISessions removes THIS project's GUI linked tmux sessions on
// app shutdown.
func (a *App) cleanupAllGUISessions(ctx context.Context) {
	// Only the project owner sweeps, and only its OWN mirrors. Two guards:
	//  1. a non-owner created no mirrors (attaches refused) — nothing to do;
	//  2. even as owner, kill only mirrors whose base session is in THIS
	//     project's storage, so closing one project's window can't kill a
	//     different project's live terminals (the _gui_ namespace is shared
	//     across all projects on the machine).
	if !a.projectGate.Locked {
		return
	}

	out, err := cleanupTmuxList(ctx)
	if err != nil || len(out) == 0 {
		return
	}

	instances, _, _, _ := a.storage.LoadAllWithSettings()
	mine := make(map[string]bool)
	for _, inst := range instances {
		mine[inst.ID] = true
	}

	for _, mirror := range attach.Mirrors(string(out), attach.DesktopInfix) {
		if mine[mirror.Base] {
			_ = cleanupTmuxKill(ctx, mirror.Name)
		}
	}
}

// ============================================================================
// Project Management
// ============================================================================

// ProjectInfo represents project data for frontend. A defined type rather
// than an alias, so the bindings keep calling it main.ProjectInfo (see
// core/view).
type ProjectInfo view.ProjectInfo

// GetProjects returns all projects
func (a *App) GetProjects() ([]ProjectInfo, error) {
	projectsData, err := a.storage.LoadProjects()
	if err != nil {
		return nil, err
	}

	result := make([]ProjectInfo, len(projectsData.Projects))
	for i, p := range projectsData.Projects {
		locked, _ := a.storage.IsProjectLocked(p.ID)
		result[i] = ProjectInfo{
			ID:       p.ID,
			Name:     p.Name,
			IsLocked: locked,
		}
	}
	return result, nil
}

// SelectProject switches to a project, moving the single-instance lock with
// it: release the old project's lock and claim the new one. If the target is
// already open elsewhere, the switch still happens (so the user can view it)
// but this instance stays unlocked and terminal attaches remain disabled.
func (a *App) SelectProject(id string) error {
	a.projectGate.TransitionMu.Lock()
	defer a.projectGate.TransitionMu.Unlock()
	if err := a.beginProjectSwitch(); err != nil {
		return err
	}
	defer a.endProjectSwitch()

	oldID := a.storage.GetActiveProjectID()
	if id == oldID {
		return nil
	}
	// Provider RPCs intentionally retain a project read lock for their whole
	// external side effect. Cancel and reap them before waiting for the writer
	// lock; doing this after Lock would make project switching wait for the very
	// RPCs it is meant to interrupt. The switch-intent gate above prevents a new
	// provider call from entering after this drain.
	projectSwitchDrainTaskMasters()

	a.projectGate.Mu.Lock()
	defer a.projectGate.Mu.Unlock()
	// Serving follows owning: off in a project another window owns, and as this
	// project's setting says in one this window does. Deferred after the lock, so it
	// runs while that is still held, on every way out.
	defer a.reconcileMobileWithProject()
	// Once the active project changes, its running sessions are no longer part
	// of sidebar polling. Capture their Codex IDs while we still own that
	// project's lock and before switching storage to the new project.
	if a.projectGate.Locked {
		a.persistActiveProjectCodexResumeIDs("project switch")
		a.persistActiveProjectCursorResumeIDs("project switch")
		a.persistActiveProjectAntigravityResumeIDs("project switch")
	}
	legacyDrainCtx, cancelLegacyDrain := context.WithTimeout(a.lifecycleContext(), 10*time.Second)
	legacyDrainErr := a.closeAllLegacyPTYs(legacyDrainCtx)
	cancelLegacyDrain()
	if legacyDrainErr != nil {
		return fmt.Errorf("cannot close legacy terminals for the current project: %w", legacyDrainErr)
	}
	// Terminal connections are owned by the same per-project lock as their
	// mirror sessions. Drain them before LockProjectForUse releases that lock;
	// otherwise another application instance can claim the old project while
	// this process still has a live PTY attached to it. The frontend normally
	// detaches first, but backend ownership must not depend on event timing.
	if a.termServer != nil && a.projectGate.Locked {
		drainCtx, cancel := context.WithTimeout(a.lifecycleContext(), 2*session.TmuxCommandTimeout+2*time.Second)
		drainErr := a.termServer.CloseConnections(drainCtx)
		cancel()
		if drainErr != nil {
			return fmt.Errorf("cannot close terminals for the current project: %w", drainErr)
		}
	}
	clearProjectScopedCaches()
	// Close the attach/mutation gate before changing the Storage's active
	// project. Otherwise a connection can observe the old true value but load a
	// session from the newly selected, possibly foreign-owned project.
	a.projectGate.Locked = false
	a.projectGate.OtherInstancePID = 0
	lockErr := a.storage.LockProjectForUse(id)
	var locked *session.ErrProjectLocked
	if lockErr != nil && !errors.As(lockErr, &locked) {
		_ = a.storage.SetActiveProject(oldID)
		if oldLockErr := a.storage.LockProjectForUse(oldID); oldLockErr == nil {
			a.projectGate.Locked = true
		}
		return lockErr
	}
	if err := a.storage.SetActiveProject(id); err != nil {
		a.storage.UnlockProject()
		_ = a.storage.SetActiveProject(oldID)
		if oldLockErr := a.storage.LockProjectForUse(oldID); oldLockErr == nil {
			a.projectGate.Locked = true
		}
		return err
	}
	if lockErr == nil {
		a.projectGate.Locked = true
	} else {
		a.projectGate.OtherInstancePID = locked.PID
		log.Printf("[lock] switched to project %q which is open in pid %d — terminal attaches disabled", id, locked.PID)
	}
	// Opaque history entry IDs and portable-import snapshots are scoped to the
	// project in which they were issued. Invalidate history after the switch;
	// otherwise GlobalSearch/GetHistoryPreview can expose the previous
	// project's indexed prompts until the frontend happens to initialize again.
	a.historyMu.Lock()
	a.historyIndex = nil
	a.historyMu.Unlock()
	a.applyActiveProjectRuntimeSettings()
	return nil
}

// applyActiveProjectRuntimeSettings synchronizes process/server-wide state to
// the settings snapshot selected in Storage. A project switch changes the
// persistence target without going through SaveSettings, so leaving this work
// only on startup/save made shell and mouse bindings bleed across projects and
// left Task Master's global start gate closed after disabled A -> enabled B.
func (a *App) applyActiveProjectRuntimeSettings() {
	ctx := a.lifecycleContext()
	_, _, settings, err := a.storage.LoadAllWithSettingsContext(ctx)
	if err != nil {
		log.Printf("[settings] cannot load active project runtime settings: %v", err)
		settings = &session.Settings{}
	}
	if settings == nil {
		settings = &session.Settings{}
	}
	applyRuntimeTerminalShell(settings.TerminalShell)
	// Per project, like the shell: it decides how the next Codex is started.
	session.SetCodexUseDaemon(settings.CodexUseDaemon)
	// Mouse bindings live in tmux's process-global key tables. A read-only
	// viewer shares that server with the process that owns this project, but is
	// forbidden from attaching terminals; applying the viewed project's value
	// here would nevertheless rewrite the real owner's live terminal behavior.
	// Only the project lock owner may mutate that shared runtime state.
	if a.projectGate.Locked {
		applyCtx, cancel := context.WithTimeout(ctx, session.TmuxCommandTimeout)
		applyRuntimeMouseCopy(applyCtx, settings.TerminalCopyMode == "select")
		cancel()
	}

	taskMasterMu.Lock()
	taskMasterStartsBlocked = !settings.TaskMasterEnabled
	taskMasterMu.Unlock()
}

func clearProjectScopedCaches() {
	taskManagerMu.Lock()
	taskManagerCache = make(map[string]*session.TaskManager)
	taskManagerMu.Unlock()

	fileIndexMu.Lock()
	fileIndexCache = make(map[fileIndexKey]*fileIndexCacheEntry)
	fileIndexMu.Unlock()

	gitBranchMu.Lock()
	gitBranchCache = make(map[string]gitBranchCacheEntry)
	gitBranchMu.Unlock()

	gitBranchListMu.Lock()
	gitBranchListCache = make(map[string]gitBranchListCacheEntry)
	gitBranchListMu.Unlock()

	tabWorkingDirMu.Lock()
	tabWorkingDirCache = make(map[string]tabWorkingDirCacheEntry)
	tabWorkingDirMu.Unlock()
}

// persistActiveProjectAntigravityResumeIDs records the conversation each live
// Antigravity pane has open. Its id is assigned by the agent and never appears
// on the command line, so the only place it exists is the presence lock the
// running process holds.
func (a *App) persistActiveProjectAntigravityResumeIDs(reason string) {
	projectID, instances, _, err := a.storage.LoadAllWithProjectSnapshot()
	if err != nil {
		log.Printf("[%s] failed to load sessions for Antigravity resume capture: %v", reason, err)
		return
	}
	for _, instance := range instances {
		if !instance.NeedsAntigravityResumeCapture() {
			continue
		}
		if _, err := a.storage.CaptureAntigravityResumeIDsForProject(projectID, instance.ID); err != nil {
			log.Printf("[%s] failed to persist Antigravity conversation IDs for session=%s: %v", reason, instance.ID, err)
		}
	}
}

// persistActiveProjectCursorResumeIDs records the chat each live Cursor pane
// has open, so that resuming a tab returns to the conversation that was on
// screen rather than to whatever Cursor last touched.
func (a *App) persistActiveProjectCursorResumeIDs(reason string) {
	projectID, instances, _, err := a.storage.LoadAllWithProjectSnapshot()
	if err != nil {
		log.Printf("[%s] failed to load sessions for Cursor resume capture: %v", reason, err)
		return
	}
	for _, instance := range instances {
		if !instance.NeedsCursorResumeCapture() {
			continue
		}
		if _, err := a.storage.CaptureCursorResumeIDsForProject(projectID, instance.ID); err != nil {
			log.Printf("[%s] failed to persist Cursor chat IDs for session=%s: %v", reason, instance.ID, err)
		}
	}
}

func (a *App) persistActiveProjectCodexResumeIDs(reason string) {
	projectID, instances, _, err := a.storage.LoadAllWithProjectSnapshot()
	if err != nil {
		log.Printf("[%s] failed to load sessions for Codex resume capture: %v", reason, err)
		return
	}
	for _, instance := range instances {
		if !instance.NeedsCodexResumeCapture() {
			continue
		}
		if _, err := a.storage.CaptureCodexResumeIDsForProject(projectID, instance.ID); err != nil {
			log.Printf("[%s] failed to persist Codex resume IDs for session=%s: %v", reason, instance.ID, err)
		}
	}
}

// LockStatusInfo tells the frontend whether this instance owns the active
// project (and if not, which PID does) so it can warn the user.
type LockStatusInfo struct {
	Locked           bool `json:"locked"`
	OtherInstancePID int  `json:"otherInstancePid"`
}

// GetLockStatus reports whether this instance owns the active project's lock.
func (a *App) GetLockStatus() LockStatusInfo {
	a.projectGate.Mu.RLock()
	defer a.projectGate.Mu.RUnlock()
	return LockStatusInfo{Locked: a.projectGate.Locked, OtherInstancePID: a.projectGate.OtherInstancePID}
}

// The project gate's entry points. Kept as App methods because every
// operation calls them, and because they hand the gate this app's storage.

func (a *App) beginProjectMutation() (func(), error) {
	return a.projectGate.BeginMutation()
}

func (a *App) beginProjectSwitch() error { return a.projectGate.BeginSwitch() }

func (a *App) endProjectSwitch() { a.projectGate.EndSwitch() }

func (a *App) beginProjectShutdown() { a.projectGate.BeginShutdown() }

func (a *App) endProjectShutdown() { a.projectGate.EndShutdown() }

func (a *App) beginExpectedProjectMutation(expectedProjectID string) (func(), error) {
	return a.projectGate.BeginExpectedMutation(expectedProjectID, a.activeProject)
}

// actionDeps is what core/actions changes sessions through: this app's storage
// and gate, and its own record of deliberate stops.
func (a *App) actionDeps() actions.Deps {
	return actions.Deps{
		Storage:        a.storage,
		Begin:          a.beginExpectedProjectMutation,
		SessionStopped: a.forgetStoppedSession,
	}
}

func (a *App) beginTerminalAttach(expectedProjectID string) (func(), bool) {
	return a.projectGate.BeginTerminalAttach(expectedProjectID, a.activeProject)
}

func (a *App) beginProjectReadWithSideEffects() (func(), error) {
	return a.projectGate.BeginReadWithSideEffects()
}

func (a *App) beginExpectedProjectReadWithSideEffects(expectedProjectID string) (func(), error) {
	return a.projectGate.BeginExpectedReadWithSideEffects(expectedProjectID, a.activeProject)
}

// activeProject is the gate's view of storage. Read at call time, under the
// gate's lock: storage is only set once startup has run.
func (a *App) activeProject() (string, bool) {
	if a.storage == nil {
		return "", false
	}
	return a.storage.GetActiveProjectID(), true
}

func (a *App) startTmuxMaintenance(parent context.Context) {
	a.tmuxWorkMu.Lock()
	defer a.tmuxWorkMu.Unlock()
	if a.tmuxWorkStop != nil {
		return
	}
	a.tmuxWorkCtx, a.tmuxWorkStop = context.WithCancel(parent)
}

// queueTmuxMaintenance registers an asynchronous tmux operation with the app
// lifecycle. Registration and shutdown share tmuxWorkMu, so Wait can never
// race a late WaitGroup.Add. The operation must observe ctx for every external
// command it launches.
func (a *App) queueTmuxMaintenance(work func(context.Context)) bool {
	a.tmuxWorkMu.Lock()
	defer a.tmuxWorkMu.Unlock()
	if a.tmuxWorkCtx == nil || a.tmuxWorkStop == nil {
		return false
	}
	ctx := a.tmuxWorkCtx
	a.tmuxWorkWG.Add(1)
	go func() {
		defer a.tmuxWorkWG.Done()
		work(ctx)
	}()
	return true
}

func (a *App) stopTmuxMaintenance() {
	a.tmuxWorkMu.Lock()
	defer a.tmuxWorkMu.Unlock()
	if a.tmuxWorkStop == nil {
		return
	}
	a.tmuxWorkStop()
	a.tmuxWorkWG.Wait()
	a.tmuxWorkCtx = nil
	a.tmuxWorkStop = nil
}

// CreateProject creates a new project
func (a *App) CreateProject(name string) (*ProjectInfo, error) {
	project, err := a.storage.AddProject(name)
	if err != nil {
		return nil, err
	}
	return &ProjectInfo{
		ID:       project.ID,
		Name:     project.Name,
		IsLocked: false,
	}, nil
}

// DeleteProject deletes a project
func (a *App) DeleteProject(id string) error {
	done, err := a.beginProjectMutation()
	if err != nil {
		return err
	}
	defer done()
	return a.storage.RemoveProject(id)
}

// GetActiveProjectID returns current project ID
func (a *App) GetActiveProjectID() string {
	return a.storage.GetActiveProjectID()
}

// BrowseDirectory opens a native directory picker dialog
func (a *App) BrowseDirectory(defaultPath string) (string, error) {
	options := runtime.OpenDialogOptions{
		Title:            "Select Project Directory",
		DefaultDirectory: defaultPath,
	}
	return runtime.OpenDirectoryDialog(a.ctx, options)
}

// GetProjectSessions returns sessions from a specific project (for import dialog)
func (a *App) GetProjectSessions(projectID string) ([]SessionInfo, error) {
	// Use atomic project-switching load to avoid race conditions
	instances, _, err := a.storage.LoadAllForProject(projectID)
	if err != nil {
		return nil, err
	}

	// Convert to SessionInfo
	result := make([]SessionInfo, len(instances))
	for i, inst := range instances {
		result[i] = SessionInfo{
			ID:       inst.ID,
			Name:     inst.Name,
			Path:     inst.Path,
			Status:   string(inst.Status),
			Agent:    string(inst.Agent),
			Color:    inst.Color,
			BgColor:  inst.BgColor,
			GroupID:  inst.GroupID,
			Notes:    inst.Notes,
			Favorite: inst.Favorite,
		}
	}

	return result, nil
}

// ImportSessions imports selected sessions from another project
func (a *App) ImportSessions(sourceProjectID string, sessionIDs []string, expectedProjectID string) (int, error) {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return 0, err
	}
	defer done()
	// Load source project data atomically
	sourceInstances, sourceGroups, err := a.storage.LoadAllForProject(sourceProjectID)
	if err != nil {
		return 0, err
	}

	// Filter to only selected sessions
	selectedInstances := make([]*session.Instance, 0)
	for _, inst := range sourceInstances {
		for _, id := range sessionIDs {
			if inst.ID == id {
				selectedInstances = append(selectedInstances, inst)
				break
			}
		}
	}

	if len(selectedInstances) == 0 {
		return 0, fmt.Errorf("none of the selected sessions were found")
	}
	// Portable conversion intentionally strips source IDs, running state and
	// tmux metadata, while resolving group IDs to names for target-side remap.
	bundle := session.ToPortable(selectedInstances, sourceGroups, Version)
	return a.storage.ImportPortableSessions(bundle.Sessions, bundle.Groups)
}

// ============================================================================
// Session Management
// ============================================================================

// SessionInfo represents session data for frontend. A defined type rather
// than an alias, so the bindings keep calling it main.SessionInfo (see
// core/view).
type SessionInfo view.SessionInfo

// GetSessions returns all sessions
func (a *App) GetSessions() ([]SessionInfo, error) {
	instances, _, err := a.storage.LoadAll()
	if err != nil {
		return nil, err
	}

	// No per-session status probe here.
	//
	// LoadAll has already refreshed status, concurrently and with a worker
	// cap. Repeating it serially cost a round trip per session — three, with
	// the liveness checks inside instanceToSessionInfo — so a handful of
	// sessions on a slow server turned an ordinary list refresh into a wait of
	// tens of seconds, every time the list reloaded.
	result := make([]SessionInfo, len(instances))
	for i, inst := range instances {
		result[i] = a.instanceToSessionInfo(inst)
	}
	return result, nil
}

// GetProjectGitSummaries returns an isolated Git snapshot for every session in
// the requested project. Using an explicit project ID avoids cross-project
// snapshots when the user switches projects while a refresh is in flight.
func (a *App) GetProjectGitSummaries(projectID string) ([]ProjectGitSummary, error) {
	instances, _, err := a.storage.LoadAllForProject(projectID)
	if err != nil {
		return nil, err
	}
	return collectProjectGitSummaries(a.ctx, instances), nil
}

// instanceToSessionInfo describes a session for the frontend, naming its
// servers from this app's storage.
func (a *App) instanceToSessionInfo(inst *session.Instance) SessionInfo {
	return SessionInfo(view.InstanceToSessionInfo(inst, view.ServerNamerFunc(a.serverDisplayName)))
}

// CreateSession creates a new session
func (a *App) CreateSession(name, path string, agent string, autoYes bool, extraArgs, expectedProjectID string) (*SessionInfo, error) {
	return a.CreateSessionOnServer(name, path, agent, autoYes, extraArgs, expectedProjectID, "")
}

// CreateSessionOnServer creates a session that runs on a remote machine.
//
// serverID empty means this computer, which is what CreateSession passes — the
// two are one function so that everything after the checks is shared, and a
// change to session creation cannot apply to only one of them.
func (a *App) CreateSessionOnServer(name, path string, agent string, autoYes bool,
	extraArgs, expectedProjectID, serverID string) (*SessionInfo, error) {
	return a.CreateSessionWithWorktree(name, path, agent, autoYes,
		extraArgs, expectedProjectID, serverID, false)
}

// CreateSessionWithWorktree creates a session that works in a git worktree of
// its own.
//
// worktree false is every previous caller: the session works directly in the
// directory it was given. With it, a second checkout of the repository is made
// on its own branch, and the session works there instead — so two agents can
// be given the same project without editing the same files.
func (a *App) CreateSessionWithWorktree(name, path string, agent string, autoYes bool,
	extraArgs, expectedProjectID, serverID string, worktree bool) (*SessionInfo, error) {
	inst, err := actions.CreateSession(a.actionDeps(), actions.NewSession{
		Name:      name,
		Path:      path,
		Agent:     session.AgentType(agent),
		AutoYes:   autoYes,
		ExtraArgs: extraArgs,
		ServerID:  serverID,
		Worktree:  worktree,
	}, expectedProjectID)
	if err != nil {
		return nil, err
	}
	info := a.instanceToSessionInfo(inst)
	return &info, nil
}

// StartSession starts a session
func (a *App) StartSession(id, expectedProjectID string) error {
	return actions.StartSession(a.actionDeps(), id, expectedProjectID)
}

// StartSessionWithResume starts a session with resume.
// If the supplied resume ID no longer exists on disk (Claude/Codex deleted
// the conversation file, moved machine, etc.), we drop it and start fresh
// instead of letting the CLI boot into a "No conversation found" error.
func (a *App) StartSessionWithResume(id, resumeID, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	inst, err := a.storage.GetInstance(id)
	if err != nil {
		return err
	}
	resumeID, clearSaved := resolveResumeID(inst.Agent, resumeID, inst.ResumeSessionID, session.ResumeIDExists)
	if clearSaved {
		// StartWithResume falls back to the instance's stored ID when its
		// argument is empty. Clear it as well or a rejected/missing ID still
		// reaches the agent through that fallback.
		inst.ResumeSessionID = ""
		log.Printf("[StartSessionWithResume] id=%s agent=%s saved conversation unavailable; starting fresh", id, inst.Agent)
	} else {
		log.Printf("[StartSessionWithResume] id=%s agent=%s resume=%t", id, inst.Agent, resumeID != "")
	}

	if err := inst.StartWithResume(resumeID); err != nil {
		return err
	}
	// StartWithResume may generate a new conversation ID when resumeID is
	// empty. Do not overwrite that generated identity with the empty request.
	return persistOrRollbackExternalMutation(
		func() error { return a.storage.UpdateInstance(inst) },
		func() error { return inst.Stop() },
	)
}

func resolveResumeID(agent session.AgentType, requested, stored string, exists func(session.AgentType, string) bool) (string, bool) {
	candidate := requested
	if candidate == "" {
		candidate = stored
	}
	if candidate == "" {
		return "", false
	}
	if !session.IsSafeResumeID(candidate) || !exists(agent, candidate) {
		return "", true
	}
	return candidate, false
}

// StopSession stops a session
func (a *App) StopSession(id, expectedProjectID string) error {
	return actions.StopSession(a.actionDeps(), id, expectedProjectID)
}

// RestartTab restarts a stopped tab (dead pane) in a session
func (a *App) RestartTab(id string, windowIdx int, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	inst, err := a.storage.GetInstance(id)
	if err != nil {
		return err
	}
	if err := inst.RestartWindow(windowIdx); err != nil {
		return err
	}
	return persistOrRollbackExternalMutation(
		func() error { return a.storage.UpdateInstance(inst) },
		func() error { return inst.RestopWindow(windowIdx) },
	)
}

// StartTabOnly starts a fully stopped session with just one of its tabs running.
//
// RestartTab cannot serve this: respawning a pane needs a multiplexer session
// to respawn it into, and a stopped session has none — the "only this tab"
// offer failed with "instance not running" every time it was taken. The
// session is started in full instead, and everything the user did not pick,
// the session's own agent included, is left parked.
func (a *App) StartTabOnly(id string, windowIdx int, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	inst, err := a.storage.GetInstance(id)
	if err != nil {
		return err
	}

	log.Printf("[StartTabOnly] id=%s window=%d starting the session with only this tab", id, windowIdx)
	if err := inst.StartOnlyWindow(windowIdx); err != nil {
		return err
	}
	return persistOrRollbackExternalMutation(
		func() error { return a.storage.UpdateInstance(inst) },
		func() error { return inst.Stop() },
	)
}

// RestartTabWithResume restarts a stopped tab with a specific resume session ID
func (a *App) RestartTabWithResume(id string, windowIdx int, resumeId, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	inst, err := a.storage.GetInstance(id)
	if err != nil {
		return err
	}

	// Validate the resume ID exists for whichever agent owns this tab.
	if resumeId != "" {
		tabAgent := inst.Agent
		mainWindowIdx := inst.GetMainWindowIndex()
		if windowIdx != mainWindowIdx {
			for _, fw := range inst.FollowedWindows {
				if fw.Index == windowIdx {
					tabAgent = fw.Agent
					break
				}
			}
		}
		if !session.ResumeIDExists(tabAgent, resumeId) {
			log.Printf("[RestartTabWithResume] saved conversation unavailable for agent=%s — starting fresh", tabAgent)
			resumeId = ""
			// Also clear any persisted ID for this tab so future starts don't try again.
			if windowIdx == mainWindowIdx {
				inst.ResumeSessionID = ""
			} else {
				for i := range inst.FollowedWindows {
					if inst.FollowedWindows[i].Index == windowIdx {
						inst.FollowedWindows[i].ResumeSessionID = ""
						break
					}
				}
			}
		}
	}

	if err := inst.RestartWindowWithResume(windowIdx, resumeId); err != nil {
		return err
	}
	return persistOrRollbackExternalMutation(
		func() error { return a.storage.UpdateInstance(inst) },
		func() error { return inst.RestopWindow(windowIdx) },
	)
}

// StopTab stops a specific tab (tmux window) in a session
func (a *App) StopTab(id string, windowIdx int, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	inst, err := a.storage.GetInstance(id)
	if err != nil {
		return err
	}
	// Which tab this is, asked before the stop: stopping the main window
	// parks it, and the question is about the tab, not the pane.
	tabID := ""
	if tab := inst.GetFollowedWindow(windowIdx); tab != nil {
		tabID = tab.ID
	}
	if err := inst.StopWindow(windowIdx); err != nil {
		return err
	}
	a.forgetStoppedTab(expectedProjectID, id, tabID)
	return a.storage.UpdateInstance(inst)
}

// DeleteTab deletes a tab (followed window) from a session
func (a *App) DeleteTab(id string, windowIdx int, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	return a.storage.TrashTab(id, windowIdx)
}

// DeleteSession deletes a session
// UnfinishedTasksForSession returns the session's tasks that are not done.
//
// The frontend asks before closing or deleting a session, so work assigned to
// it is not thrown away silently. Only tasks explicitly tied to this session
// count — a project-wide task is not this session's business, and warning about
// it every time would train the warning away.
//
// A missing task store is not an error: most sessions never get tasks, and
// failing here would block deletion for all of them.
func (a *App) UnfinishedTasksForSession(sessionID string) ([]TaskInfo, error) {
	tm, err := a.getTaskManager(sessionID)
	if err != nil {
		return []TaskInfo{}, nil
	}

	pending := tm.UnfinishedForSession(sessionID)
	result := make([]TaskInfo, len(pending))
	for i, t := range pending {
		result[i] = convertTask(t)
	}
	return result, nil
}

func (a *App) DeleteSession(id, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	return a.storage.TrashInstance(id)
}

type TrashItemInfo struct {
	ID                string `json:"id"`
	Kind              string `json:"kind"`
	Name              string `json:"name"`
	ParentSessionID   string `json:"parentSessionId"`
	ParentSessionName string `json:"parentSessionName"`
	DeletedAt         string `json:"deletedAt"`
}

type BackupInfo struct {
	ID        string `json:"id"`
	CreatedAt string `json:"createdAt"`
	Size      int64  `json:"size"`
}

func (a *App) GetTrashItems() ([]TrashItemInfo, error) {
	a.projectGate.Mu.RLock()
	defer a.projectGate.Mu.RUnlock()
	items, err := a.storage.ListTrash()
	if err != nil {
		return nil, err
	}
	result := make([]TrashItemInfo, 0, len(items))
	for _, item := range items {
		result = append(result, TrashItemInfo{
			ID:                item.ID,
			Kind:              item.Kind,
			Name:              item.SessionName,
			ParentSessionID:   item.ParentSessionID,
			ParentSessionName: item.ParentSessionName,
			DeletedAt:         item.DeletedAt.Format(time.RFC3339),
		})
	}
	return result, nil
}

func (a *App) RestoreTrashItem(id, expectedProjectID string) (*session.RestoreResult, error) {
	// A tab on a server needs its route before it can be rebuilt there, and
	// nothing else provides one: routing covers the tabs a session HAS, so a
	// session whose only tab on that server was in the trash had none after
	// an app restart, and the restore failed as if the server were down.
	// Connected before the lock, like creating a tab: a dial can take the
	// dial timeout plus the helper install.
	parentID, serverID := a.trashedTabRoute(id)
	var tabConnection *serverConnection
	if serverID != "" {
		connection, err := a.connectionFor(serverID)
		if err != nil {
			return nil, err
		}
		tabConnection = connection
	}

	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return nil, err
	}
	defer done()
	if tabConnection != nil {
		session.SetTabExecutor(parentID, serverID, tabConnection.executor)
	}
	return a.storage.RestoreTrashItem(id)
}

// trashedTabRoute names the session and server of a trashed tab that runs on a
// server other than its session's, or empty strings for anything else.
func (a *App) trashedTabRoute(id string) (parentID, serverID string) {
	entries, err := a.storage.ListTrash()
	if err != nil {
		return "", ""
	}
	for _, entry := range entries {
		if entry.ID != id || entry.Kind != "tab" || entry.Tab == nil || entry.Tab.ServerID == "" {
			continue
		}
		parent, err := a.storage.GetInstance(entry.ParentSessionID)
		if err != nil || parent.ServerID == entry.Tab.ServerID {
			return "", ""
		}
		return parent.ID, entry.Tab.ServerID
	}
	return "", ""
}

// RepositoryRootOf reports the top of the git working tree containing path, or
// an empty string when it is not in a repository.
//
// The new-session dialog asks before offering a worktree: a directory outside
// a repository has nothing to make one from, and an option that cannot work
// should not be shown.
func (a *App) RepositoryRootOf(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", nil
	}
	// A bare instance: this asks about a directory, not about a session, and
	// there is no session yet when the dialog is open.
	// ~ is read as SetUpRepository reads it: a check that missed the
	// repository behind ~/proj would offer to make one in it.
	probe := &session.Instance{}
	return probe.RepoRootOf(expandHomeDir(strings.TrimSpace(path))), nil
}

// PlannedWorktree is where a session's worktree would go, shown before it is
// created so the choice is not blind.
type PlannedWorktree struct {
	// Dir is empty when the path is not in a repository, which is the signal
	// that a worktree cannot be made here.
	Dir    string `json:"dir"`
	Branch string `json:"branch"`
}

// PlanWorktreeFor reports the directory and branch a session of this name
// would get, without creating anything.
//
// The dialog shows it while the checkbox is ticked: the name is transformed on
// the way — accents folded, punctuation collapsed — and a user who cannot see
// the result has no way to know what they will end up with.
func (a *App) PlanWorktreeFor(path, sessionName string) (*PlannedWorktree, error) {
	probe := &session.Instance{}
	repoRoot := probe.RepoRootOf(path)
	if repoRoot == "" {
		return &PlannedWorktree{}, nil
	}
	plan := session.PlanWorktree(repoRoot, sessionName)
	return &PlannedWorktree{Dir: plan.Dir, Branch: plan.Branch}, nil
}

// RepositoryRootOn is RepositoryRootOf on the machine a tab would run on.
//
// A tab can be placed on a server, where the repository is that server's. This
// computer's answer would be about a different filesystem entirely.
func (a *App) RepositoryRootOn(sessionID, serverID, path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", nil
	}
	if serverID == "" {
		return a.RepositoryRootOf(path)
	}
	if _, err := a.connectionFor(serverID); err != nil {
		return "", err
	}

	inst, err := a.storage.GetInstance(sessionID)
	if err != nil {
		return "", err
	}
	return inst.RepoRootOn(serverID, path), nil
}

// PlanWorktreeOn reports where a tab's worktree would go, without creating it.
func (a *App) PlanWorktreeOn(sessionID, serverID, path, tabName, branch string) (*PlannedWorktree, error) {
	root, err := a.RepositoryRootOn(sessionID, serverID, path)
	if err != nil || root == "" {
		return &PlannedWorktree{}, err
	}
	plan := session.PlanWorktreeNamed(root, tabName, branch)
	return &PlannedWorktree{Dir: plan.Dir, Branch: plan.Branch}, nil
}

// WorktreeInfo describes a session's worktree and what removing it would cost.
type WorktreeInfo struct {
	// Dir is empty for a session that has no worktree of its own.
	Dir    string `json:"dir"`
	Branch string `json:"branch"`
	// ChangedFiles and UnmergedCommits are what would be lost. Both zero
	// means the worktree holds nothing the repository does not already have.
	ChangedFiles    int  `json:"changedFiles"`
	UnmergedCommits int  `json:"unmergedCommits"`
	HasWork         bool `json:"hasWork"`
}

// TrashedWorktree reports the worktree held by a trashed item — a session or a
// tab — and what removing it would cost.
//
// Read from the trash entry rather than from the live session: the tab is no
// longer in it, and the entry keeps its whole record. One call serves both
// kinds, because the confirmation asks the same question of each.
func (a *App) TrashedWorktree(trashID string) (*WorktreeInfo, error) {
	entry, err := a.storage.FindTrashEntry(trashID)
	if err != nil {
		return nil, err
	}

	dir, branch, serverID, baseSHA := "", "", "", ""
	switch {
	case entry.Session != nil:
		dir, branch = entry.Session.WorktreeDir, entry.Session.WorktreeBranch
		serverID, baseSHA = entry.Session.ServerID, entry.Session.BaseCommitSHA
	case entry.Tab != nil:
		dir, branch = entry.Tab.WorktreeDir, entry.Tab.WorktreeBranch
		serverID = entry.Tab.ServerID
		// A tab has no base commit of its own; its worktree branched from
		// wherever the session was, which is what the session recorded.
		if parent, err := a.storage.GetInstance(entry.ParentSessionID); err == nil {
			baseSHA = parent.BaseCommitSHA
			if serverID == "" {
				serverID = parent.ServerID
			}
		}
	}
	if dir == "" {
		return &WorktreeInfo{}, nil
	}

	// A bare instance carries the id the executor routes by, so a worktree on
	// a server is read there.
	probe := &session.Instance{ID: entry.ParentSessionID}
	if entry.Session != nil {
		probe.ID = entry.Session.ID
		probe.ServerID = entry.Session.ServerID
	}
	state := probe.InspectWorktreeOn(serverID, dir, baseSHA)
	return &WorktreeInfo{
		Dir:             dir,
		Branch:          branch,
		ChangedFiles:    state.ChangedFiles,
		UnmergedCommits: state.UnmergedCommits,
		HasWork:         state.HasWork(),
	}, nil
}

// DiscardTrashedWorktree removes the worktree held by a trashed item.
//
// Called when the item is deleted for good, not when it goes to the trash: a
// trashed session or tab can be restored, and restoring one whose checkout had
// been deleted would give back something pointing at nothing.
func (a *App) DiscardTrashedWorktree(trashID string, force bool) error {
	entry, err := a.storage.FindTrashEntry(trashID)
	if err != nil {
		return err
	}

	dir, branch, repoRoot, serverID := "", "", "", ""
	switch {
	case entry.Session != nil:
		dir, branch = entry.Session.WorktreeDir, entry.Session.WorktreeBranch
		repoRoot, serverID = entry.Session.WorktreeRepoRoot, entry.Session.ServerID
	case entry.Tab != nil:
		dir, branch = entry.Tab.WorktreeDir, entry.Tab.WorktreeBranch
		repoRoot, serverID = entry.Tab.WorktreeRepoRoot, entry.Tab.ServerID
		if serverID == "" {
			if parent, err := a.storage.GetInstance(entry.ParentSessionID); err == nil {
				serverID = parent.ServerID
			}
		}
	}
	if dir == "" {
		return nil
	}

	probe := &session.Instance{ID: entry.ParentSessionID}
	if entry.Session != nil {
		probe.ID = entry.Session.ID
		probe.ServerID = entry.Session.ServerID
	}
	return probe.RemoveWorktreeOn(serverID, repoRoot, dir, branch, force)
}

func (a *App) PermanentlyDeleteTrashItem(id, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	return a.storage.PermanentlyDeleteTrashItem(id)
}

func (a *App) EmptyTrash(expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	return a.storage.EmptyTrash()
}

func (a *App) GetBackups() ([]BackupInfo, error) {
	a.projectGate.Mu.RLock()
	defer a.projectGate.Mu.RUnlock()
	items, err := a.storage.ListBackups()
	if err != nil {
		return nil, err
	}
	result := make([]BackupInfo, 0, len(items))
	for _, item := range items {
		result = append(result, BackupInfo{
			ID:        item.ID,
			CreatedAt: item.CreatedAt.Format(time.RFC3339),
			Size:      item.Size,
		})
	}
	return result, nil
}

func (a *App) CreateBackup(expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	if err := a.storage.CreateBackup(); err != nil {
		return err
	}
	// Tasks live in each working directory rather than in the store, so they
	// need their own snapshot — see session/task_backup.go. A failure here is
	// reported explicitly. The canonical backup is still a valid restore point,
	// so keep it and make the partial outcome clear rather than deleting the
	// only successful half during an I/O failure.
	if err := a.backupTaskFiles(); err != nil {
		return fmt.Errorf("session backup succeeded, but task backup failed: %w", err)
	}
	return nil
}

// backupTaskFiles snapshots the project's own task file and that of every
// session's working directory.
func (a *App) backupTaskFiles() error {
	instances, err := a.storage.Load()
	if err != nil {
		return err
	}
	// The project's own list first, beside sessions.json; then every
	// session's working directory.
	dirs := make([]string, 0, len(instances)+1)
	dirs = append(dirs, a.storage.ProjectDataDir())
	for _, instance := range instances {
		if instance != nil && instance.Path != "" {
			dirs = append(dirs, instance.Path)
		}
	}
	return a.storage.BackupTaskFiles(dirs)
}

// GetTaskBackups lists the task snapshots, newest first.
func (a *App) GetTaskBackups() ([]BackupInfo, error) {
	a.projectGate.Mu.RLock()
	defer a.projectGate.Mu.RUnlock()
	items, err := a.storage.ListTaskBackups()
	if err != nil {
		return nil, err
	}
	result := make([]BackupInfo, 0, len(items))
	for _, item := range items {
		result = append(result, BackupInfo{
			ID:        item.ID,
			CreatedAt: item.CreatedAt.Format(time.RFC3339),
			Size:      item.Size,
		})
	}
	return result, nil
}

// RestoreTaskBackup puts a task snapshot back.
//
// Separate from RestoreBackup because the two cover different things and are
// wanted separately: recovering a deleted task should not also roll back every
// session and setting to that moment.
func (a *App) RestoreTaskBackup(id, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	restoreErr := a.storage.RestoreTaskBackup(id)
	// A multi-file restore can encounter an I/O failure after touching a target.
	// Reload even on error so memory never claims a different state than disk.
	reloadErr := reloadTaskManagerCache()
	return errors.Join(restoreErr, reloadErr)
}

func (a *App) RestoreBackup(id, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	instances, err := a.storage.Load()
	if err != nil {
		return err
	}
	for _, instance := range instances {
		if instance.Status == session.StatusRunning {
			return fmt.Errorf("stop all sessions before restoring a backup")
		}
	}
	return a.storage.RestoreBackup(id)
}

// RenameSession renames a session
func (a *App) RenameSession(id, name, expectedProjectID string) error {
	return actions.RenameSession(a.actionDeps(), id, name, expectedProjectID)
}

// ToggleFavorite toggles favorite status
func (a *App) ToggleFavorite(id, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	inst, err := a.storage.GetInstance(id)
	if err != nil {
		return err
	}
	inst.Favorite = !inst.Favorite
	return a.storage.UpdateInstance(inst)
}

// CycleYoloMode cycles the permission mode of a RUNNING Claude window by sending
// Shift+Tab (tmux key "BTab") to its pane — exactly what pressing Shift+Tab in
// the terminal does (default → auto mode → bypass → ...). This keeps the YOLO
// button consistent with the live indicator (which reads the pane), with no
// session restart. Falls back to the stored-flag toggle (+restart) when the
// session isn't running or isn't Claude, so YOLO can still be preset offline.
//
// On a tab the stored flag toggled is the tab's own — see toggleTabAutoYes —
// and only that tab is restarted. The result says whether it was, so the
// frontend can rebuild that tab's terminal.
func (a *App) CycleYoloMode(id string, windowIdx int, expectedProjectID string) (bool, error) {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return false, err
	}
	defer done()
	inst, err := a.storage.GetInstance(id)
	if err != nil {
		return false, err
	}
	tab := yoloTab(inst, windowIdx)
	if tab == nil {
		// The session's own window.
		if inst.IsAlive() && inst.Agent == session.AgentClaude {
			return false, inst.SendKeysToWindow(windowIdx, "BTab") // Shift+Tab
		}
		// Not running / not Claude: preset via the stored flag (restarts if alive).
		return false, a.toggleAutoYes(id, expectedProjectID)
	}
	if tab.Agent == session.AgentClaude && !tab.Stopped && inst.IsAlive() {
		return false, inst.SendKeysToWindow(windowIdx, "BTab") // Shift+Tab
	}
	return a.toggleTabAutoYes(inst, windowIdx, expectedProjectID)
}

// yoloTab is the tab at windowIdx, or nil for the session's own window.
func yoloTab(inst *session.Instance, windowIdx int) *session.FollowedWindow {
	for idx := range inst.FollowedWindows {
		if inst.FollowedWindows[idx].Index == windowIdx {
			return &inst.FollowedWindows[idx]
		}
	}
	return nil
}

// tabYoloToggle says what a YOLO click on a tab sets: the session's flag and
// the tab's own, given both as they are.
//
// A tab starts with YOLO when either flag is set (fw.AutoYes || i.AutoYes),
// and the button shows exactly that. So a click on a tab that is on turns off
// whatever makes it on — the tab's own flag and, if set, the session's too,
// since the tab cannot be off while the session's flag is on. A click on a tab
// that is off turns on the tab's own flag only: the other tabs and the main
// window are left as they are.
//
// Before, every click on a non-Claude tab flipped the session's flag. A tab
// whose own flag was set therefore stayed on however often it was clicked.
func tabYoloToggle(sessionAutoYes, tabAutoYes bool) (newSession, newTab bool) {
	if sessionAutoYes || tabAutoYes {
		return false, false
	}
	return false, true
}

// toggleTabAutoYes applies tabYoloToggle to the tab at windowIdx.
//
// Turning off a session-wide YOLO changes every tab, so that goes the way it
// always did: the session's flag, and the whole session restarted. Otherwise
// only the tab's own flag changes, and only that tab is restarted — when it is
// running; a stopped tab or session picks the flag up when next started.
func (a *App) toggleTabAutoYes(inst *session.Instance, windowIdx int, expectedProjectID string) (bool, error) {
	tab := yoloTab(inst, windowIdx)
	if tab == nil {
		return false, fmt.Errorf("tab %d not found", windowIdx)
	}
	newSession, newTab := tabYoloToggle(inst.AutoYes, tab.AutoYes)
	tab.AutoYes = newTab
	if newSession != inst.AutoYes {
		return false, a.setSessionAutoYes(inst, newSession, expectedProjectID)
	}
	if err := a.storage.UpdateInstance(inst); err != nil {
		return false, err
	}
	if tab.Stopped || !inst.IsAlive() {
		return false, nil
	}
	log.Printf("[ToggleAutoYes] session=%s tab=%d auto_yes=%t; restarting the tab", inst.ID, windowIdx, newTab)
	if err := inst.RestartWindow(windowIdx); err != nil {
		return false, fmt.Errorf("failed to restart tab after YOLO toggle: %w", err)
	}
	return true, a.storage.UpdateInstance(inst)
}

// ToggleAutoYes toggles YOLO mode and restarts the session if running
func (a *App) ToggleAutoYes(id, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	return a.toggleAutoYes(id, expectedProjectID)
}

func (a *App) toggleAutoYes(id, expectedProjectID string) error {
	inst, err := a.storage.GetInstance(id)
	if err != nil {
		return err
	}
	return a.setSessionAutoYes(inst, !inst.AutoYes, expectedProjectID)
}

// setSessionAutoYes stores the session's YOLO flag and, if the session is
// running, restarts it so the flag takes effect.
func (a *App) setSessionAutoYes(inst *session.Instance, autoYes bool, expectedProjectID string) error {
	id := inst.ID
	inst.AutoYes = autoYes
	if err := a.storage.UpdateInstance(inst); err != nil {
		return err
	}

	// Restart session if it's running so the flag takes effect
	if inst.IsAlive() {
		// Capture the current Claude session ID before stopping,
		// so we can resume the same conversation after restart.
		resumeID := inst.ResumeSessionID
		if resumeID == "" && inst.Agent == session.AgentClaude {
			// Try to get the session ID from the running Claude process args
			resumeID = getClaudeSessionIDFromTmux(inst.TmuxSessionName())
		}

		log.Printf("[ToggleAutoYes] session=%s resume=%t", id, resumeID != "")

		if err := inst.Stop(); err != nil {
			return fmt.Errorf("failed to stop session for YOLO toggle: %w", err)
		}
		// Brief pause for tmux cleanup
		time.Sleep(500 * time.Millisecond)
		if err := inst.StartWithResume(resumeID); err != nil {
			return fmt.Errorf("failed to restart session after YOLO toggle: %w", err)
		}
		if resumeID != "" {
			inst.ResumeSessionID = resumeID
		}
		if err := a.storage.UpdateInstance(inst); err != nil {
			return err
		}
		// Event delivery is asynchronous relative to SelectProject. Include the
		// frontend-captured project identity so a delayed event from project A
		// cannot tear down an identically named terminal already shown for B.
		emitEvent(a.ctx, "session:restarted", SessionRestartedEvent{
			SessionID: id,
			ProjectID: expectedProjectID,
		})
		return nil
	}
	return nil
}

// SessionRestartedEvent pins an asynchronous terminal reconnect request to the
// project whose mutation produced it. Session IDs are only project-local.
type SessionRestartedEvent struct {
	SessionID string `json:"sessionId"`
	ProjectID string `json:"projectId"`
}

// getClaudeSessionIDFromTmux extracts the --resume or --session-id from the Claude process
// running in the given tmux session's main window (window 0).
func getClaudeSessionIDFromTmux(tmuxSession string) string {
	return getClaudeSessionIDFromTmuxWindow(tmuxSession, 0)
}

// getClaudeSessionIDFromTmuxWindow extracts the --resume or --session-id from the Claude process
// running in the given tmux session window by reading /proc/PID/cmdline.
func getClaudeSessionIDFromTmuxWindow(tmuxSession string, windowIdx int) string {
	return statusweep.ClaudeConversationID(context.Background(), tmuxSession, windowIdx)
}

// SetSessionColor sets session colors
func (a *App) SetSessionColor(id, color, bgColor string, fullRow bool, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	inst, err := a.storage.GetInstance(id)
	if err != nil {
		return err
	}
	inst.Color = color
	inst.BgColor = bgColor
	inst.FullRowColor = fullRow
	return a.storage.UpdateInstance(inst)
}

// AssignToGroup assigns session to group
func (a *App) AssignToGroup(sessionID, groupID, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	return a.storage.SetInstanceGroup(sessionID, groupID)
}

// ReorderSession moves a session up or down in the list
func (a *App) ReorderSession(sessionID string, direction int, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	return a.storage.ReorderInstance(sessionID, direction)
}

// MoveSessionToIndex moves a session to a specific index in the list
func (a *App) MoveSessionToIndex(sessionID string, targetIndex int, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	return a.storage.MoveInstanceToIndex(sessionID, targetIndex)
}

// SendPrompt sends text to session
func (a *App) SendPrompt(id string, text string, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	return a.sendPrompt(id, text)
}

func (a *App) sendPrompt(id string, text string) error {
	inst, err := a.storage.GetInstance(id)
	if err != nil {
		return err
	}
	return inst.SendPrompt(text)
}

// SendPromptToWindow sends text to a specific tab rather than to whichever
// window the session happens to have active.
func (a *App) SendPromptToWindow(id string, windowIdx int, text, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	inst, err := a.storage.GetInstance(id)
	if err != nil {
		return err
	}
	settings, err := a.currentSettings()
	submit := true
	if err == nil && settings != nil {
		// Off means the text lands in the composer and waits — see
		// session.Settings for why that is worth a setting.
		submit = !settings.DictationSendWithoutEnter
	}
	return inst.SendPromptToWindowWithSubmit(text, windowIdx, submit)
}

// ============================================================================
// Fork Session (Claude only)
// ============================================================================

// ForkResult contains fork operation result
type ForkResult struct {
	SessionID string `json:"sessionId"`
}

// ForkSession forks a Claude session
// ForkSession branches the conversation in one window into a new one.
//
// windowIdx names the tab being forked. Without it this read the session's main
// window every time, so forking from a second Claude tab branched a different
// conversation than the one on screen.
func (a *App) ForkSession(id string, windowIdx int, expectedProjectID string) (*ForkResult, error) {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return nil, err
	}
	defer done()
	inst, err := a.storage.GetInstance(id)
	if err != nil {
		return nil, err
	}

	// Ask the running process which conversation it is on before branching it.
	//
	// The stored id is what the tab was started with, and /resume inside Claude
	// Code moves the same process to another conversation without restarting
	// it. The sidebar poll notices within a couple of seconds, but a fork asked
	// for in that window branched the conversation the user had just left
	// rather than the one on screen.
	if live := getClaudeSessionIDFromTmuxWindow(inst.TmuxSessionName(), windowIdx); live != "" {
		if a.recordLiveConversation(inst, windowIdx, live) {
			if err := a.storage.UpdateInstance(inst); err != nil {
				log.Printf("[Fork] could not store the refreshed id for %s: %v", inst.ID, err)
			}
		}
	}

	sessionID, err := inst.ForkSession(windowIdx)
	if err != nil {
		return nil, err
	}

	return &ForkResult{SessionID: sessionID}, nil
}

// recordLiveConversation stores a freshly detected conversation id on the right
// window, reporting whether anything changed. The tab it was forked from stops
// pointing at a stale conversation too — the poll would get there eventually,
// but the fork already knows.
func (a *App) recordLiveConversation(inst *session.Instance, windowIdx int, live string) bool {
	if windowIdx == inst.GetMainWindowIndex() {
		if inst.ResumeSessionID == live {
			return false
		}
		log.Printf("[Fork] session=%s refreshed the live conversation ID", inst.ID)
		inst.ResumeSessionID = live
		return true
	}
	for idx := range inst.FollowedWindows {
		fw := &inst.FollowedWindows[idx]
		if fw.Index != windowIdx {
			continue
		}
		if fw.ResumeSessionID == live {
			return false
		}
		log.Printf("[Fork] session=%s tab %d refreshed the live conversation ID", inst.ID, windowIdx)
		fw.ResumeSessionID = live
		return true
	}
	return false
}

// ForkToNewTab forks to a new tab
// ForkToNewTab creates the forked tab and returns its window index, so the
// frontend can switch to it immediately — the same as CreateTab.
func (a *App) ForkToNewTab(id, name, sessionID, expectedProjectID string) (int, error) {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return 0, err
	}
	defer done()
	inst, err := a.storage.GetInstance(id)
	if err != nil {
		return 0, err
	}
	newIdx, err := inst.NewForkedTab(name, sessionID)
	if err != nil {
		return 0, err
	}
	if err := persistOrRollbackExternalMutation(
		func() error { return a.storage.UpdateInstance(inst) },
		func() error { return inst.DeleteWindow(newIdx) },
	); err != nil {
		return 0, err
	}
	return newIdx, nil
}

// ForkToNewSession creates a new session from forked Claude conversation
func (a *App) ForkToNewSession(id, name, sessionID, expectedProjectID string) (*SessionInfo, error) {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return nil, err
	}
	defer done()
	origInst, err := a.storage.GetInstance(id)
	if err != nil {
		return nil, err
	}

	// Create new session with same settings
	// The branch runs the agent the original ran. Hard-coded to Claude, a fork
	// of a Codex session came back as a Claude one with a Codex conversation id
	// it could not resume.
	newInst, err := session.NewInstance(name, origInst.Path, origInst.AutoYes, origInst.Agent, origInst.ExtraArgs)
	if err != nil {
		return nil, err
	}

	// Copy settings from original
	newInst.GroupID = origInst.GroupID
	newInst.Color = origInst.Color
	newInst.BgColor = origInst.BgColor
	newInst.FullRowColor = origInst.FullRowColor
	newInst.Notes = fmt.Sprintf("Forked from: %s", origInst.Name)
	// Branched, not continued: ForkFrom makes the first start load this
	// conversation and carry on in a new one. Set as ResumeSessionID instead,
	// the session would simply BE the original — two tabs writing to one
	// conversation.
	newInst.ForkFrom = sessionID

	// Refuse before storing anything, as CreateSession does. A fork that cannot
	// start otherwise left a session in the sidebar that had never run and never
	// could — the dialog closed as though it had worked, and the only way to
	// find out was to press Start and watch it fail again.
	if err := session.CheckMultiplexer(); err != nil {
		return nil, err
	}
	if err := session.CheckAgentCommand(newInst); err != nil {
		return nil, err
	}

	// Save new session
	if err := a.storage.AddInstance(newInst); err != nil {
		return nil, err
	}

	// Start the forked session with resume.
	//
	// A failure here removes the session again rather than leaving a dead entry
	// behind: it was created for this branch and has nothing else in it, so
	// there is nothing to keep. The error goes to the caller, which is what puts
	// it in front of the user instead of only in the log.
	if err := newInst.StartWithResume(""); err != nil {
		logStartupError(a.ctx, fmt.Sprintf("Failed to auto-start forked session: %v", err))
		delErr := a.storage.RemoveInstance(newInst.ID)
		if delErr != nil {
			logStartupError(a.ctx, fmt.Sprintf("Failed to clean up the forked session: %v", delErr))
		}
		return nil, errors.Join(err, delErr)
	}
	if err := persistOrRollbackExternalMutation(
		func() error { return a.storage.UpdateInstance(newInst) },
		func() error {
			if stopErr := newInst.Stop(); stopErr != nil {
				// Keep the stored entry if the external process could not be
				// stopped; hiding a live orphan would be worse than stale status.
				return stopErr
			}
			return a.storage.RemoveInstance(newInst.ID)
		},
	); err != nil {
		return nil, err
	}

	info := a.instanceToSessionInfo(newInst)
	return &info, nil
}

// ============================================================================
// Groups
// ============================================================================

// GroupInfo represents group data for frontend. A defined type rather than an
// alias, so the bindings keep calling it main.GroupInfo (see core/view).
type GroupInfo view.GroupInfo

// GetGroups returns all groups
func (a *App) GetGroups() ([]GroupInfo, error) {
	groups, err := a.storage.GetGroups()
	if err != nil {
		return nil, err
	}

	result := make([]GroupInfo, len(groups))
	for i, g := range groups {
		result[i] = GroupInfo(view.GroupInfoOf(g))
	}
	return result, nil
}

// CreateGroup creates a new group
func (a *App) CreateGroup(name, expectedProjectID string) (*GroupInfo, error) {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return nil, err
	}
	defer done()
	group, err := a.storage.AddGroup(name)
	if err != nil {
		return nil, err
	}
	return &GroupInfo{
		ID:   group.ID,
		Name: group.Name,
	}, nil
}

// DeleteGroup deletes a group
func (a *App) DeleteGroup(id, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	return a.storage.RemoveGroup(id)
}

// RenameGroup renames a group
func (a *App) RenameGroup(id, name, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	return a.storage.RenameGroup(id, name)
}

// MoveGroup moves a group to a new position in the sidebar order
func (a *App) MoveGroup(id string, newIndex int, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	return a.storage.MoveGroup(id, newIndex)
}

// ToggleGroupCollapse toggles group collapsed state
func (a *App) ToggleGroupCollapse(id, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	return a.storage.ToggleGroupCollapsed(id)
}

// SetGroupColor sets group colors
func (a *App) SetGroupColor(id, color, bgColor string, fullRow bool, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	return a.storage.SetGroupColors(id, color, bgColor, fullRow)
}

// ============================================================================
// Tabs (Multi-window support)
// ============================================================================

// CreateTab creates a new tab in session
// CreateTab creates a new tab and returns the new tmux window index so the
// frontend can switch to (and focus) it immediately.
func (a *App) CreateTab(sessionID string, isAgent bool, agent string, name string, extraArgs string, workDir string, expectedProjectID string) (int, error) {
	return a.CreateTabOnServer(sessionID, "", isAgent, agent, name, extraArgs, workDir, expectedProjectID)
}

// CreateTabOnServer creates a tab that runs on a given server.
//
// serverID empty keeps the tab on the session's own machine, which is what
// CreateTab has always done. A tab placed on a server runs there on its own —
// its own multiplexer window, its own working directory — so a session open on
// local files can hold a tab watching a database or a log on a machine that
// stays up when this computer does not.
func (a *App) CreateTabOnServer(sessionID string, serverID string, isAgent bool, agent string, name string, extraArgs string, workDir string, expectedProjectID string) (int, error) {
	return a.CreateTabResuming(sessionID, serverID, isAgent, agent, name, extraArgs, workDir, "", expectedProjectID)
}

// CreateTabResuming creates a tab that continues an existing conversation.
//
// resumeID empty starts a fresh one, which is what every caller did before the
// new-tab dialog could offer a choice. The id belongs to the machine the tab
// will run on: a tab on a server resumes a conversation held there.
func (a *App) CreateTabResuming(sessionID string, serverID string, isAgent bool, agent string, name string, extraArgs string, workDir string, resumeID string, expectedProjectID string) (int, error) {
	return a.CreateTabWithWorktree(sessionID, serverID, isAgent, agent, name,
		extraArgs, workDir, resumeID, false, "", expectedProjectID)
}

// CreateTabWithWorktree creates a tab that works in a git worktree of its own.
//
// worktree false is every previous caller. With it, the tab gets a checkout
// and a branch of its own, so two agents in one session stop editing the same
// files — which is the ordinary case, since several tabs in a session is what
// tabs are for.
//
// branch empty derives one from the tab's name; a branch given is taken as
// typed. Both the checkout and the branch are made on the machine the tab will
// run on, not on this computer.
func (a *App) CreateTabWithWorktree(sessionID string, serverID string, isAgent bool, agent string, name string, extraArgs string, workDir string, resumeID string, worktree bool, branch string, expectedProjectID string) (int, error) {
	req := actions.NewTab{
		SessionID: sessionID,
		ServerID:  serverID,
		IsAgent:   isAgent,
		Agent:     session.AgentType(agent),
		Name:      name,
		ExtraArgs: extraArgs,
		WorkDir:   workDir,
		ResumeID:  resumeID,
		Worktree:  worktree,
		Branch:    branch,
	}
	// Connect BEFORE the action takes the mutation lock.
	//
	// The lock is exclusive and every mutating method in the app goes through
	// it, while a dial can take the dial timeout plus the helper install — so
	// building the connection under it froze everything else for minutes.
	// Nothing about connecting needs the lock: it touches no session state.
	if serverID != "" {
		tabConnection, connErr := a.connectionFor(serverID)
		if connErr != nil {
			return -1, connErr
		}
		// Once the session is known: the connection is already open, so this
		// is a map write.
		req.Route = func(inst *session.Instance) {
			if serverID != inst.ServerID {
				session.SetTabExecutor(inst.ID, serverID, tabConnection.executor)
			}
		}
	}
	return actions.CreateTab(a.actionDeps(), req, expectedProjectID)
}

// CloseTab closes a tab
func (a *App) CloseTab(sessionID string, windowIdx int, expectedProjectID string) error {
	return actions.CloseTab(a.actionDeps(), sessionID, windowIdx, expectedProjectID)
}

// RenameTab renames a tab
func (a *App) RenameTab(sessionID string, windowIdx int, name, expectedProjectID string) error {
	return actions.RenameTab(a.actionDeps(), sessionID, windowIdx, name, expectedProjectID)
}

// persistOrRollbackExternalMutation is actions.PersistOrRollback under the name
// the app's own mutations — forks, restarts — have always used.
func persistOrRollbackExternalMutation(persist, rollback func() error) error {
	return actions.PersistOrRollback(persist, rollback)
}

// ReorderTab reorders a tab within a session's display order.
// fromPos and toPos are indices into the tab display order (0-based, including main window).
func (a *App) ReorderTab(sessionID string, fromPos, toPos int, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	inst, err := a.storage.GetInstance(sessionID)
	if err != nil {
		return err
	}
	if err := inst.ReorderTabs(fromPos, toPos); err != nil {
		return err
	}
	return a.storage.UpdateInstance(inst)
}

// GetTabOrder returns the custom tab display order for a session.
func (a *App) GetTabOrder(sessionID string) ([]int, error) {
	inst, err := a.storage.GetInstance(sessionID)
	if err != nil {
		return nil, err
	}
	return inst.GetTabOrder(), nil
}

// SetTabNotePages replaces a note — the tab's own, or the session's for
// SessionNotesWindow — all of its pages at once, so a page switch, rename or
// reorder can never be saved half-way.
func (a *App) SetTabNotePages(sessionID string, windowIdx int, pages []session.NotePage, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	inst, err := a.storage.GetInstance(sessionID)
	if err != nil {
		return err
	}
	noteSlot(inst, windowIdx).SetPages(pages)
	return a.storage.UpdateInstance(inst)
}

// SessionNotesWindow is the window index that addresses the session's own
// note rather than a tab's. Negative, so no multiplexer window can have it.
const SessionNotesWindow = -1

// noteSlot is where the note for windowIdx is kept: the session's note for
// SessionNotesWindow, a followed tab's own note, and otherwise the main tab's.
//
// The main tab is whatever is not a followed tab. It used to be recognised as
// index 0, which is only true while tmux's base-index is 0: with base-index 1
// the main tab's note could not be saved at all ("window not found").
func noteSlot(inst *session.Instance, windowIdx int) session.NoteSlot {
	if windowIdx == SessionNotesWindow {
		return inst.SessionNote()
	}
	for i := range inst.FollowedWindows {
		if inst.FollowedWindows[i].Index == windowIdx {
			return inst.FollowedWindows[i].Note()
		}
	}
	return inst.MainTabNote()
}

// SetTabColor sets the optional text and background colors for a tab.
// Empty values clear an override; textColor also supports "auto".
func (a *App) SetTabColor(sessionID string, windowIdx int, textColor, backgroundColor, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	inst, err := a.storage.GetInstance(sessionID)
	if err != nil {
		return err
	}
	if err := inst.SetTabColors(windowIdx, textColor, backgroundColor); err != nil {
		return err
	}
	return a.storage.UpdateInstance(inst)
}

// GetTabNotePages returns the pages of a note; see SetTabNotePages. A note
// with nothing in it has no pages.
func (a *App) GetTabNotePages(sessionID string, windowIdx int) ([]session.NotePage, error) {
	inst, err := a.storage.GetInstance(sessionID)
	if err != nil {
		return nil, err
	}
	return nonNilNotePages(noteSlot(inst, windowIdx).Pages()), nil
}

// nonNilNotePages makes an empty note an empty list rather than null, so the
// webview never has to tell the two apart.
func nonNilNotePages(pages []session.NotePage) []session.NotePage {
	if pages == nil {
		return []session.NotePage{}
	}
	return pages
}

// GetWindowList returns list of windows
func (a *App) GetWindowList(sessionID string) ([]session.WindowInfo, error) {
	inst, err := a.storage.GetInstance(sessionID)
	if err != nil {
		return nil, err
	}
	return inst.GetWindowList(), nil
}

// GetWindowAutoYes returns YOLO state for a specific window
func (a *App) GetWindowAutoYes(sessionID string, windowIdx int) (bool, error) {
	inst, err := a.storage.GetInstance(sessionID)
	if err != nil {
		return false, err
	}
	// Window 0 uses session AutoYes
	if windowIdx == 0 {
		return inst.AutoYes, nil
	}
	for _, fw := range inst.FollowedWindows {
		if fw.Index == windowIdx {
			return fw.AutoYes, nil
		}
	}
	return false, nil
}

// SetWindowAutoYes sets YOLO state for a specific window
func (a *App) SetWindowAutoYes(sessionID string, windowIdx int, enabled bool, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	inst, err := a.storage.GetInstance(sessionID)
	if err != nil {
		return err
	}
	// Window 0 uses session AutoYes
	if windowIdx == 0 {
		inst.AutoYes = enabled
		return a.storage.UpdateInstance(inst)
	}
	for i := range inst.FollowedWindows {
		if inst.FollowedWindows[i].Index == windowIdx {
			inst.FollowedWindows[i].AutoYes = enabled
			return a.storage.UpdateInstance(inst)
		}
	}
	return fmt.Errorf("error.windowNotFound")
}

// GetExtraArgs returns the extra CLI arguments for a session window
func (a *App) GetExtraArgs(sessionID string, windowIdx int) (string, error) {
	inst, err := a.storage.GetInstance(sessionID)
	if err != nil {
		return "", err
	}
	if windowIdx == 0 {
		return inst.ExtraArgs, nil
	}
	for _, fw := range inst.FollowedWindows {
		if fw.Index == windowIdx {
			return fw.ExtraArgs, nil
		}
	}
	return "", nil
}

// SetExtraArgs sets the extra CLI arguments for a session window
func (a *App) SetExtraArgs(sessionID string, windowIdx int, extraArgs, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	inst, err := a.storage.GetInstance(sessionID)
	if err != nil {
		return err
	}
	log.Printf("[SetExtraArgs] sessionID=%s windowIdx=%d value_changed=true", sessionID, windowIdx)
	if windowIdx == 0 {
		inst.ExtraArgs = extraArgs
		return a.storage.UpdateInstance(inst)
	}
	for i := range inst.FollowedWindows {
		if inst.FollowedWindows[i].Index == windowIdx {
			inst.FollowedWindows[i].ExtraArgs = extraArgs
			log.Printf("[SetExtraArgs] tab %d value changed", windowIdx)
			return a.storage.UpdateInstance(inst)
		}
	}
	return fmt.Errorf("error.windowNotFound")
}

// ============================================================================
// Preview & Activity
// ============================================================================

// PreviewData contains preview info
type PreviewData struct {
	Content  string `json:"content"`
	Activity string `json:"activity"`
}

// GetPreview returns session preview content pinned to the frontend-captured
// project. Session IDs are project-local and preview reads live tmux content,
// so a delayed request must not cross a concurrent project switch.
func (a *App) GetPreview(id string, lines int, expectedProjectID string) (*PreviewData, error) {
	done, err := a.beginExpectedProjectReadWithSideEffects(expectedProjectID)
	if err != nil {
		return nil, err
	}
	defer done()
	inst, err := a.storage.GetInstance(id)
	if err != nil {
		return nil, err
	}

	content, _ := inst.GetPreview(lines)
	activity := inst.DetectActivity()

	activityStr := "idle"
	switch activity {
	case session.ActivityBusy:
		activityStr = "busy"
	case session.ActivityWaiting:
		activityStr = "waiting"
	}

	return &PreviewData{
		Content:  content,
		Activity: activityStr,
	}, nil
}

// GetLastLine returns status line for a session
func (a *App) GetLastLine(id string) (string, error) {
	inst, err := a.storage.GetInstance(id)
	if err != nil {
		return "", err
	}
	return inst.GetLastLine(), nil
}

// TabStatusInfo contains per-tab status information for multi-agent sessions.
// A defined type rather than an alias, so the bindings keep calling it
// main.TabStatusInfo (see core/view).
type TabStatusInfo view.TabStatusInfo

// TabAvailability says a tab cannot be shown right now, and why. A defined
// type rather than an alias, so the bindings keep calling it
// main.TabAvailability (see core/view).
type TabAvailability view.TabAvailability

// SidebarUpdate contains combined activity and status line data: one sweep,
// as core/view's SidebarUpdate describes it field by field.
//
// Declared here rather than over the view type, unlike its tab types: Wails
// has to see its tab fields as main.TabStatusInfo and main.TabAvailability,
// and a defined type over view.SidebarUpdate would keep view's.
type SidebarUpdate struct {
	ProjectID            string                       `json:"projectId"`
	Activities           map[string]string            `json:"activities"`
	StatusLines          map[string]string            `json:"statusLines"`
	SpinnerTexts         map[string]string            `json:"spinnerTexts"`
	TabStatuses          map[string][]TabStatusInfo   `json:"tabStatuses"`
	TabAvailability      map[string][]TabAvailability `json:"tabAvailability"`
	LastActive           map[string]string            `json:"lastActive"`
	ConversationsChanged bool                         `json:"conversationsChanged,omitempty"`
}

// GetSidebarUpdates returns activity and status line data in one call (single LoadAll)
//
// Served from the last completed sweep rather than starting one.
//
// Four separate timers used to ask for this — the 1s emitter, a 2s activities
// timer, a 2s status-line timer and a 3s attention watcher — and each ran a
// full pass over every session, including the remote round trips. Four
// concurrent sweeps of the same servers, three of them throwing away all but
// one field. The emitter keeps sweeping on its own schedule; everyone else
// reads what it last produced.
func (a *App) GetSidebarUpdates() SidebarUpdate {
	if snapshot, fresh := a.lastSidebarSnapshot(); fresh {
		return snapshot
	}
	return a.getSidebarUpdates(context.Background())
}

// sidebarSnapshotTTL is how long a completed sweep is served to other readers.
//
// Longer than the emitter's own tick, so a reader between two ticks is always
// served from cache; short enough that a first caller before any sweep has
// finished still gets fresh data rather than nothing.
const sidebarSnapshotTTL = 3 * time.Second

// rememberSidebarSnapshot stores a completed sweep for the other readers.
func (a *App) rememberSidebarSnapshot(update SidebarUpdate) {
	a.sidebarSnapshotMu.Lock()
	a.sidebarSnapshot = update
	a.sidebarSnapshotAt = time.Now()
	a.sidebarSnapshotMu.Unlock()
}

// lastSidebarSnapshot returns the most recent sweep, and whether it is recent
// enough to serve.
func (a *App) lastSidebarSnapshot() (SidebarUpdate, bool) {
	a.sidebarSnapshotMu.RLock()
	defer a.sidebarSnapshotMu.RUnlock()
	if a.sidebarSnapshotAt.IsZero() || time.Since(a.sidebarSnapshotAt) > sidebarSnapshotTTL {
		return SidebarUpdate{}, false
	}
	return a.sidebarSnapshot, true
}

// terminalDirSaveInterval is how often the poll saves where the terminal tabs
// are. A restart loses at most this much of a cd.
const terminalDirSaveInterval = 30 * time.Second

// statusSweeper is the sweep over this app's project, built per call over the
// state that outlives it: the gate, the tab readings and the paces of what it
// saves. Per call because an App made bare, as tests do, has to sweep too.
func (a *App) statusSweeper() *statusweep.Sweeper {
	return &statusweep.Sweeper{
		Storage:         a.storage,
		Gate:            &a.projectGate,
		Readings:        &a.tabReadings,
		Recorder:        statusweep.RecorderFunc(a.recordRunningFromPoll),
		TerminalDirsDue: a.terminalDirSaves.allow,
		// Every tab, for the IDE, which lists terminals too. The sidebar is
		// sent the pass as it always was (statusweep.ForSidebar): one sweep
		// serves both.
		AllTabs: true,
	}
}

// getSidebarUpdates runs one sweep now, for a caller that cannot wait for the
// next tick.
func (a *App) getSidebarUpdates(ctx context.Context) SidebarUpdate {
	return sidebarUpdateOf(statusweep.ForSidebar(a.statusSweeper().Sweep(ctx).SidebarUpdate))
}

// sidebarUpdateOf restates a sweep in this package's types, which the
// bindings name; the per-tab lists are copied element by element because a
// slice of one defined type does not convert to a slice of another.
func sidebarUpdateOf(u view.SidebarUpdate) SidebarUpdate {
	tabs := make(map[string][]TabStatusInfo, len(u.TabStatuses))
	for id, list := range u.TabStatuses {
		converted := make([]TabStatusInfo, len(list))
		for i, tab := range list {
			converted[i] = TabStatusInfo(tab)
		}
		tabs[id] = converted
	}
	availability := make(map[string][]TabAvailability, len(u.TabAvailability))
	for id, list := range u.TabAvailability {
		converted := make([]TabAvailability, len(list))
		for i, tab := range list {
			converted[i] = TabAvailability(tab)
		}
		availability[id] = converted
	}
	return SidebarUpdate{
		ProjectID:            u.ProjectID,
		Activities:           u.Activities,
		StatusLines:          u.StatusLines,
		SpinnerTexts:         u.SpinnerTexts,
		TabStatuses:          tabs,
		TabAvailability:      availability,
		LastActive:           u.LastActive,
		ConversationsChanged: u.ConversationsChanged,
	}
}

// GetActivities returns activity status for all running sessions
func (a *App) GetActivities() map[string]string {
	return a.GetSidebarUpdates().Activities
}

// GetStatusLines returns the last output line for all running sessions
func (a *App) GetStatusLines() map[string]string {
	return a.GetSidebarUpdates().StatusLines
}

// startPreviewPolling sweeps the sessions in the background and emits each
// pass to the frontend. This avoids blocking the JS main thread.
func (a *App) startPreviewPolling(ctx context.Context) {
	const typingCooldown = 1500 * time.Millisecond

	sweeper := a.statusSweeper()
	// Skip polling while user is actively typing
	sweeper.Paused = func() bool {
		lastTyping := atomic.LoadInt64(&a.lastTypingSignal)
		return lastTyping > 0 && time.Since(time.Unix(0, lastTyping)) < typingCooldown
	}
	sweeper.Run(ctx, func(pass statusweep.Update) {
		a.observeForIDE(pass.SidebarUpdate)
		data := sidebarUpdateOf(statusweep.ForSidebar(pass.SidebarUpdate))
		// Every other reader is served from this, so one sweep covers the
		// activity timer, the status-line timer and the attention watcher
		// as well.
		a.rememberSidebarSnapshot(data)
		// Drop a completed snapshot if the user switched projects while
		// tmux captures were running. The snapshot itself carries the ID
		// captured atomically with its instance list, so A→B→A is safe.
		if data.ProjectID != a.storage.GetActiveProjectID() {
			return
		}
		if a.activityStats != nil {
			a.activityStats.Observe(data.ProjectID, time.Now(), pass.Observations)
		}
		if isDevMode {
			log.Printf("[SidebarEmit] activities=%v", data.Activities)
		}
		emitEvent(a.ctx, "sidebar:update", data)
	})
}

// GetTerminalWSPort returns the WebSocket terminal server port
func (a *App) GetTerminalWSPort() int {
	if a.termServer != nil {
		return a.termServer.GetPort()
	}
	return 9753
}

// GetTerminalWSToken returns the per-launch auth token the frontend must
// include when opening the terminal WebSocket. Empty if the server isn't up.
func (a *App) GetTerminalWSToken() string {
	if a.termServer != nil {
		return a.termServer.AuthToken()
	}
	return ""
}

// ============================================================================
// Terminal (PTY) Integration
// ============================================================================

// AttachSession attaches to a session terminal
func (a *App) AttachSession(id string, windowIdx int, expectedProjectID string) (string, error) {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return "", err
	}
	defer done()
	inst, err := a.storage.GetInstance(id)
	if err != nil {
		return "", err
	}

	// Create PTY ID
	ptyID := fmt.Sprintf("%s-%d", id, windowIdx)

	// Serialize check-and-create for a PTY ID. Holding the write lock until the
	// process is registered prevents two concurrent attaches from leaking one
	// of two tmux children under the same map key.
	a.ptyMu.Lock()
	if existing, exists := a.ptys[ptyID]; exists {
		a.ptyMu.Unlock()
		if existing.projectID != expectedProjectID {
			return "", fmt.Errorf("error.ptyProjectChanged")
		}
		return ptyID, nil
	}

	// Get tmux session name
	tmuxSession := inst.TmuxSessionName()

	// Start tmux attach command with PTY
	ctx, cancel := context.WithCancel(context.Background())
	cmd := session.TmuxCommandContext(ctx, "attach-session", "-t", fmt.Sprintf("%s:%d", tmuxSession, windowIdx))

	ptmx, err := session.StartTerminal(cmd)
	if err != nil {
		cancel()
		a.ptyMu.Unlock()
		return "", fmt.Errorf("failed to start PTY: %w", err)
	}

	ps := &ptySession{
		ptmx:      ptmx,
		cmd:       cmd,
		session:   inst,
		windowID:  windowIdx,
		projectID: expectedProjectID,
		cancel:    cancel,
	}

	a.ptys[ptyID] = ps
	a.ptyMu.Unlock()

	// Start reading PTY output
	go a.readPTY(ptyID, ptmx)

	return ptyID, nil
}

// readPTY reads from PTY and emits events with batching for performance
func (a *App) readPTY(ptyID string, ptmx session.TerminalStream) {
	buf := make([]byte, 32768) // Larger buffer
	eventName := "pty:output:" + ptyID

	for {
		n, err := ptmx.Read(buf)
		if err != nil {
			if err != io.EOF {
				logStartupError(a.ctx, fmt.Sprintf("PTY read error: %v", err))
			}
			break
		}
		if n > 0 {
			// Emit immediately - let frontend batch the rendering
			emitEvent(a.ctx, eventName, string(buf[:n]))
		}
	}
	// Cleanup
	a.detachSessionIfCurrent(ptyID, ptmx)
}

// closeAllLegacyPTYs drains the older Wails PTY transport before active
// project ownership moves. These processes are not managed by TerminalServer,
// so closing only WebSocket connections left an attach to project A alive
// after project B became active. Snapshot-and-delete also makes readPTY's
// eventual DetachSession idempotent.
func (a *App) closeAllLegacyPTYs(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		a.ptyMu.Lock()
		if pending := a.ptyDrainDone; pending != nil {
			a.ptyMu.Unlock()
			select {
			case <-pending:
				continue
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		connections := make([]*ptySession, 0, len(a.ptys))
		for id, ps := range a.ptys {
			connections = append(connections, ps)
			delete(a.ptys, id)
		}
		if len(connections) == 0 {
			a.ptyMu.Unlock()
			return nil
		}
		done := make(chan struct{})
		a.ptyDrainDone = done
		a.ptyMu.Unlock()

		go func() {
			for _, ps := range connections {
				if ps.cancel != nil {
					ps.cancel()
				}
				if ps.ptmx != nil {
					_ = ps.ptmx.Close()
				}
				if ps.cmd != nil && ps.cmd.Process != nil {
					_ = ps.cmd.Wait()
				}
			}
			a.ptyMu.Lock()
			if a.ptyDrainDone == done {
				a.ptyDrainDone = nil
			}
			close(done)
			a.ptyMu.Unlock()
		}()

		select {
		case <-done:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// DetachSession detaches from a session terminal
func (a *App) DetachSession(ptyID string) error {
	return a.detachSessionIfCurrent(ptyID, nil)
}

// detachSessionIfCurrent lets a reader clean up only the stream it was
// created for. A project switch removes legacy PTYs from the map before their
// reader goroutines necessarily observe Close; without this identity check a
// late reader from project A could detach a newly registered, same-ID PTY from
// project B.
func (a *App) detachSessionIfCurrent(ptyID string, expected session.TerminalStream) error {
	a.ptyMu.Lock()
	ps, exists := a.ptys[ptyID]
	if !exists || (expected != nil && ps.ptmx != expected) {
		a.ptyMu.Unlock()
		return nil
	}
	delete(a.ptys, ptyID)
	a.ptyMu.Unlock()

	if ps.cancel != nil {
		ps.cancel()
	}
	if ps.ptmx != nil {
		ps.ptmx.Close()
	}
	// Reap the process to avoid zombies
	if ps.cmd != nil && ps.cmd.Process != nil {
		go func(c *exec.Cmd) { _ = c.Wait() }(ps.cmd)
	}

	emitEvent(a.ctx, "pty:closed:"+ptyID, nil)
	return nil
}

// SendInput sends input to PTY
func (a *App) SendInput(ptyID string, data string, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	a.ptyMu.RLock()
	ps, exists := a.ptys[ptyID]
	a.ptyMu.RUnlock()

	if !exists || ps.ptmx == nil {
		return fmt.Errorf("error.ptyNotFound")
	}
	if ps.projectID != expectedProjectID {
		return fmt.Errorf("error.ptyProjectChanged")
	}

	_, err = ps.ptmx.Write([]byte(data))
	return err
}

// ResizeTerminal resizes PTY and refreshes tmux
func (a *App) ResizeTerminal(ptyID string, cols, rows int, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	releaseProject := true
	defer func() {
		if releaseProject {
			done()
		}
	}()
	a.ptyMu.RLock()
	ps, exists := a.ptys[ptyID]
	a.ptyMu.RUnlock()

	if !exists {
		return fmt.Errorf("error.ptyNotFound")
	}
	if ps.projectID != expectedProjectID {
		return fmt.Errorf("error.ptyProjectChanged")
	}

	// Resize the stream itself: the PTY ioctl on Unix, and on Windows the
	// multiplexer's refresh-client over the control-mode channel — which there
	// is the only thing that works, since psmux ignores resize-window.
	//
	// A failure here is reported but must not abort the resize: on Windows this
	// is a write to a live command channel, so a client that has just gone away
	// would otherwise turn a cosmetic resize into a hard error.
	if err := session.SetTerminalSize(ps.ptmx, cols, rows); err != nil {
		log.Printf("[resize] set size %dx%d: %v", cols, rows, err)
	}

	// Force tmux to resize window and refresh
	if ps.session != nil {
		sessionName := ps.session.TmuxSessionName()
		target := fmt.Sprintf("%s:%d", sessionName, ps.windowID)
		if a.queueTmuxMaintenance(func(ctx context.Context) {
			// Keep the active project's read/mutation ownership until every tmux
			// side effect finishes. A project switch must not let this late resize
			// target a session it no longer owns.
			defer done()
			resizeTerminalTmux(ctx, target, sessionName)
		}) {
			releaseProject = false
		}
	}

	return nil
}

// RefreshWindow forces tmux to redraw the pane for the given session window.
// Fixes occasional rendering glitches (garbled characters) by sending Ctrl+L
// to the pane and refreshing all clients attached to the tmux session.
func (a *App) RefreshWindow(sessionID string, windowIdx int, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	inst, err := a.storage.GetInstance(sessionID)
	if err != nil {
		return err
	}
	if !inst.IsAlive() {
		return fmt.Errorf("error.sessionNotRunning")
	}

	sessionName := inst.TmuxSessionName()
	target := fmt.Sprintf("%s:%d", sessionName, windowIdx)

	// Clear the pane's screen buffer and resize to match attached clients.
	// send-keys C-l clears the screen (equivalent to "clear" in most shells/TUIs).
	// Many TUI apps (Claude, Codex, etc.) redraw their UI on SIGWINCH/clear.
	//
	// This sends INPUT to whatever is running in the pane, so it belongs only
	// on the Refresh button, where the user has asked for it. Not all readers
	// treat Ctrl-L as a screen clear — an agent prompt takes it as text, and
	// Claude Code turned it into a stray "/clear" in the composer. Automatic
	// callers must use RedrawWindow() instead.
	// Always sent here, unlike the automatic path: the button exists precisely
	// for when the pane looks wrong, so suppressing it would defeat the only
	// manual recovery there is. Pressing it twice is the user's choice.
	ctx, cancel := context.WithTimeout(a.lifecycleContext(), session.TmuxCommandTimeout)
	defer cancel()
	_ = runBoundedTmuxCommand(ctx, "send-keys", "-t", target, "C-l")
	_ = runBoundedTmuxCommand(ctx, "resize-window", "-t", target, "-A")
	_ = session.RefreshSessionClientsContext(ctx, sessionName)

	return nil
}

// RedrawWindow repaints a window without sending it any input.
//
// The automatic counterpart to RefreshWindow: it re-announces the size and asks
// the multiplexer to repaint, but never injects keystrokes into a running
// agent. It cannot make a bottom-aligned TUI lay itself out again — only the
// program can do that, and asking it costs a keystroke — so a pane may stay
// visually offset until something else prompts a redraw. That is the right
// trade for something that runs on its own: a cosmetic offset is recoverable,
// text typed into an agent's prompt is not.
func (a *App) RedrawWindow(sessionID string, windowIdx int, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	inst, err := a.storage.GetInstance(sessionID)
	if err != nil {
		return err
	}

	// Nothing to do for a pane on a server, and it is worth returning before
	// asking whether the session is alive.
	//
	// This is called by an idle repaint timer, not by the user, and it holds
	// the mutation lock that every other mutating method waits on. The work
	// below is local-only — resize-window and refresh-client against this
	// computer's multiplexer — so for a remote pane it achieved nothing while
	// paying a remote round trip for the liveness check, on a timer. A remote
	// terminal is resized over its own SSH channel instead.
	if inst.ServerForWindow(windowIdx) != "" {
		return nil
	}
	if !inst.IsAlive() {
		return fmt.Errorf("error.sessionNotRunning")
	}

	sessionName := inst.TmuxSessionName()
	target := fmt.Sprintf("%s:%d", sessionName, windowIdx)

	ctx, cancel := context.WithTimeout(a.lifecycleContext(), session.TmuxCommandTimeout)
	defer cancel()
	_ = runBoundedTmuxCommand(ctx, "resize-window", "-t", target, "-A")
	_ = session.RefreshSessionClientsContext(ctx, sessionName)

	return nil
}

// OpenFolder shows a directory in the desktop's file manager.
//
// Takes a path rather than a session id because the caller is the status bar,
// which shows the TAB's directory resolved live from the pane: a tab can be
// opened in its own directory, and the pane may have been cd-ed elsewhere
// since. The session's own path would be the wrong one in both cases.
func (a *App) OpenFolder(path string) error {
	return session.OpenInFileManager(path)
}

// ============================================================================
// Diff View
// ============================================================================

// DiffData contains diff info
type DiffData struct {
	Content string `json:"content"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
}

// GetSessionDiff returns git diff since session start
func (a *App) GetSessionDiff(id string, windowIdx int, expectedRoot string) (*DiffData, error) {
	inst, err := a.browseInstance(id, windowIdx)
	if err != nil {
		return nil, err
	}
	resolvedRoot, err := validateDiffRoot(inst, expectedRoot)
	if err != nil {
		return nil, err
	}
	inst.BrowseRoot = resolvedRoot

	diff := inst.GetSessionDiff()
	return &DiffData{
		Content: diff.Content,
		Added:   diff.Added,
		Removed: diff.Removed,
	}, nil
}

// GetFullDiff returns full uncommitted diff for path
func (a *App) GetFullDiff(id string, windowIdx int, expectedRoot string) (*DiffData, error) {
	inst, err := a.browseInstance(id, windowIdx)
	if err != nil {
		return nil, err
	}
	resolvedRoot, err := validateDiffRoot(inst, expectedRoot)
	if err != nil {
		return nil, err
	}
	inst.BrowseRoot = resolvedRoot

	diff := inst.GetFullDiff()
	return &DiffData{
		Content: diff.Content,
		Added:   diff.Added,
		Removed: diff.Removed,
	}, nil
}

// GetSessionDiffFiles returns the per-file diff since the session started.
func (a *App) GetSessionDiffFiles(id string, windowIdx int, expectedRoot string) ([]session.DiffFile, error) {
	inst, err := a.browseInstance(id, windowIdx)
	if err != nil {
		return nil, err
	}
	resolvedRoot, err := validateDiffRoot(inst, expectedRoot)
	if err != nil {
		return nil, err
	}
	inst.BrowseRoot = resolvedRoot
	return inst.GetSessionDiffFiles()
}

// GetFullDiffFiles returns the per-file uncommitted diff.
func (a *App) GetFullDiffFiles(id string, windowIdx int, expectedRoot string) ([]session.DiffFile, error) {
	inst, err := a.browseInstance(id, windowIdx)
	if err != nil {
		return nil, err
	}
	resolvedRoot, err := validateDiffRoot(inst, expectedRoot)
	if err != nil {
		return nil, err
	}
	inst.BrowseRoot = resolvedRoot
	return inst.GetFullDiffFiles()
}

// PatternRefreshResult is what the Settings dialog shows after a manual check.
type PatternRefreshResult struct {
	Version int  `json:"version"`
	Updated bool `json:"updated"`
}

// RefreshDetectionPatterns fetches the activity-detection patterns now.
//
// The background refresh runs at most once a day, which is right for something
// nobody asked for but wrong when a fix has just been published and the user
// wants it. Reports the version in force afterwards, and whether it changed, so
// "already up to date" and "updated to 4" are distinguishable — otherwise a
// working check and a silently failing one look the same.
func (a *App) RefreshDetectionPatterns() (*PatternRefreshResult, error) {
	version, updated, err := session.ForceRefreshPatterns()
	if err != nil {
		return nil, err
	}
	return &PatternRefreshResult{Version: version, Updated: updated}, nil
}

// DetectionPatternsVersion reports the pattern version in force.
func (a *App) DetectionPatternsVersion() int {
	return session.PatternsVersion()
}

// GetSessionDiffFileList lists files changed since the session started, without
// their contents.
//
// The diff view lists first and loads a file when it is opened. Fetching every
// file's hunks up front is what made the view unusable while something was
// writing a lot of files — a build dropping its output into the tree produced a
// diff the webview never finished rendering. Listing costs the same whatever
// the files contain.
func (a *App) GetSessionDiffFileList(id string, windowIdx int, expectedRoot string) ([]session.DiffFileSummary, error) {
	inst, err := a.browseInstance(id, windowIdx)
	if err != nil {
		return nil, err
	}
	resolvedRoot, err := validateDiffRoot(inst, expectedRoot)
	if err != nil {
		return nil, err
	}
	inst.BrowseRoot = resolvedRoot
	return inst.GetSessionDiffFileList()
}

// GetFullDiffFileList lists files with uncommitted changes, without contents.
func (a *App) GetFullDiffFileList(id string, windowIdx int, expectedRoot string) ([]session.DiffFileSummary, error) {
	inst, err := a.browseInstance(id, windowIdx)
	if err != nil {
		return nil, err
	}
	resolvedRoot, err := validateDiffRoot(inst, expectedRoot)
	if err != nil {
		return nil, err
	}
	inst.BrowseRoot = resolvedRoot
	return inst.GetFullDiffFileList()
}

// GetSessionDiffForFile returns one file's diff since the session started.
//
// wholeFile asks for the whole file around the changes, for the view that shows
// a change in the context of the file it lives in.
func (a *App) GetSessionDiffForFile(id, path string, wholeFile bool, windowIdx int, expectedRoot string) (*session.DiffFile, error) {
	inst, err := a.browseInstance(id, windowIdx)
	if err != nil {
		return nil, err
	}
	resolvedRoot, err := validateDiffRoot(inst, expectedRoot)
	if err != nil {
		return nil, err
	}
	inst.BrowseRoot = resolvedRoot
	return inst.GetSessionDiffForFile(path, wholeFile)
}

// GetFullDiffForFile returns one file's uncommitted diff.
func (a *App) GetFullDiffForFile(id, path string, wholeFile bool, windowIdx int, expectedRoot string) (*session.DiffFile, error) {
	inst, err := a.browseInstance(id, windowIdx)
	if err != nil {
		return nil, err
	}
	resolvedRoot, err := validateDiffRoot(inst, expectedRoot)
	if err != nil {
		return nil, err
	}
	inst.BrowseRoot = resolvedRoot
	return inst.GetFullDiffForFile(path, wholeFile)
}

// RevertDiffFile discards every pending change to one file.
func (a *App) RevertDiffFile(id, path string, sessionScope bool, windowIdx int, expectedRoot, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	inst, err := a.browseInstance(id, windowIdx)
	if err != nil {
		return err
	}
	resolvedRoot, err := validateDiffRoot(inst, expectedRoot)
	if err != nil {
		return err
	}
	inst.BrowseRoot = resolvedRoot
	baseRef := ""
	if sessionScope {
		baseRef = inst.BaseCommitSHA
	}
	return inst.RevertFile(path, baseRef)
}

// RevertDiffHunk undoes a single change block. The patch is the text the UI
// displayed, so a file that moved on since makes git refuse instead of
// reverting something the user never saw.
func (a *App) RevertDiffHunk(id, patch string, windowIdx int, expectedRoot, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	inst, err := a.browseInstance(id, windowIdx)
	if err != nil {
		return err
	}
	resolvedRoot, err := validateDiffRoot(inst, expectedRoot)
	if err != nil {
		return err
	}
	inst.BrowseRoot = resolvedRoot
	return inst.RevertHunk(patch)
}

func validateDiffRoot(inst *session.Instance, expectedRoot string) (string, error) {
	return validateRootSnapshot(inst, expectedRoot, "the tab working directory changed; reopen the diff")
}

// ============================================================================
// File Browser
// ============================================================================

// ListSessionDirectory lists one directory inside a session's working
// directory. The path is relative to that directory; "" lists its root. Paths
// that would escape the tree are rejected in session.Instance.
//
// Not named BrowseDirectory: that is already the native directory picker.
// TabIsGitRepo reports whether the given tab's directory is inside a git
// repository.
//
// Per tab rather than per session: a tab can be opened in a directory of its
// own, and one session can hold tabs in a repository and outside one. The
// session-wide IsGitRepo answers for the session path only, which is what the
// diff button used to consult — so it offered a diff on a tab that has none,
// and withheld it from a tab that does.
func (a *App) TabIsGitRepo(id string, windowIdx int) bool {
	inst, err := a.browseInstance(id, windowIdx)
	if err != nil {
		return false
	}
	// Asked to decide whether the diff can be opened, so it asks about the
	// folder the diff would show: a session in a folder of several
	// repositories is not one itself, but the one chosen for its diff is.
	if inst.DiffRoot != "" {
		inst.BrowseRoot = inst.DiffRoot
	}
	return inst.IsGitRepo()
}

// browseInstance loads a session with its file browser pointed at the given
// tab's directory.
//
// A tab can be opened in a directory of its own, and its pane may have been
// cd-ed elsewhere since — GetTabWorkingDirectory resolves both. Without this
// the files view showed the session's own tree whichever tab you were on.
//
// windowIdx < 0 means "the session itself", for callers with no tab in hand.
func (a *App) browseInstance(id string, windowIdx int) (*session.Instance, error) {
	inst, err := a.storage.GetInstance(id)
	if err != nil {
		return nil, err
	}
	if windowIdx >= 0 {
		if dir := a.GetTabWorkingDirectory(id, windowIdx); dir != "" {
			inst.BrowseRoot = dir
		}
		inst.DiffRoot = diffDirFor(inst, windowIdx)
		// Only the tab's own: a tab closed since has none, not the session's.
		if linked := inst.LinkedDirsFor(windowIdx); len(linked) > 0 && a.tabExists(inst, windowIdx) {
			inst.LinkedRoots = linked
		}
	}
	return inst, nil
}

func (a *App) ListSessionDirectory(id, path string, windowIdx int, expectedRoot string) (*session.BrowseListing, error) {
	inst, err := a.browseInstance(id, windowIdx)
	if err != nil {
		return nil, err
	}
	isRoot := path == "" || filepath.Clean(filepath.FromSlash(path)) == "."
	if !isRoot || expectedRoot != "" {
		resolvedRoot, err := validateBrowseRoot(inst, expectedRoot)
		if err != nil {
			return nil, err
		}
		inst.BrowseRoot = resolvedRoot
	}
	return inst.ListDirectory(path)
}

// ReadSessionDirectoryFile returns one file's contents for display. Read-only:
// there is no counterpart that writes.
//
// The long name avoids ReadSessionFile, which already means "open the session
// export the user picked".
func (a *App) ReadSessionDirectoryFile(id, path string, windowIdx int, expectedRoot string) (*session.BrowseFile, error) {
	inst, err := a.browseInstance(id, windowIdx)
	if err != nil {
		return nil, err
	}
	resolvedRoot, err := validateBrowseRoot(inst, expectedRoot)
	if err != nil {
		return nil, err
	}
	inst.BrowseRoot = resolvedRoot
	return inst.ReadFileForBrowse(path)
}

// ReadSessionImage returns an image of the browsed directory as a data URL,
// for a Markdown file shown rendered in the Files view. Read-only, and held to
// the same directory as ReadSessionDirectoryFile.
func (a *App) ReadSessionImage(id, path string, windowIdx int, expectedRoot string) (string, error) {
	inst, err := a.browseInstance(id, windowIdx)
	if err != nil {
		return "", err
	}
	resolvedRoot, err := validateBrowseRoot(inst, expectedRoot)
	if err != nil {
		return "", err
	}
	inst.BrowseRoot = resolvedRoot
	return inst.ReadImageForBrowse(path)
}

// OpenSessionFileForEdit returns a file decomposed into editable text plus the
// byte-layout details the editor cannot represent (BOM, line-ending convention,
// trailing newline), which are handed straight back to SaveSessionFileEdit so an
// unmodified file saves byte-identically.
func (a *App) OpenSessionFileForEdit(id, path string, windowIdx int, expectedRoot string) (*session.EditableFile, error) {
	inst, err := a.browseInstance(id, windowIdx)
	if err != nil {
		return nil, err
	}
	resolvedRoot, err := validateBrowseRoot(inst, expectedRoot)
	if err != nil {
		return nil, err
	}
	inst.BrowseRoot = resolvedRoot
	return inst.ReadFileForEdit(path)
}

// SaveFileEditResult is what a save attempt reports back.
//
// A conflict is NOT returned as an error: Wails flattens errors to a string, and
// the UI has to tell "someone else changed this file" apart from every other
// failure in order to offer overwrite/reload/keep-editing instead of a message.
type SaveFileEditResult struct {
	// Saved is false when Conflict is set; the file on disk was not touched.
	Saved bool `json:"saved"`
	// Conflict is "", "modified" or "deleted".
	Conflict string `json:"conflict,omitempty"`
	// File carries the new version and shape after a successful save, so the
	// editor can keep going without re-reading.
	File *session.EditableFile `json:"file,omitempty"`
}

// SaveSessionFileEdit writes edited text back to a file in the session's working
// directory.
//
// Gated on the project lock for the same reason terminal attaches are: a second
// application instance holding no lock must not write into a project another
// instance owns.
func (a *App) SaveSessionFileEdit(id, path, text string, shape session.FileShape, version string, overwrite bool, windowIdx int, expectedRoot, expectedProjectID string) (*SaveFileEditResult, error) {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return nil, err
	}
	defer done()
	inst, err := a.browseInstance(id, windowIdx)
	if err != nil {
		return nil, err
	}
	resolvedRoot, err := validateBrowseRoot(inst, expectedRoot)
	if err != nil {
		return nil, err
	}
	// Save through the already-resolved snapshot, not through a configured
	// symlink that could be retargeted after validation.
	inst.BrowseRoot = resolvedRoot
	saved, err := inst.SaveFileForEdit(path, text, shape, version, overwrite)
	if err != nil {
		var conflict *session.SaveConflictError
		if errors.As(err, &conflict) {
			return &SaveFileEditResult{Conflict: conflict.Kind}, nil
		}
		return nil, err
	}
	return &SaveFileEditResult{Saved: true, File: saved}, nil
}

// validateBrowseRoot makes a relative edit target stable across terminal cwd
// changes. Version checking protects one file's bytes; it cannot distinguish
// two different roots that both contain the same relative path, and overwrite
// intentionally bypasses that check. Root identity therefore fails closed.
func validateBrowseRoot(inst *session.Instance, expectedRoot string) (string, error) {
	return validateRootSnapshot(inst, expectedRoot, "the tab working directory changed; reopen the file")
}

func validateRootSnapshot(inst *session.Instance, expectedRoot, message string) (string, error) {
	actualRoot := inst.Path
	if inst.BrowseRoot != "" {
		actualRoot = inst.BrowseRoot
	}
	if resolved, ok := sameRoot(actualRoot, expectedRoot); ok {
		return resolved, nil
	}
	// The diff and the git history show the session's diff folder instead of
	// the tab's directory, when one is set; a request made from them names it.
	if inst.DiffRoot != "" {
		if resolved, ok := sameRoot(inst.DiffRoot, expectedRoot); ok {
			return resolved, nil
		}
	}
	// And a folder linked to the tab, from the linked folders' window.
	for _, linked := range inst.LinkedRoots {
		if resolved, ok := sameRoot(linked, expectedRoot); ok {
			return resolved, nil
		}
	}
	return "", fmt.Errorf("%s", message)
}

// sameRoot reports whether two paths name the same directory, through any
// symlinks, and returns it resolved.
func sameRoot(actualRoot, expectedRoot string) (string, bool) {
	if expectedRoot == "" || actualRoot == "" {
		return "", false
	}
	actualAbs, actualErr := filepath.Abs(actualRoot)
	expectedAbs, expectedErr := filepath.Abs(expectedRoot)
	if actualErr != nil || expectedErr != nil {
		return "", false
	}
	actualResolved, actualResolveErr := filepath.EvalSymlinks(actualAbs)
	expectedResolved, expectedResolveErr := filepath.EvalSymlinks(expectedAbs)
	if actualResolveErr != nil || expectedResolveErr != nil || session.CanonicalProjectPath(actualResolved) != session.CanonicalProjectPath(expectedResolved) {
		return "", false
	}
	return actualResolved, true
}

// ============================================================================
// Global History Search
// ============================================================================

// HistoryEntryInfo represents history entry for frontend
type HistoryEntryInfo struct {
	ID        string `json:"id"`
	Agent     string `json:"agent"`
	Content   string `json:"content"`
	SessionID string `json:"sessionId"`
	Score     int    `json:"score"`
	// Kind is "note" for a note — a session's, a tab's or the project's own —
	// and empty for a conversation.
	// The fields below it describe notes only; for a note, SessionID is the
	// ASMGR session, not an agent's conversation ID, and empty for the
	// project's note (NoteScope "project").
	Kind        string `json:"kind,omitempty"`
	SessionName string `json:"sessionName,omitempty"`
	NoteScope   string `json:"noteScope,omitempty"`
	TabID       string `json:"tabId,omitempty"`
	TabName     string `json:"tabName,omitempty"`
	WindowIdx   int    `json:"windowIdx"`
	// Which page of the note matched, and how many pages the note has, so an
	// untitled page can be named the way the notes view names it.
	PageID    string `json:"pageId,omitempty"`
	PageTitle string `json:"pageTitle,omitempty"`
	PageIndex int    `json:"pageIndex,omitempty"`
	PageCount int    `json:"pageCount,omitempty"`
}

// historyKindNote marks a global search result that is a note.
const historyKindNote = "note"

// InitHistorySearch initializes history search index
func (a *App) InitHistorySearch() error {
	a.projectGate.Mu.RLock()
	defer a.projectGate.Mu.RUnlock()
	a.historyMu.Lock()
	defer a.historyMu.Unlock()
	return a.initHistorySearchLocked()
}

func (a *App) initHistorySearchLocked() error {
	instances, _, err := a.storage.LoadAll()
	if err != nil {
		return err
	}

	index := session.NewHistoryIndex()
	index.SetInstances(instances)
	if err := index.Load(); err != nil {
		return err
	}
	a.historyIndex = index
	return nil
}

// GlobalSearch searches history
func (a *App) GlobalSearch(query string) ([]HistoryEntryInfo, error) {
	a.projectGate.Mu.RLock()
	defer a.projectGate.Mu.RUnlock()
	if len(query) > 1024 {
		return nil, fmt.Errorf("search query is too long")
	}
	a.historyMu.Lock()
	if a.historyIndex == nil {
		if err := a.initHistorySearchLocked(); err != nil {
			a.historyMu.Unlock()
			return nil, err
		}
	}
	index := a.historyIndex
	a.historyMu.Unlock()

	results, historyFuzzy := index.SearchWithMode(query)

	// Notes are read from storage on every query rather than indexed: they are
	// small, change all the time, and a stale copy would find text the user
	// has since deleted. Only the active project's notes — its sessions' and
	// its own — as for the histories, whose index is dropped on every project
	// switch.
	notes, err := a.storage.LoadNoteSources()
	if err != nil {
		return nil, err
	}
	return mergeSearchResults(results, historyFuzzy, notes, query), nil
}

// mergeSearchResults puts the note hits for query beside the history results.
func mergeSearchResults(results []session.HistoryEntry, historyFuzzy bool, sources session.NoteSources, query string) []HistoryEntryInfo {
	notes := session.SearchNotes(sources, query)
	// One corpus, one rule: guesses only when nothing contains the query. The
	// history index applies it within itself; across the two, an exact note
	// hit must not sit beside fuzzy history guesses, nor the other way round.
	if len(notes) > 0 && historyFuzzy {
		results = nil
	} else if len(notes) == 0 && (len(results) == 0 || historyFuzzy) {
		notes = session.FuzzySearchNotes(sources, query)
	}

	// Notes first: there are few of them, they are the user's own words, and
	// among two hundred conversation hits they would otherwise be lost.
	infos := make([]HistoryEntryInfo, 0, len(notes)+len(results))
	for _, n := range notes {
		infos = append(infos, noteEntryInfo(n))
	}
	for _, r := range results {
		infos = append(infos, HistoryEntryInfo{
			ID:        r.ID,
			Agent:     string(r.Agent),
			Content:   r.Snippet,
			SessionID: r.SessionID,
			Score:     r.Score,
		})
	}
	return infos
}

func noteEntryInfo(n session.NoteMatch) HistoryEntryInfo {
	return HistoryEntryInfo{
		ID:          n.ID(),
		Content:     n.Snippet,
		SessionID:   n.SessionID,
		Kind:        historyKindNote,
		SessionName: n.SessionName,
		NoteScope:   string(n.Scope),
		TabID:       n.TabID,
		TabName:     n.TabName,
		WindowIdx:   n.WindowIndex,
		PageID:      n.PageID,
		PageTitle:   n.PageTitle,
		PageIndex:   n.PageIndex,
		PageCount:   n.PageCount,
	}
}

// GetHistoryPreview loads conversation preview
func (a *App) GetHistoryPreview(entryID string) (string, error) {
	a.projectGate.Mu.RLock()
	defer a.projectGate.Mu.RUnlock()
	if session.IsNoteResultID(entryID) {
		// Read now, not from the search: the note may have been edited since.
		sources, err := a.storage.LoadNoteSources()
		if err != nil {
			return "", err
		}
		note, ok := session.FindNote(sources, entryID)
		if !ok {
			return "", fmt.Errorf("note is no longer available")
		}
		return note.Text, nil
	}
	a.historyMu.Lock()
	index := a.historyIndex
	a.historyMu.Unlock()
	if index == nil {
		return "", fmt.Errorf("history index is not loaded")
	}
	entry, ok := index.GetEntry(entryID)
	if !ok {
		return "", fmt.Errorf("history entry is no longer available")
	}
	messages, err := entry.LoadConversation()
	if err != nil {
		return "", err
	}

	// Format messages as string
	var result strings.Builder
	for _, msg := range messages {
		if result.Len()+len(msg.Role)+len(msg.Content)+6 > 4<<20 {
			return "", fmt.Errorf("conversation preview is too large")
		}
		result.WriteString("[")
		result.WriteString(msg.Role)
		result.WriteString("]: ")
		result.WriteString(msg.Content)
		result.WriteString("\n\n")
	}
	return result.String(), nil
}

// ============================================================================
// Resume Sessions
// ============================================================================

// AgentSessionInfo represents an agent session for resume
type AgentSessionInfo struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
	Path        string `json:"path"`
	Timestamp   string `json:"timestamp"`
}

// GetResumeSessions returns available sessions for resume
func (a *App) GetResumeSessions(agent string, path string) ([]AgentSessionInfo, error) {
	var sessions []session.AgentSession
	var err error

	switch session.AgentType(agent) {
	case session.AgentClaude:
		sessions, err = session.ListAgentSessionsByHistory(path)
	case session.AgentGemini:
		sessions, err = session.ListGeminiSessions(path)
	case session.AgentCodex:
		sessions, err = session.ListCodexSessions(path)
	case session.AgentCursor:
		sessions, err = session.ListCursorSessions(path)
	case session.AgentAntigravity:
		sessions, err = session.ListAntigravitySessions(path)
	case session.AgentOpenCode:
		sessions, err = session.ListOpenCodeSessions(path)
	case session.AgentAmazonQ:
		sessions, err = session.ListAmazonQSessions(path)
	default:
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	return resumeSessionInfos(sessions, path), nil
}

// GetResumeSessionsOn lists the conversations a new tab could resume, on the
// machine that tab would run on.
//
// serverID empty reads this computer and is exactly GetResumeSessions. A tab
// placed on a server keeps its conversations there, so offering this machine's
// would list conversations that tab could never resume.
//
// Claude, Codex, Cursor, OpenCode and Gemini can be read on a server. The
// remaining two cannot and answer with an empty list: Antigravity keeps a
// SQLite database that would have to be copied across to be read, and Amazon Q
// records no list at all — it resumes the last conversation for a directory
// without being told which.
func (a *App) GetResumeSessionsOn(sessionID string, serverID string, agent string, path string) ([]AgentSessionInfo, error) {
	if serverID == "" {
		return a.GetResumeSessions(agent, path)
	}

	// Connect first if this server has no route yet: the dialog may be the
	// first thing to reach it, and a listing that fails because nothing had
	// dialled would look like a server with no conversations.
	if _, err := a.connectionFor(serverID); err != nil {
		return nil, err
	}

	sessions, err := session.ListAgentSessionsOn(
		sessionID, serverID, session.AgentType(agent), path)
	if err != nil {
		return nil, err
	}
	return resumeSessionInfos(sessions, path), nil
}

func resumeSessionInfos(sessions []session.AgentSession, path string) []AgentSessionInfo {
	result := make([]AgentSessionInfo, len(sessions))
	for i, s := range sessions {
		result[i] = AgentSessionInfo{
			ID:          s.SessionID,
			DisplayName: resumeSessionDisplayName(s),
			Path:        path,
			Timestamp:   s.UpdatedAt.Format("2006-01-02 15:04"),
		}
	}
	return result
}

func resumeSessionDisplayName(s session.AgentSession) string {
	if s.FirstPrompt != "" {
		if len(s.FirstPrompt) > 50 {
			return s.FirstPrompt[:50] + "..."
		}
		return s.FirstPrompt
	}
	if len(s.SessionID) > 8 {
		return s.SessionID[:8] + "..."
	}
	return s.SessionID
}

// ============================================================================
// Settings
// ============================================================================

// lastUsedIfUnset names the stored empty value of a view default: "last",
// open on whatever was used last.
func lastUsedIfUnset(value string) string {
	if value == "" {
		return "last"
	}
	return value
}

// storedViewDefault keeps one of the allowed fixed values and stores anything
// else — "last" included — as empty, which is "the one used last".
func storedViewDefault(value string, allowed ...string) string {
	for _, option := range allowed {
		if value == option {
			return value
		}
	}
	return ""
}

// storedActiveWithinDays keeps the sidebar's activity window to the choices
// its menu offers. Anything else — a hand-edited config, a value from a later
// version — means no window, so no session is hidden by a filter the menu
// cannot show as on or turn off.
func storedActiveWithinDays(days int) int {
	switch days {
	case 1, 7, 30:
		return days
	}
	return 0
}

// SettingsInfo represents settings for frontend
type SettingsInfo struct {
	CompactList     bool `json:"compactList"`
	HideStatusLines bool `json:"hideStatusLines"`
	ShowAgentIcons  bool `json:"showAgentIcons"`
	// Usage rings; see session.Settings for why these gate the fetching too.
	ShowClaudeFiveHourRing    bool     `json:"showClaudeFiveHourRing"`
	ShowClaudeSevenDayRing    bool     `json:"showClaudeSevenDayRing"`
	ShowCodexUsageRing        bool     `json:"showCodexUsageRing"`
	ShowGeminiUsageRing       bool     `json:"showGeminiUsageRing"`
	SortByActivity            bool     `json:"sortByActivity"`
	SidebarHideInactive       bool     `json:"sidebarHideInactive"`
	SidebarActiveWithinDays   int      `json:"sidebarActiveWithinDays"`
	FavoritesCollapsed        bool     `json:"favoritesCollapsed"`
	DictationSendWithoutEnter bool     `json:"dictationSendWithoutEnter"`
	CodexUseDaemon            bool     `json:"codexUseDaemon"`
	HideYoloBadge             bool     `json:"hideYoloBadge"`
	ShowUpdateBadge           bool     `json:"showUpdateBadge"`
	HideTabUpdateBadge        bool     `json:"hideTabUpdateBadge"`
	ShowResumeBadge           bool     `json:"showResumeBadge"`
	HideRemoteBadge           bool     `json:"hideRemoteBadge"`
	SplitView                 bool     `json:"splitView"`
	MarkedSessionID           string   `json:"markedSessionId"`
	LastSessionID             string   `json:"lastSessionId"`
	MarkedWindowIdx           int      `json:"markedWindowIdx"`
	Language                  string   `json:"language"`
	UITheme                   string   `json:"uiTheme"`
	UIAccent                  string   `json:"uiAccent"`
	UIBackground              string   `json:"uiBackground"`
	UIBackgroundColor         string   `json:"uiBackgroundColor"`
	NotesBackground           string   `json:"notesBackground"`
	NotesBackgroundColor      string   `json:"notesBackgroundColor"`
	NotesText                 string   `json:"notesText"`
	NotesTextColor            string   `json:"notesTextColor"`
	TerminalRenderer          string   `json:"terminalRenderer"`
	TerminalCopyMode          string   `json:"terminalCopyMode"`
	TerminalCopyKeepLayout    bool     `json:"terminalCopyKeepLayout"`
	TerminalCopyCleanAgents   []string `json:"terminalCopyCleanAgents"`
	QuitStopsSessions         string   `json:"quitStopsSessions"`
	StatusModelDisplay        string   `json:"statusModelDisplay"`
	StatusHideEffort          bool     `json:"statusHideEffort"`
	GitHubPlacement           string   `json:"githubPlacement"`
	GitHubHideCounts          bool     `json:"githubHideCounts"`
	GitHubSessionCounts       string   `json:"githubSessionCounts"`
	GitHubPlainIssues         bool     `json:"githubPlainIssues"`
	GitHubIssueCount          string   `json:"githubIssueCount"`
	GitHubPrCount             string   `json:"githubPrCount"`
	GitHubHideReviews         bool     `json:"githubHideReviews"`
	// GitHubRepoCounts: per repository; nil in a save is a save that did not mention it.
	GitHubRepoCounts map[string]GitHubRepoCounting `json:"githubRepoCounts"`
	// GitHubWatch: the app's, not the project's (storage.GitHubWatches); read only
	// here, SetGitHubWatch changes it, a save leaves it be.
	GitHubWatch        map[string]GitHubWatch `json:"githubWatch"`
	TerminalFontFamily string                 `json:"terminalFontFamily"`
	TerminalShell      string                 `json:"terminalShell"`
	// ShellChoices is what this platform offers for TerminalShell. Supplied by
	// the backend because the answer is platform-specific and the frontend has
	// no way to know which platform it is running on.
	ShellChoices       []session.ShellChoice `json:"shellChoices"`
	GitBranchDisplay   string                `json:"gitBranchDisplay"`
	NotesDefaultScope  string                `json:"notesDefaultScope"`
	TasksDefaultFilter string                `json:"tasksDefaultFilter"`
	DiffFlatFileList   bool                  `json:"diffFlatFileList"`
	TrashRetentionDays int                   `json:"trashRetentionDays"`
	// CheckpointAutoPruneDays: 0 is off; see session.Settings.
	CheckpointAutoPruneDays int    `json:"checkpointAutoPruneDays"`
	TaskMasterEnabled       bool   `json:"taskMasterEnabled"`
	RestoreLastSession      bool   `json:"restoreLastSession"`
	RestartReopen           string `json:"restartReopen"`
	TerminalFontSize        int    `json:"terminalFontSize"`
	AgentFontSize           int    `json:"agentFontSize"`
	HideViewBar             bool   `json:"hideViewBar"`
	AgentHideViewBar        bool   `json:"agentHideViewBar"`
	HideStatusBar           bool   `json:"hideStatusBar"`
	AgentHideStatusBar      bool   `json:"agentHideStatusBar"`
	NotifyOnWaiting         bool   `json:"notifyOnWaiting"`
	NotifyDesktop           bool   `json:"notifyDesktop"`
	NotifyNtfy              bool   `json:"notifyNtfy"`
	NtfyURL                 string `json:"ntfyUrl"`
	ExternalEditor          string `json:"externalEditor"`
	TerminalTheme           string `json:"terminalTheme"`
	AgentDefaultTheme       string `json:"agentDefaultTheme"`
	// ShortcutOverrides holds only the shortcuts the user has rebound, keyed by
	// shortcut id. Passed through untouched: the frontend owns what a binding
	// looks like, because that is where key events are matched.
	ShortcutOverrides map[string]any         `json:"shortcutOverrides"`
	DiffAboveHeight   int                    `json:"diffAboveHeight"`
	DictationBuffer   *session.PanelGeometry `json:"dictationBuffer"`
	DiffSideBySide    bool                   `json:"diffSideBySide"`
	DiffHunksOnly     bool                   `json:"diffHunksOnly"`
	DiffLastFile      map[string]string      `json:"diffLastFile"`
	// NewFolderBase: see session.Settings.
	NewFolderBase string `json:"newFolderBase"`
	// Per-agent-type palette overrides ("claude" → "dracula", …) and the
	// user-defined palette used when a theme id is "custom".
	AgentTerminalThemes  map[string]string             `json:"agentTerminalThemes"`
	CustomTerminalThemes []session.CustomTerminalTheme `json:"customTerminalThemes"`

	// ViewOrder is the view bar's order for every tab without one of its own.
	ViewOrder []string `json:"viewOrder"`
	// ViewOrderDrag is what dragging a view changes: "global", "tab" or ""
	// (ask).
	ViewOrderDrag string `json:"viewOrderDrag"`
}

// GetSettings returns UI settings
func (a *App) GetSettings() (*SettingsInfo, error) {
	_, _, settings, err := a.storage.LoadAllWithSettings()
	if err != nil {
		return nil, err
	}
	if settings == nil {
		settings = &session.Settings{}
	}
	// The subscriptions are the app's: the same whichever project is open. One that
	// cannot be read does not keep the rest of the settings from the window.
	githubWatches, err := a.storage.GitHubWatches()
	if err != nil {
		log.Printf("[github-watch] could not read the subscriptions: %v", err)
	}

	// Language fallback so the i18n loader doesn't see an empty string.
	lang := settings.Language
	if lang == "" {
		lang = "en"
	}

	// Leave the renderer empty when unset, so the frontend can apply its own
	// per-platform default (defaultTerminalRenderer): DOM on macOS/Windows,
	// where the canvas renderer drops accented characters and box drawing, and
	// canvas on Linux. Defaulting to "canvas" here overrode that for every
	// fresh install on the platforms that must not have it.
	renderer := settings.TerminalRenderer

	// Copying stays opt-in behind Shift unless asked otherwise: a plain drag
	// copying by itself surprises people who only meant to highlight something.
	copyMode := settings.TerminalCopyMode
	if copyMode == "" {
		copyMode = "shift"
	}

	// The branch reads best next to the session name, so that's the default.
	branchDisplay := settings.GitBranchDisplay
	if branchDisplay == "" {
		branchDisplay = "header"
	}

	// Default the terminal palette to the app's own scheme if unset.
	theme := settings.TerminalTheme
	if theme == "" {
		theme = "asmgr"
	}

	// The agent side has its own default, independent of the terminal one.
	agentTheme := settings.AgentDefaultTheme
	if agentTheme == "" {
		agentTheme = "asmgr"
	}

	// Migrate the legacy single custom palette into the named list so old
	// configs keep their colours after the multi-palette change.
	customThemes := settings.CustomTerminalThemes
	if len(customThemes) == 0 && len(settings.CustomTerminalTheme) > 0 {
		customThemes = []session.CustomTerminalTheme{{
			ID:     "custom:1",
			Name:   "Custom",
			Colors: settings.CustomTerminalTheme,
		}}
	}

	return &SettingsInfo{
		CompactList:               settings.CompactList,
		HideStatusLines:           settings.HideStatusLines,
		ShowAgentIcons:            settings.ShowAgentIcons,
		ShowClaudeFiveHourRing:    settings.ShowClaudeFiveHourRing,
		ShowClaudeSevenDayRing:    settings.ShowClaudeSevenDayRing,
		ShowCodexUsageRing:        settings.ShowCodexUsageRing,
		ShowGeminiUsageRing:       settings.ShowGeminiUsageRing,
		SortByActivity:            settings.SortByActivity,
		SidebarHideInactive:       settings.SidebarHideInactive,
		SidebarActiveWithinDays:   storedActiveWithinDays(settings.SidebarActiveWithinDays),
		FavoritesCollapsed:        settings.FavoritesCollapsed,
		DictationSendWithoutEnter: settings.DictationSendWithoutEnter,
		CodexUseDaemon:            settings.CodexUseDaemon,
		HideYoloBadge:             settings.HideYoloBadge,
		ShowUpdateBadge:           settings.ShowUpdateBadge,
		HideTabUpdateBadge:        settings.HideTabUpdateBadge,
		ShowResumeBadge:           settings.ShowResumeBadge,
		HideRemoteBadge:           settings.HideRemoteBadge,
		SplitView:                 settings.SplitView,
		MarkedSessionID:           settings.MarkedSessionID,
		LastSessionID:             settings.LastSessionID,
		MarkedWindowIdx:           settings.MarkedWindowIdx,
		Language:                  lang,
		UITheme:                   settings.UITheme,
		UIAccent:                  settings.UIAccent,
		UIBackground:              settings.UIBackground,
		UIBackgroundColor:         settings.UIBackgroundColor,
		NotesBackground:           settings.NotesBackground,
		NotesBackgroundColor:      settings.NotesBackgroundColor,
		NotesText:                 settings.NotesText,
		NotesTextColor:            settings.NotesTextColor,
		TerminalRenderer:          renderer,
		TerminalShell:             settings.TerminalShell,
		ShellChoices:              session.ShellChoices(),
		TerminalCopyMode:          copyMode,
		TerminalCopyKeepLayout:    settings.TerminalCopyKeepLayout,
		TerminalCopyCleanAgents:   copyCleanAgentsOrDefault(settings.TerminalCopyCleanAgents),
		QuitStopsSessions:         normalQuitMode(settings.QuitStopsSessions),
		StatusModelDisplay:        normalStatusModelDisplay(settings.StatusModelDisplay),
		StatusHideEffort:          settings.StatusHideEffort,
		GitHubPlacement:           normalGitHubPlacement(settings.GitHubPlacement),
		GitHubHideCounts:          settings.GitHubHideCounts,
		GitHubSessionCounts:       normalGitHubSessionCounts(settings.GitHubSessionCounts),
		GitHubPlainIssues:         settings.GitHubPlainIssues,
		GitHubIssueCount:          normalGitHubMine(settings.GitHubIssueCount),
		GitHubPrCount:             normalGitHubMine(settings.GitHubPrCount),
		GitHubHideReviews:         settings.GitHubHideReviews,
		GitHubRepoCounts:          normalGitHubRepoCounts(settings.GitHubRepoCounts),
		GitHubWatch:               normalGitHubWatches(githubWatches),
		TerminalFontFamily:        settings.TerminalFontFamily,
		GitBranchDisplay:          branchDisplay,
		NotesDefaultScope:         lastUsedIfUnset(settings.NotesDefaultScope),
		TasksDefaultFilter:        lastUsedIfUnset(settings.TasksDefaultFilter),
		DiffFlatFileList:          settings.DiffFlatFileList,
		TrashRetentionDays:        settings.TrashRetentionDays,
		CheckpointAutoPruneDays:   max(settings.CheckpointAutoPruneDays, 0),
		TaskMasterEnabled:         settings.TaskMasterEnabled,
		RestoreLastSession:        settings.RestoreLastSession,
		RestartReopen:             restartReopenMode(settings.RestartReopen),
		TerminalFontSize:          settings.TerminalFontSize,
		AgentFontSize:             settings.AgentFontSize,
		HideViewBar:               settings.HideViewBar,
		AgentHideViewBar:          settings.AgentHideViewBar,
		ViewOrder:                 settings.ViewOrder,
		ViewOrderDrag:             validViewOrderDrag(settings.ViewOrderDrag),
		HideStatusBar:             settings.HideStatusBar,
		AgentHideStatusBar:        settings.AgentHideStatusBar,
		NotifyOnWaiting:           settings.NotifyOnWaiting,
		NotifyDesktop:             settings.NotifyDesktop,
		NotifyNtfy:                settings.NotifyNtfy,
		NtfyURL:                   settings.NtfyURL,
		ExternalEditor:            settings.ExternalEditor,
		ShortcutOverrides:         settings.ShortcutOverrides,
		DiffAboveHeight:           settings.DiffAboveHeight,
		DictationBuffer:           settings.DictationBuffer,
		DiffSideBySide:            settings.DiffSideBySide,
		DiffHunksOnly:             settings.DiffHunksOnly,
		DiffLastFile:              settings.DiffLastFile,
		NewFolderBase:             settings.NewFolderBase,
		TerminalTheme:             theme,
		AgentDefaultTheme:         agentTheme,
		AgentTerminalThemes:       settings.AgentTerminalThemes,
		CustomTerminalThemes:      customThemes,
	}, nil
}

// Runtime settings seams keep persistence ordering testable without launching
// a real multiplexer. Production values are the session package functions.
var (
	applyRuntimeMouseCopy     = session.SetMouseCopyEnabledContext
	applyRuntimeTerminalShell = session.SetTerminalShell
)

// ForgetWindowGeometry discards the remembered window position and size, so the
// next launch centres the window again.
//
// The way out of a window that opened somewhere unusable. The saved position is
// checked against the attached screens before it is used, but that check cannot
// know which monitor a position belongs to — Wails reports screen sizes and not
// their arrangement — so a layout it accepts can still put the window somewhere
// awkward. This gives the user the last word.
func (a *App) ForgetWindowGeometry() error {
	return a.storage.UpdateSettings(func(current *session.Settings) {
		current.WindowX, current.WindowY = 0, 0
		current.WindowWidth, current.WindowHeight = 0, 0
	})
}

// SaveSettings saves UI settings
func (a *App) SaveSettings(settings SettingsInfo, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	err = a.storage.UpdateSettings(func(current *session.Settings) {
		// Update only frontend-owned fields. Backend-only values (for example
		// secrets and compatibility state) must survive an ordinary UI save.
		current.CompactList = settings.CompactList
		current.HideStatusLines = settings.HideStatusLines
		current.ShowAgentIcons = settings.ShowAgentIcons
		current.ShowClaudeFiveHourRing = settings.ShowClaudeFiveHourRing
		current.ShowClaudeSevenDayRing = settings.ShowClaudeSevenDayRing
		current.ShowCodexUsageRing = settings.ShowCodexUsageRing
		current.ShowGeminiUsageRing = settings.ShowGeminiUsageRing
		current.SortByActivity = settings.SortByActivity
		current.SidebarHideInactive = settings.SidebarHideInactive
		current.SidebarActiveWithinDays = storedActiveWithinDays(settings.SidebarActiveWithinDays)
		current.FavoritesCollapsed = settings.FavoritesCollapsed
		current.DictationSendWithoutEnter = settings.DictationSendWithoutEnter
		current.CodexUseDaemon = settings.CodexUseDaemon
		current.HideYoloBadge = settings.HideYoloBadge
		current.ShowUpdateBadge = settings.ShowUpdateBadge
		current.HideTabUpdateBadge = settings.HideTabUpdateBadge
		current.ShowResumeBadge = settings.ShowResumeBadge
		current.HideRemoteBadge = settings.HideRemoteBadge
		current.SplitView = settings.SplitView
		current.MarkedSessionID = settings.MarkedSessionID
		current.LastSessionID = settings.LastSessionID
		current.MarkedWindowIdx = settings.MarkedWindowIdx
		current.Language = settings.Language
		current.UITheme = settings.UITheme
		current.UIAccent = settings.UIAccent
		current.UIBackground = settings.UIBackground
		current.UIBackgroundColor = settings.UIBackgroundColor
		current.NotesBackground = settings.NotesBackground
		current.NotesBackgroundColor = settings.NotesBackgroundColor
		current.NotesText = settings.NotesText
		current.NotesTextColor = settings.NotesTextColor
		current.TerminalRenderer = settings.TerminalRenderer
		current.TerminalCopyMode = settings.TerminalCopyMode
		current.TerminalCopyKeepLayout = settings.TerminalCopyKeepLayout
		current.QuitStopsSessions = normalQuitMode(settings.QuitStopsSessions)
		current.StatusModelDisplay = normalStatusModelDisplay(settings.StatusModelDisplay)
		current.StatusHideEffort = settings.StatusHideEffort
		current.GitHubPlacement = normalGitHubPlacement(settings.GitHubPlacement)
		current.GitHubHideCounts = settings.GitHubHideCounts
		current.GitHubSessionCounts = normalGitHubSessionCounts(settings.GitHubSessionCounts)
		current.GitHubPlainIssues = settings.GitHubPlainIssues
		current.GitHubIssueCount = normalGitHubMine(settings.GitHubIssueCount)
		current.GitHubPrCount = normalGitHubMine(settings.GitHubPrCount)
		current.GitHubHideReviews = settings.GitHubHideReviews
		if settings.GitHubRepoCounts != nil {
			current.GitHubRepoCounts = normalGitHubRepoCounts(settings.GitHubRepoCounts)
		}
		// Nil is a save that did not mention it, not a choice of none.
		if settings.TerminalCopyCleanAgents != nil {
			current.TerminalCopyCleanAgents = settings.TerminalCopyCleanAgents
		}
		current.TerminalFontFamily = settings.TerminalFontFamily
		current.TerminalShell = settings.TerminalShell
		current.GitBranchDisplay = settings.GitBranchDisplay
		current.NotesDefaultScope = storedViewDefault(settings.NotesDefaultScope, "tab", "session")
		current.TasksDefaultFilter = storedViewDefault(settings.TasksDefaultFilter, "all", "tab")
		current.DiffFlatFileList = settings.DiffFlatFileList
		current.TrashRetentionDays = settings.TrashRetentionDays
		current.CheckpointAutoPruneDays = max(settings.CheckpointAutoPruneDays, 0)
		current.TaskMasterEnabled = settings.TaskMasterEnabled
		current.RestoreLastSession = settings.RestoreLastSession
		current.RestartReopen = storedRestartReopen(settings.RestartReopen)
		current.TerminalFontSize = settings.TerminalFontSize
		current.AgentFontSize = settings.AgentFontSize
		current.HideViewBar = settings.HideViewBar
		current.AgentHideViewBar = settings.AgentHideViewBar
		current.ViewOrder = validViewOrder(settings.ViewOrder)
		current.ViewOrderDrag = validViewOrderDrag(settings.ViewOrderDrag)
		current.HideStatusBar = settings.HideStatusBar
		current.AgentHideStatusBar = settings.AgentHideStatusBar
		current.TerminalTheme = settings.TerminalTheme
		current.AgentDefaultTheme = settings.AgentDefaultTheme
		current.AgentTerminalThemes = settings.AgentTerminalThemes
		current.CustomTerminalThemes = settings.CustomTerminalThemes
		current.NotifyOnWaiting = settings.NotifyOnWaiting
		current.NotifyDesktop = settings.NotifyDesktop
		current.NotifyNtfy = settings.NotifyNtfy
		current.NtfyURL = settings.NtfyURL
		current.ExternalEditor = settings.ExternalEditor
		current.ShortcutOverrides = settings.ShortcutOverrides
		current.DiffAboveHeight = settings.DiffAboveHeight
		current.DictationBuffer = settings.DictationBuffer
		current.DiffSideBySide = settings.DiffSideBySide
		current.DiffHunksOnly = settings.DiffHunksOnly
		current.DiffLastFile = settings.DiffLastFile
		current.NewFolderBase = settings.NewFolderBase
	})
	if err != nil {
		return err
	}

	// Apply process/tmux state only after the settings snapshot is durable. A
	// failed write must leave runtime state on the old persisted value. tmux is
	// also external and used to run here while Storage held s.mu; one wedged
	// server then blocked every storage call indefinitely. One shared deadline
	// bounds the complete set of global binding updates.
	applyRuntimeTerminalShell(settings.TerminalShell)
	session.SetCodexUseDaemon(settings.CodexUseDaemon)
	applyCtx, cancelApply := context.WithTimeout(a.lifecycleContext(), session.TmuxCommandTimeout)
	applyRuntimeMouseCopy(applyCtx, settings.TerminalCopyMode == "select")
	cancelApply()

	// Turning the feature off has to take effect on the process too, not only
	// on the next start: a client left running from before keeps an npx child
	// alive, which is precisely what "off" is supposed to mean there isn't.
	if !settings.TaskMasterEnabled {
		stopAllTaskMasters()
	} else {
		// stopAllTaskMasters closes the start-registration gate before draining
		// children. A deliberate re-enable is the only operation that opens it
		// again; shutdown and an "off" setting therefore cannot be raced by an
		// already-running RPC.
		taskMasterMu.Lock()
		taskMasterStartsBlocked = false
		taskMasterMu.Unlock()
	}
	return nil
}

// ============================================================================
// Updater
// ============================================================================

// UpdateInfo contains update information
type UpdateInfo struct {
	Available         bool   `json:"available"`
	CurrentVersion    string `json:"currentVersion"`
	LatestVersion     string `json:"latestVersion"`
	CanAutoInstall    bool   `json:"canAutoInstall"`
	ManualInstallHint string `json:"manualInstallHint"`
	ManualInstallURL  string `json:"manualInstallURL"`
}

// GetVersion returns the current application version (for the UI/about).
func (a *App) GetVersion() string {
	return Version
}

// MultiplexerStatus describes whether the terminal multiplexer is present.
type MultiplexerStatus struct {
	Available bool   `json:"available"`
	Name      string `json:"name"`
	Version   string `json:"version,omitempty"`
	// Hint is the install command for this platform, present only when the
	// multiplexer is missing.
	Hint string `json:"hint,omitempty"`
	// CanInstall is true where the app can install it for the user — Windows
	// only, where winget does it without elevation. Elsewhere the hint is a
	// command for the user to run themselves.
	CanInstall bool `json:"canInstall,omitempty"`
}

// GetAppLog returns the tail of this run's log, for the viewer in Settings.
// Reported straight from the file rather than buffered in memory: the log is
// written by the standard logger from every goroutine, and a second copy would
// be one more thing to keep in step.
func (a *App) GetAppLog() AppLog {
	return ReadAppLog()
}

// GetLog returns the tail of one of the logs the viewer offers. The key names
// a known log rather than a path, so the frontend cannot ask for an arbitrary
// file.
func (a *App) GetLog(key string) AppLog {
	return ReadLogAt(key)
}

// OpenAppLogFolder shows the log file in the desktop's file manager, for when
// the tail is not enough and the whole file is wanted.
func (a *App) OpenAppLogFolder() error {
	path := LogFilePath()
	if path == "" {
		return fmt.Errorf("no log file for this run")
	}
	return a.OpenFolder(filepath.Dir(path))
}

// ClearLog empties one of the offered logs, for starting a fresh recording of
// a problem that is about to be reproduced.
func (a *App) ClearLog(key string) error {
	return ClearLog(key)
}

// OpenLogFolder shows the folder holding one of the offered logs.
func (a *App) OpenLogFolder(key string) error {
	log := ReadLogAt(key)
	if log.Path == "" {
		return fmt.Errorf("no log file for %q", key)
	}
	return a.OpenFolder(filepath.Dir(log.Path))
}

// GetMultiplexerStatus reports whether the multiplexer this platform needs is
// installed, so the interface can say so before the user tries to create a
// session and is refused.
func (a *App) GetMultiplexerStatus() MultiplexerStatus {
	status := MultiplexerStatus{Name: session.MultiplexerName()}
	if err := session.CheckMultiplexer(); err != nil {
		status.Hint = session.MultiplexerInstallHint()
		status.CanInstall = session.InstallMultiplexerSupported()
		return status
	}
	status.Available = true
	status.Version = session.MultiplexerVersion()
	return status
}

// InstallMultiplexer installs the multiplexer where the platform allows it,
// returning what the package manager printed so a failure is diagnosable.
func (a *App) InstallMultiplexer() (string, error) {
	return session.InstallMultiplexer()
}

// SetTabTerminalTheme sets a tab's own colour palette. An empty id clears
// the override so the tab falls back to the agent-type palette, then the
// global one. windowIdx 0 (main window) is stored on the instance.
// SetLastWindowIndex remembers which tab was open, so the session reopens
// where the user left it. Best-effort: a failure here must never block
// switching sessions, so callers may ignore the error.
func (a *App) SetLastWindowIndex(sessionID string, windowIdx int, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	if windowIdx < 0 {
		return nil
	}
	inst, err := a.storage.GetInstance(sessionID)
	if err != nil {
		return err
	}
	if inst.LastWindowIndex == windowIdx {
		return nil // no write for an unchanged value
	}
	inst.LastWindowIndex = windowIdx
	return a.storage.UpdateInstance(inst)
}

// Terminal font size bounds. Below the minimum the text is unreadable; above
// the maximum a single line no longer fits, and both are awkward to undo from
// inside the terminal itself.
const (
	MinTerminalFontSize = 8
	MaxTerminalFontSize = 32
)

// View-bar visibility per tab. Tri-state because "follow the global setting"
// and "explicitly show" are different answers when the global is "hide".
const (
	ViewBarInherit = 0
	ViewBarHidden  = 1
	ViewBarShown   = 2
)

// SetTabStatusBar overrides whether the bottom status bar shows for one tab.
// ViewBarInherit clears the override so the tab follows the global setting.
func (a *App) SetTabStatusBar(sessionID string, windowIdx int, state int, expectedProjectID string) error {
	return a.setTabBarState(sessionID, windowIdx, state, false, expectedProjectID)
}

// SetTabViewBar overrides whether the view bar shows for one tab.
// ViewBarInherit clears the override so the tab follows the global setting.
func (a *App) SetTabViewBar(sessionID string, windowIdx int, state int, expectedProjectID string) error {
	return a.setTabBarState(sessionID, windowIdx, state, true, expectedProjectID)
}

// setTabBarState stores a tri-state override for one of the two bars. They
// differ only in which field they write, so the validation and the
// main-window lookup are shared.
func (a *App) setTabBarState(sessionID string, windowIdx, state int, viewBar bool, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	if state < ViewBarInherit || state > ViewBarShown {
		return fmt.Errorf("invalid bar state %d", state)
	}
	inst, err := a.storage.GetInstance(sessionID)
	if err != nil {
		return err
	}
	if windowIdx == inst.GetMainWindowIndex() {
		if viewBar {
			inst.HideViewBar = state
		} else {
			inst.HideStatusBar = state
		}
	} else {
		found := false
		for i := range inst.FollowedWindows {
			if inst.FollowedWindows[i].Index != windowIdx {
				continue
			}
			if viewBar {
				inst.FollowedWindows[i].HideViewBar = state
			} else {
				inst.FollowedWindows[i].HideStatusBar = state
			}
			found = true
			break
		}
		if !found {
			return fmt.Errorf("window %d not found", windowIdx)
		}
	}
	return a.storage.UpdateInstance(inst)
}

// SetTabFontSize overrides the terminal font size for one tab. A size of 0
// clears the override so the tab follows the global setting again.
func (a *App) SetTabFontSize(sessionID string, windowIdx int, size int, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	// Guard the stored value, not just the UI: a size outside this range makes
	// the terminal unusable and is hard to recover from.
	if size != 0 && (size < MinTerminalFontSize || size > MaxTerminalFontSize) {
		return fmt.Errorf("font size must be between %d and %d",
			MinTerminalFontSize, MaxTerminalFontSize)
	}
	inst, err := a.storage.GetInstance(sessionID)
	if err != nil {
		return err
	}
	if windowIdx == inst.GetMainWindowIndex() {
		inst.TerminalFontSize = size
	} else {
		found := false
		for i := range inst.FollowedWindows {
			if inst.FollowedWindows[i].Index == windowIdx {
				inst.FollowedWindows[i].TerminalFontSize = size
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("window %d not found", windowIdx)
		}
	}
	return a.storage.UpdateInstance(inst)
}

func (a *App) SetTabTerminalTheme(sessionID string, windowIdx int, themeID, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	inst, err := a.storage.GetInstance(sessionID)
	if err != nil {
		return err
	}
	if windowIdx == inst.GetMainWindowIndex() {
		inst.TerminalTheme = themeID
	} else {
		found := false
		for i := range inst.FollowedWindows {
			if inst.FollowedWindows[i].Index == windowIdx {
				inst.FollowedWindows[i].TerminalTheme = themeID
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("window %d not found", windowIdx)
		}
	}
	return a.storage.UpdateInstance(inst)
}

// SetTabStatusLineVisibility stores whether a tab's status line should be
// shown in the session list. windowIdx 0 (the main window) is stored on the
// instance; followed windows carry their own flag.
func (a *App) SetTabStatusLineVisibility(sessionID string, windowIdx int, hide bool, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	inst, err := a.storage.GetInstance(sessionID)
	if err != nil {
		return err
	}
	if windowIdx == inst.GetMainWindowIndex() {
		inst.HideStatusLine = hide
	} else {
		found := false
		for i := range inst.FollowedWindows {
			if inst.FollowedWindows[i].Index == windowIdx {
				inst.FollowedWindows[i].HideStatusLine = hide
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("window %d not found", windowIdx)
		}
	}
	return a.storage.UpdateInstance(inst)
}

// QuickReplyTab sends one whitelisted answer key to a session window so the
// user can respond to a waiting agent prompt straight from the attention
// inbox, without switching tabs. The whitelist keeps arbitrary key injection
// out of the bound API surface.
func (a *App) QuickReplyTab(sessionID string, windowIdx int, action, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	inst, err := a.storage.GetInstance(sessionID)
	if err != nil {
		return err
	}
	var keys []string
	switch action {
	case "enter":
		keys = []string{"Enter"}
	case "esc":
		keys = []string{"Escape"}
	case "y":
		keys = []string{"y", "Enter"}
	case "n":
		keys = []string{"n", "Enter"}
	case "1", "2", "3":
		keys = []string{action}
	default:
		return fmt.Errorf("unsupported quick-reply action %q", action)
	}
	for _, k := range keys {
		if err := inst.SendKeysToWindow(windowIdx, k); err != nil {
			return err
		}
	}
	return nil
}

// LogFrontend drops a frontend message into the app's log file. The packaged
// build has no devtools console, so frontend-side failures (terminal pool /
// WebSocket attach errors) were invisible — this makes them diagnosable from
// ~/.config/agent-session-manager-desktop/asmgr-desktop.log.
func (a *App) LogFrontend(msg string) {
	log.Printf("[frontend] %s", msg)
}

// CheckForUpdate checks for updates
func (a *App) CheckForUpdate() (*UpdateInfo, error) {
	current := Version
	started := time.Now()
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	latest, err := updater.RefreshAvailableUpdateContext(ctx, current)
	if err != nil {
		log.Printf("[update] check failed in %s: %v", time.Since(started).Round(time.Millisecond), err)
		return nil, err
	}

	// Logged because a check that answers "nothing new" looks identical to one
	// that never ran; without this there is no way to tell them apart after
	// the fact.
	if latest == "" {
		log.Printf("[update] checked in %s: %s is current", time.Since(started).Round(time.Millisecond), current)
	} else {
		log.Printf("[update] checked in %s: %s available (running %s)",
			time.Since(started).Round(time.Millisecond), latest, current)
	}

	return &UpdateInfo{
		Available:         latest != "",
		CurrentVersion:    current,
		LatestVersion:     latest,
		CanAutoInstall:    updater.AutomaticInstallSupported(),
		ManualInstallHint: updater.ManualUpdateHint(),
		ManualInstallURL:  updater.ReleasePageURL,
	}, nil
}

// PendingUpdate returns the version an earlier check found, so the UI can flag
// it at startup without waiting for (or forcing) a new network check.
func (a *App) PendingUpdate() string {
	return updater.CachedAvailableUpdate(Version)
}

// PerformUpdate downloads and installs update
func (a *App) PerformUpdate(version string) error {
	ctx, done, err := a.beginUpdateInstall()
	if err != nil {
		return err
	}
	defer done()

	if err := updater.DownloadAndInstallContext(ctx, version, a.withCriticalUpdateInstall); err != nil {
		return err
	}
	// Installed: stop advertising it. The running process is still the old
	// binary, so Version can't tell us this on its own.
	a.updateInstalled.Store(true)
	updater.ClearAvailableUpdate()
	return nil
}

func (a *App) beginUpdateInstall() (context.Context, func(), error) {
	a.updateInstallMu.Lock()
	defer a.updateInstallMu.Unlock()
	if a.updateShuttingDown {
		return nil, nil, fmt.Errorf("application is shutting down")
	}
	if a.updateInstalling {
		return nil, nil, fmt.Errorf("an update is already in progress")
	}

	ctx, cancel := context.WithCancel(context.Background())
	a.updateInstalling = true
	a.updateInstallCancel = cancel
	return ctx, func() {
		cancel()
		a.updateInstallMu.Lock()
		a.updateInstalling = false
		a.updateInstallCancel = nil
		a.updateInstallMu.Unlock()
	}, nil
}

func (a *App) withCriticalUpdateInstall(action func() error) error {
	a.updateInstallMu.Lock()
	if a.updateShuttingDown {
		a.updateInstallMu.Unlock()
		return context.Canceled
	}
	a.updateCriticalWG.Add(1)
	a.updateInstallMu.Unlock()
	defer a.updateCriticalWG.Done()
	return action()

}

func (a *App) stopUpdateInstall() {
	a.updateInstallMu.Lock()
	a.updateShuttingDown = true
	if a.updateInstallCancel != nil {
		a.updateInstallCancel()
	}
	a.updateInstallMu.Unlock()
	// Downloading and staging are safe to abandon and observe the cancellation
	// above. Only a final executable/bundle/package transaction must finish
	// before the process is allowed to exit.
	a.updateCriticalWG.Wait()
}

// ============================================================================
// Agent Info
// ============================================================================

// AgentInfo represents agent configuration
type AgentInfo struct {
	Type            string `json:"type"`
	Name            string `json:"name"`
	Icon            string `json:"icon"`
	SupportsResume  bool   `json:"supportsResume"`
	SupportsAutoYes bool   `json:"supportsAutoYes"`
	SupportsFork    bool   `json:"supportsFork"`
	// Installed reports whether the agent's command is on PATH right now.
	//
	// Answered here rather than left to the failure at launch: the dialog can
	// then say so before the user has filled anything in, instead of letting
	// them pick an agent and find out at the end.
	Installed bool `json:"installed"`
	// InstallURL is the agent's own installation page, for the offer shown
	// when it is missing. Empty for the pseudo-agents.
	InstallURL string `json:"installUrl,omitempty"`
}

// GetAgents returns available agents
func (a *App) GetAgents() []AgentInfo {
	return a.agentsFor("")
}

// GetAgentsForServer reports which agents are installed on a server.
//
// The same list, asked of a different machine. Without this the new-session
// and new-tab dialogs answer from this computer's PATH — which is wrong in
// both directions for a remote session: an agent installed here but not there
// is offered and then fails to start, and one installed there but not here is
// marked missing with an offer to install it locally, where it would do
// nothing.
func (a *App) GetAgentsForServer(serverID string) []AgentInfo {
	return a.agentsFor(serverID)
}

func (a *App) agentsFor(serverID string) []AgentInfo {
	// Ordered by how often they are reached for, not alphabetically: this list
	// is the order of the buttons in the new-tab dialog, and the first two are
	// most of the clicks.
	agents := []AgentInfo{
		{Type: "claude", Name: "Claude", Icon: "🤖"},
		{Type: "codex", Name: "Codex", Icon: "📦"},
		{Type: "antigravity", Name: "Antigravity", Icon: "🛸"},
		{Type: "gemini", Name: "Gemini", Icon: "💎"},
		{Type: "cursor", Name: "Cursor", Icon: "🔷"},
		{Type: "aider", Name: "Aider", Icon: "🔧"},
		{Type: "amazonq", Name: "Amazon Q", Icon: "🦜"},
		{Type: "opencode", Name: "OpenCode", Icon: "💻"},
		{Type: "custom", Name: "Custom", Icon: "⚙️"},
		{Type: "terminal", Name: "Terminal", Icon: "🖥️"},
	}

	// Asked once, before the loop: ten separate questions to a server would be
	// ten round trips while a dialog waits.
	var remoteAgents map[string]bool
	if serverID != "" {
		remoteAgents = a.installedAgentsOn(serverID)
	}

	// The capabilities come from the agent configuration rather than being
	// written out again here. Kept as a second list, the two drifted: Codex
	// gained a fork subcommand and this still said it could not fork, so the
	// button stayed hidden for it.
	for at := range agents {
		config, ok := session.AgentConfigs[session.AgentType(agents[at].Type)]
		if !ok {
			// Terminal has no entry: it runs the user's own shell rather than
			// an agent, so there is no command to look for and nothing to
			// install. Without this it fell through with Installed false and
			// the dialog offered to install a terminal.
			agents[at].Installed = true
			continue
		}
		agents[at].SupportsResume = config.SupportsResume
		agents[at].SupportsAutoYes = config.SupportsAutoYes
		agents[at].SupportsFork = config.ForkFlag != ""
		agents[at].InstallURL = config.InstallURL
		// Terminal runs the user's shell and Custom runs whatever they name,
		// so neither has a command of its own to look for.
		if config.Command != "" {
			if serverID == "" {
				_, lookErr := exec.LookPath(config.Command)
				agents[at].Installed = lookErr == nil
			} else {
				agents[at].Installed = remoteAgents[config.Command]
			}
		} else {
			agents[at].Installed = true
		}
	}
	return agents
}

// installedAgentsOn asks a server which agent commands it has.
//
// One command for all of them rather than one each: every round trip is a
// pause in front of someone choosing an agent, and there are ten to ask about.
//
// A server that cannot be reached comes back empty, which marks every agent as
// missing. That is the honest answer — nothing can be started there — and the
// dialog already knows how to show it.
func (a *App) installedAgentsOn(serverID string) map[string]bool {
	found := make(map[string]bool)

	connection, err := a.connectionFor(serverID)
	if err != nil {
		log.Printf("[GetAgentsForServer] cannot reach %s: %v", serverID, err)
		return found
	}

	var script strings.Builder
	for _, config := range session.AgentConfigs {
		if config.Command == "" {
			continue
		}
		fmt.Fprintf(&script, "command -v %s >/dev/null 2>&1 && echo %s; ",
			config.Command, config.Command)
	}

	// Ends successfully even when nothing matched: every probe is a
	// `command -v ... && echo ...`, so the line's exit status is the last
	// one's, and "no agents here" would otherwise look like a failed command.
	script.WriteString("true")

	ctx, cancel := context.WithTimeout(a.ctx, remote.CommandTimeout)
	defer cancel()

	// Through the executor rather than the helper directly, so the server's
	// extra PATH is applied.
	//
	// Asked without it, an agent installed in ~/.local/bin — which is where
	// Claude's own installer puts it — is reported missing, and the dialog
	// then refuses to start a session that would have run perfectly well. The
	// same PATH is what the agent is eventually launched with, so this asks
	// the question the way the answer will be used.
	stdout, _, _, err := connection.executor.RunShell(ctx, "", "sh", "-c", script.String())
	if err != nil {
		log.Printf("[GetAgentsForServer] %s did not answer: %v", serverID, err)
		return found
	}
	for _, name := range strings.Fields(string(stdout)) {
		found[name] = true
	}
	return found
}

// ============================================================================
// Task Management
// ============================================================================

// TaskInfo represents a task for the frontend
type TaskInfo struct {
	ID           string        `json:"id"`
	Title        string        `json:"title"`
	Description  string        `json:"description"`
	Details      string        `json:"details,omitempty"`
	Status       string        `json:"status"`
	Priority     string        `json:"priority"`
	Tags         []string      `json:"tags"`
	Subtasks     []SubtaskInfo `json:"subtasks"`
	Dependencies []string      `json:"dependencies"`
	CreatedAt    string        `json:"createdAt"`
	UpdatedAt    string        `json:"updatedAt"`
	CompletedAt  *string       `json:"completedAt,omitempty"`
	// DueAt is RFC 3339, or nil when the task has no deadline. Kept a pointer
	// rather than an empty string so the frontend can tell "no deadline" from
	// a value it failed to parse.
	DueAt *string `json:"dueAt,omitempty"`
	// SessionID ties the task to one session, so closing it can warn about
	// what is still outstanding. Empty means the task belongs to the project.
	SessionID string `json:"sessionId,omitempty"`
	// TabID is the stable ID of the tab the task is assigned to within that
	// session, or empty. It may name a tab that has since been closed; the
	// panel shows such a task as unassigned.
	TabID string `json:"tabId,omitempty"`
}

// SubtaskInfo represents a subtask for the frontend
type SubtaskInfo struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Details     string `json:"details,omitempty"`
	Status      string `json:"status"`
	Done        bool   `json:"done"`
	CreatedAt   string `json:"createdAt"`
}

// DeletedTaskSnapshot is the provider-neutral shape captured by the frontend
// before deletion. RestoreDeletedTask consumes it in one backend transaction,
// preserving IDs so reverse dependencies remain valid.
type DeletedTaskSnapshot struct {
	ID           string                   `json:"id"`
	Title        string                   `json:"title"`
	Description  string                   `json:"description"`
	Details      string                   `json:"details,omitempty"`
	Status       string                   `json:"status"`
	Priority     string                   `json:"priority"`
	Tags         []string                 `json:"tags"`
	Subtasks     []DeletedSubtaskSnapshot `json:"subtasks"`
	Dependencies []string                 `json:"dependencies"`
	Complexity   *int                     `json:"complexity,omitempty"`
	CreatedAt    string                   `json:"createdAt,omitempty"`
	UpdatedAt    string                   `json:"updatedAt,omitempty"`
	CompletedAt  string                   `json:"completedAt,omitempty"`
	DueAt        string                   `json:"dueAt,omitempty"`
	SessionID    string                   `json:"sessionId,omitempty"`
	TabID        string                   `json:"tabId,omitempty"`
	TestStrategy string                   `json:"testStrategy,omitempty"`
	RawJSON      string                   `json:"rawJson,omitempty"`
}

type DeletedSubtaskSnapshot struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Description  string   `json:"description,omitempty"`
	Status       string   `json:"status,omitempty"`
	Details      string   `json:"details,omitempty"`
	Done         bool     `json:"done,omitempty"`
	CreatedAt    string   `json:"createdAt,omitempty"`
	Dependencies []string `json:"dependencies,omitempty"`
	ParentID     string   `json:"parentId,omitempty"`
	TestStrategy string   `json:"testStrategy,omitempty"`
	RawJSON      string   `json:"rawJson,omitempty"`
}

// taskManagerCache caches task managers per project path
var taskManagerCache = make(map[string]*session.TaskManager)
var taskManagerMu sync.RWMutex

// getTaskManager returns or creates a task manager for a session's project
// path — or, for ProjectTasksScope, for the active project's own task list.
func (a *App) getTaskManager(sessionID string) (*session.TaskManager, error) {
	if sessionID == ProjectTasksScope {
		return cachedTaskManager(a.storage.ProjectDataDir())
	}
	sess, err := a.storage.GetInstance(sessionID)
	if err != nil {
		return nil, fmt.Errorf("session not found: %w", err)
	}
	return cachedTaskManager(sess.Path)
}

// cachedTaskManager returns the one task manager for a directory's task file,
// loading it on first use.
func cachedTaskManager(dir string) (*session.TaskManager, error) {
	projectPath := session.CanonicalProjectPath(dir)
	if projectPath == "" {
		return nil, fmt.Errorf("error.sessionNoPath")
	}

	taskManagerMu.RLock()
	if tm, ok := taskManagerCache[projectPath]; ok {
		taskManagerMu.RUnlock()
		return tm, nil
	}
	taskManagerMu.RUnlock()

	taskManagerMu.Lock()
	defer taskManagerMu.Unlock()

	// Double-check after acquiring write lock
	if tm, ok := taskManagerCache[projectPath]; ok {
		return tm, nil
	}

	tm := session.NewTaskManager(projectPath)
	if err := tm.Load(); err != nil {
		return nil, fmt.Errorf("failed to load tasks: %w", err)
	}

	taskManagerCache[projectPath] = tm
	return tm, nil
}

func reloadTaskManagerCache() error {
	taskManagerMu.RLock()
	managers := make([]*session.TaskManager, 0, len(taskManagerCache))
	for _, manager := range taskManagerCache {
		managers = append(managers, manager)
	}
	taskManagerMu.RUnlock()
	var reloadErr error
	for _, manager := range managers {
		if err := manager.Load(); err != nil {
			reloadErr = errors.Join(reloadErr, fmt.Errorf("failed to reload restored task store: %w", err))
		}
	}
	return reloadErr
}

// convertTask converts session.Task to TaskInfo for frontend
func convertTask(t session.Task) TaskInfo {
	subtasks := make([]SubtaskInfo, len(t.Subtasks))
	for i, st := range t.Subtasks {
		status := st.Status
		if status == "" {
			status = session.TaskStatusBacklog
		}
		if st.Done {
			status = session.TaskStatusDone
		}
		subtasks[i] = SubtaskInfo{
			ID:          st.ID,
			Title:       st.Title,
			Description: st.Description,
			Details:     st.Details,
			Status:      string(status),
			Done:        st.Done,
			CreatedAt:   st.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		}
	}

	tags := t.Tags
	if tags == nil {
		tags = []string{}
	}

	deps := t.Dependencies
	if deps == nil {
		deps = []string{}
	}

	info := TaskInfo{
		ID:           t.ID,
		Title:        t.Title,
		Description:  t.Description,
		Details:      t.Details,
		Status:       string(t.Status),
		Priority:     string(t.Priority),
		Tags:         tags,
		Subtasks:     subtasks,
		Dependencies: deps,
		CreatedAt:    t.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt:    t.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
		SessionID:    t.SessionID,
		TabID:        t.TabID,
	}

	if t.DueAt != nil {
		dueStr := t.DueAt.Format("2006-01-02T15:04:05Z07:00")
		info.DueAt = &dueStr
	}

	if t.CompletedAt != nil {
		completedStr := t.CompletedAt.Format("2006-01-02T15:04:05Z07:00")
		info.CompletedAt = &completedStr
	}

	return info
}

// GetTasks returns all tasks for a session's project
func (a *App) GetTasks(sessionID string) ([]TaskInfo, error) {
	tm, err := a.getTaskManager(sessionID)
	if err != nil {
		return nil, err
	}

	tasks := tm.GetTasks()
	result := make([]TaskInfo, len(tasks))
	for i, t := range tasks {
		result[i] = convertTask(t)
	}

	return result, nil
}

// GetTasksByStatus returns tasks filtered by status
func (a *App) GetTasksByStatus(sessionID string, status string) ([]TaskInfo, error) {
	tm, err := a.getTaskManager(sessionID)
	if err != nil {
		return nil, err
	}

	tasks := tm.GetTasksByStatus(session.TaskStatus(status))
	result := make([]TaskInfo, len(tasks))
	for i, t := range tasks {
		result[i] = convertTask(t)
	}

	return result, nil
}

// CreateTask creates a new task
func (a *App) CreateTask(sessionID, title, description, priority string, tags []string, expectedProjectID string) (*TaskInfo, error) {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return nil, err
	}
	defer done()
	tm, err := a.getTaskManager(sessionID)
	if err != nil {
		return nil, err
	}

	if tags == nil {
		tags = []string{}
	}

	task, err := tm.CreateTaskForSession(title, description, session.TaskPriority(priority), tags, taskOwner(sessionID))
	if err != nil {
		return nil, err
	}

	info := convertTask(*task)
	return &info, nil
}

// UpdateTask updates an existing task
func (a *App) UpdateTask(sessionID, taskID string, updates map[string]interface{}, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	tm, err := a.getTaskManager(sessionID)
	if err != nil {
		return err
	}

	if sessionID == ProjectTasksScope {
		return tm.UpdateTask(taskID, withoutSessionAssignment(updates))
	}
	return tm.UpdateTask(taskID, tabAssignmentImpliesSession(sessionID, updates))
}

// tabAssignmentImpliesSession makes assigning a task to a tab also tie it to
// the tab's session.
//
// A tab ID means nothing outside its session: the task store is shared by
// every session open on the same directory, and "main" is every session's
// main tab. Assigning a project-wide task to a tab without this would leave
// it pointing at a tab of no session in particular.
func tabAssignmentImpliesSession(sessionID string, updates map[string]interface{}) map[string]interface{} {
	tabID, _ := updates["tabId"].(string)
	if tabID == "" {
		return updates
	}
	withSession := make(map[string]interface{}, len(updates)+1)
	for key, value := range updates {
		withSession[key] = value
	}
	withSession["sessionId"] = sessionID
	return withSession
}

// DeleteTask deletes a task
func (a *App) DeleteTask(sessionID, taskID, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	tm, err := a.getTaskManager(sessionID)
	if err != nil {
		return err
	}

	return tm.DeleteTask(taskID)
}

// MoveTask changes the status of a task
func (a *App) MoveTask(sessionID, taskID, newStatus, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	tm, err := a.getTaskManager(sessionID)
	if err != nil {
		return err
	}

	return tm.MoveTask(taskID, session.TaskStatus(newStatus))
}

// AddSubtask adds a subtask to a task
func (a *App) AddSubtask(sessionID, taskID, title, expectedProjectID string) (*SubtaskInfo, error) {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return nil, err
	}
	defer done()
	tm, err := a.getTaskManager(sessionID)
	if err != nil {
		return nil, err
	}

	subtask, err := tm.AddSubtask(taskID, title)
	if err != nil {
		return nil, err
	}

	return &SubtaskInfo{
		ID:        subtask.ID,
		Title:     subtask.Title,
		Done:      subtask.Done,
		CreatedAt: subtask.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}, nil
}

// ToggleSubtask toggles the done status of a subtask
func (a *App) ToggleSubtask(sessionID, taskID, subtaskID, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	tm, err := a.getTaskManager(sessionID)
	if err != nil {
		return err
	}

	return tm.ToggleSubtask(taskID, subtaskID)
}

// DeleteSubtask removes a subtask
func (a *App) DeleteSubtask(sessionID, taskID, subtaskID, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	tm, err := a.getTaskManager(sessionID)
	if err != nil {
		return err
	}

	return tm.DeleteSubtask(taskID, subtaskID)
}

// RestoreDeletedTask restores a full deleted-task snapshot through the
// selected provider without allocating a replacement ID.
func (a *App) RestoreDeletedTask(sessionID, provider string, snapshot DeletedTaskSnapshot, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	if snapshot.ID == "" {
		return fmt.Errorf("restored task has no ID")
	}

	switch provider {
	case "local":
		tm, err := a.getTaskManager(sessionID)
		if err != nil {
			return err
		}
		return tm.RestoreTask(localTaskFromSnapshot(snapshot))
	case "mcp":
		instance, err := a.storage.GetInstance(sessionID)
		if err != nil {
			return err
		}
		if instance.Path == "" {
			return fmt.Errorf("error.sessionNoPath")
		}
		// Restoring a file snapshot does not require starting npx/the MCP server.
		// Undo must remain available if the provider exited after deletion.
		return mcp.NewTaskMaster(instance.Path).RestoreTask(mcpTaskFromSnapshot(snapshot))
	default:
		return fmt.Errorf("unknown task provider %q", provider)
	}
}

// RestoreDeletedSubtask restores a complete subtask snapshot to its original
// parent and provider. The provider is captured when deletion happens.
func (a *App) RestoreDeletedSubtask(sessionID, provider, taskID string, snapshot DeletedSubtaskSnapshot, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	if taskID == "" || snapshot.ID == "" {
		return fmt.Errorf("restored subtask has no parent or ID")
	}

	switch provider {
	case "local":
		tm, err := a.getTaskManager(sessionID)
		if err != nil {
			return err
		}
		return tm.RestoreSubtask(taskID, localSubtaskFromSnapshot(snapshot))
	case "mcp":
		instance, err := a.storage.GetInstance(sessionID)
		if err != nil {
			return err
		}
		if instance.Path == "" {
			return fmt.Errorf("error.sessionNoPath")
		}
		return mcp.NewTaskMaster(instance.Path).RestoreSubtask(taskID, mcpSubtaskFromSnapshot(snapshot))
	default:
		return fmt.Errorf("unknown task provider %q", provider)
	}
}

func localTaskFromSnapshot(snapshot DeletedTaskSnapshot) session.Task {
	status := snapshot.Status
	if status == "" || status == "pending" {
		status = string(session.TaskStatusBacklog)
	}
	task := session.Task{
		ID:           snapshot.ID,
		Title:        snapshot.Title,
		Description:  snapshot.Description,
		Details:      snapshot.Details,
		Status:       session.TaskStatus(status),
		Priority:     session.TaskPriority(snapshot.Priority),
		Tags:         append([]string(nil), snapshot.Tags...),
		Dependencies: append([]string(nil), snapshot.Dependencies...),
		SessionID:    snapshot.SessionID,
		TabID:        snapshot.TabID,
	}
	task.CreatedAt, _ = time.Parse(time.RFC3339Nano, snapshot.CreatedAt)
	task.UpdatedAt, _ = time.Parse(time.RFC3339Nano, snapshot.UpdatedAt)
	if completed, err := time.Parse(time.RFC3339Nano, snapshot.CompletedAt); err == nil {
		task.CompletedAt = &completed
	}
	if due, err := time.Parse(time.RFC3339Nano, snapshot.DueAt); err == nil {
		task.DueAt = &due
	}
	task.Subtasks = make([]session.Subtask, 0, len(snapshot.Subtasks))
	for _, subtask := range snapshot.Subtasks {
		created, _ := time.Parse(time.RFC3339Nano, subtask.CreatedAt)
		status := subtask.Status
		if status == "" || status == "pending" {
			status = string(session.TaskStatusBacklog)
		}
		done := subtask.Done || status == string(session.TaskStatusDone)
		if done {
			status = string(session.TaskStatusDone)
		}
		task.Subtasks = append(task.Subtasks, session.Subtask{
			ID:          subtask.ID,
			Title:       subtask.Title,
			Description: subtask.Description,
			Details:     subtask.Details,
			Status:      session.TaskStatus(status),
			Done:        done,
			CreatedAt:   created,
		})
	}
	return task
}

func localSubtaskFromSnapshot(snapshot DeletedSubtaskSnapshot) session.Subtask {
	status := snapshot.Status
	if status == "" || status == "pending" {
		status = string(session.TaskStatusBacklog)
	}
	subtask := session.Subtask{
		ID: snapshot.ID, Title: snapshot.Title, Description: snapshot.Description,
		Details: snapshot.Details, Status: session.TaskStatus(status), Done: snapshot.Done,
	}
	if parsed, err := time.Parse(time.RFC3339Nano, snapshot.CreatedAt); err == nil {
		subtask.CreatedAt = parsed
	}
	return subtask
}

func mcpTaskFromSnapshot(snapshot DeletedTaskSnapshot) mcp.Task {
	task := mcp.Task{
		ID:           snapshot.ID,
		Title:        snapshot.Title,
		Description:  snapshot.Description,
		Details:      snapshot.Details,
		Status:       snapshot.Status,
		Priority:     snapshot.Priority,
		Tags:         append([]string(nil), snapshot.Tags...),
		Dependencies: append([]string(nil), snapshot.Dependencies...),
		Complexity:   snapshot.Complexity,
		CreatedAt:    snapshot.CreatedAt,
		UpdatedAt:    snapshot.UpdatedAt,
		CompletedAt:  snapshot.CompletedAt,
		DueAt:        snapshot.DueAt,
		SessionID:    snapshot.SessionID,
		TabID:        snapshot.TabID,
		TestStrategy: snapshot.TestStrategy,
		RawJSON:      snapshot.RawJSON,
		Subtasks:     make([]mcp.Subtask, 0, len(snapshot.Subtasks)),
	}
	for _, subtask := range snapshot.Subtasks {
		task.Subtasks = append(task.Subtasks, mcp.Subtask{
			ID:           subtask.ID,
			Title:        subtask.Title,
			Description:  subtask.Description,
			Status:       subtask.Status,
			Details:      subtask.Details,
			CreatedAt:    subtask.CreatedAt,
			Dependencies: append([]string(nil), subtask.Dependencies...),
			ParentID:     subtask.ParentID,
			TestStrategy: subtask.TestStrategy,
			RawJSON:      subtask.RawJSON,
		})
	}
	return task
}

func mcpSubtaskFromSnapshot(snapshot DeletedSubtaskSnapshot) mcp.Subtask {
	status := snapshot.Status
	if status == "" {
		if snapshot.Done {
			status = "done"
		} else {
			status = "pending"
		}
	}
	return mcp.Subtask{
		ID: snapshot.ID, Title: snapshot.Title, Description: snapshot.Description,
		Details: snapshot.Details, Status: status, CreatedAt: snapshot.CreatedAt,
		Dependencies: append([]string(nil), snapshot.Dependencies...), ParentID: snapshot.ParentID,
		TestStrategy: snapshot.TestStrategy, RawJSON: snapshot.RawJSON,
	}
}

// GetNextTask returns the next recommended task to work on
func (a *App) GetNextTask(sessionID string) (*TaskInfo, error) {
	tm, err := a.getTaskManager(sessionID)
	if err != nil {
		return nil, err
	}

	task := tm.GetNextTask()
	if task == nil {
		return nil, nil
	}

	info := convertTask(*task)
	return &info, nil
}

// SendTaskToAgent sends a task as a prompt to its tab's agent, or to the tab
// being looked at (viewedWindow, -1 for none) when it is assigned to no tab.
func (a *App) SendTaskToAgent(sessionID, taskID string, viewedWindow int, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	tm, err := a.getTaskManager(sessionID)
	if err != nil {
		return err
	}

	task, err := tm.GetTask(taskID)
	if err != nil {
		return err
	}
	prompt, err := tm.FormatTaskForAgent(taskID)
	if err != nil {
		return err
	}

	inst, err := a.storage.GetInstance(sessionID)
	if err != nil {
		return err
	}
	log.Printf("[TaskManager] SendToAgent taskID=%s tab=%q viewed=%d", taskID, task.TabID, viewedWindow)
	return inst.SendTaskToAgent(prompt, assignedTabIn(sessionID, task.SessionID, task.TabID), viewedWindow)
}

// assignedTabIn is the tab a task is assigned to, if that tab belongs to the
// session it is being sent from.
//
// The task store is shared by every session on the same directory. A task
// given to another session's tab must not land in this session's tab of the
// same ID — every session has a "main" — so it is sent the way an unassigned
// task is: to the active window.
func assignedTabIn(sessionID, taskSessionID, tabID string) string {
	if taskSessionID != sessionID {
		return ""
	}
	return tabID
}

// ============================================================================
// Task Master MCP Integration
// ============================================================================

// taskMasterCache stores TaskMaster instances per project
var taskMasterCache = make(map[string]*mcp.TaskMaster)
var taskMasterMu sync.RWMutex

type taskMasterStart struct {
	done   chan struct{}
	cancel context.CancelFunc
	tm     *mcp.TaskMaster
	err    error
}

var taskMasterStarts = make(map[string]*taskMasterStart)
var taskMasterStartsBlocked bool
var taskMasterDrainEpoch uint64

// taskMasterEnabled reports whether the user opted into the Task Master panel.
// Read from storage on every call rather than cached: the setting can be
// toggled while the app runs, and a stale "on" would let npx fire after the
// user turned the feature back off.
func (a *App) taskMasterEnabled() bool {
	_, _, settings, err := a.storage.LoadAllWithSettings()
	if err != nil || settings == nil {
		return false // unreadable settings are not consent
	}
	return settings.TaskMasterEnabled
}

// getTaskMasterMCP returns or creates a TaskMaster MCP client for a project.
//
// Every exported TaskMaster* method goes through here, so this is the one place
// the opt-in has to be enforced: starting a client runs `npx task-master-ai`,
// which INSTALLS the package if it is missing. Refusing before that call is
// what keeps a machine whose owner never enabled the feature untouched.
func (a *App) getTaskMasterMCP(sessionID string) (*mcp.TaskMaster, error) {
	if !a.taskMasterEnabled() {
		return nil, fmt.Errorf("error.taskMasterDisabled")
	}

	sess, err := a.storage.GetInstance(sessionID)
	if err != nil {
		return nil, fmt.Errorf("session not found: %w", err)
	}

	projectPath := taskMasterProjectPath(sess.Path)
	if projectPath == "" {
		return nil, fmt.Errorf("error.sessionNoPath")
	}

	for {
		taskMasterMu.RLock()
		blocked := taskMasterStartsBlocked
		tm := taskMasterCache[projectPath]
		starting := taskMasterStarts[projectPath]
		taskMasterMu.RUnlock()
		if blocked {
			return nil, fmt.Errorf("error.taskMasterDisabled")
		}
		if tm != nil && tm.IsRunning() {
			return tm, nil
		}
		if starting != nil {
			<-starting.done
			if starting.err != nil {
				return nil, starting.err
			}
			continue
		}

		taskMasterMu.Lock()
		if taskMasterStartsBlocked {
			taskMasterMu.Unlock()
			return nil, fmt.Errorf("error.taskMasterDisabled")
		}
		if tm = taskMasterCache[projectPath]; tm != nil && tm.IsRunning() {
			taskMasterMu.Unlock()
			return tm, nil
		}
		if starting = taskMasterStarts[projectPath]; starting != nil {
			taskMasterMu.Unlock()
			<-starting.done
			if starting.err != nil {
				return nil, starting.err
			}
			continue
		}
		stale := taskMasterCache[projectPath]
		delete(taskMasterCache, projectPath)
		startCtx, cancelStart := context.WithCancel(context.Background())
		starting = &taskMasterStart{done: make(chan struct{}), cancel: cancelStart}
		candidate := mcp.NewTaskMaster(projectPath)
		starting.tm = candidate
		taskMasterStarts[projectPath] = starting
		taskMasterMu.Unlock()

		// Process shutdown/startup may block; only callers for this same project
		// wait on starting.done. Other projects never queue behind it.
		if stale != nil {
			_ = stale.Stop()
		}
		startErr := candidate.StartContext(startCtx)
		if startErr != nil {
			cancelStart()
			startErr = fmt.Errorf("failed to start Task Master: %w", startErr)
		}

		taskMasterMu.Lock()
		starting.err = startErr
		if startErr == nil {
			taskMasterCache[projectPath] = candidate
		}
		delete(taskMasterStarts, projectPath)
		close(starting.done)
		taskMasterMu.Unlock()
		if startErr != nil {
			return nil, startErr
		}
		return candidate, nil
	}
}

func taskMasterProjectPath(projectPath string) string {
	return session.CanonicalProjectPath(projectPath)
}

// MCPTaskInfo represents a Task Master task for the frontend
type MCPTaskInfo struct {
	ID           string           `json:"id"`
	Title        string           `json:"title"`
	Description  string           `json:"description"`
	Status       string           `json:"status"`
	Priority     string           `json:"priority"`
	Tags         []string         `json:"tags"`
	Subtasks     []MCPSubtaskInfo `json:"subtasks"`
	Dependencies []string         `json:"dependencies"`
	Complexity   *int             `json:"complexity,omitempty"`
	Details      string           `json:"details,omitempty"`
	CreatedAt    string           `json:"createdAt,omitempty"`
	UpdatedAt    string           `json:"updatedAt,omitempty"`
	CompletedAt  string           `json:"completedAt,omitempty"`
	DueAt        string           `json:"dueAt,omitempty"`
	SessionID    string           `json:"sessionId,omitempty"`
	TabID        string           `json:"tabId,omitempty"`
	TestStrategy string           `json:"testStrategy,omitempty"`
	RawJSON      string           `json:"rawJson,omitempty"`
}

// MCPSubtaskInfo represents a subtask for the frontend
type MCPSubtaskInfo struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Description  string   `json:"description,omitempty"`
	Status       string   `json:"status"`
	Details      string   `json:"details,omitempty"`
	CreatedAt    string   `json:"createdAt,omitempty"`
	Dependencies []string `json:"dependencies,omitempty"`
	ParentID     string   `json:"parentId,omitempty"`
	TestStrategy string   `json:"testStrategy,omitempty"`
	RawJSON      string   `json:"rawJson,omitempty"`
}

// convertMCPTask converts mcp.Task to MCPTaskInfo
func convertMCPTask(t mcp.Task) MCPTaskInfo {
	subtasks := make([]MCPSubtaskInfo, len(t.Subtasks))
	for i, st := range t.Subtasks {
		subtasks[i] = MCPSubtaskInfo{
			ID:           st.ID,
			Title:        st.Title,
			Description:  st.Description,
			Status:       st.Status,
			Details:      st.Details,
			CreatedAt:    st.CreatedAt,
			Dependencies: append([]string(nil), st.Dependencies...),
			ParentID:     st.ParentID,
			TestStrategy: st.TestStrategy,
			RawJSON:      st.RawJSON,
		}
	}

	tags := t.Tags
	if tags == nil {
		tags = []string{}
	}

	deps := t.Dependencies
	if deps == nil {
		deps = []string{}
	}

	return MCPTaskInfo{
		ID:           t.ID,
		Title:        t.Title,
		Description:  t.Description,
		Details:      t.Details,
		Status:       t.Status,
		Priority:     t.Priority,
		Tags:         tags,
		Subtasks:     subtasks,
		Dependencies: deps,
		Complexity:   t.Complexity,
		CreatedAt:    t.CreatedAt,
		UpdatedAt:    t.UpdatedAt,
		CompletedAt:  t.CompletedAt,
		DueAt:        t.DueAt,
		SessionID:    t.SessionID,
		TabID:        t.TabID,
		TestStrategy: t.TestStrategy,
		RawJSON:      t.RawJSON,
	}
}

// TaskMasterStatus returns the status of Task Master for a session
func (a *App) TaskMasterStatus(sessionID, expectedProjectID string) map[string]interface{} {
	result := map[string]interface{}{
		"initialized": false,
		"running":     false,
		"error":       nil,
	}
	release, guardErr := a.beginExpectedProjectReadWithSideEffects(expectedProjectID)
	if guardErr != nil {
		result["error"] = guardErr.Error()
		return result
	}
	defer release()

	tm, err := a.getTaskMasterMCP(sessionID)
	if err != nil {
		result["error"] = err.Error()
		return result
	}

	result["running"] = tm.IsRunning()
	result["initialized"] = true
	result["tools"] = len(tm.GetTools())

	return result
}

// TaskMasterInit initializes Task Master for a project
func (a *App) TaskMasterInit(sessionID, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	tm, err := a.getTaskMasterMCP(sessionID)
	if err != nil {
		return err
	}

	return tm.InitializeProject(false)
}

// TaskMasterParsePRD parses a PRD file into tasks
func (a *App) TaskMasterParsePRD(sessionID, prdContent string, numTasks int, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	tm, err := a.getTaskMasterMCP(sessionID)
	if err != nil {
		return err
	}

	sess, _ := a.storage.GetInstance(sessionID)
	if sess == nil {
		return fmt.Errorf("session not found")
	}

	// Write PRD content to file
	prdPath := sess.Path + "/.taskmaster/docs/prd.md"
	if err := os.MkdirAll(sess.Path+"/.taskmaster/docs", 0755); err != nil {
		return fmt.Errorf("failed to create docs directory: %w", err)
	}

	if err := os.WriteFile(prdPath, []byte(prdContent), 0644); err != nil {
		return fmt.Errorf("failed to write PRD file: %w", err)
	}

	return tm.ParsePRD(prdPath, numTasks, true)
}

// TaskMasterGetTasks returns all tasks from Task Master
func (a *App) TaskMasterGetTasks(sessionID, status, expectedProjectID string) ([]MCPTaskInfo, error) {
	release, err := a.beginExpectedProjectReadWithSideEffects(expectedProjectID)
	if err != nil {
		return nil, err
	}
	defer release()
	tm, err := a.getTaskMasterMCP(sessionID)
	if err != nil {
		return nil, err
	}

	response, err := tm.GetTasks(status, true)
	if err != nil {
		return nil, err
	}

	result := make([]MCPTaskInfo, len(response.Tasks))
	for i, t := range response.Tasks {
		result[i] = convertMCPTask(t)
	}

	return result, nil
}

// TaskMasterGetTask returns a specific task
func (a *App) TaskMasterGetTask(sessionID, taskID, expectedProjectID string) (*MCPTaskInfo, error) {
	release, err := a.beginExpectedProjectReadWithSideEffects(expectedProjectID)
	if err != nil {
		return nil, err
	}
	defer release()
	tm, err := a.getTaskMasterMCP(sessionID)
	if err != nil {
		return nil, err
	}

	task, err := tm.GetTask(taskID)
	if err != nil {
		return nil, err
	}

	info := convertMCPTask(*task)
	return &info, nil
}

// TaskMasterNextTask returns the next task to work on
func (a *App) TaskMasterNextTask(sessionID, expectedProjectID string) (*MCPTaskInfo, error) {
	release, err := a.beginExpectedProjectReadWithSideEffects(expectedProjectID)
	if err != nil {
		return nil, err
	}
	defer release()
	tm, err := a.getTaskMasterMCP(sessionID)
	if err != nil {
		return nil, err
	}

	task, err := tm.NextTask()
	if err != nil {
		return nil, err
	}

	if task == nil {
		return nil, nil
	}

	info := convertMCPTask(*task)
	return &info, nil
}

// TaskMasterSetStatus sets the status of a task
func (a *App) TaskMasterSetStatus(sessionID, taskID, status, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	tm, err := a.getTaskMasterMCP(sessionID)
	if err != nil {
		return err
	}

	return tm.SetTaskStatus(taskID, status)
}

// TaskMasterAddTask adds a new task
func (a *App) TaskMasterAddTask(sessionID, prompt string, research bool, priority, expectedProjectID string) (*MCPTaskInfo, error) {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return nil, err
	}
	defer done()
	tm, err := a.getTaskMasterMCP(sessionID)
	if err != nil {
		return nil, err
	}

	task, err := tm.AddTask(prompt, research, priority, nil)
	if err != nil {
		return nil, err
	}

	if task == nil {
		// Reload tasks to get the new one
		return nil, nil
	}

	info := convertMCPTask(*task)
	info.CreatedAt = time.Now().Format(time.RFC3339)
	return &info, nil
}

// TaskMasterAddManualTask adds a new task without AI (manual mode)
func (a *App) TaskMasterAddManualTask(sessionID, title, description, details, priority, expectedProjectID string) (*MCPTaskInfo, error) {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return nil, err
	}
	defer done()
	tm, err := a.getTaskMasterMCP(sessionID)
	if err != nil {
		return nil, err
	}

	task, err := tm.AddManualTask(title, description, details, priority, nil)
	if err != nil {
		return nil, err
	}

	if task == nil {
		// Reload tasks to get the new one
		return nil, nil
	}

	info := convertMCPTask(*task)
	info.CreatedAt = time.Now().Format(time.RFC3339)
	return &info, nil
}

// TaskMasterUpdateTask updates a task
func (a *App) TaskMasterUpdateTask(sessionID, taskID, prompt string, research bool, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	tm, err := a.getTaskMasterMCP(sessionID)
	if err != nil {
		return err
	}

	return tm.UpdateTask(taskID, prompt, research)
}

// TaskMasterUpdateSubtask updates a subtask with notes
func (a *App) TaskMasterUpdateSubtask(sessionID, subtaskID, prompt, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	tm, err := a.getTaskMasterMCP(sessionID)
	if err != nil {
		return err
	}

	return tm.UpdateSubtask(subtaskID, prompt)
}

// TaskMasterExpandTask expands a task into subtasks
func (a *App) TaskMasterExpandTask(sessionID, taskID string, research, force bool, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	tm, err := a.getTaskMasterMCP(sessionID)
	if err != nil {
		return err
	}

	return tm.ExpandTask(taskID, research, force, 0)
}

// TaskMasterExpandAll expands all eligible tasks
func (a *App) TaskMasterExpandAll(sessionID string, research bool, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	tm, err := a.getTaskMasterMCP(sessionID)
	if err != nil {
		return err
	}

	return tm.ExpandAllTasks(research, false)
}

// TaskMasterAnalyzeComplexity analyzes task complexity
func (a *App) TaskMasterAnalyzeComplexity(sessionID string, research bool, expectedProjectID string) (string, error) {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return "", err
	}
	defer done()
	tm, err := a.getTaskMasterMCP(sessionID)
	if err != nil {
		return "", err
	}

	report, err := tm.AnalyzeComplexity(research)
	if err != nil {
		return "", err
	}

	return report.Summary, nil
}

// TaskMasterRemoveTask removes a task
func (a *App) TaskMasterRemoveTask(sessionID, taskID, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	tm, err := a.getTaskMasterMCP(sessionID)
	if err != nil {
		return err
	}

	return tm.RemoveTask(taskID)
}

// TaskMasterSendToAgent sends a task as a prompt to the agent, the way
// SendTaskToAgent does.
func (a *App) TaskMasterSendToAgent(sessionID, taskID string, viewedWindow int, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	tm, err := a.getTaskMasterMCP(sessionID)
	if err != nil {
		return err
	}

	task, err := tm.GetTask(taskID)
	if err != nil {
		return err
	}

	prompt := mcp.FormatTaskForPrompt(task)
	inst, err := a.storage.GetInstance(sessionID)
	if err != nil {
		return err
	}
	log.Printf("[TaskMaster] SendToAgent taskID=%s tab=%q viewed=%d", taskID, task.TabID, viewedWindow)
	return inst.SendTaskToAgent(prompt, assignedTabIn(sessionID, task.SessionID, task.TabID), viewedWindow)
}

// StopTaskMaster stops the Task Master MCP server for a project
func (a *App) StopTaskMaster(sessionID, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	sess, err := a.storage.GetInstance(sessionID)
	if err != nil {
		return err
	}
	if sess.Path == "" {
		return fmt.Errorf("error.sessionNoPath")
	}
	projectPath := taskMasterProjectPath(sess.Path)

	for {
		taskMasterMu.Lock()
		starting := taskMasterStarts[projectPath]
		if starting == nil {
			tm := taskMasterCache[projectPath]
			delete(taskMasterCache, projectPath)
			taskMasterMu.Unlock()
			if tm != nil {
				return tm.Stop()
			}
			return nil
		}
		taskMasterMu.Unlock()
		// "Stop" must cancel startup too. Waiting passively here left the RPC
		// blocked through npx readiness and initialize/tools-list timeouts.
		if starting.cancel != nil {
			starting.cancel()
		}
		if starting.tm != nil {
			_ = starting.tm.Stop()
		}
		<-starting.done
	}
}

// TaskMasterAddSubtask adds a subtask to a task
func (a *App) TaskMasterAddSubtask(sessionID, taskID, title, description, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	tm, err := a.getTaskMasterMCP(sessionID)
	if err != nil {
		return err
	}

	_, err = tm.AddSubtask(taskID, title, description)
	return err
}

// TaskMasterRemoveSubtask removes a specific subtask
func (a *App) TaskMasterRemoveSubtask(sessionID, subtaskID, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	tm, err := a.getTaskMasterMCP(sessionID)
	if err != nil {
		return err
	}

	return tm.RemoveSubtask(subtaskID)
}

// TaskMasterClearSubtasks removes all subtasks from a task
func (a *App) TaskMasterClearSubtasks(sessionID, taskID, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	tm, err := a.getTaskMasterMCP(sessionID)
	if err != nil {
		return err
	}

	return tm.ClearSubtasks(taskID)
}

// TaskMasterSetSubtaskStatus sets the status of a subtask
func (a *App) TaskMasterSetSubtaskStatus(sessionID, subtaskID, status, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	tm, err := a.getTaskMasterMCP(sessionID)
	if err != nil {
		return err
	}

	return tm.SetSubtaskStatus(subtaskID, status)
}

// TaskMasterUpdateTaskDirect updates a task with direct field values (no AI).
// Modifies the tasks.json file directly instead of using MCP to avoid slow AI calls.
//
// The only TaskMaster method that bypasses getTaskMasterMCP, so it needs its own
// copy of the opt-in check. It spawns nothing, but it does write into the
// project's .taskmaster directory, which a disabled feature has no business
// touching either.
func (a *App) TaskMasterUpdateTaskDirect(sessionID, taskID, title, description, details, priority, dueAt, taskSessionID, tabID, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	if !a.taskMasterEnabled() {
		return fmt.Errorf("error.taskMasterDisabled")
	}

	sess, err := a.storage.GetInstance(sessionID)
	if err != nil {
		return fmt.Errorf("session not found: %w", err)
	}

	projectPath := sess.Path
	if projectPath == "" {
		return fmt.Errorf("error.sessionNoPath")
	}

	tasksFile := filepath.Join(projectPath, ".taskmaster", "tasks", "tasks.json")
	// Same rule as the local store's UpdateTask: a tab only means something
	// inside its session.
	if tabID != "" {
		taskSessionID = sessionID
	}
	return updateTaskMasterFileDirect(tasksFile, taskID, title, description, details, priority, dueAt, taskSessionID, tabID)
}

// updateTaskMasterFileDirect applies every field from the edit dialog to one
// Task Master snapshot and replaces the file once. Splitting deadline/session
// fields into the local task store made an MCP edit partially succeed and then
// report "task not found" from a different provider.
func updateTaskMasterFileDirect(tasksFile, taskID, title, description, details, priority, dueAt, taskSessionID, tabID string) error {
	return mcp.MutateTaskMasterFile(tasksFile, func(root map[string]interface{}) error {
		context, err := directEditTaskMasterContext(root, taskID)
		if err != nil {
			return err
		}
		tasks := context["tasks"].([]interface{})
		for _, rawTask := range tasks {
			task, ok := rawTask.(map[string]interface{})
			if !ok || taskMasterJSONID(task["id"]) != taskID {
				continue
			}
			task["title"] = title
			task["description"] = description
			task["details"] = details
			task["priority"] = priority
			if dueAt == "" {
				delete(task, "dueAt")
			} else {
				task["dueAt"] = dueAt
			}
			if taskSessionID == "" {
				delete(task, "sessionId")
			} else {
				task["sessionId"] = taskSessionID
			}
			// The dialog always sends the tab, so an empty one is a choice
			// to unassign rather than a field left untouched.
			if tabID == "" {
				delete(task, "tabId")
			} else {
				task["tabId"] = tabID
			}
			return nil
		}
		return fmt.Errorf("task %s disappeared from selected context", taskID)
	})
}

func directEditTaskMasterContext(root map[string]interface{}, taskID string) (map[string]interface{}, error) {
	if master, ok := root["master"].(map[string]interface{}); ok && taskMasterContextContains(master, taskID) {
		return master, nil
	}

	matches := make([]map[string]interface{}, 0, 1)
	for key, rawContext := range root {
		if key == "master" {
			continue
		}
		context, ok := rawContext.(map[string]interface{})
		if ok && taskMasterContextContains(context, taskID) {
			matches = append(matches, context)
		}
	}
	switch len(matches) {
	case 0:
		return nil, fmt.Errorf("task %s not found in tasks.json", taskID)
	case 1:
		return matches[0], nil
	default:
		return nil, fmt.Errorf("task %s is ambiguous across %d Task Master contexts", taskID, len(matches))
	}
}

func taskMasterContextContains(context map[string]interface{}, taskID string) bool {
	tasks, ok := context["tasks"].([]interface{})
	if !ok {
		return false
	}
	for _, rawTask := range tasks {
		if task, ok := rawTask.(map[string]interface{}); ok && taskMasterJSONID(task["id"]) == taskID {
			return true
		}
	}
	return false
}

func taskMasterJSONID(value interface{}) string {
	if number, ok := value.(json.Number); ok {
		return number.String()
	}
	return fmt.Sprint(value)
}

// TaskMasterAddDependency adds a dependency to a task
func (a *App) TaskMasterAddDependency(sessionID, taskID, dependsOnID, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	tm, err := a.getTaskMasterMCP(sessionID)
	if err != nil {
		return err
	}

	return tm.AddDependency(taskID, dependsOnID)
}

// TaskMasterRemoveDependency removes a dependency from a task
func (a *App) TaskMasterRemoveDependency(sessionID, taskID, dependsOnID, expectedProjectID string) error {
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	tm, err := a.getTaskMasterMCP(sessionID)
	if err != nil {
		return err
	}

	return tm.RemoveDependency(taskID, dependsOnID)
}

// defaultCopyCleanAgents wrap their own output at the pane's width, with real
// newlines and a margin, so their copied text is cleaned unless chosen otherwise.
// Measured on live panes; see frontend/src/lib/utils/copyText.ts.
var defaultCopyCleanAgents = []string{string(session.AgentClaude), string(session.AgentCodex)}

func copyCleanAgentsOrDefault(agents []string) []string {
	if agents == nil {
		return append([]string(nil), defaultCopyCleanAgents...)
	}
	return agents
}
