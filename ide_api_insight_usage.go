package main

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/izll/agent-session-manager-desktop/core/ideapi"
)

// The dashboard's numbers for the IDE: the tokens used, added up here as the dashboard
// adds them up in its interface, and the activity statistics.

const (
	// ideTokensKept is how long a report is kept. Making one walks every project's
	// sessions, and the dashboard itself does it no more often than this.
	ideTokensKept = 5 * time.Second
	// ideTokenSessions is how many sessions a report names, the largest first. A year
	// of folders outside the app can be thousands.
	ideTokenSessions = 200
)

type ideTokens struct {
	turn ideTurn
	mu   sync.Mutex
	last ideapi.TokenReport
	at   time.Time
}

// forget makes the next question read anew.
func (k *ideTokens) forget() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.at = time.Time{}
}

func (k *ideTokens) kept(days int) (ideapi.TokenReport, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.last, k.last.Days == days && !k.at.IsZero() && time.Since(k.at) < ideTokensKept
}

// TokenReport is of every project and machine, whichever project is open, and answers
// from what has been counted so far.
func (b *ideBackend) TokenReport(ctx context.Context, days int) (ideapi.TokenReport, error) {
	ctx, cancel := context.WithTimeout(ctx, ideSlowBudget)
	defer cancel()
	kept := &b.insight.tokens
	return inTurn(ctx, &kept.turn, func() (ideapi.TokenReport, error) {
		if report, ok := kept.kept(days); ok {
			return report, nil
		}
		began := time.Now()
		found, err := b.app.GetTokenUsage(days)
		if err != nil {
			return ideapi.TokenReport{}, err
		}
		report := tokenReportOf(found, days)
		kept.mu.Lock()
		kept.last, kept.at = report, began
		kept.mu.Unlock()
		return report, nil
	})
}

// RefreshTokens is what the dashboard does when it is opened.
func (b *ideBackend) RefreshTokens() error {
	b.app.RefreshTokenUsage()
	b.insight.tokens.forget()
	return nil
}

func addTokens(to *ideapi.TokenSums, item TokenUsageItem) {
	to.Input += item.Input
	to.Output += item.Output
	to.CacheRead += item.CacheRead
	to.CacheWrite += item.CacheWrite
	to.Responses += item.Responses
	if item.Subagent {
		to.Subagent += item.Input + item.Output + item.CacheWrite
	}
}

// tokenGroups adds up by key; the dashboard's groupUsage, for one way of grouping.
type tokenGroups[T any] struct {
	order []*T
	byKey map[string]*T
}

func (g *tokenGroups[T]) at(key string, first func() T) *T {
	if group, ok := g.byKey[key]; ok {
		return group
	}
	if g.byKey == nil {
		g.byKey = map[string]*T{}
	}
	group := first()
	g.byKey[key] = &group
	g.order = append(g.order, &group)
	return &group
}

// largestFirst lists the groups by what they newly used, then by name, so the order
// does not change from one answer to the next.
func (g *tokenGroups[T]) largestFirst(of func(*T) (int64, string)) []T {
	slices.SortStableFunc(g.order, func(x, y *T) int {
		xNew, xName := of(x)
		yNew, yName := of(y)
		return cmp.Or(cmp.Compare(yNew, xNew), cmp.Compare(xName, yName))
	})
	out := make([]T, len(g.order))
	for i, group := range g.order {
		out[i] = *group
	}
	return out
}

func tokenReportOf(found *TokenUsageReport, days int) ideapi.TokenReport {
	report := ideapi.TokenReport{Days: days, Scanning: found.Scanning}
	var sessions tokenGroups[ideapi.TokenSession]
	var projects tokenGroups[ideapi.TokenProject]
	var models tokenGroups[ideapi.TokenModel]
	var machines tokenGroups[ideapi.TokenMachine]
	for _, m := range found.Machines {
		machines.at(m.ID, func() ideapi.TokenMachine {
			return ideapi.TokenMachine{ID: m.ID, Name: m.Name, Local: m.Local, Enabled: m.Enabled, LastScanAt: unixTime(m.LastScanUnix), Error: m.Error}
		})
	}
	conversations := map[string]bool{}
	last := map[string]int64{}
	for _, item := range found.Items {
		addTokens(&report.Total, item)
		// The default project's ID is empty in storage, as is that of none.
		project := ideapi.TokenProject{}
		if item.SessionID != "" {
			project = ideapi.TokenProject{ID: ideapi.ProjectID(item.ProjectID), Name: cmp.Or(item.ProjectName, "Default")}
		}
		addTokens(&projects.at(project.ID, func() ideapi.TokenProject { return project }).TokenSums, item)
		addTokens(&models.at(item.Model, func() ideapi.TokenModel { return ideapi.TokenModel{Model: item.Model} }).TokenSums, item)
		addTokens(&machines.at(item.Machine, func() ideapi.TokenMachine {
			return ideapi.TokenMachine{ID: item.Machine, Name: item.MachineName, Enabled: true}
		}).TokenSums, item)

		// Outside the app a line is a folder, not each conversation in it.
		key := "session:" + item.SessionID
		if item.SessionID == "" {
			key = "folder:" + item.Machine + ":" + item.Cwd
		}
		one := sessions.at(key, func() ideapi.TokenSession {
			return ideapi.TokenSession{SessionID: item.SessionID, Name: item.SessionName, ProjectID: project.ID, ProjectName: project.Name,
				Machine: item.Machine, Folder: item.Cwd, Agents: []string{}, Models: []string{}}
		})
		addTokens(&one.TokenSums, item)
		one.Agents = withText(one.Agents, item.Agent)
		one.Models = withText(one.Models, item.Model)
		if conversation := key + "\x00" + item.Machine + "\x00" + item.Conversation; !conversations[conversation] {
			conversations[conversation] = true
			one.Conversations++
		}
		last[key] = max(last[key], item.LastUnix)
		one.LastAt = unixTime(last[key])
	}
	report.Sessions = sessions.largestFirst(func(s *ideapi.TokenSession) (int64, string) {
		return s.New(), s.SessionID + "\x00" + s.Machine + "\x00" + s.Folder
	})
	report.SessionCount = len(report.Sessions)
	report.Sessions = report.Sessions[:min(len(report.Sessions), ideTokenSessions)]
	report.Projects = projects.largestFirst(func(p *ideapi.TokenProject) (int64, string) { return p.New(), p.ID })
	report.Models = models.largestFirst(func(m *ideapi.TokenModel) (int64, string) { return m.New(), m.Model })
	report.Machines = machines.largestFirst(func(m *ideapi.TokenMachine) (int64, string) { return m.New(), m.ID })
	return report
}

func withText(list []string, value string) []string {
	if value == "" || slices.Contains(list, value) {
		return list
	}
	return append(list, value)
}

// unixTime is a Unix time as the API writes them; 0 is none.
func unixTime(seconds int64) string {
	if seconds == 0 {
		return ""
	}
	return ideTime(time.Unix(seconds, 0))
}

func (b *ideBackend) ActivityReport(project string, days int) (out ideapi.ActivityReport, err error) {
	err = b.read(project, func() error {
		out = activityReportOf(b.app.GetProjectActivityStatistics(ideapi.StorageID(project), days))
		return nil
	})
	return out, err
}

func activityReportOf(s ProjectActivityStatistics) ideapi.ActivityReport {
	totals := func(busy, waiting, idle, observed, events int64) ideapi.ActivityTotals {
		return ideapi.ActivityTotals{ActivityTimes: ideapi.ActivityTimes{BusyMs: busy, WaitingMs: waiting, IdleMs: idle},
			ObservedMs: observed, WaitingEvents: events}
	}
	out := ideapi.ActivityReport{Days: s.Days, RecordingFrom: sameTime(s.RecordingFrom), UpdatedAt: sameTime(s.UpdatedAt),
		Total:       totals(s.Summary.BusyMs, s.Summary.WaitingMs, s.Summary.IdleMs, s.Summary.ObservedMs, s.Summary.WaitingEvents),
		BusyPercent: s.Summary.BusyPercent}
	for _, day := range s.Series {
		out.Series = append(out.Series, ideapi.ActivityDay{Date: day.Date,
			ActivityTimes: ideapi.ActivityTimes{BusyMs: day.BusyMs, WaitingMs: day.WaitingMs, IdleMs: day.IdleMs}})
	}
	for _, a := range s.Agents {
		out.Agents = append(out.Agents, ideapi.ActivityAgent{Agent: a.Agent, SharePercent: a.SharePercent,
			ActivityTotals: totals(a.BusyMs, a.WaitingMs, a.IdleMs, a.ObservedMs, a.WaitingEvents)})
	}
	for _, one := range s.Sessions {
		agents := []string{}
		for _, agent := range strings.Split(one.Agents, ",") {
			agents = withText(agents, strings.TrimSpace(agent))
		}
		out.Sessions = append(out.Sessions, ideapi.ActivitySession{SessionID: one.SessionID, Name: one.SessionName, Agents: agents,
			ActivityTotals: totals(one.BusyMs, one.WaitingMs, one.IdleMs, one.ObservedMs, one.WaitingEvents)})
	}
	return out
}
