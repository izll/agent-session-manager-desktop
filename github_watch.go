package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/izll/agent-session-manager-desktop/session"
)

// Being told of new issues, pull requests and review requests.
//
// A subscription is a repository's, not a session's or a tab's: an issue belongs to a
// repository, and every session working in it must not tell the same issue again. A
// watcher in the backend asks GitHub through gh every few minutes, for the watched
// repositories only, and keeps per repository and kind the newest number it has seen,
// on disk, so what came in while the app was closed is told on the next start. The
// first look at a repository only takes that mark: subscribing is not a burst of
// everything already there.

// GitHubWatch is one repository's subscription.
type GitHubWatch = session.GitHubWatch

// GitHubWatchStatus says whether the watcher can ask GitHub, and if not, why: a key
// the interface translates, as the reader's errors are.
type GitHubWatchStatus struct {
	Available bool   `json:"available"`
	Reason    string `json:"reason"`
}

// GitHubNewItem is one thing told: the github:new-item event. ID is its notice's in
// the list of what was told (github_notifications.go), "" if it could not be listed.
// More, on the last of
// a repository's burst, is how many more there were than were told one by one;
// MoreAtLeast says that count is a floor: after a long pause the look did not reach
// back as far as what was seen last.
type GitHubNewItem struct {
	ID          string `json:"id"`
	Repo        string `json:"repo"`
	Kind        string `json:"kind"` // "issue", "pr", "review"
	Number      int    `json:"number"`
	Title       string `json:"title"`
	URL         string `json:"url"`
	More        int    `json:"more"`
	MoreAtLeast bool   `json:"moreAtLeast"`
}

const (
	// githubWatchMostTold is how many of one repository's kind are told one by one
	// after a pause; the rest is one "and N more".
	githubWatchMostTold = 5
	// githubWatchKeptReviews caps the review requests remembered per repository.
	githubWatchKeptReviews = 200
	// githubWatchKeptMine caps the numbers remembered per repository and kind as
	// already told under "mine".
	githubWatchKeptMine = 500
	// githubWatchPageSize and githubWatchMostPages are how far back a look at the
	// newest goes after a pause: three pages of a hundred, then "N+ more".
	githubWatchPageSize  = 100
	githubWatchMostPages = 3
)

var (
	githubWatchInterval = 3 * time.Minute
	// githubWatchFirstCheck is the first look after start: soon, so what came while
	// the app was closed is told, but not in the middle of starting up.
	githubWatchFirstCheck = 20 * time.Second
)

// normalGitHubWatch keeps a subscription to what there is.
func normalGitHubWatch(watch GitHubWatch) GitHubWatch {
	keep := func(mode string) string {
		if mode == "all" || mode == "mine" {
			return mode
		}
		return ""
	}
	out := GitHubWatch{Issues: keep(watch.Issues), Prs: keep(watch.Prs), Reviews: watch.Reviews}
	// "Own too" is kept beside something watched; alone it is nothing to keep.
	out.Own = watch.Own && out != (GitHubWatch{})
	return out
}

// normalGitHubWatches keeps the repositories that are names and watch something,
// their names in lower case: GitHub's are not case-sensitive.
func normalGitHubWatches(in map[string]GitHubWatch) map[string]GitHubWatch {
	out := map[string]GitHubWatch{}
	for repo, watch := range in {
		if checkRepo(repo) != nil {
			continue
		}
		if watch = normalGitHubWatch(watch); watch != (GitHubWatch{}) {
			out[strings.ToLower(repo)] = watch
		}
	}
	return out
}

// SetGitHubWatch sets what the user is told about one repository; an empty watch
// stops watching it. A kind switched off forgets how far it had got, so switching it
// on again starts with a silent first look rather than with everything since.
//
// The subscriptions are the app's, not the open project's (storage.GitHubWatches):
// the user is told of a repository whichever project is open. So no project gate:
// a window that only looks at its project may still change them.
func (a *App) SetGitHubWatch(repo string, watch GitHubWatch) error {
	return a.changeGitHubWatch(repo, func(GitHubWatch) GitHubWatch { return watch })
}

// SetGitHubWatchField changes one thing told of a repository, leaving the rest as
// it is now on disk: field is "issues" or "prs" with value "all", "mine" or "" (off),
// or "reviews" or "own" with "on" or "". The interface sends what was clicked, not a whole
// watch built from a copy another window may since have changed.
func (a *App) SetGitHubWatchField(repo, field, value string) error {
	var change func(GitHubWatch) GitHubWatch
	switch {
	case (field == "issues" || field == "prs") && (value == "all" || value == "mine" || value == ""):
		change = func(watch GitHubWatch) GitHubWatch {
			if field == "issues" {
				watch.Issues = value
			} else {
				watch.Prs = value
			}
			return watch
		}
	case field == "reviews" && (value == "on" || value == ""):
		change = func(watch GitHubWatch) GitHubWatch {
			watch.Reviews = value == "on"
			return watch
		}
	case field == "own" && (value == "on" || value == ""):
		change = func(watch GitHubWatch) GitHubWatch {
			watch.Own = value == "on"
			return watch
		}
	default:
		return fmt.Errorf("unknown GitHub watch setting %s=%q", field, value)
	}
	return a.changeGitHubWatch(repo, change)
}

// GetGitHubWatches is what is watched now, as the watcher reads it: what the
// interface reloads after a change.
func (a *App) GetGitHubWatches() (map[string]GitHubWatch, error) {
	watches, err := a.storage.GitHubWatches()
	if err != nil {
		return nil, err
	}
	return normalGitHubWatches(watches), nil
}

// changeGitHubWatch changes one repository's subscription inside the one write of
// the subscriptions, from what is on disk then; an empty result stops watching it.
func (a *App) changeGitHubWatch(repo string, change func(GitHubWatch) GitHubWatch) error {
	if err := checkRepo(repo); err != nil {
		return err
	}
	repo = strings.ToLower(repo)
	var watch GitHubWatch
	err := a.storage.UpdateGitHubWatches(func(all map[string]GitHubWatch) {
		// Kept as the watcher reads them: names in lower case, nothing unwatched.
		normal := normalGitHubWatches(all)
		clear(all)
		maps.Copy(all, normal)
		watch = normalGitHubWatch(change(all[repo]))
		if watch == (GitHubWatch{}) {
			delete(all, repo)
		} else {
			all[repo] = watch
		}
	})
	if err != nil {
		return err
	}
	a.gitHubWatcher().forget(repo, watch)
	return nil
}

// GitHubWatchStatus asks gh who the user is: what the watcher asks first.
func (a *App) GitHubWatchStatus() GitHubWatchStatus {
	ctx, cancel := context.WithTimeout(context.Background(), ghTimeout)
	defer cancel()
	if _, err := githubViewer(ctx); err != nil {
		return GitHubWatchStatus{Reason: err.Error()}
	}
	return GitHubWatchStatus{Available: true}
}

// githubWatchRunner is the App's watcher and its goroutine.
type githubWatchRunner struct {
	mu      sync.Mutex
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	watcher *githubWatcher
}

// gitHubWatcher is the App's watcher, made on first use: SetGitHubWatch needs its
// state whether the loop runs or not.
func (a *App) gitHubWatcher() *githubWatcher {
	r := &a.githubWatch
	r.mu.Lock()
	defer r.mu.Unlock()
	return a.gitHubWatcherLocked()
}

func (a *App) gitHubWatcherLocked() *githubWatcher {
	r := &a.githubWatch
	if r.watcher == nil {
		ctx := a.ctx
		r.watcher = &githubWatcher{
			statePath: a.storage.GitHubWatchStatePath(),
			notices:   a.gitHubNotices(),
			emit:      func(item GitHubNewItem) { emitEvent(ctx, "github:new-item", item) },
			changed:   func() { emitEvent(ctx, githubNoticesChanged) },
			deliver: func(ctx context.Context, title, body string) error {
				return desktopNotificationDeliver(ctx, title, body)
			},
		}
	}
	return r.watcher
}

// startGitHubWatcher runs the watcher beside the attention watcher, and like it in
// the backend: it is to tell the user while the window is not looked at, or when
// there is none.
func (a *App) startGitHubWatcher(parent context.Context) {
	r := &a.githubWatch
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cancel != nil || a.storage == nil {
		return
	}
	watcher := a.gitHubWatcherLocked()
	ctx, cancel := context.WithCancel(parent)
	r.cancel = cancel
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		timer := time.NewTimer(githubWatchFirstCheck)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
			a.checkGitHubWatches(ctx, watcher)
			timer.Reset(githubWatchInterval)
		}
	}()
}

// stopGitHubWatcher cancels the watcher and waits for it.
func (a *App) stopGitHubWatcher() {
	r := &a.githubWatch
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cancel == nil {
		return
	}
	r.cancel()
	r.wg.Wait()
	r.cancel = nil
}

// checkGitHubWatches is one look. The subscriptions are the app's, whichever project
// is open; a window that opened its project read-only — another one holds it —
// leaves the telling to that one, so two windows do not tell the same issue.
func (a *App) checkGitHubWatches(ctx context.Context, watcher *githubWatcher) {
	done, err := a.projectGate.BeginReadWithSideEffects()
	if err != nil {
		return
	}
	done()
	// How far each subscription had got is taken before the subscriptions are read:
	// one changed in between is then seen as changed, and its look is not kept.
	epochs, err := watcher.epochs()
	if err != nil {
		return
	}
	look, err := a.gitHubLook(ctx)
	if err != nil {
		return
	}
	look.epochs = epochs
	watcher.check(ctx, look)
}

// githubLook is what one look needs: what is watched, and how to tell it.
type githubLook struct {
	Watches       map[string]GitHubWatch
	NotifyDesktop bool
	Language      string
	// epochs is the subscriptions' changes counted before they were read
	// (githubWatchState.Epochs); nil, the check takes them itself.
	epochs map[string]int
}

// gitHubLook reads the subscriptions fresh, and the open project's settings for
// how to tell: the desktop switch and the language.
func (a *App) gitHubLook(ctx context.Context) (*githubLook, error) {
	watches, err := a.storage.GitHubWatches()
	if err != nil {
		return nil, err
	}
	look := &githubLook{Watches: normalGitHubWatches(watches)}
	_, _, settings, err := a.storage.LoadAllWithSettingsContext(ctx)
	if err != nil {
		return nil, err
	}
	if settings != nil {
		look.NotifyDesktop, look.Language = settings.NotifyDesktop, settings.Language
	}
	return look, nil
}

// githubWatcher remembers what it has told and tells what is new. Every window of
// the app runs one, each in its own process, on one state file: what one has told
// the others do not tell again.
type githubWatcher struct {
	statePath string
	emit      func(GitHubNewItem)
	deliver   func(ctx context.Context, title, body string) error
	notices   *githubNotices
	changed   func()

	// mu guards failure, and the state file between this process's looks and
	// forgets; the file's lock does the same between processes.
	mu sync.Mutex
	// failure is the last failure logged: gh missing is said once, not every
	// three minutes.
	failure string
}

// githubWatchState is what is kept on disk.
type githubWatchState struct {
	// Marks is the newest number seen, by "owner/name issue" and "owner/name pr",
	// of a kind watched for "all".
	Marks map[string]int `json:"marks,omitempty"`
	// Mine is what was already told — or there at the first look — of a kind
	// watched for "mine", by "owner/name issue" and "owner/name pr".
	Mine map[string][]int `json:"mine,omitempty"`
	// Reviews is the pull requests whose review request was seen, by repository.
	Reviews map[string][]int `json:"reviews,omitempty"`
	// Epochs counts the changes of a repository's subscription, in whichever
	// window: a look begun before one does not write back what it forgot.
	Epochs map[string]int `json:"epochs,omitempty"`
}

// ghWatchItem is the part of GitHub's REST answer read here.
type ghWatchItem struct {
	Number      int              `json:"number"`
	Title       string           `json:"title"`
	HTMLURL     string           `json:"html_url"`
	User        ghAuthor         `json:"user"`
	PullRequest *json.RawMessage `json:"pull_request"`
}

// found is what one repository's look found, before it is compared with the marks.
type githubWatchFound struct {
	repo    string
	issues  []ghWatchItem
	prs     []ghWatchItem
	reviews []ghWatchItem
	watch   GitHubWatch
	// asked marks the kinds that were asked and answered.
	askedIssues, askedPrs, askedReviews bool
	// short marks an "all" kind whose look did not reach back to its mark: more
	// came than three pages hold.
	issuesShort, prsShort bool
}

// check is one look at every watched repository.
func (w *githubWatcher) check(ctx context.Context, look *githubLook) {
	watches := normalGitHubWatches(look.Watches)
	if len(watches) == 0 {
		return
	}
	epochs := look.epochs
	if epochs == nil {
		var err error
		if epochs, err = w.epochs(); err != nil {
			return
		}
	}
	marks, err := w.marks()
	if err != nil {
		return
	}

	viewer, err := githubViewer(ctx)
	if err != nil {
		w.logFailure(ctx, err)
		return
	}
	repos := make([]string, 0, len(watches))
	for repo := range watches {
		repos = append(repos, repo)
	}
	sort.Strings(repos)

	var failed error
	var found []githubWatchFound
	for _, repo := range repos {
		if ctx.Err() != nil {
			return
		}
		f, err := askGitHubWatch(ctx, repo, watches[repo], marks)
		if err != nil {
			failed = err
		}
		found = append(found, f)
	}
	if failed != nil {
		w.logFailure(ctx, failed)
	} else {
		w.mu.Lock()
		w.failure = ""
		w.mu.Unlock()
	}

	told := w.compare(epochs, viewer, found)
	for _, item := range told {
		w.tell(ctx, look, item)
	}
}

// askGitHubWatch asks for one repository's newest of each watched kind. A kind that
// fails is left unasked; the others are still told. marks is how far "all" got, so
// the look reaches back that far.
func askGitHubWatch(ctx context.Context, repo string, watch GitHubWatch, marks map[string]int) (githubWatchFound, error) {
	f := githubWatchFound{repo: repo, watch: watch}
	var failed error
	switch watch.Issues {
	case "all":
		items, short, err := newestOf(ctx, "repos/"+repo+"/issues?state=all&sort=created&direction=desc", marks[repo+" issue"])
		if err != nil {
			failed = err
		} else {
			for _, item := range items {
				// The issues list carries pull requests too.
				if item.PullRequest == nil {
					f.issues = append(f.issues, item)
				}
			}
			f.askedIssues, f.issuesShort = true, short
		}
	case "mine":
		if items, err := searchMine(ctx, repo, "is:issue"); err != nil {
			failed = err
		} else {
			f.issues, f.askedIssues = items, true
		}
	}
	switch watch.Prs {
	case "all":
		if items, short, err := newestOf(ctx, "repos/"+repo+"/pulls?state=all&sort=created&direction=desc", marks[repo+" pr"]); err != nil {
			failed = err
		} else {
			f.prs, f.askedPrs, f.prsShort = items, true, short
		}
	case "mine":
		if items, err := searchMine(ctx, repo, "is:pr"); err != nil {
			failed = err
		} else {
			f.prs, f.askedPrs = items, true
		}
	}
	if watch.Reviews {
		items, err := searchGitHubWatch(ctx, "is:pr is:open review-requested:@me repo:"+repo)
		if err != nil {
			failed = err
		} else {
			f.reviews, f.askedReviews = items, true
		}
	}
	return f, failed
}

// newestOf pages back through a list, newest first, until it passes mark (0: there
// is none yet, the first page is enough), at most three pages. short says it
// stopped before it got there.
func newestOf(ctx context.Context, list string, mark int) ([]ghWatchItem, bool, error) {
	var all []ghWatchItem
	for page := 1; page <= githubWatchMostPages; page++ {
		var items []ghWatchItem
		path := fmt.Sprintf("%s&per_page=%d&page=%d", list, githubWatchPageSize, page)
		if err := githubWatchAPI(ctx, &items, path); err != nil {
			return nil, false, err
		}
		all = append(all, items...)
		if len(items) < githubWatchPageSize || mark == 0 || slices.ContainsFunc(items, func(item ghWatchItem) bool { return item.Number <= mark }) {
			return all, false, nil
		}
	}
	return all, true, nil
}

// searchMine is a repository's open issues or pull requests that are the user's:
// assigned to them, or mentioning them. Two searches rather than one involves:@me,
// which also takes in what the user opened or merely commented on; GitHub's own
// assignee: and mentions: decide, so an issue assigned or mentioning the user later,
// not just when it was opened, is found then.
func searchMine(ctx context.Context, repo, kind string) ([]ghWatchItem, error) {
	var mine []ghWatchItem
	for _, whose := range []string{"assignee:@me", "mentions:@me"} {
		items, err := searchGitHubWatch(ctx, kind+" is:open "+whose+" repo:"+repo)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			if !slices.ContainsFunc(mine, func(had ghWatchItem) bool { return had.Number == item.Number }) {
				mine = append(mine, item)
			}
		}
	}
	return mine, nil
}

// searchGitHubWatch is one page of an issue search, the most recently changed first.
func searchGitHubWatch(ctx context.Context, query string) ([]ghWatchItem, error) {
	var result struct {
		Items []ghWatchItem `json:"items"`
	}
	path := "search/issues?q=" + url.QueryEscape(query) + "&sort=updated&order=desc&per_page=100"
	if err := githubWatchAPI(ctx, &result, path); err != nil {
		return nil, err
	}
	return result.Items, nil
}

// compare takes what is new from what was found, moves the marks on, and keeps
// them on disk, all under the state's lock: two windows do not both tell one issue.
// A repository whose subscription changed since the look began is left out: the
// next look has it right. Nothing is told for a kind without a mark: that look only
// takes it.
func (w *githubWatcher) compare(epochs map[string]int, viewer string, found []githubWatchFound) []GitHubNewItem {
	var told []GitHubNewItem
	_ = w.withState(true, func(state *githubWatchState) {
		for _, f := range found {
			if state.Epochs[f.repo] != epochs[f.repo] {
				continue
			}
			whose := ownership{viewer: viewer, told: f.watch.Own}
			if f.askedIssues {
				told = append(told, newOfKind(state, f.repo, "issue", f.watch.Issues, f.issues, f.issuesShort, whose)...)
			}
			if f.askedPrs {
				told = append(told, newOfKind(state, f.repo, "pr", f.watch.Prs, f.prs, f.prsShort, whose)...)
			}
			if f.askedReviews {
				told = append(told, newReviewRequests(state, f.repo, f.reviews)...)
			}
		}
	})
	return told
}

// ownership is who the user is, and whether what they opened is told too
// (GitHubWatch.Own).
type ownership struct {
	viewer string
	told   bool
}

// leftOut says an item is the user's own and is not to be told.
func (o ownership) leftOut(item ghWatchItem) bool {
	return !o.told && strings.EqualFold(item.User.Login, o.viewer)
}

func newOfKind(state *githubWatchState, repo, kind, mode string, items []ghWatchItem, short bool, whose ownership) []GitHubNewItem {
	if mode == "mine" {
		return newOfMine(state, repo, kind, items, whose)
	}
	return newSinceMark(state, repo, kind, items, short, whose)
}

// newSinceMark is what is newer than the kind's mark, the user's own left out unless
// asked for; the mark moves past all of it.
func newSinceMark(state *githubWatchState, repo, kind string, items []ghWatchItem, short bool, whose ownership) []GitHubNewItem {
	key := repo + " " + kind
	mark, marked := state.Marks[key]
	newest := mark
	var fresh []ghWatchItem
	for _, item := range items {
		newest = max(newest, item.Number)
		if !marked || item.Number <= mark || whose.leftOut(item) {
			continue
		}
		fresh = append(fresh, item)
	}
	state.Marks[key] = newest
	return burst(repo, kind, fresh, marked && short)
}

// newOfMine is what is the user's now and was not told before, whenever it became
// theirs. Their own is remembered, not told, unless asked for. The first look only
// remembers.
func newOfMine(state *githubWatchState, repo, kind string, items []ghWatchItem, whose ownership) []GitHubNewItem {
	key := repo + " " + kind
	seen, looked := state.Mine[key]
	var fresh []ghWatchItem
	for _, item := range items {
		if slices.Contains(seen, item.Number) {
			continue
		}
		if looked && !whose.leftOut(item) {
			fresh = append(fresh, item)
		}
		seen = append(seen, item.Number)
	}
	state.Mine[key] = keepNewest(seen, githubWatchKeptMine)
	return burst(repo, kind, fresh, false)
}

// newReviewRequests is the review requests not seen before. The first look at a
// repository only remembers them.
func newReviewRequests(state *githubWatchState, repo string, items []ghWatchItem) []GitHubNewItem {
	seen, looked := state.Reviews[repo]
	var fresh []ghWatchItem
	for _, item := range items {
		if slices.Contains(seen, item.Number) {
			continue
		}
		if looked {
			fresh = append(fresh, item)
		}
		seen = append(seen, item.Number)
	}
	state.Reviews[repo] = keepNewest(seen, githubWatchKeptReviews)
	return burst(repo, "review", fresh, false)
}

// keepNewest sorts the numbers and keeps the highest most of them, never nil: an
// empty list still says the first look was taken.
func keepNewest(numbers []int, most int) []int {
	slices.Sort(numbers)
	if len(numbers) > most {
		numbers = numbers[len(numbers)-most:]
	}
	if numbers == nil {
		numbers = []int{}
	}
	return numbers
}

// burst is what is told of one kind: the newest few, oldest first, the last saying
// how many more there were — at least, when atLeast.
func burst(repo, kind string, fresh []ghWatchItem, atLeast bool) []GitHubNewItem {
	sort.Slice(fresh, func(i, j int) bool { return fresh[i].Number < fresh[j].Number })
	more := 0
	if len(fresh) > githubWatchMostTold {
		more = len(fresh) - githubWatchMostTold
		fresh = fresh[more:]
	}
	told := make([]GitHubNewItem, 0, len(fresh))
	for _, item := range fresh {
		told = append(told, GitHubNewItem{Repo: repo, Kind: kind, Number: item.Number, Title: item.Title, URL: item.HTMLURL})
	}
	if len(told) > 0 {
		told[len(told)-1].More = more
		told[len(told)-1].MoreAtLeast = atLeast && more > 0
	}
	return told
}

// tell lists one item, then shows it in the window and, if the user wants them, on
// the desktop. Listed first, so the toast carries the id of its notice.
func (w *githubWatcher) tell(ctx context.Context, look *githubLook, item GitHubNewItem) {
	recorded := false
	if w.notices != nil {
		if notice, err := w.notices.record(item, time.Now()); err != nil {
			log.Printf("[github-watch] could not list what was told: %v", err)
		} else {
			item.ID, recorded = notice.ID, true
		}
	}
	w.emit(item)
	if recorded && w.changed != nil {
		w.changed()
	}
	if !look.NotifyDesktop {
		return
	}
	title, body := githubNotificationText(item, look.Language)
	deliveryCtx, cancel := context.WithTimeout(ctx, desktopNotificationTimeout)
	defer cancel()
	if err := w.deliver(deliveryCtx, title, body); err != nil && ctx.Err() == nil {
		log.Printf("[github-watch] desktop notification failed: %v", err)
	}
}

// githubNotificationText is the desktop notification's title and text.
func githubNotificationText(item GitHubNewItem, language string) (string, string) {
	what := map[string]string{"issue": "New issue", "pr": "New pull request", "review": "Review requested"}
	more := "…and %d more"
	if item.MoreAtLeast {
		more = "…and %d+ more"
	}
	if language == "hu" {
		what = map[string]string{"issue": "Új issue", "pr": "Új pull request", "review": "Review-kérés"}
		more = "…és még %d"
		if item.MoreAtLeast {
			more = "…és még legalább %d"
		}
	}
	title := fmt.Sprintf("%s #%d · %s", what[item.Kind], item.Number, item.Repo)
	body := item.Title
	if item.More > 0 {
		body += "\n" + fmt.Sprintf(more, item.More)
	}
	return title, body
}

// forget drops what a repository's kinds had got to, for the kinds it no longer
// watches the way it did, and counts the change: a look begun before it, in this
// window or another, then keeps nothing of that repository.
func (w *githubWatcher) forget(repo string, watch GitHubWatch) {
	_ = w.withState(true, func(state *githubWatchState) {
		state.Epochs[repo]++
		for kind, mode := range map[string]string{"issue": watch.Issues, "pr": watch.Prs} {
			if mode != "all" {
				delete(state.Marks, repo+" "+kind)
			}
			if mode != "mine" {
				delete(state.Mine, repo+" "+kind)
			}
		}
		if !watch.Reviews {
			delete(state.Reviews, repo)
		}
	})
}

// logFailure says why GitHub could not be asked, once until it can be again.
func (w *githubWatcher) logFailure(ctx context.Context, err error) {
	if ctx.Err() != nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.failure == err.Error() {
		return
	}
	w.failure = err.Error()
	log.Printf("[github-watch] GitHub could not be asked, nothing is told until it can: %v", err)
}

// epochs is each repository's count of subscription changes, now.
func (w *githubWatcher) epochs() (map[string]int, error) {
	var epochs map[string]int
	err := w.withState(false, func(state *githubWatchState) { epochs = maps.Clone(state.Epochs) })
	return epochs, err
}

// marks is how far each "all" kind has got, now.
func (w *githubWatcher) marks() (map[string]int, error) {
	var marks map[string]int
	err := w.withState(false, func(state *githubWatchState) { marks = maps.Clone(state.Marks) })
	return marks, err
}

// withState runs action on the state holding its lock, in this process and across
// processes, and keeps what it changed when write.
func (w *githubWatcher) withState(write bool, action func(*githubWatchState)) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	err := session.WithCrossProcessFileLock(w.statePath+".lock", func() error {
		state := w.load()
		action(state)
		if write {
			w.save(state)
		}
		return nil
	})
	if err != nil {
		log.Printf("[github-watch] could not lock what was told: %v", err)
	}
	return err
}

// load reads the state; a missing or broken file is an empty one.
func (w *githubWatcher) load() *githubWatchState {
	state := &githubWatchState{}
	if data, err := os.ReadFile(w.statePath); err == nil {
		_ = json.Unmarshal(data, state)
	}
	if state.Marks == nil {
		state.Marks = map[string]int{}
	}
	if state.Mine == nil {
		state.Mine = map[string][]int{}
	}
	if state.Reviews == nil {
		state.Reviews = map[string][]int{}
	}
	if state.Epochs == nil {
		state.Epochs = map[string]int{}
	}
	return state
}

// save writes the state whole, through a temporary file.
func (w *githubWatcher) save(state *githubWatchState) {
	data, err := json.Marshal(state)
	if err != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(w.statePath), ".github_watch_state-*")
	if err != nil {
		log.Printf("[github-watch] could not keep what was told: %v", err)
		return
	}
	_, writeErr := tmp.Write(data)
	closeErr := tmp.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		_ = os.Remove(tmp.Name())
		log.Printf("[github-watch] could not keep what was told: %v", err)
		return
	}
	if err := os.Rename(tmp.Name(), w.statePath); err != nil {
		_ = os.Remove(tmp.Name())
		log.Printf("[github-watch] could not keep what was told: %v", err)
	}
}

// githubViewer is the login gh is signed in with.
func githubViewer(ctx context.Context) (string, error) {
	var user ghAuthor
	if err := githubWatchAPI(ctx, &user, "user"); err != nil {
		return "", err
	}
	if user.Login == "" {
		return "", errors.New("error.ghNotLoggedIn")
	}
	return user.Login, nil
}

// githubWatchAPI is one gh api call: no prompt, no terminal, a time limit.
func githubWatchAPI(parent context.Context, target any, path string) error {
	ctx, cancel := context.WithTimeout(parent, ghTimeout)
	defer cancel()
	env := append(networkGitEnv(os.Environ(), ""), "GH_PROMPT_DISABLED=1")
	out, stderr, err := runGh(withGhEnv(ctx, env), "api", path)
	if err != nil {
		return ghError(ctx, err, stderr)
	}
	if err := json.Unmarshal(out, target); err != nil {
		return fmt.Errorf("error.ghFailed|%v", err)
	}
	return nil
}
