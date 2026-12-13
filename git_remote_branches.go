package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// The remote's branches, for the commit history.
//
// A call of its own rather than more rows in ListGitBranches: that list feeds
// the branch badge's dropdown, is cached and has a two-second budget, and a
// repository with a busy remote can carry hundreds of remote-tracking refs the
// dropdown has no use for. The history asks for these only when it opens.

const (
	// Enough to find a branch by eye, few enough that the list stays a list;
	// the newest come first, so the cut falls on the stale ones.
	gitRemoteBranchLimit = 200
)

// gitFetchTimeout bounds the fetch of one remote, so a remote that does not
// answer costs a minute and not the dialog. A variable so a test could
// shorten it.
var gitFetchTimeout = 60 * time.Second

// GitRemoteBranch is one remote-tracking branch.
type GitRemoteBranch struct {
	Remote string `json:"remote"`
	// Name is the remote-tracking name, "origin/feature": what git log takes
	// and what the history is asked for, so the row needs no translating back.
	Name string `json:"name"`
	Hash string `json:"hash"`
	// Committed is RFC 3339, formatted where it is shown.
	Committed string `json:"committed"`
}

// GitRemoteBranchList is the remote half of the history's branch list.
type GitRemoteBranchList struct {
	Repository bool              `json:"repository"`
	Branches   []GitRemoteBranch `json:"branches"`
	// FetchedAt is when this repository last fetched (RFC 3339), "" when it
	// never has: the list is only as new as that, and the user is told so.
	FetchedAt string `json:"fetchedAt"`
	Truncated bool   `json:"truncated"`
}

// GitFetchResult is the outcome of fetching one remote. Error is empty when
// the fetch went through, else git's own explanation, credentials removed.
type GitFetchResult struct {
	Remote string `json:"remote"`
	Error  string `json:"error"`
}

// ListGitRemoteBranches lists the remote-tracking branches of the tab's
// repository. Not cached: it is read when the history opens and after a
// fetch, and a stale answer straight after a fetch would hide what it brought.
//
// A tab on a server answers an empty list: its repository is the checkout
// there, and a folder of the same path on this computer is another one.
func (a *App) ListGitRemoteBranches(sessionID string, windowIdx int, expectedRoot string) (GitRemoteBranchList, error) {
	root, err := a.gitRootSnapshot(sessionID, windowIdx, expectedRoot)
	if err != nil {
		return GitRemoteBranchList{}, err
	}
	if a.tabOnServer(sessionID, windowIdx) {
		return GitRemoteBranchList{Branches: []GitRemoteBranch{}}, nil
	}
	ctx, cancel := context.WithTimeout(a.gitSyncParent(), gitHistoryTimeout)
	defer cancel()
	return readGitRemoteBranches(ctx, root, gitRemoteBranchLimit)
}

// readGitRemoteBranches reads refs/remotes/ newest first.
//
// A remote-tracking branch that a local one tracks is listed too: origin/main
// is where the commits a fetch brought in — the local row's "behind" — can be
// read before they are pulled. Only <remote>/HEAD is left out, which is a
// pointer to one of the others and would list that branch twice.
func readGitRemoteBranches(ctx context.Context, path string, limit int) (GitRemoteBranchList, error) {
	list := GitRemoteBranchList{Branches: []GitRemoteBranch{}}

	inside, err := runDashboardGit(ctx, path, "rev-parse", "--is-inside-work-tree")
	if err != nil || strings.TrimSpace(inside) != "true" {
		return list, nil
	}
	list.Repository = true
	list.FetchedAt = gitLastFetched(ctx, path)

	remotes := gitRemoteNames(ctx, path)
	// One more than the limit says whether there are more; and each remote
	// may have a HEAD that is dropped, which must not eat into that one.
	count := limit + 1 + len(remotes)
	output, err := runDashboardGit(ctx, path,
		"for-each-ref",
		"--sort=-committerdate",
		"--count="+strconv.Itoa(count),
		"--format=%(refname)%00%(objectname:short)%00%(committerdate:iso-strict)%00%(symref)",
		"refs/remotes/",
	)
	if ctx.Err() != nil {
		return list, fmt.Errorf("reading the remote branches took too long")
	}
	if err != nil {
		return list, fmt.Errorf("could not read the remote branches: %w", err)
	}

	for _, line := range strings.Split(strings.TrimRight(output, "\n"), "\n") {
		fields := strings.SplitN(line, "\x00", 4)
		if len(fields) != 4 {
			continue
		}
		name := strings.TrimPrefix(fields[0], "refs/remotes/")
		remote, branch := splitRemoteBranch(name, remotes)
		if name == "" || branch == "" || branch == "HEAD" || fields[3] != "" {
			continue
		}
		if len(list.Branches) >= limit {
			list.Truncated = true
			break
		}
		list.Branches = append(list.Branches, GitRemoteBranch{
			Remote:    remote,
			Name:      name,
			Hash:      fields[1],
			Committed: fields[2],
		})
	}
	return list, nil
}

// splitRemoteBranch tells the remote from the branch in "team/main/feature".
// Both may contain slashes, so the configured remote names decide, the
// longest that fits winning; a ref left from a remote removed since falls
// back to its first segment.
func splitRemoteBranch(name string, remotes []string) (remote, branch string) {
	for _, candidate := range remotes {
		if strings.HasPrefix(name, candidate+"/") && len(candidate) > len(remote) {
			remote = candidate
		}
	}
	if remote == "" {
		remote, branch, _ = strings.Cut(name, "/")
		return remote, branch
	}
	return remote, strings.TrimPrefix(name, remote+"/")
}

// gitLastFetched is the modification time of FETCH_HEAD, which every fetch
// rewrites — the one record git keeps of when it last spoke to a remote.
// Asked of git rather than assumed at .git/FETCH_HEAD: in a linked work tree
// or with a separate git directory it lives elsewhere.
func gitLastFetched(ctx context.Context, path string) string {
	output, err := runGitStdout(ctx, path, "rev-parse", "--git-path", "FETCH_HEAD")
	if err != nil {
		return ""
	}
	fetchHead := strings.TrimSpace(output)
	if fetchHead == "" {
		return ""
	}
	if !filepath.IsAbs(fetchHead) {
		fetchHead = filepath.Join(path, fetchHead)
	}
	info, err := os.Stat(fetchHead)
	if err != nil {
		return ""
	}
	return info.ModTime().UTC().Format(time.RFC3339)
}

// FetchGitRemotes fetches every remote of the tab's repository, pruning the
// branches deleted there. Only on request: it is network, and the user is the
// one who knows whether now is a good time for it.
//
// One remote at a time, each under its own limit, so an unreachable one costs
// its own minute and its own error and the others are fetched all the same —
// `git fetch --all` would stop at the first failure's exit code with the
// others' outcome unknown. The prompts are off (networkGitCommand): with no
// terminal to answer on, a fetch that wants a password fails at once.
func (a *App) FetchGitRemotes(sessionID string, windowIdx int, expectedRoot string) ([]GitFetchResult, error) {
	root, err := a.gitRootSnapshot(sessionID, windowIdx, expectedRoot)
	if err != nil {
		return nil, err
	}
	if a.tabOnServer(sessionID, windowIdx) {
		return nil, errors.New("error.gitSyncRemoteTab")
	}
	results, err := fetchGitRemotesAtPath(a.gitSyncParent(), root)
	// The badge's behind count and the branch dropdown read the
	// remote-tracking refs the fetch just moved.
	forgetGitBranch(root)
	forgetGitBranchList(root)
	return results, err
}

func fetchGitRemotesAtPath(parent context.Context, path string) ([]GitFetchResult, error) {
	listCtx, cancel := context.WithTimeout(parent, gitHistoryTimeout)
	output, err := runDashboardGit(listCtx, path, "remote")
	cancel()
	if err != nil {
		return nil, fmt.Errorf("could not list the remotes: %w", err)
	}

	results := []GitFetchResult{}
	for _, remote := range strings.Fields(output) {
		results = append(results, GitFetchResult{Remote: remote, Error: fetchGitRemote(parent, path, remote)})
		if parent.Err() != nil {
			// The app is quitting: the rest would fail the same way.
			break
		}
	}
	return results, nil
}

// fetchGitRemote fetches one remote and answers "" or what went wrong.
func fetchGitRemote(parent context.Context, path, remote string) string {
	ctx, cancel := context.WithTimeout(parent, gitFetchTimeout)
	defer cancel()
	output, err := runNetworkGit(ctx, path, "fetch", "--prune", "--end-of-options", remote)
	if err == nil {
		return ""
	}
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return fmt.Sprintf("no answer within %d seconds", int(gitFetchTimeout/time.Second))
	case ctx.Err() != nil:
		return "cancelled"
	}
	if message := gitSyncMessage(output); message != "" {
		return message
	}
	return err.Error()
}

// forgetGitBranchList drops the dropdown's cached list for a path.
func forgetGitBranchList(path string) {
	gitBranchListMu.Lock()
	delete(gitBranchListCache, normalizedDashboardPath(path))
	gitBranchListMu.Unlock()
}
