package main

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/izll/agent-session-manager-desktop/core/ideapi"
	"github.com/izll/agent-session-manager-desktop/session"
)

// The second part of the IDE's API: tabs started, stopped and branched, the list's
// other edits, and what is typed into an agent. Each does what the window's own
// button does, through the same App method where there is one.

var (
	errIDETabStopped     = ideapi.Conflict("the tab is stopped")
	errIDENotRunning     = ideapi.Conflict("the session is not running")
	errIDEElsewhere      = ideapi.BadRequest("this cannot be done yet to a tab on a server")
	errIDENoConversation = ideapi.BadRequest("there is no such conversation here")
	errIDELinesInShell   = ideapi.Conflict("a terminal runs every line it is given: send a text of several lines with submit, or as one line")
)

// ideYoloSettle is how long a Claude pane is given to show the mode it was switched to.
const ideYoloSettle = time.Second

// ideTab is one tab as a request found it.
type ideTab struct {
	inst  *session.Instance
	index int
	main  bool
	agent session.AgentType
	// stopped is what the record says; live asks the multiplexer.
	stopped bool
	// autoYes: started with YOLO, by the tab's own flag or the session's.
	autoYes bool
}

// tab finds a tab, and refuses an index that is none: much of the app takes one it has
// no record of for the session's own window, and would act on that instead.
func (b *ideBackend) tab(id string, index int) (ideTab, error) {
	inst, err := b.app.storage.GetInstance(id)
	if err != nil {
		return ideTab{}, err
	}
	if fw := yoloTab(inst, index); fw != nil {
		return ideTab{inst: inst, index: index, agent: cmp.Or(fw.Agent, inst.Agent), stopped: fw.Stopped,
			autoYes: fw.AutoYes || inst.AutoYes}, nil
	}
	if index != inst.GetMainWindowIndex() {
		return ideTab{}, ideapi.ErrNoSuchTab
	}
	return ideTab{inst: inst, index: index, main: true, agent: inst.Agent, stopped: inst.MainWindowStopped, autoYes: inst.AutoYes}, nil
}

func (t ideTab) sessionRuns() bool { return t.inst.Status == session.StatusRunning }

// remote: the tab runs on a server.
func (t ideTab) remote() bool { return t.inst.ServerForWindow(t.index) != "" }

// elsewhere: the tab runs on another machine than its session, where the App methods
// that only know the session's would reach nothing, or another tab.
func (t ideTab) elsewhere() bool { return t.inst.ServerForWindow(t.index) != t.inst.ServerID }

// live refuses a tab nothing runs in: what is typed into one is lost, or meets
// whatever is started there next.
func (t ideTab) live() error {
	if t.stopped || (!t.sessionRuns() && !t.elsewhere()) {
		return errIDETabStopped
	}
	running, err := t.inst.TabRunning(t.index)
	if err == nil && !running {
		err = errIDETabStopped
	}
	return err
}

// act does what leaves the stored sessions as they are — a key, a repaint — so the
// window has nothing to load again.
func (b *ideBackend) act(project string, do func(expectedProjectID string) error) error {
	if err := b.writable(project); err != nil {
		return err
	}
	return do(ideapi.StorageID(project))
}

// read answers from the open project, whoever owns it. Asked again afterwards: after a
// switch meanwhile, what was read may be of either project.
func (b *ideBackend) read(project string, do func() error) error {
	if err := b.open(project); err != nil {
		return err
	}
	if err := do(); err != nil {
		return err
	}
	return b.open(project)
}

// CycleYolo presses the window's YOLO button: Shift+Tab into a running Claude, whose
// modes it goes through one by one, and the stored flag — with a restart — elsewhere.
func (b *ideBackend) CycleYolo(project, id string, index int) (yolo bool, err error) {
	err = b.change(project, func(pid string) error {
		tab, err := b.tab(id, index)
		if err != nil {
			return err
		}
		if !session.AgentConfigs[tab.agent].SupportsAutoYes {
			return ideapi.BadRequest(fmt.Sprintf("%s has no YOLO mode", tab.agent))
		}
		if tab.elsewhere() {
			return errIDEElsewhere
		}
		// Its own flag is the session's, and switching that restarts every tab
		// of the session: not what a button on a stopped one is pressed for.
		if tab.main && tab.sessionRuns() && tab.stopped {
			return errIDETabStopped
		}
		// Claude says in its pane what it is on; the flag only says how it started.
		inPane := tab.agent == session.AgentClaude && tab.sessionRuns() && !tab.stopped
		was := inPane && tab.inst.DetectYoloForWindow(index)
		if _, err := b.app.CycleYoloMode(id, index, pid); err != nil {
			return err
		}
		if inPane {
			yolo = waitForYoloChange(tab.inst, index, was)
			return nil
		}
		after, err := b.tab(id, index)
		yolo = after.autoYes
		return err
	})
	return yolo, err
}

// waitForYoloChange reads the pane until it differs from what it was. Not every step
// of Claude's modes changes it, so in the end it answers what it still reads.
func waitForYoloChange(inst *session.Instance, index int, was bool) bool {
	for deadline := time.Now().Add(ideYoloSettle); time.Now().Before(deadline); {
		time.Sleep(100 * time.Millisecond)
		if now := inst.DetectYoloForWindow(index); now != was {
			return now
		}
	}
	return was
}

// StartTab starts a tab that is stopped; one that runs is left running. In a stopped
// session that is the start dialog's "only this tab".
func (b *ideBackend) StartTab(project, id string, index int) error {
	return b.change(project, func(pid string) error {
		tab, err := b.tab(id, index)
		if err != nil {
			return err
		}
		if !tab.sessionRuns() {
			return b.app.StartTabOnly(id, index, pid)
		}
		if err := tab.live(); !errors.Is(err, errIDETabStopped) {
			return err
		}
		return b.app.RestartTab(id, index, pid)
	})
}

// StopTab stops a tab; one already stopped is left so. The session's last running tab
// takes the session with it, as in the window.
func (b *ideBackend) StopTab(project, id string, index int) error {
	return b.change(project, func(pid string) error {
		tab, err := b.tab(id, index)
		if err != nil || tab.stopped || !tab.sessionRuns() {
			return err
		}
		return b.app.StopTab(id, index, pid)
	})
}

// RestartTab ends what runs in the tab and starts it again, on its own conversation.
// In a stopped session there is nothing to end: it is started, alone.
func (b *ideBackend) RestartTab(project, id string, index int) error {
	return b.change(project, func(pid string) error {
		tab, err := b.tab(id, index)
		if err != nil {
			return err
		}
		if !tab.sessionRuns() {
			return b.app.StartTabOnly(id, index, pid)
		}
		return b.app.RestartTab(id, index, pid)
	})
}

// RedrawTab is the window's Refresh button, Ctrl+L included: the program in the pane
// has to draw itself again, which a repaint of what tmux holds does not make it do.
func (b *ideBackend) RedrawTab(project, id string, index int) error {
	return b.act(project, func(pid string) error {
		tab, err := b.tab(id, index)
		if err != nil {
			return err
		}
		if tab.remote() {
			return errIDEElsewhere
		}
		if err := tab.live(); err != nil {
			return err
		}
		return b.app.RefreshWindow(id, index, pid)
	})
}

func (b *ideBackend) DeleteSession(project, id string) error {
	return b.change(project, func(pid string) error { return b.app.DeleteSession(id, pid) })
}

func (b *ideBackend) NewGroup(project, name string) (group ideapi.Group, err error) {
	err = b.change(project, func(pid string) error {
		made, err := b.app.CreateGroup(name, pid)
		if err != nil {
			return err
		}
		group = ideapi.Group{ID: made.ID, Name: made.Name}
		return nil
	})
	return group, err
}

func (b *ideBackend) RenameGroup(project, group, name string) error {
	return b.change(project, func(pid string) error { return b.app.RenameGroup(group, name, pid) })
}

func (b *ideBackend) DeleteGroup(project, group string) error {
	return b.change(project, func(pid string) error { return b.app.DeleteGroup(group, pid) })
}

// Fork branches a tab's conversation as the window's fork dialog does. The app makes
// the branch with the session's agent, in its directory, so a tab that differs in
// either is refused here: its conversation would not be found there.
func (b *ideBackend) Fork(project, id string, index int, target, name string) (fork ideapi.Fork, err error) {
	if name == "" {
		name = "Fork " + time.Now().Format("15:04:05")
	}
	err = b.change(project, func(pid string) error {
		tab, err := b.tab(id, index)
		if err != nil {
			return err
		}
		if err := tab.forkable(target); err != nil {
			return err
		}
		source, err := b.app.ForkSession(id, index, pid)
		if err != nil {
			return err
		}
		if target == ideapi.ForkToTab {
			at, err := b.app.ForkToNewTab(id, name, source.SessionID, pid)
			fork = ideapi.Fork{SessionID: id, Index: at}
			return err
		}
		made, err := b.app.ForkToNewSession(id, name, source.SessionID, pid)
		if err != nil {
			return err
		}
		inst, err := b.app.storage.GetInstance(made.ID)
		if err != nil {
			return err
		}
		fork = ideapi.Fork{SessionID: made.ID, Index: inst.GetMainWindowIndex()}
		return nil
	})
	return fork, err
}

func (t ideTab) forkable(target string) error {
	switch {
	case session.AgentConfigs[t.agent].ForkFlag == "":
		return ideapi.BadRequest(fmt.Sprintf("%s cannot fork a conversation", t.agent))
	case t.agent != t.inst.Agent:
		return ideapi.BadRequest("a tab that runs another agent than its session cannot be forked yet")
	case !t.inst.UsesSessionDirectory(t.index):
		return ideapi.BadRequest("a tab with a folder of its own cannot be forked yet")
	case target == ideapi.ForkToSession && t.inst.ServerID != "":
		return errIDEElsewhere
	case !t.sessionRuns():
		return errIDENotRunning
	}
	return nil
}

// Conversations are those of the tab's agent in the folder the tab was made for, on
// the machine it runs on. An agent that keeps no list has none.
func (b *ideBackend) Conversations(project, id string, index int) (out []ideapi.Conversation, err error) {
	err = b.read(project, func() error {
		tab, err := b.tab(id, index)
		if err != nil || !session.AgentConfigs[tab.agent].SupportsResume {
			return err
		}
		server := tab.inst.ServerForWindow(index)
		if server != "" {
			if _, err := b.app.connectionFor(server); err != nil {
				return err
			}
		}
		_, folder := tab.inst.TabPlacement(index)
		found, err := session.ListAgentSessionsOn(id, server, tab.agent, folder)
		if err != nil {
			return err
		}
		slices.SortStableFunc(found, func(x, y session.AgentSession) int { return y.UpdatedAt.Compare(x.UpdatedAt) })
		for _, one := range found {
			out = append(out, ideapi.Conversation{ID: one.SessionID, Title: conversationTitle(one), At: ideTime(one.UpdatedAt), Messages: one.MessageCount})
		}
		return nil
	})
	return out, err
}

// maxConversationTitle is in characters; a first prompt can be a whole document.
const maxConversationTitle = 200

func conversationTitle(s session.AgentSession) string {
	for _, text := range []string{s.FirstPrompt, s.Summary, s.LastPrompt} {
		title := strings.Join(strings.Fields(text), " ")
		if title == "" {
			continue
		}
		if utf8.RuneCountInString(title) > maxConversationTitle {
			title = string([]rune(title)[:maxConversationTitle]) + "…"
		}
		return title
	}
	return s.SessionID
}

// ideTime is a time as the API writes it; "" for one not known.
func ideTime(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	return at.UTC().Format(time.RFC3339)
}

// Resume restarts a tab on a conversation. Checked first: the app would start a new
// one in place of one it cannot find, which the window's picker cannot ask for.
func (b *ideBackend) Resume(project, id string, index int, conversation string) error {
	return b.change(project, func(pid string) error {
		tab, err := b.tab(id, index)
		if err != nil {
			return err
		}
		if !session.AgentConfigs[tab.agent].SupportsResume {
			return ideapi.BadRequest(fmt.Sprintf("%s cannot resume a conversation", tab.agent))
		}
		if tab.remote() {
			return errIDEElsewhere
		}
		if !session.IsSafeResumeID(conversation) || !session.ResumeIDExistsForDir(tab.agent, conversation, tab.inst.Path) {
			return errIDENoConversation
		}
		switch {
		case tab.sessionRuns():
			return b.app.RestartTabWithResume(id, index, conversation, pid)
		case tab.main:
			return b.app.StartSessionWithResume(id, conversation, pid)
		}
		// No pane to restart: the tab is started alone, on the conversation its
		// record names.
		if err := b.edit(pid, id, func(inst *session.Instance) error {
			fw := yoloTab(inst, index)
			if fw == nil {
				return ideapi.ErrNoSuchTab
			}
			fw.ResumeSessionID = conversation
			return nil
		}); err != nil {
			return err
		}
		return b.app.StartTabOnly(id, index, pid)
	})
}

// edit changes a stored session in one admission, so nothing else the app does to it
// comes between reading and writing. do sees the session as it is then.
func (b *ideBackend) edit(expectedProjectID, id string, do func(*session.Instance) error) error {
	done, err := b.app.beginExpectedProjectMutation(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	inst, err := b.app.storage.GetInstance(id)
	if err != nil {
		return err
	}
	if err := do(inst); err != nil {
		return err
	}
	return b.app.storage.UpdateInstance(inst)
}

// SetTabOrder sets the whole order, where the window moves one tab at a time: made of
// such moves, an order could be left half done.
func (b *ideBackend) SetTabOrder(project, id string, order []int) error {
	return b.change(project, func(pid string) error {
		return b.edit(pid, id, func(inst *session.Instance) error {
			if err := inst.SetTabOrder(order); err != nil {
				return ideapi.BadRequest(err.Error())
			}
			return nil
		})
	})
}

// MoveSession says where by a neighbour, where the window says it by index: the IDE's
// list may be a moment old. The index is found and used in one admission.
func (b *ideBackend) MoveSession(project, id, before string) error {
	return b.change(project, func(pid string) error {
		done, err := b.app.beginExpectedProjectMutation(pid)
		if err != nil {
			return err
		}
		defer done()
		instances, _, _, err := b.app.storage.LoadAllWithSettings()
		if err != nil {
			return err
		}
		if id == before {
			return nil
		}
		// Counted without the moved session, which leaves its place first.
		others := slices.DeleteFunc(slices.Clone(instances), func(inst *session.Instance) bool { return inst.ID == id })
		target := len(others)
		if before != "" {
			target = slices.IndexFunc(others, func(inst *session.Instance) bool { return inst.ID == before })
			if target < 0 {
				return ideapi.BadRequest("there is no session to put it before")
			}
		}
		return b.app.storage.MoveInstanceToIndex(id, target)
	})
}

// Prompt types text into a tab. Unlike SendPromptToWindow it goes by the request
// whether to send it, not by the dictation's setting.
func (b *ideBackend) Prompt(project, id string, index int, text string, submit bool) error {
	text = promptText(text)
	if text == "" {
		return ideapi.BadRequest("there is no text to type")
	}
	return b.act(project, func(pid string) error {
		done, err := b.app.beginExpectedProjectMutation(pid)
		if err != nil {
			return err
		}
		defer done()
		tab, err := b.tab(id, index)
		if err != nil {
			return err
		}
		// An agent takes a paste as one message. A shell may not, nor say so, and
		// a line break then runs what was only to be typed.
		if !submit && tab.agent == session.AgentTerminal && strings.Contains(text, "\n") {
			return errIDELinesInShell
		}
		if err := tab.live(); err != nil {
			return err
		}
		return tab.inst.SendPromptToWindowWithSubmit(text, index, submit)
	})
}

// promptText is text with nothing in it that a terminal takes for a key. A carriage
// return is Enter, and the escape sequence that ends a paste would let the rest of the
// text be typed as if by hand.
func promptText(text string) string {
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text)
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || (r >= 0x20 && r != 0x7f && (r < 0x80 || r > 0x9f)) {
			return r
		}
		return -1
	}, text)
}

// Reply presses one of the window's quick replies.
func (b *ideBackend) Reply(project, id string, index int, action string) error {
	return b.act(project, func(pid string) error {
		tab, err := b.tab(id, index)
		if err != nil {
			return err
		}
		if tab.elsewhere() {
			return errIDEElsewhere
		}
		if err := tab.live(); err != nil {
			return err
		}
		return b.app.QuickReplyTab(id, index, action, pid)
	})
}
