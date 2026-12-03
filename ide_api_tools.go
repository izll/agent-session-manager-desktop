package main

import (
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/izll/agent-session-manager-desktop/core/ideapi"
	"github.com/izll/agent-session-manager-desktop/core/view"
	"github.com/izll/agent-session-manager-desktop/session"
)

// The third part of the IDE's API: the saved commands, a tab's own command and Claude
// Code's background agents. Each does what the window's own button does.

var (
	errIDENoCommand      = ideapi.NotFound("there is no such command")
	errIDENoRunner       = ideapi.NotFound("the tab's folder does not suggest that command")
	errIDENoTabCommand   = ideapi.BadRequest("the tab has no command of its own")
	errIDECommandRuns    = ideapi.Conflict("the command is already running")
	errIDENoBackground   = ideapi.NotFound("there is no such background agent")
	errIDENoGroup        = ideapi.NotFound("there is no such group")
	errIDEAgentOnServers = ideapi.BadRequest("the agent runs on this computer: a session on a server cannot show it")
)

// tabReached is tab, with the connection open to the server it runs on, if it does. The
// app opens those in the background, and until then a running tab there looks stopped —
// and which is the session's own tab is the server's to say.
func (b *ideBackend) tabReached(id string, index int) (ideTab, error) {
	inst, err := b.app.storage.GetInstance(id)
	if err != nil {
		return ideTab{}, err
	}
	server := inst.ServerForWindow(index)
	if server == "" {
		return b.tab(id, index)
	}
	connection, err := b.app.connectionFor(server)
	if err != nil {
		return ideTab{}, ideRefusal(err)
	}
	if server == inst.ServerID {
		session.SetExecutor(id, connection.executor)
	} else {
		session.SetTabExecutor(id, server, connection.executor)
	}
	return b.tab(id, index)
}

// sessionsChanged tells the window and the subscribers, as change does.
func (b *ideBackend) sessionsChanged() {
	b.emit(ideSessionsChangedEvent)
	b.nudge()
}

// lastPass is the last sweep, if it was of the open project.
func (b *ideBackend) lastPass() view.SidebarUpdate {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.last.ProjectID != b.app.storage.GetActiveProjectID() {
		return view.SidebarUpdate{}
	}
	return b.last
}

func (b *ideBackend) SavedCommands(project string) (out ideapi.CommandLibrary, err error) {
	err = b.read(project, func() error {
		library, err := b.app.GetCommands()
		if err != nil {
			return err
		}
		for _, c := range library.Commands {
			saved := ideapi.SavedCommand{ID: c.ID, Name: c.Name, Command: c.Command, Description: c.Description,
				GroupID: c.GroupID, Project: c.ProjectOnly, SendEnter: c.SendEnter, RunIn: c.RunIn}
			for _, p := range c.Placeholders {
				saved.Parameters = append(saved.Parameters, ideapi.CommandParameter(p))
			}
			out.Commands = append(out.Commands, saved)
		}
		for _, g := range library.Groups {
			out.Groups = append(out.Groups, ideapi.SavedCommandGroup{ID: g.ID, Name: g.Name})
		}
		return nil
	})
	return out, err
}

// RunSavedCommand runs a command where the library says. What is wrong is found before
// it is run: the app would open the tab first and only then fail.
func (b *ideBackend) RunSavedCommand(project, id string, index int, command string, values map[string]string) (at int, err error) {
	return b.runIn(project, id, index, func(pid string) (string, func() (int, error), error) {
		library, err := b.app.GetCommands()
		if err != nil {
			return "", nil, err
		}
		found := slices.IndexFunc(library.Commands, func(c SavedCommandInfo) bool { return c.ID == command })
		if found < 0 {
			return "", nil, errIDENoCommand
		}
		saved := library.Commands[found]
		if missing := session.Placeholders(session.Expand(saved.Command, values)); len(missing) > 0 {
			return "", nil, ideapi.BadRequest("still missing a value for: " + strings.Join(missing, ", "))
		}
		return saved.RunIn, func() (int, error) { return b.app.RunCommand(command, id, index, values, pid) }, nil
	})
}

func (b *ideBackend) Runners(project, id string, index int) (out []ideapi.Runner, err error) {
	err = b.read(project, func() error {
		found, err := b.suggested(id, index)
		for _, s := range found {
			out = append(out, ideapi.Runner{Tool: s.Tool, Name: s.Name, Command: s.Command, RunIn: s.RunIn, Saved: s.Added})
		}
		return err
	})
	return out, err
}

// suggested is what the files of a tab's folder suggest. Those of a server are not here
// to be read; a folder of the same path on this computer is another one.
func (b *ideBackend) suggested(id string, index int) ([]RunnerSuggestionInfo, error) {
	tab, err := b.tab(id, index)
	if err != nil || tab.remote() {
		return nil, err
	}
	return b.app.GetRunnerSuggestions(id, index)
}

// RunRunner runs a suggestion without saving it, which the window has no button for. It
// takes only what the folder suggests now, and runs it as the saved command would.
func (b *ideBackend) RunRunner(project, id string, index int, command string) (at int, err error) {
	return b.runIn(project, id, index, func(pid string) (string, func() (int, error), error) {
		found, err := b.suggested(id, index)
		if err != nil {
			return "", nil, err
		}
		i := slices.IndexFunc(found, func(s RunnerSuggestionInfo) bool { return s.Command == command })
		if i < 0 {
			return "", nil, errIDENoRunner
		}
		name := found[i].Name
		return found[i].RunIn, func() (int, error) {
			switch found[i].RunIn {
			case session.RunInNewTab:
				return b.app.runCommandInNewTab(id, index, name, command, "", pid)
			case session.RunInBackground:
				return b.app.runCommandInBackground(id, index, name, command, pid)
			}
			return ideapi.NoTab, b.app.typeCommandIntoTab(id, index, command, true, pid)
		}, nil
	})
}

// runIn runs what plan finds, where it says, if a command can run there now.
func (b *ideBackend) runIn(project, id string, index int, plan func(pid string) (target string, run func() (int, error), err error)) (at int, err error) {
	at = ideapi.NoTab
	err = b.act(project, func(pid string) error {
		target, run, err := plan(pid)
		if err != nil {
			return err
		}
		tab, err := b.tabReached(id, index)
		if err != nil {
			return err
		}
		placed, _ := tab.inst.TabPlacement(index)
		switch {
		case target == session.RunInCurrent:
			err = tab.live()
		case target == session.RunInBackground && !session.BackgroundNeedsATab(runtime.GOOS, placed):
		case !tab.sessionRuns() && !tab.elsewhere():
			err = errIDENotRunning
		}
		if err != nil {
			return ideRefusal(err)
		}
		at, err = run()
		// A new tab stays though nothing could be typed into it, and then no
		// index comes back with the error.
		if at != ideapi.NoTab || target == session.RunInNewTab {
			b.sessionsChanged()
		}
		return ideRefusal(err)
	})
	return at, err
}

// tabCommand is the command a tab is the home of.
func (t ideTab) command() (string, error) {
	command, has := t.inst.RunnerCommandFor(t.index)
	if !has {
		return "", errIDENoTabCommand
	}
	if !t.sessionRuns() && !t.elsewhere() {
		return command, errIDENotRunning
	}
	return command, nil
}

// TabCommand asks the pane whether the command runs, where the window's button goes by
// the pane alone: a shell whose command has ended would count as running.
func (b *ideBackend) TabCommand(project, id string, index int) (out ideapi.TabCommand, err error) {
	err = b.read(project, func() error {
		tab, err := b.tab(id, index)
		if err != nil {
			return err
		}
		command, err := tab.command()
		if command == "" {
			return nil
		}
		out = ideapi.TabCommand{Command: command, State: ideapi.TabCommandStopped}
		if err != nil {
			return nil
		}
		if tab, err = b.tabReached(id, index); err != nil {
			return err
		}
		if tab.inst.RunnerCommandRunning(index) {
			out.State = ideapi.TabCommandRunning
			return nil
		}
		for _, seen := range b.lastPass().TabStatuses[id] {
			if seen.WindowIdx == index && seen.RunState == ideapi.TabCommandFailed {
				out.State = ideapi.TabCommandFailed
			}
		}
		return nil
	})
	return out, err
}

func (b *ideBackend) StartTabCommand(project, id string, index int) error {
	return b.change(project, func(pid string) error {
		tab, err := b.tabReached(id, index)
		if err != nil {
			return err
		}
		if _, err := tab.command(); err != nil {
			return err
		}
		if tab.inst.RunnerCommandRunning(index) {
			return errIDECommandRuns
		}
		return ideRefusal(b.app.StartTabCommand(id, index, pid))
	})
}

// StopTabCommand stops it as ■ does: asked first, then taken down with its pane, which
// takes up to a few seconds. One that does not run is left.
func (b *ideBackend) StopTabCommand(project, id string, index int) error {
	return b.change(project, func(pid string) error {
		tab, err := b.tabReached(id, index)
		if err != nil {
			return err
		}
		if _, err := tab.command(); err != nil {
			return err
		}
		return ideRefusal(b.app.StopTabCommand(id, index, pid))
	})
}

// BackgroundAgents are this computer's, whatever project they were started from, as the
// window lists them.
func (b *ideBackend) BackgroundAgents(project string) (out []ideapi.BackgroundAgent, err error) {
	err = b.read(project, func() error {
		for _, a := range b.app.ListBackgroundAgents() {
			started := ""
			if a.StartedAt > 0 {
				started = ideTime(time.UnixMilli(a.StartedAt))
			}
			out = append(out, ideapi.BackgroundAgent{ID: a.ID, Conversation: a.SessionID, PID: a.PID, Folder: a.Cwd,
				Name: a.Name, Status: a.Status, StartedAt: started})
		}
		return nil
	})
	return out, err
}

// backgroundAgent finds an agent that runs. Claude Code answers a stop or an attach of
// one that does not as if it had been done.
func (b *ideBackend) backgroundAgent(agent string) (BackgroundAgentInfo, error) {
	if bgAgentIDRe.MatchString(agent) {
		for _, a := range b.app.ListBackgroundAgents() {
			if a.ID == agent {
				return a, nil
			}
		}
	}
	return BackgroundAgentInfo{}, errIDENoBackground
}

func (b *ideBackend) BackgroundAgentLog(project, agent string) (text string, err error) {
	err = b.read(project, func() error {
		if !bgAgentIDRe.MatchString(agent) {
			return errIDENoBackground
		}
		text, err = b.app.GetBackgroundAgentLogs(agent)
		return err
	})
	return text, err
}

// AttachBackgroundAgent shows an agent in a tab of id, or in a session of its own in
// the agent's folder.
func (b *ideBackend) AttachBackgroundAgent(project, agent, id, group, name string) (at ideapi.Fork, err error) {
	err = b.change(project, func(pid string) error {
		found, err := b.backgroundAgent(agent)
		if err != nil {
			return err
		}
		if id != "" {
			inst, err := b.app.storage.GetInstance(id)
			if err != nil {
				return err
			}
			if inst.ServerID != "" {
				return errIDEAgentOnServers
			}
			if inst.Status != session.StatusRunning {
				return errIDENotRunning
			}
			index, err := b.app.AttachBackgroundAgentAsTab(id, agent, name, pid)
			at = ideapi.Fork{SessionID: id, Index: index}
			return ideRefusal(err)
		}
		if err := b.groupExists(group); err != nil {
			return err
		}
		made, err := b.app.AttachBackgroundAgent(agent, found.Cwd, name, group, pid)
		if err != nil {
			return ideRefusal(err)
		}
		// Again: the app's own method saves the session over the group it set.
		if group != "" {
			if err := b.app.AssignToGroup(made, group, pid); err != nil {
				return err
			}
		}
		inst, err := b.app.storage.GetInstance(made)
		if err != nil {
			return err
		}
		at = ideapi.Fork{SessionID: made, Index: inst.GetMainWindowIndex()}
		return nil
	})
	return at, err
}

// groupExists refuses a group that is gone: the app would leave the session out of all
// of them and only log it.
func (b *ideBackend) groupExists(group string) error {
	if group == "" {
		return nil
	}
	groups, err := b.app.storage.GetGroups()
	if err == nil && !slices.ContainsFunc(groups, func(g *session.Group) bool { return g.ID == group }) {
		err = errIDENoGroup
	}
	return err
}

func (b *ideBackend) StopBackgroundAgent(project, agent string) error {
	return b.act(project, func(pid string) error {
		if _, err := b.backgroundAgent(agent); err != nil {
			return err
		}
		return b.app.StopBackgroundAgent(agent, pid)
	})
}
