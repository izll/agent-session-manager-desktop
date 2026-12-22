# Changelog

Notable changes to Agent Session Manager Desktop, newest first.

Entries describe what changed for someone using the app. Internal refactoring,
test and CI work is left out unless it changed behaviour. Dates are release
dates; the format follows [Keep a Changelog](https://keepachangelog.com).

## 1.1.35 — 2026-12-22

### Added

- **Git from the app.** In the Diff view, tick the files and commit them — and push, if
  the branch is up to date with its remote; during a merge, conclude it. The branch badge
  switches branches with a click, makes new ones, and keeps your stashes (save, apply,
  pop, drop); when local changes stand in the way of a switch it offers to stash them
  first. The commit history merges a branch into the current one and checks out a remote
  one. None of what rewrites the files runs while an agent of any session works, or waits
  for you, anywhere in that repository.
- **A new session with a new project.** The New Session dialog can make the folder by
  name, with a git repository, a README and a first commit, and publish it to GitHub —
  private by default. A folder in no repository can be made one. "Publish to GitHub…" in
  the branch menu does it later for a repository with no remote.
- **The remote's branches in the commit history,** under the local ones, with "Refresh
  from remote" to fetch them.
- **Told of new GitHub issues, pull requests and review requests.** Turn it on per
  repository with the bell beside a tab's GitHub buttons: every new one, or only those
  assigned to you or mentioning you, and your own too if you like. It comes as a desktop
  notification and as a note in the window that stays until you open or close it; the
  bell in the header keeps the last hundred, unread counted. It is checked every three
  minutes in the background, and what came while the app was closed is told on the next
  start.
- **Pinned passwords, and an order for the rest.** Pin the passwords you use most — from
  any source — and set their order in the password manager; they come first when one is
  inserted. The others follow alphabetically, by most recent or most frequent use, or by
  source in an order you choose.
- **Several stopped tabs started at once.** Start asks whether only this tab or which
  ones, when a session has more than one stopped.
- **The reasoning effort in colour** beside the model in the status bar, from low to max.
  Gemini and Cursor tabs show their model too, Cursor's with its effort.
- **More of the window for an IDE plugin:** sessions and tabs made with every option,
  changes, branches, GitHub counts, the history search, statistics, commands,
  checkpoints, background agents, tasks, and the terminals of tabs on servers.

### Fixed

- **New Gemini tabs could not be resumed:** Gemini has saved its chats in a new format
  since September, which the app did not recognise.
- A background agent's session lost the group it had been put in.
- Notes in the window could be hard to read, with what was behind them showing through,
  and could cover the header's buttons.
- Updated DOMPurify, for a security advisory.

## 1.1.34 — 2026-12-03

### Added

- **The sessions, for an IDE.** The app serves a local interface an IDE plugin can use:
  the open project's sessions and what they are doing, their terminals, starting and
  stopping them, notes, changes and usage. Only this computer can reach it, and only with
  a token made anew at every start, kept in a file only you can read. What is changed from
  an IDE shows in the window at once.
- **Serving an IDE without the window.** `asmgr-desktop --serve --no-mobile` serves an IDE
  alone, without the phone page. A window opened while it runs takes over from it.

### Fixed

- **Deleted files were missing from the uncommitted changes,** and moved ones were shown
  as new. Both are shown as what they are, in the list and opened.
- **Reverting a moved file deleted the new one and did not bring the old one back.** It
  goes back where it was. A file removed with `git rm` is restored — reverting it did
  nothing — and one only taken out of the index is no longer deleted from the disk.
- Undoing a single block of a moved file moved the whole file back.
- `--serve` crashed at once where there is no display: over SSH, or run as a service.
- A long prompt sent to an agent, or one starting with a dash or ending in a semicolon,
  could be refused or cut.

## 1.1.33 — 2026-12-02

### Added

- **What is not pushed yet.** The commit history's branch list says, for every branch,
  how many of its commits are not pushed (↑), how many new ones wait on the remote (↓),
  and when its remote branch was deleted. A branch that tracks none is counted against
  every remote.
- **The effort beside the model.** The status bar shows the reasoning effort the tab's
  agent answers with next to its model — `Opus 5.5 | high` — read from its log, and at
  once after `/effort`. Claude and Codex; can be turned off in Settings → Agents.
- **Comments on the diff, sent to the agent.** A "+" beside a line of the diff opens a
  comment; the comments are kept per tab and folder until sent, then go to the tab's
  agent as one message — each with its file, line and code. Under its line in the hunk
  view; above the list in the whole-file view.

### Fixed

- **Codex's model was often missing from the status bar.** Codex names its model only
  at a turn's start, and a long turn pushed that line out of the part of the log that was
  read. The log is now read through once, then only what is added.
- A `/model` switch logged with the terminal's bold codes showed them in the model's name.

## 1.1.32 — 2026-12-02

### Added

- **Each repository counts as you choose.** "Count here", at the top of the pull
  request and issue lists, keeps for that repository — in every session — whether
  its counts and its list are all open ones or your own: a repository you own in
  full, the others only yours. A session summed up in its row counts each of its
  repositories by its own choice. Settings → General → Git lists the repositories
  counted otherwise, each with a way back to the settings for every repository.
- **The repositories near a tab, one pick away.** The pull request and issue lists
  can be turned to any GitHub repository near the tab: the one its diff shows, the
  tab's own, its linked folders', and the checkouts right under the tab's folder —
  one level, never deeper. A folder holding several repositories gets the views even
  with none chosen for its diff.

### Fixed

- **A session in a folder of several repositories** showed no pull requests or
  issues even with one of them chosen for its diff: they now come from the folder
  the diff shows, as its history does.

## 1.1.31 — 2026-12-01

### Added

- **Your own, and the reviews asked of you.** The open counts can count only your
  own: issues assigned to you, pull requests you opened (Settings → General → Git).
  Beside the pull requests, a blue mark says how many are waiting for your review —
  in the view bar, on the buttons and in the session list. All read in one asking
  per repository, so switching what is counted is instant.
- **A list that agrees with its count.** The pull request and issue lists open on
  what the count beside them counts, and can be turned to all, your own, or those
  waiting for your review, together with a search of your own.

## 1.1.30 — 2026-12-01

### Added

- **Pull requests and issues, read in the app.** A tab whose repository is on GitHub
  gets two more views in the view bar, Pull requests and Issues: a list with a state
  filter and GitHub search, and beside it the description, the comments and reviews
  in time order, a pull request's branch, review verdict and checks, and its files,
  each with its own diff. Links open in your browser. Read only, through your own
  `gh` login; a missing or logged-out `gh` is said plainly. In Settings → General →
  Git they can be two buttons on the right of the view bar instead, opening a window.
- **Open counts.** Beside the two views or buttons, how many pull requests and issues
  are open; brought up to date whenever a list is loaded. Open issues are
  highlighted (can be turned off), and the counts can be hidden altogether.
- **Counts in the session list.** From a session's menu, its open pull requests and
  issues can show in each tab's row, or summed up in the session's own row — each
  repository once, for a session working in several. Settings → General → Git sets
  this for every session that does not choose for itself.
- **Worktrees in the diff.** The diff's folder menu lists the repository's other
  worktrees, each with its branch: one click shows that worktree's changes. The
  folder chip says when there is more than one.

### Fixed

- **The diff's folder menu showed nowhere.** It opened below the page, out of sight,
  so choosing another folder for the diff did nothing visible.

## 1.1.29 — 2026-11-30

### Added

- **The model in the status bar.** The status bar's right corner shows the model the
  tab's agent answers with, read from its own conversation log: the last answer's
  model, or one chosen with `/model` since — shown at once, with a dashed outline
  until its first answer. It follows `/resume` to the conversation the agent is
  really on, and leaves out spawned agents' answers, which can use another model.
  Highlighted by default in the model family's colour (Opus amber, Fable violet,
  Sonnet blue, Haiku green, GPT teal); plain or hidden in Settings → Agents → View
  bar and status bar. Claude and Codex, on this computer.

### Changed

- **Settings are where you would look for them.** The usage rings moved to the
  Agents tab, the view bar and status bar switches got sections of their own on the
  Terminal and Agents tabs, and the external editor is no longer filed under
  notifications.

## 1.1.28 — 2026-11-29

### Added

- **Stop the sessions on quitting, as a restart would.** Quitting with sessions
  running on this computer asks what to do with them: stop them and quit, quit and
  leave them running, or cancel — and the answer can be remembered (Settings → On
  quitting). Stopped ones come back exactly as after a restart: the next launch
  offers to reopen them, with the tabs that were running. Sessions on servers keep
  running, and so do the projects another window has open.
- **Tidy copied text.** Claude Code and Codex wrap their own output at the pane's
  width with real line breaks and put a margin in front of every line, so a copied
  answer used to arrive broken into screen-wide lines with spaces in front. Copying
  now joins those lines and removes the margin, keeping lists, headings, code
  indentation and frames as they are. It applies to the agents that wrap their own
  output — Claude and Codex by default — and can be switched off or chosen per agent
  in Settings; a terminal tab's text is copied as it is.

### Changed

- **Every way of closing asks once.** The title bar's button, Alt+F4 and the window
  manager now all ask before quitting. With sessions running, the question about
  them is the confirmation; there is no second window to answer.

### Fixed

- **Much less CPU on a computer without 3D acceleration**, such as a virtual machine.
  The app drew through a software imitation of a graphics card, which took several
  cores; it now draws in software directly where nothing can render. Measured on a
  Hyper-V machine at rest: from more than a core to a third of one.
- **A finished Claude turn no longer shows as working** while a spawned agent waits on
  a background shell, as newer Claude Code versions show it.

## 1.1.27 — 2026-11-13

### Added

- **Linked folders.** A tab can keep other folders beside its own. The first
  button on the right of the view bar opens them in a window of their own, which
  can be maximised: each folder's diff, its files, which can be edited there, and
  its commit history. "Show in files" from that diff opens the file in the same
  window. Unsaved edits are asked about before the window closes or switches
  away. Folders on this computer only for now.
- **A diff folder for every tab.** A tab working in a folder of its own can now
  choose another folder for its diff too, where before only the session's tabs
  could. The diff's folder menu also offers the tab's linked folders.
- **A warning when one Claude conversation runs in two places.** Every restart of
  the multiplexer used to resume such a conversation in both tabs, each writing
  its own idea of the history. A warning stays until it is closed, a desktop
  notification goes out when those are on, and each affected tab shows a ⚠ whose
  tooltip names the other places. Not on Windows.
- **A frozen-looking tab says why.** A pane in tmux's scroll mode shows a still
  picture while its agent goes on working. Switching to a tab now ends that mode
  when it is at the bottom, where it keeps nothing; scrolled back, a badge in the
  corner says the output is paused, and clicking it returns to the live output.
- **Groundwork for using the app from a phone**, over Tailscale: Settings →
  Mobile access turns on a server that only listens on this computer, pairs a
  phone by QR code, lists and revokes paired devices, and checks the Tailscale
  setup step by step with a guide to copy commands from. `asmgr-desktop --serve`
  runs it without a window. The phone itself only gets as far as pairing in this
  version; the views to use it come next.
- **Tab names on hover**, for when many tabs cut them short.

### Changed

- **A command run "in the background" opens no tab at all.** It runs hidden, on the
  machine and in the folder of the tab it was picked from, in your own shell with
  its startup files, and you hear of it only when it fails: a notice with its name,
  exit code and last lines. It gets no input, so a question it asks fails it rather
  than leaving it waiting, and a folder that no longer exists is a failure too, not
  a reason to run in your home folder. On Windows it still gets a tab. Suggested
  commands that start a server (npm dev and start, bootRun, docker compose up,
  Tomcat) now run in a new tab, where they can be watched and stopped; so do
  commands saved with the old "in background" setting.
- **A terminal tab's output counts as activity** in the session list's ordering, so a
  session worked in through its shells no longer sinks down the list.
- **The buttons on the right of the view bar are icons**, with what they do in their
  tooltips, and **dialog headers are lower**.

### Fixed

- **The app does much less at rest with many tabs.** The session list read every tab
  from scratch every second; it now reads again only a tab whose screen can have
  changed. Measured with few agents at work: the multiplexer went from 18% CPU to 1%.
- **The status bar shows the new conversation after /resume** at once, instead of
  after a restart of the app.

## 1.1.26 — 2026-11-02

### Added

- **A password picker.** Ctrl+Shift+E or the key button types a saved password
  into the tab in front of you. Passwords can come from the app's own list,
  kept in the system keyring, from a KeePassXC database, from Bitwarden, or from
  any other tool that has a command line. The interface only ever holds names,
  Enter is pressed only if you ask for it, and a tab running an agent warns
  first, since an agent passes on what it reads to its model provider. Opened
  vaults lock themselves after 15 minutes without use.
- **Several Bitwarden accounts, including servers you run yourself.** Each server
  is an entry of its own with its own login. A button opens a terminal tab for
  logging in, which also takes care of the second factor, and closes it when
  done. The `bw` inside the Bitwarden desktop Flatpak is found on its own.
- **Other password managers by two commands**, one that lists names and one that
  prints a password, with ready-made entries for gopass, rbw and LastPass. They
  run on this computer without a shell, and an entry's name can never become part
  of a command. Those ready-made entries follow the tools' documentation and have
  not been tried against the real tools yet.
- **Token use per session, across machines.** A view adds up what each session,
  tab and model used on this computer and on the servers you choose, with search,
  and shows background agents under the tab they came from.
- **Browse for the key file** when setting up a server.

### Changed

- **A command run "in a new tab, in the background" closes its tab when it ends**,
  on its own or by Ctrl+C, instead of leaving another shell behind each time. A
  command that fails keeps its tab, so the reason can be read. It runs in a shell of
  its own, so aliases and functions from your shell's startup files are not known
  to it. Tabs left over from before stay until you close them.

### Fixed

- **An installed app can set up a server.** The packages never included the helper
  that gets installed on a server, so this only worked when running from source.
- **A stopped tab no longer takes over another session's conversation.** A pane
  whose program has exited keeps reporting its old process number, which the system
  later gives to something else, and a stopped tab could store the conversation of
  an agent in another session, and resume it by mistake.
- **A background agent counts as busy only while its clock is moving.** One waiting
  on its own background work kept its tab marked busy for hours.

## 1.1.25 — 2026-10-31

### Changed

- **The macOS build needs macOS 15 (Sequoia) or later**, up from macOS 14.
  GitHub is retiring the macOS 14 machines it was built on, and the audio
  library it bundles comes built for the system it is built on.

### Fixed

- **A session started out of view no longer fills its scrollback at 80
  columns.** Sessions reopened at launch, and sessions and tabs started in
  the background, began at the terminal's default 80x24 until a terminal
  opened on them — and Claude Code, reprinting the conversation as it
  resumed, laid it all out that narrow. They now start at the size of the
  app's terminal, remembered between runs for the reopen at launch.
- **Opening a terminal no longer squeezes the pane for a moment.** Each
  fresh attach — after a launch, a reload or a tab restart — took the pane
  to 80 columns for up to half a second, and whatever the agent drew then
  stayed in the scrollback wrapped at that width.

## 1.1.24 — 2026-10-26

### Added

- **Reorder the view bar** — terminal, notes, tasks, diff, files — in
  Settings for every tab, or from a tab's menu for that tab alone, which
  can go back to the global order at any time. The views can also be
  dragged in the bar; the drag asks whether the new order is for every tab
  or this one, and the answer can be remembered (Settings → "Dragging in the
  view bar").
- **Delete a file in the Files view**, with a confirmation and ten seconds
  to undo — from the toolbar, or with Delete on a row of the tree. The
  undo never overwrites a file that took the name in the meantime.
- **Choose where a saved command runs**: in this tab, in a new tab you are
  switched to, or in a new tab left in the background.
- **Build commands offered from the project's files.** The command manager
  reads the tab's folder and offers the Gradle tasks, Maven phases and
  server plugin, npm scripts and Make targets really defined there. Adding
  one saves it for editing; nothing runs by itself.
- **Commands kept with one project.** A command can belong to the active
  project instead of the shared list, so a project's build commands are not
  offered in every other one. Suggested build commands go there by default.
- **A tab can be the home of a build or server command**, with ▶ and ■ in
  the tab bar to start and stop it (right-click the tab → "Run a command
  here"). An amber ▶ means the last run exited with an error. Stopping asks
  first, then sends Ctrl+C and ends the process only if it ignores that.
- **Quitting names the commands still running**, and says that they go on
  running after the app closes, as the sessions do.

### Fixed

- **A Claude tab with background agents at work shows as busy again.**
  Claude Code 2.1.310 no longer prints "Waiting for background agents"; the
  agents are listed under its status bar instead, which the app now reads.
  Installs that are not updated pick this up from the pattern file too.
- **Each Settings tab opens scrolled to its top**, instead of halfway down
  where the previous tab was left.
- **A tab whose name has a colon is read correctly** — it looked alive
  whatever its command was doing.
- Hungarian: "fülön" instead of "fülon" in the run-target labels.

## 1.1.23 — 2026-10-06

### Added

- **Markdown files open rendered in the Files view** — headings, tables,
  task lists, code — with a Source / Rendered switch that is remembered.
  Web links open in the browser, `#anchors` scroll to their heading, links
  to other files of the repository open them in the view, and the
  repository's own images are shown. HTML in a file cannot run.
- **Find in a rendered Markdown file** with Ctrl+F, the matches marked in
  the text. The Files view's find bar for source and edit is now the same
  bar as the diff's — field, counter, arrows, close button — with match
  case, regex and whole word as buttons, and replace in the edit view.
- **Choose the folder a session's diff shows** — a repository inside a
  folder that holds several — from the folder chip in the diff's header or
  from the session's menu. The default is still the session's folder; the
  commit history follows the choice, and a tab with a folder of its own,
  such as a worktree, keeps showing that.
- **Run a saved command in a terminal of its own, in the background**: it
  opens a tab named after the command, beside the one it was picked from,
  and runs it there without switching to it.

### Fixed

- **A task assigned to no tab is sent to the tab on screen.** It went to
  the session's first window instead — so a task sent while looking at a
  Codex tab reached the Claude in the main window.
- **Dictating into a task's fields works again.** With the buffer on, the
  dictation panel gathers the words for correcting and Send puts them into
  the field instead of the terminal; live, the words go straight into the
  field and the dialog shows what is being heard. Stopping with the dialog
  still open no longer points the next dictation at the terminal.
- **Coming back from the full diff reopens the file** that was open in the
  Files view, at the same place, with its folders open in the tree.
- **Ctrl+F in the Files view works without clicking into the text first.**
- **A saved command meant for a tab on a server is typed on that server.**

## 1.1.22 — 2026-10-04

### Fixed

- **In-app updates of .deb and .rpm installs no longer fail after the
  password prompt** with "XOpenDisplay failure!". The privileged step is now
  a short script shipped in the package, `/usr/lib/asmgr-desktop/install-update`,
  which checks the download's SHA-256, accepts only an asmgr-desktop upgrade
  of the version asked for, and installs it. Thanks to @muzsij (#2).

  An installed version updates with its own code, so if updating to 1.1.22
  from inside the app fails this way, install this release once by hand —
  `sudo apt install ./asmgr-desktop_1.1.22_linux_x86_64.deb` or
  `sudo dnf install ./asmgr-desktop_1.1.22_linux_x86_64.rpm`. Later updates
  work from the app again.

## 1.1.21 — 2026-10-02

### Added

- **Choose the notes' background and text colours**, in Settings → General
  → Appearance: Default, Dim, Paper, Light or a custom colour for the page,
  and Auto — dark text on a light page, light on a dark one — or a colour of
  your own for the text. A hint shows when the pair is hard to read. The
  rest of the window keeps its colours.
- **Step through a tab's views with Ctrl+Shift+PgUp / Ctrl+Shift+PgDn** —
  terminal, notes, tasks, files and, in a repository, the diff — as
  Ctrl+PgUp / Ctrl+PgDn step through the tabs. Both can be rebound.

### Changed

- **The session list's filter menu closes once a filter is chosen**, out of
  the way of the list it has just filtered.

## 1.1.20 — 2026-10-01

### Added

- **Notes have titled pages.** Every note — a tab's, a session's, the
  project's — can hold several pages: add one with "+", rename it with a
  double-click, reorder by dragging or from its menu, delete it (with a
  question if it has text). Ctrl+PgUp / Ctrl+PgDn switch pages in a note of
  several pages — tabs anywhere else, as before — and can be rebound in the
  shortcuts. Each page keeps its own undo history. Existing
  notes become the first page, unchanged; an older version of the app still
  shows all of their text.
- **The global search finds text on any page**, and page titles, and opens
  the page of the match. The project's own note is searched too.
- **Move tabs between sessions without stopping them.** Drag a tab from the
  tab bar onto a session in the sidebar, or use its menu: "Move to
  session…", or "Move to new session", which asks for the new session's
  name — also by dropping the tab on the "New session" zone that appears
  while dragging. "Merge into session…" in a session's menu moves all of
  its tabs into another. The tab's conversation, notes, colours and tasks go
  with it. A session's only tab can be moved too, after a question, as that
  ends the session. A tab never changes machine; on Windows a running local
  tab has to be stopped first.
- **The update marker on tabs can be switched off**, in Settings → General
  → Session list.

### Changed

- **The notes take the keyboard when they open**, so typing, undo and the
  page keys work without a click first.

### Fixed

- **Paging back in a terminal showed text wrapped at two widths.** Opening
  a tab attached to it at 80 columns for a moment, and an agent such as
  Claude Code redrew everything at that width; the scrollback kept it. The
  terminal now attaches at its real size.

## 1.1.19 — 2026-09-30

### Added

- **Pick up where you left off after a restart.** The app keeps track of
  which sessions and tabs are running. When the computer or tmux restarts,
  it offers to reopen them — only the tabs that were running, with the
  agents continuing their conversations — with a checkbox per session and a
  count like "3 of 5 tabs". Settings → General → Session list → "After a
  restart": Ask (default), Reopen automatically, or Do nothing. An ordinary
  relaunch of the app, with tmux still running, asks nothing.
- **What's new after an update.** Once after an update, a dialog lists the
  changes since the version you had, and pages back through older releases.
  It can be opened any time from Help → About, the command palette and the
  update dialog.
- **Project tasks and a project note.** Each project has a task list and a
  note of its own, belonging to no session: on the dashboard, behind a
  header button that counts open tasks, with Ctrl+Shift+B and from the
  command palette. A project task can be moved into a session's list and
  back, or sent to a session's agent; project tasks also show in All tasks.
- **Hide files from the diff view.** Right-click a file to hide it, its
  folder, or every file with its extension — from the view only, nothing
  changes in git. The new "Skipped" tab lists them, takes typed patterns
  such as `dist/` or `*.lock`, shows each one again, or all at once.
- **Jump from the diff to the file browser**, to the file or to its folder,
  from the same menu. The file tree now scrolls to what it was asked to show.

### Changed

- **Quick open finds the query as a whole first.** A file holding the typed
  text, or each of its words, comes before one that only holds its letters
  scattered in order — which is now used only when nothing holds the text
  whole, so searching by initials still works.
- **Commit history is the second item of the branch menu**, above the
  branch list, in the same size as the rows.

### Fixed

- **Notes in the default project were not saved** since 0.9.34: they stayed
  "Unsaved".
- **Show in files from the diff opened nothing** when the diff filled the
  window: the file browser handled the jump before its tree had loaded.
- **Menus and dropdowns opened on top of each other:** the branch menu and
  the push panel, the header's badge and the status bar's, and two
  dropdowns in one dialog. One is open at a time now.

## 1.1.18 — 2026-09-29

### Added

- **The favourites section folds.** Click its header, or press Enter on it,
  to fold it away like a group; the count stays on the header. Folding hides
  only the extra copies: a favourite in a group still shows there, and one
  without a group moves among the ungrouped sessions. The previous/next
  session shortcuts skip the folded section, the Ctrl+Shift+1–7 favourite
  shortcuts keep working, and the choice is kept.

### Fixed

- **Folding the favourites no longer scrolls the list** down to the selected
  session's other copy. The list scrolls to the selection only when you move
  it.

## 1.1.17 — 2026-09-28

### Added

- **Filter the session list by activity.** A filter button beside the sort
  toggle hides sessions that are not running, and keeps those active in the
  last day, 7 days or 30 days; the two combine, so "last 7 days" with
  "hide inactive" leaves the running sessions that worked this week. The
  filter works with the search and in both sort orders, the previous/next
  session shortcuts step only through what is shown, and the choice is kept.
- **Uncaught frontend errors are written to the app log**, so a problem that
  shows on one machine only can be traced.

### Changed

- **Every dialog has the Settings dialog's look:** the same header, title,
  close button, padding and buttons. A long title is cut to one line with
  the full text in a tooltip, and extra header buttons sit beside the close
  button in the same size.

### Fixed

- **The session search did nothing in the activity-sorted list.**
- **Ctrl+K opened nothing, and every shortcut after it stopped working**, on
  a session whose store held several records for one tab. The palette, and
  a stopped session's tab bar, now list one tab per index.
- **Escape closes the command palette wherever the focus is**, and goes no
  further.

## 1.1.16 — 2026-09-26

### Added

- **Find works in every diff view.** Ctrl+F and the search button used to
  exist only in the side-by-side view, so a brand-new or deleted file — shown
  in one column — could not be searched, nor could the whole-file or
  changes-only views. The commit history dialog has find now too.
- **The matched text is highlighted inside the line**, not only the line: on
  a green or red line the words no longer have to be found by eye. The
  current match stands out from the others.
- **Switching to the diff hands it the keyboard.** The arrow and page keys
  and Ctrl+F work without clicking into it first. It never takes the focus
  from a field being typed in or a dialog, and the diff above a terminal
  leaves it in the terminal.

### Fixed

- **A selection in the terminal no longer leaves it stuck in scroll mode.**
  After selecting with the mouse without scrolling up, the terminal stayed in
  tmux's copy mode: typing went to tmux and every later click was taken as a
  selection. At the bottom the mode now ends with the selection; scrolled up
  it stays, so the place is kept. Restart the app once for this to apply.

## 1.1.15 — 2026-09-25

### Changed

- **The agent update marker stays out of the session list unless asked
  for.** It is off by default there (Settings → General → Session list);
  the tab bar always shows it.
- **The update marker on a tab is easier to see:** a small disc in the
  state's colour, pulsing while the agent waits on an answer about the
  update.

### Fixed

- **A terminal on a server keeps its directory.** Its directory was never
  saved, so after a restart it opened at the start again; a terminal in a
  session that runs on a server also lost its directory when restarted.
- **The server cloud icon is no longer clipped** on tabs and elsewhere.

## 1.1.14 — 2026-09-25

### Added

- **An agent's pending update shows in the session list and the tab bar.**
  An "↑" marks a tab whose agent has a new version: blue when one is
  available, amber when the agent is waiting for an answer about it (Codex's
  update prompt), green when it is installed and the tab needs a restart.
  The tooltip says what to do. Codex, Claude Code and Amazon Q are matched
  on notices seen live; Gemini CLI, Aider, OpenCode and Cursor on their
  source. Codex's update prompt now counts as waiting for input, so it
  raises the usual attention. It can be hidden in Settings → General →
  Session list.
- **Old checkpoints can be cleaned up.** The Checkpoints dialog deletes
  those older than 7, 30 or 90 days, or the automatic "before restore"
  ones, after a confirmation that gives the count. Settings → Maintenance
  can delete them automatically (off by default); the five newest are always
  kept, and a "before restore" checkpoint from the last day is never
  deleted in bulk.
- **Restart the tab from the Codex background-server notice.** Once the
  server is stopped, the notice restarts exactly that tab, so it comes back
  without the server and with YOLO.

### Fixed

- **A session's tabs are listed in the tab bar's order** in the session
  list; a reordered tab sat elsewhere there.
- **The YOLO button on a tab can turn off the tab's own YOLO**, and it now
  restarts only that tab. A click used to set the session's YOLO instead,
  so the button could never be turned off.

## 1.1.13 — 2026-09-25

### Added

- **Codex starts without its background server.** Codex 0.157 runs its
  sessions through a shared background server that ignores the YOLO flag,
  so Codex asked for approval and ran in a sandbox, and the server
  sometimes failed to start. The app now starts Codex with `--no-daemon`
  when the installed version supports it. Settings → Agents → Codex turns
  the background server back on, with a warning about the bug.
- **A conversation the background server still holds** is continued
  through it rather than locked out, with a notice that YOLO is not in
  effect for it and a button that stops the server.
- **Codex tabs show whether YOLO is really in effect**, read from Codex's
  own record of the conversation. YOLO that was asked for but is not in
  effect shows as an amber, struck-through badge.
- **Updates are checked for every 12 hours while the app runs**, not only
  at launch.
- **A new or deleted file is shown in one column** in the side-by-side
  diff, in the working-tree diff and in the commit history.

### Fixed

- **The YOLO button and badge stayed on after switching Claude to its
  default mode**, because the default mode was not recognised.
- **The YOLO button on a Codex tab looked off while YOLO was on**, so a
  click to switch it on switched it off and restarted the session.

## 1.1.12 — 2026-09-24

### Added

- **Push and pull from the branch badge.** Clicking the ↑ count opens a
  panel that lists the commits about to be pushed; the ↓ count does the same
  for a pull. A branch that was never pushed can be pushed with its upstream
  set. A pull only fast-forwards: it never merges or rebases, and a branch
  that has diverged is shown as such instead. If a new commit lands after
  the panel opened, nothing is pushed until it is reviewed again. Git never
  asks for a password here, and a push or pull that hangs stops after two
  minutes or can be cancelled. Tabs on a server show the counts only.
- **Checkpoints.** The Checkpoints button beside the view bar saves the
  working tree, uncommitted and untracked files included, without touching
  the branch, the index or the stash. Restoring one rewrites only the files
  that differ and removes files added since, and first saves the current
  state as a checkpoint of its own, so a restore can be undone too. Each
  worktree keeps its own checkpoints.
- **Notes in the global search.** Session and tab notes are found by the
  search, and opening a result shows the note on its tab.
- **The note and task switches show which side has something in it**, and
  the switches are larger.

### Fixed

- **A search result's excerpt missed the match** when the search had a
  capital letter, and an accented letter could be cut in half at its edges.

## 1.1.11 — 2026-09-24

### Added

- **Notes for a tab or for the whole session.** The notes view has a
  switch: "This tab" is the tab's own note, and "Session" is one note shared
  by every tab of the session. Existing notes became session notes. The main
  tab now has a note of its own, which starts empty.
- **Tasks can be assigned to a tab.** Pick the tab in the task editor. The
  task then shows the tab's name, and "Send to agent" sends it to that tab,
  including a tab on a server. The task panel has an All / This tab filter.
  If the assigned tab is stopped, the task is not sent to another agent
  instead.
- **Choose what the notes and task views open on**, in Settings → Notes and
  tasks: the last used choice (the default), or a fixed one.

### Fixed

- **The main tab's note could not be saved with tmux base-index 1.**
- **Dictating into a tab on a server** now reaches the server.

## 1.1.10 — 2026-09-24

### Added

- **A custom background colour.** In background mode, the colour picker's
  "Custom" swatch opens an editor with a colour picker and a hex field. A
  preview shows the name as the sidebar will show it.

### Fixed

- **The automatic backups were wiped while an agent worked.** Every second
  of agent activity wrote a new backup. Within a few minutes this pushed out
  every hourly, daily and weekly backup. Routine bookkeeping now makes no
  backups, and when there are too many backups the recent ones are thinned
  instead of the older history.
- **Starting a tab could kill an agent that was still running on a
  server.** "Start only this tab" marked server tabs as stopped while they
  kept running, and Start then restarted them. Server tabs now keep their
  state, and a tab that is already running is left alone. "Start only this
  tab" on a server tab now actually starts it.
- **A session hosted on a server could start on this computer** when its
  server was not connected yet. It now reports that the server is not
  connected.
- **Terminal tabs lost their directory after a machine restart.** The
  directory is now saved while the session runs. A tab back at the project
  root is remembered and restarts there. A tab on a server keeps its own
  directory. A network folder that stops answering can no longer freeze
  the app.
- **Restoring a server tab from the trash often failed.** It now works after
  an app restart and for a tab created in the session's own folder.
- **When a tab cannot be opened, the reason is shown**, translated. An error
  from one tab no longer appears on another. A server tab waiting to be
  started shows as parked, and one whose server is not answering says so.
  This now also works for terminal tabs and single-tab sessions.
- **Sorted by activity, sessions working at the same time no longer swap
  places.**
- **Clicking the session that is already selected** returns to it from the
  dashboard or the task list.
- **Alt+↑/↓ in the terminal** is only held back when it actually steps
  through sessions. If you rebind it or turn it off, it reaches the
  terminal again.
- **The unpushed-commit count** is no longer wrong in shallow or
  single-branch clones. Git warnings are no longer counted as commits.
- **Colour picker:** the preview now follows what you pick, draws no name
  chip when "full row" is on, and shows gradient names correctly. The
  gradient editor no longer opens by itself, and it cannot apply a
  half-typed colour.

## 1.1.9 — 2026-09-23

### Added

- **The header shows how many commits have not been pushed.** A badge next
  to the branch name gives the count, including on a branch that has never
  been pushed. The old ↑N needed an upstream branch, so it showed nothing
  there even though every commit was only on this machine. The count also
  updates on its own after a push made in a terminal.
- **Commit history marks what is not pushed yet.** A summary line gives the
  number, and each unpushed commit has an amber stripe and an amber hash.
- **Custom gradients for session and group names.** The last swatch in the
  colour picker, "Custom", opens an editor where you build a gradient from
  2 to 6 colours with a live preview. You can start from a preset or from
  the current colour.

### Fixed

- **A background colour chosen together with a gradient text colour was not
  shown.** It is now drawn in the session list, group headers, quick jump
  and the colour preview.
- **Previous/next session skipped around the list.** It followed the stored
  order, not the order on screen. It now follows what the sidebar shows:
  sorting, favourites, collapsed groups and the search. It also scrolls to
  the selected row. A favourite that is also in a group counts as two
  stops, and stepping continues from the copy you are on.
- **One Alt+↑/↓ in the terminal could move two or three sessions.** It now
  moves one.
- **Sorted by activity, sessions that were working at the same time kept
  swapping places** every couple of seconds. They now stay in a stable
  order.
- **In a narrow commit history window**, the diff header buttons no longer
  wrap onto two lines, and the commit rows line up.

## 1.1.8 — 2026-09-22

### Fixed

- **A tab on a server stopped working after its session was restarted.**
  Restarting rebuilt every tab on this computer, including tabs that belong to
  a server, so the tab became a local shell that was still labelled with the
  server. After that, clicking it did nothing. Tabs on a server are now left
  on their server, and starting one recreates its window there. Tabs already
  broken this way are fixed the next time their session is restarted.
- **Commands meant for a server no longer run on this computer when the
  connection is not up yet.** This happened most often right after a start.
  They now fail and say that the server is not connected.
- **A tab restored from the trash could land on the wrong machine**, or take
  the same number as another tab. It now comes back on the machine it was on.
- **Clicking a tab that cannot be opened now says why**, instead of showing an
  idle placeholder as if nothing had gone wrong.
- **A tab waiting to be started on its server is shown as parked**, not as a
  connection error. This is the normal state after a session restart until
  the tab is started with ▶.

### Changed

- **Tabs on servers are numbered from 10000**, so a session with a hundred or
  more local tabs no longer collides with them. Existing tabs keep their
  numbers.

## 1.1.7 — 2026-09-22

### Fixed

- **A tab whose agent is no longer installed now says so.** It reported
  "can't find window", which describes the symptom rather than the cause: the
  window really was gone, because the agent died the instant it opened. The
  message names the command and, where the installer is a single line, gives
  it. An agent verified when the session was created can still disappear later
  — switching tool versions is enough, since globally installed agents live
  under the version they were installed with.
- **That error no longer flickers in the pane.** Attaching asked only whether
  the session existed, not whether the window did, and the reconnect then
  retried for ever — bringing the error back every three-quarters of a second.
  The tab stays in the bar, marked dead, and can be started again once its
  agent is back.
- **A tab could become unstartable after being stopped**, with "window N has
  conflicting duplicate agent metadata". Two records had come to share one
  window number, and neither could be shown to be the right one. The
  multiplexer's own name for the window now settles it, and new tabs no longer
  create the situation.
- **Gemini refused to resume a conversation that was on disk.** Gemini changed
  where it keeps them — by project name rather than by a hash of the path —
  and reads only the current layout, so conversations from before the change
  were offered but could not be opened.

## 1.1.6 — 2026-09-22

### Added

- **Feedback can be sent from the app**, through Help › Send feedback. Say
  whether it is a problem or an idea, describe it, and send it as a GitHub
  issue, by email, or copy it to the clipboard. The version and system can be
  attached, if you want them to be. Nothing is sent by the app itself: the
  report opens in your own browser or mail client, where you can read it over
  and change it before it goes.

### Fixed

- **Reordering tabs by dragging was hard to aim.** The line showing where the
  tab would land was always drawn on the left of the tab under the cursor, so
  dragging rightwards pointed at the wrong gap. It now appears on the side the
  cursor is nearest.
- **A dropped tab sometimes did nothing at all.** The marker was cleared
  whenever the cursor crossed anything inside a tab — its status dot, its name,
  its close button — so it was often already gone at the moment the mouse was
  released.
- **A dragged tab took its new place long after the drop.** The bar waited for
  the whole session list to be reloaded, over the network for sessions on
  servers, before showing anything. It now rearranges immediately.

## 1.1.5 — 2026-09-22

### Added

- **A session or a tab can work in a git worktree of its own.** A checkout on
  its own branch, in its own directory beside the project, so two agents given
  the same project no longer edit the same files. Offered as a checkbox when
  creating either, off by default, and only where the directory is in a git
  repository. A tab gets the most from it: tabs share their session's directory
  unless told otherwise, and running several agents in one session is what tabs
  are for.
- **The branch can be named when creating a tab.** The field shows the name
  derived from the tab's, and takes whatever is typed over it instead. A name
  you choose is used as you wrote it.
- **A tab placed on a server gets its worktree there.** The checkout and the
  branch are made on the machine the tab runs on, not on this computer.
- **Deleting for good says what the worktree holds first** — the branch, how
  many files changed, how many commits exist nowhere else — and nothing is
  removed while it holds work unless you say so. Sending to the trash leaves
  the checkout alone, so a restored session or tab still has its files.

### Fixed

- **A terminal could stop accepting keystrokes, with "q" the only way back.**
  It was not frozen: the pane had been left in the multiplexer's copy mode,
  where typing goes to the multiplexer instead of the program, and the
  indicator that would have said so was hidden. Two of the mouse bindings
  ended without leaving the mode.
- **Selecting text while scrolled up jumped back to the bottom**, losing the
  place you had scrolled to in order to select it. This one was not new — it
  has been the behaviour whenever copy-on-select was enabled.
- **Dialogs could grow taller than the window**, taking their own title and
  buttons off the screen so they could neither be completed nor closed. Every
  dialog is now bounded, with its middle scrolling and its buttons reachable.
- **A long name made a dropdown two rows tall**, pushing the rest of the form
  down. The list now sizes itself to its widest option rather than to the
  control, so a name too long for a narrow field is readable where there is
  room for it.

## 1.1.1 — 2026-09-21

### Added

- **A new agent tab can start on an earlier conversation.** Opening a tab
  always began a fresh one; continuing where you left off meant creating the
  tab, stopping it, and picking from the resume dialog. The New Tab dialog now
  has a button that opens that same dialog, and the agent starts on whatever
  you choose there. Choosing nothing keeps the old behaviour.
- **The conversations offered belong to the directory the tab will run in,**
  not to the session it is opened from. A tab is independent work and can point
  somewhere else entirely.
- **A tab on a server is offered that server's conversations.** Claude, Codex,
  Cursor, OpenCode and Gemini can be read on a remote machine. Antigravity and
  Amazon Q cannot, and show nothing rather than this computer's conversations,
  which the tab could not have resumed.

### Fixed

- **Resuming listed nothing on Windows, however many conversations a project
  had.** The transcript was looked for under a folder name built with the
  wrong rule: `\` and `:` were left in place, so a Windows path produced a
  name that could never exist. Every entry was then discarded as having no
  transcript.
- **Extra `--resume` arguments made Claude refuse to start.** The app added
  `--session-id` of its own, so the command line asked for a new conversation
  and an old one at once. Arguments you type now take precedence.
- **The agent's own pane kept almost no scrollback.** The history limit was
  applied just after the session was created, which is too late for the one
  window it already had — but in time for every tab opened afterwards, which
  is why those scrolled back properly and the first did not.
- **The spinner on the update button was invisible.** It was drawn in the
  accent colour, on a button filled with the accent colour, so the button
  looked like it had stopped responding.
- **The resume dialog did not look like the other dialogs.** It had overridden
  the shared header, losing the accent title bar and the round close button.

## 1.1.0 — 2026-09-21

### Added

- **A tab can run on a server while its session stays on this computer.** Work
  that belongs to a project but not to its files — watching a database, reading
  a log, deploying — no longer needs a second session kept open just to reach
  the machine. The New Tab dialog asks where the tab should run, and one placed
  on a server keeps working after this computer is shut down.
- **The server manager lists what is running on a machine.** Sessions are shown
  with whose they are: this app's, started here but no longer tracked, from
  another of your machines, or started by hand. Any of them can be stopped from
  here, after a confirmation — the work inside ends with it.
- **Agents installed where the server's PATH cannot see them are now found
  automatically.** An agent under `~/.local/bin`, where Claude's own installer
  puts it, is invisible to the non-interactive shell an SSH command gets. The
  connection now looks for it and uses the directory it finds, instead of
  reporting the server as having no agents.
- **A tab that runs on a server is marked in the tab bar, and the status bar
  names the machine.** The same path means a different file depending on where
  the tab runs. The marker can be turned off in Settings; it is on by default.
- **Directories can be created on the server while choosing one.** The picker
  steps into the new folder rather than leaving you outside it.

### Fixed

- **Two failure messages appeared as raw identifiers in every language.** The
  text behind `error.sessionNotRunning` — what a stopped session's terminal
  says — did not exist in any locale, so the key itself reached the screen.
- **The remote-servers feature was English everywhere but Hungarian.** 91
  strings across 18 languages: the server manager, the connection test, the
  directory picker and the session list.
- **A remote tab's status line and activity dot never moved.** Both asked
  whether the session's own machine was running the multiplexer — which, for a
  local session with a tab on a server, is this computer, where it is not.
- **Closing a tab that ran on a server crashed the app.** A remote tab attaches
  over SSH and has no local process, and the detach path killed one anyway.
- **One slow server could freeze every panel.** Connections were built while
  holding the lock that the sidebar, the tab bar and every terminal attach go
  through, so the window stopped responding for as long as the server took to
  answer — or for the full timeout when it never did.
- **Tabs sharing a server drew into a band of dead rows.** A multiplexer sizes
  a window to its smallest client, so with three tabs open the smallest decided
  for all of them. Each tab now attaches through a view of its own window.
- **Two error toasts shown together were unreadable**, drawn on top of each
  other rather than stacked.

## 1.0.4 — 2026-09-16

### Fixed

- **On Windows, restarting a single tab brought back a shell instead of the
  agent.** Starting the whole session worked, so the tab looked fine until it
  was restarted on its own — and then it sat at a PowerShell prompt whatever
  agent it held. Stopping a tab had the same fault: instead of a parked tab it
  got a fresh shell and went on looking alive.
- **Antigravity tabs could not resume a conversation.** The wrong resume flag
  was used — `--continue` reopens the most recent conversation and takes no id,
  while `--conversation <id>` opens a named one — so the id was passed as a
  prompt, the agent exited with "unexpected argument", and the status bar never
  showed a conversation id for the tab.

### Added

- **`--debug` now explains why a conversation id was not found.** The Cursor,
  Antigravity and Codex detectors used to return nothing in silence; they now
  report how many files they saw and which check discarded them. Nothing is
  written in a normal run.

## 1.0.3 — 2026-09-16

### Added

- **Cursor CLI and Antigravity CLI are now agents of their own.** Both appear in
  the agent picker with their own icons, resume and auto-yes flags, and status
  detection measured against running sessions rather than borrowed from another
  agent. Antigravity is listed ahead of Gemini: Google moved Gemini CLI into it,
  and consumer accounts stopped being served on 18 June 2026.
- **Previous conversations can be resumed in Cursor and Antigravity.** Both
  advertised resume support while showing an empty picker; both now list their
  past conversations for the current project. Conversations that were opened and
  never used, or that stopped at a trust prompt, are left out — resuming one
  gives an empty session.
- **A live Cursor or Antigravity tab remembers which conversation it is on.**
  Neither agent puts its conversation id on the command line, so resuming a tab
  used to reopen whatever the agent had touched last instead of what was on
  screen. The id is now read while the agent runs, and refreshed on every poll,
  so using `/resume` inside either CLI is followed too.
- **The interface background is a setting.** The window was a fixed near-black;
  nine backgrounds are now offered, or a custom colour, each paired with one of
  the eight accent colours in the same position of the grid.
- **A missing agent now offers its installation page.** Creating a session with
  an agent that is not installed used to fail with "command not found" and
  nothing else — no indication of which agent, and nowhere to go. Uninstalled
  agents are marked in the picker, and choosing one offers to open its own
  installation page in the browser.
- **A parked tab shows a placeholder instead of tmux's dead pane.** A tab that
  comes up with its session but is left stopped used to show the bare words
  "Pane is dead", which reads as a crash. It now carries the same placeholder an
  empty pane shows, with an icon that breathes while the tab waits.

### Fixed

- **Starting a single tab of a fully stopped session failed every time.** The
  "only this tab" option answered "instance not running" and did nothing.
  Choosing it now starts the session with that tab running and everything else —
  the other tabs and the session's own agent — parked, and opens on the tab that
  was picked.
- **Cursor sessions showed as idle while the agent was working.** Its spinner is
  drawn above the input box rather than below it, and its frames are drawn from
  the full braille range, so lines like "⠴ Exploring 205s" were recognised and
  then reported as idle anyway.
- **Conversation ids were never detected on Windows.** Open files are reported
  there in extended-length form (`\\?\C:\Users\...`), which could not be
  matched against the session's own directory, so detection silently found
  nothing. Codex had been affected since the feature was added; Cursor and
  Antigravity are fixed with it.

## 1.0.2 — 2026-09-14

### Fixed

- **Accented characters typed through an input method arrived two or three
  times.** On Linux with IBus, "árvíztűrő" came out as "árvííztűíűrőíűő" —
  plain ASCII was unaffected, which is why it went unnoticed. Reported and
  fixed by [@muzsij](https://github.com/muzsij) in
  [#1](https://github.com/izll/agent-session-manager-desktop/pull/1).

## 1.0.1 — 2026-09-13

### Fixed

- **Four strings appeared in English in eighteen languages.** The unsaved-notes
  warning and two update messages had never been translated; all twenty
  languages are complete now.

## 1.0.0 — 2026-09-12

The version number catching up with the program.

Nothing here is a rewrite: the app has been in daily use for months, and
what changed over the last releases was polish rather than foundations —
session handling, tabs, resume, diff, the file browser, dictation and the
usage rings have all settled. 1.0 says that out loud.

### Changed

- **The new-tab agent buttons follow how often they are picked**: Claude,
  Codex, Gemini, then the rest. Codex sat fourth while being the second most
  reached for.

## 0.9.39 — 2026-09-12

### Added

- **Files, diffs and the whole folder can be opened in VS Code.** Reviewing a
  change and making a small edit are things people already do in an editor, so
  the built-in views hand the work over rather than growing into one. From the
  diff and the file browser: the file at the line being read, the file's changes
  in the editor's own diff view, or the whole directory as a project — which is
  the one that shows everything changed at once. Cursor, Codium, Insiders and
  Windsurf are found too, and the editor can be named in Settings.

### Fixed

- **Escape no longer reaches the terminal when a dialog closes.** Closing a
  dialog typed the same key into the pane behind it. A guard for this existed
  but asked whether a dialog was on screen — and Escape is the one key that
  removes the thing being asked about, so at the only moment that mattered it
  saw nothing. The same blind spot affected the global shortcuts, the tab bar
  and the file browser, where a shortcut could fire on the way out of a dialog.

## 0.9.38 — 2026-09-05

### Fixed

- **A session running several agents no longer shows as idle.** Claude lists
  every agent it has spawned below the status bar, and with five of them the
  bar was pushed out of the small window the check looked at — so a session
  read as idle exactly when it was at its busiest.
- **A Codex session shows what it is doing, not which model it is using.** The
  status line read "gpt-6-astra medium · ~/project · Main [default]", the CLI's
  own bottom bar. It was recognised by a list of model names that needed
  extending for every model OpenAI ships; it is now recognised by its shape.

## 0.9.37 — 2026-09-04

### Added

- **Sessions can be listed by most recent activity.** A button beside the search
  box swaps the usual grouping for one flat list, whatever was worked on most
  recently at the top. Favourites are not lifted out of it: this view answers
  "where was I", and a session pinned for being important is not an answer to
  that. The ordinary list is one press away, and the choice survives a restart.

### Fixed

- **Sessions no longer stay marked busy after the work finishes.** Claude Code
  prints a line about waiting for a background agent, and that line is not
  removed when the agent is done — it scrolls up into the transcript and stays
  on screen. A session idle for over an hour still read as busy because the
  sentence was sitting further up the pane.
- **The terminal gets the keyboard back when the dictation panel closes.** It
  was returned only after sending, so closing the panel any other way — the
  hotkey a second time, Escape, the close button — left the caret nowhere and
  the terminal ignoring keys until it was clicked. Sending had its own problem:
  the panel's text refresh kept quietly taking focus back, which is why it
  worked most of the time and not always.
- **Dialogs no longer vanish when a click lands beside them.** A stray click
  discarded whatever had been filled in, with no confirmation and no way back —
  hit while filling in the new-tab form. All dialogs still close with Escape or
  their own button.

## 0.9.36 — 2026-09-03

### Added

- **Usage rings in the header**, beside the search button: how much of Claude's
  5-hour and 7-day limits is spent, Codex's window, and Gemini's daily count.
  Each is switched on separately in Settings, and off means off — nothing is
  fetched for a ring that is not shown. The colour compares spending against
  elapsed time rather than a fixed threshold, so half the quota gone at the
  halfway mark reads as fine and the same figure in the first hour does not.
  Switching one on or off takes effect straight away, and the agent's icon
  pulses while the first figure is on its way.
- **Dictation can send without pressing Enter.** The words land in the agent's
  composer where they can still be corrected, which is usually what dictated
  text needs. The switch is beside the send button.
- **Escape closes the dictation panel** instead of only emptying it.

### Fixed

- **Dictated text that was never sent no longer comes back.** A sentence spoken
  and abandoned could reappear the next time dictation was switched on.
- **A Gemini tab no longer starts on a conversation Gemini will refuse.** It
  files sessions per directory, and hides any transcript that holds nothing but
  error notices — which is exactly what a failed login leaves behind. Starting
  on one printed the same rejection on every attempt.
- **The status line no longer shows Gemini's input box** as though it were
  something the session had said.
- **Renaming a tab works in a stopped session.** It used to fail with "instance
  not running", which is true of tmux and beside the point: the name is stored,
  and applied when the session starts again.
- **The start button asks the same question every time.** Whether it offered to
  start one tab or all of them depended on which agent the session ran and
  whether it had been resumed before.
- **Two windows open on the same project no longer lose task edits on macOS.**
  Both could end up with a handle that opens nothing, and every call reported
  success until the write failed.
- **A session running a background agent shows as busy** — and the status line
  shows what that agent is doing.

## 0.9.35 — 2026-09-02

### Added

- **Terminal views refresh themselves.** A pane that had lost content used to
  wait for a keystroke to come back. Pressing a key did fix it — but the key went
  to the agent, and in Codex it read as an interrupt and stopped the work. The
  refresh now happens on its own, at the two moments it is needed: shortly after
  a pane falls silent, and the instant the session stops working.
- **The arrow keys step through diff search results**, alongside Enter and F3.
- **The remembered window position can be forgotten**, from Settings. The window
  reopens where it was last closed; if that ever lands somewhere awkward, this
  puts it back in the middle.

### Fixed

- **The dictation hotkey no longer reaches the agent.** Ctrl+Alt+G both started
  dictation and arrived in the pane, where Codex read it as an interrupt and
  killed the work. The system-wide listener cannot swallow the key, so the pane
  declines it instead.
- **A session running a background agent shows as busy.** The main thread has
  finished by then, so nothing gave it away — an agent could work for an hour
  while the sidebar called the session idle.
- **The status line shows what the session is doing.** It could otherwise be a
  "/model" typed an hour earlier, the updater's banner, or half a sentence from
  the recap block. When a background agent is working, its activity is shown
  instead.
- **The window reopens where it was left.** Every launch used to recentre it at
  80% of the screen.
- **Releases no longer wait on Apple.** The Linux and Windows packages appear as
  soon as they are built; the macOS one joins them when notarization finishes.

## 0.9.34 — 2026-08-24

### Changed

- **The diff moved in beside Files**, where it belongs: it answers the same
  question about the same directory. It used to sit in the tab bar, a level
  above the thing it describes — and since a tab can be opened in its own
  directory, one session can hold several tabs with a different diff each.
- **Opening the diff no longer hides where you came from.** The view bar stays
  on screen with the view underneath still marked, so the way back is one press
  of the same button. Choosing any view closes the diff over it.
- **A tab left showing its diff comes back to it.** Comparing two agents means
  moving between their diffs; the other views still open on the terminal.
- **Outside a repository the Diff button is greyed out** and says why, rather
  than disappearing.

### Fixed

- **The session list and its backups are flushed to disk before being replaced.**
  Without that a power cut could leave a file of the right name and the wrong
  length — and since neither was flushed, one could take the live file and its
  newest backup together.
- **The copy-on-select setting is applied at start-up.** It was skipped every
  time, so a binding left by an earlier run stayed in force and a fresh install
  kept copy-on-select on for anyone who never asked for it.
- **The updater refuses to install a version that is not newer** than the one
  running.
- **Closing something with unsaved work asks first**, and asks again if the
  draft changes while the question is open.
- **On Windows, creating two groups in a row no longer breaks the config.** Every
  ID was minted from the clock alone, and Windows reads the same instant from it
  many times in a row — measured at 199997 identical readings out of 200000. The
  second group took the first one's ID and the file was rejected as invalid. The
  same flaw could give two sessions one tmux session, and could hang the session
  import outright. Groups, sessions, tasks, subtasks, commands and templates all
  mint IDs that are checked against the ones already in use.
- **One press of Ctrl+Shift+T opens one terminal.** Holding the shortcut a moment
  too long created two tabs, one of them in an odd state: the check for an
  already-open dialog looked at the screen, and the dialog is not on screen yet
  in the instant the key repeats.
- **Two app instances agree on which directory a project is.** The path was
  resolved only when it already existed, so the same project could be identified
  two different ways depending on the moment — and the two instances then kept
  separate task files, each overwriting the other. macOS met this routinely.
- **On Windows, the log can be cleared and compacted again.** Both went through a
  handle opened for appending, which Windows will not let shorten a file, so the
  log grew past its limit and the button in Settings did nothing.

## 0.9.33 — 2026-08-20

### Fixed

- **The files view, the diff and the quick-open now follow the tab**, not the
  session it belongs to. A tab opened in another directory showed the session's
  files and the session's changes — and reverting from that diff wrote into the
  session's repository, a file you could not see on screen.
- **Escape in a dialog no longer reaches the terminal behind it.** Closing the
  commit history typed an escape into the pane at the same time.
- **The whole-file toggle in the diff is remembered.** It was saved to a setting
  that does not exist, so the diff reopened on whole-file every time.
- **The session list says it is loading**, rather than showing "no sessions
  yet" until the list arrives — alarming as well as wrong when the multiplexer
  is slow to answer.
- **Failures now reach the screen.** Deleting a session from the sidebar,
  renaming, reordering, and a settings save that fails all did so in silence —
  the settings one by quietly reverting what you had just changed.
- **A refused mobile push is logged.** A mistyped ntfy topic answers with a
  refusal rather than an error, so it was swallowed whole and the only symptom
  was notifications that never arrived.
- **Returning to a tab asks the multiplexer to repaint**, which fixes the tab
  that occasionally came back showing a stale screen.
- Error messages stay up longer — long enough to read one and copy a path out
  of it.

## 0.9.32 — 2026-08-19

### Fixed

- **Closing a terminal tab's shell no longer takes the tab with it.** Pressing
  Ctrl+D closed the whole tab instead of leaving it behind as stopped, and the
  button in the tab bar went on offering to stop something that had already
  exited. It shows play now, and restarts the tab where it left off.
- **A tab that refused to close can be closed.** Where a tab's window outlived
  the record of it — the tab bar lists what the multiplexer actually has — it
  appeared as an ordinary tab that simply would not go away.

## 0.9.31 — 2026-08-18

### Fixed

- **The commit history now opens on the repository the tab is actually in.**
  Browsing it from a tab pointed somewhere else showed the session's history
  instead, and switching tabs while it was open changed nothing — a tab can be
  opened in its own directory, or moved to another one since.
- **A session's colour no longer floods its dashboard card.** It was painted
  across the whole card, which is tiring to read a card's worth of small text
  through; it tints the header band now, where the name it belongs to is.

## 0.9.30 — 2026-08-17

### Added

- **Ctrl+T opens a new tab, Ctrl+Shift+T a terminal straight away.** There was
  no shortcut for a new tab at all before — only the + button. The quick one
  asks a single question, what to call it, with the name already filled in and
  selected: Enter takes it, typing replaces it. Both can be rebound in settings.
- **The commit history window can be resized from its corner.** Maximising was
  the only way to make it bigger, which is all or nothing — too much when the
  point is to read one commit beside the app.

### Fixed

- **Returning to a tab shows its terminal again.** Each tab remembered the view
  it was left on, so going from an agent to the diff and back to that agent
  brought up the diff instead — over the whole panel, with the agent not even
  behind it.
- **The "refreshing" spinner no longer hangs about** after a tab has already
  redrawn. It waited for the next byte from the session, which a finished agent
  or an idle shell never sends; clicking cleared it only because the click
  itself made the terminal say something.

## 0.9.29 — 2026-08-14

### Added

- **The split in side-by-side diff can be dragged.** The two sides were locked
  at half each, so reading a long line meant scrolling it sideways while the
  other half sat empty. The ribbon strip between the panes is the handle: it
  already runs their full height and sits exactly where the split is, so there
  is no thin divider to aim for. Double-click restores the even split.

### Fixed

- **The pane splitters were hard to grab** — in the diff, the file browser, the
  history dialog and beside the session list. All four were between five and
  seven pixels wide, and three were narrower than they looked. They are wider
  now, and take no space from the panes to get there.
- **Activity tooltips in the quick-jump window** kept whichever language they
  were first shown in, and stayed there after a language switch.

## 0.9.28 — 2026-08-14

### Added

- **Backups now go back months, not hours.** They were the newest 25, whatever
  they happened to be — on a busy day that was under a day of history, and
  anything noticed the next morning was already gone. They are kept by age now:
  everything from the last hour, one an hour for today, one a day for a
  fortnight, one a week for a quarter.
- **Tasks are backed up too**, and restore on their own tab in the recovery
  centre — recovering a deleted task should not roll every session and setting
  back with it. They live in each working directory rather than in the store
  everything else comes from, so nothing had been watching them.
- **The commit message pane in the history view can be resized.** It was a
  fixed height that held a subject line and little else, so a commit with a
  real body had to be scrolled a few lines at a time.

### Fixed

- **The mouse wheel would not scroll far back** in a session, though
  Ctrl+PageUp went much further. The pane kept a thousand lines while tmux kept
  fifty thousand; it keeps five thousand now and tmux takes over past that.
- **On some machines the wheel did nothing at all** in a terminal. Where tmux's
  own default is `mouse off`, the sessions the terminal actually attaches to
  never had it turned on.
- **A line with a background colour stopped a few pixels short of the pane's
  edge**, showing black behind it. The scrollbar is gone from terminal panes as
  well, since tmux does the scrolling.
- **The terminal ignored its theme's background** in the margins around the
  text, which showed as black on any theme that is not.
- **The task badge in the header only updated every five minutes**, so ticking
  a task off left the old number in place.
- **"Back up now" did nothing** when nothing had changed since the last
  automatic backup — reasonable for an automatic one, but not for a button
  pressed to make a restore point.
- Dialogs were capped at a width that every one of them overrode; the recovery
  centre is wider, and switching between its tabs no longer resizes the window.

## 0.9.27 — 2026-08-14

### Added

- **Deadlines on tasks**, with a date and a time. The list marks one that has
  passed in red and one due within a day in amber, and always spells the date
  out rather than relying on colour alone.
- **A view of every task from every project**, reached from the header and
  grouped by session, ordered by deadline. Tasks with no deadline sort last
  rather than first, where they would sit ahead of the one due this afternoon.
  The button carries a badge with the number still open.
- **Deleting a session says what work it still has.** Only tasks assigned to
  that session count — warning about a project's whole backlog on every close
  is how a prompt gets ignored.
- **Find in notes** (Ctrl+F), with a match count, Enter/F3/Ctrl+G to step
  through and Shift to go back.
- **Find in the side-by-side diff**, matching what is displayed rather than the
  markup, so a search for "span" does not hit every coloured token. A row
  matches if either column does.
- **Find in the file browser** — CodeMirror's own, so it brings case matching,
  whole word, regular expressions and replace with it.
- **Undo and redo in notes** (Ctrl+Z, Ctrl+Y).
- **Ten seconds to undo a task change** from a bar at the bottom of the screen:
  ticking a subtask, moving a task, removing a dependency, and deleting either.
- **Open a file from the diff**, at the line showing at the top of the pane
  rather than at the file's first change — in a long file that is nowhere near
  what you were reading.
- **Filtering tasks by text**, now also searching implementation notes and
  subtask titles, where a half-remembered line usually lives.

### Fixed

- **Subtask checkboxes never ticked** outside Task Master mode, and could not be
  unticked once they did. The two backends describe completion differently, and
  the panel read one while writing the other — so a tick saved successfully and
  came back empty.
- **An unticked checkbox was a solid white square**, the brightest thing on a
  dark row.
- **Dependencies asked for a task id** — a number shown nowhere else in the
  app. They are picked from a filterable list of task titles now.
- **Scrollbars were 6px**, which is hard to hit: the pointer has to land within
  a few pixels, and missing it scrolls the page instead. They are 16px now,
  with the visible bar still slim.
- **Leaving the diff tab and coming back restarted the review** — the file list
  blinked away, the selection went, and the pane returned to the top.
- **The side-by-side diff had no background of its own**, so in the
  commit-history dialog the backdrop showed through and tinted the code.
- Task badges line up in columns, so priority sits above priority however much
  else a row carries.

## 0.9.26 — 2026-08-12

### Fixed

- **The app could die a second after starting.** On some machines it never got
  as far as a window, exiting with a signal-handler error instead. The cause
  was a race inside WebKit rather than anything about the build — the same
  binary would start from one directory and crash from another, which is why it
  looked machine-specific. Fixed by a Wails update that closes the race.
- **"Copy on select" now does what it says.** Dragging out a selection put
  nothing on the clipboard, and the setting made no difference either way. Three
  things were in the way at once, so fixing any one of them changed nothing
  visible. The setting now decides for both a drag and a double or triple click,
  and it no longer needs `xclip` installed — which is what made it appear to
  work on a machine that happened to have it set up by hand, and nowhere else.
  Agents that handle the mouse themselves still do: Claude Code in fullscreen
  mode keeps its own selection behaviour, and the setting's description says so.

## 0.9.25 — 2026-08-11

### Added

- **Forking is instant, and Codex sessions can fork too.** A fork used to spin
  a spinner for minutes and spend a turn to do it: it replayed the whole
  conversation just to find out what the branch would be called, and left a
  stray "." and its reply at the head of it. The branch is now made as the
  forked tab starts, which costs nothing. A fork to a new session also switches
  to it rather than leaving it to be found in the sidebar, and asks which group
  it belongs in.

### Fixed

- **A large diff was slow to open.** Only the visible lines were rendered, but
  every line in the file was syntax-coloured first — a 5,000-line file cost
  287ms before anything appeared, and now costs under a millisecond. Colouring
  itself is unchanged.
- **The two columns of a side-by-side diff scroll sideways together**, so a
  long line can be compared at the same place on both sides. The colour of a
  changed line now also reaches the end of the pane instead of stopping partway
  along, and the line numbers stay in view while the code scrolls under them.
- **A forked tab went back to the original conversation when restarted** — it
  had stored the id it was branched from rather than the branch's own.
- **A tab never showed its conversation id**, which was most obvious on a forked
  tab. The same mistake had been quietly disabling the warning that a
  conversation is already open somewhere else.
- **A fork of a Codex session came back as a Claude one.**

## 0.9.24 — 2026-08-08

### Added

- **The tasks tab shows how many tasks are still waiting.** The size of a
  session's backlog was only visible by opening the view.

## 0.9.23 — 2026-08-08

### Added

- **A side-by-side diff, with the two sides scrolled independently.** The
  columns are kept in step by what pairs with what, not by a shared position:
  where one side has nothing to show — a run of new lines, or lines only
  removed — it waits while the other runs past, and picks up again at the far
  end. A band between the panes joins each change to what it replaced, in the
  colour of the change and coming to a point on the side it does not appear
  on, so "three lines became one" is read across rather than counted.
- **Revert a single block, not just a whole hunk.** The `»` arrows now work in
  the whole-file view as well, where a file arrives from git as one hunk and
  reverting used to mean discarding every change in it. After a revert the
  view returns to where that block was instead of jumping to the top of the
  file.
- **Switching tabs and back resumes the diff where you left it** — the file,
  the scroll position, and the change you were stepping through.

### Fixed

- **Reverting a change at the very end of a file failed** with "patch does not
  apply", leaving the change in place.

## 0.9.22 — 2026-08-07

### Added

- **A quick-jump window on `Ctrl+J`** — a hand-ordered list of the tabs and
  sessions you keep returning to. The first nine answer to the number keys, so
  the order is the point: arrange it and "3" is always the build tab. The
  arrows walk the rest, including everything past nine. `Alt+J` adds what is
  on screen, and both the tab and session context menus offer the same.
  Entries can be reordered by dragging or with `Alt+↑↓`, given a note of your
  own with `F2`, and each row shows whether it is busy, waiting or idle. An
  entry whose session has stopped keeps its place rather than renumbering
  everything below it.
- **Terminal tabs remember where you left them** (from 0.9.21), now also
  restored when a single tab is restarted rather than the whole session.

### Fixed

- **A tab you were not looking at could come back missing its scrollback.**
  Output held for a hidden tab was discarded entirely once it passed a limit,
  and the limit was sized for plain text rather than for an agent redrawing
  its screen many times a second. The newest output is now kept and only the
  oldest falls away, and closing a tab releases what it was holding.

## 0.9.21 — 2026-08-06

### Added

- **Terminal tabs remember where you left them.** A terminal tab you had
  navigated into a subdirectory used to come back at the project root, so you
  had to find your way there again. Agent tabs keep their configured
  directory, since that is part of what identifies the conversation they
  resume.
- **The shell a terminal tab runs is selectable** in Settings → Terminal. On
  Windows that means Command Prompt or PowerShell; elsewhere the list is the
  shells the system actually has.

### Fixed

- **A restarted terminal tab could start the wrong shell — or none at all.**
  Creating a tab lets the multiplexer pick the shell, but restarting one had
  to name it, and the name it used was the `$SHELL` variable. Windows has no
  `$SHELL`, so every restart asked for bash and got an empty pane that died on
  arrival. On Linux and macOS the tab could quietly come back running a
  different shell from the one it was created with, since tmux starts the
  shell from your account entry and ignores `$SHELL`.
- **Two settings sections were both called "Megjelenés" in Hungarian.** The
  second one is the terminal's rendering options, and now says so.

## 0.9.20 — 2026-08-06

### Fixed

- **The dictation log never wrote anything, in any release.** The file was
  opened by a function nobody called, so every line was discarded — turning
  logging on in Settings changed nothing and the log stayed empty. Anyone
  looking there for the reason a dictation had failed found nothing at all.
  It now records what happened, and failures are written whether or not
  verbose logging is switched on: a failure is discovered after the fact,
  when turning logging on and reproducing it is no longer possible.
- **A failed dictation blamed the API key, whatever the actual cause.** Google
  reports an expired key and a malformed request under the same error code, so
  everything from an audio problem upwards was reported as an invalid or
  expired key — sending you to check the one thing that was fine. Failures now
  say what Google actually said, and only name the key when the key is the
  problem.

## 0.9.19 — 2026-08-05

### Added

- **The log has its own dialog**, opened from Settings → Maintenance, wide
  enough to read a stack trace without wrapping. It shows either the
  application log or the dictation log, filters by text, and hides the noisiest
  polling lines by default so what is left is worth reading. Each log can be
  cleared when it has served its purpose.
- **Dictation writes to a log of its own.** Its diagnostics used to go to the
  terminal, which is nowhere at all when the app is started from the desktop —
  the one place a dictation problem could be explained was the one place nobody
  was looking.

### Fixed

- **Dictation could fail silently in streaming mode.** A rejected API key, an
  exhausted quota, or a dropped connection ended the stream without a word: the
  microphone level kept moving, so it looked like it was working while nothing
  was being transcribed. Every one of those now says what happened and what to
  do about it. API mode already reported a bad key; the two modes now agree.
- **Some error messages came out wrong or blank.** The backend was sending
  finished sentences where the interface expected translation keys, and two of
  the keys it did send were not defined in any language. Both sides now use the
  same keys, and all seven exist in all 20 languages.
- **Error messages could be hidden behind the dialog that caused them.** A
  dictation failure reported while the settings dialog was open — which is
  exactly where dictation is set up and tested — was drawn underneath it.
- **The settings dialog could freeze on the Dictation tab.** An empty list of
  problems arrived as nothing at all rather than as an empty list, which stopped
  the interface redrawing: the window stayed up, hover still worked, and
  nothing else responded.
- **Dictation could hang the app for good when the sound server was wedged.**
  Eight calls out to `pactl` had no time limit, so any one of them that never
  returned took the app with it. They now give up after three seconds.
- **The log could grow without bound.** One measured run had reached 68,266
  lines; it is now capped, and truncating it no longer leaves the file padded
  with empty space.
- **The API key could not be checked for typos.** It is now revealable with an
  eye button, like a password field.

## 0.9.18 — 2026-08-05

### Added

- **The application log is viewable from Settings → Maintenance**, with buttons
  to refresh it, copy it, and open the folder it lives in. It shows the end of
  the current run, which is where the explanation for something going wrong
  usually is.

### Fixed

- **Forking could hang with no way out.** The call that branches a conversation
  had no time limit, and it replays the whole conversation before answering — a
  stalled one left the dialog spinning indefinitely. It now gives up after
  three minutes and says so, and a refusal from Claude is reported in its own
  words rather than as "exit status 1".

## 0.9.17 — 2026-08-05

### Fixed

- **Forking a conversation branched the wrong one from any tab but the first.**
  Fork read the session's main window every time, so working in a second Claude
  tab and pressing Fork produced a branch of a different conversation — under
  the name you had chosen for the work in front of you, and without any sign
  that anything was wrong. The tab you are on is now the one that gets branched.
- **The Fork button appeared on tabs that have no conversation** — a terminal
  tab inside a Claude session — and was missing from Claude tabs inside a
  session of another agent.
- **A fork that could not start left a session behind that could never run.**
  The dialog closed as though it had worked. It now checks what it needs before
  creating anything, and reports the failure instead of logging it.
- **A forked tab started without the session's arguments**, so the branch ran
  differently configured from the tab it came from. It also failed to launch
  when the conversation was held by a background agent.
- **The new tab was created but not opened** — you had to go and find it.
- **The API key in Settings can be revealed** with an eye button, for checking
  a paste.

## 0.9.16 — 2026-08-05

### Added

- **Review a change inside the file it lives in.** The diff showed a few lines
  either side of each change, which is enough to see what changed and rarely
  enough to judge it. It now opens on the whole file with the changes marked,
  as an IDE does, with a button back to the previous view. Long files stay
  affordable because only the visible lines are rendered — which also removes
  the 2000-line cap that used to truncate large diffs.
- **Step through a review.** `↑`/`↓` in the file header, or `Ctrl+F7` and
  `Ctrl+Shift+F7`, move between changes — running past the end of a file into
  the next one, and past the last back to the first. The file a step will move
  to is named at the edge it moves towards.
- **The diff can sit above what you are working on** instead of replacing it,
  on a divider you can drag. It is available above the terminal, the notes, the
  file browser and the task list.
- **Syntax colouring in the diff**, reusing the grammars the file browser
  already loads. Kotlin, Java, C#, C, C++, Scala, Dart, PHP, Ruby, Lua and
  Swift are new — and Go, which was barely coloured at all.
- **Every keyboard shortcut is editable**, in Settings → Shortcuts. The help
  dialog is generated from the same list, so it always shows what the keys
  actually do. Shortcuts can be switched off; the few whose meaning comes from
  context (`Esc`, `Enter`, `/`) are shown but fixed.
- **The task list works without Task Master.** Tasks are stored by the app
  itself, so adding, editing, completing and ordering them never needed the
  integration — but the whole view was hidden with it. Only the AI-backed
  actions are gated now. Finished tasks can be ordered by when they were ticked
  off.
- **The app says when it is closing down.** Shutdown saves each session's
  place, detaches cleanly and reaps what it started, which takes long enough to
  look like a hang.

### Fixed

- **Dropdowns ran off the bottom of the window**, and what was past the edge
  could neither be seen nor scrolled to. They open upwards when there is no room
  below.
- **Sending a task to an agent pressed Escape first**, to dismiss an
  autocomplete popup. Claude Code reads that as "clear the composer", so the
  text just pasted was discarded and the Enter that followed submitted nothing.
- **The weekly usage limits showed no reset time**, and the ones that did showed
  a time with no date — which says nothing for a limit that resets days away.
- **Gradient session colours previewed as a solid bar** with the name invisible
  inside it.
- **Live values on the dashboard did not update.** The busy/waiting indicators
  and tab rows on each card kept whatever they were first drawn with while the
  sidebar beside them changed.
- **Editing a task reported that Task Master was turned off** when saving.
- **Clicking the tab you are already on** did nothing unless the diff was open;
  it returns to the terminal from any view.
- **Task dialogs opened with focus on a header button** rather than the field
  being filled in.

## 0.9.15 — 2026-08-04

### Added

- **The app says when the terminal multiplexer is missing, instead of failing
  around it.** Every session runs inside tmux (Linux, macOS) or psmux
  (Windows), and neither was ever checked for — so creating a session appeared
  to work, saved the session, and only then failed, leaving a permanent entry
  in the sidebar for a session that had never run and never could. A banner now
  says what is missing and gives the command that installs it. On Windows it
  also offers to install psmux with winget, which needs no administrator
  rights. The `.deb` and `.rpm` packages depend on tmux, so a package install
  never sees this.

### Fixed

- **The open tab could not be clicked while the diff was showing.** Clicking
  the tab you were already on did nothing, so with the diff open there was no
  way back to it by mouse. Introduced in 0.9.13, along with the fix that keeps
  the diff open when switching between tabs.

## 0.9.14 — 2026-08-04

### Fixed

- **Windows: the terminal was slow to catch up after resizing the window.**
  Every size change ran three separate multiplexer processes, each costing
  20-31ms here, and one of them re-derived a size that had just been set — from
  the containing window rather than the pane, so on a resize it fought the value
  it followed. Maximising walks through sizes, and they all arrived on the same
  lock keystrokes use, so the pane stopped accepting typing while it caught up.
  One process runs on that path now, and the pane-size check that used to follow
  it happens shortly afterwards, off the interactive path.

## 0.9.13 — 2026-08-04

### Fixed

- **Switching to another conversation inside a tab was not noticed.** Both
  Claude and Codex let you move to a different conversation from inside a
  running session, without restarting anything — so the id recorded when the tab
  opened still pointed at the conversation you had left, and restarting the tab
  reopened that one, or an empty one. Each tab now follows what its agent is
  actually on. For Claude this took three fixes: detection was inspecting the
  MCP servers a tab had spawned rather than the agent itself, it was reading the
  arguments the process was started with rather than what the agent reports, and
  both the poll and the save step were discarding a detected change because a
  value was already stored.
- **Stray keystrokes reached agents that were not expecting them.** The app sent
  a redraw keystroke automatically — after a resize, from a pane-size check on a
  timer, and once when a tab attached. It only means "redraw" to a program that
  chooses to read it that way: Codex's `/resume` picker took it as a keystroke
  and cleared its own screen, and Claude Code turned a run of them into a
  `/clear` typed into the composer. Nothing sends one automatically now; a
  resize signals the program on its own, which is what makes it lay itself out
  again. The Refresh button still sends one.
- **Leftover characters after returning to a background tab.** A hidden tab's
  output was dropped rather than held, so the multiplexer believed the tab was
  up to date and sent only what it thought had changed. Output is now kept while
  a tab is in the background and replayed when it comes back.
- **The diff closed when switching tabs.** Each tab already remembered whether
  it was left on the diff, but the switch itself cleared that memory — and
  cleared it for the tab being opened rather than the one being left, so the
  diff never survived either way. `Ctrl+PageUp`/`PageDown` behaves the same as
  clicking a tab.

## 0.9.12 — 2026-08-04

### Added

- **Activity detection patterns can be corrected without a release.** The
  phrases that tell the app an agent is working or waiting for an answer were
  compiled in, so when Claude or Codex reworded a prompt the app stopped
  noticing that agent waiting — and the fix had to wait for a new version. They
  live in a file now, which ships inside the binary and is refreshed from the
  repository in the background. **Settings → Maintenance** has a manual refresh,
  showing the version in force and whether anything changed.
- A changelog, and release notes taken from it. Every release page previously
  carried the same description of the app rather than what had changed.

### Fixed

- **Windows: the installer named "asmgr-desktop" as its publisher.** No company
  name was set, so Wails fell back to the project name. It says "izll" now.
  SmartScreen will still warn — that needs a code signing certificate — but the
  publisher is no longer the project's internal name.

## 0.9.11 — 2026-08-03

### Fixed

- **Windows: the Start menu shortcut was not created.** The per-user switch in
  0.9.10 set the installer's execution level, but the Wails installer macros read
  a separate constant to decide between the all-users and per-user shell folders.
  That constant still said "admin", so an installer running without elevation
  aimed its shortcut at a Start menu it could not write to — and NSIS does not
  report that as an error.
- **Windows: an older system-wide install was not always found.** Its registry
  entry may sit in the 32-bit view rather than the 64-bit one, and an install can
  survive on disk with no registry entry at all. Both are checked now, so the
  installer can offer to remove the old copy instead of leaving it behind.

## 0.9.10 — 2026-08-03

### Fixed

- **Windows: updating in place failed with "Access is denied".** The app writes
  the new build beside the running executable and swaps it, which Program Files
  does not allow without elevation. The installer is per-user now, so neither
  installing nor updating asks for administrator rights, and the quiet background
  update the other platforms have works here too. An existing system-wide install
  is detected and can be removed during setup.
- **macOS: the app was listed as "asmgr-desktop".** Finder and Launchpad take
  that from the bundle's directory name rather than from its display name, so the
  bundle is named after the product now. Updating from an older release still
  works: the updater finds a bundle by its `.app` extension rather than by name,
  and carries the new name across.

## 0.9.9 — 2026-08-03

### Fixed

- **Leftover characters after switching back to a tab.** A hidden tab's output is
  dropped at the source, so xterm holds the frame from when the tab was hidden,
  while tmux believes the client is up to date and sends only what it considers
  changed. Neither a refresh nor a redraw keystroke can clear those leftovers,
  because tmux does not know they are there. The client clears its own screen on
  return now, and the redraw is sent immediately rather than after a delay.
- **Every file in the diff was labelled "modified", new ones included.** The file
  list is built from `git diff --numstat`, which reports line counts and a path
  and nothing else; the file's actual status is read alongside it now.

### Added

- A returning tab shows a spinner until its first output arrives, so a slow pane
  is distinguishable from a hang.
- The diff list opens on modified files. One repository in daily use here has ten
  modified files against 2291 untracked ones from an IDE directory, which buried
  the work being reviewed.

## 0.9.8 — 2026-08-03

Everything below was developed under the 0.9.7 tag, whose release build failed
type-checking before producing any artifacts — there is no 0.9.7 release.

### Fixed

- **Accented characters, box drawing and emoji arrived mangled.** A GUI launch
  inherits no locale, so tmux was not running in UTF-8 mode. The pane's own
  contents were correct throughout, which is why this looked like a font or
  renderer problem and was chased through renderers, Unicode tables, glyph caches
  and font stacks first.
- **Panes kept the size they were created with.** The attach target is replaced
  by a session id so it resolves exactly, but the checks gating the resize, the
  redraw and the mirror cleanup still compared it against a name, so none of them
  ran. A client refresh never ran either: it takes a client, not a session name.
- **A stray "/clear" appeared in Claude Code's composer.** The keystroke that
  makes a terminal program redraw itself is input, and several arriving close
  together — from a resize, a tab switch, and the resize that follows one — were
  read as a command. Redraws are coalesced per tab now.
- **The diff view never finished loading while a build was writing files.** It
  fetched the entire diff up front, then fetched it again to build the file list.
  Files are listed first and loaded one at a time when opened.
- **macOS: agents were reported as not installed.** A GUI launch inherits no PATH
  either, so Homebrew and user bin directories were not searched.
- **macOS: the terminal stayed at 80×24 inside a large window.**
- **Windows: the terminal was unusable with more than one tab.**

### Added

- Open the current directory in the file manager, from the status bar.
- A terminal font selector, and a per-platform renderer default: the canvas
  renderer drops characters on macOS and Windows, so those use DOM.
- Optionally reopen the session that was selected at shutdown.
- The diff file list is grouped by status, with filter buttons.
- macOS no longer asks for Accessibility permission when dictation is off.

## 0.9.6 — 2026-07-29

### Added

- **Windows terminal support without tmux**, driving psmux's control mode over
  pipes. This is what makes the Windows build usable at all: sessions attach,
  keystrokes are delivered, and panes are sized and repainted.

### Fixed

- Attaching directly where the multiplexer cannot mirror a window, and refusing
  to attach to a session that is not running.
- Paths are split on backslashes too, so Windows directories are handled.
- External commands no longer flash a console window on Windows.

## 0.9.5 — 2026-07-28

### Added

- Read and edit files with CodeMirror 6.
- Trashed sessions expire after a configurable period.
- Jump to a favourite with `Ctrl+Shift+1..7`.
- The sidebar width is remembered, and resets on double-click.

### Fixed

- The file browser keeps its place across tab and session switches.
- A tab's note is marked on the Notes tab rather than in the status bar.

## 0.9.4 — 2026-07-27

### Added

- Save a session's arrangement as a reusable template.
- Search files by name and content in the browser.

### Fixed

- Context menus stay on screen, and only one opens at a time.

## 0.9.3 — 2026-07-27

### Added

- A read/write file browser view, with files coloured by type and their contents
  highlighted.
- The diff file list can be shown as a directory tree.
- Each tab remembers which view it was left on.
- A session's colour is reachable from its own context menu.

## 0.9.2 — 2026-07-27

### Added

- The session's git branch is shown, following the pane's real directory.
- Groups can be reordered and coloured.

## 0.9.1 — 2026-07-27

### Added

- The interface accent colour can be changed.

### Fixed

- The black block beside the sidebar scrollbar.
- The settings dialog no longer resizes between tabs.

## 0.9.0 — 2026-07-27

### Added

- A library of saved commands.
- The terminal font size is adjustable, per tab, and can be reset.
- The view and status bars can be hidden per tab.

### Fixed

- Codex waiting for an answer is noticed.

## 0.8.0 — 2026-07-26

### Added

- Export sessions to a file and import them back.
- Updates install in place, with the notice staying visible.

## 0.7.9 — 2026-07-26

### Fixed

- The update check reports what it found.

## 0.7.8 — 2026-07-26

### Added

- Browse the diff by file and revert individual changes.
- Updates are checked for once a day in the background.

### Fixed

- The diff is shown only where there is something to diff.

## 0.7.7 — 2026-07-25

### Fixed

- An unusable GPU is detected by probing it rather than by inspecting devices.

## 0.7.6 — 2026-07-25

### Added

- All 19 translations completed.
- The YOLO and resume badges can be switched off.

### Fixed

- Starting on machines without a usable GPU.

## 0.7.5 — 2026-07-25

### Added

- Sessions reopen on the tab they were left on.
- Terminal colour palettes, with scheme import.
- Plain terminal sessions, with no agent.

## 0.7.4 — 2026-07-25

### Fixed

- Codex sessions survive a tab restart.

## 0.7.3 — 2026-07-20

### Added

- Session recovery, split terminals, and a command palette.

## 0.7.2 — 2026-07-19

### Fixed

- A second instance can no longer kill another's terminals.
- Terminal cleanup is hardened against a crash in xterm's link handling.

## 0.7.1 — 2026-07-17

### Added

- Session search also filters the Favorites section.

## 0.7.0 — 2026-07-17

### Added

- Project activity statistics.
- An attention inbox with quick replies, and a background-agent manager.
- Per-tab working directories.
- Bulk start and stop for a group.
- Status lines can be toggled per tab in the session list.

### Fixed

- Claude sessions stuck in a background agent are released on resume.

## 0.6.0 — 2026-07-16

### Added

- A project dashboard with grouped session cards.
- Claude and GPT/Codex subscription usage on the dashboard.
- Notifications when an agent starts waiting for you.
- Terminal scrollback search (`Ctrl+Shift+L`).
- Per-tab colour customization.

### Fixed

- `Shift+Enter` inserts a newline instead of submitting.

## 0.5.2 — 2026-07-06

### Fixed

- Frameless window resizing under fractional scaling, and a stray black corner.
- A black terminal after stopping and starting a tab.

## 0.5.1 — 2026-06-25

### Added

- macOS and Windows builds.
- `.rpm` packages alongside `.deb`.

### Fixed

- tmux attaches when the app is launched from a desktop menu, where TERM is
  not set to anything usable.

## 0.5.0 — 2026-06-21

First public release.

### Added

- Multiple AI coding agents — Claude, Codex, Gemini, Aider and others — each in
  its own persistent terminal tab, backed by tmux.
- A YOLO button that follows the agent's live mode.
- A choice of terminal renderer.
