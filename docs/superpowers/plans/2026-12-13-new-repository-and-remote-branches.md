# New Repository with a Session; Remote Branches in the History — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A new session can come with a new folder, a git repository and a GitHub repository (T3 Code's flow); the commit history lists and fetches remote branches.

**Architecture:** Two independent parts. Part A: Go helpers for folder, init, first commit and `gh repo create` behind Wails methods; the New Session dialog and a publish dialog (from the branch badge) call them. Part B: two Wails methods reading `refs/remotes/` and running `git fetch`; the history dialog shows a Remote section.

**Tech Stack:** Go (package main, `session`), Svelte 5 legacy mode, Wails v2, node --test.

**Spec:** `docs/superpowers/specs/2026-12-13-new-repository-and-remote-branches-design.md`

## Global Constraints
- Local sessions only; the whole new UI is hidden for a session on a server.
- GitHub only, through `gh`, called via the existing `runGh` seam (github_reader.go:100) so tests fake it.
- Network git/gh commands run with `networkGitEnv` (git_sync.go:571): no prompt can hang them; 60 s limit.
- Private is the default visibility. Nothing committed, pushed or published unless ticked.
- A failed step never undoes an earlier one; the session is made anyway; failures are told in words.
- Every user-given name, owner or branch goes after `--end-of-options` or is validated like `validateGitRefArgument` (git_history.go:333).
- New UI strings in all 20 locales (`frontend/src/lib/i18n/locales/*.json`); Part A's keys go right after the last `newSession.*` key, Part B's right after the last `history.*` key, so the two parts merge without conflict.
- No exported method on App except the ones named here (each is a Wails binding). Regenerate bindings: `/home/izll/go/bin/wails generate module -tags webkit2_41`, then the node normalisation of `models.ts` and `chmod 0644` (as in earlier work); only the added methods/types may differ.
- Tests never touch the user's tmux, `~/.config`, GitHub or network: temp repos, `runGh` faked, `t.Setenv("HOME", t.TempDir())`.
- Checks: `go build ./... && go vet ./...`, `go test -race -count=1 ./...`, `cd frontend && npm run check` (0 errors) and `npm test`.
- No commits (the owner commits on request).

## Review Focus
1. A folder name with spaces, accents, `/`, `..` or that already exists → refused before anything is made (Task A1 test).
2. gh installed but not logged in, or not installed → publish switch disabled with the reason, nothing attempted (A2 test).
3. `gh repo create` succeeds but the push fails (no network/SSH key) → repository and remote kept, the message says to push from the badge (A2 test).
4. A repository whose `commit.gpgsign` is on and cannot sign → the commit is reported as not made, the session still created (A1 test with `-c`-free config: set `commit.gpgsign=true` and `gpg.program=false` in the temp repo).
5. A fetch from an unreachable remote → its error in words per remote, the other remotes still fetched, nothing hangs (B1 test with a bogus remote URL).

---

### Task A1: Folder, repository and first commit (Go)

**Files:**
- Create: `new_repository.go`, `new_repository_test.go`
- Modify: `session/storage.go` (Settings: `NewFolderBase string \`json:"new_folder_base,omitempty"\``), `app.go` (SettingsInfo `NewFolderBase string \`json:"newFolderBase"\`` and its mapping in GetSettings/SaveSettings)

**Interfaces — Produces:**
- `type NewFolderPlan struct { Path string; Error string }` — `func (a *App) PlanNewFolder(base, name string) NewFolderPlan`: the path `base/name` would be, or the reason it cannot (empty name, separator, `.`/`..`, base missing, path exists). `~` expands to home.
- `type RepositorySetup struct { NewFolder bool; Base, Name, Path string; Init bool; Publish bool; Owner, RepoName, Visibility string }`
- `type RepositoryStep struct { Step string /* folder|init|commit|publish|push */; Done bool; Error string }`
- `type RepositorySetupResult struct { Path string; Steps []RepositoryStep; RemoteURL string }`
- `func (a *App) SetUpRepository(setup RepositorySetup) (RepositorySetupResult, error)` — error only when nothing usable exists (the folder could not be made); later failures are Steps with Error.
- Helpers (unexported): `makeNewFolder(base, name string) (string, error)`, `initRepository(path, readmeTitle string) (committed bool, commitErr, err error)` — `git init --initial-branch=<init.defaultBranch or main>`; with a title: write `README.md` "# <title>\n", `git add -- README.md`, `git commit -m "Initial commit"` (user's config, no `-c` overrides), 60 s limit, stdin closed, `GIT_TERMINAL_PROMPT=0`.
- `func safeRepoName(name string) string` — accents folded to ASCII, runs of anything but `[A-Za-z0-9._-]` → `-`, trimmed of `-`/`.`; "" stays "".

- [ ] Step 1: tests — `TestPlanNewFolderRefusesBadNames` (`"a/b"`, `".."`, `""`, existing dir → Error non-empty; `"új projekt"` in temp base → Path ends `/új projekt`); `TestSafeRepoName` (`"új projekt"`→`"uj-projekt"`, `"  Árvíz tűrő!! "`→`"Arviz-turo"`, `"--x--"`→`"x"`); `TestSetUpRepositoryMakesFolderRepoAndCommit` (new folder + init: `git log --oneline` has "Initial commit", README is `# name`, steps folder/init/commit Done); `TestSetUpRepositoryExistingFolderOnlyInits` (no commit, files untouched, no commit step); `TestACommitThatCannotBeSignedIsReportedNotForced` (repo-local `commit.gpgsign=true`, `gpg.program=false` via a global config in temp HOME → commit step Error non-empty, `.git` exists, no commit made, no unsigned commit); `TestNoGitIdentityIsSaidInWords` (HOME without user.name → commit Error mentions name and email).
- [ ] Step 2: run `go test -run 'PlanNewFolder|SafeRepoName|SetUpRepository|Signed|GitIdentity' .` → FAIL (undefined).
- [ ] Step 3: implement the interfaces above; Settings field and mapping.
- [ ] Step 4: same run → PASS; `go test -race -count=1 ./...` green.

### Task A2: Publishing to GitHub (Go)

**Files:** Modify `new_repository.go`, `new_repository_test.go`

**Interfaces — Consumes:** A1's types. **Produces:**
- `type GitHubPublishTargets struct { Available bool; Reason string; Owners []string /* user first, then orgs */ }` — `func (a *App) GitHubPublishTargets() GitHubPublishTargets` via `runGh(ctx, "api", "user", "--jq", ".login")` and `runGh(ctx, "api", "user/orgs", "--jq", ".[].login")`; gh missing → Reason "gh is not installed"; not logged in → Reason "gh is not logged in: run gh auth login".
- `publishRepository(path, owner, name, visibility string, push bool) (remoteURL string, pushErr, err error)` — `gh repo create <owner>/<name> --private|--public --source <path> --remote origin [--push]`, env `networkGitEnv`, 60 s. Owner and name must match `^[A-Za-z0-9][A-Za-z0-9._-]*$`; visibility only `private`/`public` (else error). `--push` only when HEAD exists. A push failure after the repository was made → remote kept, pushErr set.
- `SetUpRepository` runs publish after init/commit when `Publish`.
- `func (a *App) PublishSessionRepository(sessionID string, windowIdx int, expectedRoot, owner, name, visibility, expectedProjectID string) (RepositorySetupResult, error)` — for the badge: refuses a tab on a server and a repository that already has a remote; uses `gitRootSnapshot` for the path; pushes the current branch if it has commits.

- [ ] Step 1: tests with `runGh` faked (record args): `TestPublishTargetsListUserThenOrgs`; `TestPublishTargetsWithoutGh` (exec.ErrNotFound → Available false, Reason set); `TestPublishCreatesPrivateWithPush` (args exactly `repo create izll/x --private --source <dir> --remote origin --push`); `TestPublishWithoutCommitDoesNotPush` (no `--push`, step push absent, message says nothing to push yet); `TestPublishPushFailureKeepsTheRepository` (fake returns success for create but writes a remote and fails push → pushErr, step publish Done, push Error); `TestPublishRefusesBadOwnerNameOrVisibility`; `TestPublishSessionRepositoryRefusesOneWithARemote`.
- [ ] Step 2: run them → FAIL.
- [ ] Step 3: implement.
- [ ] Step 4: → PASS; full race run green.

### Task A3: New Session dialog and the publish dialog (frontend)

**Files:**
- Create: `frontend/src/lib/components/Dialogs/PublishRepositoryDialog.svelte`, `frontend/src/lib/utils/newRepository.ts`, `frontend/tests/newRepository.test.mjs`
- Modify: `frontend/src/lib/components/Dialogs/NewSessionDialog.svelte`, `frontend/src/lib/components/common/GitBranchBadge.svelte`, the 20 locale files

**Interfaces — Consumes:** `App.PlanNewFolder`, `App.SetUpRepository`, `App.GitHubPublishTargets`, `App.PublishSessionRepository`, settings `newFolderBase`. **Produces:** `newRepository.ts`: `safeRepoName(name: string): string` (same rules as Go's), `describeSetup(result): {ok: boolean; message: string}` (which steps failed, in the user's words, with "Publish to GitHub… in the branch menu" when publish/push failed).

- [ ] Step 1: tests `frontend/tests/newRepository.test.mjs`: `safeRepoName` cases as in A1; `describeSetup` — all done → ok; commit failed → message names the commit; push failed → message points to the branch menu.
- [ ] Step 2: `npm test` → FAIL.
- [ ] Step 3: implement the util; dialog: Folder mode Existing/New (hidden on a server); New: name (defaults to the session name until edited), base (Browse; remembered in settings on create), path preview or the plan's Error; "Create a git repository" shown when `RepositoryRootOf` is empty or mode New (default on for New, off for Existing); "Publish to GitHub" under it: disabled with `Reason` when not Available; owner select, name (default `safeRepoName(folder name)`), private/public (private default). On submit: `SetUpRepository` first (folder → path), then the existing create/start flow with the returned path; a non-ok `describeSetup` is shown after the session is made (notice, not a blocking error). Badge: menu item "Publish to GitHub…" for a local repository without a remote (branch info already tells remotes? if not, `GetGitSyncPreview(...).remotes` empty) → `PublishRepositoryDialog`, then refresh the badge.
- [ ] Step 4: `npm test`, `npm run check` → green; strings in all 20 locales (after the last `newSession.*` key).

### Task B1: Remote branches and fetch (Go)

**Files:** Create `git_remote_branches.go`, `git_remote_branches_test.go`

**Interfaces — Produces:**
- `type GitRemoteBranch struct { Remote, Name, Hash, Committed string }` (`Name` like `origin/feature`, Committed RFC 3339)
- `type GitRemoteBranchList struct { Repository bool; Branches []GitRemoteBranch; FetchedAt string; Truncated bool }`
- `func (a *App) ListGitRemoteBranches(sessionID string, windowIdx int, expectedRoot string) (GitRemoteBranchList, error)` — `for-each-ref --sort=-committerdate --count=201 refs/remotes/` with a NUL-separated format; drop `*/HEAD`; 200 max (Truncated); FetchedAt = mtime of `git rev-parse --git-path FETCH_HEAD`, "" when missing; a tab on a server → empty list with Repository false (as today's list is local-only).
- `type GitFetchResult struct { Remote string; Error string }`
- `func (a *App) FetchGitRemotes(sessionID string, windowIdx int, expectedRoot string) ([]GitFetchResult, error)` — `git remote` then `git fetch --prune --end-of-options <remote>` per remote, sequentially, each 60 s, env `networkGitEnv`; one failing does not stop the others.

- [ ] Step 1: tests (temp "remote" bare repo + clone): `TestRemoteBranchesListedNewestFirstWithoutHEAD` (origin/main and origin/feature present, origin/HEAD absent, tracked origin/main included); `TestFetchBringsNewRemoteBranches` (push a branch into the bare repo from another clone, FetchGitRemotes, then listed; FetchedAt non-empty); `TestFetchPrunesDeletedBranches`; `TestFetchFailureIsPerRemote` (second remote `file:///nonexistent` → its Error set, origin fetched); `TestHistoryOfARemoteBranch` (`getGitHistoryAtPath(path, "origin/feature", 0)` returns its commits).
- [ ] Step 2: run → FAIL. - [ ] Step 3: implement. - [ ] Step 4: → PASS; full race run green.

### Task B2: The Remote section of the history (frontend)

**Files:** Modify `frontend/src/lib/components/Dialogs/GitHistoryDialog.svelte`, the 20 locale files; Create `frontend/src/lib/utils/remoteBranches.ts`, `frontend/tests/remoteBranches.test.mjs`

**Interfaces — Consumes:** B1's methods. **Produces:** `groupByRemote(list: GitRemoteBranch[]): {remote: string; branches: GitRemoteBranch[]}[]` (remotes in first-seen order).

- [ ] Step 1: test `groupByRemote` (two remotes interleaved → two groups, order kept). - [ ] Step 2: FAIL.
- [ ] Step 3: section "Remote" under the local branches, a sub-heading per remote, rows like local ones (name without the remote prefix, date); clicking sets `branch = "origin/x"` through the existing selection path; heading button "Refresh from remote" (spinner while running; per-remote errors under it) then re-read both lists and drop the badge's cache (`gitBranch` store refresh); "last fetched …" from FetchedAt (relative time helper already used in the dialog), "never" when "". Loaded when the dialog's repository loads, with the generation guard the dialog already uses.
- [ ] Step 4: `npm test`, `npm run check` green; strings in 20 locales (after the last `history.*` key).

### Final
- [ ] Regenerate and normalise the bindings; only the added methods/types differ.
- [ ] Full checks (Global Constraints); dev and normal build, `asmgr-desktop-run` copy refreshed.
