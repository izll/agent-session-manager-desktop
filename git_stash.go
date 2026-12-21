package main

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// The stash, from the branch badge's "Stashes…" dialog. Saving, applying and
// popping change the work tree and wait like a switch does; listing and
// dropping leave it alone and are never refused for a working agent.

// GitStash is one entry of the stash.
type GitStash struct {
	// Ref is "stash@{N}", what apply, pop and drop take.
	Ref string `json:"ref"`
	// Hash is the stash's commit. Apply, pop and drop are given it with Ref,
	// and refuse when Ref no longer names it: a stash saved or dropped since
	// moves the others along.
	Hash    string `json:"hash"`
	Message string `json:"message"`
	// Branch is the branch the stash was made on.
	Branch string `json:"branch"`
	// Created is RFC 3339.
	Created string `json:"created"`
}

// stashRef is the only form of reference apply, pop and drop accept.
var stashRef = regexp.MustCompile(`^stash@\{[0-9]+\}$`)

// stashHashPattern is a commit id, SHA-1 or SHA-256, as the list gives it.
var stashHashPattern = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

var errNothingToStash = errors.New("error.gitNothingToStash")

// ListGitStashes lists the stash of the tab's repository, newest first.
func (a *App) ListGitStashes(sessionID string, windowIdx int, expectedRoot string) ([]GitStash, error) {
	root, err := a.gitSyncRoot(sessionID, windowIdx, expectedRoot)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(a.gitSyncParent(), gitHistoryTimeout)
	defer cancel()
	output, err := runGitOp(ctx, root, "stash", "list", "--format=%gd%x00%H%x00%gs%x00%cI")
	if err != nil {
		return nil, err
	}
	return parseStashList(output), nil
}

// GitStashSave stashes the local changes, untracked files included, with an
// optional message. Nothing to stash is error.gitNothingToStash.
func (a *App) GitStashSave(sessionID string, windowIdx int, expectedRoot, expectedProjectID, message string) error {
	ctx, root, finish, err := a.beginGitOp(sessionID, windowIdx, expectedRoot, expectedProjectID, rewritesTree)
	if err != nil {
		return err
	}
	defer finish()
	stashed, err := gitStashPush(ctx, root, strings.TrimSpace(message))
	if err != nil {
		return err
	}
	if stashed == "" {
		return errNothingToStash
	}
	return nil
}

// GitStashApply applies a stash and keeps it. On a conflict git says so, and
// the stash stays.
func (a *App) GitStashApply(sessionID string, windowIdx int, expectedRoot, expectedProjectID, ref, hash string) error {
	return a.runStashCommand(sessionID, windowIdx, expectedRoot, expectedProjectID, ref, hash, "apply", rewritesTree)
}

// GitStashPop applies a stash and drops it — unless applying it failed, in
// which case git keeps it.
func (a *App) GitStashPop(sessionID string, windowIdx int, expectedRoot, expectedProjectID, ref, hash string) error {
	return a.runStashCommand(sessionID, windowIdx, expectedRoot, expectedProjectID, ref, hash, "pop", rewritesTree)
}

// GitStashDrop deletes a stash. The interface asks first; the work tree is not
// touched, so it is not refused for a working agent or a merge.
func (a *App) GitStashDrop(sessionID string, windowIdx int, expectedRoot, expectedProjectID, ref, hash string) error {
	return a.runStashCommand(sessionID, windowIdx, expectedRoot, expectedProjectID, ref, hash, "drop", leavesTree)
}

// runStashCommand runs apply, pop or drop on the stash at ref — if it is still
// the one listed there, hash. A stash saved or dropped since, here or in a
// terminal, moves the others along, and "stash@{1}" then names another one.
func (a *App) runStashCommand(sessionID string, windowIdx int, expectedRoot, expectedProjectID, ref, hash, command string, rules gitOpRules) error {
	if !stashRef.MatchString(ref) || !stashHashPattern.MatchString(hash) {
		return fmt.Errorf("error.gitBadStashRef|%s", keyDetail(ref))
	}
	ctx, root, finish, err := a.beginGitOp(sessionID, windowIdx, expectedRoot, expectedProjectID, rules)
	if err != nil {
		return err
	}
	defer finish()
	if stashAt(ctx, root, ref) != hash {
		return fmt.Errorf("error.gitStashMoved|%s", keyDetail(ref))
	}
	_, err = runGitOp(ctx, root, "stash", command, "--end-of-options", ref)
	return err
}

// stashAt is the commit a stash reference names now, "" when it names none.
func stashAt(ctx context.Context, root, ref string) string {
	output, err := runGitStdout(ctx, root, "rev-parse", "-q", "--verify", ref)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(output)
}

// gitStashPush stashes everything, untracked files too, and returns the new
// stash's commit — "" when there was nothing to stash: git answers "No local
// changes to save" with success, so the stash's own ref is compared before and
// after.
func gitStashPush(ctx context.Context, root, message string) (string, error) {
	before := stashTop(ctx, root)
	args := []string{"stash", "push", "--include-untracked"}
	if message != "" {
		args = append(args, "--message", message)
	}
	if _, err := runGitOp(ctx, root, args...); err != nil {
		return "", err
	}
	if after := stashTop(ctx, root); after != before {
		return after, nil
	}
	return "", nil
}

// stashTop is the newest stash's commit, "" when the stash is empty.
func stashTop(ctx context.Context, root string) string {
	output, err := runGitStdout(ctx, root, "rev-parse", "-q", "--verify", "refs/stash")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(output)
}

// parseStashList reads "ref NUL hash NUL subject NUL date" lines. The subject is
// git's "On <branch>: <message>", or "WIP on <branch>: <hash> <subject>" for
// a stash saved without a message; a branch name cannot contain ":".
func parseStashList(output string) []GitStash {
	stashes := []GitStash{}
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Split(strings.TrimRight(line, "\r"), "\x00")
		if len(fields) != 4 || !stashRef.MatchString(fields[0]) {
			continue
		}
		stash := GitStash{Ref: fields[0], Hash: fields[1], Message: fields[2], Created: fields[3]}
		subject := strings.TrimPrefix(strings.TrimPrefix(fields[2], "WIP on "), "On ")
		if branch, message, found := strings.Cut(subject, ": "); found && subject != fields[2] {
			stash.Branch = branch
			stash.Message = message
		}
		stashes = append(stashes, stash)
	}
	return stashes
}
