package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/izll/agent-session-manager-desktop/session"
)

// Reading a repository's pull requests and issues.
//
// The repository is the tab's: the origin remote of the folder its diff shows — its
// own, or one chosen for the diff — read on the machine the tab works on. GitHub is
// asked through gh, on this computer, with the user's own login and the repository
// named outright (-R owner/repo) — so a tab on a server works the same. No folder is
// searched: only that one is asked about, once. Read only: no gh command here changes
// anything, and nothing but a repository name, a number and a known state reaches it.

// GitHubRepoInfo is the tab's repository on GitHub, or why there is none.
type GitHubRepoInfo struct {
	Repo  string `json:"repo"`
	Error string `json:"error"`
}

// GitHubLabel is a label on a pull request or an issue.
type GitHubLabel struct {
	Name  string `json:"name"`
	Color string `json:"color"`
}

// GitHubItem is one row of a list.
type GitHubItem struct {
	Number         int           `json:"number"`
	Title          string        `json:"title"`
	Author         string        `json:"author"`
	Labels         []GitHubLabel `json:"labels"`
	State          string        `json:"state"`
	IsDraft        bool          `json:"isDraft"`
	Comments       int           `json:"comments"`
	CreatedAt      string        `json:"createdAt"`
	UpdatedAt      string        `json:"updatedAt"`
	URL            string        `json:"url"`
	ReviewDecision string        `json:"reviewDecision"`
	HeadRef        string        `json:"headRef"`
	BaseRef        string        `json:"baseRef"`
}

// GitHubComment is one entry of the discussion: a comment, or a review.
type GitHubComment struct {
	Kind      string `json:"kind"` // "comment" or "review"
	Author    string `json:"author"`
	Body      string `json:"body"`
	CreatedAt string `json:"createdAt"`
	// State is a review's verdict: APPROVED, CHANGES_REQUESTED, COMMENTED.
	State string `json:"state"`
}

// GitHubFile is one file a pull request changes, with its patch. Patch is empty
// where GitHub leaves it out: a binary file, or one too large.
type GitHubFile struct {
	Path         string `json:"path"`
	PreviousPath string `json:"previousPath"`
	Status       string `json:"status"`
	Additions    int    `json:"additions"`
	Deletions    int    `json:"deletions"`
	Patch        string `json:"patch"`
}

// GitHubDetail is one pull request or issue, with its discussion in time order.
type GitHubDetail struct {
	GitHubItem
	Body       string          `json:"body"`
	Discussion []GitHubComment `json:"discussion"`
	// ChangedFiles counts the files; GetPullRequestFiles reads them.
	ChangedFiles int    `json:"changedFiles"`
	Additions    int    `json:"additions"`
	Deletions    int    `json:"deletions"`
	MergedAt     string `json:"mergedAt"`
	// Checks sums up the checks: "success", "failure", "pending", or "" for none.
	Checks string `json:"checks"`
}

const ghTimeout = 30 * time.Second

// runGh runs gh without a shell; a variable so tests can stand in for it.
var runGh = func(ctx context.Context, args ...string) ([]byte, []byte, error) {
	cmd := session.CommandContext(ctx, "gh", args...)
	if env := ghEnvFrom(ctx); env != nil {
		// A gh that runs git over the network (repo create --push): no
		// terminal for a prompt to wait on, and the timeout takes ssh with it.
		cmd.Env = env
		detachFromTerminal(cmd)
		cmd.WaitDelay = 5 * time.Second
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	return stdout.Bytes(), stderr.Bytes(), err
}

// ghEnvKey carries the environment a gh call must run with. On the context
// rather than a parameter, so runGh keeps the one shape that every reader and
// every test stand-in already has.
type ghEnvKey struct{}

// withGhEnv makes the gh run under ctx use env instead of the app's own.
func withGhEnv(ctx context.Context, env []string) context.Context {
	return context.WithValue(ctx, ghEnvKey{}, env)
}

// ghEnvFrom is the environment withGhEnv set, or nil for the app's own.
func ghEnvFrom(ctx context.Context) []string {
	env, _ := ctx.Value(ghEnvKey{}).([]string)
	return env
}

var (
	githubRepoName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*/[A-Za-z0-9_.-]+$`)
	// github.com — or ssh.github.com, the SSH-over-443 host, or an SSH alias such as
	// "github.com-work" — with a port perhaps, then owner/repo.
	githubRemote = regexp.MustCompile(`(?i)^(?:[a-z+]+://)?(?:[^@/]+@)?(?:ssh\.)?github\.com(?:-[A-Za-z0-9_.-]+)?(?::[0-9]+)?[:/]([A-Za-z0-9_.-]+)/([A-Za-z0-9_.-]+?)(?:\.git)?/?$`)
)

// parseGitHubRepo reads owner/repo from a remote URL on github.com.
func parseGitHubRepo(remote string) (string, bool) {
	match := githubRemote.FindStringSubmatch(strings.TrimSpace(remote))
	if match == nil {
		return "", false
	}
	return match[1] + "/" + match[2], true
}

// GitHubRepoOfTab names the GitHub repository a tab's folder belongs to.
func (a *App) GitHubRepoOfTab(sessionID string, windowIdx int) GitHubRepoInfo {
	inst, err := a.storage.GetInstance(sessionID)
	if err != nil {
		return GitHubRepoInfo{Error: "error.githubNoRepo"}
	}
	// The folder the diff shows: the tab's own, or the one chosen for it — a session
	// in a folder of several repositories reads the one its diff and history read.
	dir := a.GetDiffFolder(sessionID, windowIdx).Path
	if dir == "" {
		return GitHubRepoInfo{Error: "error.githubNoRepo"}
	}
	remote, err := inst.GitRemoteURL(windowIdx, dir, "origin")
	if err != nil {
		return GitHubRepoInfo{Error: repoLookupError(err)}
	}
	if remote == "" {
		return GitHubRepoInfo{Error: "error.githubNoRepo"}
	}
	repo, ok := parseGitHubRepo(remote)
	if !ok {
		return GitHubRepoInfo{Error: "error.githubNotGitHub|" + remoteForDisplay(remote)}
	}
	return GitHubRepoInfo{Repo: repo}
}

// repoLookupError keeps an error that says what went wrong (a server not connected);
// git's own failure — no repository, no origin — is told as such.
func repoLookupError(err error) string {
	if message := err.Error(); strings.HasPrefix(message, "error.") {
		return message
	}
	return "error.githubNoRepo"
}

// remoteForDisplay leaves out a URL's user and password: a token kept in a remote
// is not for the screen.
func remoteForDisplay(remote string) string {
	parsed, err := url.Parse(remote)
	if err != nil {
		// Not a URL Go reads (a password with a stray %): cut the user part out by hand.
		return remoteUserinfo.ReplaceAllString(remote, "://")
	}
	if parsed.Scheme == "" || parsed.User == nil {
		return remote
	}
	parsed.User = nil
	return parsed.String()
}

var remoteUserinfo = regexp.MustCompile(`://[^/@]*@`)

func ghJSON(target any, args ...string) error {
	out, err := ghRun(args...)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(out, target); err != nil {
		return fmt.Errorf("error.ghFailed|%v", err)
	}
	return nil
}

func ghRun(args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), ghTimeout)
	defer cancel()
	out, stderr, err := runGh(ctx, args...)
	if err == nil {
		return out, nil
	}
	return nil, ghError(ctx, err, stderr)
}

// ghError says why gh failed, as a key the interface translates; gh's own
// first line travels with the generic one.
func ghError(ctx context.Context, err error, stderr []byte) error {
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return fmt.Errorf("error.ghMissing")
	case ctx.Err() != nil:
		return fmt.Errorf("error.ghTimeout")
	case bytes.Contains(stderr, []byte("gh auth login")):
		return fmt.Errorf("error.ghNotLoggedIn")
	}
	message := strings.TrimSpace(string(stderr))
	if first, _, found := strings.Cut(message, "\n"); found {
		message = first
	}
	if message == "" {
		message = err.Error()
	}
	return fmt.Errorf("error.ghFailed|%s", message)
}

func checkRepo(repo string) error {
	if !githubRepoName.MatchString(repo) || strings.Contains(repo, "..") {
		return fmt.Errorf("error.githubBadRepo")
	}
	return nil
}

func checkNumber(number int) error {
	if number <= 0 {
		return fmt.Errorf("error.githubBadNumber")
	}
	return nil
}

// ghAuthor, ghLabel, ghCheck: the parts of gh's JSON read here.
type ghAuthor struct {
	Login string `json:"login"`
}

type ghLabel struct {
	Name  string `json:"name"`
	Color string `json:"color"`
}

type ghCheck struct {
	Typename   string `json:"__typename"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	State      string `json:"state"`
}

type ghItem struct {
	Number         int               `json:"number"`
	Title          string            `json:"title"`
	Author         ghAuthor          `json:"author"`
	Labels         []ghLabel         `json:"labels"`
	State          string            `json:"state"`
	IsDraft        bool              `json:"isDraft"`
	Comments       []json.RawMessage `json:"comments"`
	CreatedAt      string            `json:"createdAt"`
	UpdatedAt      string            `json:"updatedAt"`
	URL            string            `json:"url"`
	ReviewDecision string            `json:"reviewDecision"`
	HeadRefName    string            `json:"headRefName"`
	BaseRefName    string            `json:"baseRefName"`
}

func (g ghItem) item() GitHubItem {
	labels := make([]GitHubLabel, 0, len(g.Labels))
	for _, label := range g.Labels {
		labels = append(labels, GitHubLabel(label))
	}
	return GitHubItem{
		Number: g.Number, Title: g.Title, Author: g.Author.Login, Labels: labels, State: g.State,
		IsDraft: g.IsDraft, Comments: len(g.Comments), CreatedAt: g.CreatedAt, UpdatedAt: g.UpdatedAt,
		URL: g.URL, ReviewDecision: g.ReviewDecision, HeadRef: g.HeadRefName, BaseRef: g.BaseRefName,
	}
}

const listLimit = "100"

func listArgs(kind, repo, state, search, fields string) []string {
	args := []string{kind, "list", "-R", repo, "--state", state, "--limit", listLimit, "--json", fields}
	if search = strings.TrimSpace(search); search != "" {
		args = append(args, "--search", search)
	}
	return args
}

// ListPullRequests lists a repository's pull requests: open, closed, merged or all,
// narrowed by a GitHub search if one is given.
func (a *App) ListPullRequests(repo, state, search string) ([]GitHubItem, error) {
	if err := checkRepo(repo); err != nil {
		return nil, err
	}
	switch state {
	case "open", "closed", "merged", "all":
	default:
		return nil, fmt.Errorf("error.githubBadState")
	}
	var found []ghItem
	if err := ghJSON(&found, listArgs("pr", repo, state, search,
		"number,title,author,labels,state,isDraft,comments,createdAt,updatedAt,url,reviewDecision,headRefName,baseRefName")...); err != nil {
		return nil, err
	}
	return items(found), nil
}

// ListIssues lists a repository's issues: open, closed or all.
func (a *App) ListIssues(repo, state, search string) ([]GitHubItem, error) {
	if err := checkRepo(repo); err != nil {
		return nil, err
	}
	switch state {
	case "open", "closed", "all":
	default:
		return nil, fmt.Errorf("error.githubBadState")
	}
	var found []ghItem
	if err := ghJSON(&found, listArgs("issue", repo, state, search,
		"number,title,author,labels,state,comments,createdAt,updatedAt,url")...); err != nil {
		return nil, err
	}
	return items(found), nil
}

func items(found []ghItem) []GitHubItem {
	list := make([]GitHubItem, 0, len(found))
	for _, g := range found {
		list = append(list, g.item())
	}
	return list
}

type ghComment struct {
	Author    ghAuthor `json:"author"`
	Body      string   `json:"body"`
	CreatedAt string   `json:"createdAt"`
}

type ghReview struct {
	Author      ghAuthor `json:"author"`
	Body        string   `json:"body"`
	State       string   `json:"state"`
	SubmittedAt string   `json:"submittedAt"`
}

type ghDetail struct {
	ghItem
	Body              string      `json:"body"`
	CommentList       []ghComment `json:"comments"`
	Reviews           []ghReview  `json:"reviews"`
	ChangedFiles      int         `json:"changedFiles"`
	Additions         int         `json:"additions"`
	Deletions         int         `json:"deletions"`
	MergedAt          string      `json:"mergedAt"`
	StatusCheckRollup []ghCheck   `json:"statusCheckRollup"`
}

func (g ghDetail) detail() *GitHubDetail {
	item := g.ghItem
	item.Comments = make([]json.RawMessage, len(g.CommentList))
	result := &GitHubDetail{
		GitHubItem: item.item(), Body: g.Body, ChangedFiles: g.ChangedFiles, Additions: g.Additions,
		Deletions: g.Deletions, MergedAt: g.MergedAt, Checks: checksSummary(g.StatusCheckRollup),
		Discussion: []GitHubComment{},
	}
	for _, comment := range g.CommentList {
		result.Discussion = append(result.Discussion, GitHubComment{
			Kind: "comment", Author: comment.Author.Login, Body: comment.Body, CreatedAt: comment.CreatedAt})
	}
	for _, review := range g.Reviews {
		// A "commented" review with no text is the wrapper of line comments, and
		// says nothing of its own here.
		// A pending review is the viewer's own, not yet submitted.
		if review.State == "PENDING" || review.State == "COMMENTED" && strings.TrimSpace(review.Body) == "" {
			continue
		}
		result.Discussion = append(result.Discussion, GitHubComment{
			Kind: "review", Author: review.Author.Login, Body: review.Body, CreatedAt: review.SubmittedAt, State: review.State})
	}
	sort.SliceStable(result.Discussion, func(i, j int) bool {
		return result.Discussion[i].CreatedAt < result.Discussion[j].CreatedAt
	})
	return result
}

// checksSummary sums up a pull request's checks: any failed is a failure, any not
// finished is pending, all passed (or skipped) is a success.
func checksSummary(rollup []ghCheck) string {
	if len(rollup) == 0 {
		return ""
	}
	pending := false
	for _, check := range rollup {
		verdict := check.Conclusion
		if check.Typename == "StatusContext" {
			verdict = check.State
		}
		switch verdict {
		case "FAILURE", "ERROR", "CANCELLED", "TIMED_OUT", "ACTION_REQUIRED", "STARTUP_FAILURE":
			return "failure"
		case "SUCCESS", "NEUTRAL", "SKIPPED", "STALE":
		default:
			pending = true
		}
		if check.Typename != "StatusContext" && check.Status != "" && check.Status != "COMPLETED" {
			pending = true
		}
	}
	if pending {
		return "pending"
	}
	return "success"
}

// GetPullRequest reads one pull request with its discussion, files and checks.
func (a *App) GetPullRequest(repo string, number int) (*GitHubDetail, error) {
	if err := checkRepo(repo); err != nil {
		return nil, err
	}
	if err := checkNumber(number); err != nil {
		return nil, err
	}
	var found ghDetail
	if err := ghJSON(&found, "pr", "view", strconv.Itoa(number), "-R", repo, "--json",
		"number,title,body,author,state,isDraft,createdAt,updatedAt,mergedAt,url,labels,comments,reviews,changedFiles,additions,deletions,headRefName,baseRefName,reviewDecision,statusCheckRollup"); err != nil {
		return nil, err
	}
	return found.detail(), nil
}

// GetIssue reads one issue with its comments.
func (a *App) GetIssue(repo string, number int) (*GitHubDetail, error) {
	if err := checkRepo(repo); err != nil {
		return nil, err
	}
	if err := checkNumber(number); err != nil {
		return nil, err
	}
	var found ghDetail
	if err := ghJSON(&found, "issue", "view", strconv.Itoa(number), "-R", repo, "--json",
		"number,title,body,author,state,createdAt,updatedAt,url,labels,comments"); err != nil {
		return nil, err
	}
	return found.detail(), nil
}

type ghFile struct {
	Filename         string `json:"filename"`
	PreviousFilename string `json:"previous_filename"`
	Status           string `json:"status"`
	Additions        int    `json:"additions"`
	Deletions        int    `json:"deletions"`
	Patch            string `json:"patch"`
}

// GetPullRequestFiles reads a pull request's files, each with its patch. Not the
// whole diff: GitHub refuses that past 300 files, and gh pr view lists 100 at most;
// this reads them all, page by page (GitHub stops at 3000).
func (a *App) GetPullRequestFiles(repo string, number int) ([]GitHubFile, error) {
	if err := checkRepo(repo); err != nil {
		return nil, err
	}
	if err := checkNumber(number); err != nil {
		return nil, err
	}
	out, err := ghRun("api", "--paginate", fmt.Sprintf("repos/%s/pulls/%d/files?per_page=100", repo, number))
	if err != nil {
		return nil, err
	}
	files := []GitHubFile{}
	// gh prints one array per page.
	decoder := json.NewDecoder(bytes.NewReader(out))
	for {
		var page []ghFile
		if err := decoder.Decode(&page); err == io.EOF {
			break
		} else if err != nil {
			return nil, fmt.Errorf("error.ghFailed|%v", err)
		}
		for _, f := range page {
			files = append(files, GitHubFile{Path: f.Filename, PreviousPath: f.PreviousFilename, Status: f.Status,
				Additions: f.Additions, Deletions: f.Deletions, Patch: f.Patch})
		}
	}
	return files, nil
}

// GitHubCounts are a repository's open pull requests and issues: all of them, the
// ones that are the viewer's — pull requests they opened, issues assigned to them —
// and the pull requests waiting for their review. Settings choose which are shown.
type GitHubCounts struct {
	PullRequests     int `json:"pullRequests"`
	PullRequestsMine int `json:"pullRequestsMine"`
	Issues           int `json:"issues"`
	IssuesMine       int `json:"issuesMine"`
	ReviewRequests   int `json:"reviewRequests"`
}

// githubCountsQuery asks GitHub's search for the five counts at once. The repository
// goes in through the variables, never into the query's text; @me is the viewer.
const githubCountsQuery = `query($all: String!, $prsMine: String!, $iss: String!, $issMine: String!, $rev: String!) {
  prs: search(query: $all, type: ISSUE) { issueCount }
  prsMine: search(query: $prsMine, type: ISSUE) { issueCount }
  issues: search(query: $iss, type: ISSUE) { issueCount }
  issuesMine: search(query: $issMine, type: ISSUE) { issueCount }
  reviews: search(query: $rev, type: ISSUE) { issueCount }
}`

type keptCounts struct {
	counts GitHubCounts
	// at is when the asking that found them started.
	at time.Time
}

// githubCountsTTL is how long a repository's counts are kept: every tab of it asks on
// every visit, and the numbers do not move by the second.
const githubCountsTTL = 2 * time.Minute

var (
	githubCounts   sync.Map // repo → keptCounts
	githubCountsMu sync.Mutex
	githubNow      = time.Now
)

// GitHubOpenCounts counts a repository's open pull requests and issues, for the
// numbers beside their buttons. A failure is not kept, so gh set up a minute later
// counts at once. Fresh asks GitHub whatever is kept: a list just loaded and the
// number beside it are to agree.
func (a *App) GitHubOpenCounts(repo string, fresh bool) (GitHubCounts, error) {
	if err := checkRepo(repo); err != nil {
		return GitHubCounts{}, err
	}
	asked := githubNow()
	if kept, ok := githubCounts.Load(repo); ok && !fresh {
		if entry := kept.(keptCounts); asked.Sub(entry.at) < githubCountsTTL {
			return entry.counts, nil
		}
	}
	type count struct {
		IssueCount int `json:"issueCount"`
	}
	var found struct {
		Data struct {
			Prs        count `json:"prs"`
			PrsMine    count `json:"prsMine"`
			Issues     count `json:"issues"`
			IssuesMine count `json:"issuesMine"`
			Reviews    count `json:"reviews"`
		} `json:"data"`
	}
	scope := "repo:" + repo
	if err := ghJSON(&found, "api", "graphql", "-f", "query="+githubCountsQuery,
		"-F", "all="+scope+" is:pr is:open",
		"-F", "prsMine="+scope+" is:pr is:open author:@me",
		"-F", "iss="+scope+" is:issue is:open",
		"-F", "issMine="+scope+" is:issue is:open assignee:@me",
		"-F", "rev="+scope+" is:pr is:open review-requested:@me"); err != nil {
		return GitHubCounts{}, err
	}
	d := found.Data
	counts := GitHubCounts{
		PullRequests: d.Prs.IssueCount, PullRequestsMine: d.PrsMine.IssueCount,
		Issues: d.Issues.IssueCount, IssuesMine: d.IssuesMine.IssueCount, ReviewRequests: d.Reviews.IssueCount,
	}
	// An asking that started before the kept one is older news, however late it ends.
	githubCountsMu.Lock()
	if kept, ok := githubCounts.Load(repo); !ok || !kept.(keptCounts).at.After(asked) {
		githubCounts.Store(repo, keptCounts{counts: counts, at: asked})
	}
	githubCountsMu.Unlock()
	return counts, nil
}

// normalGitHubMine keeps a count setting to what there is: "" all open, "mine" the
// viewer's own.
func normalGitHubMine(value string) string {
	if value == "mine" {
		return value
	}
	return ""
}

// GitHubRepoCounting is one repository's own choice of what is counted.
type GitHubRepoCounting = session.GitHubRepoCounting

// normalGitHubRepoCounts keeps what is a repository and a choice: "all" or "mine"; a
// repository left with neither follows the setting for every one and is not kept.
func normalGitHubRepoCounts(in map[string]GitHubRepoCounting) map[string]GitHubRepoCounting {
	out := map[string]GitHubRepoCounting{}
	keep := func(mode string) string {
		if mode == "all" || mode == "mine" {
			return mode
		}
		return ""
	}
	for repo, counting := range in {
		if checkRepo(repo) != nil {
			continue
		}
		// GitHub's names are not case-sensitive: one repository, one choice.
		repo = strings.ToLower(repo)
		counting = GitHubRepoCounting{Issues: keep(counting.Issues), Prs: keep(counting.Prs)}
		if counting != (GitHubRepoCounting{}) {
			out[repo] = counting
		}
	}
	return out
}

// normalGitHubPlacement keeps the setting to the two places there are: "" the view
// bar, the default, and "icons" the buttons on the right.
func normalGitHubPlacement(placement string) string {
	if placement == "icons" {
		return placement
	}
	return ""
}

// GitHubReposOfSession names the GitHub repository of each of a session's tabs, by
// window index; a tab whose repository is not on GitHub is left out. For the counts
// in the session list.
func (a *App) GitHubReposOfSession(sessionID string) map[int]string {
	repos := map[int]string{}
	inst, err := a.storage.GetInstance(sessionID)
	if err != nil {
		return repos
	}
	windows := []int{inst.GetMainWindowIndex()}
	for _, fw := range inst.FollowedWindows {
		windows = append(windows, fw.Index)
	}
	for _, idx := range windows {
		if info := a.GitHubRepoOfTab(sessionID, idx); info.Repo != "" {
			repos[idx] = info.Repo
		}
	}
	return repos
}

// normalGitHubSessionCounts keeps the setting for every session to what there is:
// "" not shown, "tabs", "session".
func normalGitHubSessionCounts(mode string) string {
	if mode == "tabs" || mode == "session" {
		return mode
	}
	return ""
}

// SetSessionGitHubCounts sets where the session list shows a session's open pull
// requests and issues: "" as Settings say for every session, "off" nowhere, "tabs"
// in each tab's status row, "session" summed up in the session's own row.
func (a *App) SetSessionGitHubCounts(sessionID, mode, expectedProjectID string) error {
	switch mode {
	case "", "off", "tabs", "session":
	default:
		return fmt.Errorf("unknown mode %q", mode)
	}
	done, err := a.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	inst, err := a.storage.GetInstance(sessionID)
	if err != nil {
		return err
	}
	inst.GitHubCounts = mode
	return a.storage.UpdateInstance(inst)
}

// GitHubRepoChoice is a GitHub repository a tab's pull request and issue reader can be
// turned to, with the folder it was found in.
type GitHubRepoChoice struct {
	Repo string `json:"repo"`
	Dir  string `json:"dir"`
	// Current marks the one the diff shows, which the counts are of.
	Current bool `json:"current"`
}

// nearRepoLimit caps how many folders under the tab's are looked at.
const nearRepoLimit = 64

// nearRepoScanTimeout bounds the look under the tab's folder: a stale network mount
// there must not keep the reader loading.
const nearRepoScanTimeout = 2 * time.Second

// nearRepoReadDir reads a folder; a variable so a test can see it is not called.
var nearRepoReadDir = os.ReadDir

// GitHubReposOfTab lists the GitHub repositories near a tab, for its reader to be
// turned to: the one its diff shows (first, marked), the tab's own folder's, its
// linked folders', and those of the folders right under the tab's configured folder —
// one level and no deeper, hidden ones left out, on this computer only. Where the
// shell has cd-ed to plays no part, so nothing is searched beyond the tab's folder.
func (a *App) GitHubReposOfTab(sessionID string, windowIdx int) []GitHubRepoChoice {
	return a.nearRepos(sessionID, windowIdx, false)
}

// GitHubHasReposNear says whether there is any, stopping at the first: what the view
// bar needs to know for a tab with no repository of its own.
func (a *App) GitHubHasReposNear(sessionID string, windowIdx int) bool {
	return len(a.nearRepos(sessionID, windowIdx, true)) > 0
}

func (a *App) nearRepos(sessionID string, windowIdx int, first bool) []GitHubRepoChoice {
	choices := []GitHubRepoChoice{}
	inst, err := a.storage.GetInstance(sessionID)
	if err != nil {
		return choices
	}
	// The tab's machine: the session's server for its main window too, which
	// TabPlacement leaves out.
	server := inst.ServerForWindow(windowIdx)
	_, tabDir := inst.TabPlacement(windowIdx)
	if tabDir == "" {
		tabDir = inst.Path
	}
	diffDir := a.GetDiffFolder(sessionID, windowIdx).Path

	seenDir := map[string]bool{}
	seenRepo := map[string]bool{}
	// try reports whether to stop: at the first found, when that is all that is asked.
	try := func(dir string) bool {
		if dir == "" || seenDir[dir] {
			return false
		}
		seenDir[dir] = true
		remote, err := inst.GitRemoteURL(windowIdx, dir, "origin")
		if err != nil {
			return false
		}
		repo, ok := parseGitHubRepo(remote)
		if !ok || seenRepo[repo] {
			return false
		}
		seenRepo[repo] = true
		choices = append(choices, GitHubRepoChoice{Repo: repo, Dir: dir, Current: dir == diffDir})
		return first
	}
	for _, dir := range []string{diffDir, tabDir} {
		if try(dir) {
			return choices
		}
	}
	if server != "" {
		return choices
	}
	for _, dir := range inst.LinkedDirsFor(windowIdx) {
		if try(dir) {
			return choices
		}
	}
	for _, dir := range reposRightUnder(tabDir) {
		if try(dir) {
			return choices
		}
	}
	return choices
}

// reposRightUnder names the folders directly under dir that are git checkouts: one
// level, hidden ones left out, at most nearRepoLimit looked at, and no longer than
// nearRepoScanTimeout — what was found by then is what there is.
func reposRightUnder(dir string) []string {
	done := make(chan []string, 1)
	go func() {
		entries, err := nearRepoReadDir(dir)
		if err != nil {
			done <- nil
			return
		}
		var found []string
		looked := 0
		for _, entry := range entries {
			if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
				continue
			}
			if looked++; looked > nearRepoLimit {
				break
			}
			child := filepath.Join(dir, entry.Name())
			if _, err := os.Stat(filepath.Join(child, ".git")); err == nil {
				found = append(found, child)
			}
		}
		done <- found
	}()
	select {
	case found := <-done:
		return found
	case <-time.After(nearRepoScanTimeout):
		return nil
	}
}
