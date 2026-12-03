// Package bootstrap is the part of starting up that every front end shares:
// what has to be true of the process before the first session is read, started
// or attached to. The desktop app runs it from its startup; a headless daemon
// runs the same, and gets the same storage and the same tmux setup.
//
// Claiming the project is a separate, explicit step (ClaimProject): a process
// that only watches must be able to start without taking the lock from the one
// that owns the project.
package bootstrap

import (
	"errors"
	"log"

	"github.com/izll/agent-session-manager-desktop/core/projectgate"
	"github.com/izll/agent-session-manager-desktop/session"
)

// Options are what differs between the processes that start up.
type Options struct {
	// Debug turns on the verbose session diagnostics.
	Debug bool
	// BeforeStorage runs once PATH is repaired and before storage opens. It is
	// where an owner installs the session hooks that must already be in place
	// when the first session is read from disk — routing one to its server,
	// say — because every place that loads a session before them gets it
	// unrouted. Nil runs nothing.
	BeforeStorage func()
}

// refreshPatterns is replaced in tests: the real one reaches the network.
var refreshPatterns = session.RefreshPatterns

// Init prepares the process and opens storage. The error is storage's: every
// other step only improves on what is already in place, so none of them can
// fail the start.
func Init(opts Options) (*session.Storage, error) {
	// Repair PATH before anything shells out. A GUI launch on macOS inherits an
	// empty PATH — launchctl reports none — so tmux and the agents are invisible
	// to a Finder-started app while the same binary works from a terminal.
	session.EnsureToolPath()
	session.DebugLogging = opts.Debug

	if opts.BeforeStorage != nil {
		opts.BeforeStorage()
	}

	// Refresh the activity-detection patterns in the background. Agents reword
	// their prompts on their own schedule, and a changed phrase means a waiting
	// agent goes unnoticed; this makes that fixable by editing a file rather
	// than by shipping a release. Off the startup path because it reaches the
	// network, and every failure leaves the patterns already in place.
	go refreshPatterns()

	storage, err := session.NewStorage()
	if err != nil {
		return nil, err
	}
	// Before anything can start a session: reopening interrupted ones at
	// start needs the size they ran at, and no terminal has one yet.
	session.ConfigureStartSize(storage.StartSizePath())

	// Server-wide, so it also covers the mirror sessions made for attaching —
	// those never go through session start-up.
	session.ConfigureClipboardForwarding()
	return storage, nil
}

// ClaimProject takes the active project's lock for this process and records
// the outcome in gate.
//
// Two processes on the same project attach to the same tmux sessions and rip
// each other's terminals out, so only one may own it. When another live process
// holds the lock, its PID is recorded instead and this one only observes: the
// gate refuses its mutations and attaches. Startup is never aborted for it.
func ClaimProject(storage *session.Storage, gate *projectgate.Gate) {
	err := storage.LockProjectForUse(storage.GetActiveProjectID())

	gate.Mu.Lock()
	defer gate.Mu.Unlock()
	if err == nil {
		gate.Locked = true
		return
	}
	var locked *session.ErrProjectLocked
	if errors.As(err, &locked) {
		gate.OtherInstancePID = locked.PID
		log.Printf("[lock] project already open in pid %d — terminal attaches disabled to protect its tmux sessions", locked.PID)
		return
	}
	log.Printf("[lock] could not acquire project lock: %v", err)
}
