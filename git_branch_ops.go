package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
)

// Switching and creating branches from the branch badge, and checking out a
// remote branch from the history. Each rewrites the work tree, so each waits
// for the agents working in it (guardWorkTree) and for a merge in progress to
// be finished or aborted.

// GitOpResult is where a branch operation left the repository.
type GitOpResult struct {
	// Branch is the branch checked out afterwards.
	Branch string `json:"branch"`
	// Stashed says local changes were put in a stash first; they stay there.
	Stashed bool `json:"stashed"`
}

// gitOpRules says what an operation must wait for before it runs.
type gitOpRules struct {
	// guarded: it rewrites the work tree, so no agent may be working there.
	guarded bool
	// notDuringMerge: it is refused while a merge is in progress.
	notDuringMerge bool
}

var (
	rewritesTree      = gitOpRules{guarded: true, notDuringMerge: true}
	rewritesMergeTree = gitOpRules{guarded: true}
	leavesTree        = gitOpRules{}
)

// beginGitOp is how every operation here starts: the tab's own repository on
// this computer, checked under the project lock; the one git slot, shared with
// push and pull; then what rules says it must wait for, checked over the whole
// repository the tab's folder is in. finish frees the slot
// and drops the badge's and the branch list's cached answers, so what is shown
// next is read afresh.
func (a *App) beginGitOp(sessionID string, windowIdx int, expectedRoot, expectedProjectID string, rules gitOpRules) (context.Context, string, func(), error) {
	root, err := a.gitSyncRootLocked(sessionID, windowIdx, expectedRoot, expectedProjectID)
	if err != nil {
		return nil, "", nil, err
	}
	ctx, release, err := a.beginGitSync()
	if err != nil {
		return nil, "", nil, err
	}
	finish := func() {
		forgetGitBranch(root)
		forgetGitBranchList(root)
		release()
	}
	if !rules.notDuringMerge && !rules.guarded {
		return ctx, root, finish, nil
	}
	// The tab may work in one folder of the repository; a switch rewrites all
	// of it, so the agents anywhere in it count. A linked work tree's own top
	// is the right one: its files are its own.
	top, err := gitTopLevel(ctx, root)
	if err != nil {
		finish()
		return nil, "", nil, err
	}
	// The merge check first: it is one git call, the guard reads screens.
	if rules.notDuringMerge && mergeInProgress(top) {
		finish()
		return nil, "", nil, errMergeInProgress
	}
	if rules.guarded {
		if err := a.guardWorkTree(ctx, top); err != nil {
			finish()
			return nil, "", nil, err
		}
	}
	return ctx, root, finish, nil
}

// GitSwitchBranch checks out a local branch. With stashFirst, the local
// changes — untracked files too — are stashed first, and left in the stash.
// git refusing to carry local changes over is error.gitSwitchLocalChanges with
// the files, for the interface to offer stashFirst.
func (a *App) GitSwitchBranch(sessionID string, windowIdx int, expectedRoot, expectedProjectID, branch string, stashFirst bool) (GitOpResult, error) {
	ctx, root, finish, err := a.beginGitOp(sessionID, windowIdx, expectedRoot, expectedProjectID, rewritesTree)
	if err != nil {
		return GitOpResult{}, err
	}
	defer finish()

	if !localBranchExists(ctx, root, branch) {
		return GitOpResult{}, fmt.Errorf("error.gitNoSuchBranch|%s", keyDetail(branch))
	}
	stashMessage := "asmgr: before switching to " + branch
	stashed := ""
	if stashFirst {
		if stashed, err = gitStashPush(ctx, root, stashMessage); err != nil {
			return GitOpResult{}, err
		}
	}
	// --no-guess: a name that is only a remote branch must not quietly become
	// a new local one; that is what "Check out" in the history is for.
	output, err := runGitOp(ctx, root, "switch", "--no-guess", "--end-of-options", branch)
	if err != nil {
		if stashed != "" {
			return GitOpResult{}, putStashBack(ctx, root, stashed, stashMessage, err)
		}
		if files, ok := switchLocalChanges(output); ok {
			return GitOpResult{}, fmt.Errorf("error.gitSwitchLocalChanges|%s", keyDetail(strings.Join(files, ", ")))
		}
		return GitOpResult{}, err
	}
	return GitOpResult{Branch: localBranchName(ctx, root, "HEAD"), Stashed: stashed != ""}, nil
}

// putStashBack undoes the stash a switch was asked to make, now that the
// switch failed: the user wanted to switch, not to have their work put away.
// It returns the switch's error — or, when the changes could not be put back,
// error.gitSwitchStashKept naming the stash they are in.
func putStashBack(ctx context.Context, root, hash, message string, switchErr error) error {
	err := popStashBack(ctx, root, hash)
	if err == nil {
		return switchErr
	}
	log.Printf("[git] switch: could not put the stash back: %v", err)
	_, why, _ := strings.Cut(switchErr.Error(), "|")
	if why == "" {
		why = switchErr.Error()
	}
	return fmt.Errorf("error.gitSwitchStashKept|%s|%s", keyDetail(message), keyDetail(why))
}

// popStashBack pops the newest stash, if it is still the one made, hash. A
// variable so a test can make it fail.
var popStashBack = func(_ context.Context, root, hash string) error {
	// Its own time: the operation's may be what ran out.
	ctx, cancel := context.WithTimeout(context.Background(), gitOpTimeout)
	defer cancel()
	if stashTop(ctx, root) != hash {
		return errors.New("the stash made for the switch is no longer the newest")
	}
	_, err := runGitOp(ctx, root, "stash", "pop", "--index", "--end-of-options", "stash@{0}")
	return err
}

// GitCreateBranch creates a branch at the current commit and switches to it.
func (a *App) GitCreateBranch(sessionID string, windowIdx int, expectedRoot, expectedProjectID, name string) (GitOpResult, error) {
	ctx, root, finish, err := a.beginGitOp(sessionID, windowIdx, expectedRoot, expectedProjectID, rewritesTree)
	if err != nil {
		return GitOpResult{}, err
	}
	defer finish()

	if !validBranchName(ctx, root, name) {
		return GitOpResult{}, fmt.Errorf("error.gitBadBranchName|%s", keyDetail(name))
	}
	if localBranchExists(ctx, root, name) {
		return GitOpResult{}, fmt.Errorf("error.gitBranchExists|%s", keyDetail(name))
	}
	if _, err := runGitOp(ctx, root, "switch", "--create", name); err != nil {
		return GitOpResult{}, err
	}
	return GitOpResult{Branch: localBranchName(ctx, root, "HEAD")}, nil
}

// GitCheckoutRemoteBranch makes a local branch of a remote one ("origin/x"
// becomes "x", tracking it) and switches to it. A local branch of that name
// already there is refused, not reused: it may be somewhere else entirely.
func (a *App) GitCheckoutRemoteBranch(sessionID string, windowIdx int, expectedRoot, expectedProjectID, remoteBranch string) (GitOpResult, error) {
	ctx, root, finish, err := a.beginGitOp(sessionID, windowIdx, expectedRoot, expectedProjectID, rewritesTree)
	if err != nil {
		return GitOpResult{}, err
	}
	defer finish()

	remotes := gitRemoteNames(ctx, root)
	remote, name := splitRemoteBranch(remoteBranch, remotes)
	if !containsString(remotes, remote) || name == "" || name == "HEAD" ||
		!refExists(ctx, root, "refs/remotes/"+remoteBranch) {
		return GitOpResult{}, fmt.Errorf("error.gitNoSuchBranch|%s", keyDetail(remoteBranch))
	}
	if !validBranchName(ctx, root, name) {
		return GitOpResult{}, fmt.Errorf("error.gitBadBranchName|%s", keyDetail(name))
	}
	if localBranchExists(ctx, root, name) {
		return GitOpResult{}, fmt.Errorf("error.gitBranchExists|%s", keyDetail(name))
	}
	// The full ref, so a local branch that happens to be called "origin/x"
	// cannot be taken for the remote one.
	if _, err := runGitOp(ctx, root, "switch", "--track", "--create", name,
		"--end-of-options", "refs/remotes/"+remote+"/"+name); err != nil {
		return GitOpResult{}, err
	}
	return GitOpResult{Branch: localBranchName(ctx, root, "HEAD")}, nil
}

// validBranchName is git's own rule for a new branch name. A leading "-"
// would pass it in some versions and read as an option elsewhere; "HEAD" is
// accepted by git and is a trap.
func validBranchName(ctx context.Context, root, name string) bool {
	if name == "" || strings.HasPrefix(name, "-") || name == "HEAD" {
		return false
	}
	_, err := runGitStdout(ctx, root, "check-ref-format", "--branch", name)
	return err == nil
}

func localBranchExists(ctx context.Context, root, name string) bool {
	return name != "" && !strings.HasPrefix(name, "-") && refExists(ctx, root, "refs/heads/"+name)
}

// refExists reports whether a full ref name exists.
func refExists(ctx context.Context, root, ref string) bool {
	_, err := runGitStdout(ctx, root, "show-ref", "--verify", "--quiet", ref)
	return err == nil
}

// switchLocalChanges reads git's refusal to switch over local changes, or
// over untracked files the other branch has, and returns the files it names.
func switchLocalChanges(output string) ([]string, bool) {
	if !strings.Contains(output, "would be overwritten by checkout") {
		return nil, false
	}
	files := []string{}
	listing := false
	for _, line := range strings.Split(strings.ReplaceAll(output, "\r\n", "\n"), "\n") {
		switch {
		case strings.Contains(line, "would be overwritten by checkout"):
			listing = true
		case listing && strings.HasPrefix(line, "\t"):
			files = append(files, strings.TrimSpace(line))
		default:
			listing = false
		}
	}
	return files, true
}
