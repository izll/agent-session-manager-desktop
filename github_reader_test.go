package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/izll/agent-session-manager-desktop/core/projectgate"
	"github.com/izll/agent-session-manager-desktop/session"
)

func TestParseGitHubRepo(t *testing.T) {
	for remote, want := range map[string]string{
		"https://github.com/izll/asmgr.git":      "izll/asmgr",
		"https://github.com/izll/asmgr":          "izll/asmgr",
		"https://user@github.com/izll/asmgr.git": "izll/asmgr",
		"git@github.com:izll/asmgr.git":          "izll/asmgr",
		"ssh://git@github.com/izll/asmgr.git":    "izll/asmgr",
		"git@github.com-work:izll/asm-gr.v2.git": "izll/asm-gr.v2",
		"https://github.com/izll/asmgr/\n":       "izll/asmgr",
		"ssh://git@github.com:22/izll/asmgr.git": "izll/asmgr",
		"ssh://git@ssh.github.com:443/o/r.git":   "o/r",
		"git@GitHub.com:izll/asmgr.git":          "izll/asmgr",
	} {
		if got, ok := parseGitHubRepo(remote); !ok || got != want {
			t.Errorf("%q: %q, %v", remote, got, ok)
		}
	}
	for _, remote := range []string{"", "https://gitlab.com/x/y.git", "git@bitbucket.org:x/y.git", "https://github.com/onlyowner", "/srv/git/x.git",
		"https://gitlab.com/github.com/x/y", "https://github.com.evil.com/x/y", "git@gitlab.com:github.com/x"} {
		if got, ok := parseGitHubRepo(remote); ok {
			t.Errorf("%q was taken for GitHub: %q", remote, got)
		}
	}
}

// fakeGh records the gh calls and answers them from a table keyed by subcommand.
func fakeGh(t *testing.T, answers map[string]string, failWith error) *[][]string {
	t.Helper()
	calls := &[][]string{}
	old := runGh
	runGh = func(ctx context.Context, args ...string) ([]byte, []byte, error) {
		*calls = append(*calls, args)
		if failWith != nil {
			return nil, []byte("To get started with GitHub CLI, please run:  gh auth login"), failWith
		}
		return []byte(answers[args[0]+" "+args[1]]), nil, nil
	}
	t.Cleanup(func() { runGh = old })
	return calls
}

func TestPullRequestListAsksForWhatItShows(t *testing.T) {
	calls := fakeGh(t, map[string]string{"pr list": `[{"number":12,"title":"Fix it","author":{"login":"muzsij"},
		"labels":[{"name":"bug","color":"d73a4a"}],"updatedAt":"2026-11-30T10:00:00Z","createdAt":"2026-11-29T10:00:00Z",
		"isDraft":true,"state":"OPEN","comments":[{"body":"a long body"},{"body":"another"}],"reviewDecision":"APPROVED",
		"headRefName":"fix","baseRefName":"master","url":"https://github.com/izll/asmgr/pull/12"}]`}, nil)
	app := &App{}
	items, err := app.ListPullRequests("izll/asmgr", "open", "label:bug")
	if err != nil || len(items) != 1 {
		t.Fatalf("items = %+v, %v", items, err)
	}
	item := items[0]
	if item.Number != 12 || item.Author != "muzsij" || item.Comments != 2 || !item.IsDraft || item.ReviewDecision != "APPROVED" ||
		item.HeadRef != "fix" || len(item.Labels) != 1 || item.Labels[0].Name != "bug" {
		t.Fatalf("item = %+v", item)
	}
	args := (*calls)[0]
	if !slices.Equal(args[:6], []string{"pr", "list", "-R", "izll/asmgr", "--state", "open"}) ||
		!slices.Contains(args, "--search") || args[slices.Index(args, "--search")+1] != "label:bug" {
		t.Fatalf("args = %v", args)
	}
}

func TestIssueListHasNoMergedState(t *testing.T) {
	fakeGh(t, map[string]string{"issue list": `[]`}, nil)
	app := &App{}
	if _, err := app.ListIssues("izll/asmgr", "merged", ""); err == nil {
		t.Fatal("issues were listed as merged")
	}
	if items, err := app.ListIssues("izll/asmgr", "all", ""); err != nil || items == nil {
		t.Fatalf("all: %v, %v", items, err)
	}
}

func TestPullRequestDetailGathersTheDiscussion(t *testing.T) {
	fakeGh(t, map[string]string{"pr view": `{"number":7,"title":"Add X","body":"## What\nIt adds X.","author":{"login":"a"},
		"state":"MERGED","isDraft":false,"createdAt":"2026-11-01T10:00:00Z","updatedAt":"2026-11-03T10:00:00Z","mergedAt":"2026-11-03T09:00:00Z",
		"url":"u","labels":[],"headRefName":"x","baseRefName":"master","reviewDecision":"APPROVED","additions":12,"deletions":3,
		"comments":[{"author":{"login":"b"},"body":"later comment","createdAt":"2026-11-02T12:00:00Z"}],
		"reviews":[{"author":{"login":"c"},"body":"looks good","state":"APPROVED","submittedAt":"2026-11-02T10:00:00Z"},
		           {"author":{"login":"d"},"body":"","state":"COMMENTED","submittedAt":"2026-11-02T11:00:00Z"},
		           {"author":{"login":"me"},"body":"my draft","state":"PENDING","submittedAt":""}],
		"changedFiles":2,
		"statusCheckRollup":[{"__typename":"CheckRun","status":"COMPLETED","conclusion":"SUCCESS"},{"__typename":"CheckRun","status":"COMPLETED","conclusion":"FAILURE"}]}`}, nil)
	app := &App{}
	pr, err := app.GetPullRequest("izll/asmgr", 7)
	if err != nil {
		t.Fatal(err)
	}
	if pr.Body != "## What\nIt adds X." || pr.State != "MERGED" || pr.MergedAt == "" || pr.Additions != 12 || pr.ChangedFiles != 2 || pr.Checks != "failure" {
		t.Fatalf("pr = %+v", pr)
	}
	// Reviews and comments in one line of time; an empty "commented" review says nothing,
	// and the viewer's own unsubmitted review is not part of the discussion yet.
	if len(pr.Discussion) != 2 || pr.Discussion[0].Kind != "review" || pr.Discussion[0].State != "APPROVED" ||
		pr.Discussion[1].Author != "b" {
		t.Fatalf("discussion = %+v", pr.Discussion)
	}
}

func TestChecksSummary(t *testing.T) {
	for want, rollup := range map[string][]ghCheck{
		"":         nil,
		"success":  {{Status: "COMPLETED", Conclusion: "SUCCESS"}, {Conclusion: "SKIPPED", Status: "COMPLETED"}},
		"pending":  {{Status: "IN_PROGRESS"}, {Status: "COMPLETED", Conclusion: "SUCCESS"}},
		"failure":  {{Status: "IN_PROGRESS"}, {Status: "COMPLETED", Conclusion: "TIMED_OUT"}},
		"success ": {{Status: "COMPLETED", Conclusion: "STALE"}, {Status: "COMPLETED", Conclusion: "SUCCESS"}},
	} {
		if got := checksSummary(rollup); got != strings.TrimSpace(want) {
			t.Errorf("%v: %q, want %q", rollup, got, want)
		}
	}
	if checksSummary([]ghCheck{{Typename: "StatusContext", State: "PENDING"}}) != "pending" ||
		checksSummary([]ghCheck{{Typename: "StatusContext", State: "SUCCESS"}}) != "success" {
		t.Error("a commit status is read by its state")
	}
}

// Nothing reaches gh that is not a repo, a number or a known state.
func TestBadInputNeverReachesGh(t *testing.T) {
	calls := fakeGh(t, map[string]string{}, nil)
	app := &App{}
	for _, repo := range []string{"", "x", "a/b/c", "--help/x", "a b/c", "../x/y"} {
		if _, err := app.ListPullRequests(repo, "open", ""); err == nil {
			t.Errorf("repo %q was accepted", repo)
		}
	}
	if _, err := app.ListPullRequests("a/b", "draft", ""); err == nil {
		t.Error("an unknown state was accepted")
	}
	if _, err := app.GetIssue("a/b", 0); err == nil {
		t.Error("issue 0 was asked for")
	}
	if _, err := app.GetPullRequestFiles("a/b", -1); err == nil {
		t.Error("PR -1 was asked for")
	}
	if len(*calls) != 0 {
		t.Fatalf("gh ran: %v", *calls)
	}
}

func TestGhFailuresAreTold(t *testing.T) {
	fakeGh(t, nil, errors.New("exit status 4"))
	if _, err := (&App{}).ListIssues("a/b", "open", ""); err == nil || err.Error() != "error.ghNotLoggedIn" {
		t.Fatalf("not logged in: %v", err)
	}
	old := runGh
	runGh = func(context.Context, ...string) ([]byte, []byte, error) { return nil, nil, exec.ErrNotFound }
	defer func() { runGh = old }()
	if _, err := (&App{}).ListIssues("a/b", "open", ""); err == nil || err.Error() != "error.ghMissing" {
		t.Fatalf("missing: %v", err)
	}
	runGh = func(context.Context, ...string) ([]byte, []byte, error) {
		return nil, []byte("GraphQL: Could not resolve to a Repository with the name 'a/b'.\nmore"), errors.New("exit status 1")
	}
	if _, err := (&App{}).ListIssues("a/b", "open", ""); err == nil || !strings.HasPrefix(err.Error(), "error.ghFailed|GraphQL: Could not resolve") {
		t.Fatalf("other: %v", err)
	}
}

// A pull request's files, each with its own patch, from the REST API: the whole diff
// is refused past 300 files, and gh pr view lists 100 at most.
func TestPullRequestFilesComePageByPage(t *testing.T) {
	var asked []string
	old := runGh
	runGh = func(ctx context.Context, args ...string) ([]byte, []byte, error) {
		asked = args
		// gh prints one array per page.
		return []byte(`[{"filename":"a.go","status":"modified","additions":1,"deletions":1,"patch":"@@ -1 +1 @@\n-old\n+new"}]
[{"filename":"new.md","previous_filename":"old.md","status":"renamed","additions":0,"deletions":0},
 {"filename":"logo.png","status":"added","additions":0,"deletions":0}]`), nil, nil
	}
	t.Cleanup(func() { runGh = old })
	files, err := (&App{}).GetPullRequestFiles("izll/asmgr", 7)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(asked, []string{"api", "--paginate", "repos/izll/asmgr/pulls/7/files?per_page=100"}) {
		t.Fatalf("args = %v", asked)
	}
	if len(files) != 3 || files[0].Patch != "@@ -1 +1 @@\n-old\n+new" || files[1].PreviousPath != "old.md" ||
		files[1].Status != "renamed" || files[2].Patch != "" {
		t.Fatalf("files = %+v", files)
	}
}

func TestRemoteShownWithoutCredentials(t *testing.T) {
	for remote, want := range map[string]string{
		"https://oauth2:glpat-SECRET@gitlab.example.com/x/y.git": "https://gitlab.example.com/x/y.git",
		"https://user@gitlab.com/x/y.git":                        "https://gitlab.com/x/y.git",
		"git@gitlab.com:x/y.git":                                 "git@gitlab.com:x/y.git",
		"/srv/git/x.git":                                         "/srv/git/x.git",
		// Not a URL Go can read: the credentials are left out all the same.
		"https://u:p%zz@host.example/x.git": "https://host.example/x.git",
	} {
		if got := remoteForDisplay(remote); got != want {
			t.Errorf("%q: %q", remote, got)
		}
	}
}

// A server that is not connected says so, rather than "no repository".
func TestRepoLookupErrorsAreKept(t *testing.T) {
	if got := repoLookupError(errors.New("error.serverNotConnected")); got != "error.serverNotConnected" {
		t.Errorf("got %q", got)
	}
	if got := repoLookupError(errors.New("exit status 2")); got != "error.githubNoRepo" {
		t.Errorf("got %q", got)
	}
}

// The repository is the tab's: its origin, read where the tab works.
func TestTheTabsRepoIsItsOrigin(t *testing.T) {
	app, parent, inner, _ := diffFolderTestApp(t, session.FollowedWindow{ID: "own", Index: 1, Name: "own", Agent: session.AgentTerminal})
	_ = parent
	dashboardGit(t, inner, "remote", "add", "origin", "git@github.com:izll/inner-repo.git")
	inst, _ := app.storage.GetInstance("s")
	inst.FollowedWindows[0].WorkDir = inner
	if err := app.storage.UpdateInstance(inst); err != nil {
		t.Fatal(err)
	}
	if got := app.GitHubRepoOfTab("s", 1); got.Repo != "izll/inner-repo" || got.Error != "" {
		t.Fatalf("got %+v", got)
	}
	// The session's folder is no repository at all.
	if got := app.GitHubRepoOfTab("s", 0); got.Repo != "" || got.Error == "" {
		t.Fatalf("no repo: %+v", got)
	}
}

// The open counts beside the two buttons: one gh call, kept a while per repository.
func TestOpenCountsAreKeptAWhile(t *testing.T) {
	githubCounts.Range(func(key, _ any) bool { githubCounts.Delete(key); return true })
	t.Cleanup(func() { githubCounts.Range(func(key, _ any) bool { githubCounts.Delete(key); return true }) })
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	oldNow := githubNow
	githubNow = func() time.Time { return now }
	t.Cleanup(func() { githubNow = oldNow })
	var asked [][]string
	old := runGh
	runGh = func(ctx context.Context, args ...string) ([]byte, []byte, error) {
		asked = append(asked, args)
		return []byte(`{"data":{"prs":{"issueCount":0},"prsMine":{"issueCount":0},"issues":{"issueCount":6},"issuesMine":{"issueCount":2},"reviews":{"issueCount":1}}}`), nil, nil
	}
	t.Cleanup(func() { runGh = old })

	app := &App{}
	counts, err := app.GitHubOpenCounts("izll/asmgr", false)
	if err != nil || counts.PullRequests != 0 || counts.Issues != 6 || counts.IssuesMine != 2 || counts.ReviewRequests != 1 {
		t.Fatalf("counts = %+v, %v", counts, err)
	}
	// One GraphQL asking for all five: the settings choose which show, without asking
	// again. The repository goes in as a variable, never into the query's text.
	args := asked[0]
	if !slices.Equal(args[:2], []string{"api", "graphql"}) || strings.Contains(strings.Join(args[:4], " "), "izll/asmgr") {
		t.Fatalf("args = %v", args)
	}
	for _, want := range []string{
		"all=repo:izll/asmgr is:pr is:open",
		"prsMine=repo:izll/asmgr is:pr is:open author:@me",
		"iss=repo:izll/asmgr is:issue is:open",
		"issMine=repo:izll/asmgr is:issue is:open assignee:@me",
		"rev=repo:izll/asmgr is:pr is:open review-requested:@me",
	} {
		if !slices.Contains(args, want) {
			t.Errorf("not asked: %q in %v", want, args)
		}
	}
	app.GitHubOpenCounts("izll/asmgr", false)
	if len(asked) != 1 {
		t.Fatalf("asked again within the while: %d", len(asked))
	}
	now = now.Add(githubCountsTTL + time.Second)
	app.GitHubOpenCounts("izll/asmgr", false)
	if len(asked) != 2 {
		t.Fatalf("not asked again after it: %d", len(asked))
	}
	if _, err := app.GitHubOpenCounts("not a repo", false); err == nil || len(asked) != 2 {
		t.Fatal("a bad repository name was asked about")
	}
}

// A failure is not kept: gh logged in a minute later counts at once.
func TestOpenCountsFailureIsNotKept(t *testing.T) {
	githubCounts.Range(func(key, _ any) bool { githubCounts.Delete(key); return true })
	t.Cleanup(func() { githubCounts.Range(func(key, _ any) bool { githubCounts.Delete(key); return true }) })
	calls := 0
	old := runGh
	runGh = func(ctx context.Context, args ...string) ([]byte, []byte, error) {
		calls++
		return nil, []byte("gh auth login"), errors.New("exit status 4")
	}
	t.Cleanup(func() { runGh = old })
	(&App{}).GitHubOpenCounts("a/b", false)
	(&App{}).GitHubOpenCounts("a/b", false)
	if calls != 2 {
		t.Fatalf("calls = %d", calls)
	}
}

// Where the two buttons are, and whether they count.
func TestGitHubSettingsRoundTrip(t *testing.T) {
	storage := guardedTestStorage(t)
	app := &App{storage: storage, projectGate: projectgate.Gate{Locked: true}}
	oldMouse, oldShell := applyRuntimeMouseCopy, applyRuntimeTerminalShell
	applyRuntimeMouseCopy = func(context.Context, bool) {}
	applyRuntimeTerminalShell = func(string) {}
	t.Cleanup(func() { applyRuntimeMouseCopy, applyRuntimeTerminalShell = oldMouse, oldShell })

	for in, want := range map[string]string{"icons": "icons", "": "", "elsewhere": ""} {
		if err := app.SaveSettings(SettingsInfo{GitHubPlacement: in, GitHubHideCounts: true}, ""); err != nil {
			t.Fatal(err)
		}
		got, _ := app.GetSettings()
		if got.GitHubPlacement != want || !got.GitHubHideCounts {
			t.Errorf("saved %q, read back %q, hide %v", in, got.GitHubPlacement, got.GitHubHideCounts)
		}
	}

	// Which open issues and pull requests are counted, and whether review requests are.
	for in, want := range map[string]string{"mine": "mine", "": "", "x": ""} {
		if err := app.SaveSettings(SettingsInfo{GitHubIssueCount: in, GitHubPrCount: in, GitHubHideReviews: true}, ""); err != nil {
			t.Fatal(err)
		}
		got, _ := app.GetSettings()
		if got.GitHubIssueCount != want || got.GitHubPrCount != want || !got.GitHubHideReviews {
			t.Errorf("saved %q, read back %q / %q, hide reviews %v", in, got.GitHubIssueCount, got.GitHubPrCount, got.GitHubHideReviews)
		}
	}

	// Per repository: all, or one's own, whatever the setting for every repository says.
	// A name that is no repository, or a choice that is none, is not kept.
	if err := app.SaveSettings(SettingsInfo{GitHubRepoCounts: map[string]GitHubRepoCounting{
		"izll/owned":   {Issues: "all", Prs: "all"},
		"other/thing":  {Issues: "mine"},
		"--bad":        {Issues: "all"},
		"izll/nothing": {Issues: "x", Prs: ""},
	}}, ""); err != nil {
		t.Fatal(err)
	}
	got, _ := app.GetSettings()
	if len(got.GitHubRepoCounts) != 2 || got.GitHubRepoCounts["izll/owned"] != (GitHubRepoCounting{Issues: "all", Prs: "all"}) ||
		got.GitHubRepoCounts["other/thing"] != (GitHubRepoCounting{Issues: "mine"}) {
		t.Errorf("per repository: %+v", got.GitHubRepoCounts)
	}
	// A save that does not mention them keeps them.
	if err := app.SaveSettings(SettingsInfo{}, ""); err != nil {
		t.Fatal(err)
	}
	if got, _ := app.GetSettings(); len(got.GitHubRepoCounts) != 2 {
		t.Errorf("lost by a save without them: %+v", got.GitHubRepoCounts)
	}

	// Open issues are highlighted unless asked not to.
	for _, plain := range []bool{true, false} {
		if err := app.SaveSettings(SettingsInfo{GitHubPlainIssues: plain}, ""); err != nil {
			t.Fatal(err)
		}
		if got, _ := app.GetSettings(); got.GitHubPlainIssues != plain {
			t.Errorf("saved %v, read back %v", plain, got.GitHubPlainIssues)
		}
	}

	// Where the session list shows them for every session that does not choose.
	for in, want := range map[string]string{"tabs": "tabs", "session": "session", "": "", "off": "", "x": ""} {
		if err := app.SaveSettings(SettingsInfo{GitHubSessionCounts: in}, ""); err != nil {
			t.Fatal(err)
		}
		if got, _ := app.GetSettings(); got.GitHubSessionCounts != want {
			t.Errorf("saved %q, read back %q", in, got.GitHubSessionCounts)
		}
	}
}

// A list just loaded asks afresh: the number beside the button agrees with it.
func TestOpenCountsFreshSkipsTheKeptOnes(t *testing.T) {
	githubCounts.Range(func(key, _ any) bool { githubCounts.Delete(key); return true })
	t.Cleanup(func() { githubCounts.Range(func(key, _ any) bool { githubCounts.Delete(key); return true }) })
	open := 3
	old := runGh
	runGh = func(ctx context.Context, args ...string) ([]byte, []byte, error) {
		return []byte(fmt.Sprintf(`{"data":{"prs":{"issueCount":%d},"prsMine":{"issueCount":0},"issues":{"issueCount":0},"issuesMine":{"issueCount":0},"reviews":{"issueCount":0}}}`, open)), nil, nil
	}
	t.Cleanup(func() { runGh = old })
	app := &App{}
	app.GitHubOpenCounts("a/b", false)
	open = 4
	if kept, _ := app.GitHubOpenCounts("a/b", false); kept.PullRequests != 3 {
		t.Fatalf("kept = %+v", kept)
	}
	if fresh, _ := app.GitHubOpenCounts("a/b", true); fresh.PullRequests != 4 {
		t.Fatalf("fresh = %+v", fresh)
	}
	// And what it found is kept for the next tab.
	if kept, _ := app.GitHubOpenCounts("a/b", false); kept.PullRequests != 4 {
		t.Fatalf("kept after = %+v", kept)
	}
}

// Every tab's repository on GitHub, for the counts in the session list; a repository
// that is not on GitHub has none.
func TestTheSessionsReposAreItsTabs(t *testing.T) {
	app, parent, inner, _ := diffFolderTestApp(t,
		session.FollowedWindow{ID: "a", Index: 1, Name: "a", Agent: session.AgentTerminal},
		session.FollowedWindow{ID: "b", Index: 2, Name: "b", Agent: session.AgentTerminal},
		session.FollowedWindow{ID: "c", Index: 3, Name: "c", Agent: session.AgentTerminal})
	dashboardGit(t, parent, "init", "--initial-branch=main")
	dashboardGit(t, parent, "remote", "add", "origin", "https://github.com/izll/outer.git")
	dashboardGit(t, inner, "remote", "add", "origin", "git@github.com:izll/inner.git")
	elsewhere := filepath.Join(parent, "elsewhere")
	if err := os.Mkdir(elsewhere, 0o755); err != nil {
		t.Fatal(err)
	}
	dashboardGit(t, elsewhere, "init", "--initial-branch=main")
	dashboardGit(t, elsewhere, "remote", "add", "origin", "https://gitlab.com/x/y.git")
	inst, _ := app.storage.GetInstance("s")
	inst.FollowedWindows[0].WorkDir = inner
	inst.FollowedWindows[1].WorkDir = inner
	inst.FollowedWindows[2].WorkDir = elsewhere
	if err := app.storage.UpdateInstance(inst); err != nil {
		t.Fatal(err)
	}
	got := app.GitHubReposOfSession("s")
	want := map[int]string{0: "izll/outer", 1: "izll/inner", 2: "izll/inner"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for idx, repo := range want {
		if got[idx] != repo {
			t.Errorf("tab %d: %q, want %q", idx, got[idx], repo)
		}
	}
	if got := app.GitHubReposOfSession("missing"); len(got) != 0 {
		t.Errorf("a missing session has repositories: %v", got)
	}
}

// Following Settings by default; or its own: off, in the tabs' rows, or summed up in
// the session's own.
func TestSessionGitHubCountsAreSet(t *testing.T) {
	app, _, _, project := diffFolderTestApp(t)
	if sessions, _ := app.GetSessions(); sessions[0].GitHubCounts != "" {
		t.Fatalf("on by default: %q", sessions[0].GitHubCounts)
	}
	// "" follows the setting for every session; "off" is this one's own no.
	for _, mode := range []string{"tabs", "session", "off", ""} {
		if err := app.SetSessionGitHubCounts("s", mode, project); err != nil {
			t.Fatal(err)
		}
		if sessions, _ := app.GetSessions(); sessions[0].GitHubCounts != mode {
			t.Errorf("set %q, read %q", mode, sessions[0].GitHubCounts)
		}
	}
	if err := app.SetSessionGitHubCounts("s", "everywhere", project); err == nil {
		t.Error("an unknown mode was taken")
	}
}

// An older answer arriving after a fresh one does not replace it: the count beside
// a list just loaded stays what that list says.
func TestAnOlderCountDoesNotOverwriteAFreshOne(t *testing.T) {
	githubCounts.Range(func(key, _ any) bool { githubCounts.Delete(key); return true })
	t.Cleanup(func() { githubCounts.Range(func(key, _ any) bool { githubCounts.Delete(key); return true }) })
	clock := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	var clockMu sync.Mutex
	oldNow := githubNow
	githubNow = func() time.Time { clockMu.Lock(); defer clockMu.Unlock(); clock = clock.Add(time.Second); return clock }
	t.Cleanup(func() { githubNow = oldNow })
	release := make(chan struct{})
	started := make(chan struct{}, 2)
	old := runGh
	calls := 0
	var mu sync.Mutex
	runGh = func(ctx context.Context, args ...string) ([]byte, []byte, error) {
		mu.Lock()
		calls++
		first := calls == 1
		mu.Unlock()
		started <- struct{}{}
		if first {
			<-release // the older, slower one
			return []byte(`{"data":{"prs":{"issueCount":1},"prsMine":{"issueCount":0},"issues":{"issueCount":1},"issuesMine":{"issueCount":0},"reviews":{"issueCount":0}}}`), nil, nil
		}
		return []byte(`{"data":{"prs":{"issueCount":9},"prsMine":{"issueCount":0},"issues":{"issueCount":9},"issuesMine":{"issueCount":0},"reviews":{"issueCount":0}}}`), nil, nil
	}
	t.Cleanup(func() { runGh = old })
	app := &App{}
	done := make(chan struct{})
	go func() { app.GitHubOpenCounts("a/b", false); close(done) }()
	<-started
	if fresh, _ := app.GitHubOpenCounts("a/b", true); fresh.Issues != 9 {
		t.Fatalf("fresh = %+v", fresh)
	}
	close(release)
	<-done
	if kept, _ := app.GitHubOpenCounts("a/b", false); kept.Issues != 9 {
		t.Fatalf("the older answer replaced the fresh one: %+v", kept)
	}
}

// A session in a folder of several repositories, with one chosen for its diff: the
// pull requests and issues are that one's, as its diff and history are.
func TestTheRepoFollowsTheFolderChosenForTheDiff(t *testing.T) {
	app, _, inner, project := diffFolderTestApp(t)
	dashboardGit(t, inner, "remote", "add", "origin", "https://github.com/izll/chosen.git")
	if got := app.GitHubRepoOfTab("s", 0); got.Repo != "" {
		t.Fatalf("before choosing: %+v", got)
	}
	if err := app.SetSessionDiffDir("s", inner, project); err != nil {
		t.Fatal(err)
	}
	if got := app.GitHubRepoOfTab("s", 0); got.Repo != "izll/chosen" {
		t.Fatalf("after choosing: %+v", got)
	}
	if got := app.GitHubReposOfSession("s"); got[0] != "izll/chosen" {
		t.Fatalf("the session list's: %v", got)
	}
}

// The repositories a tab's reader can be turned to: the diff's, the tab's own, its
// linked folders', and those right under the tab's folder — one level, no deeper,
// hidden folders left out.
func TestTheReposATabCanReadAreNearIt(t *testing.T) {
	app, parent, inner, project := diffFolderTestApp(t)
	dashboardGit(t, inner, "remote", "add", "origin", "https://github.com/izll/inner.git")
	mkRepo := func(rel, remote string) string {
		dir := filepath.Join(parent, rel)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		dashboardGit(t, dir, "init", "--initial-branch=main")
		if remote != "" {
			dashboardGit(t, dir, "remote", "add", "origin", remote)
		}
		return dir
	}
	mkRepo("second", "git@github.com:izll/second.git")
	mkRepo("gitlab", "https://gitlab.com/x/y.git")
	mkRepo(".hidden", "https://github.com/izll/hidden.git")
	mkRepo("deep/deeper", "https://github.com/izll/deep.git")
	if err := os.Mkdir(filepath.Join(parent, "plain"), 0o755); err != nil {
		t.Fatal(err)
	}

	repos := func() []string {
		var out []string
		for _, choice := range app.GitHubReposOfTab("s", 0) {
			mark := ""
			if choice.Current {
				mark = "*"
			}
			out = append(out, choice.Repo+mark)
		}
		return out
	}
	// No folder chosen for the diff, and the session's own is no repository: nothing
	// is current, the ones under it are offered.
	if got := repos(); !slices.Equal(got, []string{"izll/inner", "izll/second"}) {
		t.Fatalf("under the folder: %v", got)
	}
	if err := app.SetSessionDiffDir("s", filepath.Join(parent, "second"), project); err != nil {
		t.Fatal(err)
	}
	if got := repos(); !slices.Equal(got, []string{"izll/second*", "izll/inner"}) {
		t.Fatalf("the diff's first: %v", got)
	}
}

// A tab on a server has its folders there: nothing is looked for on this computer's
// disk under a path of the same name.
func TestARemoteTabsFoldersAreNotSearchedHere(t *testing.T) {
	app, parent, _, _ := diffFolderTestApp(t)
	inst, _ := app.storage.GetInstance("s")
	inst.ServerID = "box"
	if err := app.storage.UpdateInstance(inst); err != nil {
		t.Fatal(err)
	}
	read := 0
	old := nearRepoReadDir
	nearRepoReadDir = func(dir string) ([]os.DirEntry, error) { read++; return old(dir) }
	t.Cleanup(func() { nearRepoReadDir = old })
	app.GitHubReposOfTab("s", 0)
	app.GitHubHasReposNear("s", 0)
	if read != 0 {
		t.Fatalf("%s was read on this computer %d times", parent, read)
	}
}

// Linked folders are offered; no more than nearRepoLimit folders are looked at.
func TestNearReposTakeLinkedFoldersAndStopAtTheLimit(t *testing.T) {
	app, parent, _, _ := diffFolderTestApp(t, session.FollowedWindow{ID: "w", Index: 1, Name: "w", Agent: session.AgentTerminal})
	elsewhere := resolvedTempDir(t)
	dashboardGit(t, elsewhere, "init", "--initial-branch=main")
	dashboardGit(t, elsewhere, "remote", "add", "origin", "https://github.com/izll/linked.git")
	inst, _ := app.storage.GetInstance("s")
	inst.FollowedWindows[0].LinkedDirs = []string{elsewhere}
	if err := app.storage.UpdateInstance(inst); err != nil {
		t.Fatal(err)
	}
	choices := app.GitHubReposOfTab("s", 1)
	if len(choices) != 1 || choices[0].Repo != "izll/linked" || !app.GitHubHasReposNear("s", 1) {
		t.Fatalf("linked: %+v", choices)
	}

	many := filepath.Join(parent, "many")
	for i := 0; i < nearRepoLimit+10; i++ {
		dir := filepath.Join(many, fmt.Sprintf("r%03d", i))
		if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if got := reposRightUnder(many); len(got) != nearRepoLimit {
		t.Fatalf("looked at %d folders", len(got))
	}
}

// GitHub names are not case-sensitive: one repository, one choice.
func TestRepoCountKeysAreLowerCase(t *testing.T) {
	got := normalGitHubRepoCounts(map[string]GitHubRepoCounting{"IzLL/Repo": {Issues: "all"}})
	if got["izll/repo"] != (GitHubRepoCounting{Issues: "all"}) || len(got) != 1 {
		t.Fatalf("got %+v", got)
	}
}
