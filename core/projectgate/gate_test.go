package projectgate

import (
	"strings"
	"testing"
	"time"
)

func activeIs(id string) ActiveProject { return func() (string, bool) { return id, true } }

func noStorage() (string, bool) { return "", false }

// Without the project's lock this process only observes.
func TestUnownedProjectRefusesEverythingThatActs(t *testing.T) {
	var g Gate
	if _, err := g.BeginMutation(); err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Fatalf("mutation: %v", err)
	}
	if _, err := g.BeginReadWithSideEffects(); err == nil {
		t.Fatal("read with side effects admitted without the lock")
	}
	if _, ok := g.BeginTerminalAttach("p", activeIs("p")); ok {
		t.Fatal("attach admitted without the lock")
	}
	// A refusal must not leave the read lock behind.
	if !g.Mu.TryLock() {
		t.Fatal("a refused operation still holds Mu")
	}
	g.Mu.Unlock()
}

func TestMutationsRunOneAtATime(t *testing.T) {
	g := Gate{Locked: true}
	done, err := g.BeginMutation()
	if err != nil {
		t.Fatal(err)
	}
	second := make(chan func(), 1)
	go func() {
		d, err := g.BeginMutation()
		if err != nil {
			t.Error(err)
		}
		second <- d
	}()
	select {
	case <-second:
		t.Fatal("a second mutation ran alongside the first")
	case <-time.After(50 * time.Millisecond):
	}
	done()
	select {
	case d := <-second:
		d()
	case <-time.After(5 * time.Second):
		t.Fatal("the second mutation never ran")
	}
}

// Operations started during a switch are refused rather than queued behind
// it, and let in again once it ends.
func TestSwitchRefusesNewOperations(t *testing.T) {
	g := Gate{Locked: true}
	if err := g.BeginSwitch(); err != nil {
		t.Fatal(err)
	}
	if err := g.BeginSwitch(); err == nil {
		t.Fatal("two switches at once")
	}
	if _, err := g.BeginMutation(); err == nil || !strings.Contains(err.Error(), "switch in progress") {
		t.Fatalf("mutation during a switch: %v", err)
	}
	g.EndSwitch()
	done, err := g.BeginMutation()
	if err != nil {
		t.Fatalf("after the switch: %v", err)
	}
	done()
}

func TestShutdownIsFinal(t *testing.T) {
	g := Gate{Locked: true}
	g.BeginShutdown()
	g.EndShutdown()
	if _, err := g.BeginReadWithSideEffects(); err == nil || !strings.Contains(err.Error(), "shutting down") {
		t.Fatalf("read after shutdown: %v", err)
	}
	if err := g.BeginSwitch(); err == nil {
		t.Fatal("switch admitted after shutdown")
	}
}

// A delayed write captured in one project must not land in another.
func TestExpectedProjectMustStillBeActive(t *testing.T) {
	g := Gate{Locked: true}
	if _, err := g.BeginExpectedMutation("a", activeIs("b")); err == nil || !strings.Contains(err.Error(), `expected "a", got "b"`) {
		t.Fatalf("mutation for another project: %v", err)
	}
	if _, err := g.BeginExpectedReadWithSideEffects("a", activeIs("b")); err == nil {
		t.Fatal("read for another project admitted")
	}
	if _, ok := g.BeginTerminalAttach("a", activeIs("b")); ok {
		t.Fatal("attach for another project admitted")
	}
	if _, ok := g.BeginTerminalAttach("", noStorage); ok {
		t.Fatal("attach admitted before there is storage")
	}
	done, err := g.BeginExpectedMutation("a", activeIs("a"))
	if err != nil {
		t.Fatal(err)
	}
	done()
	release, ok := g.BeginTerminalAttach("a", activeIs("a"))
	if !ok {
		t.Fatal("attach to the active project refused")
	}
	release()
	if !g.Mu.TryLock() {
		t.Fatal("Mu still held after every operation ended")
	}
	g.Mu.Unlock()
}
