package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/izll/agent-session-manager-desktop/session"
)

// Git operations that change the repository from the app: commit, switch and
// create branches, stash, merge. This file is what they share — the way every
// one of them runs git, the guard that keeps them from rewriting files under a
// working agent, and the check for a merge left in progress.
//
// They run one at a time, in the push/pull slot (beginGitSync), and only for
// tabs on this computer (gitSyncRoot).

// Variables so a test can stop a command without waiting a minute.
var (
	// gitOpTimeout bounds an operation on the local repository. Nothing here
	// goes over the network; one that has not finished in this long is stuck
	// on a lock, a filesystem or a prompt that slipped through.
	gitOpTimeout = 30 * time.Second
	// gitOpCommitTimeout is longer: a commit runs the user's hooks and signing,
	// and a pre-commit hook that lints or tests can honestly take a while.
	gitOpCommitTimeout = 60 * time.Second
	// gitOpKillDelay is how long a command past its limit has to stop after it
	// was asked to, before it is killed.
	gitOpKillDelay = 5 * time.Second
)

const (
	// workingTabReaders caps the screens read at once by the busy guard. Each
	// read is a capture and may wait out a spinner; one at a time made the
	// guard as slow as all of them together.
	workingTabReaders = 8
)

var errMergeInProgress = errors.New("error.gitMergeInProgress")

// runGitOp runs one git command in root and returns its combined output. args
// begin with the subcommand, which sets the time limit.
//
// Nothing can be asked of the user: stdin is closed, there is no terminal to
// open behind it, prompts are off, and the editor is "true" — a commit without
// a message then fails at once instead of waiting for an editor nobody sees.
// The output is git's in the C locale, which is what the detail shows.
func runGitOp(ctx context.Context, root string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, gitOpLimit(args))
	defer cancel()

	cmd := session.GitCommandContext(ctx, append([]string{"-C", root}, args...)...)
	cmd.Stdin = nil
	cmd.Env = gitOpEnv(os.Environ())
	// Asked to stop first, so git takes its index.lock away; killed only if
	// it is still there after the grace period. A hook's child holding the
	// output pipe is cut off then too.
	stopGitOpGently(cmd, gitOpKillDelay)
	var output boundedProjectGitOutput
	cmd.Stdout = &output
	cmd.Stderr = &output
	err := cmd.Run()
	text := string(output.data)
	if err == nil {
		return text, nil
	}
	message := gitSyncMessage(text)
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		message = strings.TrimSpace(message + "\n" + fmt.Sprintf("(stopped after %s)", gitOpLimit(args)))
	case message == "":
		message = err.Error()
	}
	return text, fmt.Errorf("error.gitOpFailed|%s", keyDetail(message))
}

// gitOpLimit is the time limit for a command whose arguments are args.
func gitOpLimit(args []string) time.Duration {
	if len(args) > 0 && args[0] == "commit" {
		return gitOpCommitTimeout
	}
	return gitOpTimeout
}

// gitOpEnv is environ with every way of asking the user switched off.
func gitOpEnv(environ []string) []string {
	forced := []string{
		"GIT_TERMINAL_PROMPT=0",
		"GIT_EDITOR=true",
		"GIT_MERGE_AUTOEDIT=no",
		"LC_ALL=C",
	}
	overridden := map[string]bool{}
	for _, entry := range forced {
		name, _, _ := strings.Cut(entry, "=")
		overridden[name] = true
	}
	env := make([]string, 0, len(environ)+len(forced))
	for _, entry := range environ {
		if name, _, _ := strings.Cut(entry, "="); !overridden[name] {
			env = append(env, entry)
		}
	}
	return append(env, forced...)
}

// keyDetail makes text fit to travel after a key: the interface splits the
// error at "|", and everything after a second one would be lost.
func keyDetail(text string) string {
	return strings.ReplaceAll(text, "|", "¦")
}

// mergeInProgress reports whether root's work tree is in the middle of a
// merge: one that stopped on conflicts, started here or by anyone else.
func mergeInProgress(root string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), gitHistoryTimeout)
	defer cancel()
	output, err := runGitStdout(ctx, root, "rev-parse", "-q", "--verify", "MERGE_HEAD")
	return err == nil && strings.TrimSpace(output) != ""
}

// ---------------------------------------------------------------------------
// Busy guard

// TabActivity is one running agent tab, read at the moment it was asked for.
type TabActivity struct {
	SessionName string
	TabName     string
	// Dir is the tab's working directory.
	Dir string
	// Activity is "busy", "waiting" or "idle".
	Activity string
	// Readable is false when the tab's screen could not be read, so its
	// Activity says nothing.
	Readable bool
}

// workingTabs lists every running agent tab of this app — every session of
// every project, and those in none — each read now. A variable so tests can
// put their own tabs in its place.
var workingTabs = func(ctx context.Context, a *App) ([]TabActivity, error) {
	return a.localWorkingTabs(ctx)
}

// guardWorkTree refuses an operation that rewrites root's work tree while an
// agent works in it: busy, or waiting at a prompt, which is the middle of its
// task too. A tab whose state cannot be read refuses it as well — the guard
// errs on the side of the agent's work.
func (a *App) guardWorkTree(ctx context.Context, root string) error {
	tabs, err := workingTabs(ctx, a)
	if err != nil {
		return fmt.Errorf("error.gitAgentCheckFailed|%s", keyDetail(err.Error()))
	}
	tree := resolvedPath(root)
	var working, unknown []string
	for _, tab := range tabs {
		if tab.Dir == "" || !pathInside(tree, resolvedPath(tab.Dir)) {
			continue
		}
		switch {
		case tab.Activity == "busy" || tab.Activity == "waiting":
			working = append(working, fmt.Sprintf("%s (%s)", tabLabel(tab), tab.Activity))
		case !tab.Readable:
			unknown = append(unknown, tabLabel(tab))
		}
	}
	if len(working) > 0 {
		return fmt.Errorf("error.gitAgentWorking|%s", keyDetail(strings.Join(working, ", ")))
	}
	if len(unknown) > 0 {
		return fmt.Errorf("error.gitAgentUnknown|%s", keyDetail(strings.Join(unknown, ", ")))
	}
	return nil
}

func tabLabel(tab TabActivity) string {
	if tab.TabName == "" {
		return tab.SessionName
	}
	return tab.SessionName + " › " + tab.TabName
}

// resolvedPath is path made absolute with its symlinks resolved, so a
// repository opened through a link is the same place as its real path. A path
// that no longer exists is only cleaned.
func resolvedPath(path string) string {
	absolute, err := filepath.Abs(path)
	if err != nil {
		absolute = filepath.Clean(path)
	}
	if real, err := filepath.EvalSymlinks(absolute); err == nil {
		return real
	}
	return absolute
}

// pathInside reports whether path is root or below it.
func pathInside(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil || filepath.IsAbs(rel) {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// liveWindow is one window the local multiplexer has running.
type liveWindow struct {
	// main says the window carries the session's own-window marker.
	main bool
	// path is the pane's current directory, as the multiplexer reports it.
	path string
}

// agentTab is one tab of a session to read for the guard.
type agentTab struct {
	index int
	name  string
	dir   string
}

// The multiplexer as the guard reads it. Variables so tests answer in its
// place: no test reads the user's tmux.
var (
	listLiveWindowsOutput = func(ctx context.Context) ([]byte, error) {
		return session.LocalExecutor.Output(ctx, "list-windows", "-a", "-F",
			"#{session_name}\t#{window_index}\t#{@asmgr_main}\t#{pane_current_path}")
	}
	snapshotLocalWindows = session.SnapshotLocalWindows
	readTabActivity      = func(ctx context.Context, inst *session.Instance, windowIdx int) (session.SessionActivity, bool) {
		return inst.DetectActivityForWindowWithValidityContext(ctx, windowIdx)
	}
)

// localWorkingTabs is workingTabs for real: one listing of the windows running
// on this computer, then a fresh screen read of each agent tab among them.
func (a *App) localWorkingTabs(ctx context.Context) ([]TabActivity, error) {
	if a == nil || a.storage == nil {
		return nil, errors.New("the sessions are not loaded")
	}
	live, err := listLiveWindows(ctx)
	if err != nil || len(live) == 0 {
		return nil, err
	}
	instances, err := a.instancesOfEveryProject()
	if err != nil {
		return nil, err
	}

	type read struct {
		inst *session.Instance
		tab  agentTab
	}
	var reads []read
	var running []*session.Instance
	for _, inst := range instances {
		windows := live[inst.TmuxSessionName()]
		if inst.ServerID != "" || windows == nil {
			continue
		}
		// Loaded for this call alone, so marking it is safe: the listing is
		// the fresher word on whether it runs.
		inst.Status = session.StatusRunning
		running = append(running, inst)
		for _, tab := range agentTabsOf(inst, windows) {
			reads = append(reads, read{inst: inst, tab: tab})
		}
	}
	snapshotLocalWindows(ctx, running)

	tabs := make([]TabActivity, len(reads))
	slots := make(chan struct{}, workingTabReaders)
	var wg sync.WaitGroup
	for i, r := range reads {
		wg.Add(1)
		go func(i int, r read) {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			activity, valid := readTabActivity(ctx, r.inst, r.tab.index)
			tabs[i] = TabActivity{
				SessionName: r.inst.Name,
				TabName:     r.tab.name,
				Dir:         r.tab.dir,
				Activity:    activityName(activity),
				Readable:    valid,
			}
		}(i, r)
	}
	wg.Wait()
	return tabs, nil
}

func activityName(activity session.SessionActivity) string {
	switch activity {
	case session.ActivityBusy:
		return "busy"
	case session.ActivityWaiting:
		return "waiting"
	}
	return "idle"
}

// instancesOfEveryProject loads the sessions of every project, and those in
// none. A project that cannot be loaded is an error, as not being able to list
// the projects is: the agent working in the repository may be among its
// sessions. (One deleted a moment ago refuses once; the next try lists it no
// more.)
func (a *App) instancesOfEveryProject() ([]*session.Instance, error) {
	data, err := a.storage.LoadProjects()
	if err != nil {
		return nil, err
	}
	ids := []string{""}
	for _, project := range data.Projects {
		if project != nil {
			ids = append(ids, project.ID)
		}
	}
	var all []*session.Instance
	for _, id := range ids {
		instances, _, err := a.storage.LoadAllForProject(id)
		if err != nil {
			return nil, fmt.Errorf("the sessions of project %q could not be loaded: %w", id, err)
		}
		for _, inst := range instances {
			if inst != nil {
				all = append(all, inst)
			}
		}
	}
	return all, nil
}

// listLiveWindows lists the windows of every session on this computer, by
// session name and window index, in one call.
//
// A listing that fails because the multiplexer has no server, or is not
// installed, means nothing runs. Any other failure — no answer in time, a
// socket it may not open — is not knowing, and is reported: the guard then
// refuses rather than guess.
func listLiveWindows(ctx context.Context) (map[string]map[int]liveWindow, error) {
	commandCtx, cancel := context.WithTimeout(ctx, session.TmuxCommandTimeout)
	defer cancel()
	output, err := listLiveWindowsOutput(commandCtx)
	if err != nil {
		if commandCtx.Err() != nil {
			return nil, fmt.Errorf("the multiplexer did not answer: %w", commandCtx.Err())
		}
		if noMultiplexerServer(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("the multiplexer's windows could not be listed: %s", multiplexerFailure(err))
	}
	return parseLiveWindows(string(output)), nil
}

// noMultiplexerServer reports whether a failed listing is tmux saying that no
// server runs — no socket, or a socket nobody listens on — or that tmux is not
// installed at all. Either way, no agent of this app can be running here.
func noMultiplexerServer(err error) bool {
	if errors.Is(err, exec.ErrNotFound) {
		return true
	}
	text := multiplexerFailure(err)
	if strings.Contains(text, "no server running on") {
		return true
	}
	return strings.Contains(text, "error connecting to") &&
		(strings.Contains(text, "No such file or directory") || strings.Contains(text, "Connection refused"))
}

// multiplexerFailure is what the multiplexer wrote when it failed, or the
// error itself when it wrote nothing.
func multiplexerFailure(err error) string {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		if text := strings.TrimSpace(string(exitErr.Stderr)); text != "" {
			return text
		}
	}
	return err.Error()
}

func parseLiveWindows(output string) map[string]map[int]liveWindow {
	live := map[string]map[int]liveWindow{}
	for _, line := range strings.Split(output, "\n") {
		fields := strings.SplitN(strings.TrimRight(line, "\r"), "\t", 4)
		if len(fields) != 4 || fields[0] == "" {
			continue
		}
		index, err := strconv.Atoi(fields[1])
		if err != nil {
			continue
		}
		if live[fields[0]] == nil {
			live[fields[0]] = map[int]liveWindow{}
		}
		live[fields[0]][index] = liveWindow{main: fields[2] == "1", path: fields[3]}
	}
	return live
}

// agentTabsOf picks a session's agent tabs whose windows are running here:
// not terminals or runners, not tabs on a server, not stopped ones.
//
// The main window is the one marked as such. Unmarked — an older session — or
// marked more than once, as psmux reports a window option on every window, it
// is any running window no followed tab claims: reading one too many is a
// screen read, missing the agent is a guard that does not guard.
func agentTabsOf(inst *session.Instance, live map[int]liveWindow) []agentTab {
	followed := map[int]bool{}
	for _, fw := range inst.FollowedWindows {
		followed[fw.Index] = true
	}
	var mains []int
	for index, window := range live {
		if window.main && !followed[index] {
			mains = append(mains, index)
		}
	}
	if len(mains) != 1 {
		mains = mains[:0]
		for index := range live {
			if !followed[index] {
				mains = append(mains, index)
			}
		}
	}
	sort.Ints(mains)

	var tabs []agentTab
	if inst.Agent != session.AgentTerminal {
		for _, index := range mains {
			tabs = append(tabs, agentTab{
				index: index,
				name:  inst.WindowName(),
				dir:   resolveTabWorkingDir(live[index].path, inst.Path),
			})
		}
	}
	listed := map[int]bool{}
	for _, fw := range inst.FollowedWindows {
		window, running := live[fw.Index]
		if !running || listed[fw.Index] || fw.Stopped || fw.RunCommand != "" ||
			fw.Agent == session.AgentTerminal || fw.RunsOn(inst.ServerID) != "" {
			continue
		}
		listed[fw.Index] = true
		configured := fw.WorkDir
		if configured == "" {
			configured = inst.Path
		}
		name := fw.Name
		if name == "" {
			name = string(fw.Agent)
		}
		tabs = append(tabs, agentTab{
			index: fw.Index,
			name:  name,
			dir:   resolveTabWorkingDir(window.path, configured),
		})
	}
	return tabs
}
