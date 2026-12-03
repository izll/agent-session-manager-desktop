package main

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/izll/agent-session-manager-desktop/core/ideapi"
	"github.com/izll/agent-session-manager-desktop/session"
)

// gitOnlyPath is a PATH with git and no agent on it.
func gitOnlyPath(t *testing.T) string {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	if runtime.GOOS == "windows" {
		// A folder of its own already, and a link there takes a right of its own.
		return filepath.Dir(git)
	}
	dir := t.TempDir()
	if err := os.Symlink(git, filepath.Join(dir, "git")); err != nil {
		t.Fatal(err)
	}
	return dir
}

// Every call of the third part that is about a project: refused for another one, and
// those that change anything for one another instance owns; reading is not.
func TestTheThirdPartKeepsToTheOwnedOpenProject(t *testing.T) {
	app := ideTestApp(t)
	work, err := app.storage.AddProject("Work")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	addIDESession(t, app, &session.Instance{ID: "s1", Name: "api", Path: dir, Agent: session.AgentClaude})
	addIDESession(t, app, &session.Instance{ID: "s2", Name: "web", Path: dir, Agent: session.AgentClaude})
	b := newRecordingIDE(app)
	changes := func(p string) map[string]error {
		_, compose := b.ComposeSession(p, ideapi.NewSession{Path: dir, Agent: "terminal", Yolo: true})
		_, tab := b.ComposeTab(p, "s1", ideapi.NewTab{Agent: "terminal", Folder: dir})
		_, template := b.SessionFromTemplate(p, "t", ideapi.TemplateUse{})
		_, save := b.SaveTemplate(p, "s1", "T", false)
		_, move := b.MoveTab(p, "s1", 0, ideapi.TabMove{Target: ideapi.MoveToNew})
		_, merge := b.MergeSession(p, "s1", "s2")
		_, restore := b.RestoreTrash(p, "x")
		return map[string]error{"session": compose, "tab": tab, "from template": template, "save template": save, "move": move,
			"merge": merge, "restore": restore, "args": b.SetExtraArgs(p, "s1", 0, "x"), "status line": b.SetStatusLineHidden(p, "s1", 0, true)}
	}
	reads := func(p string) map[string]error {
		_, conversations := b.FolderConversations(p, "claude", dir)
		_, args := b.ExtraArgs(p, "s1", 0)
		_, folders := b.DiffFolders(p, "s1", 0)
		_, files := b.ChangesIn(p, "s1", 0, ideapi.DiffView{Scope: ideapi.ScopeSession})
		_, content := b.ChangeContentIn(p, "s1", 0, ideapi.DiffView{Scope: ideapi.ScopeSession}, "a")
		_, targets := b.MoveTargets(p, "s1", 0)
		_, merges := b.MergeTargets(p, "s1")
		_, trash := b.Trash(p)
		return map[string]error{"conversations": conversations, "args": args, "folders": folders, "changes": files,
			"content": content, "move targets": targets, "merge targets": merges, "trash": trash}
	}
	for _, calls := range []map[string]error{changes(work.ID), reads(work.ID)} {
		for name, err := range calls {
			if !errors.Is(err, ideapi.ErrNotOpen) {
				t.Errorf("%s of another project: %v", name, err)
			}
		}
	}
	app.projectGate.Locked = false
	for name, err := range changes(ideP) {
		if !errors.Is(err, ideapi.ErrOwnedByDesktop) {
			t.Errorf("%s while another instance owns it: %v", name, err)
		}
	}
	for name, err := range reads(ideP) {
		// The folder is no repository, which is an answer, not a refusal of the reader.
		if err != nil && !refusedWith(err, http.StatusBadRequest) {
			t.Errorf("%s while another instance owns it: %v", name, err)
		}
	}
	if events := b.emitted(); len(events) != 0 {
		t.Errorf("the window was told %v", events)
	}
}

// An index that is no tab is never answered for by the session's own tab.
func TestTheThirdPartKnowsATabThatIsNotThere(t *testing.T) {
	app := ideTestApp(t)
	addIDESession(t, app, &session.Instance{ID: "s1", Name: "api", Agent: session.AgentClaude, ExtraArgs: "--mine"})
	addIDESession(t, app, &session.Instance{ID: "s2", Name: "web", Agent: session.AgentClaude})
	b := newRecordingIDE(app)
	_, args := b.ExtraArgs(ideP, "s1", 7)
	_, folders := b.DiffFolders(ideP, "s1", 7)
	_, files := b.ChangesIn(ideP, "s1", 7, ideapi.DiffView{Scope: ideapi.ScopeSession})
	_, targets := b.MoveTargets(ideP, "s1", 7)
	_, move := b.MoveTab(ideP, "s1", 7, ideapi.TabMove{Target: ideapi.MoveToSession, SessionID: "s2"})
	for name, err := range map[string]error{"args": args, "folders": folders, "changes": files, "targets": targets, "move": move,
		"set args": b.SetExtraArgs(ideP, "s1", 7, "x"), "status line": b.SetStatusLineHidden(ideP, "s1", 7, true)} {
		if !errors.Is(err, ideapi.ErrNoSuchTab) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// The New Session dialog's list, as it says of each agent.
func TestTheAgentsAreTheDialogs(t *testing.T) {
	agents, err := newRecordingIDE(ideTestApp(t)).Agents()
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]ideapi.AgentChoice{}
	for _, a := range agents {
		byID[a.ID] = a
	}
	if len(agents) != len((&App{}).GetAgents()) {
		t.Errorf("%d agents", len(agents))
	}
	if a := byID["codex"]; a.Name != "Codex" || !a.SupportsFork || !a.SupportsResume || !a.SupportsYolo || !a.SupportsArgs || a.NeedsCommand || a.InstallURL == "" {
		t.Errorf("codex: %+v", a)
	}
	if a := byID["custom"]; !a.NeedsCommand || !a.Installed || a.SupportsArgs || a.SupportsYolo {
		t.Errorf("custom: %+v", a)
	}
	if a := byID["terminal"]; !a.Installed || a.SupportsArgs || a.NeedsCommand {
		t.Errorf("terminal: %+v", a)
	}
}

// What cannot be started as asked is refused before anything is made for it.
func TestARefusedSessionLeavesNothingBehind(t *testing.T) {
	app := ideTestApp(t)
	t.Setenv("PATH", gitOnlyPath(t))
	b := newRecordingIDE(app)
	repo, plain := gitBranchListRepo(t), t.TempDir()
	addIDESession(t, app, &session.Instance{ID: "s1", Name: "taken"})
	// Claude Code has been used here: without a folder of conversations the app lets any try.
	if err := os.MkdirAll(session.GetClaudeProjectDir(plain), 0o700); err != nil {
		t.Fatal(err)
	}
	no := false
	for name, c := range map[string]struct {
		req    ideapi.NewSession
		status int
		says   string
	}{
		"no folder":        {ideapi.NewSession{Agent: "terminal"}, 400, "folder"},
		"relative":         {ideapi.NewSession{Agent: "terminal", Path: "sub"}, 400, "absolute"},
		"missing":          {ideapi.NewSession{Agent: "terminal", Path: filepath.Join(plain, "gone")}, 400, "gone"},
		"agent":            {ideapi.NewSession{Agent: "hal", Path: plain}, 400, "hal"},
		"not installed":    {ideapi.NewSession{Agent: "claude", Path: repo, Worktree: true}, 409, "not found"},
		"no command":       {ideapi.NewSession{Agent: "custom", Path: plain, Command: "  "}, 400, "command"},
		"command":          {ideapi.NewSession{Agent: "claude", Path: plain, Command: "rm"}, 400, "command"},
		"args":             {ideapi.NewSession{Agent: "terminal", Path: plain, ExtraArgs: "-x"}, 400, "arguments"},
		"yolo":             {ideapi.NewSession{Agent: "gemini", Path: plain, Yolo: true}, 400, "YOLO"},
		"resume":           {ideapi.NewSession{Agent: "aider", Path: plain, ResumeID: "x"}, 400, "resume"},
		"conversation":     {ideapi.NewSession{Agent: "claude", Path: plain, ResumeID: "33333333-3333-4333-8333-333333333333"}, 400, "conversation"},
		"resume, no start": {ideapi.NewSession{Agent: "amazonq", Path: plain, ResumeID: "x", Start: &no}, 400, "starting"},
		"branch":           {ideapi.NewSession{Agent: "terminal", Path: repo, Branch: "b"}, 400, "worktree"},
		"no repository":    {ideapi.NewSession{Agent: "terminal", Path: plain, Worktree: true}, 400, "git repository"},
		"name":             {ideapi.NewSession{Name: "taken", Agent: "custom", Command: "git", Path: repo, Worktree: true}, 409, "taken"},
		"group":            {ideapi.NewSession{Agent: "terminal", Path: plain, GroupID: "g9"}, 400, "group"},
	} {
		if _, err := b.ComposeSession(ideP, c.req); !refusedWith(err, c.status) || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if instances, _, _ := app.storage.LoadAll(); len(instances) != 1 {
		t.Errorf("%d sessions, there was one", len(instances))
	}
	if out := dashboardGit(t, repo, "branch", "--list"); strings.TrimSpace(out) != "* main" {
		t.Errorf("branches were made: %s", out)
	}
	if events := b.emitted(); len(events) != 0 {
		t.Errorf("the window was told %v", events)
	}
}

// A worktree for a tab of a stopped session is refused before it is made.
func TestATabOfAStoppedSessionMakesNoWorktree(t *testing.T) {
	app := ideTestApp(t)
	repo := gitBranchListRepo(t)
	addIDESession(t, app, &session.Instance{ID: "s1", Name: "api", Path: repo, Agent: session.AgentTerminal})
	b := newRecordingIDE(app)
	if _, err := b.ComposeTab(ideP, "s1", ideapi.NewTab{Agent: "custom", Command: "git", Worktree: true}); !errors.Is(err, errIDENotRunning) {
		t.Fatal(err)
	}
	if out := dashboardGit(t, repo, "worktree", "list"); strings.Count(strings.TrimSpace(out), "\n") != 0 {
		t.Fatalf("made: %s", out)
	}
}

// Where the worktree would be, and nowhere without a repository.
func TestTheWorktreeIsPlannedNotMade(t *testing.T) {
	b := newRecordingIDE(ideTestApp(t))
	repo := gitBranchListRepo(t)
	plan, err := b.PlanWorktree(repo, "hiba javítás", "")
	if err != nil || plan.Branch != "asmgr/hiba-javítás" || filepath.Base(plan.Folder) != "hiba-javitas" {
		t.Fatalf("%+v, %v", plan, err)
	}
	if plan, err := b.PlanWorktree(repo, "x", "mine"); err != nil || plan.Branch != "mine" {
		t.Fatalf("%+v, %v", plan, err)
	}
	if _, err := os.Stat(plan.Folder); !os.IsNotExist(err) {
		t.Fatalf("made: %v", err)
	}
	if plan, err := b.PlanWorktree(t.TempDir(), "x", ""); err != nil || plan != (ideapi.WorktreePlan{}) {
		t.Fatalf("%+v, %v", plan, err)
	}
}

// What the dialogs offer to resume, with the tab that is on it already.
func TestTheConversationsOfAFolderSayWhereTheyAreOpen(t *testing.T) {
	app := ideTestApp(t)
	dir := resolvedTempDir(t)
	const one, two = "11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222"
	folder := session.GetClaudeProjectDir(dir)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	history := ""
	for _, id := range []string{one, two} {
		line := `{"type":"user","sessionId":"` + id + `","cwd":"` + filepath.ToSlash(dir) + `","timestamp":"2026-01-02T03:04:05Z","message":{"role":"user","content":"hi"}}` + "\n"
		if err := os.WriteFile(filepath.Join(folder, id+".jsonl"), []byte(line), 0o600); err != nil {
			t.Fatal(err)
		}
		history += fmt.Sprintf(`{"display":"hi","timestamp":1772000000000,"project":%q,"sessionId":%q}`+"\n", dir, id)
	}
	if err := os.WriteFile(filepath.Join(os.Getenv("HOME"), ".claude", "history.jsonl"), []byte(history), 0o600); err != nil {
		t.Fatal(err)
	}
	addIDESession(t, app, &session.Instance{ID: "s1", Name: "api", Path: dir, Agent: session.AgentClaude,
		FollowedWindows: []session.FollowedWindow{{Index: 2, Name: "try", Agent: session.AgentClaude, ResumeSessionID: two}}})
	b := newRecordingIDE(app)
	got, err := b.FolderConversations(ideP, "claude", dir)
	if err != nil {
		t.Fatal(err)
	}
	open := map[string]string{}
	for _, c := range got {
		open[c.ID] = c.OpenIn
	}
	if want := map[string]string{one: "", two: "api / try"}; !reflect.DeepEqual(open, want) {
		t.Fatalf("%+v", got)
	}
	if got, err := b.FolderConversations(ideP, "aider", dir); err != nil || len(got) != 0 {
		t.Fatalf("%+v, %v", got, err)
	}
}

// A session saved as a template and the session made from it.
func TestASessionIsSavedAsATemplateAndMadeFromIt(t *testing.T) {
	app := ideTestApp(t)
	dir, elsewhere := t.TempDir(), t.TempDir()
	addIDESession(t, app, &session.Instance{ID: "s1", Name: "api", Path: dir, Agent: session.AgentTerminal,
		FollowedWindows: []session.FollowedWindow{{Index: 1, Name: "run", Agent: session.AgentCustom, CustomCommand: "make watch"}}})
	b := newRecordingIDE(app)
	saved, err := b.SaveTemplate(ideP, "s1", "", false)
	if err != nil || saved.Name != "api" || saved.Path != "" || len(saved.Tabs) != 1 || saved.Tabs[0].Command != "make watch" {
		t.Fatalf("%+v, %v", saved, err)
	}
	if pinned, err := b.SaveTemplate(ideP, "s1", "pinned", true); err != nil || pinned.Path != dir {
		t.Fatalf("%+v, %v", pinned, err)
	}
	if all, err := b.Templates(); err != nil || len(all) != 2 {
		t.Fatalf("%+v, %v", all, err)
	}
	if _, err := b.SessionFromTemplate(ideP, saved.ID, ideapi.TemplateUse{}); !refusedWith(err, http.StatusBadRequest) {
		t.Errorf("without a folder: %v", err)
	}
	if _, err := b.SessionFromTemplate(ideP, "tpl_none", ideapi.TemplateUse{Path: dir}); !refusedWith(err, http.StatusNotFound) {
		t.Errorf("of no template: %v", err)
	}
	if len(b.emitted()) != 0 {
		t.Errorf("the window was told %v", b.emitted())
	}
	if session.CheckMultiplexer() != nil {
		t.Skip("no multiplexer, without which no session is made")
	}
	no := false
	made, err := b.SessionFromTemplate(ideP, saved.ID, ideapi.TemplateUse{Name: "web", Path: elsewhere, Start: &no})
	if err != nil || made.Name != "web" || made.Path != elsewhere || made.Running || len(made.Tabs) != 2 || made.Tabs[1].Name != "run" {
		t.Fatalf("%+v, %v", made, err)
	}
}

// Each tab has its own arguments, and what runs no agent has none.
func TestTheExtraArgumentsAreTheTabs(t *testing.T) {
	app := ideTestApp(t)
	addIDESession(t, app, &session.Instance{ID: "s1", Name: "api", Agent: session.AgentClaude, ExtraArgs: "--one",
		FollowedWindows: []session.FollowedWindow{{Index: 2, Agent: session.AgentCodex, ExtraArgs: "--two"}, {Index: 3, Agent: session.AgentTerminal}}})
	b := newRecordingIDE(app)
	for index, want := range map[int]string{0: "--one", 2: "--two", 3: ""} {
		if got, err := b.ExtraArgs(ideP, "s1", index); err != nil || got != want {
			t.Errorf("%d: %q, %v", index, got, err)
		}
	}
	if err := errors.Join(b.SetExtraArgs(ideP, "s1", 0, "--uno"), b.SetExtraArgs(ideP, "s1", 2, "")); err != nil {
		t.Fatal(err)
	}
	if inst, _ := app.storage.GetInstance("s1"); inst.ExtraArgs != "--uno" || inst.FollowedWindows[0].ExtraArgs != "" {
		t.Errorf("%+v", inst)
	}
	if err := b.SetExtraArgs(ideP, "s1", 3, "-x"); !refusedWith(err, http.StatusBadRequest) {
		t.Errorf("a terminal's: %v", err)
	}
	if err := errors.Join(b.SetStatusLineHidden(ideP, "s1", 0, true), b.SetStatusLineHidden(ideP, "s1", 2, true), b.SetStatusLineHidden(ideP, "s1", 2, false)); err != nil {
		t.Fatal(err)
	}
	snapshot, err := b.Snapshot(ideP)
	if err != nil || !snapshot.Sessions[0].Tabs[0].HideStatusLine || snapshot.Sessions[0].Tabs[1].HideStatusLine {
		t.Fatalf("%+v, %v", snapshot, err)
	}
	if events := b.emitted(); len(events) != 5 {
		t.Errorf("the window was told %v", events)
	}
}

// What was deleted comes back, and what has no place to go back to says so.
func TestTheTrashIsListedAndRestored(t *testing.T) {
	app := ideTestApp(t)
	addIDESession(t, app, &session.Instance{ID: "s1", Name: "api", Agent: session.AgentClaude,
		FollowedWindows: []session.FollowedWindow{{Index: 1, Name: "one", Agent: session.AgentTerminal}, {Index: 2, Name: "two", Agent: session.AgentTerminal}}})
	b := newRecordingIDE(app)
	if err := errors.Join(b.CloseTab(ideP, "s1", 2), b.DeleteSession(ideP, "s1")); err != nil {
		t.Fatal(err)
	}
	items, err := b.Trash(ideP)
	if err != nil || len(items) != 2 {
		t.Fatalf("%+v, %v", items, err)
	}
	byKind := map[string]ideapi.TrashItem{}
	for _, item := range items {
		byKind[item.Kind] = item
	}
	tab, whole := byKind["tab"], byKind["session"]
	if tab.Name != "two" || tab.SessionID != "s1" || tab.SessionName != "api" || whole.Name != "api" || whole.SessionID != "" || tab.DeletedAt == "" {
		t.Fatalf("%+v", items)
	}
	if _, err := b.RestoreTrash(ideP, tab.ID); !refusedWith(err, http.StatusConflict) {
		t.Errorf("a tab with no session: %v", err)
	}
	if _, err := b.RestoreTrash(ideP, "none"); !refusedWith(err, http.StatusNotFound) {
		t.Errorf("no item: %v", err)
	}
	addIDESession(t, app, &session.Instance{ID: "s9", Name: "api"})
	if _, err := b.RestoreTrash(ideP, whole.ID); !refusedWith(err, http.StatusConflict) {
		t.Errorf("a name that is taken: %v", err)
	}
	if err := b.Rename(ideP, "s9", "other"); err != nil {
		t.Fatal(err)
	}
	if back, err := b.RestoreTrash(ideP, whole.ID); err != nil || back != (ideapi.Restored{SessionID: "s1"}) {
		t.Fatalf("%+v, %v", back, err)
	}
	if back, err := b.RestoreTrash(ideP, tab.ID); err != nil || back != (ideapi.Restored{SessionID: "s1", Index: 2}) {
		t.Fatalf("%+v, %v", back, err)
	}
	if left, _ := b.Trash(ideP); len(left) != 0 {
		t.Errorf("left: %+v", left)
	}
}

func TestAProjectIsMadeNotOpened(t *testing.T) {
	app := ideTestApp(t)
	b := newRecordingIDE(app)
	made, err := b.NewProject("Work")
	if err != nil || made.Name != "Work" || made.ID == "" || made.Active || made.ReadOnly {
		t.Fatalf("%+v, %v", made, err)
	}
	if _, err := b.NewProject("Work"); !refusedWith(err, http.StatusConflict) {
		t.Errorf("twice: %v", err)
	}
	if all, _ := b.Projects(); len(all) != 2 || all[1] != made || !all[0].Active {
		t.Errorf("%+v", all)
	}
	if events := b.emitted(); !reflect.DeepEqual(events, []string{ideProjectsChangedEvent}) {
		t.Errorf("the window was told %v", events)
	}
}

// The keys the app refuses with are never what the IDE is shown.
func TestTheAppsKeysReachTheIDEAsSentences(t *testing.T) {
	if len(englishTexts()) == 0 {
		t.Fatal("the window's English was not read")
	}
	if got := ideRefusal(errors.New("error.tabMoveFailed|no space\nerror.windowNotFound")); !refusedWith(got, http.StatusConflict) ||
		got.Error() != "The tab could not be moved: no space\nWindow not found" {
		t.Errorf("%v", got)
	}
	for _, key := range []string{"error.worktreeNeedsRepo", "error.worktreeNotCreated", "error.worktreeBranchRefused", "error.worktreeNameNotFree",
		"error.tabMoveMainTab", "error.tabMoveSameSession", "error.tabMoveLocalTabToServer", "error.tabMoveRunningUnsupported",
		"error.tabSplitOnlyTab", "error.tabNeedsWorkDirOnServer"} {
		if ideText(key) == key {
			t.Errorf("%s has no text", key)
		}
	}
	plain := errors.New("disk full")
	if ideRefusal(plain) != plain || ideRefusal(nil) != nil || ideText("error."+"none|x") != "error."+"none|x" {
		t.Error("what is no key was changed")
	}
}

// What the records alone refuse, in words; nothing is moved or told.
func TestAMoveIsRefusedAsTheAppRefusesIt(t *testing.T) {
	app := ideTestApp(t)
	addIDESession(t, app, &session.Instance{ID: "s1", Name: "api", Agent: session.AgentClaude,
		FollowedWindows: []session.FollowedWindow{{Index: 1, Name: "sh", Agent: session.AgentTerminal}}})
	addIDESession(t, app, &session.Instance{ID: "s2", Name: "web", Agent: session.AgentClaude})
	b := newRecordingIDE(app)

	main, err := b.MoveTargets(ideP, "s1", 0)
	if err != nil || main.OnlyTab || !strings.Contains(main.NewSession, "own tab") || len(main.Sessions) != 1 || main.Sessions[0].Refusal != main.NewSession {
		t.Errorf("the session's own tab: %+v, %v", main, err)
	}
	second, err := b.MoveTargets(ideP, "s1", 1)
	if err != nil || second.NewSession != "" || second.Sessions[0] != (ideapi.MoveTarget{SessionID: "s2", Name: "web"}) {
		t.Errorf("a second tab: %+v, %v", second, err)
	}
	only, err := b.MoveTargets(ideP, "s2", 0)
	if err != nil || !only.OnlyTab || only.NewSession == "" || only.Sessions[0].Refusal != errIDEOnlyTab.Error() {
		t.Errorf("the only tab: %+v, %v", only, err)
	}
	to := func(id string) ideapi.TabMove { return ideapi.TabMove{Target: ideapi.MoveToSession, SessionID: id} }
	move := func(id string, index int, to ideapi.TabMove) error {
		_, err := b.MoveTab(ideP, id, index, to)
		return err
	}
	_, merged := b.MergeSession(ideP, "s1", "s1")
	_, nowhere := b.MergeSession(ideP, "s1", "s9")
	for name, c := range map[string]struct {
		err    error
		status int
	}{
		"its own tab":      {move("s1", 0, to("s2")), 409},
		"its own, new":     {move("s1", 0, ideapi.TabMove{Target: ideapi.MoveToNew}), 409},
		"where it is":      {move("s1", 1, to("s1")), 409},
		"nowhere":          {move("s1", 1, to("s9")), 400},
		"the only tab":     {move("s2", 0, to("s1")), 409},
		"the only one new": {move("s2", 0, ideapi.TabMove{Target: ideapi.MoveToNew}), 409},
		"into itself":      {merged, 409},
		"into none":        {nowhere, 400},
	} {
		if !refusedWith(c.err, c.status) || strings.Contains(c.err.Error(), "error.") {
			t.Errorf("%s: %v", name, c.err)
		}
	}
	if instances, _, _ := app.storage.LoadAll(); len(instances) != 2 || len(b.emitted()) != 0 {
		t.Errorf("%d sessions, the window was told %v", len(instances), b.emitted())
	}
}
