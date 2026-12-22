# GitHub Notification List Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans. Steps use checkbox (`- [ ]`) syntax.

**Goal:** Sticky toasts and a persisted header list of GitHub notifications with unread count.
**Spec:** `docs/superpowers/specs/2026-12-21-github-issue-notifications-design.md` (Addendum).

## Global Constraints
- Store: `<configDir>/github_notifications.json`, newest 100, atomic write, cross-process file lock (`session.WithCrossProcessFileLock`), 0600; never a secret.
- Recording happens in the backend when the watcher tells an item (`githubWatcher.tell`), before emitting.
- New strings in all 20 locales; bindings only additions; tests never touch ~/.config, tmux or real gh.

## Review Focus
1. Two app processes telling/marking at once → no lost entries, read flags kept.
2. 101st entry drops the oldest; unread count stays right.
3. A burst item with `more` keeps its "and N more" text in the list.
4. The header bell is hidden with no watches and nothing unread; shown otherwise.
5. Toasts: the 4th shows "+1 more"; "Close all" clears them; none closes by itself.

### Task 1: Go
**Files:** create `github_notifications.go`, `github_notifications_test.go`; modify `github_watch.go` (tell records), `session/github_watch.go` (path helper `GitHubNotificationsPath()`).
- `type GitHubNotice struct { ID string; Repo, Kind string; Number int; Title, URL string; More int; MoreAtLeast bool; At string; Read bool }` (json lower camel).
- `func (a *App) ListGitHubNotifications() ([]GitHubNotice, error)` (newest first), `MarkGitHubNotificationRead(id string) error`, `MarkAllGitHubNotificationsRead() error`.
- The `github:new-item` event payload gains `id` so the toast and the list agree; a separate `github:notices-changed` event after any change.
- [ ] Tests first: `TestToldItemsAreRecorded`, `TestNoticesKeepTheNewestHundred`, `TestMarkReadAndMarkAll`, `TestTwoProcessesRecordAtOnce`, `TestBurstKeepsMore` → FAIL → implement → PASS.

### Task 2: Frontend
**Files:** `GitHubWatchToasts.svelte` (sticky: no duration; max 3 + "+N more" + "Close all"; Open marks read), a new `GitHubNotificationsBell.svelte` in the app header (find the header component; unread badge; dropdown list newest first with relative time; click = the toast's Open path + mark read; "Mark all read"; refresh on `github:notices-changed`; hidden per Review Focus 4), stores as needed, 20 locales; tests (node: helpers for unread count, visible slice, "+N more"; source wiring) first.
- [ ] `npm run check` 0 errors, `npm test`, `npx playwright test` all pass.
