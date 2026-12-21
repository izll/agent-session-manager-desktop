# Git Operations in the App Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Commit, switch/create branches, stash and merge from the app, never under a working agent.

**Architecture:** Task 1 adds the shared base: a git runner for these operations, the busy guard (fresh screen reads of every tab of this app working in the repository) and the merge-in-progress check. Task 2 (commit, Diff view) and Task 3 (branches, stash, merge — badge, stash dialog, history) build on it and run in parallel.

**Tech Stack:** Go (package main, `session`), Svelte 5 legacy mode, Wails v2, node --test.

**Spec:** `docs/superpowers/specs/2026-12-14-git-operations-design.md`

## Global Constraints
- Local sessions only: a tab on a server is refused (`gitSyncRoot` already refuses; reuse it).
- One operation at a time, sharing the push/pull slot: `a.beginGitSync()` (git_sync.go:231), refusal `errGitSyncBusy`.
- Every command: stdin closed, env adds `GIT_TERMINAL_PROMPT=0`, `GIT_EDITOR=true`, `GIT_MERGE_AUTOEDIT=no`, `LC_ALL=C`; limits: commit 60 s, others 30 s.
- User-given branch names: `git check-ref-format --branch <name>` must pass; every ref/stash argument goes after `--end-of-options`.
- After each operation: `forgetGitBranch(root)`, `forgetGitBranchList(root)`; the frontend revalidates the badge (`revalidateGitBranch()`).
- Errors are locale keys (`error.<name>` or `error.<name>|<detail>`), translated in all 20 locales; git's own output goes in the detail through `gitSyncMessage` (git_sync.go:654).
- Locale merge rule (parallel work): Task 1 keys after the last `history.*` key; Task 2 after the last `diff.*` key; Task 3 after the last `gitSync.*` key — `error.*` keys of each task at that task's anchor too.
- Bindings: only additions; regenerate (`/home/izll/go/bin/wails generate module -tags webkit2_41`), normalise `models.ts`, `chmod 0644`.
- Tests: temp repositories only; the guard's tab source is a seam faked in tests; never the user's tmux, config or repositories.
- No commits (the owner commits on request).

## Review Focus
1. An agent **waiting** at a permission prompt in another project's session in the same repository → switch refused, naming it (Task 1 `TestGuardCountsWaitingInAnyProject`).
2. A running tab whose screen cannot be read → refused with "could not check" (Task 1 `TestGuardRefusesAnUnreadableTab`).
3. A commit with one file ticked while another file is already staged → only the ticked one committed, the other stays staged (Task 2 `TestCommitOnlyTheTickedFiles`).
4. Switching with local changes git refuses → message plus "stash and switch"; after it, the stash exists and the branch is switched (Task 3 `TestStashAndSwitch`).
5. A merge that conflicts → conflicted files listed, merge left in progress; switch/stash then refused with "finish or abort the merge first" (Task 3 `TestConflictingMergeIsLeftInProgress`, `TestNothingRunsDuringAMerge`).

---

### Task 1: The base — runner, busy guard, merge state (Go)

**Files:** Create `git_ops.go`, `git_ops_test.go`.

**Interfaces — Produces:**
- `func runGitOp(ctx context.Context, root string, args ...string) (string, error)` — the env and stdin rules above; on failure the error is `fmt.Errorf("error.gitOpFailed|%s", gitSyncMessage(output))`.
- `type TabActivity struct { SessionName, TabName, Dir, Activity string; Readable bool }` (`Activity`: "busy" | "waiting" | "idle"; `Dir` the tab's working directory).
- `var workingTabs = func(ctx context.Context, a *App) ([]TabActivity, error)` — every running agent tab (not terminal tabs) of every session of every project of this app (`storage.LoadProjects` + `LoadAllForProject`, plus sessions in no project), each read now with `inst.DetectActivityForWindowWithValidityContext(ctx, windowIdx)`; stopped sessions/tabs (no tmux window) left out.
- `func (a *App) guardWorkTree(ctx context.Context, root string) error` — tabs whose `Dir` is inside `root` (`filepath.Rel`, symlinks resolved): any "busy"/"waiting" → `error.gitAgentWorking|<session › tab (state)>, …`; any `!Readable` → `error.gitAgentUnknown|<session › tab>`; else nil.
- `func mergeInProgress(root string) bool` — `git rev-parse -q --verify MERGE_HEAD`.
- `var errMergeInProgress = errors.New("error.gitMergeInProgress")`.

- [ ] Step 1: tests (`workingTabs` replaced via the var): `TestGuardRefusesABusyTabInTheWorkTree` (detail names session and tab); `TestGuardCountsWaitingInAnyProject`; `TestGuardIgnoresTabsOutsideTheWorkTree` (sibling folder `/x/repo2` vs root `/x/repo`); `TestGuardIgnoresIdleTabs`; `TestGuardRefusesAnUnreadableTab`; `TestMergeInProgress` (temp repo with a conflicting merge → true; after `merge --abort` → false); `TestRunGitOpNeverWaitsForAnEditor` (`git commit` without `-m` in a temp repo with staged change returns within the limit and fails, not hangs).
- [ ] Step 2: `go test -run 'Guard|MergeInProgress|RunGitOp' .` → FAIL.
- [ ] Step 3: implement. Step 4: → PASS; `go test -race -count=1 ./...` green.

### Task 2: Commit from the Diff view

**Files:** Create `git_commit.go`, `git_commit_test.go`, `frontend/src/lib/utils/commitSelection.ts`, `frontend/tests/commitSelection.test.mjs`. Modify `frontend/src/lib/components/MainPanel/Diff.svelte` (the "uncommitted" mode's file list), 20 locales.

**Interfaces — Consumes:** Task 1. **Produces:**
- `type GitCommitResult struct { Hash string; Pushed bool; PushError string }`
- `func (a *App) GitCommit(sessionID string, windowIdx int, expectedRoot, expectedProjectID, message string, paths []string, push bool) (GitCommitResult, error)` — refuses empty message, and (no merge in progress) empty paths. No merge: untracked paths among `paths` get `git add -- <them>`, then `git commit --only -m <message> -- <paths>`; on failure the index is restored to before (`git read-tree` of a saved `git write-tree`, or `git reset -q -- <the added untracked>`). Merge in progress: `paths` ignored; refused while `git diff --name-only --diff-filter=U` is non-empty (`error.gitMergeConflicts|<files>`); else `git commit --no-edit -m <message>`. Not guarded by the busy guard. `push`: only when the branch has an upstream and `rev-list --count HEAD..@{u}` is 0, through the same code path as `GitPush` (push the current branch to its upstream); otherwise `Pushed=false`, `PushError` = the reason key (`error.gitNoUpstream`, `error.gitBehind`, or the push's error).
- `commitSelection.ts`: `defaultTicks(files: {path: string}[]): Set<string>` (all), `canCommit(message: string, ticked: Set<string>, merging: boolean, conflicted: number): boolean`.

- [ ] Step 1: Go tests: `TestCommitOnlyTheTickedFiles` (a.txt ticked, b.txt staged before → commit has a.txt only; b.txt still staged); `TestCommitAddsATickedNewFile`; `TestCommitRefusesAnEmptyMessage`; `TestAFailedCommitLeavesTheIndexAsItWas` (pre-commit hook `exit 1` → index equal to before, untracked new file not left staged); `TestCommitDuringAMergeConcludesIt` (resolved conflict → merge commit with two parents); `TestCommitDuringAMergeRefusesWhileConflicted`; `TestCommitAndPushPushes` (bare remote, tracking branch → remote has the hash); `TestCommitAndPushWhenBehindKeepsTheCommit` (Pushed false, PushError `error.gitBehind`); `TestCommitIsNotStoppedByAWorkingAgent` (workingTabs faked busy → commit still made). Frontend tests for `canCommit`.
- [ ] Step 2: run → FAIL. Step 3: implement; Diff.svelte uncommitted mode: a checkbox per file row (all ticked), message box, **Commit** / **Commit and push** buttons (`canCommit`), during a merge the checkboxes hidden and the button reads **Commit merge**; after success the diff reloads; `PushError` → a notice and the existing push/pull panel opened (`GitSyncPanel`, as the badge opens it). Step 4: Go race run, `npm test`, `npm run check` green.

### Task 3: Branches, stash and merge

**Files:** Create `git_branch_ops.go`, `git_stash.go`, `git_merge.go` and their `_test.go`; `frontend/src/lib/components/Dialogs/StashDialog.svelte`; `frontend/src/lib/utils/gitOps.ts`, `frontend/tests/gitOps.test.mjs`. Modify `GitBranchBadge.svelte`, `GitHistoryDialog.svelte`, `git_branch.go` (`GitBranchInfo.Merging bool`), 20 locales.

**Interfaces — Consumes:** Task 1. **Produces (all start with `gitSyncRoot` + `beginGitSync`; the starred ones call `guardWorkTree` and refuse with `errMergeInProgress` during a merge):**
- `func (a *App) GitSwitchBranch(sessionID string, windowIdx int, expectedRoot, expectedProjectID, branch string, stashFirst bool) (GitOpResult, error)`* — `git switch --end-of-options <branch>`; with `stashFirst`: `git stash push -u -m "asmgr: before switching to <branch>"` first. git refusing for local changes → error `error.gitSwitchLocalChanges|<files>` (the UI offers stash-and-switch).
- `func (a *App) GitCreateBranch(…, name string) (GitOpResult, error)`* — `check-ref-format --branch`, then `git switch -c <name>`.
- `func (a *App) GitCheckoutRemoteBranch(…, remoteBranch string) (GitOpResult, error)`* — `remote/name` → `git switch --track <remote>/<name>`; a local `<name>` existing → `error.gitBranchExists|<name>`.
- `type GitStash struct { Ref, Message, Branch, Created string }`; `func (a *App) ListGitStashes(sessionID string, windowIdx int, expectedRoot string) ([]GitStash, error)`; `GitStashSave(…, message string)`*; `GitStashApply(…, ref string)`*; `GitStashPop(…, ref string)`*; `GitStashDrop(…, ref string)` (not guarded). `ref` must match `^stash@\{[0-9]+\}$`.
- `type GitMergeResult struct { Merged bool; FastForward bool; Conflicts []string }`; `func (a *App) GitMerge(…, branch string) (GitMergeResult, error)`* — `git merge --no-edit --end-of-options <branch>`; conflicts → `Merged=false`, `Conflicts` = `diff --name-only --diff-filter=U`, merge left in progress. `func (a *App) GitMergeAbort(…) error` — guarded (busy), `git merge --abort`.
- `type GitOpResult struct { Branch string; Stashed bool }`.
- `gitOps.ts`: `switchRefusal(error: string): string[] | null` (the files of a local-changes refusal, else null).

- [ ] Step 1: Go tests: `TestSwitchBranch`; `TestSwitchRefusedForLocalChanges` (error key and file listed); `TestStashAndSwitch` (stash listed with the message, branch switched); `TestCreateBranchRejectsABadName` (`"a..b"`, `"-x"`); `TestCheckoutRemoteBranchTracks` (bare remote + fetch; upstream set); `TestCheckoutRemoteBranchRefusesAnExistingLocal`; `TestStashSaveListApplyPopDrop` (untracked file included; refs `stash@{0}`); `TestStashRefRejected` (`"stash@{0}; rm"`); `TestMergeFastForward`; `TestMergeMakesACommit`; `TestConflictingMergeIsLeftInProgress`; `TestMergeAbort`; `TestNothingRunsDuringAMerge` (switch, create, stash save/apply/pop → `errMergeInProgress`); `TestGuardedOperationsRefuseAWorkingAgent` (workingTabs faked busy → switch, merge, stash save, merge abort refused; stash list/drop not); `TestTheBadgeKnowsAMergeIsInProgress`. Frontend: `switchRefusal`.
- [ ] Step 2: run → FAIL. Step 3: implement. UI: badge list — clicking a non-current local branch switches (on `gitSwitchLocalChanges` an inline "Stash and switch" button); a **New branch** input at the list foot; menu item **Stashes…** → `StashDialog` (save with message; rows with Apply / Pop / Drop, Drop asks first); while `Merging`, the badge shows "merging" and an **Abort merge** item. History: a branch row other than the current gets **Merge into <current>**; a conflict result shows the conflicted files with **Abort merge** / **Leave it**; remote rows get **Check out**. Every refusal shown with `describeBackendError`. Step 4: Go race run, `npm test`, `npm run check` green.

### Final
- [ ] Merge Task 2 and Task 3, regenerate and normalise bindings, full checks, dev and normal build, `asmgr-desktop-run` refreshed; a whole-change review.
