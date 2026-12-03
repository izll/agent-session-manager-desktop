package main

import (
	"context"
	"log"
	"os"
	"time"

	"github.com/izll/agent-session-manager-desktop/core/ideapi"
)

// A window started while a headless instance (asmgr-desktop --serve, as the IDE
// plugin starts it) owns the project takes the project over: the headless one only
// stood in for a window that was not there. It is asked to end, and the window
// claims the project once its lock is free. The plugin reconnects by itself.
//
// A project owned by another window is left alone: that one is the user's.

// headlessHandoffWait is how long a window waits for the headless instance to let go
// before starting without the project, read-only, as it always could.
const headlessHandoffWait = 5 * time.Second

// headlessHandoff asks the owner of the project to end, when that owner is headless.
// Its fields are seams: the lock, the discovery file and the request.
type headlessHandoff struct {
	// owner says whether some process holds the project's lock, and which.
	owner func() (locked bool, pid int)
	// find reads the IDE discovery file of pid.
	find func(pid int) (ideapi.Info, bool)
	// ask asks that instance to end.
	ask  func(ctx context.Context, info ideapi.Info) error
	wait time.Duration
	poll time.Duration
}

// run reports whether the project was handed over: the headless owner agreed and
// let go of the lock within the wait.
func (h headlessHandoff) run(ctx context.Context) bool {
	locked, pid := h.owner()
	if !locked || pid == os.Getpid() {
		return false
	}
	info, ok := h.find(pid)
	if !ok || !info.Headless {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, h.wait)
	defer cancel()
	if err := h.ask(ctx, info); err != nil {
		log.Printf("[ide] the headless instance (pid %d) did not give the project up: %v", pid, err)
		return false
	}
	tick := time.NewTicker(h.poll)
	defer tick.Stop()
	for {
		if locked, _ := h.owner(); !locked {
			log.Printf("[ide] took the project over from the headless instance (pid %d)", pid)
			return true
		}
		select {
		case <-ctx.Done():
			log.Printf("[ide] the headless instance (pid %d) still holds the project; opening it read-only", pid)
			return false
		case <-tick.C:
		}
	}
}

// takeProjectFromHeadless runs the handoff for the active project, before the window
// claims it.
func (a *App) takeProjectFromHeadless(ctx context.Context) {
	dir, err := ideapi.Folder()
	if err != nil {
		return
	}
	project := a.storage.GetActiveProjectID()
	headlessHandoff{
		owner: func() (bool, int) { return a.storage.IsProjectLocked(project) },
		find:  func(pid int) (ideapi.Info, bool) { return ideapi.Read(dir, pid) },
		ask:   ideapi.RequestShutdown,
		wait:  headlessHandoffWait,
		poll:  100 * time.Millisecond,
	}.run(ctx)
}
