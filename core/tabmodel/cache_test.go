package tabmodel

import (
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/izll/agent-session-manager-desktop/session"
	"github.com/izll/agent-session-manager-desktop/tokenusage"
)

// countingCache reads a fixed model and counts the reads per tab.
func countingCache() (*Cache, func() map[string]int) {
	var mu sync.Mutex
	reads := map[string]int{}
	c := &Cache{readings: map[string]reading{}, read: func(inst *session.Instance, idx int, _ tokenusage.Roots) Model {
		mu.Lock()
		reads[cacheKey(inst.ID, idx)]++
		mu.Unlock()
		return Model{Model: "claude-opus-5-5", Effort: "high"}
	}}
	return c, func() map[string]int {
		mu.Lock()
		defer mu.Unlock()
		out := map[string]int{}
		for k, v := range reads {
			out[k] = v
		}
		return out
	}
}

// Only the live agent tabs of running local sessions are read: a terminal runs no
// model, a stopped tab none now, and a server's logs are on the server.
func TestTheCacheReadsLiveLocalAgentTabsOnly(t *testing.T) {
	c, reads := countingCache()
	running := &session.Instance{ID: "a", Agent: session.AgentClaude, Status: session.StatusRunning,
		FollowedWindows: []session.FollowedWindow{
			{Index: 1, Agent: session.AgentTerminal},
			{Index: 2, Agent: session.AgentCodex},
			{Index: 3, Agent: session.AgentCodex, Stopped: true},
			{Index: 4}, // the session's own agent
		}}
	stopped := &session.Instance{ID: "b", Agent: session.AgentClaude}
	remote := &session.Instance{ID: "c", Agent: session.AgentClaude, Status: session.StatusRunning, ServerID: "srv"}
	c.Refresh([]*session.Instance{running, stopped, remote}, time.Now())
	want := map[string]int{"a:0": 1, "a:2": 1, "a:4": 1}
	if got := reads(); !reflect.DeepEqual(got, want) {
		t.Fatalf("read %v, want %v", got, want)
	}
	if model, effort := c.Of("a", 2); model != "claude-opus-5-5" || effort != "high" {
		t.Fatalf("a:2 = %q %q", model, effort)
	}
	if model, _ := c.Of("a", 1); model != "" {
		t.Fatalf("a terminal has a model: %q", model)
	}
}

// A reading holds for CacheTTL; after it, the log is read again.
func TestTheCacheRereadsAfterItsTTL(t *testing.T) {
	c, reads := countingCache()
	inst := &session.Instance{ID: "a", Agent: session.AgentClaude, Status: session.StatusRunning}
	now := time.Now()
	c.Refresh([]*session.Instance{inst}, now)
	c.Refresh([]*session.Instance{inst}, now.Add(CacheTTL-time.Second))
	if got := reads()["a:0"]; got != 1 {
		t.Fatalf("read %d times within the TTL", got)
	}
	c.Refresh([]*session.Instance{inst}, now.Add(CacheTTL))
	if got := reads()["a:0"]; got != 2 {
		t.Fatalf("read %d times after the TTL", got)
	}
}

// A refresh asked for while one reads returns at once instead of reading again.
func TestTheCacheReadsOneRefreshAtATime(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	var reads int
	c := &Cache{readings: map[string]reading{}, read: func(*session.Instance, int, tokenusage.Roots) Model {
		reads++
		close(entered)
		<-release
		return Model{}
	}}
	inst := []*session.Instance{{ID: "a", Agent: session.AgentClaude, Status: session.StatusRunning}}
	done := make(chan struct{})
	go func() { c.Refresh(inst, time.Now()); close(done) }()
	<-entered
	c.Refresh(inst, time.Now())
	close(release)
	<-done
	if reads != 1 {
		t.Fatalf("read %d times", reads)
	}
}
