package main

import (
	"cmp"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/izll/agent-session-manager-desktop/core/actions"
	"github.com/izll/agent-session-manager-desktop/core/ideapi"
	"github.com/izll/agent-session-manager-desktop/session"
)

// The third part of the IDE's API: what the window's New Session and New Tab dialogs,
// its templates and its trash do. Everything that can be refused is, before anything is
// made: a session or a checkout left behind by a refusal is the user's to clean up.

// ideProjectsChangedEvent: the IDE made a project; the window's list of them is old.
const ideProjectsChangedEvent = "projects:changed"

// tellChanged tells the window and the subscribers about a change that is there although
// the call that made it failed.
func (b *ideBackend) tellChanged() {
	b.emit(ideSessionsChangedEvent)
	b.nudge()
}

func (b *ideBackend) Agents() ([]ideapi.AgentChoice, error) {
	var out []ideapi.AgentChoice
	for _, a := range b.app.GetAgents() {
		agent := session.AgentType(a.Type)
		out = append(out, ideapi.AgentChoice{ID: a.Type, Name: a.Name, Installed: a.Installed, InstallURL: a.InstallURL,
			SupportsYolo: a.SupportsAutoYes, SupportsResume: a.SupportsResume, SupportsFork: a.SupportsFork,
			SupportsArgs: takesExtraArgs(agent), NeedsCommand: agent == session.AgentCustom})
	}
	return out, nil
}

// takesExtraArgs: a terminal runs no agent, and a custom command has its own.
func takesExtraArgs(agent session.AgentType) bool {
	return agent != session.AgentTerminal && agent != session.AgentCustom
}

// localFolder is a folder of this computer as the app keeps it: absolute, and there.
func (b *ideBackend) localFolder(dir string) (string, error) {
	dir = strings.TrimSpace(dir)
	if rest, ok := strings.CutPrefix(dir, "~"); ok && (rest == "" || os.IsPathSeparator(rest[0])) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, rest)
	}
	if dir == "" {
		return "", ideapi.BadRequest("which folder is not said")
	}
	dir, err := b.app.checkFolderOn("", dir)
	if err != nil {
		return "", ideapi.BadRequest(err.Error())
	}
	return dir, nil
}

// ideLaunch is what is asked to run in a new session or tab.
type ideLaunch struct {
	agent              session.AgentType
	command, extraArgs string
	yolo, worktree     bool
	branch, resumeID   string
	// folder is on this computer, checked; "" for one on a server.
	folder string
}

// refusal says what the agent could not be started with. The app would leave most of it
// out, unsaid, or find out with a half-made session behind it.
func (l ideLaunch) refusal() error {
	config, known := session.AgentConfigs[l.agent]
	if !known && l.agent != session.AgentTerminal {
		return ideapi.BadRequest(fmt.Sprintf("there is no agent called %q", l.agent))
	}
	switch custom := l.agent == session.AgentCustom; {
	case custom && l.command == "":
		return ideapi.BadRequest("a custom agent needs its command")
	case !custom && l.command != "":
		return ideapi.BadRequest("only a custom agent takes a command")
	case l.extraArgs != "" && !takesExtraArgs(l.agent):
		return ideapi.BadRequest(fmt.Sprintf("%s takes no extra arguments", l.agent))
	case l.yolo && !config.SupportsAutoYes:
		return ideapi.BadRequest(fmt.Sprintf("%s has no YOLO mode", l.agent))
	case l.branch != "" && !l.worktree:
		return ideapi.BadRequest("a branch is made with a worktree only")
	case l.resumeID != "" && !config.SupportsResume:
		return ideapi.BadRequest(fmt.Sprintf("%s cannot resume a conversation", l.agent))
	}
	if l.folder == "" {
		return nil
	}
	if l.resumeID != "" && (!session.IsSafeResumeID(l.resumeID) || !session.ResumeIDExistsForDir(l.agent, l.resumeID, l.folder)) {
		return errIDENoConversation
	}
	if l.worktree && (&session.Instance{}).RepoRootOf(l.folder) == "" {
		return ideapi.BadRequest(ideText("error.worktreeNeedsRepo"))
	}
	return notInstalled(&session.Instance{Agent: l.agent, CustomCommand: l.command})
}

func notInstalled(inst *session.Instance) error {
	if err := session.CheckAgentCommand(inst); err != nil {
		return ideapi.Conflict(err.Error())
	}
	return nil
}

// knownGroup refuses a group there is not: the app would store it, and the session would
// show in none.
func (b *ideBackend) knownGroup(id string) error {
	if id == "" {
		return nil
	}
	groups, err := b.app.storage.GetGroups()
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(groups, func(g *session.Group) bool { return g.ID == id }) {
		return ideapi.BadRequest("there is no such group")
	}
	return nil
}

// freeSessionName refuses a name a session has: the storage does too, in an error like
// any other, and after the checkout was made.
func (b *ideBackend) freeSessionName(name string) error {
	instances, _, err := b.app.storage.LoadAll()
	if err != nil {
		return err
	}
	if slices.ContainsFunc(instances, func(inst *session.Instance) bool { return inst.Name == name }) {
		return ideapi.Conflict(fmt.Sprintf("there is a session called %q already", name))
	}
	return nil
}

// ComposeSession makes a session as the New Session dialog does.
func (b *ideBackend) ComposeSession(project string, req ideapi.NewSession) (out ideapi.Session, err error) {
	return b.makeSession(project, req.GroupID, req.ResumeID, req.Start, func(pid string) (string, error) {
		if req.ResumeID != "" && req.Start != nil && !*req.Start {
			return "", ideapi.BadRequest("a conversation is resumed by starting on it")
		}
		folder, err := b.localFolder(req.Path)
		if err != nil {
			return "", err
		}
		command, args, branch := strings.TrimSpace(req.Command), strings.TrimSpace(req.ExtraArgs), strings.TrimSpace(req.Branch)
		launch := ideLaunch{agent: session.AgentType(req.Agent), command: command, extraArgs: args, yolo: req.Yolo,
			worktree: req.Worktree, branch: branch, resumeID: req.ResumeID, folder: folder}
		if err := launch.refusal(); err != nil {
			return "", err
		}
		name := cmp.Or(strings.TrimSpace(req.Name), filepath.Base(folder))
		if err := b.freeSessionName(name); err != nil {
			return "", err
		}
		made, err := actions.CreateSession(b.app.actionDeps(), actions.NewSession{
			Name: name, Path: folder, Agent: launch.agent,
			AutoYes: req.Yolo, ExtraArgs: args, CustomCommand: command, Worktree: req.Worktree, Branch: branch,
		}, pid)
		if err != nil {
			return "", err
		}
		return made.ID, nil
	})
}

// makeSession makes a session, puts it into its group and starts it. What fails after it
// was made leaves it in the list, as in the window, and says so.
func (b *ideBackend) makeSession(project, group, resumeID string, start *bool, create func(pid string) (string, error)) (out ideapi.Session, err error) {
	id := ""
	err = b.change(project, func(pid string) error {
		if err := b.knownGroup(group); err != nil {
			return err
		}
		if id, err = create(pid); err != nil {
			return ideRefusal(err)
		}
		if group != "" {
			if err := b.app.AssignToGroup(id, group, pid); err != nil {
				return madeBut("is not in its group", err)
			}
		}
		if start == nil || *start {
			if resumeID != "" {
				err = b.app.StartSessionWithResume(id, resumeID, pid)
			} else {
				err = b.app.StartSession(id, pid)
			}
			if err != nil {
				return madeBut("did not start", err)
			}
		}
		inst, err := b.app.storage.GetInstance(id)
		if err != nil {
			return err
		}
		out = ideapi.SessionOf(inst, nil, nil)
		return nil
	})
	if err != nil && id != "" {
		b.tellChanged()
	}
	return out, err
}

func madeBut(what string, err error) error {
	return ideapi.Conflict(fmt.Sprintf("the session was made, but %s: %s", what, ideText(err.Error())))
}

// ComposeTab makes a tab as the New Tab dialog does.
func (b *ideBackend) ComposeTab(project, id string, req ideapi.NewTab) (out ideapi.Tab, err error) {
	err = b.change(project, func(pid string) error {
		inst, err := b.app.storage.GetInstance(id)
		if err != nil {
			return err
		}
		// Asked first: the app makes the worktree before it looks, and leaves it.
		if inst.Status != session.StatusRunning {
			return errIDENotRunning
		}
		folder := ""
		if inst.ServerID != "" {
			// What is checked below is this computer's.
			if req.Folder != "" || req.Worktree || req.ResumeID != "" {
				return errIDEElsewhere
			}
		} else if folder, err = b.localFolder(cmp.Or(req.Folder, inst.Path)); err != nil {
			return err
		}
		agent := session.AgentType(req.Agent)
		launch := ideLaunch{agent: agent, command: strings.TrimSpace(req.Command), extraArgs: strings.TrimSpace(req.ExtraArgs),
			worktree: req.Worktree, branch: strings.TrimSpace(req.Branch), resumeID: req.ResumeID, folder: folder}
		if err := launch.refusal(); err != nil {
			return err
		}
		name := req.Agent
		if agent == session.AgentTerminal {
			name = "Terminal"
			if req.Worktree {
				return ideapi.BadRequest("a terminal tab has no worktree of its own")
			}
		}
		if req.Folder == "" {
			// As the app has it, which is how it knows the tab follows the session.
			folder = ""
		}
		index, err := actions.CreateTab(b.app.actionDeps(), actions.NewTab{
			SessionID: id, IsAgent: agent != session.AgentTerminal, Agent: agent, Name: cmp.Or(strings.TrimSpace(req.Name), name),
			ExtraArgs: launch.extraArgs, WorkDir: folder, ResumeID: req.ResumeID, Worktree: req.Worktree, Branch: launch.branch,
			CustomCommand: launch.command,
		}, pid)
		if err != nil {
			return ideRefusal(err)
		}
		if inst, err = b.app.storage.GetInstance(id); err != nil {
			return err
		}
		for _, tab := range ideapi.SessionOf(inst, nil, nil).Tabs {
			if tab.Index == index {
				out = tab
			}
		}
		return nil
	})
	return out, err
}

// FolderConversations are what the dialogs offer to resume. OpenIn is the dialogs'
// warning: the record of each tab says which conversation it is on.
func (b *ideBackend) FolderConversations(project, agent, folder string) (out []ideapi.FolderConversation, err error) {
	err = b.read(project, func() error {
		folder, err := b.localFolder(folder)
		if err != nil {
			return err
		}
		if !session.AgentConfigs[session.AgentType(agent)].SupportsResume {
			return nil
		}
		found, err := session.ListAgentSessionsFor(session.AgentType(agent), folder)
		if err != nil {
			return err
		}
		instances, _, err := b.app.storage.LoadAll()
		if err != nil {
			return err
		}
		open := openConversations(instances)
		slices.SortStableFunc(found, func(x, y session.AgentSession) int { return y.UpdatedAt.Compare(x.UpdatedAt) })
		for _, one := range found {
			out = append(out, ideapi.FolderConversation{OpenIn: open[one.SessionID], Conversation: ideapi.Conversation{
				ID: one.SessionID, Title: conversationTitle(one), At: ideTime(one.UpdatedAt), Messages: one.MessageCount}})
		}
		return nil
	})
	return out, err
}

// openConversations names the tab each conversation is recorded for: the session's name,
// and the tab's unless it is the session's own.
func openConversations(instances []*session.Instance) map[string]string {
	open := map[string]string{}
	for _, inst := range instances {
		for _, fw := range inst.FollowedWindows {
			open[fw.ResumeSessionID] = inst.Name + " / " + fw.Name
		}
		open[inst.ResumeSessionID] = inst.Name
	}
	delete(open, "")
	return open
}

func (b *ideBackend) PlanWorktree(folder, name, branch string) (ideapi.WorktreePlan, error) {
	folder, err := b.localFolder(folder)
	if err != nil {
		return ideapi.WorktreePlan{}, err
	}
	plan, err := b.app.PlanWorktreeOn("", "", folder, cmp.Or(strings.TrimSpace(name), filepath.Base(folder)), branch)
	if err != nil {
		return ideapi.WorktreePlan{}, err
	}
	return ideapi.WorktreePlan{Folder: plan.Dir, Branch: plan.Branch}, nil
}

func templateOf(t session.SessionTemplate) ideapi.Template {
	out := ideapi.Template{ID: t.ID, Name: t.Name, Description: t.Description, SessionName: t.Session.Name, Path: t.Session.Path,
		Agent: string(t.Session.Agent), Command: t.Session.CustomCommand, Yolo: t.Session.AutoYes, ExtraArgs: t.Session.ExtraArgs}
	for _, tab := range t.Session.Tabs {
		out.Tabs = append(out.Tabs, ideapi.TemplateTab{Name: tab.Name, Agent: string(tab.Agent), Command: tab.CustomCommand,
			Yolo: tab.AutoYes, ExtraArgs: tab.ExtraArgs, Folder: tab.WorkDir})
	}
	return out
}

func (b *ideBackend) Templates() ([]ideapi.Template, error) {
	library, err := b.app.storage.LoadTemplates()
	if err != nil {
		return nil, err
	}
	session.SortTemplates(library.Templates)
	var out []ideapi.Template
	for _, t := range library.Templates {
		out = append(out, templateOf(t))
	}
	return out, nil
}

// template finds a saved template.
func (b *ideBackend) template(id string) (session.SessionTemplate, error) {
	library, err := b.app.storage.LoadTemplates()
	if err != nil {
		return session.SessionTemplate{}, err
	}
	for _, t := range library.Templates {
		if t.ID == id {
			return t, nil
		}
	}
	return session.SessionTemplate{}, ideapi.Refusal{Status: http.StatusNotFound, Message: "there is no such template"}
}

func (b *ideBackend) SessionFromTemplate(project, id string, use ideapi.TemplateUse) (ideapi.Session, error) {
	return b.makeSession(project, use.GroupID, "", use.Start, func(pid string) (string, error) {
		template, err := b.template(id)
		if err != nil {
			return "", err
		}
		folder := cmp.Or(strings.TrimSpace(use.Path), template.Session.Path)
		if folder == "" {
			return "", ideapi.BadRequest("the template has no folder of its own: say which")
		}
		if folder, err = b.localFolder(folder); err != nil {
			return "", err
		}
		if err := notInstalled(&session.Instance{Agent: template.Session.Agent, CustomCommand: template.Session.CustomCommand}); err != nil {
			return "", err
		}
		name := cmp.Or(strings.TrimSpace(use.Name), strings.TrimSpace(template.Session.Name), filepath.Base(folder))
		if err := b.freeSessionName(name); err != nil {
			return "", err
		}
		made, err := b.app.CreateSessionFromTemplate(id, name, folder, pid)
		if err != nil {
			return "", err
		}
		return made.ID, nil
	})
}

func (b *ideBackend) SaveTemplate(project, id, name string, keepPath bool) (out ideapi.Template, err error) {
	// The sessions stay as they are: nothing for the window to load again.
	err = b.act(project, func(pid string) error {
		saved, err := b.app.SaveSessionAsTemplate(id, name, keepPath, pid)
		if err != nil {
			return err
		}
		template, err := b.template(saved)
		out = templateOf(template)
		return err
	})
	return out, err
}

func (b *ideBackend) ExtraArgs(project, id string, index int) (args string, err error) {
	err = b.read(project, func() error {
		tab, err := b.tab(id, index)
		if err != nil {
			return err
		}
		args = tab.inst.ExtraArgs
		if fw := yoloTab(tab.inst, index); fw != nil {
			args = fw.ExtraArgs
		}
		return nil
	})
	return args, err
}

// SetExtraArgs goes by the tab, not by App.SetExtraArgs, which takes index 0 for the
// session's own tab: tmux may number windows from 1.
func (b *ideBackend) SetExtraArgs(project, id string, index int, args string) error {
	return b.change(project, func(pid string) error {
		tab, err := b.tab(id, index)
		if err != nil {
			return err
		}
		if !takesExtraArgs(tab.agent) {
			return ideapi.BadRequest(fmt.Sprintf("%s takes no extra arguments", tab.agent))
		}
		return b.edit(pid, id, func(inst *session.Instance) error {
			if tab.main {
				inst.ExtraArgs = args
				return nil
			}
			fw := yoloTab(inst, index)
			if fw == nil {
				return ideapi.ErrNoSuchTab
			}
			fw.ExtraArgs = args
			return nil
		})
	})
}

func (b *ideBackend) SetStatusLineHidden(project, id string, index int, hidden bool) error {
	return b.change(project, func(pid string) error {
		if _, err := b.tab(id, index); err != nil {
			return err
		}
		return b.app.SetTabStatusLineVisibility(id, index, hidden, pid)
	})
}

func (b *ideBackend) Trash(project string) (out []ideapi.TrashItem, err error) {
	err = b.read(project, func() error {
		items, err := b.app.GetTrashItems()
		if err != nil {
			return err
		}
		for _, item := range items {
			out = append(out, ideapi.TrashItem{ID: item.ID, Kind: item.Kind, Name: item.Name, SessionID: item.ParentSessionID,
				SessionName: item.ParentSessionName, DeletedAt: sameTime(item.DeletedAt)})
		}
		return nil
	})
	return out, err
}

func (b *ideBackend) RestoreTrash(project, item string) (out ideapi.Restored, err error) {
	err = b.change(project, func(pid string) error {
		if err := b.restoreRefusal(item); err != nil {
			return err
		}
		restored, err := b.app.RestoreTrashItem(item, pid)
		if err != nil {
			return ideRefusal(err)
		}
		out = ideapi.Restored{SessionID: restored.SessionID, Index: restored.WindowIdx}
		return nil
	})
	return out, err
}

// restoreRefusal says what the storage would refuse, which it does in an error like any
// other, so a client can tell an item that has no place to go back to from a failure.
func (b *ideBackend) restoreRefusal(item string) error {
	entries, err := b.app.storage.ListTrash()
	if err != nil {
		return err
	}
	at := slices.IndexFunc(entries, func(e *session.TrashEntry) bool { return e.ID == item })
	if at < 0 {
		return ideapi.Refusal{Status: http.StatusNotFound, Message: "there is no such item in the trash"}
	}
	instances, _, err := b.app.storage.LoadAll()
	if err != nil {
		return err
	}
	entry, parent := entries[at], false
	for _, inst := range instances {
		if entry.Session != nil && (inst.ID == entry.Session.ID || inst.Name == entry.Session.Name) {
			return ideapi.Conflict("there is a session of that name already: rename it first")
		}
		parent = parent || inst.ID == entry.ParentSessionID
	}
	if entry.Kind == "tab" && !parent {
		return ideapi.Conflict("the session the tab was in is gone: restore that first")
	}
	return nil
}

// NewProject makes a project without opening it. It is in no project, so no one's lock
// is asked for, as in the window.
func (b *ideBackend) NewProject(name string) (ideapi.Project, error) {
	data, err := b.app.storage.LoadProjects()
	if err != nil {
		return ideapi.Project{}, err
	}
	for _, p := range data.Projects {
		if p.Name == name {
			return ideapi.Project{}, ideapi.Conflict("there is a project of that name already")
		}
	}
	made, err := b.app.CreateProject(name)
	if err != nil {
		return ideapi.Project{}, err
	}
	b.emit(ideProjectsChangedEvent)
	return b.projectOf(made.ID, made.Name, b.app.storage.GetActiveProjectID(), b.app.GetLockStatus()), nil
}
