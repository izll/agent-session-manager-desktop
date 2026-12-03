package tabmodel

import (
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/izll/agent-session-manager-desktop/session"
	"github.com/izll/agent-session-manager-desktop/tokenusage"
)

// CacheTTL is how long a tab's model, read from its agent's log, is taken as
// current. A log is read up to LogTail from its end, so not every second for
// every tab; a /model switch shows within this.
const CacheTTL = 30 * time.Second

// Cache keeps the model of every live agent tab for a client that shows them
// all at once, such as the IDE's session list. Reading is Refresh's, outside
// any caller's lock: logs are slow to read, and a snapshot should not wait on
// them. The zero value is not ready; use NewCache.
type Cache struct {
	roots tokenusage.Roots
	// read is ForInstance, replaced in tests.
	read func(inst *session.Instance, windowIdx int, roots tokenusage.Roots) Model

	mu       sync.Mutex
	readings map[string]reading
	// busy: a Refresh is reading logs. One at a time, or a snapshot asked
	// for while the loop reads would read everything twice.
	busy atomic.Bool
}

type reading struct {
	model Model
	at    time.Time
}

// NewCache reads from this machine's log directories. Without them it reads
// nothing, and the tabs show without a model.
func NewCache() *Cache {
	roots, _ := tokenusage.DefaultRoots()
	return &Cache{roots: roots, read: ForInstance, readings: map[string]reading{}}
}

func cacheKey(sessionID string, index int) string { return sessionID + ":" + strconv.Itoa(index) }

// Refresh reads the model of every live agent tab of the running local
// sessions whose reading is older than CacheTTL. A call while another reads
// returns at once: that one is bringing the same tabs up to date.
func (c *Cache) Refresh(instances []*session.Instance, now time.Time) {
	if !c.busy.CompareAndSwap(false, true) {
		return
	}
	defer c.busy.Store(false)
	for _, inst := range instances {
		if inst.Status != session.StatusRunning || inst.ServerID != "" {
			continue
		}
		for _, index := range liveAgentTabs(inst) {
			key := cacheKey(inst.ID, index)
			c.mu.Lock()
			last, known := c.readings[key]
			c.mu.Unlock()
			if known && now.Sub(last.at) < CacheTTL {
				continue
			}
			model := c.read(inst, index, c.roots)
			c.mu.Lock()
			c.readings[key] = reading{model: model, at: now}
			c.mu.Unlock()
		}
	}
}

// Of answers from the readings: the model and effort last read for a tab, or
// nothing when it has not been read yet.
func (c *Cache) Of(sessionID string, index int) (model, effort string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	r := c.readings[cacheKey(sessionID, index)]
	return r.model.Model, r.model.Effort
}

// liveAgentTabs are the tabs of inst that are not stopped and run an agent.
func liveAgentTabs(inst *session.Instance) []int {
	var out []int
	if !inst.MainWindowStopped && inst.Agent != session.AgentTerminal {
		out = append(out, inst.GetMainWindowIndex())
	}
	for _, fw := range inst.FollowedWindows {
		agent := fw.Agent
		if agent == "" {
			agent = inst.Agent
		}
		if !fw.Stopped && agent != session.AgentTerminal {
			out = append(out, fw.Index)
		}
	}
	return out
}
