package main

import (
	"context"
	"fmt"
	"strings"
)

// Merging another branch into the current one, from the commit history.
//
// Conflicts are not resolved here: the merge is left in progress, the files
// are listed, and the user aborts it or leaves it for the agent or for
// themselves. While it is in progress nothing else here moves the work tree.

// GitMergeResult is how a merge ended.
type GitMergeResult struct {
	// Merged: the branch is in, by a merge commit or a fast-forward.
	Merged      bool `json:"merged"`
	FastForward bool `json:"fastForward"`
	// Conflicts are the files left conflicted; the merge is then in progress.
	Conflicts []string `json:"conflicts"`
}

// GitMerge merges a local branch ("feature") or a remote-tracking one
// ("origin/feature") into the current branch, without asking for a message.
// expectedBranch is the branch the history showed as current, the one the
// user chose to merge into; another one checked out since is refused.
func (a *App) GitMerge(sessionID string, windowIdx int, expectedRoot, expectedProjectID, branch, expectedBranch string) (GitMergeResult, error) {
	ctx, root, finish, err := a.beginGitOp(sessionID, windowIdx, expectedRoot, expectedProjectID, rewritesTree)
	if err != nil {
		return GitMergeResult{}, err
	}
	defer finish()

	if current := localBranchName(ctx, root, "HEAD"); current == "" || current != expectedBranch {
		return GitMergeResult{}, fmt.Errorf("error.gitMergeBranchChanged|%s", keyDetail(expectedBranch))
	}

	ref := mergeableRef(ctx, root, branch)
	if ref == "" {
		return GitMergeResult{}, fmt.Errorf("error.gitNoSuchBranch|%s", keyDetail(branch))
	}
	output, err := runGitOp(ctx, root, "merge", "--no-edit", "--end-of-options", ref)
	if err != nil {
		if mergeInProgress(root) {
			conflicts, listErr := mergeConflictsOf(ctx, root)
			if listErr != nil {
				return GitMergeResult{}, listErr
			}
			return GitMergeResult{Conflicts: conflicts}, nil
		}
		return GitMergeResult{}, err
	}
	return GitMergeResult{
		Merged:      true,
		FastForward: strings.Contains(output, "Fast-forward"),
		Conflicts:   []string{},
	}, nil
}

// GitMergeAbort aborts the merge in progress, putting the work tree back as it
// was before it. That rewrites files, so it waits for working agents too.
func (a *App) GitMergeAbort(sessionID string, windowIdx int, expectedRoot, expectedProjectID string) error {
	ctx, root, finish, err := a.beginGitOp(sessionID, windowIdx, expectedRoot, expectedProjectID, rewritesMergeTree)
	if err != nil {
		return err
	}
	defer finish()
	_, err = runGitOp(ctx, root, "merge", "--abort")
	return err
}

// mergeableRef is the full ref of a branch to merge: a local branch first, as
// git itself resolves a name, then a remote-tracking one. "" when it is
// neither — a commit, a tag or an option is not what the history offers.
func mergeableRef(ctx context.Context, root, branch string) string {
	if branch == "" || strings.HasPrefix(branch, "-") {
		return ""
	}
	for _, ref := range []string{"refs/heads/" + branch, "refs/remotes/" + branch} {
		if refExists(ctx, root, ref) {
			return ref
		}
	}
	return ""
}

// mergeConflictsOf lists the files still unmerged.
func mergeConflictsOf(ctx context.Context, root string) ([]string, error) {
	output, err := runGitStdout(ctx, root, "diff", "--name-only", "--diff-filter=U", "-z")
	if err != nil {
		return nil, fmt.Errorf("error.gitOpFailed|%s", keyDetail(err.Error()))
	}
	files := []string{}
	for _, name := range strings.Split(output, "\x00") {
		if name != "" {
			files = append(files, name)
		}
	}
	return files, nil
}
