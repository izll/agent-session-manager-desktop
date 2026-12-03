// Package projectgate decides when an operation may touch the active project.
//
// Two things can pull a project out from under an operation: a switch to
// another project, which retargets storage, and shutdown. And a second process
// may have the same project open, in which case this one only looks. Every
// operation that reads with side effects, or changes anything, passes through
// a Gate first, so none of the three can land halfway through it.
package projectgate

import (
	"errors"
	"fmt"
	"sync"
)

// Gate pins the active project for the length of an operation.
//
// The zero value is ready to use and owns nothing: every mutation is refused
// until the owner sets Locked.
type Gate struct {
	// Mu pins the active project. Operations hold it for reading for their
	// whole length; a project switch and shutdown hold it for writing.
	Mu sync.RWMutex
	// TransitionMu lets only one project switch or shutdown run at a time.
	TransitionMu sync.Mutex
	// Locked is true when this process owns the active project's lock.
	// OtherInstancePID is the process that owns it instead (0 if none).
	// Both are guarded by Mu. Without the lock this process only observes,
	// so a second one on the same project cannot fight over its sessions.
	Locked           bool
	OtherInstancePID int

	// mutationMu serialises mutations: storage guards each call, but an
	// operation's load/change/save, or its tmux side effect and the save after
	// it, would lose fields to an overlapping one.
	mutationMu sync.Mutex
	// intentMu guards the two intents below, and is held while a reader takes
	// Mu, so an intent is never announced between the check and the lock.
	intentMu     sync.Mutex
	switching    bool
	shuttingDown bool
}

// ActiveProject reports the project storage targets right now. ok is false
// while there is no storage yet. It is asked under Mu, after the gate is
// passed, because only then can a switch no longer change the answer.
type ActiveProject func() (projectID string, ok bool)

var errReadOnly = errors.New("project is read-only in this application instance")

// BeginMutation admits an operation that changes the active project. The
// returned func ends it.
func (g *Gate) BeginMutation() (func(), error) {
	g.mutationMu.Lock()
	if err := g.lockRead(); err != nil {
		g.mutationMu.Unlock()
		return nil, err
	}
	if !g.Locked {
		g.Mu.RUnlock()
		g.mutationMu.Unlock()
		return nil, errReadOnly
	}
	return func() {
		g.Mu.RUnlock()
		g.mutationMu.Unlock()
	}, nil
}

// BeginExpectedMutation additionally pins a frontend-captured project
// identity. This is needed by delayed UI writes: session IDs are not globally
// unique, so a debounce started in one project must not land in another one
// after a switch changes the storage target.
func (g *Gate) BeginExpectedMutation(expectedProjectID string, active ActiveProject) (func(), error) {
	done, err := g.BeginMutation()
	if err != nil {
		return nil, err
	}
	if err := checkExpected(expectedProjectID, active); err != nil {
		done()
		return nil, err
	}
	return done, nil
}

// BeginReadWithSideEffects admits a read that still acts on the project —
// starts something, or writes outside storage — and so needs the lock, but
// may run alongside other such reads.
func (g *Gate) BeginReadWithSideEffects() (func(), error) {
	if err := g.lockRead(); err != nil {
		return nil, err
	}
	if !g.Locked {
		g.Mu.RUnlock()
		return nil, errReadOnly
	}
	return g.Mu.RUnlock, nil
}

// BeginExpectedReadWithSideEffects is BeginReadWithSideEffects pinned to the
// project the frontend saw, as BeginExpectedMutation is.
func (g *Gate) BeginExpectedReadWithSideEffects(expectedProjectID string, active ActiveProject) (func(), error) {
	done, err := g.BeginReadWithSideEffects()
	if err != nil {
		return nil, err
	}
	if err := checkExpected(expectedProjectID, active); err != nil {
		done()
		return nil, err
	}
	return done, nil
}

// BeginTerminalAttach admits a terminal attach to a session of the expected
// project. It only answers yes or no: a refused attach is not an error to
// report, the terminal simply stays detached.
func (g *Gate) BeginTerminalAttach(expectedProjectID string, active ActiveProject) (func(), bool) {
	if err := g.lockRead(); err != nil {
		return nil, false
	}
	if !g.Locked {
		g.Mu.RUnlock()
		return nil, false
	}
	if current, ok := active(); !ok || current != expectedProjectID {
		g.Mu.RUnlock()
		return nil, false
	}
	return g.Mu.RUnlock, true
}

// BeginSwitch announces a project switch, so that from now on new operations
// are refused instead of queueing behind the switch's write lock.
func (g *Gate) BeginSwitch() error {
	g.intentMu.Lock()
	defer g.intentMu.Unlock()
	if g.shuttingDown {
		return fmt.Errorf("application is shutting down")
	}
	if g.switching {
		return fmt.Errorf("project switch already in progress")
	}
	g.switching = true
	return nil
}

// EndSwitch lets operations in again after a switch.
func (g *Gate) EndSwitch() {
	g.intentMu.Lock()
	g.switching = false
	g.intentMu.Unlock()
}

// BeginShutdown waits out a running switch and refuses every operation from
// then on. There is no way back: the process is ending.
func (g *Gate) BeginShutdown() {
	g.TransitionMu.Lock()
	g.intentMu.Lock()
	g.shuttingDown = true
	g.intentMu.Unlock()
}

// EndShutdown releases what BeginShutdown took; operations stay refused.
func (g *Gate) EndShutdown() {
	g.TransitionMu.Unlock()
}

// lockRead closes the small gap between checking the switch intent and
// acquiring Mu. Holding intentMu through RLock means a switch either observes
// this operation as an existing reader and cancels it, or announces its intent
// first and the operation is refused.
func (g *Gate) lockRead() error {
	g.intentMu.Lock()
	if g.shuttingDown {
		g.intentMu.Unlock()
		return fmt.Errorf("application is shutting down")
	}
	if g.switching {
		g.intentMu.Unlock()
		return fmt.Errorf("project switch in progress")
	}
	g.Mu.RLock()
	g.intentMu.Unlock()
	return nil
}

func checkExpected(expectedProjectID string, active ActiveProject) error {
	current, ok := active()
	if !ok || current != expectedProjectID {
		return fmt.Errorf("active project changed: expected %q, got %q", expectedProjectID, current)
	}
	return nil
}
