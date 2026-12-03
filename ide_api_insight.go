package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/izll/agent-session-manager-desktop/core/ideapi"
	"github.com/izll/agent-session-manager-desktop/session"
)

// What the IDE asks about the sessions beyond their list (core/ideapi/insight.go):
// here their git and GitHub, the conversations open twice and the work a restart
// interrupted. Asked for when it is shown, answered from the app's own readers and
// their caches; nothing here runs on its own.

const (
	// ideInsightWorkers bounds the processes one question starts side by side.
	ideInsightWorkers = 4
	// ideGitBudget is how long one question about git may take. The tabs not read by
	// then are left out; one slow disk must not hold the rest back.
	ideGitBudget = 10 * time.Second
	// ideSlowBudget is how long a client waits for what can take long: gh, the
	// histories read again. The work goes on, so asked again it is there.
	ideSlowBudget = 45 * time.Second
)

var errIDEStillReading = ideapi.Refusal{Status: http.StatusServiceUnavailable, Message: "this is still being read; ask again"}

// ideInsight is what these answers are kept in between questions.
type ideInsight struct {
	git    ideGitAhead
	github ideGitHub
	search ideSearch
	tokens ideTokens
}

// ideTurn lets one piece of work of a kind run at a time. The app's readers cannot be
// stopped halfway, so what a client gives up on runs to its end: without this, a search
// for every letter typed would pile up.
type ideTurn struct {
	once sync.Once
	held chan struct{}
}

// inTurn does work when it is its turn, and gives up on it — before it began, or
// leaving it running — when ctx ends.
func inTurn[T any](ctx context.Context, turn *ideTurn, work func() (T, error)) (T, error) {
	turn.once.Do(func() { turn.held = make(chan struct{}, 1) })
	var none T
	gaveUp := func() error {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return errIDEStillReading
		}
		return ctx.Err()
	}
	// Both can be ready, and select then picks either.
	if ctx.Err() != nil {
		return none, gaveUp()
	}
	select {
	case turn.held <- struct{}{}:
	case <-ctx.Done():
		return none, gaveUp()
	}
	type result struct {
		value T
		err   error
	}
	finished := make(chan result, 1)
	go func() {
		defer func() {
			// The server catches a panic of its own goroutines; this is not one.
			if r := recover(); r != nil {
				log.Printf("[ide] %v\n%s", r, debug.Stack())
				finished <- result{err: errors.New("the app failed at this; its log says how")}
			}
			<-turn.held
		}()
		value, err := work()
		finished <- result{value, err}
	}()
	select {
	case r := <-finished:
		return r.value, r.err
	case <-ctx.Done():
		return none, gaveUp()
	}
}

// eachOf does something for every item, a few side by side.
func eachOf[T any](items []T, do func(T)) {
	work := make(chan T)
	var wg sync.WaitGroup
	for range min(ideInsightWorkers, len(items)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for item := range work {
				do(item)
			}
		}()
	}
	for _, item := range items {
		work <- item
	}
	close(work)
	wg.Wait()
}

// ── Git ─────────────────────────────────────────────────────────────────────

// ideGitAhead keeps how far a branch is ahead of its upstream, which the window does
// not count. With what was read of the branch: after a push or a commit that differs,
// and the old number is not used for it.
type ideGitAhead struct {
	mu   sync.Mutex
	kept map[string]keptAhead
}

type keptAhead struct {
	info  GitBranchInfo
	ahead int
	until time.Time
}

func (g *ideGitAhead) of(ctx context.Context, path string, info GitBranchInfo) int {
	if info.Upstream == "" {
		return 0
	}
	info.Path = ""
	now := time.Now()
	g.mu.Lock()
	entry, ok := g.kept[path]
	g.mu.Unlock()
	if ok && entry.info == info && now.Before(entry.until) {
		return entry.ahead
	}
	output, err := runGitStdout(ctx, path, "rev-list", "--count", "@{upstream}..HEAD")
	ahead, notANumber := strconv.Atoi(strings.TrimSpace(output))
	if err != nil || notANumber != nil {
		return 0
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	for old, entry := range g.kept {
		if now.After(entry.until) {
			delete(g.kept, old)
		}
	}
	if g.kept == nil {
		g.kept = map[string]keptAhead{}
	}
	g.kept[path] = keptAhead{info: info, ahead: ahead, until: now.Add(gitBranchCacheTTL)}
	return ahead
}

// ideGitBranch is getGitBranchAtPath, from the same cache and into it, that ends with
// ctx and tells an answer from a reading that did not finish: shown as one, that would
// make the branch vanish from the list for a moment.
func ideGitBranch(ctx context.Context, path string) (GitBranchInfo, bool) {
	normalized := normalizedDashboardPath(path)
	if normalized == "" {
		return GitBranchInfo{}, true
	}
	now := time.Now()
	gitBranchMu.Lock()
	entry, ok := gitBranchCache[normalized]
	gitBranchMu.Unlock()
	if ok && now.Before(entry.expiresAt) {
		return entry.info, true
	}
	info, complete := readGitBranch(ctx, normalized)
	if complete {
		gitBranchMu.Lock()
		gitBranchCache[normalized] = gitBranchCacheEntry{info: info, expiresAt: now.Add(gitBranchCacheTTL)}
		gitBranchMu.Unlock()
	}
	return info, complete
}

// GitStates reads each folder once, however many of the tabs are in it: they mostly
// share one repository.
func (b *ideBackend) GitStates(ctx context.Context, project string, refs []ideapi.TabRef) (out []ideapi.TabGit, err error) {
	err = b.read(project, func() error {
		out = b.gitStates(ctx, refs)
		return ctx.Err()
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (b *ideBackend) gitStates(ctx context.Context, refs []ideapi.TabRef) []ideapi.TabGit {
	ctx, cancel := context.WithTimeout(ctx, ideGitBudget)
	defer cancel()
	type folder struct {
		once     sync.Once
		state    ideapi.TabGit
		complete bool
	}
	var mu sync.Mutex
	folders := map[string]*folder{}
	found := make([]*ideapi.TabGit, len(refs))
	places := make([]int, len(refs))
	for i := range places {
		places[i] = i
	}
	eachOf(places, func(i int) {
		ref := refs[i]
		if ctx.Err() != nil {
			return
		}
		tab, err := b.tab(ref.SessionID, ref.Index)
		if err != nil {
			return
		}
		if tab.remote() {
			_, path := tab.inst.TabPlacement(ref.Index)
			found[i] = &ideapi.TabGit{SessionID: ref.SessionID, Index: ref.Index, Path: path, OnServer: true}
			return
		}
		path := b.app.GetTabWorkingDirectory(ref.SessionID, ref.Index)
		mu.Lock()
		f := folders[path]
		if f == nil {
			f = &folder{}
			folders[path] = f
		}
		mu.Unlock()
		f.once.Do(func() {
			var info GitBranchInfo
			if info, f.complete = ideGitBranch(ctx, path); f.complete {
				f.state = ideapi.TabGit{Path: path, Repository: info.Repository, Branch: info.Branch, Upstream: info.Upstream,
					Ahead: b.insight.git.of(ctx, path, info), Behind: info.Behind, Unpushed: info.Unpushed, UnpushedKnown: info.UnpushedKnown}
				f.complete = ctx.Err() == nil
			}
		})
		if f.complete {
			state := f.state
			state.SessionID, state.Index = ref.SessionID, ref.Index
			found[i] = &state
		}
	})
	var out []ideapi.TabGit
	for _, state := range found {
		if state != nil {
			out = append(out, *state)
		}
	}
	return out
}

// ── GitHub ──────────────────────────────────────────────────────────────────

const (
	// ideReposKept is how long a session's repositories are kept, as the window keeps
	// them; ideNoReposKept is for one where none was found: its server perhaps did
	// not answer yet.
	ideReposKept   = 5 * time.Minute
	ideNoReposKept = time.Minute
	// ideGhRetry is how soon gh is asked again about a repository it failed on. The
	// app keeps no failure, and a client that polls would run gh, and wait for it,
	// every time.
	ideGhRetry = time.Minute
)

// ideGitHub keeps what the window's interface keeps for itself: the repositories of the
// sessions, and when gh failed. The numbers are in the app's own cache.
type ideGitHub struct {
	turn   ideTurn
	mu     sync.Mutex
	repos  map[string]keptRepos
	failed map[string]time.Time
}

type keptRepos struct {
	shape string
	until time.Time
	tabs  map[int]string
}

// reposOf names the GitHub repository of each of a session's tabs, read again when what
// decides it changed.
func (g *ideGitHub) reposOf(app *App, project string, inst *session.Instance) map[int]string {
	shape := fmt.Sprintf("%q %q %q %q %q", project, inst.Status, inst.Path, inst.ServerID, inst.DiffDir)
	for _, fw := range inst.FollowedWindows {
		shape += fmt.Sprintf(" %d %q %q %q", fw.Index, fw.WorkDir, fw.ServerID, fw.DiffDir)
	}
	g.mu.Lock()
	kept, ok := g.repos[inst.ID]
	g.mu.Unlock()
	if ok && kept.shape == shape && time.Now().Before(kept.until) {
		return kept.tabs
	}
	tabs := app.GitHubReposOfSession(inst.ID)
	ttl := ideReposKept
	if len(tabs) == 0 {
		ttl = ideNoReposKept
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.repos == nil {
		g.repos = map[string]keptRepos{}
	}
	g.repos[inst.ID] = keptRepos{shape: shape, until: time.Now().Add(ttl), tabs: tabs}
	return tabs
}

// countsOf asks the app, which asks gh unless it knows. ok is false when gh cannot say:
// the list then shows no number, as in the window.
func (g *ideGitHub) countsOf(app *App, repo string) (GitHubCounts, bool) {
	g.mu.Lock()
	failed, has := g.failed[repo]
	g.mu.Unlock()
	if has && time.Since(failed) < ideGhRetry {
		return GitHubCounts{}, false
	}
	counts, err := app.GitHubOpenCounts(repo, false)
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.failed == nil {
		g.failed = map[string]time.Time{}
	}
	if err != nil {
		g.failed[repo] = time.Now()
		return GitHubCounts{}, false
	}
	delete(g.failed, repo)
	return counts, true
}

// githubSessionMode is effectiveGitHubCounts of the window: where a session's counts
// go, by its own choice or the one for every session. "" is nowhere.
func githubSessionMode(own, every string) string {
	if own != "" {
		every = own
	}
	return normalGitHubSessionCounts(every)
}

// githubShown is repoCountModes and shownCounts of the window: what is counted, by the
// repository's own choice or the one for every repository.
func githubShown(repo string, counts GitHubCounts, settings *session.Settings) ideapi.GitHubNumbers {
	own := settings.GitHubRepoCounts[strings.ToLower(repo)]
	mine := func(own, every string) bool { return own == "mine" || (own != "all" && every == "mine") }
	shown := ideapi.GitHubNumbers{PullRequests: counts.PullRequests, Issues: counts.Issues}
	if mine(own.Prs, settings.GitHubPrCount) {
		shown.PullRequests = counts.PullRequestsMine
	}
	if mine(own.Issues, settings.GitHubIssueCount) {
		shown.Issues = counts.IssuesMine
	}
	if !settings.GitHubHideReviews {
		shown.ReviewRequests = counts.ReviewRequests
	}
	return shown
}

func (b *ideBackend) GitHubOpen(ctx context.Context, project string, wanted []string) (ideapi.GitHubOpen, error) {
	if err := b.open(project); err != nil {
		return ideapi.GitHubOpen{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, ideSlowBudget)
	defer cancel()
	return inTurn(ctx, &b.insight.github.turn, func() (out ideapi.GitHubOpen, err error) {
		err = b.read(project, func() error {
			out, err = b.githubOpen(project, wanted)
			return err
		})
		return out, err
	})
}

func (b *ideBackend) githubOpen(project string, wanted []string) (ideapi.GitHubOpen, error) {
	instances, _, settings, err := b.app.storage.LoadAllWithSettings()
	if err != nil {
		return ideapi.GitHubOpen{}, err
	}
	if settings == nil {
		settings = &session.Settings{}
	}
	out := ideapi.GitHubOpen{Off: settings.GitHubHideCounts, HighlightIssues: !settings.GitHubPlainIssues}
	if out.Off {
		return out, nil
	}
	asked := map[string]bool{}
	for _, id := range wanted {
		asked[id] = true
	}
	var shown []*session.Instance
	for _, inst := range instances {
		if (len(wanted) == 0 || asked[inst.ID]) && githubSessionMode(inst.GitHubCounts, settings.GitHubSessionCounts) != "" {
			shown = append(shown, inst)
		}
	}

	var mu sync.Mutex
	tabsOf := map[string]map[int]string{}
	eachOf(shown, func(inst *session.Instance) {
		tabs := b.insight.github.reposOf(b.app, project, inst)
		mu.Lock()
		tabsOf[inst.ID] = tabs
		mu.Unlock()
	})
	numbers := map[string]*ideapi.GitHubNumbers{}
	var repos []string
	for _, tabs := range tabsOf {
		for _, repo := range tabs {
			if _, listed := numbers[repo]; !listed {
				numbers[repo] = nil
				repos = append(repos, repo)
			}
		}
	}
	eachOf(repos, func(repo string) {
		if counts, ok := b.insight.github.countsOf(b.app, repo); ok {
			n := githubShown(repo, counts, settings)
			mu.Lock()
			numbers[repo] = &n
			mu.Unlock()
		}
	})

	for _, inst := range shown {
		one := ideapi.GitHubSession{SessionID: inst.ID, Mode: githubSessionMode(inst.GitHubCounts, settings.GitHubSessionCounts)}
		summed := map[string]bool{}
		add := func(index int) {
			repo := tabsOf[inst.ID][index]
			n := numbers[repo]
			if n == nil {
				return
			}
			one.Tabs = append(one.Tabs, ideapi.GitHubTab{Index: index, Repo: repo, GitHubNumbers: *n})
			if !summed[repo] {
				summed[repo] = true
				one.Total.PullRequests += n.PullRequests
				one.Total.Issues += n.Issues
				one.Total.ReviewRequests += n.ReviewRequests
			}
		}
		add(inst.GetMainWindowIndex())
		for _, fw := range inst.FollowedWindows {
			add(fw.Index)
		}
		if len(one.Tabs) > 0 {
			out.Sessions = append(out.Sessions, one)
		}
	}
	return out, nil
}

// ── Conversations open twice ────────────────────────────────────────────────

// Duplicates are those the app's own watch found last. It marks the tabs of the project
// that was open then; one that is no tab of this project is not named.
func (b *ideBackend) Duplicates(project string) (out []ideapi.Duplicate, err error) {
	err = b.read(project, func() error {
		for _, found := range b.app.GetDuplicateConversations() {
			one := ideapi.Duplicate{ConversationID: found.ConversationID, Places: append([]string{}, found.Places...)}
			for _, tab := range found.Tabs {
				if _, err := b.tab(tab.SessionID, tab.WindowIdx); err == nil {
					one.Tabs = append(one.Tabs, ideapi.DuplicateTab{SessionID: tab.SessionID, Index: tab.WindowIdx, Place: tab.Place})
				}
			}
			out = append(out, one)
		}
		return nil
	})
	return out, err
}

// ── Interrupted work ────────────────────────────────────────────────────────

// Interrupted is empty in a second instance, which may start nothing.
func (b *ideBackend) Interrupted(project string) (out ideapi.InterruptedWork, err error) {
	err = b.read(project, func() error {
		work, err := b.app.GetInterruptedWork()
		if err != nil {
			return err
		}
		if len(work.Sessions) > 0 && work.ProjectID != ideapi.StorageID(project) {
			return ideapi.ErrNotOpen
		}
		out.Mode = work.Mode
		for _, s := range work.Sessions {
			out.Sessions = append(out.Sessions, ideapi.InterruptedSession{ID: s.ID, Name: s.Name, Path: s.Path, Agent: s.Agent,
				Color: s.Color, Server: b.app.serverDisplayName(s.ServerID), Agents: s.Agents, ReopenTabs: s.ReopenTabs, TotalTabs: s.TotalTabs})
		}
		return nil
	})
	return out, err
}

func (b *ideBackend) ReopenInterrupted(project string, ids []string) (out []ideapi.Reopened, err error) {
	err = b.change(project, func(pid string) error {
		results, err := b.app.ReopenInterruptedSessions(ids, pid)
		for _, r := range results {
			out = append(out, ideapi.Reopened{ID: r.ID, OK: r.OK, Error: ideText(r.Error)})
		}
		return err
	})
	return out, err
}

func (b *ideBackend) DismissInterrupted(project string, ids []string) error {
	// The record of what ran, not a session: the window has nothing to load again.
	return b.act(project, func(pid string) error { return b.app.DismissInterruptedWork(ids, pid) })
}
