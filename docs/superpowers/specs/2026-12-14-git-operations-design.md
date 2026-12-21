# Git operations in the app: commit, branches, stash, merge

The owner's request (2026-12-03, settled 2026-12-14): manage the session's repository
from the app — commit, switch branches, stash, merge "and the like" — instead of a
terminal. Today the app can push, pull, revert files and hunks, and read history.

## Intent
The agent changes files; the owner reviews them in the Diff view and wants to act on
them where they are: commit what is good, put work aside, move between branches,
bring a branch in. Each of these today means opening a shell in the tab.

## Goals
- **Commit** selected files from the Diff view, with a message; optionally push after.
- **Switch branch** and **create a branch** from the branch badge's list; a remote
  branch from the history's Remote section can be checked out as a local one.
- **Stash**: save (with untracked files), list, apply, pop, drop.
- **Merge** another branch into the current one, from the commit history.
- **While an agent works in that repository, nothing that rewrites its files runs.**

## Non-goals
- Rebase, cherry-pick, reset, tags, interactive staging of hunks, amending.
- Resolving merge conflicts in the app (it shows them; the agent or the user fixes).
- Sessions on a server (as push and pull today).

## Anti-goals
- An agent's work changed under it: switch, merge, stash save/apply/pop are refused
  while any agent tab working in the same repository is busy — with the reason.
- Losing work silently: a switch that git refuses for local changes is told, with
  "stash and switch" offered — never forced. Dropping a stash asks first.
- A git command waiting for a password or an editor in the background.

## Approaches
- **Actions where the thing already is** (picked): commit in the Diff view, branches
  in the badge, merge in the history, stash from the badge menu.
- A separate "Source control" panel like VS Code's: one place, but a new view to learn
  beside the Diff and the history that already show the same things.
- Agent busy (owner's choice): **refuse** switch/merge while busy (not warn, not ignore).

## Design

### Common
- Local sessions only; one git operation at a time per app (the push/pull slot,
  `beginGitSync`), so a merge never runs beside a pull.
- Commands run with stdin closed, `GIT_TERMINAL_PROMPT=0`, `GIT_EDITOR=true`,
  `GIT_MERGE_AUTOEDIT=no`, and a time limit (commit 60 s — hooks may run; others 30 s).
- **Busy guard** (backend, authoritative): an operation that rewrites the working tree
  — switch, create-and-switch, merge, merge abort, stash save/apply/pop — is refused
  when any agent tab working in the same repository work tree is **busy or waiting**
  (an agent stopped at a permission prompt is in the middle of its task). The refusal
  names the session(s)/tab(s) and the state. Commit and stash list/drop are never
  refused for this.
  - *Reach:* every session of this app whose tab's working directory is in that work
    tree, **in any project** — not only the active project the sweep covers. Their
    state is read fresh at the moment of the operation (one screen read per such
    running tab), not from the 3 s snapshot. The TUI's sessions are not covered.
  - *Unknown state:* a stopped tab (no tmux window) does not count. A running tab
    whose state cannot be read refuses the operation ("could not check whether …
    is working") — the guard errs on the side of the agent's work.
- **Merge in progress** (after "Leave it", or one the agent started): switch, new
  branch and stash save/apply/pop are refused with "finish or abort the merge first".
- After any operation the badge's cache, the branch list and the open Diff/history
  are refreshed.

### Commit (Diff view, "Uncommitted" mode)
- Each file row gets a checkbox, all ticked by default; a message box and two
  buttons: **Commit** and **Commit and push**. Disabled with an empty message or no
  file ticked.
- Only the ticked files are committed: untracked ones are added, then
  `git commit --only -m <message> -- <paths>`; anything the user staged elsewhere
  stays staged, uncommitted.
- The user's signing and hooks apply; a failure (hook, signing, identity) is shown in
  git's words; the index is left as it was before the attempt.
- During a merge in progress: the checkboxes go, and the button becomes **Commit
  merge** (a full commit concluding it), enabled only when no file is still
  conflicted.
- **Commit and push**: commits, then — if the branch tracks a remote and is not
  behind it — pushes as today's push does. Otherwise (no upstream, behind, diverged,
  or the push refused) the commit stays and today's push/pull panel opens on the
  current state, with "Committed; not pushed: <reason>".

### Branches (badge list)
- A local branch row clicked → `git switch <branch>`. A **New branch** field at the
  list's foot → `git switch -c <name>` from the current commit (name validated as a
  ref with `git check-ref-format --branch`).
- git refusing for local changes → the message, and **Stash and switch** (stash with
  untracked files, message "asmgr: before switching to <branch>", then switch). The
  stash is not popped back automatically; the result says it is there.
- History Remote section: **Check out** on a remote branch → `git switch --track
  <remote>/<name>`; refused if a local branch of that name exists (then that one is
  offered).

### Stash (badge menu → "Stashes…" dialog)
- **Save**: optional message; includes untracked files. **List**: message, branch,
  age. **Apply**, **Pop**, **Drop** per row; Drop confirms first. Conflicts on
  apply/pop → git's message; the stash is kept (git keeps it on a failed pop).

### Merge (commit history, branch rows)
- On a branch row other than the current: **Merge into <current>** →
  `git merge --no-edit <branch>` (a remote branch too). A fast-forward is fine.
- Conflicts → the dialog lists the conflicted files, and offers **Abort merge**
  (`git merge --abort`) or **Leave it** (for the agent or the user to resolve).
  While a merge is in progress the badge shows it, with Abort.

## Constraints
- New UI text in all 20 languages; bindings regenerated and normalised.
- Tests in temp repositories only; the busy guard tested with a fake status source;
  never the user's tmux, config or repositories.
- Every user-given branch name or stash reference validated or put after
  `--end-of-options`.

## Calls made in writing this (for the owner to check)
- Stash save counts as rewriting files (it takes the changes out of the work tree), so
  it is refused while an agent works; only commit and the stash list/drop are always
  allowed. (This corrects what was said in the conversation.)
- The guard covers every session working in the same repository work tree, not only
  the tab the action was started from — another session's agent in the same folder
  is as much affected.
- "Stash and switch" leaves the stash for the user to apply; it is not popped back.
- Conflicts are shown and can be aborted, not resolved in the app.

- Waiting counts as working for the guard: a forgotten permission prompt blocks
  switching until it is answered or the agent stopped.
- The guard reaches sessions of every project of this app, read fresh; not the TUI's.
- A tab whose state cannot be read blocks the operation, with the reason.
- During a merge: commit becomes "Commit merge"; switch and stash wait for it to be
  finished or aborted; aborting is guarded like the merge itself.
- "Commit and push" that cannot push leaves the commit and opens the push/pull panel.

## Left to the builder
- Component structure, the exact look of checkboxes, buttons and the stash dialog.
- How the busy state is read for the guard (the sweep's latest per-tab activity).
