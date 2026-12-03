package ideapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/izll/agent-session-manager-desktop/core/view"
	"github.com/izll/agent-session-manager-desktop/session"
)

// fakeInsight records each call and answers with as little as there can be.
type fakeInsight struct {
	calls  []string
	refuse error
	// ended says that a search's client went away.
	ended chan struct{}
}

func (f *fakeInsight) call(parts ...any) error {
	f.calls = append(f.calls, strings.TrimSpace(fmt.Sprintln(parts...)))
	return f.refuse
}
func (f *fakeInsight) GitStates(_ context.Context, p string, tabs []TabRef) ([]TabGit, error) {
	return nil, f.call("git", p, tabs)
}
func (f *fakeInsight) GitHubOpen(_ context.Context, p string, sessions []string) (GitHubOpen, error) {
	return GitHubOpen{Sessions: []GitHubSession{{SessionID: "s", Mode: "tabs"}}}, f.call("github", p, sessions)
}
func (f *fakeInsight) Duplicates(p string) ([]Duplicate, error) {
	return []Duplicate{{ConversationID: "c"}}, f.call("duplicates", p)
}
func (f *fakeInsight) Interrupted(p string) (InterruptedWork, error) {
	return InterruptedWork{Mode: "ask"}, f.call("interrupted", p)
}
func (f *fakeInsight) ReopenInterrupted(p string, ids []string) ([]Reopened, error) {
	return []Reopened{{ID: ids[0], OK: true}}, f.call("reopen", p, ids)
}
func (f *fakeInsight) DismissInterrupted(p string, ids []string) error {
	return f.call("dismiss", p, ids)
}
func (f *fakeInsight) Search(ctx context.Context, p string, q SearchQuery) (SearchResults, error) {
	if f.ended != nil {
		<-ctx.Done()
		close(f.ended)
		return SearchResults{}, ctx.Err()
	}
	return SearchResults{}, f.call("search", p, q.Text, q.Fresh, q.Limit)
}
func (f *fakeInsight) SearchText(_ context.Context, p, id string) (SearchText, error) {
	return SearchText{Text: "x"}, f.call("text", p, id)
}
func (f *fakeInsight) TokenReport(_ context.Context, days int) (TokenReport, error) {
	return TokenReport{Days: days}, f.call("tokens", days)
}
func (f *fakeInsight) RefreshTokens() error { return f.call("refresh") }
func (f *fakeInsight) ActivityReport(p string, days int) (ActivityReport, error) {
	return ActivityReport{Days: days}, f.call("activity", p, days)
}

// Each route of api-insight.md: its status, its answer with empty lists as lists, and
// what the backend is asked.
func TestTheInsightRoutesReachTheBackend(t *testing.T) {
	const p = "/v1/projects/p"
	for _, c := range []struct {
		method, path, body string
		status             int
		answer, call       string
	}{
		{"GET", p + "/git?tab=asm_x:0&tab=a:b:12&tab=asm_x:0", "", 200, `[]`, "git p [{asm_x 0} {a:b 12}]"},
		{"GET", p + "/github?session=s&session=t", "", 200,
			`{"off":false,"highlightIssues":false,"sessions":[{"sessionId":"s","mode":"tabs","total":{"pullRequests":0,"issues":0,"reviewRequests":0},"tabs":[]}]}`,
			"github p [s t]"},
		{"GET", p + "/duplicates", "", 200, `[{"conversationId":"c","places":[],"tabs":[]}]`, "duplicates p"},
		{"GET", p + "/interrupted", "", 200, `{"mode":"ask","sessions":[]}`, "interrupted p"},
		{"POST", p + "/interrupted/reopen", `{"sessions":["a","b","a",""]}`, 200, `[{"id":"a","ok":true,"error":""}]`, "reopen p [a b]"},
		{"POST", p + "/interrupted/dismiss", `{"sessions":["a"]}`, 204, "", "dismiss p [a]"},
		{"GET", p + "/search?q=%20two%20words%20", "", 200, `{"hits":[],"truncated":false}`, "search p two words false 50"},
		{"GET", p + "/search?q=x&fresh=true&limit=200", "", 200, `{"hits":[],"truncated":false}`, "search p x true 200"},
		{"GET", p + "/search/text?id=note%3As%3Asession%3A1", "", 200, `{"text":"x","partial":false}`, "text p note:s:session:1"},
		{"GET", p + "/activity?days=30", "", 200,
			`{"days":30,"recordingFrom":"","updatedAt":"","total":{"busyMs":0,"waitingMs":0,"idleMs":0,"observedMs":0,"waitingEvents":0},"busyPercent":0,"series":[],"agents":[],"sessions":[]}`,
			"activity p 30"},
		{"GET", "/v1/tokens", "", 200,
			`{"days":7,"scanning":false,"total":{"input":0,"output":0,"cacheRead":0,"cacheWrite":0,"responses":0,"subagent":0},"sessions":[],"sessionCount":0,"projects":[],"models":[],"machines":[]}`,
			"tokens 7"},
		{"GET", "/v1/tokens?days=0", "", 200, "", "tokens 0"},
		{"POST", "/v1/tokens/refresh", "", 204, "", "refresh"},
	} {
		insight := &fakeInsight{}
		status, body := call(t, serve(t, &fakeBackend{InsightBackend: insight}), c.method, c.path, "secret", c.body)
		if status != c.status || (c.answer != "" && strings.TrimSpace(body) != c.answer) {
			t.Errorf("%s %s: %d %s", c.method, c.path, status, body)
		}
		if got := strings.Join(insight.calls, "|"); got != c.call {
			t.Errorf("%s %s called %q, want %q", c.method, c.path, got, c.call)
		}
	}
}

// What is not a request of its kind is turned away before the backend sees it.
func TestBadInsightRequestsAreRefused(t *testing.T) {
	const p = "/v1/projects/p"
	var many strings.Builder
	for i := range MaxGitTabs + 1 {
		fmt.Fprintf(&many, "&tab=s:%d", i)
	}
	for _, c := range []struct{ method, path, body string }{
		{"GET", p + "/git", ""},
		{"GET", p + "/git?tab=s", ""},
		{"GET", p + "/git?tab=:1", ""},
		{"GET", p + "/git?tab=s:-1", ""},
		{"GET", p + "/git?tab=s:x", ""},
		{"GET", p + "/git?" + many.String(), ""},
		{"GET", p + "/github?" + strings.Repeat("&session=s", maxNamedSessions+1), ""},
		{"POST", p + "/interrupted/reopen", `{}`},
		{"POST", p + "/interrupted/reopen", `nonsense`},
		{"POST", p + "/interrupted/dismiss", `{"sessions":[""]}`},
		{"GET", p + "/search", ""},
		{"GET", p + "/search?q=%20", ""},
		{"GET", p + "/search?q=%ff", ""},
		{"GET", p + "/search?q=" + strings.Repeat("a", maxSearchBytes+1), ""},
		{"GET", p + "/search?q=a&limit=0", ""},
		{"GET", p + "/search?q=a&limit=201", ""},
		{"GET", p + "/search/text", ""},
		{"GET", p + "/activity?days=8", ""},
		{"GET", "/v1/tokens?days=-1", ""},
		{"GET", "/v1/tokens?days=week", ""},
	} {
		insight := &fakeInsight{}
		status, body := call(t, serve(t, &fakeBackend{InsightBackend: insight}), c.method, c.path, "secret", c.body)
		var answer struct{ Error string }
		if err := json.Unmarshal([]byte(body), &answer); status != http.StatusBadRequest || err != nil || answer.Error == "" {
			t.Errorf("%s %.80s: %d %s", c.method, c.path, status, body)
		}
		if len(insight.calls) != 0 {
			t.Errorf("%s %.80s reached the backend: %v", c.method, c.path, insight.calls)
		}
	}
}

func TestInsightIsRefusedInTheKnownWords(t *testing.T) {
	server := serve(t, &fakeBackend{InsightBackend: &fakeInsight{refuse: ErrNotOpen}})
	for _, path := range []string{"git?tab=s:0", "github", "duplicates", "interrupted", "search?q=x", "search/text?id=x", "activity"} {
		status, body := call(t, server, "GET", "/v1/projects/p/"+path, "secret", "")
		if status != http.StatusConflict || strings.TrimSpace(body) != `{"error":"not-open"}` {
			t.Errorf("%s: %d %s", path, status, body)
		}
	}
}

// A search whose client went away ends.
func TestASearchEndsWithItsClient(t *testing.T) {
	insight := &fakeInsight{ended: make(chan struct{})}
	server := httptest.NewServer(NewServer(&fakeBackend{InsightBackend: insight}, "secret", "0"))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", server.URL+"/v1/projects/p/search?q=x", nil)
	req.Header.Set("Authorization", "Bearer secret")
	if res, err := http.DefaultClient.Do(req); err == nil {
		res.Body.Close()
		t.Fatal("answered")
	}
	select {
	case <-insight.ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the search went on")
	}
}

// What the app's list marks, only where its settings show it, and the same again when
// nothing changed: that is what keeps the snapshot from being sent every second.
func TestTheSnapshotCarriesTheListsMarks(t *testing.T) {
	local := &session.Instance{ID: "a", Name: "api", Agent: session.AgentClaude, Status: session.StatusRunning, ResumeSessionID: "c1",
		FollowedWindows: []session.FollowedWindow{
			{Index: 2, Name: "far", Agent: session.AgentCodex, ServerID: "v1"},
			{Index: 3, Name: "off", Agent: session.AgentClaude, Stopped: true},
		}}
	remote := &session.Instance{ID: "b", Name: "web", ServerID: "v1",
		FollowedWindows: []session.FollowedWindow{{Index: 1, Name: "too", Agent: session.AgentClaude}}}
	build := func(settings *session.Settings) (Snapshot, int) {
		notice := func(version string) *session.UpdateNotice {
			return &session.UpdateNotice{Kind: session.UpdateAvailable, Blocking: true, Version: version, Command: "claude update"}
		}
		update := view.SidebarUpdate{TabStatuses: map[string][]view.TabStatusInfo{"a": {
			{WindowIdx: 0, Activity: "waiting", Update: notice("2.2")}, {WindowIdx: 3, Update: notice("3")}, {WindowIdx: 2},
		}}}
		instances := []*session.Instance{local, remote}
		snapshot := BuildSnapshot("p", false, instances, nil, update, nil, settings)
		asked := 0
		AddInsight(&snapshot, instances, update, settings, func(id string) string { asked++; return "name of " + id })
		return snapshot, asked
	}
	got, asked := build(&session.Settings{ShowUpdateBadge: true, ShowResumeBadge: true})
	a, b := got.Sessions[0], got.Sessions[1]
	if want := (TabUpdate{Kind: "available", Blocking: true, Version: "2.2", Command: "claude update"}); a.Tabs[0].Update == nil || *a.Tabs[0].Update != want {
		t.Errorf("update: %+v", a.Tabs[0].Update)
	}
	if a.Tabs[1].Update != nil || a.Tabs[2].Update != nil {
		t.Errorf("a tab without a notice, or stopped, has one: %+v", a.Tabs)
	}
	if !a.Resumed || b.Resumed {
		t.Errorf("resumed: %v %v", a.Resumed, b.Resumed)
	}
	if a.Server != "" || a.Tabs[0].Server != "" || a.Tabs[1].Server != "name of v1" || b.Server != "name of v1" || b.Tabs[1].Server != "name of v1" {
		t.Errorf("servers: %+v %+v", a, b)
	}
	if asked != 1 {
		t.Errorf("the one server was looked up %d times", asked)
	}
	if again, _ := build(&session.Settings{ShowUpdateBadge: true, ShowResumeBadge: true}); !reflect.DeepEqual(got, again) {
		t.Error("nothing changed, and the snapshot differs")
	}
	for _, settings := range []*session.Settings{nil, {}} {
		plain, _ := build(settings)
		if one := plain.Sessions[0]; one.Resumed || one.Tabs[0].Update != nil {
			t.Errorf("marked though the list does not: %+v", one)
		}
	}
}
