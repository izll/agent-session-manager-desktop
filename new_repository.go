package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/izll/agent-session-manager-desktop/session"
)

// Starting a project from nothing, with the session that will work on it.
//
// What would otherwise take a terminal before the first session — mkdir, git
// init, a first commit, gh repo create — done from the New Session dialog, in
// that order, and each only when ticked. The steps run one after another and a
// failed one never undoes an earlier one: the folder and the repository stay,
// the session is made anyway, and the dialog says what did not happen and how
// to finish it. Nothing is published unless asked, and private is the default.
//
// Local only. A session on a server would need all of this done there.

// repositorySetupTimeout bounds each step that may wait on something outside
// the app: a commit's signing and hooks, gh talking to GitHub and pushing.
// None of them can ask anything — there is no terminal — so one that has not
// finished in a minute is stuck rather than slow.
const repositorySetupTimeout = 60 * time.Second

// NewFolderPlan is the folder a name would make, or why it cannot be made.
type NewFolderPlan struct {
	Path  string `json:"path"`
	Error string `json:"error"`
}

// RepositorySetup is what the New Session dialog asks for. Path is the
// existing folder when NewFolder is off; Base and Name make the new one when
// it is on.
type RepositorySetup struct {
	NewFolder  bool   `json:"newFolder"`
	Base       string `json:"base"`
	Name       string `json:"name"`
	Path       string `json:"path"`
	Init       bool   `json:"init"`
	Publish    bool   `json:"publish"`
	Owner      string `json:"owner"`
	RepoName   string `json:"repoName"`
	Visibility string `json:"visibility"`
}

// RepositoryStep is one step that was tried: folder, init, commit, publish or
// push. A step that was not asked for, or not reached, is not listed.
type RepositoryStep struct {
	Step  string `json:"step"`
	Done  bool   `json:"done"`
	Error string `json:"error"`
}

// RepositorySetupResult is the folder the session goes into, and how each
// step went. RemoteURL is the GitHub repository, once one was made.
type RepositorySetupResult struct {
	Path      string           `json:"path"`
	Steps     []RepositoryStep `json:"steps"`
	RemoteURL string           `json:"remoteUrl"`
}

// GitHubPublishTargets is where a repository can be published: the user's
// own account first, then their organisations. Reason says why not, when
// gh is missing or not logged in.
type GitHubPublishTargets struct {
	Available bool     `json:"available"`
	Reason    string   `json:"reason"`
	Owners    []string `json:"owners"`
}

// PlanNewFolder says where a new folder of this name would go, without making
// it, so the dialog can show the path — or the reason — while it is typed.
func (a *App) PlanNewFolder(base, name string) NewFolderPlan {
	path, err := planNewFolder(base, name)
	if err != nil {
		return NewFolderPlan{Error: err.Error()}
	}
	return NewFolderPlan{Path: path}
}

// SetUpRepository makes the folder, the repository, the first commit and the
// GitHub repository that were asked for, in that order. The error is only for
// the case with nothing to make a session in — the folder could not be made
// or does not exist; everything later is a step with its own error.
func (a *App) SetUpRepository(setup RepositorySetup) (RepositorySetupResult, error) {
	result := RepositorySetupResult{Steps: []RepositoryStep{}}
	var path string
	if setup.NewFolder {
		made, err := makeNewFolder(setup.Base, setup.Name)
		if err != nil {
			return result, err
		}
		path = made
		result.Steps = append(result.Steps, RepositoryStep{Step: "folder", Done: true})
	} else {
		path = expandHomeDir(strings.TrimSpace(setup.Path))
		if info, err := os.Stat(path); err != nil || !info.IsDir() || !filepath.IsAbs(path) {
			return result, fmt.Errorf("error.repositoryFolderMissing|%s", setup.Path)
		}
	}
	result.Path = path
	defer forgetGitBranch(path)

	// A folder already inside a repository is not made one of its own: the
	// dialog does not offer it there, and a repository nested in another by
	// accident is worse than none. A new folder is the user's new project,
	// wherever they put it.
	//
	// Only a repository made here may be published from here. One that was
	// already there has the user's own history, which they publish from the
	// branch menu if they want it on GitHub.
	ownRepository := false
	committed := false
	if setup.Init && (setup.NewFolder || !insideWorkTree(path)) {
		title := ""
		if setup.NewFolder {
			title = strings.TrimSpace(setup.Name)
		}
		madeCommit, commitErr, err := initRepository(path, title)
		committed = madeCommit
		if err != nil {
			result.Steps = append(result.Steps, RepositoryStep{Step: "init", Error: err.Error()})
			return result, nil
		}
		ownRepository = true
		result.Steps = append(result.Steps, RepositoryStep{Step: "init", Done: true})
		if title != "" {
			result.Steps = append(result.Steps, stepOutcome("commit", committed, commitErr))
		}
	}

	if setup.Publish {
		if !ownRepository {
			result.Steps = append(result.Steps, RepositoryStep{Step: "publish", Error: "error.repoNotRepository"})
			return result, nil
		}
		// Only the first commit made here is pushed; an existing folder's
		// files are the user's to commit.
		push := setup.NewFolder && committed
		remoteURL, pushErr, err := publishRepository(path, setup.Owner, setup.RepoName, setup.Visibility, push)
		if err != nil {
			result.Steps = append(result.Steps, RepositoryStep{Step: "publish", Error: err.Error()})
			return result, nil
		}
		result.RemoteURL = remoteURL
		result.Steps = append(result.Steps, RepositoryStep{Step: "publish", Done: true})
		if push {
			result.Steps = append(result.Steps, stepOutcome("push", pushErr == nil, pushErr))
		}
	}
	return result, nil
}

// GitHubPublishTargets lists the accounts a repository can be published to,
// as gh is logged in on this computer.
func (a *App) GitHubPublishTargets() GitHubPublishTargets {
	login, err := ghRun("api", "user", "--jq", ".login")
	if err != nil {
		return GitHubPublishTargets{Reason: err.Error(), Owners: []string{}}
	}
	user := strings.TrimSpace(string(login))
	if !githubOwnerOrName.MatchString(user) {
		return GitHubPublishTargets{Reason: "error.ghNotLoggedIn", Owners: []string{}}
	}
	owners := []string{user}
	// Organisations are a bonus: a token without read:org cannot list them,
	// and the user's own account is still somewhere to publish.
	if orgs, err := ghRun("api", "user/orgs", "--jq", ".[].login"); err == nil {
		for _, org := range strings.Fields(string(orgs)) {
			if githubOwnerOrName.MatchString(org) && org != user {
				owners = append(owners, org)
			}
		}
	}
	return GitHubPublishTargets{Available: true, Owners: owners}
}

// PublishSessionRepository publishes a tab's repository that has no remote
// yet — the retry after a publish that failed when the session was made, and
// the way for repositories made before. The current branch is pushed when it
// has commits.
func (a *App) PublishSessionRepository(sessionID string, windowIdx int, expectedRoot, owner, name, visibility, expectedProjectID string) (RepositorySetupResult, error) {
	// The push/pull check: the root the badge showed, on this computer, in
	// the project this window owns — and the lock released before gh runs.
	root, err := a.gitSyncRootLocked(sessionID, windowIdx, expectedRoot, expectedProjectID)
	if err != nil {
		return RepositorySetupResult{}, err
	}
	top := repositoryTopLevel(root)
	if top == "" {
		return RepositorySetupResult{}, errors.New("error.repoNotRepository")
	}
	defer forgetGitBranch(root)
	push := hasHead(top)
	remoteURL, pushErr, err := publishRepository(top, owner, name, visibility, push)
	if err != nil {
		return RepositorySetupResult{}, err
	}
	result := RepositorySetupResult{
		Path:      top,
		RemoteURL: remoteURL,
		Steps:     []RepositoryStep{{Step: "publish", Done: true}},
	}
	if push {
		result.Steps = append(result.Steps, stepOutcome("push", pushErr == nil, pushErr))
	}
	return result, nil
}

func stepOutcome(name string, done bool, err error) RepositoryStep {
	step := RepositoryStep{Step: name, Done: done}
	if err != nil {
		step.Done = false
		step.Error = err.Error()
	}
	return step
}

// ---------------------------------------------------------------------------
// Folder

// planNewFolder checks a new folder's name and base, and answers its path.
// The name is one folder, not a path: a separator or a dot name would put it
// somewhere other than the base the dialog shows. The characters Windows
// refuses are refused everywhere, so a project can move between machines.
func planNewFolder(base, name string) (string, error) {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return "", errors.New("error.newFolderNameEmpty")
	case name == "." || name == "..",
		strings.ContainsAny(name, `/\:*?"<>|`),
		strings.IndexFunc(name, unicode.IsControl) >= 0:
		return "", errors.New("error.newFolderNameInvalid")
	}
	base = expandHomeDir(strings.TrimSpace(base))
	if info, err := os.Stat(base); base == "" || !filepath.IsAbs(base) || err != nil || !info.IsDir() {
		return "", fmt.Errorf("error.newFolderBaseMissing|%s", base)
	}
	path := filepath.Join(base, name)
	if _, err := os.Lstat(path); err == nil {
		return "", fmt.Errorf("error.newFolderExists|%s", path)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("error.newFolderFailed|%v", err)
	}
	return path, nil
}

// makeNewFolder makes the planned folder. Mkdir rather than MkdirAll: the
// base must already be there, and a folder that appeared since the plan is
// refused rather than taken over.
func makeNewFolder(base, name string) (string, error) {
	path, err := planNewFolder(base, name)
	if err != nil {
		return "", err
	}
	if err := os.Mkdir(path, 0o755); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return "", fmt.Errorf("error.newFolderExists|%s", path)
		}
		return "", fmt.Errorf("error.newFolderFailed|%v", err)
	}
	return path, nil
}

// expandHomeDir reads a leading ~ as the home folder, as a typed path means.
func expandHomeDir(path string) string {
	if path != "~" && !strings.HasPrefix(path, "~/") && !strings.HasPrefix(path, `~\`) {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	return filepath.Join(home, path[1:])
}

// ---------------------------------------------------------------------------
// Repository and first commit

// initRepository makes path a repository on the user's default branch and,
// with a title, commits a README as its first commit. A commit that cannot be
// made — no name and email, a signature that fails, a hook that refuses —
// leaves the repository as it is and comes back as commitErr; err is only for
// the repository itself.
//
// The commit is the user's own: their identity, their signing, their hooks,
// with nothing overridden. Never retried without the signature — an unsigned
// commit in a repository of someone who signs is not theirs to get by surprise.
func initRepository(path, readmeTitle string) (committed bool, commitErr, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), repositorySetupTimeout)
	defer cancel()

	if out, err := runRepositoryGit(ctx, path, "init", "--initial-branch="+defaultBranchName(ctx, path)); err != nil {
		return false, nil, fmt.Errorf("error.gitInitFailed|%s", gitFailureLine(out, err))
	}
	if readmeTitle == "" {
		return false, nil, nil
	}

	readme, err := os.OpenFile(filepath.Join(path, "README.md"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return false, fmt.Errorf("error.gitCommitFailed|%v", err), nil
	}
	_, writeErr := readme.WriteString("# " + readmeTitle + "\n")
	if closeErr := readme.Close(); writeErr == nil {
		writeErr = closeErr
	}
	if writeErr != nil {
		return false, fmt.Errorf("error.gitCommitFailed|%v", writeErr), nil
	}
	if out, err := runRepositoryGit(ctx, path, "add", "--", "README.md"); err != nil {
		return false, fmt.Errorf("error.gitCommitFailed|%s", gitFailureLine(out, err)), nil
	}
	// Asked before the commit rather than read from its failure: git's words
	// for it differ by version and language, its answer here does not.
	for _, ident := range []string{"GIT_AUTHOR_IDENT", "GIT_COMMITTER_IDENT"} {
		if _, err := runRepositoryGit(ctx, path, "var", ident); err != nil {
			return false, errors.New("error.gitIdentityMissing"), nil
		}
	}
	out, err := runRepositoryGit(ctx, path, "commit", "-m", "Initial commit")
	switch {
	case err == nil:
		return true, nil, nil
	case ctx.Err() != nil:
		return false, errors.New("error.gitCommitTimedOut"), nil
	}
	return false, fmt.Errorf("error.gitCommitFailed|%s", gitFailureLine(out, err)), nil
}

// defaultBranchName is init.defaultBranch, else main — git's own default
// still differs between versions, and "master" is not what a new project
// is given anywhere else today.
func defaultBranchName(ctx context.Context, path string) string {
	out, err := runGitStdout(ctx, path, "config", "--get", "init.defaultBranch")
	branch := strings.TrimSpace(out)
	if err != nil || branch == "" || validateGitRefArgument(branch) != nil || strings.ContainsAny(branch, " ~^:?*[\\") {
		return "main"
	}
	return branch
}

// runRepositoryGit runs a local git step that may still run the user's own
// programs — hooks, a signing tool — so it gets no terminal to ask on, and
// the timeout takes them down with git.
func runRepositoryGit(ctx context.Context, path string, args ...string) (string, error) {
	cmd := session.GitCommandContext(ctx, append([]string{"-C", path}, args...)...)
	cmd.Stdin = nil
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	detachFromTerminal(cmd)
	cmd.WaitDelay = 5 * time.Second
	var output boundedProjectGitOutput
	cmd.Stdout = &output
	cmd.Stderr = &output
	err := cmd.Run()
	return string(output.data), err
}

// gitFailureLine is the line of git's output that says what went wrong: the
// first error or fatal one, else the last one, else the exit status.
func gitFailureLine(output string, err error) string {
	var last string
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		lower := strings.ToLower(line)
		if strings.HasPrefix(lower, "error:") || strings.HasPrefix(lower, "fatal:") || strings.Contains(lower, "denied") {
			return remoteUserinfo.ReplaceAllString(line, "://")
		}
		last = line
	}
	if last == "" && err != nil {
		return err.Error()
	}
	return remoteUserinfo.ReplaceAllString(last, "://")
}

func hasHead(path string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), gitHistoryTimeout)
	defer cancel()
	_, err := runGitStdout(ctx, path, "rev-parse", "--verify", "-q", "HEAD")
	return err == nil
}

func insideWorkTree(path string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), gitHistoryTimeout)
	defer cancel()
	out, err := runGitStdout(ctx, path, "rev-parse", "--is-inside-work-tree")
	return err == nil && strings.TrimSpace(out) == "true"
}

// repositoryTopLevel is the root of the work tree path is in, or "".
func repositoryTopLevel(path string) string {
	ctx, cancel := context.WithTimeout(context.Background(), gitHistoryTimeout)
	defer cancel()
	out, err := runGitStdout(ctx, path, "rev-parse", "--show-toplevel")
	if err != nil {
		return ""
	}
	return filepath.FromSlash(strings.TrimSpace(out))
}

// isRepositoryRoot says path is a repository's root, not a folder inside one:
// publishing a folder inside another repository would publish that one.
func isRepositoryRoot(path string) bool {
	top := repositoryTopLevel(path)
	if top == "" {
		return false
	}
	_, same := sameRoot(top, path)
	return same
}

// ---------------------------------------------------------------------------
// GitHub

// githubOwnerOrName is what GitHub takes for an account or a repository name,
// and what can never be read as an option or a path.
var githubOwnerOrName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)

// publishRepository makes owner/name on GitHub from the repository at path,
// sets it as origin, and pushes the current branch when push is set and there
// is a commit to push.
//
// gh does the two as one command, so a push that fails after the repository
// was made — no network, no SSH key — fails the command too. The remote tells
// them apart: gh sets it only once the repository exists. Then the repository
// and the remote are kept, and pushErr says the push is what is left to do.
func publishRepository(path, owner, name, visibility string, push bool) (remoteURL string, pushErr, err error) {
	if !githubOwnerOrName.MatchString(owner) || !githubOwnerOrName.MatchString(name) {
		return "", nil, errors.New("error.repoBadTarget")
	}
	var visibilityFlag string
	switch visibility {
	case "private":
		visibilityFlag = "--private"
	case "public":
		visibilityFlag = "--public"
	default:
		return "", nil, errors.New("error.repoBadTarget")
	}

	ctx, cancel := context.WithTimeout(context.Background(), repositorySetupTimeout)
	defer cancel()
	if len(gitRemoteNames(ctx, path)) > 0 {
		return "", nil, errors.New("error.repoHasRemote")
	}
	args := []string{"repo", "create", owner + "/" + name, visibilityFlag, "--source", path, "--remote", "origin"}
	if push && hasHead(path) {
		args = append(args, "--push")
	}
	env := append(networkGitEnv(os.Environ(), gitConfiguredSSHCommand(ctx, path)), "GH_PROMPT_DISABLED=1")
	out, stderr, runErr := runGh(withGhEnv(ctx, env), args...)

	remoteURL = strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0])
	if !strings.HasPrefix(remoteURL, "https://") {
		remoteURL = ""
	}
	if runErr == nil {
		if remoteURL == "" {
			remoteURL = originURL(path)
		}
		return remoteURL, nil, nil
	}
	if origin := originURL(path); origin != "" {
		if remoteURL == "" {
			remoteURL = origin
		}
		if ctx.Err() != nil {
			return remoteURL, errors.New("error.ghTimeout"), nil
		}
		return remoteURL, fmt.Errorf("error.repoPushFailed|%s", gitFailureLine(string(stderr), runErr)), nil
	}
	return "", nil, ghError(ctx, runErr, stderr)
}

// originURL is the origin remote's URL, without any credentials in it.
func originURL(path string) string {
	ctx, cancel := context.WithTimeout(context.Background(), gitHistoryTimeout)
	defer cancel()
	out, err := runGitStdout(ctx, path, "remote", "get-url", "origin")
	if err != nil {
		return ""
	}
	return remoteForDisplay(strings.TrimSpace(out))
}

// safeRepoName makes a folder's name into one GitHub takes: accents dropped
// ("új projekt" → "uj-projekt"), and every run of anything else a dash. The
// dialog's default; the user can still change it.
func safeRepoName(name string) string {
	var folded strings.Builder
	for _, r := range norm.NFD.String(name) {
		if !unicode.Is(unicode.Mn, r) {
			folded.WriteRune(r)
		}
	}
	safe := unsafeRepoNameRun.ReplaceAllString(folded.String(), "-")
	return strings.Trim(safe, "-.")
}

var unsafeRepoNameRun = regexp.MustCompile(`[^A-Za-z0-9._-]+`)
