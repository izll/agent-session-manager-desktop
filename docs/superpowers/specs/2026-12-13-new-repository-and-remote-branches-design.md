# New folder and repository with a session; remote branches in the history

Two requests of the owner (2026-12-13), designed together because both are about the
session's git repository. Desktop app only.

## Intent
1. **A new session can come with a new repository, as in T3 Code.** Today the New Session
   dialog only takes a folder that already exists; a project started from nothing needs a
   terminal first (`mkdir`, `git init`, a first commit, `gh repo create`). The owner wants
   that in the dialog: a name, and the rest done — including, if asked, the repository on
   GitHub. T3 Code's own flow (read from its source, `ManagedProjectFolders.ts`,
   `useNewProject.ts`, `GitActionsControl.tsx`) is the model.
2. **The commit history shows the remote's branches too.** Today its branch list has the
   local branches only (`refs/heads/`), though `git log origin/x` would show any of them.

## Goals
- New Session: create a new folder by name under a base folder, with a git repository, a
  README and a first commit; optionally published to GitHub.
- New Session with an existing folder that is in no repository: optionally make one.
- A "Publish to GitHub…" for a session's repository that has no remote yet — the retry when
  publishing failed at creation, and the way for repositories made earlier.
- History: remote branches listed, readable like a local one; fetched on request.

## Non-goals
- Providers other than GitHub (only `gh` is set up; T3's GitLab, Gitea… later).
- Cloning, checkout of a remote branch, making a local branch from one.
- Sessions on a server (no new folder, no init, no publish there): local sessions only.
- The IDE plugin's API and the phone page: not in this round.

## Anti-goals
- Nothing pushed, committed or made public without the user having ticked it. Private is
  the default visibility.
- No fetch the user did not ask for (it is network, and may ask for a password or key).
- A failure at a later step never undoes or loses an earlier one: the folder and the
  session stay, and the dialog says what did not happen and how to do it later.
- A git command never waits for a password in the background.

## Approaches
- **A — T3 Code's whole flow** (picked by the owner): new folder + init + README + first
  commit + optional publish in the New Session dialog; init (+ publish) for an existing
  folder without a repository; "Publish to GitHub…" later from the branch badge menu.
- **B — existing folders only**: init and publish switches, no new folder. Less work, but
  leaves out the part that makes it one step: giving a name and getting a project.
- For the history there was one sensible way: list `refs/remotes/` beside `refs/heads/`,
  fetch on a button.

## Design

### New Session dialog
```
Folder:  (•) Existing  [/home/me/NetBeansProjects/…   ] [Browse]
         ( ) New       name [my-project  ]  in: [~/NetBeansProjects ▾]
[x] Create a git repository (README + first commit)
    [x] Publish to GitHub   izll ▾ / my-project      (•) private ( ) public
```
- **New folder:** name (default: the session's name as typed) and a base folder, remembered
  in the settings (default: the parent of the folder used last, else the home folder). The
  dialog shows the path it will make. The folder must not exist (an existing one is refused
  before anything is made). The name may not contain a path separator or be `.`/`..`.
- **Create a git repository** is shown only when the folder is in no repository (as today's
  worktree option asks `RepositoryRootOf`): on by default for a new folder, off for an
  existing one.
  - New folder: `git init --initial-branch=<init.defaultBranch, else main>`, a `README.md`
    (`# <name>`), `git add README.md`, `git commit -m "Initial commit"`.
  - Existing folder: `git init` only — nothing committed (as T3 Code: what is in a folder
    is the user's to commit).
  - No git name/email: the repository is made, the commit is not; the dialog says so in
    words (as T3: "Git has no name or email on this machine…").
  - *(My call)* The commit follows the user's own git configuration: signed if they sign,
    their hooks run. It runs without a terminal and under a time limit (60 s), so it cannot
    hang the dialog; a GUI pinentry of theirs may still ask. A commit that fails or times out
    is reported like the missing name, never retried without signing.
- **Publish to GitHub** is shown under it when `gh` is installed and logged in; else
  disabled with the reason. Owner: the user and the organisations `gh` lists (`gh api
  user`, `gh api user/orgs`), the user first. Name: the folder's name, editable. Visibility:
  private (default) or public.
  `gh repo create <owner>/<name> --private|--public --source <folder> --remote origin`, with
  `--push` when there is a commit to push. Without one (an existing folder, or the commit
  failed): made and set as remote, nothing pushed — and said so.
- **Order:** folder → repository → commit → publish → the session is made and started as
  today (agent, group, resume…). A failure stops the git steps after it, never the session:
  it is made in the folder anyway, and a notice says what was done and what was not, with
  "Publish to GitHub…" named as the way to finish.
- **Server sessions:** the whole block is hidden.

### Publish to GitHub… (branch badge menu)
- Shown for a local session's repository that has no remote.
- The same three fields (owner, name, visibility), then the same `gh repo create`, pushing
  the current branch if it has commits. The badge refreshes after.

### Remote branches in the commit history
- *(My call)* A call of its own, used by the history dialog only:
  `ListGitRemoteBranches(sessionID, windowIdx, expectedRoot)`. `ListGitBranches` — shared
  with the branch badge's dropdown, fast and cached — stays as it is.
- It answers `{branches: [{remote, name, hash, committed}], fetchedAt}` from `refs/remotes/`,
  `name` as `origin/feature`. Left out: `<remote>/HEAD` only. *(My call)* A remote branch a
  local one tracks **is** listed: `origin/main` is where the commits a fetch brought in (the
  local row's ↓) can be read. Up to 200, the newest first. `fetchedAt`: the modification time
  of `.git/FETCH_HEAD`, "" when never fetched. Not cached.
- The dialog lists them under the local ones, under a "Remote" heading, grouped by remote.
  A remote branch clicked loads its commits through today's `GetGitHistory(branch =
  "origin/feature")` — files and diffs as for a local one.
- The heading has **Refresh from remote**: new `FetchGitRemotes` → `git fetch --all --prune`
  with `GIT_TERMINAL_PROMPT=0` and SSH in batch mode (the existing `networkGitEnv`), a 60 s
  limit; per-remote failure in words. Both lists are read again after it, the badge's cache
  dropped. Beside it: "last fetched …" from `fetchedAt`.
- Only for local sessions, like today's list.

## Constraints
- New UI text in all 20 languages; Wails bindings regenerated and normalised; tests never
  touch the user's tmux, config or GitHub (gh behind the existing `runGh` seam, git in temp
  repositories).
- Every new git/gh argument that comes from the user goes after `--end-of-options` / is
  validated (names, owners) as the history does with branch names.

## Calls made in writing this (for the owner to check)
- Tracked remote branches are listed too (`origin/main`), so incoming commits can be read.
- The first commit keeps the user's signing and hooks; failing, it is reported, not forced.
- The badge's own branch dropdown is unchanged; remote branches are the history's only.
- The default GitHub name is the folder's, with spaces and accents made safe (`új projekt`
  → `uj-projekt`); the push that fails after the repository was made is finished with the
  push the badge already has.

## Left to the builder
- Component structure of the dialog, the publish dialog's look, the badge menu's wording.
- Where the remembered base folder lives in the settings, and its key name.
- How the progress of the steps is shown while they run.
