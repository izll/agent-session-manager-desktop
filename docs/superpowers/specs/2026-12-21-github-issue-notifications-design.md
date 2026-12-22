# Notifications of new GitHub issues

The owner's request (2026-12-21): be told — in the app and on the desktop — when a new
issue arrives, set per session, per repository or per tab, "find a good solution".

## Decision
- **Subscriptions are per repository**; an issue belongs to a repository, and several
  sessions or tabs working in one repository must not each notify about the same issue.
- **Set where one works:** from a tab's GitHub buttons/counts (the repository that tab
  shows); every tab of that repository shows the same setting. Settings list every
  watched repository, to change or remove.
- **Channels:** an in-app toast and a desktop notification (owner's choice; no phone
  push). The desktop one follows the existing "desktop notifications" switch.

## Design
- Per repository (case-insensitive `owner/name`): `issues` = `"all"` (every new issue)
  or `"mine"` (assigned to me or mentioning me, whenever it became so) or off; `prs` (new pull requests, same
  choice); `reviews` (a review requested from me); `own` (my own issues/PRs too). **App-wide**, not per project:
  kept in `<configDir>/github_watch.json` beside the watcher's state, so a repository
  is told about whichever project is open. (An early build kept them in the active
  project's settings as `github_watch`; the first read moves them over, once.) A
  change sends only the field clicked (`SetGitHubWatchField`), merged into what is on
  disk under a file lock, then the interface reads the subscriptions back: another
  window's change is not undone by a stale copy.
- **Watcher** in the backend (runs whether the window is focused or not, also
  headless), every 3 minutes, for watched repositories only, through `gh` (the
  existing `runGh` seam, `networkGitEnv`, no prompt, a time limit).
- **What counts as new:**
  - `"all"`: per repository and kind, the highest number already seen is persisted.
    The look pages back (100 a page, at most 3 pages) until it passes that mark; if it
    does not get there, the count is a floor: "and N+ more".
  - `"mine"`: two searches per kind, `assignee:@me` and `mentions:@me` (open ones, of
    the repository), not one `involves:@me`, which would also take in what I opened or
    only commented on. The numbers already told are persisted per repository and kind
    (the newest 500), so an issue assigned to me or mentioning me later is told then.
  - The first check of a newly watched repository or kind is silent (baseline). After
    a restart the persisted state is used, so what came while the app was closed is
    told — at most 5 per repository and kind, then one "and N more". The user's own
    issues/PRs are not told unless the repository's `own` switch ("own items too",
    off by default) is on; then they are told like anyone else's, in `"all"` and in
    `"mine"` alike (in `"mine"` an own item must still be assigned to / mention the
    user). Review requests are not affected. Each item is told once.
  - Every window of the app is its own process and runs the watcher, on one state
    file: compare-and-save is under a file lock, so a second window does not tell it
    again; a subscription change counts up a per-repository epoch in that file, and a
    look begun before it keeps nothing of that repository.
- **Toast:** "New issue #123 in owner/name: <title>" with **Open** (opens it in the
  GitHub reader on a tab of that repository; if none is open, on github.com) and
  dismiss. The reader opens it once and says so, and the request is let go of; one
  older than a minute is not opened at all. **Desktop:** the same title and text.
- `gh` missing or not logged in: no notifications; the watch settings say why.

## Non-goals
- Phone push; comments on existing issues; providers other than GitHub.

## Calls made (for the owner to check)
- 3-minute interval; at most 5 items per repository and kind after a pause.
- Issues opened while the app was closed are told on the next start.
- Own issues and PRs are not told by default; a per-repository "own items too"
  switch tells them as well.

## Addendum (2026-12-21): notifications stay visible
The owner missed the 20-second toast. Chosen (B):
- **Toasts stay** until opened or closed. At most 3 on screen; beyond that one line
  "+N more" and "Close all".
- **A notification list in the header:** a 🔔 with the unread count, shown while at
  least one repository is watched or something is unread. It opens the latest
  notifications (kind, repo, number, title, when); clicking one opens it as the toast's
  Open does and marks it read; "Mark all read". The list is the backend's: every item
  the watcher tells is recorded in `<configDir>/github_notifications.json` (app-wide,
  newest 100, file-locked like the watcher's state), so it survives restarts and
  covers what came while no window was open.
