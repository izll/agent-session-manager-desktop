package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/izll/agent-session-manager-desktop/core/ideapi"
	"github.com/izll/agent-session-manager-desktop/core/statusweep"
	"github.com/izll/agent-session-manager-desktop/session"
)

// Every question is refused for another project, and what changes anything for one
// another instance owns; reading that one is not.
func TestInsightKeepsToTheOwnedOpenProject(t *testing.T) {
	app := ideTestApp(t)
	work, err := app.storage.AddProject("Work")
	if err != nil {
		t.Fatal(err)
	}
	addIDESession(t, app, &session.Instance{ID: "s1", Name: "api"})
	b := newRecordingIDE(app)
	reads := func(p string) map[string]error {
		_, git := b.GitStates(t.Context(), p, []ideapi.TabRef{{SessionID: "s1"}})
		_, github := b.GitHubOpen(t.Context(), p, nil)
		_, duplicates := b.Duplicates(p)
		_, interrupted := b.Interrupted(p)
		_, search := b.Search(t.Context(), p, ideapi.SearchQuery{Text: "x", Limit: 5})
		_, activity := b.ActivityReport(p, 7)
		return map[string]error{"git": git, "github": github, "duplicates": duplicates, "interrupted": interrupted,
			"search": search, "activity": activity}
	}
	changes := func(p string) map[string]error {
		_, reopen := b.ReopenInterrupted(p, []string{"s1"})
		return map[string]error{"reopen": reopen, "dismiss": b.DismissInterrupted(p, []string{"s1"})}
	}
	_, text := b.SearchText(t.Context(), work.ID, "x")
	if !errors.Is(text, ideapi.ErrNotOpen) {
		t.Errorf("text of another project: %v", text)
	}
	for _, calls := range []map[string]error{reads(work.ID), changes(work.ID)} {
		for name, err := range calls {
			if !errors.Is(err, ideapi.ErrNotOpen) {
				t.Errorf("%s of another project: %v", name, err)
			}
		}
	}
	app.projectGate.Locked = false
	for name, err := range reads(ideP) {
		if err != nil {
			t.Errorf("%s while another instance owns it: %v", name, err)
		}
	}
	for name, err := range changes(ideP) {
		if !errors.Is(err, ideapi.ErrOwnedByDesktop) {
			t.Errorf("%s while another instance owns it: %v", name, err)
		}
	}
	if events := b.emitted(); len(events) != 0 {
		t.Errorf("the window was told %v", events)
	}
}

// What a client gives up on neither holds it, nor lets the next begin beside it.
func TestWorkOfAKindTakesTurns(t *testing.T) {
	var turn ideTurn
	var atOnce, most atomic.Int32
	release := make(chan struct{})
	slow := func() (int, error) {
		most.Store(max(most.Load(), atOnce.Add(1)))
		defer atOnce.Add(-1)
		<-release
		return 1, nil
	}
	ctx, cancel := context.WithCancel(t.Context())
	var wg sync.WaitGroup
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if n, err := inTurn(ctx, &turn, slow); !errors.Is(err, context.Canceled) || n != 0 {
				t.Errorf("given up on: %d, %v", n, err)
			}
		}()
	}
	time.Sleep(20 * time.Millisecond)
	cancel()
	wg.Wait()
	short, cancelShort := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancelShort()
	if _, err := inTurn(short, &turn, slow); !refusedWith(err, http.StatusServiceUnavailable) {
		t.Errorf("out of time: %v", err)
	}
	close(release)
	if n, err := inTurn(t.Context(), &turn, slow); n != 1 || err != nil {
		t.Errorf("afterwards: %d, %v", n, err)
	}
	if most.Load() != 1 {
		t.Errorf("%d ran at once", most.Load())
	}
	if _, err := inTurn(t.Context(), &turn, func() (int, error) { panic("x") }); err == nil {
		t.Error("a panic was no error")
	}
	if n, err := inTurn(t.Context(), &turn, slow); n != 1 || err != nil {
		t.Errorf("after a panic: %d, %v", n, err)
	}
}

// Where the tabs' git stands, each folder read once; a tab on a server is not answered
// for with the folder of that name here, and one that is gone is left out.
func TestTheGitStateOfTabs(t *testing.T) {
	app := ideTestApp(t)
	repo, run := unpushedRepo(t)
	commit(t, run, repo, "two")
	commit(t, run, repo, "three")
	plain := t.TempDir()
	addIDESession(t, app, &session.Instance{ID: "s1", Name: "api", Path: repo, FollowedWindows: []session.FollowedWindow{
		{ID: "a", Index: 1, Name: "same", Agent: session.AgentTerminal},
		{ID: "b", Index: 2, Name: "plain", Agent: session.AgentTerminal, WorkDir: plain},
		{ID: "c", Index: 3, Name: "far", Agent: session.AgentTerminal, WorkDir: repo, ServerID: "v1"},
	}})
	counted := atomic.Int32{}
	count := countUnpushedFunc
	countUnpushedFunc = func(ctx context.Context, path, rev string) (int, bool) {
		counted.Add(1)
		return count(ctx, path, rev)
	}
	t.Cleanup(func() { countUnpushedFunc = count })
	b := newRecordingIDE(app)
	refs := []ideapi.TabRef{{SessionID: "s1"}, {SessionID: "s1", Index: 1}, {SessionID: "s1", Index: 2},
		{SessionID: "s1", Index: 3}, {SessionID: "s1", Index: 9}, {SessionID: "gone"}}
	got, err := b.GitStates(t.Context(), ideP, refs)
	if err != nil || len(got) != 4 {
		t.Fatalf("%+v, %v", got, err)
	}
	branch := strings.TrimSpace(run("symbolic-ref", "--short", "HEAD"))
	want := []ideapi.TabGit{
		{SessionID: "s1", Path: repo, Repository: true, Branch: branch, Upstream: "origin/" + branch, Ahead: 2, Unpushed: 2, UnpushedKnown: true},
		{SessionID: "s1", Index: 1, Path: repo, Repository: true, Branch: branch, Upstream: "origin/" + branch, Ahead: 2, Unpushed: 2, UnpushedKnown: true},
		{SessionID: "s1", Index: 2, Path: plain},
		{SessionID: "s1", Index: 3, Path: repo, OnServer: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	// Asked again at once: the app's own cache answers.
	if again, err := b.GitStates(t.Context(), ideP, refs); err != nil || !reflect.DeepEqual(again, want) {
		t.Errorf("again: %+v, %v", again, err)
	}
	if counted.Load() != 1 {
		t.Errorf("one repository was read %d times", counted.Load())
	}
	// A push the app makes drops what it kept, and the number ahead goes with it.
	run("push", "-q", "origin", "HEAD")
	forgetGitBranch(repo)
	if now, _ := b.GitStates(t.Context(), ideP, refs[:1]); len(now) != 1 || now[0].Ahead != 0 || now[0].Unpushed != 0 {
		t.Errorf("after a push: %+v", now)
	}

	forgetGitBranch(repo)
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	if out, err := b.GitStates(gone, ideP, refs[:1]); err == nil || len(out) != 0 {
		t.Errorf("for a client that went away: %+v, %v", out, err)
	}
	// What did not finish is no answer, here or kept for the window.
	if _, complete := ideGitBranch(gone, repo); complete {
		t.Error("a reading cut short counts as one")
	}
	if now, _ := b.GitStates(t.Context(), ideP, refs[:1]); len(now) != 1 || !now[0].Repository {
		t.Errorf("after a reading cut short: %+v", now)
	}
}

// githubFixture is a session with two tabs in one repository and one in another, with
// gh answering the same numbers for each.
func githubFixture(t *testing.T) (*recordingIDE, *App, *atomic.Int32, *atomic.Bool) {
	t.Helper()
	clear := func() { githubCounts.Range(func(key, _ any) bool { githubCounts.Delete(key); return true }) }
	clear()
	t.Cleanup(clear)
	asked, failing := &atomic.Int32{}, &atomic.Bool{}
	old := runGh
	runGh = func(ctx context.Context, args ...string) ([]byte, []byte, error) {
		asked.Add(1)
		if failing.Load() {
			return nil, []byte("gh auth login"), errors.New("exit 4")
		}
		return []byte(`{"data":{"prs":{"issueCount":4},"prsMine":{"issueCount":1},"issues":{"issueCount":6},"issuesMine":{"issueCount":2},"reviews":{"issueCount":3}}}`), nil, nil
	}
	t.Cleanup(func() { runGh = old })

	app := ideTestApp(t)
	outer, inner := gitBranchListRepo(t), gitBranchListRepo(t)
	dashboardGit(t, outer, "remote", "add", "origin", "https://github.com/izll/Outer.git")
	dashboardGit(t, inner, "remote", "add", "origin", "git@github.com:izll/inner.git")
	addIDESession(t, app, &session.Instance{ID: "s1", Name: "api", Path: outer, FollowedWindows: []session.FollowedWindow{
		{ID: "a", Index: 1, Name: "same", Agent: session.AgentTerminal},
		{ID: "b", Index: 2, Name: "inner", Agent: session.AgentTerminal, WorkDir: inner},
	}})
	addIDESession(t, app, &session.Instance{ID: "s2", Name: "off", Path: outer, GitHubCounts: "off"})
	addIDESession(t, app, &session.Instance{ID: "s3", Name: "nowhere", GitHubCounts: "session"})
	return newRecordingIDE(app), app, asked, failing
}

// The numbers as the session list shows them, by the settings the window goes by.
func TestTheGitHubCountsFollowTheAppsSettings(t *testing.T) {
	b, app, asked, _ := githubFixture(t)
	set := func(do func(*session.Settings)) {
		t.Helper()
		if err := app.storage.UpdateSettings(do); err != nil {
			t.Fatal(err)
		}
	}
	ask := func(sessions ...string) ideapi.GitHubOpen {
		t.Helper()
		got, err := b.GitHubOpen(t.Context(), ideP, sessions)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	// By default no session shows any, and the one that does has no repository.
	if got := ask(); len(got.Sessions) != 0 || asked.Load() != 0 {
		t.Fatalf("%+v after %d askings", got, asked.Load())
	}
	set(func(s *session.Settings) { s.GitHubSessionCounts = "tabs"; s.GitHubHideCounts = true })
	if got := ask(); !got.Off || len(got.Sessions) != 0 || asked.Load() != 0 {
		t.Fatalf("hidden: %+v after %d askings", got, asked.Load())
	}
	set(func(s *session.Settings) { s.GitHubHideCounts = false })
	all := ideapi.GitHubNumbers{PullRequests: 4, Issues: 6, ReviewRequests: 3}
	want := []ideapi.GitHubSession{{SessionID: "s1", Mode: "tabs",
		Total: ideapi.GitHubNumbers{PullRequests: 8, Issues: 12, ReviewRequests: 6},
		Tabs: []ideapi.GitHubTab{{Index: 0, Repo: "izll/Outer", GitHubNumbers: all}, {Index: 1, Repo: "izll/Outer", GitHubNumbers: all},
			{Index: 2, Repo: "izll/inner", GitHubNumbers: all}}}}
	if got := ask(); got.Off || !got.HighlightIssues || !reflect.DeepEqual(got.Sessions, want) {
		t.Fatalf("%+v", got)
	}
	if got := ask("s2", "s3", "gone"); len(got.Sessions) != 0 {
		t.Errorf("others were asked for: %+v", got)
	}
	set(func(s *session.Settings) {
		s.GitHubPrCount, s.GitHubHideReviews, s.GitHubPlainIssues = "mine", true, true
		s.GitHubRepoCounts = map[string]session.GitHubRepoCounting{"izll/outer": {Issues: "mine", Prs: "all"}}
	})
	got := ask("s1")
	if got.HighlightIssues || len(got.Sessions) != 1 {
		t.Fatalf("%+v", got)
	}
	tabs := got.Sessions[0].Tabs
	if tabs[0].GitHubNumbers != (ideapi.GitHubNumbers{PullRequests: 4, Issues: 2}) || tabs[2].GitHubNumbers != (ideapi.GitHubNumbers{PullRequests: 1, Issues: 6}) {
		t.Errorf("counted %+v", tabs)
	}
	if asked.Load() != 2 {
		t.Errorf("two repositories were asked about %d times", asked.Load())
	}
}

// gh failing is not waited for at every question.
func TestAFailingGhIsLeftAloneForAWhile(t *testing.T) {
	b, app, asked, failing := githubFixture(t)
	failing.Store(true)
	if err := app.storage.UpdateSettings(func(s *session.Settings) { s.GitHubSessionCounts = "session" }); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if got, err := b.GitHubOpen(t.Context(), ideP, nil); err != nil || len(got.Sessions) != 0 {
			t.Fatalf("%+v, %v", got, err)
		}
	}
	if asked.Load() != 2 {
		t.Fatalf("gh ran %d times for two repositories", asked.Load())
	}
	failing.Store(false)
	for repo := range b.insight.github.failed {
		b.insight.github.failed[repo] = time.Now().Add(-ideGhRetry)
	}
	if got, err := b.GitHubOpen(t.Context(), ideP, nil); err != nil || len(got.Sessions) != 1 {
		t.Fatalf("a while later: %+v, %v", got, err)
	}
}

// The watch's last finding, without the tabs of a project that is not open any more.
func TestDuplicateConversationsNameThisProjectsTabs(t *testing.T) {
	app := ideTestApp(t)
	addIDESession(t, app, &session.Instance{ID: "s1", Name: "api"})
	b := newRecordingIDE(app)
	if got, err := b.Duplicates(ideP); err != nil || len(got) != 0 {
		t.Fatalf("%+v, %v", got, err)
	}
	app.duplicates = []DuplicateConversation{{ConversationID: "c", Places: []string{"api › x #0", "", "old › y #1"},
		Tabs: []DuplicateTab{{SessionID: "s1", WindowIdx: 0, Place: 0}, {SessionID: "elsewhere", WindowIdx: 1, Place: 2}}}}
	got, err := b.Duplicates(ideP)
	want := []ideapi.Duplicate{{ConversationID: "c", Places: []string{"api › x #0", "", "old › y #1"},
		Tabs: []ideapi.DuplicateTab{{SessionID: "s1", Index: 0, Place: 0}}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v, %v", got, err)
	}
}

// What a restart interrupted is offered, dismissed and failed on as in the window, with
// the failure said in a sentence.
func TestInterruptedWorkIsOfferedToTheIDE(t *testing.T) {
	failingTmux(t)
	app := ideTestApp(t)
	for _, id := range []string{"s1", "s2", "s3"} {
		addIDESession(t, app, &session.Instance{ID: id, Name: "name " + id, Agent: session.AgentTerminal,
			FollowedWindows: []session.FollowedWindow{{ID: "t", Index: 1, Name: "t", Agent: session.AgentClaude}}})
	}
	record := session.RunningRecord{Tabs: []string{session.MainTabID}, Multiplexer: "10 100"}
	seedRunning(t, app.storage, map[string]session.RunningRecord{"s1": record, "s2": record})
	b := newRecordingIDE(app)
	offered := func() string {
		t.Helper()
		work, err := b.Interrupted(ideP)
		if err != nil || work.Mode != restartReopenAsk {
			t.Fatalf("%+v, %v", work, err)
		}
		var ids []string
		for _, s := range work.Sessions {
			if s.Name != "name "+s.ID || s.ReopenTabs != 1 || s.TotalTabs != 2 || s.Server != "" || !reflect.DeepEqual(s.Agents, []string{"terminal"}) {
				t.Errorf("%+v", s)
			}
			ids = append(ids, s.ID)
		}
		return strings.Join(ids, ",")
	}
	if got := offered(); got != "s1,s2" {
		t.Fatalf("offered %s", got)
	}
	if err := b.DismissInterrupted(ideP, []string{"s1"}); err != nil {
		t.Fatal(err)
	}
	if events := b.emitted(); len(events) != 0 {
		t.Errorf("nothing changed in the list, and the window was told %v", events)
	}
	if got := offered(); got != "s2" {
		t.Fatalf("after a dismissal: %s", got)
	}
	// No multiplexer answers here, so it cannot start; s3 had nothing to reopen.
	got, err := b.ReopenInterrupted(ideP, []string{"s2", "s3"})
	if err != nil || len(got) != 2 || got[0].OK || got[0].Error == "" || got[1].OK || got[1].Error != "This session has nothing left to reopen" {
		t.Fatalf("%+v, %v", got, err)
	}
	if events := b.emitted(); !reflect.DeepEqual(events, []string{ideSessionsChangedEvent}) {
		t.Errorf("the window was told %v", events)
	}
	if got := offered(); got != "" {
		t.Errorf("a session that could not be reopened is still offered: %s", got)
	}
}

func TestTheAppsErrorsAreSaidInWords(t *testing.T) {
	for message, want := range map[string]string{
		"": "", "exit status 1": "exit status 1", "error." + "unknown|x": "error." + "unknown|x",
		"error.agentNotOnPathInstall|codex|npm i codex": "“codex” is not on PATH. Install it with:  npm i codex",
	} {
		if got := ideText(message); got != want {
			t.Errorf("%q: %q", message, got)
		}
	}
}

func writeClaudeHistory(t *testing.T, folder, conversation, cwd string, said ...string) {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(home, ".claude", "projects", strings.ReplaceAll(folder, "/", "-"), conversation+".jsonl")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	var lines strings.Builder
	for _, text := range said {
		line, _ := json.Marshal(map[string]any{"type": "user", "sessionId": conversation, "cwd": cwd, "timestamp": "2026-12-01T10:00:00Z",
			"message": map[string]string{"role": "user", "content": text}})
		lines.Write(append(line, '\n'))
	}
	if err := os.WriteFile(file, []byte(lines.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A hit says where it is opened: the tab on the conversation, one that can be restarted
// on it, the note — or nowhere.
func TestASearchHitSaysWhereItIsOpened(t *testing.T) {
	app := ideTestApp(t)
	// Named as Claude Code names it on every system the test runs on.
	const folder, other = "/w/api", "/w/other"
	addIDESession(t, app, &session.Instance{ID: "s1", Name: "api", Path: folder, Agent: session.AgentCodex, Notes: "a needle of the session",
		FollowedWindows: []session.FollowedWindow{
			{ID: "own", Index: 1, Name: "own", Agent: session.AgentClaude, WorkDir: "/w/own"},
			{ID: "cl", Index: 2, Name: "cl", Agent: session.AgentClaude, ResumeSessionID: "conv-now", Notes: "a needle of the tab"},
			{ID: "srv", Index: 3, Name: "srv", Agent: session.AgentClaude, ResumeSessionID: "conv-old", ServerID: "v1"},
		}})
	addIDESession(t, app, &session.Instance{ID: "s2", Name: "other", Path: other, Agent: session.AgentCodex, MainTabNotes: "a needle of the main tab"})
	if err := app.storage.SetProjectNotePages([]session.NotePage{{Text: "a needle of the project"}}); err != nil {
		t.Fatal(err)
	}
	writeClaudeHistory(t, folder, "conv-now", folder, "the needle now")
	writeClaudeHistory(t, folder, "conv-old", folder+"/below", "the needle before", "and more")
	writeClaudeHistory(t, other, "conv-other", other, "the needle elsewhere")

	b := newRecordingIDE(app)
	got, err := b.Search(t.Context(), ideP, ideapi.SearchQuery{Text: "Needle", Limit: 50})
	if err != nil || got.Truncated {
		t.Fatalf("%+v, %v", got, err)
	}
	type place struct {
		kind, open, session string
		index               int
	}
	places := map[string]place{}
	for _, hit := range got.Hits {
		places[hit.Snippet] = place{hit.Kind, hit.Open, hit.SessionID, hit.Index}
		if hit.Kind == ideapi.HitConversation && (hit.At != "2026-12-01T10:00:00Z" || hit.Path == "" || hit.ConversationID == "" || hit.Agent != "claude") {
			t.Errorf("%+v", hit)
		}
	}
	want := map[string]place{
		"a needle of the project":  {"note", "", "", -1},
		"a needle of the session":  {"note", "note", "s1", ideapi.SessionNotes},
		"a needle of the tab":      {"note", "note", "s1", 2},
		"a needle of the main tab": {"note", "note", "s2", 0},
		"the needle now":           {"conversation", "tab", "s1", 2},
		"the needle before":        {"conversation", "resume", "s1", 2},
		"the needle elsewhere":     {"conversation", "", "", -1},
	}
	if !reflect.DeepEqual(places, want) {
		t.Errorf("got  %+v\nwant %+v", places, want)
	}

	texts := map[string]ideapi.SearchText{}
	for _, hit := range got.Hits {
		text, err := b.SearchText(t.Context(), ideP, hit.ID)
		if err != nil {
			t.Fatal(err)
		}
		texts[hit.Snippet] = text
	}
	if text := texts["the needle before"]; text.Partial || text.Text != "[user]: the needle before\n\n[user]: and more\n\n" {
		t.Errorf("text: %+v", text)
	}
	if text := texts["a needle of the tab"]; text.Text != "a needle of the tab" {
		t.Errorf("text: %+v", text)
	}

	few, err := b.Search(t.Context(), ideP, ideapi.SearchQuery{Text: "needle", Limit: 2})
	if err != nil || len(few.Hits) != 2 || !few.Truncated {
		t.Errorf("capped: %+v, %v", few, err)
	}
}

// The histories are read again when asked for fresh, at most once a minute, and the hits
// of the old reading are then gone.
func TestAFreshSearchReadsTheHistoriesAgain(t *testing.T) {
	app := ideTestApp(t)
	addIDESession(t, app, &session.Instance{ID: "s1", Name: "api", Path: "/w/api", Agent: session.AgentClaude})
	writeClaudeHistory(t, "/w/api", "one", "/w/api", "needle one")
	b := newRecordingIDE(app)
	hits := func(fresh bool) []ideapi.SearchHit {
		t.Helper()
		got, err := b.Search(t.Context(), ideP, ideapi.SearchQuery{Text: "needle", Fresh: fresh, Limit: 50})
		if err != nil {
			t.Fatal(err)
		}
		return got.Hits
	}
	first := hits(true)
	if len(first) != 1 {
		t.Fatalf("%+v", first)
	}
	writeClaudeHistory(t, "/w/api", "two", "/w/api", "needle two")
	if got := hits(true); len(got) != 1 {
		t.Errorf("read again within the minute: %+v", got)
	}
	b.insight.search.readAt = time.Now().Add(-ideHistoryFresh)
	if got := hits(false); len(got) != 1 {
		t.Errorf("read again without being asked to: %+v", got)
	}
	if got := hits(true); len(got) != 2 {
		t.Errorf("not read again: %+v", got)
	}
	for _, id := range []string{first[0].ID, "note:s1:session:gone", "nonsense"} {
		if _, err := b.SearchText(t.Context(), ideP, id); !refusedWith(err, http.StatusNotFound) {
			t.Errorf("text of %s: %v", id, err)
		}
	}
	// Deleted since: what was found is still shown, and said not to be all.
	home, _ := os.UserHomeDir()
	if err := os.RemoveAll(filepath.Join(home, ".claude", "projects")); err != nil {
		t.Fatal(err)
	}
	if text, err := b.SearchText(t.Context(), ideP, hits(false)[0].ID); err != nil || !text.Partial || !strings.HasPrefix(text.Text, "needle ") {
		t.Errorf("text of a deleted conversation: %+v, %v", text, err)
	}
}

// The dashboard's figures: by session — a folder outside the app —, project, model and
// machine, the largest first.
func TestTheTokenReportAddsUp(t *testing.T) {
	item := func(conversation, session, model string, output int64, subagent bool) TokenUsageItem {
		one := TokenUsageItem{Machine: "local", Conversation: conversation, Agent: "claude", Cwd: "/w/" + conversation, Model: model,
			LastUnix: 1796310000, Input: 1, Output: output, CacheRead: 1000, CacheWrite: 2, Responses: 1, Subagent: subagent}
		if session != "" {
			one.SessionID, one.SessionName = session, "name "+session
		}
		return one
	}
	got := tokenReportOf(&TokenUsageReport{Scanning: true,
		Machines: []TokenUsageMachine{{ID: "far", Name: "Far", Enabled: false}, {ID: "local", Local: true, Enabled: true, LastScanUnix: 1796310000}},
		Items: []TokenUsageItem{item("a", "s1", "opus", 10, false), item("a", "s1", "haiku", 5, true), item("b", "s1", "opus", 10, false),
			item("c", "", "opus", 100, false), item("c", "", "", 1, false)}}, 7)
	if got.Days != 7 || !got.Scanning || got.SessionCount != 2 || got.Total != (ideapi.TokenSums{Input: 5, Output: 126, CacheRead: 5000, CacheWrite: 10, Responses: 5, Subagent: 8}) {
		t.Errorf("%+v", got)
	}
	want := []ideapi.TokenSession{
		{Machine: "local", Folder: "/w/c", Agents: []string{"claude"}, Models: []string{"opus"}, Conversations: 1, LastAt: "2026-12-03T15:00:00Z",
			TokenSums: ideapi.TokenSums{Input: 2, Output: 101, CacheRead: 2000, CacheWrite: 4, Responses: 2}},
		{SessionID: "s1", Name: "name s1", ProjectID: "default", ProjectName: "Default", Machine: "local", Folder: "/w/a",
			Agents: []string{"claude"}, Models: []string{"opus", "haiku"}, Conversations: 2, LastAt: "2026-12-03T15:00:00Z",
			TokenSums: ideapi.TokenSums{Input: 3, Output: 25, CacheRead: 3000, CacheWrite: 6, Responses: 3, Subagent: 8}},
	}
	if !reflect.DeepEqual(got.Sessions, want) {
		t.Errorf("sessions\ngot  %+v\nwant %+v", got.Sessions, want)
	}
	if p := got.Projects; len(p) != 2 || p[0].ID != "" || p[0].Output != 101 || p[1].ID != "default" || p[1].Output != 25 {
		t.Errorf("projects: %+v", p)
	}
	if m := got.Models; len(m) != 3 || m[0].Model != "opus" || m[1].Model != "haiku" || m[2].Model != "" {
		t.Errorf("models: %+v", m)
	}
	if m := got.Machines; len(m) != 2 || m[0].ID != "local" || m[0].Output != 126 || m[0].LastScanAt == "" || m[1].Enabled || m[1].Output != 0 {
		t.Errorf("machines: %+v", m)
	}
}

// From the app's own count, kept for a moment.
func TestTheTokenReportIsTheAppsCount(t *testing.T) {
	app, home := tokenUsageTestApp(t)
	t.Setenv("TMUX_TMPDIR", t.TempDir())
	t.Setenv("TMUX", "")
	b := newRecordingIDE(app)
	writeClaudeUsage(t, home, usageConversation, "/w", 40)
	scanTokenUsageNow(t, app)
	output := func(days int) int64 {
		t.Helper()
		report, err := b.TokenReport(t.Context(), days)
		if err != nil || report.Days != days {
			t.Fatalf("%+v, %v", report, err)
		}
		return report.Total.Output
	}
	if got := output(0); got != 40 {
		t.Fatalf("counted %d", got)
	}
	writeClaudeUsage(t, home, usageConversationOld, "/w", 2)
	scanTokenUsageNow(t, app)
	if got := output(0); got != 40 {
		t.Errorf("made again at once: %d", got)
	}
	if got := output(3660); got != 42 {
		t.Errorf("another period: %d", got)
	}
	if err := b.RefreshTokens(); err != nil {
		t.Fatal(err)
	}
	if got := output(3660); got != 42 {
		t.Errorf("after a refresh: %d", got)
	}
}

// The dashboard's activity, of the project asked about; without a recorder there is none.
func TestTheActivityReport(t *testing.T) {
	app := ideTestApp(t)
	b := newRecordingIDE(app)
	if got, err := b.ActivityReport(ideP, 30); err != nil || got.Days != 30 || len(got.Series) != 0 {
		t.Fatalf("%+v, %v", got, err)
	}
	recorder, err := NewActivityStatsRecorder()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = recorder.Close() })
	app.activityStats = recorder
	start := time.Now().Add(-2 * time.Second)
	for i := range 3 {
		recorder.Observe("", start.Add(time.Duration(i)*time.Second), []statusweep.Observation{
			{SessionID: "s1", SessionName: "api", WindowIdx: 0, Agent: "claude", Activity: "busy"},
			{SessionID: "s1", SessionName: "api", WindowIdx: 1, Agent: "codex", Activity: "waiting"},
		})
	}
	got, err := b.ActivityReport(ideP, 7)
	if err != nil || got.Days != 7 || len(got.Series) != 7 || len(got.Agents) != 2 || len(got.Sessions) != 1 {
		t.Fatalf("%+v, %v", got, err)
	}
	if got.Total.BusyMs == 0 || got.Total.WaitingMs == 0 || got.Agents[0].Agent != "claude" || got.Agents[0].SharePercent != 100 {
		t.Errorf("%+v", got)
	}
	if s := got.Sessions[0]; s.SessionID != "s1" || s.Name != "api" || !reflect.DeepEqual(s.Agents, []string{"claude", "codex"}) || s.BusyMs != got.Total.BusyMs {
		t.Errorf("%+v", s)
	}
	if _, err := time.Parse(time.RFC3339, got.RecordingFrom); err != nil {
		t.Errorf("recording from %q", got.RecordingFrom)
	}
}

// The snapshot names a tab's server, and stays equal when nothing changed.
func TestTheSnapshotNamesServers(t *testing.T) {
	app := ideTestApp(t)
	server := session.Server{ID: "v1", Name: "Vps", Host: "vps.example", User: "me"}
	if err := app.storage.SaveServers(&session.ServerList{Servers: []session.Server{server}}); err != nil {
		t.Fatal(err)
	}
	addIDESession(t, app, &session.Instance{ID: "s1", Name: "api", ResumeSessionID: "c", FollowedWindows: []session.FollowedWindow{
		{ID: "a", Index: 1, Name: "far", Agent: session.AgentTerminal, ServerID: "v1"}}})
	if err := app.storage.UpdateSettings(func(s *session.Settings) { s.ShowResumeBadge = true }); err != nil {
		t.Fatal(err)
	}
	b := newRecordingIDE(app)
	first, err := b.Snapshot(ideP)
	if err != nil {
		t.Fatal(err)
	}
	if s := first.Sessions[0]; s.Server != "" || !s.Resumed || s.Tabs[0].Server != "" || s.Tabs[1].Server != "Vps" {
		t.Errorf("%+v", s)
	}
	if again, err := b.Snapshot(ideP); err != nil || !reflect.DeepEqual(first, again) {
		t.Errorf("nothing changed, and it differs: %+v, %v", again, err)
	}
}
