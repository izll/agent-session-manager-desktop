package main

import (
	"context"
	"errors"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/izll/agent-session-manager-desktop/core/ideapi"
)

// fakeOwner holds the project lock as pid until asked to let go, then lets go
// after letGoAfter checks — or never, with a negative one.
type fakeOwner struct {
	pid        int
	headless   bool
	letGoAfter int32
	refuse     error
	asked      atomic.Int32
	checks     atomic.Int32
}

func (f *fakeOwner) handoff() headlessHandoff {
	return headlessHandoff{
		owner: func() (bool, int) {
			if f.asked.Load() > 0 && f.letGoAfter >= 0 && f.checks.Add(1) > f.letGoAfter {
				return false, 0
			}
			return f.pid != 0, f.pid
		},
		find: func(pid int) (ideapi.Info, bool) {
			if pid != f.pid {
				return ideapi.Info{}, false
			}
			return ideapi.Info{PID: pid, Port: 1, Token: "t", Headless: f.headless}, true
		},
		ask: func(context.Context, ideapi.Info) error {
			f.asked.Add(1)
			return f.refuse
		},
		wait: 300 * time.Millisecond,
		poll: 5 * time.Millisecond,
	}
}

// A headless owner is asked to go, and the window waits for its lock to free.
func TestAWindowTakesTheProjectFromAHeadlessOwner(t *testing.T) {
	owner := &fakeOwner{pid: 4242, headless: true, letGoAfter: 3}
	if !owner.handoff().run(context.Background()) {
		t.Fatal("not handed over")
	}
	if owner.asked.Load() != 1 {
		t.Fatalf("asked %d times", owner.asked.Load())
	}
}

// Another window, no owner, this process, or an owner the IDE cannot find: nobody
// is asked anything.
func TestAWindowLeavesOtherOwnersAlone(t *testing.T) {
	for name, owner := range map[string]*fakeOwner{
		"a window":     {pid: 4242, headless: false},
		"nobody":       {pid: 0, headless: true},
		"this process": {pid: os.Getpid(), headless: true},
	} {
		if owner.handoff().run(context.Background()) || owner.asked.Load() != 0 {
			t.Errorf("%s: asked %d times", name, owner.asked.Load())
		}
	}
	unknown := &fakeOwner{pid: 4242, headless: true}
	h := unknown.handoff()
	h.find = func(int) (ideapi.Info, bool) { return ideapi.Info{}, false }
	if h.run(context.Background()) || unknown.asked.Load() != 0 {
		t.Error("an owner without a discovery file was asked")
	}
}

// A refusal, or a lock that is not let go within the wait: the window opens
// read-only, as it always could, without hanging on.
func TestAHandoffThatFailsLeavesTheWindowReadOnly(t *testing.T) {
	refusing := &fakeOwner{pid: 4242, headless: true, letGoAfter: 0, refuse: errors.New("not-headless")}
	if refusing.handoff().run(context.Background()) {
		t.Fatal("handed over after a refusal")
	}
	stuck := &fakeOwner{pid: 4242, headless: true, letGoAfter: -1}
	start := time.Now()
	if stuck.handoff().run(context.Background()) {
		t.Fatal("handed over while the lock was held")
	}
	if waited := time.Since(start); waited > 2*time.Second {
		t.Fatalf("waited %v", waited)
	}
}

// The real request, against the real server of a headless app: it answers and ends.
func TestAHeadlessAppEndsWhenAWindowAsks(t *testing.T) {
	app := ideTestApp(t)
	quit := make(chan struct{})
	app.quitHeadless = func() { close(quit) }
	app.startIDEAPI(true)
	defer app.stopIDEAPI()
	dir, _ := ideapi.Folder()
	info, ok := ideapi.Read(dir, os.Getpid())
	if !ok {
		t.Fatal("no discovery file")
	}
	if err := ideapi.RequestShutdown(context.Background(), info); err != nil {
		t.Fatal(err)
	}
	select {
	case <-quit:
	case <-time.After(5 * time.Second):
		t.Fatal("not ended")
	}
}
