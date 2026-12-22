# GitHub Issue Notifications Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans. Steps use checkbox (`- [ ]`) syntax.

**Goal:** Per-repository subscriptions; a backend watcher tells new issues/PRs/review requests as an in-app toast and a desktop notification.
**Architecture:** Settings hold `github_watch`; a watcher goroutine started like `startAttentionWatcher` (notifications.go) polls watched repositories with `gh`, keeps per-repository marks in the settings dir, and emits an event plus a desktop notification; the frontend shows a toast and offers the toggle at the tab's GitHub buttons and in Settings.
**Tech Stack:** Go, Svelte 5 legacy mode, Wails v2, node --test.
**Spec:** `docs/superpowers/specs/2026-12-21-github-issue-notifications-design.md`

## Global Constraints
- `gh` only through `runGh` (github_reader.go), env `networkGitEnv`, 30 s limit; repository names validated (`checkRepo`).
- Desktop delivery through `desktopNotificationDeliver` with `desktopNotificationTimeout`, only when `settings.NotifyDesktop`.
- New strings in all 20 locales; bindings only additions (regenerate, normalise, chmod 0644).
- Tests never call real `gh`, never touch ~/.config or tmux.

## Review Focus
1. First check of a new subscription → nothing told; the next new issue → told once.
2. Restart with a persisted mark and 8 new issues → 5 told plus "and 3 more".
3. The user's own new issue → not told.
4. `gh` missing / not logged in → no notification, no error spam in the log every 3 minutes (once).
5. Two sessions in the same repository → one notification.

### Task 1: Go
**Files:** Create `github_watch.go`, `github_watch_test.go`; modify `session/storage.go` (Settings `GitHubWatch map[string]GitHubWatch \`json:"github_watch,omitempty"\``; type `GitHubWatch{Issues, Prs string; Reviews bool}` with `"all"|"mine"|""`), `app.go` (SettingsInfo field + mapping; start/stop the watcher beside the attention watcher).
- `func (a *App) SetGitHubWatch(repo string, watch GitHubWatch) error` (normalises; an empty watch removes the repository); `func (a *App) GitHubWatchStatus() GitHubWatchStatus{Available bool; Reason string}`.
- Watcher: `githubWatchInterval = 3 * time.Minute` (var for tests); per tick, per watched repository and kind, ask newest items (issues: `repos/<r>/issues?state=all&sort=created&direction=desc&per_page=30`, skipping `pull_request` entries; PRs: `repos/<r>/pulls?state=all&sort=created&direction=desc&per_page=30`; "mine": filter by assignee == viewer or the body/title mentioning `@viewer`; reviews: `search/issues?q=is:pr+is:open+review-requested:@me+repo:<r>`), skip author == viewer; marks (highest number per repo+kind; seen review PR numbers) persisted in `<configDir>/github_watch_state.json`; baseline silent for a repository/kind without a mark; cap 5 + "and N more".
- Emits `github:new-item` with `{repo, kind, number, title, url, more}`; desktop: title "New issue #N · owner/name", body the title (Hungarian when `settings.Language == "hu"`, as `sendAttentionNotification` does).
- [ ] Tests first (fake `runGh`, temp config dir, fake clock/emit/deliver seams): `TestFirstCheckIsSilent`, `TestANewIssueIsToldOnce`, `TestOwnIssuesAreNotTold`, `TestMineOnlyTellsAssignedOrMentioned`, `TestAfterAPauseAtMostFiveAndTheRest`, `TestPullRequestsAndReviewRequests`, `TestNoGhNoNotificationAndOneLog`, `TestDesktopFollowsTheSwitch`, `TestOneNotificationPerRepository` → FAIL → implement → PASS; `go test -race -count=1 ./...`.

### Task 2: Frontend
**Files:** modify the tab's GitHub buttons/counts in `MainPanel.svelte` (or the component they live in) — a 🔔 control opening a small menu for the shown repository (issues: off/all/mine; PRs: off/all/mine; review requests on/off); `SettingsDialog.svelte` (a list of watched repositories with the same controls and remove; the status reason when unavailable); a toast for `github:new-item` (existing `Toast.svelte`/`toastSlots.ts`) with Open (open the item in the GitHub reader on a tab of that repository via the existing reader event/path, else `BrowserOpenURL(url)`) and dismiss; `stores/settings.ts`; 20 locales. Pure helpers in `frontend/src/lib/utils/githubWatch.ts` (`normalWatch`, `watchLabel`, `toastText`) with `frontend/tests/githubWatch.test.mjs`.
- [ ] Tests first for the helpers and source-level wiring (event listened and removed on destroy; the toggle calls `SetGitHubWatch` with the shown repository) → FAIL → implement → PASS; `npm run check` 0 errors, `npm test` green.
