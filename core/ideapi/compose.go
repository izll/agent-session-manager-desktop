package ideapi

import (
	"net/http"
	"strings"
)

// The third part of docs/api.md: sessions and tabs made with everything the window's
// dialogs have, the diff of other folders and since the session's start, tabs moved
// between sessions, and the trash.

// The scopes of a tab's changes.
const (
	// ScopeUncommitted is what is not committed yet, against HEAD.
	ScopeUncommitted = "uncommitted"
	// ScopeSession is everything since the session was first started, commits included.
	ScopeSession = "session"
)

// Where a tab is moved.
const (
	MoveToSession = "session"
	MoveToNew     = "new"
)

// agentCustom is the agent that is whatever command it is given.
const agentCustom = "custom"

// AgentChoice is one of the agents a session or a tab can be made with.
type AgentChoice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Installed: its command is found on this computer.
	Installed bool `json:"installed"`
	// InstallURL is its installation page; "" for what needs none.
	InstallURL     string `json:"installUrl"`
	SupportsYolo   bool   `json:"supportsYolo"`
	SupportsResume bool   `json:"supportsResume"`
	SupportsFork   bool   `json:"supportsFork"`
	// SupportsArgs: it takes extra arguments. NeedsCommand: it is the command given
	// with it.
	SupportsArgs bool `json:"supportsArgs"`
	NeedsCommand bool `json:"needsCommand"`
}

// FolderConversation is a conversation a new tab or session could go on with. OpenIn
// names the tab of this project that is on it already, "" for none: two agents in one
// conversation write over each other.
type FolderConversation struct {
	Conversation
	OpenIn string `json:"openIn"`
}

// WorktreePlan is the checkout that would be made. Both empty: there is no repository
// to make one of.
type WorktreePlan struct {
	Folder string `json:"folder"`
	Branch string `json:"branch"`
}

// NewSession is what a session is made from. The first three alone are the plain
// creation the API began with.
type NewSession struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Agent string `json:"agent"`

	ExtraArgs string `json:"extraArgs"`
	Yolo      bool   `json:"yolo"`
	// Command is what the custom agent runs.
	Command string `json:"command"`
	// Worktree gives it a checkout of its own, on Branch ("" is named after the session).
	Worktree bool   `json:"worktree"`
	Branch   string `json:"branch"`
	GroupID  string `json:"groupId"`
	// ResumeID is the conversation it starts on.
	ResumeID string `json:"resumeId"`
	// Start is true unless said otherwise.
	Start *bool `json:"start"`
}

// NewTab is what a tab is made from. The first two alone are the plain creation.
type NewTab struct {
	Agent string `json:"agent"`
	Name  string `json:"name"`

	// Folder is where it works; "" is the session's.
	Folder    string `json:"folder"`
	ExtraArgs string `json:"extraArgs"`
	Command   string `json:"command"`
	Worktree  bool   `json:"worktree"`
	Branch    string `json:"branch"`
	ResumeID  string `json:"resumeId"`
}

// Template is a saved arrangement a session is made from. Path "" means one has to be
// given.
type Template struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Description string        `json:"description"`
	SessionName string        `json:"sessionName"`
	Path        string        `json:"path"`
	Agent       string        `json:"agent"`
	Command     string        `json:"command"`
	Yolo        bool          `json:"yolo"`
	ExtraArgs   string        `json:"extraArgs"`
	Tabs        []TemplateTab `json:"tabs"`
}

// TemplateTab is a tab of a template besides the session's own. Folder "" is the
// session's.
type TemplateTab struct {
	Name      string `json:"name"`
	Agent     string `json:"agent"`
	Command   string `json:"command"`
	Yolo      bool   `json:"yolo"`
	ExtraArgs string `json:"extraArgs"`
	Folder    string `json:"folder"`
}

// TemplateUse is what a session made from a template has of its own; what is empty is
// the template's.
type TemplateUse struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	GroupID string `json:"groupId"`
	Start   *bool  `json:"start"`
}

// DiffFolder is a git work tree whose changes a tab can show, named by its top.
type DiffFolder struct {
	Path string `json:"path"`
	// Kind: "tab", where the tab works; "chosen", what its diff was turned to;
	// "linked" to the tab; "worktree", another checkout of the same repository.
	Kind string `json:"kind"`
	// Branch is told of the repository's checkouts only, "" when Detached.
	Branch   string `json:"branch"`
	Detached bool   `json:"detached"`
	// Shown: what the changes are of when no folder is asked for.
	Shown bool `json:"shown"`
}

// DiffView is which changes are asked for. Folder is one of DiffFolders, "" the one shown.
type DiffView struct {
	Scope, Folder string
}

// MoveTarget is a session something could go into; Refusal says why not, "" if it can.
type MoveTarget struct {
	SessionID string `json:"sessionId"`
	Name      string `json:"name"`
	Refusal   string `json:"refusal"`
}

// MoveTargets are where a tab could go. OnlyTab: it is all its session has, which can
// only be merged whole.
type MoveTargets struct {
	OnlyTab bool `json:"onlyTab"`
	// NewSession says why it cannot become a session of its own, "" if it can.
	NewSession string       `json:"newSession"`
	Sessions   []MoveTarget `json:"sessions"`
}

// TabMove is where a tab is to go: into SessionID, or a new session called Name ("" is
// the tab's).
type TabMove struct {
	Target    string `json:"target"`
	SessionID string `json:"sessionId"`
	Name      string `json:"name"`
}

// Moved is where what was moved is now. Index is the tab's, or the merged session's own.
type Moved struct {
	SessionID   string `json:"sessionId"`
	SessionName string `json:"sessionName"`
	Index       int    `json:"index"`
	TabsMoved   int    `json:"tabsMoved"`
	TasksMoved  int    `json:"tasksMoved"`
}

// TrashItem is a deleted session or tab. SessionID and SessionName are those of the
// session a tab was in, "" for a session.
type TrashItem struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"` // session, tab
	Name        string `json:"name"`
	SessionID   string `json:"sessionId"`
	SessionName string `json:"sessionName"`
	// DeletedAt is RFC 3339.
	DeletedAt string `json:"deletedAt"`
}

// Restored is where what came back from the trash is; it is stopped.
type Restored struct {
	SessionID string `json:"sessionId"`
	Index     int    `json:"index"`
}

// ComposeBackend is the third part's share of Backend.
type ComposeBackend interface {
	Agents() ([]AgentChoice, error)
	// FolderConversations are those agent has for folder, newest first.
	FolderConversations(project, agent, folder string) ([]FolderConversation, error)
	// PlanWorktree says what would be made; nothing is.
	PlanWorktree(folder, name, branch string) (WorktreePlan, error)
	ComposeSession(project string, session NewSession) (Session, error)
	ComposeTab(project, session string, tab NewTab) (Tab, error)
	// Templates are the same in every project, the most used first.
	Templates() ([]Template, error)
	SessionFromTemplate(project, template string, use TemplateUse) (Session, error)
	// SaveTemplate keeps the session's folder in the template only with keepPath.
	SaveTemplate(project, session, name string, keepPath bool) (Template, error)
	ExtraArgs(project, session string, index int) (string, error)
	// SetExtraArgs holds from the tab's next start.
	SetExtraArgs(project, session string, index int, args string) error
	SetStatusLineHidden(project, session string, index int, hidden bool) error
	DiffFolders(project, session string, index int) ([]DiffFolder, error)
	ChangesIn(project, session string, index int, view DiffView) (Changes, error)
	ChangeContentIn(project, session string, index int, view DiffView, path string) (ChangeContent, error)
	MoveTargets(project, session string, index int) (MoveTargets, error)
	MoveTab(project, session string, index int, to TabMove) (Moved, error)
	MergeTargets(project, session string) ([]MoveTarget, error)
	// MergeSession moves every tab of a session into another and removes it.
	MergeSession(project, session, into string) (Moved, error)
	// Trash is the project's, the latest first.
	Trash(project string) ([]TrashItem, error)
	RestoreTrash(project, item string) (Restored, error)
	NewProject(name string) (Project, error)
}

func (s *server) composeRoutes(mux *http.ServeMux) {
	const project = "/v1/projects/{p}"
	const session = project + "/sessions/{s}"
	const tab = session + "/tabs/{i}"
	mux.HandleFunc("GET /v1/agents", s.handleAgents)
	mux.HandleFunc("GET /v1/worktree-plan", s.handleWorktreePlan)
	mux.HandleFunc("GET /v1/templates", s.handleTemplates)
	mux.HandleFunc("POST /v1/projects", s.handleNewProject)
	mux.HandleFunc("GET "+project+"/conversations", s.handleFolderConversations)
	mux.HandleFunc("POST "+project+"/templates/{t}/sessions", s.handleSessionFromTemplate)
	mux.HandleFunc("GET "+project+"/trash", s.handleTrash)
	mux.HandleFunc("POST "+project+"/trash/{x}/restore", s.handleRestoreTrash)
	mux.HandleFunc("POST "+session+"/template", s.handleSaveTemplate)
	mux.HandleFunc("GET "+session+"/merge-targets", s.handleMergeTargets)
	mux.HandleFunc("POST "+session+"/merge", s.handleMerge)
	mux.HandleFunc("GET "+tab+"/args", s.handleArgs)
	mux.HandleFunc("PUT "+tab+"/args", s.handleSetArgs)
	mux.HandleFunc("POST "+tab+"/status-line", s.handleStatusLine)
	mux.HandleFunc("GET "+tab+"/changes/folders", s.handleDiffFolders)
	mux.HandleFunc("GET "+tab+"/move-targets", s.handleMoveTargets)
	mux.HandleFunc("POST "+tab+"/move", s.handleMoveTab)
}

// newSession makes a session. What asks for nothing new stays the call it always was.
func (s *server) newSession(project string, req NewSession) (Session, error) {
	if req.Agent != agentCustom && req == (NewSession{Name: req.Name, Path: req.Path, Agent: req.Agent}) {
		return s.backend.NewSession(project, req.Name, req.Path, req.Agent)
	}
	return s.backend.ComposeSession(project, req)
}

// newTab is newSession for a tab.
func (s *server) newTab(project, session string, req NewTab) (Tab, error) {
	if req.Agent != agentCustom && req == (NewTab{Agent: req.Agent, Name: req.Name}) {
		return s.backend.NewTab(project, session, req.Agent, req.Name)
	}
	return s.backend.ComposeTab(project, session, req)
}

// diffView reads which changes are asked for.
func diffView(w http.ResponseWriter, r *http.Request) (DiffView, bool) {
	query := r.URL.Query()
	view := DiffView{Scope: query.Get("scope"), Folder: query.Get("folder")}
	if view.Scope == "" {
		view.Scope = ScopeUncommitted
	}
	if view.Scope != ScopeUncommitted && view.Scope != ScopeSession {
		writeError(w, http.StatusBadRequest, `scope is "uncommitted" or "session"`)
		return view, false
	}
	return view, true
}

// plain: the changes there were before there was a choice, left to the old calls.
func (v DiffView) plain() bool { return v == DiffView{Scope: ScopeUncommitted} }

func (s *server) changes(project, session string, index int, view DiffView) (Changes, error) {
	if view.plain() {
		return s.backend.Changes(project, session, index)
	}
	return s.backend.ChangesIn(project, session, index, view)
}

func (s *server) changeContent(project, session string, index int, view DiffView, path string) (ChangeContent, error) {
	if view.plain() {
		return s.backend.ChangeContent(project, session, index, path)
	}
	return s.backend.ChangeContentIn(project, session, index, view, path)
}

func (s *server) handleAgents(w http.ResponseWriter, _ *http.Request) {
	agents, err := s.backend.Agents()
	reply(w, nonNil(agents), err)
}

func (s *server) handleFolderConversations(w http.ResponseWriter, r *http.Request) {
	agent, folder := r.URL.Query().Get("agent"), r.URL.Query().Get("folder")
	if agent == "" || folder == "" {
		writeError(w, http.StatusBadRequest, "the agent and the folder have to be said")
		return
	}
	conversations, err := s.backend.FolderConversations(r.PathValue("p"), agent, folder)
	reply(w, nonNil(conversations), err)
}

func (s *server) handleWorktreePlan(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	if query.Get("folder") == "" {
		writeError(w, http.StatusBadRequest, "which folder is not said")
		return
	}
	plan, err := s.backend.PlanWorktree(query.Get("folder"), query.Get("name"), query.Get("branch"))
	reply(w, plan, err)
}

func (s *server) handleTemplates(w http.ResponseWriter, _ *http.Request) {
	templates, err := s.backend.Templates()
	for i := range templates {
		templates[i].Tabs = nonNil(templates[i].Tabs)
	}
	reply(w, nonNil(templates), err)
}

func (s *server) handleSessionFromTemplate(w http.ResponseWriter, r *http.Request) {
	var body TemplateUse
	if readBody(w, r, &body) {
		session, err := s.backend.SessionFromTemplate(r.PathValue("p"), r.PathValue("t"), body)
		reply(w, session, err)
	}
}

func (s *server) handleSaveTemplate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name     string
		KeepPath bool
	}
	if readBody(w, r, &body) {
		template, err := s.backend.SaveTemplate(r.PathValue("p"), r.PathValue("s"), strings.TrimSpace(body.Name), body.KeepPath)
		template.Tabs = nonNil(template.Tabs)
		reply(w, template, err)
	}
}

func (s *server) handleNewProject(w http.ResponseWriter, r *http.Request) {
	var body struct{ Name string }
	if !readBody(w, r, &body) {
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		writeError(w, http.StatusBadRequest, "a project needs a name")
		return
	}
	project, err := s.backend.NewProject(name)
	reply(w, project, err)
}

func (s *server) handleArgs(w http.ResponseWriter, r *http.Request) {
	if index, ok := tabIndex(w, r); ok {
		args, err := s.backend.ExtraArgs(r.PathValue("p"), r.PathValue("s"), index)
		reply(w, map[string]string{"extraArgs": args}, err)
	}
}

// handleSetArgs tells none from not said, which would take away what the tab has.
func (s *server) handleSetArgs(w http.ResponseWriter, r *http.Request) {
	index, ok := tabIndex(w, r)
	var body struct{ ExtraArgs *string }
	if !ok || !readBody(w, r, &body) {
		return
	}
	if body.ExtraArgs == nil {
		writeError(w, http.StatusBadRequest, "bad request body")
		return
	}
	done(w, s.backend.SetExtraArgs(r.PathValue("p"), r.PathValue("s"), index, strings.TrimSpace(*body.ExtraArgs)))
}

func (s *server) handleStatusLine(w http.ResponseWriter, r *http.Request) {
	index, ok := tabIndex(w, r)
	var body struct{ Hidden *bool }
	if !ok || !readBody(w, r, &body) {
		return
	}
	if body.Hidden == nil {
		writeError(w, http.StatusBadRequest, "bad request body")
		return
	}
	done(w, s.backend.SetStatusLineHidden(r.PathValue("p"), r.PathValue("s"), index, *body.Hidden))
}

func (s *server) handleDiffFolders(w http.ResponseWriter, r *http.Request) {
	if index, ok := tabIndex(w, r); ok {
		folders, err := s.backend.DiffFolders(r.PathValue("p"), r.PathValue("s"), index)
		reply(w, nonNil(folders), err)
	}
}

func (s *server) handleMoveTargets(w http.ResponseWriter, r *http.Request) {
	if index, ok := tabIndex(w, r); ok {
		targets, err := s.backend.MoveTargets(r.PathValue("p"), r.PathValue("s"), index)
		targets.Sessions = nonNil(targets.Sessions)
		reply(w, targets, err)
	}
}

func (s *server) handleMoveTab(w http.ResponseWriter, r *http.Request) {
	index, ok := tabIndex(w, r)
	var body TabMove
	if !ok || !readBody(w, r, &body) {
		return
	}
	switch {
	case body.Target != MoveToSession && body.Target != MoveToNew:
		writeError(w, http.StatusBadRequest, `target is "session" or "new"`)
	case body.Target == MoveToSession && body.SessionID == "":
		writeError(w, http.StatusBadRequest, "which session is not said")
	default:
		body.Name = strings.TrimSpace(body.Name)
		moved, err := s.backend.MoveTab(r.PathValue("p"), r.PathValue("s"), index, body)
		reply(w, moved, err)
	}
}

func (s *server) handleMergeTargets(w http.ResponseWriter, r *http.Request) {
	targets, err := s.backend.MergeTargets(r.PathValue("p"), r.PathValue("s"))
	reply(w, nonNil(targets), err)
}

func (s *server) handleMerge(w http.ResponseWriter, r *http.Request) {
	var body struct{ Into string }
	if !readBody(w, r, &body) {
		return
	}
	if body.Into == "" {
		writeError(w, http.StatusBadRequest, "which session is not said")
		return
	}
	moved, err := s.backend.MergeSession(r.PathValue("p"), r.PathValue("s"), body.Into)
	reply(w, moved, err)
}

func (s *server) handleTrash(w http.ResponseWriter, r *http.Request) {
	items, err := s.backend.Trash(r.PathValue("p"))
	reply(w, nonNil(items), err)
}

func (s *server) handleRestoreTrash(w http.ResponseWriter, r *http.Request) {
	restored, err := s.backend.RestoreTrash(r.PathValue("p"), r.PathValue("x"))
	reply(w, restored, err)
}
