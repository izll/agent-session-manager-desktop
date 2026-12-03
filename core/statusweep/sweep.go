// Package statusweep reads what every running session of the active project is
// doing — activity, status line, per-tab state — once per tick, and keeps the
// project's records of it current: conversation IDs, terminal directories,
// activity times and what is running.
//
// It lives outside the desktop app so a headless daemon sweeps the same way:
// the same detection, the same caching of quiet tabs, the same rule that only
// the process owning the project writes anything.
package statusweep

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/izll/agent-session-manager-desktop/core/projectgate"
	"github.com/izll/agent-session-manager-desktop/core/view"
	"github.com/izll/agent-session-manager-desktop/session"
)

// Interval is how often Run sweeps. One second feels "live" in the sidebar;
// a pass reads its sessions in parallel, so 1 Hz scales even with many running
// agents.
const Interval = time.Second

// sweepBudget is how long one pass over every session may take.
//
// Above the emitter's tick so an ordinary pass is never cut short, and far
// below the point where a wedged server would make the sidebar look frozen.
const sweepBudget = 5 * time.Second

// maxConcurrentSessions caps the fan-out, matching the cap the storage layer
// already applies to its own status refresh.
const maxConcurrentSessions = 16

// Recorder keeps the record of what is running, which the next launch after a
// reboot offers to bring back. It is handed every pass and paces itself.
type Recorder interface {
	RecordRunning(ctx context.Context, projectID string, instances []*session.Instance, passStart time.Time)
}

// RecorderFunc adapts a plain function, so an owner can record with an
// unexported method.
type RecorderFunc func(ctx context.Context, projectID string, instances []*session.Instance, passStart time.Time)

// RecordRunning calls f.
func (f RecorderFunc) RecordRunning(ctx context.Context, projectID string, instances []*session.Instance, passStart time.Time) {
	f(ctx, projectID, instances, passStart)
}

// Observation is what one agent tab was doing in a pass, for the activity
// statistics.
type Observation struct {
	SessionID   string
	SessionName string
	WindowIdx   int
	TabName     string
	Agent       string
	Activity    string
}

// Update is one pass: what a frontend is sent, and beside it the observations
// for whoever keeps statistics, which no frontend is sent.
type Update struct {
	view.SidebarUpdate
	Observations []Observation `json:"-"`
}

// Sweeper sweeps the active project's sessions. Storage, Gate and Readings are
// required; the rest is optional.
type Sweeper struct {
	Storage *session.Storage
	// Gate pins the project for the length of a pass, and says whether this
	// process owns it. Without ownership the pass only reads: a second
	// process on the same project must not write over the owner's records.
	Gate *projectgate.Gate
	// Readings must outlive the passes: it is what lets a quiet tab be
	// answered without reading its screen again.
	Readings *TabReadings
	// Recorder keeps the record of what is running; nil keeps none.
	Recorder Recorder
	// TerminalDirsDue says whether this pass saves where the terminal tabs
	// are. One query per terminal tab, for a value that changes only when
	// someone runs cd, so the owner paces it. Nil never saves.
	TerminalDirsDue func(now time.Time) bool
	// AllTabs sends every tab of every session in TabStatuses. Off, only the
	// agent tabs of sessions with more than one are sent, which is all the
	// desktop sidebar lists; ForSidebar makes that out of a pass with every tab.
	AllTabs bool
	// Paused skips Run's tick while it says so, as the desktop does while the
	// user types. Nil never pauses.
	Paused func() bool
}

// Run sweeps every Interval until ctx ends, and hands each pass to sink.
func (s *Sweeper) Run(ctx context.Context, sink func(Update)) {
	ticker := time.NewTicker(Interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			if s.Paused != nil && s.Paused() {
				continue
			}
			sink(s.Sweep(ctx))
		case <-ctx.Done():
			return
		}
	}
}

// sessionResult is one session's part of a pass.
type sessionResult struct {
	terminalOutput time.Time
	instID         string
	activity       string
	statusLine     string
	spinnerText    string
	tabs           []view.TabStatusInfo
	unavailable    []view.TabAvailability
	observations   []Observation
}

// Sweep makes one pass over the active project's running sessions.
func (s *Sweeper) Sweep(ctx context.Context) Update {
	// Before the load, whose status reads are what the record of running
	// sessions is built from: a stop after this moment wins over them.
	passStart := time.Now()
	s.Gate.Mu.RLock()
	mayPersist := s.Gate.Locked
	defer s.Gate.Mu.RUnlock()

	result := Update{SidebarUpdate: view.SidebarUpdate{
		Activities:      make(map[string]string),
		StatusLines:     make(map[string]string),
		SpinnerTexts:    make(map[string]string),
		TabStatuses:     make(map[string][]view.TabStatusInfo),
		TabAvailability: make(map[string][]view.TabAvailability),
		LastActive:      make(map[string]string),
	}}

	projectID, instances, _, err := s.Storage.LoadAllWithProjectSnapshotContext(ctx)
	if err != nil {
		return result
	}
	result.ProjectID = projectID

	session.SnapshotLocalWindows(ctx, instances)

	// Phase 1: auto-detect + persist session IDs (sequential; touches storage).
	// Phase 2 (below) runs the tmux capture + detection in parallel across
	// sessions so total wall time scales with max-per-session work rather
	// than sum-per-session work.
	type detectJob struct {
		inst   *session.Instance
		states map[int]session.TabState
	}
	var jobs []detectJob

	// Where the terminal tabs are, saved while the sessions run. Stopping a
	// session saves it too, but a machine that shuts down or restarts never
	// stops anything, and the terminals came back where they had last been
	// stopped. Not on every tick: one query per terminal tab, for a value that
	// changes only when someone runs cd.
	saveTerminalDirs := s.TerminalDirsDue != nil && s.TerminalDirsDue(time.Now())

	terminalDirs := map[string]map[int]string{}
	for _, inst := range instances {
		if ctx.Err() != nil {
			return result
		}
		if inst.Status != session.StatusRunning {
			continue
		}

		if mayPersist {
			s.captureResumeIDs(ctx, projectID, inst)
		}
		states := inst.TabStatesContext(ctx)
		if s.followConversations(ctx, projectID, inst, states, mayPersist) {
			result.ConversationsChanged = true
		}

		if mayPersist && saveTerminalDirs {
			if dirs := inst.TerminalDirsNow(ctx); len(dirs) > 0 {
				terminalDirs[inst.ID] = dirs
			}
		}

		jobs = append(jobs, detectJob{inst: inst, states: states})
	}
	if mayPersist && len(terminalDirs) > 0 {
		if err := s.Storage.RecordTerminalDirsForProject(projectID, terminalDirs); err != nil {
			log.Printf("[SidebarPoll] failed to save terminal directories: %v", err)
		}
	}

	// What is running, and in which tabs, for the next launch after a reboot.
	// Only by the instance that owns the project.
	if mayPersist && s.Recorder != nil {
		s.Recorder.RecordRunning(ctx, projectID, instances, passStart)
	}

	// Phase 2: run detection in parallel. isSpinnerAnimating() sleeps 60ms
	// between two tmux captures to decide if a spinner is still rotating —
	// that sleep serialised across many agents was the wall-time cost that
	// made 1s ticks infeasible. Doing it per-session concurrently keeps
	// total time roughly at the slowest single session.
	resultsCh := make(chan sessionResult, len(jobs))

	// A deadline per session, and a cap on how many run at once.
	//
	// Without the deadline one session on a slow server withheld the entire
	// tick — the results channel is drained after every goroutine finishes —
	// so the sidebar stopped updating for local sessions too. Without the cap,
	// every session on an unreachable server held a goroutine and a pending
	// helper request for the full command timeout, on every tick of every
	// poller.
	//
	// A session that misses the deadline simply contributes nothing this pass
	// and is picked up by the next one; its last known state stays on screen.
	sweepCtx, cancelSweep := context.WithTimeout(ctx, sweepBudget)
	defer cancelSweep()
	slots := make(chan struct{}, maxConcurrentSessions)

	var wg sync.WaitGroup
	for _, job := range jobs {
		wg.Add(1)
		go func(inst *session.Instance, states map[int]session.TabState) {
			defer wg.Done()
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			case <-sweepCtx.Done():
				return
			}
			resultsCh <- s.readSession(sweepCtx, inst, states)
		}(job.inst, job.states)
	}
	wg.Wait()
	close(resultsCh)

	// When an agent was last seen working, for the sidebar's activity ordering.
	//
	// "waiting" counts as activity — a session holding a permission prompt is
	// very much where the work is, and often the one to go back to.
	//
	// One timestamp for the whole tick, so every session seen working in it
	// carries the same time. This alone does not keep their order stable —
	// the stamp is sent to the second, and a session that misses a busy
	// reading in one tick still falls a second behind — which is why the
	// sidebar treats everything active within the last minute as working now
	// and orders those by name (utils/activityOrder.ts).
	activeNow := make(map[string]time.Time)
	lastOutput := make(map[string]time.Time)
	tickTime := time.Now()
	for sr := range resultsCh {
		result.Activities[sr.instID] = sr.activity
		if sr.activity == "busy" || sr.activity == "waiting" {
			activeNow[sr.instID] = tickTime
		} else if !sr.terminalOutput.IsZero() {
			lastOutput[sr.instID] = sr.terminalOutput
		}
		if sr.statusLine != "" {
			result.StatusLines[sr.instID] = sr.statusLine
		}
		if sr.spinnerText != "" {
			result.SpinnerTexts[sr.instID] = sr.spinnerText
		}
		if len(sr.unavailable) > 0 {
			result.TabAvailability[sr.instID] = sr.unavailable
		}
		if tabs := tabsToReport(sr, s.AllTabs); tabs != nil {
			result.TabStatuses[sr.instID] = tabs
		}
		result.Observations = append(result.Observations, sr.observations...)
	}

	addNewTerminalOutput(activeNow, lastOutput, instances)

	// Persist the activity marks. The instances above were loaded fresh from
	// disk for this tick and are discarded with it, so setting the field on
	// them would be forgotten a second later — it has to go back to storage.
	if mayPersist && len(activeNow) > 0 {
		if err := s.Storage.RecordActivityForProject(projectID, activeNow); err != nil {
			log.Printf("[SidebarPoll] failed to record session activity times: %v", err)
		}
	}

	// Send every session's ordering time, not just the ones active right now.
	// The session list is reloaded only on events, so this poll is what keeps
	// the activity ordering current; a session left out would keep whatever
	// time it was loaded with.
	for _, inst := range instances {
		at := view.LastActivityTime(inst)
		if seen, ok := activeNow[inst.ID]; ok && seen.After(at) {
			at = seen
		}
		if stamp := view.FormatSessionTimestamp(at); stamp != "" {
			result.LastActive[inst.ID] = stamp
		}
	}

	return result
}

// tabsToReport picks what TabStatuses carries for one session: by default the
// agent tabs, and only when there is more than one of them, because that is
// when the desktop sidebar lists a session's tabs at all. With allTabs, every
// tab the pass read, terminals and runners included.
func tabsToReport(sr sessionResult, allTabs bool) []view.TabStatusInfo {
	if allTabs {
		if len(sr.tabs) > 0 {
			return sr.tabs
		}
		return nil
	}
	return sidebarTabs(sr.tabs)
}

// sidebarTabs is what the desktop sidebar lists of a session's tabs: its agent
// tabs, when there is more than one of them; nothing otherwise.
func sidebarTabs(tabs []view.TabStatusInfo) []view.TabStatusInfo {
	var agents []view.TabStatusInfo
	for _, tab := range tabs {
		if tab.Agent != string(session.AgentTerminal) {
			agents = append(agents, tab)
		}
	}
	if len(agents) > 1 {
		return agents
	}
	return nil
}

// ForSidebar is a pass swept with AllTabs as a pass without it would have been,
// which is what the desktop sidebar is sent. One sweep with every tab then serves
// both the sidebar and a client that shows every tab, such as the IDE's.
//
// The maps other than TabStatuses are shared with u, not copied: a pass is not
// changed once it is made.
func ForSidebar(u view.SidebarUpdate) view.SidebarUpdate {
	out := u
	out.TabStatuses = make(map[string][]view.TabStatusInfo, len(u.TabStatuses))
	for id, tabs := range u.TabStatuses {
		if listed := sidebarTabs(tabs); listed != nil {
			out.TabStatuses[id] = listed
		}
	}
	return out
}

// tabWindow is one tab of a session as a pass reads it.
type tabWindow struct {
	idx      int
	agent    session.AgentType
	name     string
	hideLine bool
	// runCommand is set only for a runner tab, and stopped says
	// its window was parked rather than left running.
	runCommand string
	stopped    bool
}

// sessionTabs lists the tabs of a session a pass reads, main first.
func sessionTabs(inst *session.Instance) []tabWindow {
	mainAgent := inst.Agent
	if mainAgent == "" {
		mainAgent = session.AgentClaude
	}
	mainWindowIdx := inst.GetMainWindowIndex()

	windows := []tabWindow{{idx: mainWindowIdx, agent: mainAgent, name: inst.Name, hideLine: inst.HideStatusLine}}
	// An old store can hold two records for one index. They are one
	// pane, with one reading; listing both gave the UI two tabs under
	// one key, which a keyed list refuses by throwing.
	listed := map[int]bool{mainWindowIdx: true}
	for _, fw := range inst.FollowedWindows {
		// A stopped tab has nothing to report — except a runner,
		// whose whole point is that it can be started again. Leaving
		// it out took its ▶ away the moment it was stopped.
		if listed[fw.Index] || (fw.Stopped && fw.RunCommand == "") {
			continue
		}
		listed[fw.Index] = true
		name := fw.Name
		if name == "" {
			name = string(fw.Agent)
		}
		windows = append(windows, tabWindow{
			idx: fw.Index, agent: fw.Agent, name: name,
			hideLine: fw.HideStatusLine, runCommand: fw.RunCommand, stopped: fw.Stopped,
		})
	}
	return windows
}

// readSession reads every tab of one session, from memory where its screen
// cannot have changed, and sums them up for the session's own row.
func (s *Sweeper) readSession(ctx context.Context, inst *session.Instance, states map[int]session.TabState) sessionResult {
	windows := sessionTabs(inst)

	// One listing for the whole session, and only when a runner tab
	// is present: it is a tmux round trip per machine, and nothing
	// else in this loop needs it.
	paneState := map[int]session.WindowInfo{}
	for _, w := range windows {
		if w.runCommand == "" {
			continue
		}
		for _, listed := range inst.GetWindowList() {
			paneState[listed.Index] = listed
		}
		break
	}

	var tabStatuses []view.TabStatusInfo
	validActivityWindows := make(map[int]bool)
	highestActivity := session.ActivityIdle
	bestWindowIdx := 0

	for wi, w := range windows {
		readingKey := tabReadingKey(inst.ID, w.idx)
		readAt := time.Now()
		// Not a runner, whose run state comes from elsewhere.
		if w.runCommand == "" {
			if read, ok := s.Readings.usable(readingKey, states, w.idx, readAt); ok {
				validActivityWindows[w.idx] = true
				status := read.status
				status.Agent = string(w.agent)
				status.Name = w.name
				status.HideStatusLine = w.hideLine
				tabStatuses = append(tabStatuses, status)
				if read.activity == session.ActivityWaiting {
					highestActivity = session.ActivityWaiting
					bestWindowIdx = wi
				}
				continue
			}
		}
		reading := inst.ReadTabContext(ctx, w.idx)
		activity, activityValid := reading.Activity, reading.Valid
		validActivityWindows[w.idx] = activityValid
		info := inst.GetStatusInfoForWindowContext(ctx, w.idx, w.agent)

		line := session.StripANSI(info.StatusLine)
		line = strings.ReplaceAll(line, "\n", " ")
		line = strings.ReplaceAll(line, "\r", "")
		line = strings.TrimSpace(line)
		if len(line) > 100 {
			line = line[:97] + "..."
		}

		yolo := inst.DetectYoloStateForWindowContext(ctx, w.idx)
		tabStatuses = append(tabStatuses, view.TabStatusInfo{
			RunCommand:      w.runCommand,
			RunState:        runState(w.runCommand, w.stopped, paneState[w.idx]),
			WindowIdx:       w.idx,
			Agent:           string(w.agent),
			Name:            w.name,
			Activity:        activityName(activity),
			StatusLine:      line,
			SpinnerText:     info.SpinnerText,
			Yolo:            yolo.On,
			YoloNotInEffect: yolo.NotInEffect,
			Unreachable:     !inst.WindowReachable(w.idx),
			Missing:         tabWindowMissing(inst, w.idx, activityValid),
			HideStatusLine:  w.hideLine,
			Update:          reading.Update,
		})
		s.Readings.store(readingKey, states, w.idx, readAt, activity, activityValid, tabStatuses[len(tabStatuses)-1])

		if activity == session.ActivityWaiting {
			highestActivity = session.ActivityWaiting
			bestWindowIdx = wi
		} else if activity == session.ActivityBusy && highestActivity != session.ActivityWaiting {
			highestActivity = session.ActivityBusy
			bestWindowIdx = wi
		}
	}

	sr := sessionResult{instID: inst.ID, activity: activityName(highestActivity), tabs: tabStatuses}
	sr.terminalOutput = inst.LastTerminalOutputFrom(states, time.Now())
	if len(tabStatuses) > 0 {
		best := tabStatuses[bestWindowIdx]
		sr.statusLine = best.StatusLine
		sr.spinnerText = best.SpinnerText
	}
	for _, ts := range tabStatuses {
		if ts.Unreachable || ts.Missing {
			sr.unavailable = append(sr.unavailable, view.TabAvailability{
				WindowIdx: ts.WindowIdx, Unreachable: ts.Unreachable, Missing: ts.Missing,
			})
		}
		if ts.Agent != string(session.AgentTerminal) && validActivityWindows[ts.WindowIdx] {
			sr.observations = append(sr.observations, Observation{
				SessionID:   inst.ID,
				SessionName: inst.Name,
				WindowIdx:   ts.WindowIdx,
				TabName:     ts.Name,
				Agent:       ts.Agent,
				Activity:    ts.Activity,
			})
		}
	}
	return sr
}

// activityName is how an activity is spelled for a frontend.
func activityName(activity session.SessionActivity) string {
	switch activity {
	case session.ActivityBusy:
		return "busy"
	case session.ActivityWaiting:
		return "waiting"
	}
	return "idle"
}

// runState says how a runner tab's command is doing.
//
// Three answers, and the third is the reason this exists: a command that
// exited non-zero looks exactly like one that finished, and the tab bar
// should not report a failed build as simply done. A pane stopped by a
// signal — which is what ■ does — reports no status and counts as stopped,
// not failed: the user asked for it.
func runState(runCommand string, stopped bool, pane session.WindowInfo) string {
	if runCommand == "" {
		return ""
	}
	if stopped {
		return "stopped"
	}
	// No listing for this index: its window is gone, which is the same
	// position as never started.
	if pane.Index == 0 && pane.Name == "" {
		return "stopped"
	}
	if !pane.Dead {
		return "running"
	}
	if pane.ExitStatus > 0 {
		return "failed"
	}
	return "stopped"
}

// tabWindowMissing reports a tab on a server whose server answered but has no
// live window for it.
//
// Read from the activity check the poll has already made, which fails for
// exactly that — so no extra round trip per tab per poll. That check also
// fails on a passing capture error, which the pane only consults once an
// attach has failed, so a stray reading there costs nothing.
func tabWindowMissing(inst *session.Instance, windowIdx int, activityValid bool) bool {
	if activityValid || inst.ServerForWindow(windowIdx) == "" {
		return false
	}
	return inst.WindowReachable(windowIdx)
}

// addNewTerminalOutput counts a terminal tab's output as the session's activity. Only
// when it is newer than what is known: most ticks nothing has been printed, and a time
// in this map means a write to the file.
func addNewTerminalOutput(active, lastOutput map[string]time.Time, instances []*session.Instance) {
	for _, inst := range instances {
		if at, ok := lastOutput[inst.ID]; ok && at.After(inst.LastActiveAt) {
			active[inst.ID] = at
		}
	}
}
