package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/izll/agent-session-manager-desktop/session"
)

// Commit from the Diff view: the files the user ticked, with their message,
// and optionally a push after.
//
// A commit adds to the history and leaves the work tree as it is, so it is not
// held back by an agent working in the repository (guardWorkTree) — unlike a
// switch or a stash, it changes no file under it.

// GitCommitResult is what a commit made, and whether the push after it went.
type GitCommitResult struct {
	Hash string `json:"hash"`
	// Pushed is true when a push was asked for and went through.
	Pushed bool `json:"pushed"`
	// PushError is why a push that was asked for did not happen — a key,
	// error.gitNoUpstream or error.gitBehind, or the push's own error. The
	// commit stands either way.
	PushError string `json:"pushError"`
}

// GitCommitState is what the Diff view's commit box needs to know about the
// repository beyond its files: whether a merge is in progress, and which files
// are still conflicted.
type GitCommitState struct {
	Merging   bool     `json:"merging"`
	Conflicts []string `json:"conflicts"`
}

var (
	errCommitNoMessage = errors.New("error.gitCommitNoMessage")
	errCommitNoFiles   = errors.New("error.gitCommitNoFiles")
	// errCommitModeChanged: the box showed a merge to conclude and there is
	// none now, or showed files to tick and a merge has begun since.
	errCommitModeChanged = errors.New("error.gitCommitModeChanged")
)

// GitCommit commits the ticked paths of the tab's repository with message; a
// merge in progress is concluded whole instead, and paths are not read.
// merging is what the box showed; a repository no longer in that state is
// refused, as the user decided on what they saw. push
// pushes the branch to its upstream afterwards, as the push panel does, when
// it has one and is not behind it.
func (a *App) GitCommit(sessionID string, windowIdx int, expectedRoot, expectedProjectID, message string, paths []string, merging, push bool) (GitCommitResult, error) {
	if strings.TrimSpace(message) == "" {
		return GitCommitResult{}, errCommitNoMessage
	}
	root, err := a.gitSyncRootLocked(sessionID, windowIdx, expectedRoot, expectedProjectID)
	if err != nil {
		return GitCommitResult{}, err
	}
	ctx, finish, err := a.beginGitSync()
	if err != nil {
		return GitCommitResult{}, err
	}
	defer finish()
	result, err := gitCommitAtPath(ctx, root, message, paths, merging, push)
	forgetGitBranch(root)
	forgetGitBranchList(root)
	return result, err
}

// GetGitCommitState tells the commit box whether it concludes a merge, and
// what still stands in its way.
func (a *App) GetGitCommitState(sessionID string, windowIdx int, expectedRoot string) (GitCommitState, error) {
	root, err := a.gitSyncRoot(sessionID, windowIdx, expectedRoot)
	if err != nil {
		return GitCommitState{Conflicts: []string{}}, err
	}
	ctx, cancel := context.WithTimeout(a.gitSyncParent(), gitHistoryTimeout)
	defer cancel()
	return gitCommitStateAtPath(ctx, root)
}

func gitCommitStateAtPath(ctx context.Context, root string) (GitCommitState, error) {
	state := GitCommitState{Conflicts: []string{}}
	top, err := gitTopLevel(ctx, root)
	if err != nil {
		return state, err
	}
	if !mergeInProgress(top) {
		return state, nil
	}
	state.Merging = true
	state.Conflicts, err = unmergedFiles(ctx, top)
	return state, err
}

func gitCommitAtPath(ctx context.Context, root, message string, paths []string, merging, push bool) (GitCommitResult, error) {
	if strings.TrimSpace(message) == "" {
		return GitCommitResult{}, errCommitNoMessage
	}
	// The Diff view's paths are the repository's, whichever folder of it the
	// tab works in; git reads pathspecs from where it runs.
	top, err := gitTopLevel(ctx, root)
	if err != nil {
		return GitCommitResult{}, err
	}
	if mergeInProgress(top) != merging {
		return GitCommitResult{}, errCommitModeChanged
	}
	if merging {
		err = commitMerge(ctx, top, message)
	} else {
		err = commitPaths(ctx, top, message, paths)
	}
	if err != nil {
		return GitCommitResult{}, err
	}
	head, err := runGitStdout(ctx, top, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return GitCommitResult{}, fmt.Errorf("error.gitOpFailed|%s", keyDetail("committed, but HEAD could not be read: "+err.Error()))
	}
	result := GitCommitResult{Hash: strings.TrimSpace(head)}
	if push {
		result.Pushed, result.PushError = pushAfterCommit(ctx, top, result.Hash)
	}
	return result, nil
}

// commitMerge concludes a merge in progress, once nothing is conflicted.
func commitMerge(ctx context.Context, top, message string) error {
	conflicts, err := unmergedFiles(ctx, top)
	if err != nil {
		return err
	}
	if len(conflicts) > 0 {
		return fmt.Errorf("error.gitMergeConflicts|%s", keyDetail(strings.Join(conflicts, ", ")))
	}
	_, err = runGitOp(ctx, top, "commit", "--no-edit", "-m", message)
	return err
}

// commitPaths commits paths alone: what else is staged stays staged and out
// of the commit. A ticked file git does not know yet is added first; when the
// commit fails — a hook, signing, no identity — the ticked paths' index
// entries are put back as they were, so that adding is not left behind. Only
// those: anything else in the index may have been staged by someone else in
// the meantime, and is theirs.
func commitPaths(ctx context.Context, top, message string, paths []string) error {
	paths = uniquePaths(paths)
	if len(paths) == 0 {
		return errCommitNoFiles
	}
	specs := literalPathspecs(paths)
	before, err := indexEntries(ctx, top, specs)
	if err != nil {
		return fmt.Errorf("error.gitOpFailed|%s", keyDetail("could not read the index: "+err.Error()))
	}
	untrackedOut, err := runGitStdout(ctx, top, append([]string{"ls-files", "-z", "--others", "--exclude-standard", "--"}, specs...)...)
	if err != nil {
		return fmt.Errorf("error.gitOpFailed|%s", keyDetail("could not list the new files: "+err.Error()))
	}
	untracked := splitNulList(untrackedOut)
	if len(untracked) > 0 {
		if _, err := runGitOp(ctx, top, append([]string{"add", "--"}, literalPathspecs(untracked)...)...); err != nil {
			restoreIndexEntries(top, specs, before)
			return err
		}
	}
	if _, err := runGitOp(ctx, top, append([]string{"commit", "--only", "-m", message, "--"}, specs...)...); err != nil {
		restoreIndexEntries(top, specs, before)
		return err
	}
	return nil
}

// indexSnapshot is the stage-0 index entry of each path: "<mode> <object>".
type indexSnapshot map[string]string

// indexEntries reads the index entries of the paths specs match.
func indexEntries(ctx context.Context, top string, specs []string) (indexSnapshot, error) {
	output, err := runGitStdout(ctx, top, append([]string{"ls-files", "-z", "--stage", "--"}, specs...)...)
	if err != nil {
		return nil, err
	}
	entries := indexSnapshot{}
	for _, record := range splitNulList(output) {
		info, path, found := strings.Cut(record, "\t")
		fields := strings.Fields(info)
		if !found || len(fields) != 3 || fields[2] != "0" {
			continue
		}
		entries[path] = fields[0] + " " + fields[1]
	}
	return entries, nil
}

// restoreIndexEntries puts the index entries of the paths specs match back to
// before: an entry that changed gets its old one again, one that appeared is
// removed. Nothing else in the index is touched. Its own context: the
// operation's may be the one that ran out.
func restoreIndexEntries(top string, specs []string, before indexSnapshot) {
	ctx, cancel := context.WithTimeout(context.Background(), gitOpTimeout)
	defer cancel()
	now, err := indexEntries(ctx, top, specs)
	if err != nil {
		log.Printf("[git] commit: could not read the index to put it back: %v", err)
		return
	}
	var restore strings.Builder
	var added []string
	for path, entry := range now {
		old, existed := before[path]
		switch {
		case !existed:
			added = append(added, path)
		case old != entry:
			restore.WriteString(old + "\t" + path + "\x00")
		}
	}
	for path, old := range before {
		if _, still := now[path]; !still {
			restore.WriteString(old + "\t" + path + "\x00")
		}
	}
	if len(added) > 0 {
		args := append([]string{"rm", "--cached", "-q", "--ignore-unmatch", "--"}, literalPathspecs(added)...)
		if _, err := runGitOp(ctx, top, args...); err != nil {
			log.Printf("[git] commit: could not unstage the new files again: %v", err)
		}
	}
	if restore.Len() == 0 {
		return
	}
	if err := updateIndexInfo(ctx, top, restore.String()); err != nil {
		log.Printf("[git] commit: could not put the index entries back: %v", err)
	}
}

// updateIndexInfo feeds "<mode> <object>\t<path>" records, NUL-terminated,
// to update-index.
func updateIndexInfo(ctx context.Context, top, records string) error {
	cmd := session.GitCommandContext(ctx, "-C", top, "update-index", "-z", "--index-info")
	cmd.Env = gitOpEnv(os.Environ())
	cmd.Stdin = strings.NewReader(records)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

// pushAfterCommit pushes the branch to where it pushes, if it tracks an
// upstream it is not behind. It reports whether it pushed and, when it did
// not, why — as an error key.
func pushAfterCommit(ctx context.Context, top, head string) (bool, string) {
	branch := localBranchName(ctx, top, "HEAD")
	if branch == "" {
		return false, "error.gitSyncDetached"
	}
	if _, err := runGitStdout(ctx, top, "rev-parse", "--symbolic-full-name", "@{upstream}"); err != nil {
		return false, "error.gitNoUpstream"
	}
	behind, err := runGitStdout(ctx, top, "rev-list", "--count", "HEAD..@{upstream}")
	if err != nil {
		return false, "error.gitNoUpstream"
	}
	if count, err := strconv.Atoi(strings.TrimSpace(behind)); err != nil || count > 0 {
		return false, "error.gitBehind"
	}
	remote, remoteBranch, ok := gitPushDestination(ctx, top, branch, gitRemoteNames(ctx, top))
	if !ok {
		return false, "error.gitNoUpstream"
	}
	result, err := gitPushAtPath(ctx, top, head, remote+"/"+remoteBranch, "")
	if err != nil {
		return false, err.Error()
	}
	if !result.OK {
		detail := result.Message
		if detail == "" {
			detail = result.Outcome
		}
		return false, "error.gitPushFailed|" + keyDetail(detail)
	}
	return true, ""
}

func gitTopLevel(ctx context.Context, root string) (string, error) {
	out, err := runGitStdout(ctx, root, "rev-parse", "--show-toplevel")
	top := strings.TrimSpace(out)
	if err != nil || top == "" {
		return "", errors.New("error.gitCommitNotRepository")
	}
	return top, nil
}

// unmergedFiles lists the files a merge left unmerged.
func unmergedFiles(ctx context.Context, top string) ([]string, error) {
	out, err := runGitStdout(ctx, top, "diff", "--name-only", "-z", "--diff-filter=U")
	if err != nil {
		return []string{}, fmt.Errorf("error.gitOpFailed|%s", keyDetail("could not list the conflicted files: "+err.Error()))
	}
	return splitNulList(out), nil
}

// literalPathspecs makes each path match itself alone: a file named "*.go"
// is that file, not every Go file.
func literalPathspecs(paths []string) []string {
	specs := make([]string, len(paths))
	for i, path := range paths {
		specs[i] = ":(literal)" + path
	}
	return specs
}

func uniquePaths(paths []string) []string {
	seen := map[string]bool{}
	var unique []string
	for _, path := range paths {
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		unique = append(unique, path)
	}
	return unique
}

func splitNulList(output string) []string {
	list := []string{}
	for _, field := range strings.Split(output, "\x00") {
		if field = strings.TrimRight(field, "\n"); field != "" {
			list = append(list, field)
		}
	}
	return list
}
