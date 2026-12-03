package main

import (
	"context"
	"log"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/izll/agent-session-manager-desktop/session"
)

// Quitting, and the sessions running on this computer.
//
// Quitting the app used to leave every session running in the multiplexer. That
// is still one choice; the other is to stop them, and then the next launch must
// find them exactly as after a reboot: not running, and offered back — each with
// the tabs that were running — by the same restart offer (interrupted_work.go).
//
// So stopping on quit does what a reboot leaves behind, on purpose: a fresh record
// of what runs, the sessions stopped the way StopSession stops them (resume ids and
// tab folders saved first), but kept in that record rather than forgotten, and
// marked as lost with the machine. That last part matters because the multiplexer
// may well stay up, for the user's own sessions; a record still naming it would
// read as "ended on its own" next time, and be dropped.
//
// Only this computer's sessions: a server's keep running, as they would through a
// reboot here. And only the projects no other window holds.

// QuitPlan is what the window needs to ask the right question on quitting.
type QuitPlan struct {
	// Running is how many sessions run on this computer, of the projects this
	// window may close.
	Running int `json:"running"`
	// Mode is the quit setting: "" asks, "stop" or "keep".
	Mode string `json:"mode"`
}

// The quit setting, as stored: asking is the default, stored as empty.
const (
	quitAsk  = ""
	quitStop = "stop"
	quitKeep = "keep"
)

func normalQuitMode(mode string) string {
	switch mode {
	case quitStop, quitKeep:
		return mode
	}
	return quitAsk
}

// quitConfirmed lets the window close once the question has been answered.
var quitConfirmed atomic.Bool

// projectsToCloseOnQuit leaves out the projects another live window holds.
func projectsToCloseOnQuit(ids []string, locked func(string) (bool, int), self int) []string {
	var closable []string
	for _, id := range ids {
		if held, pid := locked(id); held && pid != self {
			continue
		}
		closable = append(closable, id)
	}
	return closable
}

// beforeClose is the window's OnBeforeClose: true keeps it open. Every way of
// closing — the title bar's button, Alt+F4, the window manager — is held until the
// window has asked, and asks once: with sessions running and the setting on "ask",
// the session question is that confirmation, otherwise the plain one (QuitPlan).
// The answer comes back through QuitApp, which lets the close through.
func (a *App) beforeClose(ctx context.Context) bool {
	if quitConfirmed.Load() {
		return false
	}
	emitEvent(ctx, "app:quit-requested")
	return true
}

// QuitPlan tells the window what to ask before quitting.
func (a *App) QuitPlan() QuitPlan {
	plan := QuitPlan{Running: a.runningForQuit()}
	if _, _, settings, err := a.storage.LoadAllWithSettings(); err == nil && settings != nil {
		plan.Mode = normalQuitMode(settings.QuitStopsSessions)
	}
	return plan
}

// QuitApp is the answer to the quit question: stop this computer's sessions or not,
// remembered for next time if asked to, and then quit.
func (a *App) QuitApp(stopSessions, remember bool) error {
	if remember {
		mode := quitKeep
		if stopSessions {
			mode = quitStop
		}
		if err := a.storage.UpdateSettings(func(settings *session.Settings) { settings.QuitStopsSessions = mode }); err != nil {
			log.Printf("[quit] could not remember the choice: %v", err)
		}
	}
	if stopSessions {
		a.stopSessionsForQuit()
	}
	quitConfirmed.Store(true)
	quitWindow(a.ctx)
	return nil
}

// closableProjects are the projects whose sessions quitting may stop.
func (a *App) closableProjects() []string {
	ids := []string{""}
	if data, err := a.storage.LoadProjects(); err == nil {
		for _, project := range data.Projects {
			ids = append(ids, project.ID)
		}
	}
	return projectsToCloseOnQuit(ids, a.storage.IsProjectLocked, os.Getpid())
}

// localSessionNames lists the multiplexer sessions running on this computer.
func localSessionNames(ctx context.Context) map[string]bool {
	commandCtx, cancel := context.WithTimeout(ctx, session.TmuxCommandTimeout)
	defer cancel()
	names := map[string]bool{}
	output, err := session.LocalExecutor.Output(commandCtx, "list-sessions", "-F", "#{session_name}")
	if err != nil {
		return names // no server running: nothing runs
	}
	for _, name := range strings.Split(string(output), "\n") {
		if name = strings.TrimSpace(name); name != "" {
			names[name] = true
		}
	}
	return names
}

// localRunning picks a project's sessions that run on this computer now.
func localRunning(instances []*session.Instance, live map[string]bool) []*session.Instance {
	var running []*session.Instance
	for _, inst := range instances {
		if inst.ServerID == "" && live[inst.TmuxSessionName()] {
			running = append(running, inst)
		}
	}
	return running
}

// runningForQuit counts the sessions quitting could stop.
func (a *App) runningForQuit() int {
	live := localSessionNames(context.Background())
	if len(live) == 0 {
		return 0
	}
	count := 0
	for _, projectID := range a.closableProjects() {
		instances, _, err := a.storage.LoadAllForProject(projectID)
		if err != nil {
			continue
		}
		count += len(localRunning(instances, live))
	}
	return count
}

// stopSessionsForQuit stops this computer's sessions as a reboot would, and
// answers how many it stopped.
func (a *App) stopSessionsForQuit() int {
	ctx := context.Background()
	live := localSessionNames(ctx)
	if len(live) == 0 {
		return 0
	}
	stopped := 0
	for _, projectID := range a.closableProjects() {
		// The active project's sessions are edited under its lock, as anywhere else.
		done := func() {}
		if projectID == a.storage.GetActiveProjectID() {
			if release, err := a.beginProjectMutation(); err == nil {
				done = release
			}
		}
		stopped += a.stopProjectForQuit(ctx, projectID, live)
		done()
	}
	return stopped
}

func (a *App) stopProjectForQuit(ctx context.Context, projectID string, live map[string]bool) int {
	instances, _, err := a.storage.LoadAllForProject(projectID)
	if err != nil {
		log.Printf("[quit] could not load project %q: %v", projectID, err)
		return 0
	}
	targets := localRunning(instances, live)
	if len(targets) == 0 {
		return 0
	}
	for _, inst := range targets {
		inst.Status = session.StatusRunning
	}

	// What runs, as it stands now: the record a reboot would have found.
	if err := recordRunning(ctx, a.storage, projectID, instances, multiplexerProbe{}, &a.runningStops, time.Now()); err != nil {
		log.Printf("[quit] could not record what runs in %q: %v", projectID, err)
	}

	var stoppedIDs []string
	for _, inst := range targets {
		// A poll pass already under way must not write this one back as running.
		a.runningStops.note(inst.ID, "", time.Now())
		stopCtx, cancel := context.WithTimeout(ctx, 2*session.TmuxCommandTimeout)
		err := inst.StopContext(stopCtx)
		cancel()
		if err != nil {
			log.Printf("[quit] could not stop %s: %v", inst.Name, err)
			continue
		}
		if err := a.storage.UpdateInstanceForProject(projectID, inst); err != nil {
			log.Printf("[quit] could not save %s: %v", inst.Name, err)
		}
		stoppedIDs = append(stoppedIDs, inst.ID)
	}

	if err := a.storage.UpdateRunningSnapshot(projectID, func(snapshot *session.RunningSnapshot) bool {
		changed := false
		for _, id := range stoppedIDs {
			changed = snapshot.MarkLostToQuit(id) || changed
		}
		return changed
	}); err != nil {
		log.Printf("[quit] could not mark the stopped sessions in %q: %v", projectID, err)
	}
	return len(stoppedIDs)
}
