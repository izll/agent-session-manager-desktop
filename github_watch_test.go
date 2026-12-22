package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/izll/agent-session-manager-desktop/core/projectgate"
	"github.com/izll/agent-session-manager-desktop/session"
)

// fakeGitHub stands in for gh: the viewer, and the newest issues, pull requests and
// review requests of each repository, as the REST API answers them.
type fakeGitHub struct {
	mu      sync.Mutex
	viewer  string
	fail    error
	issues  map[string][]map[string]any // repo → newest first, PRs mixed in as GitHub does
	pulls   map[string][]map[string]any
	reviews map[string][]map[string]any
	calls   []string
	// onCall, when set, runs before each gh call is answered, outside mu: another
	// window acting while this one waits for GitHub.
	onCall func(path string)
}

func newFakeGitHub(t *testing.T) *fakeGitHub {
	t.Helper()
	fake := &fakeGitHub{viewer: "me", issues: map[string][]map[string]any{},
		pulls: map[string][]map[string]any{}, reviews: map[string][]map[string]any{}}
	old := runGh
	runGh = func(ctx context.Context, args ...string) ([]byte, []byte, error) {
		fake.mu.Lock()
		onCall := fake.onCall
		fake.mu.Unlock()
		if onCall != nil && len(args) == 2 {
			onCall(args[1])
		}
		fake.mu.Lock()
		defer fake.mu.Unlock()
		fake.calls = append(fake.calls, strings.Join(args, " "))
		if ghEnvFrom(ctx) == nil {
			t.Errorf("gh %v ran without the prompt-free environment", args)
		}
		if fake.fail != nil {
			return nil, []byte("To get started with GitHub CLI, please run:  gh auth login"), fake.fail
		}
		if len(args) != 2 || args[0] != "api" {
			t.Errorf("unexpected gh call %v", args)
			return nil, nil, fmt.Errorf("unexpected")
		}
		path := args[1]
		var answer any
		switch {
		case path == "user":
			answer = map[string]string{"login": fake.viewer}
		case strings.HasPrefix(path, "search/issues?"):
			answer = map[string]any{"items": fake.search(path)}
		case strings.Contains(path, "/issues?"):
			answer = newestFirst(fake.issues[repoInPath(path)], path)
		case strings.Contains(path, "/pulls?"):
			answer = newestFirst(fake.pulls[repoInPath(path)], path)
		default:
			t.Errorf("unexpected gh api path %q", path)
		}
		out, _ := json.Marshal(answer)
		return out, nil, nil
	}
	t.Cleanup(func() { runGh = old })
	return fake
}

func repoInPath(path string) string {
	parts := strings.SplitN(strings.TrimPrefix(path, "repos/"), "/", 3)
	return parts[0] + "/" + parts[1]
}

// searchTerms is a search's query, its qualifiers split apart.
func searchTerms(path string) []string {
	values, err := url.ParseQuery(path[strings.Index(path, "?")+1:])
	if err != nil {
		return nil
	}
	return strings.Fields(values.Get("q"))
}

func repoInSearch(path string) string {
	for _, part := range searchTerms(path) {
		if strings.HasPrefix(part, "repo:") {
			return strings.TrimPrefix(part, "repo:")
		}
	}
	return ""
}

// search answers search/issues as GitHub does for the qualifiers the watcher uses:
// review-requested:@me, assignee:@me and mentions:@me, of issues or pull requests,
// open ones. Called with f.mu held.
func (f *fakeGitHub) search(path string) []map[string]any {
	terms := searchTerms(path)
	repo := repoInSearch(path)
	if slices.Contains(terms, "review-requested:@me") {
		return f.reviews[repo]
	}
	var pool []map[string]any
	switch {
	case slices.Contains(terms, "is:issue"):
		for _, item := range f.issues[repo] {
			if item["pull_request"] == nil {
				pool = append(pool, item)
			}
		}
	case slices.Contains(terms, "is:pr"):
		pool = f.pulls[repo]
	}
	mention := regexp.MustCompile(`(?i)(?:^|[^A-Za-z0-9_-])@` + regexp.QuoteMeta(f.viewer) + `(?:$|[^A-Za-z0-9_-])`)
	var out []map[string]any
	for _, item := range pool {
		if slices.Contains(terms, "is:open") && item["state"] == "closed" {
			continue
		}
		if slices.Contains(terms, "assignee:@me") && !assignedTo(item, f.viewer) {
			continue
		}
		if slices.Contains(terms, "mentions:@me") &&
			!mention.MatchString(fmt.Sprint(item["title"])) && !mention.MatchString(fmt.Sprint(item["body"])) {
			continue
		}
		out = append(out, item)
	}
	return out
}

func assignedTo(item map[string]any, login string) bool {
	people, _ := item["assignees"].([]map[string]string)
	for _, person := range people {
		if strings.EqualFold(person["login"], login) {
			return true
		}
	}
	return false
}

// newestFirst is one page of a list endpoint, newest first, as per_page and page ask.
func newestFirst(items []map[string]any, path string) []map[string]any {
	out := make([]map[string]any, len(items))
	for i, item := range items {
		out[len(items)-1-i] = item
	}
	perPage, page := 30, 1
	if values, err := url.ParseQuery(path[strings.Index(path, "?")+1:]); err == nil {
		if n, err := strconv.Atoi(values.Get("per_page")); err == nil && n > 0 {
			perPage = min(n, 100)
		}
		if n, err := strconv.Atoi(values.Get("page")); err == nil && n > 0 {
			page = n
		}
	}
	start := min((page-1)*perPage, len(out))
	return out[start:min(start+perPage, len(out))]
}

func ghIssue(number int, author, title string, assignees ...string) map[string]any {
	people := []map[string]string{}
	for _, login := range assignees {
		people = append(people, map[string]string{"login": login})
	}
	return map[string]any{"number": number, "title": title, "body": "",
		"html_url": fmt.Sprintf("https://github.com/o/r/issues/%d", number),
		"user":     map[string]string{"login": author}, "assignees": people}
}

func (f *fakeGitHub) addIssue(repo string, item map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.issues[repo] = append(f.issues[repo], item)
}

type toldRecorder struct {
	mu        sync.Mutex
	items     []GitHubNewItem
	delivered []string
	changed   int
}

// changes is how often the notification list was said to have changed.
func (r *toldRecorder) changes() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.changed
}

func (r *toldRecorder) told() []GitHubNewItem {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]GitHubNewItem(nil), r.items...)
}

func testWatcher(t *testing.T, statePath string) (*githubWatcher, *toldRecorder) {
	t.Helper()
	if statePath == "" {
		statePath = filepath.Join(t.TempDir(), "github_watch_state.json")
	}
	rec := &toldRecorder{}
	w := &githubWatcher{
		statePath: statePath,
		notices:   &githubNotices{path: filepath.Join(filepath.Dir(statePath), "github_notifications.json")},
		changed: func() {
			rec.mu.Lock()
			rec.changed++
			rec.mu.Unlock()
		},
		emit: func(item GitHubNewItem) {
			rec.mu.Lock()
			rec.items = append(rec.items, item)
			rec.mu.Unlock()
		},
		deliver: func(_ context.Context, title, body string) error {
			rec.mu.Lock()
			rec.delivered = append(rec.delivered, title+"\n"+body)
			rec.mu.Unlock()
			return nil
		},
	}
	return w, rec
}

func watching(repo string, watch GitHubWatch) *githubLook {
	return &githubLook{Watches: map[string]GitHubWatch{repo: watch}}
}

func TestFirstCheckIsSilent(t *testing.T) {
	gh := newFakeGitHub(t)
	for n := 1; n <= 12; n++ {
		gh.addIssue("o/r", ghIssue(n, "someone", fmt.Sprintf("issue %d", n)))
	}
	w, rec := testWatcher(t, "")
	w.check(context.Background(), watching("o/r", GitHubWatch{Issues: "all"}))
	if told := rec.told(); len(told) != 0 {
		t.Fatalf("the first check told %+v", told)
	}
	// It took the mark, kept on disk for the next start.
	if mark := w.load().Marks["o/r issue"]; mark != 12 {
		t.Fatalf("mark after the first check = %d, want 12", mark)
	}
}

func TestGitHubWatcherHasSingleCancellableLifecycle(t *testing.T) {
	old := githubWatchFirstCheck
	githubWatchFirstCheck = time.Hour
	t.Cleanup(func() { githubWatchFirstCheck = old })
	app := &App{storage: guardedTestStorage(t), projectGate: projectgate.Gate{Locked: true}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	app.startGitHubWatcher(ctx)
	app.startGitHubWatcher(ctx)
	if app.githubWatch.cancel == nil {
		t.Fatal("the watcher did not start")
	}
	stopped := make(chan struct{})
	go func() {
		app.stopGitHubWatcher()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("the watcher did not stop")
	}
	app.stopGitHubWatcher()
}

func TestANewIssueIsToldOnce(t *testing.T) {
	gh := newFakeGitHub(t)
	gh.addIssue("o/r", ghIssue(1, "someone", "old"))
	w, rec := testWatcher(t, "")
	settings := watching("o/r", GitHubWatch{Issues: "all"})
	w.check(context.Background(), settings)

	gh.addIssue("o/r", ghIssue(2, "someone", "It breaks"))
	w.check(context.Background(), settings)
	w.check(context.Background(), settings)

	told := rec.told()
	if len(told) != 1 {
		t.Fatalf("told %+v, want issue 2 once", told)
	}
	want := GitHubNewItem{Repo: "o/r", Kind: "issue", Number: 2, Title: "It breaks", URL: "https://github.com/o/r/issues/2"}
	if told[0].ID == "" {
		t.Fatalf("told %+v without the id of its notice", told[0])
	}
	if told[0].ID = ""; told[0] != want {
		t.Fatalf("told %+v, want %+v", told[0], want)
	}
}

func TestOwnIssuesAreNotTold(t *testing.T) {
	gh := newFakeGitHub(t)
	gh.addIssue("o/r", ghIssue(1, "someone", "old"))
	w, rec := testWatcher(t, "")
	settings := watching("o/r", GitHubWatch{Issues: "all"})
	w.check(context.Background(), settings)

	gh.addIssue("o/r", ghIssue(2, "Me", "my own"))
	w.check(context.Background(), settings)
	if told := rec.told(); len(told) != 0 {
		t.Fatalf("the user's own issue was told: %+v", told)
	}
	// And it still counts as seen: nothing is told later for it either.
	gh.addIssue("o/r", ghIssue(3, "someone", "theirs"))
	w.check(context.Background(), settings)
	if told := rec.told(); len(told) != 1 || told[0].Number != 3 {
		t.Fatalf("told %+v, want only 3", told)
	}
}

func TestMineOnlyTellsAssignedOrMentioned(t *testing.T) {
	gh := newFakeGitHub(t)
	gh.addIssue("o/r", ghIssue(1, "someone", "old"))
	w, rec := testWatcher(t, "")
	settings := watching("o/r", GitHubWatch{Issues: "mine"})
	w.check(context.Background(), settings)

	gh.addIssue("o/r", ghIssue(2, "someone", "not for me"))
	gh.addIssue("o/r", ghIssue(3, "someone", "assigned", "ME"))
	mentioned := ghIssue(4, "someone", "mentioned")
	mentioned["body"] = "cc @me, please look"
	gh.addIssue("o/r", mentioned)
	lookalike := ghIssue(5, "someone", "another person")
	lookalike["body"] = "cc @meadow"
	gh.addIssue("o/r", lookalike)
	inTitle := ghIssue(6, "someone", "@me in the title")
	gh.addIssue("o/r", inTitle)
	w.check(context.Background(), settings)

	var numbers []int
	for _, item := range rec.told() {
		numbers = append(numbers, item.Number)
	}
	if fmt.Sprint(numbers) != "[3 4 6]" {
		t.Fatalf("told %v, want [3 4 6]", numbers)
	}
}

func TestAfterAPauseAtMostFiveAndTheRest(t *testing.T) {
	gh := newFakeGitHub(t)
	gh.addIssue("o/r", ghIssue(1, "someone", "old"))
	statePath := filepath.Join(t.TempDir(), "github_watch_state.json")
	settings := watching("o/r", GitHubWatch{Issues: "all"})
	first, _ := testWatcher(t, statePath)
	first.check(context.Background(), settings)

	// The app is closed; eight issues arrive; a new process starts with the mark on disk.
	for n := 2; n <= 9; n++ {
		gh.addIssue("o/r", ghIssue(n, "someone", fmt.Sprintf("issue %d", n)))
	}
	w, rec := testWatcher(t, statePath)
	w.check(context.Background(), settings)

	told := rec.told()
	if len(told) != 5 {
		t.Fatalf("told %d items, want 5: %+v", len(told), told)
	}
	more := 0
	for _, item := range told {
		more += item.More
	}
	if more != 3 || told[len(told)-1].More != 3 {
		t.Fatalf("the rest is told as %+v, want 3 on the last", told)
	}
	if told[0].Number != 5 || told[4].Number != 9 {
		t.Fatalf("told %+v, want the newest five, oldest first", told)
	}
}

func TestPullRequestsAndReviewRequests(t *testing.T) {
	gh := newFakeGitHub(t)
	// The issues list carries pull requests too; they are not issues.
	pr := ghIssue(1, "someone", "a pull request")
	pr["pull_request"] = map[string]string{"url": "x"}
	gh.addIssue("o/r", pr)
	gh.pulls["o/r"] = []map[string]any{ghIssue(1, "someone", "a pull request")}
	gh.reviews["o/r"] = []map[string]any{ghIssue(1, "someone", "a pull request")}
	w, rec := testWatcher(t, "")
	settings := watching("o/r", GitHubWatch{Issues: "all", Prs: "all", Reviews: true})
	w.check(context.Background(), settings)

	pr2 := ghIssue(2, "someone", "second")
	pr2["pull_request"] = map[string]string{"url": "x"}
	gh.addIssue("o/r", pr2)
	gh.pulls["o/r"] = append(gh.pulls["o/r"], ghIssue(2, "someone", "second"), ghIssue(3, "me", "mine"))
	gh.reviews["o/r"] = append(gh.reviews["o/r"], ghIssue(2, "someone", "second"))
	w.check(context.Background(), settings)
	w.check(context.Background(), settings)

	var got []string
	for _, item := range rec.told() {
		got = append(got, fmt.Sprintf("%s#%d", item.Kind, item.Number))
	}
	if strings.Join(got, " ") != "pr#2 review#2" {
		t.Fatalf("told %v, want pr#2 then review#2, once each", got)
	}
	gh.mu.Lock()
	defer gh.mu.Unlock()
	for _, call := range gh.calls {
		if strings.HasPrefix(call, "api search/issues?") && !strings.Contains(call, "review-requested") {
			t.Errorf("review search without review-requested: %s", call)
		}
	}
}

func TestNoGhNoNotificationAndOneLog(t *testing.T) {
	gh := newFakeGitHub(t)
	gh.fail = exec.ErrNotFound
	var logged bytes.Buffer
	oldOutput := log.Writer()
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(oldOutput) })

	w, rec := testWatcher(t, "")
	settings := watching("o/r", GitHubWatch{Issues: "all"})
	for range 4 {
		w.check(context.Background(), settings)
	}
	if told := rec.told(); len(told) != 0 {
		t.Fatalf("told %+v without gh", told)
	}
	if lines := strings.Count(strings.TrimSpace(logged.String()), "\n") + 1; logged.Len() == 0 || lines != 1 {
		t.Fatalf("logged %d lines, want one:\n%s", lines, logged.String())
	}
}

func TestDesktopFollowsTheSwitch(t *testing.T) {
	gh := newFakeGitHub(t)
	gh.addIssue("o/r", ghIssue(1, "someone", "old"))
	w, rec := testWatcher(t, "")
	settings := watching("o/r", GitHubWatch{Issues: "all"})
	w.check(context.Background(), settings)

	gh.addIssue("o/r", ghIssue(2, "someone", "quiet"))
	w.check(context.Background(), settings)
	if len(rec.delivered) != 0 || len(rec.told()) != 1 {
		t.Fatalf("desktop off: delivered %v, told %+v", rec.delivered, rec.told())
	}

	settings.NotifyDesktop = true
	gh.addIssue("o/r", ghIssue(3, "someone", "Loud one"))
	w.check(context.Background(), settings)
	if len(rec.delivered) != 1 || rec.delivered[0] != "New issue #3 · o/r\nLoud one" {
		t.Fatalf("desktop on: delivered %q", rec.delivered)
	}

	settings.Language = "hu"
	gh.addIssue("o/r", ghIssue(4, "someone", "Magyarul"))
	w.check(context.Background(), settings)
	if len(rec.delivered) != 2 || !strings.HasPrefix(rec.delivered[1], "Új issue #4 · o/r") {
		t.Fatalf("hu: delivered %q", rec.delivered)
	}
}

func TestOneNotificationPerRepository(t *testing.T) {
	gh := newFakeGitHub(t)
	gh.addIssue("o/r", ghIssue(1, "someone", "old"))
	storage := guardedTestStorage(t)
	app := &App{storage: storage, projectGate: projectgate.Gate{Locked: true}}

	// Two sessions' tabs on one repository, its name written two ways.
	if err := app.SetGitHubWatch("O/R", GitHubWatch{Issues: "all"}); err != nil {
		t.Fatal(err)
	}
	if err := app.SetGitHubWatch("o/r", GitHubWatch{Issues: "all", Prs: "bogus"}); err != nil {
		t.Fatal(err)
	}
	info, err := app.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if len(info.GitHubWatch) != 1 || info.GitHubWatch["o/r"] != (GitHubWatch{Issues: "all"}) {
		t.Fatalf("watched = %+v, want o/r issues only", info.GitHubWatch)
	}
	if err := app.SetGitHubWatch("not a repo", GitHubWatch{Issues: "all"}); err == nil {
		t.Fatal("a bad repository name was accepted")
	}

	// Two windows, each its own process on another project: their own storage and
	// watcher, one config directory.
	otherStorage, err := session.NewStorage()
	if err != nil {
		t.Fatal(err)
	}
	other := &App{storage: otherStorage, projectGate: projectgate.Gate{Locked: true}}
	w, rec := testWatcher(t, storage.GitHubWatchStatePath())
	otherW, otherRec := testWatcher(t, otherStorage.GitHubWatchStatePath())
	app.githubWatch.watcher, other.githubWatch.watcher = w, otherW
	both := func() {
		var done sync.WaitGroup
		for _, window := range []*App{app, other} {
			done.Add(1)
			go func() {
				defer done.Done()
				window.checkGitHubWatches(context.Background(), window.githubWatch.watcher)
			}()
		}
		done.Wait()
	}
	// What both windows told, by number: which of them tells it is not the point.
	toldNow := func() string {
		all := append(rec.told(), otherRec.told()...)
		slices.SortFunc(all, func(a, b GitHubNewItem) int { return a.Number - b.Number })
		return toldNumbers(all)
	}

	both()
	gh.addIssue("o/r", ghIssue(2, "someone", "new"))
	both()
	both()
	if told := toldNow(); told != "issue#2" {
		t.Fatalf("the two windows told %q, want issue 2 once", told)
	}

	// An empty watch removes the repository.
	if err := app.SetGitHubWatch("o/r", GitHubWatch{}); err != nil {
		t.Fatal(err)
	}
	if info, _ := other.GetSettings(); len(info.GitHubWatch) != 0 {
		t.Fatalf("still watched in the other window: %+v", info.GitHubWatch)
	}
	// Watched again later — while the other window is asking GitHub with the old
	// subscription — it starts with a silent first check, not with what came in
	// between.
	gh.addIssue("o/r", ghIssue(3, "someone", "while unwatched"))
	if err := app.SetGitHubWatch("o/r", GitHubWatch{Issues: "all"}); err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	gh.mu.Lock()
	gh.onCall = func(path string) {
		if strings.Contains(path, "/issues?") {
			once.Do(func() {
				_ = app.SetGitHubWatch("o/r", GitHubWatch{})
				_ = app.SetGitHubWatch("o/r", GitHubWatch{Issues: "all"})
			})
		}
	}
	gh.mu.Unlock()
	other.checkGitHubWatches(context.Background(), otherW)
	gh.addIssue("o/r", ghIssue(4, "someone", "while re-watched"))
	both()
	if told := toldNow(); told != "issue#2" {
		t.Fatalf("told %q after watching again, want nothing new", told)
	}
	gh.addIssue("o/r", ghIssue(5, "someone", "after"))
	both()
	if told := toldNow(); told != "issue#2 issue#5" {
		t.Fatalf("told %q, want issue 5 once after the silent first look", told)
	}
}

// askedIssuesOf says whether the fake was asked for a repository's issues.
func (f *fakeGitHub) askedIssuesOf(repo string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, call := range f.calls {
		if strings.HasPrefix(call, "api repos/"+repo+"/issues?") {
			return true
		}
	}
	return false
}

// githubWatchesFile is the app-wide subscriptions file, beside the watcher's state.
func githubWatchesFile(storage *session.Storage) string {
	return filepath.Join(filepath.Dir(storage.GitHubWatchStatePath()), "github_watch.json")
}

func TestWatchesAreTheSameInEveryProject(t *testing.T) {
	gh := newFakeGitHub(t)
	storage := guardedTestStorage(t)
	app := &App{storage: storage, projectGate: projectgate.Gate{Locked: true}}

	// Set while project A (the default one) is open…
	if err := app.SetGitHubWatch("o/r", GitHubWatch{Issues: "all"}); err != nil {
		t.Fatal(err)
	}
	// …and project B is opened.
	other, err := storage.AddProject("B")
	if err != nil {
		t.Fatal(err)
	}
	if err := storage.SetActiveProject(other.ID); err != nil {
		t.Fatal(err)
	}

	info, err := app.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if info.GitHubWatch["o/r"] != (GitHubWatch{Issues: "all"}) {
		t.Fatalf("in project B watched = %+v, want o/r issues", info.GitHubWatch)
	}
	w, _ := testWatcher(t, storage.GitHubWatchStatePath())
	app.checkGitHubWatches(context.Background(), w)
	if !gh.askedIssuesOf("o/r") {
		t.Fatalf("the watcher did not ask for o/r in project B; asked %v", gh.calls)
	}

	// Kept in a file of its own, not in either project's settings, for the user only.
	stat, err := os.Stat(githubWatchesFile(storage))
	if err != nil {
		t.Fatalf("subscriptions file: %v", err)
	}
	if runtime.GOOS != "windows" && stat.Mode().Perm() != 0o600 {
		t.Fatalf("subscriptions file mode = %v, want 0600", stat.Mode().Perm())
	}
}

func TestOldProjectWatchesAreMigrated(t *testing.T) {
	storage := guardedTestStorage(t)
	app := &App{storage: storage, projectGate: projectgate.Gate{Locked: true}}

	// An earlier build kept them in the active project's settings.
	project, err := storage.AddProject("A")
	if err != nil {
		t.Fatal(err)
	}
	if err := storage.SetActiveProject(project.ID); err != nil {
		t.Fatal(err)
	}
	if err := storage.UpdateSettings(func(s *session.Settings) { s.Language = "hu" }); err != nil {
		t.Fatal(err)
	}
	projectFile := filepath.Join(filepath.Dir(storage.GitHubWatchStatePath()), "projects", project.ID, "sessions.json")
	data, err := os.ReadFile(projectFile)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	raw["settings"].(map[string]any)["github_watch"] = map[string]any{"O/R": map[string]any{"issues": "all", "reviews": true}}
	data, _ = json.Marshal(raw)
	if err := os.WriteFile(projectFile, data, 0o600); err != nil {
		t.Fatal(err)
	}

	info, err := app.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	want := GitHubWatch{Issues: "all", Reviews: true}
	if info.GitHubWatch["o/r"] != want || info.Language != "hu" {
		t.Fatalf("after migration watched = %+v (language %q), want o/r %+v", info.GitHubWatch, info.Language, want)
	}
	if _, err := os.Stat(githubWatchesFile(storage)); err != nil {
		t.Fatalf("the migration did not write the subscriptions file: %v", err)
	}

	// Moved, not copied: another project sees it, and removing it is not undone
	// by the old field still in the project's file.
	if err := storage.SetActiveProject(""); err != nil {
		t.Fatal(err)
	}
	if info, _ := app.GetSettings(); info.GitHubWatch["o/r"] != want {
		t.Fatalf("in the default project watched = %+v", info.GitHubWatch)
	}
	if err := app.SetGitHubWatch("o/r", GitHubWatch{}); err != nil {
		t.Fatal(err)
	}
	if err := storage.SetActiveProject(project.ID); err != nil {
		t.Fatal(err)
	}
	if info, _ := app.GetSettings(); len(info.GitHubWatch) != 0 {
		t.Fatalf("removed, yet watched again: %+v", info.GitHubWatch)
	}
}

func toldNumbers(items []GitHubNewItem) string {
	var out []string
	for _, item := range items {
		out = append(out, fmt.Sprintf("%s#%d", item.Kind, item.Number))
	}
	return strings.Join(out, " ")
}

func TestMineIsToldWhenItBecomesMine(t *testing.T) {
	gh := newFakeGitHub(t)
	gh.addIssue("o/r", ghIssue(1, "someone", "already mine", "me"))
	gh.addIssue("o/r", ghIssue(2, "someone", "nobody's yet"))
	pr := ghIssue(3, "someone", "a pull request")
	gh.pulls["o/r"] = []map[string]any{pr}
	w, rec := testWatcher(t, "")
	settings := watching("o/r", GitHubWatch{Issues: "mine", Prs: "mine"})
	w.check(context.Background(), settings)
	if told := rec.told(); len(told) != 0 {
		t.Fatalf("the first check told %+v", told)
	}

	// Opened unassigned, assigned to the user later; a pull request mentions them
	// later; the user's own issue, assigned to themself, is still not told.
	gh.mu.Lock()
	gh.issues["o/r"][1]["assignees"] = []map[string]string{{"login": "ME"}}
	pr["body"] = "@me could you look?"
	gh.mu.Unlock()
	gh.addIssue("o/r", ghIssue(4, "me", "my own", "me"))
	w.check(context.Background(), settings)
	w.check(context.Background(), settings)

	if got := toldNumbers(rec.told()); got != "issue#2 pr#3" {
		t.Fatalf("told %q, want issue#2 pr#3, once each", got)
	}
	gh.mu.Lock()
	defer gh.mu.Unlock()
	for _, call := range gh.calls {
		if strings.HasPrefix(call, "api repos/") {
			t.Errorf("\"mine\" read a whole list instead of searching: %s", call)
		}
	}
}

func TestAfterALongPauseTheRestIsCounted(t *testing.T) {
	gh := newFakeGitHub(t)
	gh.addIssue("o/r", ghIssue(1, "someone", "old"))
	statePath := filepath.Join(t.TempDir(), "github_watch_state.json")
	settings := watching("o/r", GitHubWatch{Issues: "all"})
	first, _ := testWatcher(t, statePath)
	first.check(context.Background(), settings)

	// Forty issues, a pull request between every two: the issues list carries both.
	add := func(from, to int) {
		for n := from; n <= to; n++ {
			item := ghIssue(n, "someone", fmt.Sprintf("item %d", n))
			if n%3 == 0 {
				item["pull_request"] = map[string]string{"url": "x"}
			}
			gh.addIssue("o/r", item)
		}
	}
	add(2, 61) // 40 issues, 20 pull requests
	w, rec := testWatcher(t, statePath)
	w.check(context.Background(), settings)
	told := rec.told()
	if len(told) != 5 || told[4].More != 35 || told[4].MoreAtLeast {
		t.Fatalf("after 40: told %d, last %+v; want 5 and 35 more, exactly", len(told), told[len(told)-1])
	}

	// More than three pages: the mark is not reached, the count is a floor.
	add(62, 561)
	w2, rec2 := testWatcher(t, statePath)
	w2.check(context.Background(), settings)
	told = rec2.told()
	last := told[len(told)-1]
	if len(told) != 5 || !last.MoreAtLeast || last.More != 200-5 {
		t.Fatalf("after 500: told %d, last %+v; want 5 and at least 195 more", len(told), last)
	}
	if _, body := githubNotificationText(last, "en"); !strings.HasSuffix(body, "…and 195+ more") {
		t.Fatalf("desktop text %q, want it to end in \"…and 195+ more\"", body)
	}
	if _, body := githubNotificationText(last, "hu"); !strings.HasSuffix(body, "…és még legalább 195") {
		t.Fatalf("hu desktop text %q", body)
	}
	if mark := w2.load().Marks["o/r issue"]; mark != 560 {
		t.Fatalf("mark = %d, want 560", mark)
	}
}

func TestAWindowsForgetIsNotUndoneByAnotherWindowsLook(t *testing.T) {
	gh := newFakeGitHub(t)
	for n := 1; n <= 3; n++ {
		gh.addIssue("o/r", ghIssue(n, "someone", "old"))
	}
	statePath := filepath.Join(t.TempDir(), "github_watch_state.json")
	settings := watching("o/r", GitHubWatch{Issues: "all"})
	one, _ := testWatcher(t, statePath)
	other, _ := testWatcher(t, statePath)
	one.check(context.Background(), settings)

	// While the first window waits for GitHub, the other switches the issues off.
	var once sync.Once
	gh.onCall = func(path string) {
		if strings.Contains(path, "/issues?") {
			once.Do(func() { other.forget("o/r", GitHubWatch{}) })
		}
	}
	gh.addIssue("o/r", ghIssue(4, "someone", "new"))
	one.check(context.Background(), settings)
	if mark, ok := other.load().Marks["o/r issue"]; ok {
		t.Fatalf("the look begun before the forget wrote its mark back: %d", mark)
	}
}

func TestTwoWindowsTellAnIssueOnce(t *testing.T) {
	gh := newFakeGitHub(t)
	gh.addIssue("o/r", ghIssue(1, "someone", "old"))
	statePath := filepath.Join(t.TempDir(), "github_watch_state.json")
	settings := watching("o/r", GitHubWatch{Issues: "all"})
	one, recOne := testWatcher(t, statePath)
	other, recOther := testWatcher(t, statePath)
	one.check(context.Background(), settings)

	// Both windows ask GitHub at once and compare at once.
	var arrived sync.WaitGroup
	gh.onCall = func(path string) {
		if strings.Contains(path, "/issues?") {
			arrived.Done()
			arrived.Wait()
		}
	}
	const rounds = 20
	for n := 2; n < 2+rounds; n++ {
		gh.addIssue("o/r", ghIssue(n, "someone", fmt.Sprintf("issue %d", n)))
		arrived.Add(2)
		var done sync.WaitGroup
		for _, w := range []*githubWatcher{one, other} {
			done.Add(1)
			go func() {
				defer done.Done()
				w.check(context.Background(), settings)
			}()
		}
		done.Wait()
	}
	all := append(recOne.told(), recOther.told()...)
	seen := map[int]int{}
	for _, item := range all {
		seen[item.Number]++
	}
	for n := 2; n < 2+rounds; n++ {
		if seen[n] != 1 {
			t.Errorf("issue %d told %d times", n, seen[n])
		}
	}
}

func TestSetGitHubWatchFieldChangesOnlyThatField(t *testing.T) {
	newFakeGitHub(t)
	storage := guardedTestStorage(t)
	app := &App{storage: storage, projectGate: projectgate.Gate{Locked: true}}
	// Another window: its own process, its own storage, the same files.
	otherStorage, err := session.NewStorage()
	if err != nil {
		t.Fatal(err)
	}
	other := &App{storage: otherStorage, projectGate: projectgate.Gate{Locked: true}}

	if err := app.SetGitHubWatchField("O/R", "issues", "all"); err != nil {
		t.Fatal(err)
	}
	if err := other.SetGitHubWatchField("o/r", "prs", "mine"); err != nil {
		t.Fatal(err)
	}
	if err := app.SetGitHubWatchField("o/r", "reviews", "on"); err != nil {
		t.Fatal(err)
	}
	watches, err := app.GetGitHubWatches()
	if err != nil {
		t.Fatal(err)
	}
	if want := (GitHubWatch{Issues: "all", Prs: "mine", Reviews: true}); watches["o/r"] != want {
		t.Fatalf("watched = %+v, want %+v", watches, want)
	}
	if err := other.SetGitHubWatchField("o/r", "issues", ""); err != nil {
		t.Fatal(err)
	}
	if watches, _ := app.GetGitHubWatches(); watches["o/r"] != (GitHubWatch{Prs: "mine", Reviews: true}) {
		t.Fatalf("after issues off: %+v", watches)
	}
	for _, bad := range [][2]string{{"labels", "all"}, {"issues", "on"}, {"reviews", "all"}} {
		if err := app.SetGitHubWatchField("o/r", bad[0], bad[1]); err == nil {
			t.Errorf("%s=%q was accepted", bad[0], bad[1])
		}
	}
	if err := app.SetGitHubWatchField("not a repo", "issues", "all"); err == nil {
		t.Error("a bad repository name was accepted")
	}
	if err := app.SetGitHubWatchField("o/r", "prs", ""); err != nil {
		t.Fatal(err)
	}
	if err := app.SetGitHubWatchField("o/r", "reviews", ""); err != nil {
		t.Fatal(err)
	}
	if watches, _ := app.GetGitHubWatches(); len(watches) != 0 {
		t.Fatalf("nothing watched, yet listed: %+v", watches)
	}
}

func TestTwoWindowsChangingSubscriptionsAtOnceKeepBoth(t *testing.T) {
	newFakeGitHub(t)
	storage := guardedTestStorage(t)
	otherStorage, err := session.NewStorage()
	if err != nil {
		t.Fatal(err)
	}
	windows := []*App{
		{storage: storage, projectGate: projectgate.Gate{Locked: true}},
		{storage: otherStorage, projectGate: projectgate.Gate{Locked: true}},
	}
	if _, err := windows[0].GetGitHubWatches(); err != nil { // the file, made once
		t.Fatal(err)
	}
	const repos = 20
	var done sync.WaitGroup
	for n := range repos {
		done.Add(1)
		go func() {
			defer done.Done()
			if err := windows[n%2].SetGitHubWatchField(fmt.Sprintf("o/r%d", n), "issues", "all"); err != nil {
				t.Error(err)
			}
		}()
	}
	done.Wait()
	watches, err := windows[0].GetGitHubWatches()
	if err != nil {
		t.Fatal(err)
	}
	if len(watches) != repos {
		t.Fatalf("%d of %d subscriptions kept: %v", len(watches), repos, watches)
	}
}

func TestOwnItemsAreToldWhenAsked(t *testing.T) {
	for _, own := range []bool{false, true} {
		gh := newFakeGitHub(t)
		gh.addIssue("o/r", ghIssue(1, "someone", "old"))
		w, rec := testWatcher(t, "")
		settings := watching("o/r", GitHubWatch{Issues: "all", Own: own})
		w.check(context.Background(), settings)

		gh.addIssue("o/r", ghIssue(2, "Me", "my own"))
		gh.addIssue("o/r", ghIssue(3, "someone", "theirs"))
		w.check(context.Background(), settings)
		w.check(context.Background(), settings)
		want := "issue#3"
		if own {
			want = "issue#2 issue#3"
		}
		if got := toldNumbers(rec.told()); got != want {
			t.Errorf("own=%v: told %q, want %q", own, got, want)
		}
	}
}

func TestOwnItemsInMineMode(t *testing.T) {
	for _, own := range []bool{false, true} {
		gh := newFakeGitHub(t)
		gh.addIssue("o/r", ghIssue(1, "someone", "old", "me"))
		w, rec := testWatcher(t, "")
		settings := watching("o/r", GitHubWatch{Issues: "mine", Own: own})
		w.check(context.Background(), settings)

		// The user's own, assigned to themself; their own, not theirs to do; another's
		// assigned to them. "Own too" does not make every own issue "mine".
		gh.addIssue("o/r", ghIssue(2, "me", "my own, assigned", "me"))
		gh.addIssue("o/r", ghIssue(3, "me", "my own, nobody's"))
		gh.addIssue("o/r", ghIssue(4, "someone", "assigned", "me"))
		w.check(context.Background(), settings)
		w.check(context.Background(), settings)
		want := "issue#4"
		if own {
			want = "issue#2 issue#4"
		}
		if got := toldNumbers(rec.told()); got != want {
			t.Errorf("own=%v: told %q, want %q", own, got, want)
		}
	}
}

func TestSetGitHubWatchFieldOwn(t *testing.T) {
	newFakeGitHub(t)
	app := &App{storage: guardedTestStorage(t), projectGate: projectgate.Gate{Locked: true}}

	// Nothing watched: "own too" alone is nothing to keep.
	if err := app.SetGitHubWatchField("o/r", "own", "on"); err != nil {
		t.Fatal(err)
	}
	if watches, _ := app.GetGitHubWatches(); len(watches) != 0 {
		t.Fatalf("own alone was kept: %+v", watches)
	}
	for _, step := range [][2]string{{"issues", "all"}, {"prs", "mine"}, {"reviews", "on"}, {"own", "on"}} {
		if err := app.SetGitHubWatchField("o/r", step[0], step[1]); err != nil {
			t.Fatal(err)
		}
	}
	watches, err := app.GetGitHubWatches()
	if err != nil {
		t.Fatal(err)
	}
	if want := (GitHubWatch{Issues: "all", Prs: "mine", Reviews: true, Own: true}); watches["o/r"] != want {
		t.Fatalf("watched = %+v, want %+v", watches["o/r"], want)
	}
	if err := app.SetGitHubWatchField("o/r", "own", ""); err != nil {
		t.Fatal(err)
	}
	if watches, _ := app.GetGitHubWatches(); watches["o/r"] != (GitHubWatch{Issues: "all", Prs: "mine", Reviews: true}) {
		t.Fatalf("after own off: %+v", watches["o/r"])
	}
	if err := app.SetGitHubWatchField("o/r", "own", "all"); err == nil {
		t.Error(`own="all" was accepted`)
	}
	// Own stays only beside something watched.
	if err := app.SetGitHubWatchField("o/r", "own", "on"); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"issues", "prs", "reviews"} {
		if err := app.SetGitHubWatchField("o/r", field, ""); err != nil {
			t.Fatal(err)
		}
	}
	if watches, _ := app.GetGitHubWatches(); len(watches) != 0 {
		t.Fatalf("nothing watched, yet listed: %+v", watches)
	}
}
