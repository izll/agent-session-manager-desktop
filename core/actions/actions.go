// Package actions changes sessions and tabs: creates, starts, stops, renames
// and closes them. Each action passes the project gate first and keeps the
// multiplexer and the store in step — a change made in tmux that cannot be
// saved is undone, so the two never disagree about what exists.
//
// It lives outside the desktop app so a headless daemon changes sessions the
// same way. What only the desktop has — the connections to remote servers, the
// poll's record of what is running — reaches in through hooks.
package actions

import (
	"errors"
	"fmt"
	"log"

	"github.com/izll/agent-session-manager-desktop/core/projectgate"
	"github.com/izll/agent-session-manager-desktop/session"
)

// Begin admits one mutation of the project the caller expects to be active,
// and returns what ends it. Session IDs are not unique across projects, so a
// request made while one project was open must not land in another one.
type Begin func(expectedProjectID string) (done func(), err error)

// GateBegin admits mutations through gate, with active telling which project
// storage targets.
func GateBegin(gate *projectgate.Gate, active projectgate.ActiveProject) Begin {
	return func(expectedProjectID string) (func(), error) {
		return gate.BeginExpectedMutation(expectedProjectID, active)
	}
}

// Deps is what every action works on. Storage and Begin are required.
type Deps struct {
	Storage *session.Storage
	Begin   Begin
	// SessionStopped runs after a session was stopped on purpose, while the
	// mutation is still admitted, so the next start after a reboot does not
	// offer it back. Nil forgets it from the running record (ForgetStopped).
	SessionStopped func(projectID, sessionID string)
}

// ErrRemoteTab refuses a tab on another machine from a caller that cannot
// connect to it: the tab would be made against this computer's multiplexer.
var ErrRemoteTab = errors.New("a tab on a server needs a connection to it, which this caller cannot make")

// PersistOrRollback saves a change already made outside the store — in tmux —
// and undoes it when the save fails, so a session or tab never exists in one
// and not the other. Both errors are reported.
func PersistOrRollback(persist, rollback func() error) error {
	if err := persist(); err != nil {
		return errors.Join(err, rollback())
	}
	return nil
}

// ForgetStopped takes a session out of the running record, which the first
// start after a reboot offers to bring back: one stopped on purpose is not
// interrupted work.
func ForgetStopped(storage *session.Storage, projectID, sessionID string) {
	if err := storage.UpdateRunningSnapshot(projectID, func(snapshot *session.RunningSnapshot) bool {
		return snapshot.Forget(sessionID)
	}); err != nil {
		log.Printf("[running] could not forget stopped session %s: %v", sessionID, err)
	}
}

// NewSession is what a session is created from.
type NewSession struct {
	Name      string
	Path      string
	Agent     session.AgentType
	AutoYes   bool
	ExtraArgs string
	// ServerID names the machine it runs on; empty is this computer. Its
	// commands reach there through session.RouteInstance, which the owner
	// installs.
	ServerID string
	// Worktree gives the session a git checkout of its own, on its own branch,
	// so two agents can work on one repository without editing the same files.
	// Branch empty derives one from the session's name.
	Worktree bool
	Branch   string
	// CustomCommand is what session.AgentCustom runs.
	CustomCommand string
}

// CreateSession creates and stores a session; it is not started.
func CreateSession(d Deps, req NewSession, expectedProjectID string) (*session.Instance, error) {
	done, err := d.Begin(expectedProjectID)
	if err != nil {
		return nil, err
	}
	defer done()
	inst, err := session.NewInstance(req.Name, req.Path, req.AutoYes, req.Agent, req.ExtraArgs)
	if err != nil {
		return nil, err
	}
	// Refuse before storing anything. The session is created first and started
	// second, so an agent that is not installed used to leave a session in the
	// sidebar that had never run and never could — the error appeared, and the
	// dead entry stayed behind next to it.
	//
	// Both halves of what a session needs are checked: the multiplexer it runs
	// in, and the agent it runs. Only the agent was, so a missing multiplexer
	// still produced that dead entry — and on Windows, where the multiplexer is
	// a separate download rather than something most machines already have,
	// that is the likelier one to be missing.
	inst.ServerID = req.ServerID
	inst.CustomCommand = req.CustomCommand
	if req.ServerID == "" {
		if err := session.CheckMultiplexer(); err != nil {
			return nil, err
		}
		if err := session.CheckAgentCommand(inst); err != nil {
			return nil, err
		}
	} else {
		// Both checks belong to the machine the session will run on, and both
		// were made against it by the connection test — which is also where a
		// missing multiplexer can be fixed. Repeating them here would ask this
		// computer about a server's software.
		if _, err := d.Storage.FindServer(req.ServerID); err != nil {
			return nil, err
		}
	}
	// The worktree is made before the session is stored, so a failure leaves
	// nothing behind: no half-made session in the sidebar, no directory the
	// user did not ask for.
	if req.Worktree {
		if err := giveSessionItsOwnWorktree(inst, req.Path, req.Branch); err != nil {
			return nil, err
		}
	}

	if err := d.Storage.AddInstance(inst); err != nil {
		if inst.WorktreeDir != "" {
			// Storing failed, so the session will not exist — and neither
			// should the checkout made for it.
			_ = inst.RemoveWorktree(inst.WorktreeRepoRoot, inst.WorktreeDir,
				inst.WorktreeBranch, true)
		}
		return nil, err
	}
	return inst, nil
}

// giveSessionItsOwnWorktree points a session at a fresh checkout of its
// repository, on a branch of its own.
func giveSessionItsOwnWorktree(inst *session.Instance, path, branch string) error {
	repoRoot := inst.RepoRootOf(path)
	if repoRoot == "" {
		return fmt.Errorf("error.worktreeNeedsRepo")
	}

	plan, err := inst.CreateWorktree(session.PlanWorktreeNamed(repoRoot, inst.Name, branch))
	if err != nil {
		return err
	}

	// The session works in the worktree: its path is what the multiplexer
	// opens, what the agent is started in, and what the diff reads.
	inst.Path = plan.Dir
	inst.WorktreeDir = plan.Dir
	inst.WorktreeBranch = plan.Branch
	inst.WorktreeRepoRoot = plan.RepoRoot
	return nil
}

// StartSession starts a session on a fresh conversation.
func StartSession(d Deps, id, expectedProjectID string) error {
	done, err := d.Begin(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	inst, err := d.Storage.GetInstance(id)
	if err != nil {
		return err
	}

	// A start without resume is a new conversation. Clear any saved
	// ResumeSessionID so it doesn't accidentally resume; StartWithResume("")
	// generates a fresh --session-id where the agent supports one.
	log.Printf("[StartSession] id=%s agent=%s starting a fresh conversation", id, inst.Agent)
	inst.ResumeSessionID = ""

	if err := inst.Start(); err != nil {
		return err
	}
	return PersistOrRollback(
		func() error { return d.Storage.UpdateInstance(inst) },
		func() error { return inst.Stop() },
	)
}

// StopSession stops a session and records it as stopped on purpose.
func StopSession(d Deps, id, expectedProjectID string) error {
	done, err := d.Begin(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	inst, err := d.Storage.GetInstance(id)
	if err != nil {
		return err
	}
	if err := inst.Stop(); err != nil {
		return err
	}
	// Stopped on purpose, so not something a restart should bring back.
	if d.SessionStopped != nil {
		d.SessionStopped(expectedProjectID, id)
	} else {
		ForgetStopped(d.Storage, expectedProjectID, id)
	}
	return d.Storage.UpdateInstance(inst)
}

// RenameSession renames a session.
func RenameSession(d Deps, id, name, expectedProjectID string) error {
	done, err := d.Begin(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	inst, err := d.Storage.GetInstance(id)
	if err != nil {
		return err
	}
	inst.Name = name
	return d.Storage.UpdateInstance(inst)
}

// NewTab is what a tab is created from.
type NewTab struct {
	SessionID string
	// ServerID places the tab on a server; empty keeps it on the session's own
	// machine. A tab on a server needs Route.
	ServerID string
	// IsAgent makes an agent tab running Agent; otherwise a terminal tab.
	IsAgent   bool
	Agent     session.AgentType
	Name      string
	ExtraArgs string
	WorkDir   string
	// ResumeID continues an existing conversation; empty starts a fresh one.
	ResumeID string
	// Worktree gives the tab a checkout and a branch of its own; Branch empty
	// derives one from the tab's name.
	Worktree bool
	Branch   string
	// CustomCommand is what session.AgentCustom runs.
	CustomCommand string
	// Route runs once the session is known and before the tab is made, while
	// the mutation is admitted: where the owner points the tab at its server.
	// It must not dial — that would hold every other mutation for as long as
	// the server takes — so the connection is made before the action is called.
	Route func(inst *session.Instance)
}

// CreateTab adds a tab to a session and returns its window index, so the
// caller can switch to it straight away.
func CreateTab(d Deps, req NewTab, expectedProjectID string) (int, error) {
	if req.ServerID != "" && req.Route == nil {
		return -1, ErrRemoteTab
	}
	done, err := d.Begin(expectedProjectID)
	if err != nil {
		return -1, err
	}
	defer done()
	inst, err := d.Storage.GetInstance(req.SessionID)
	if err != nil {
		return -1, err
	}
	if req.Route != nil {
		req.Route(inst)
	}

	var newIdx int
	if req.IsAgent {
		newIdx, err = inst.NewAgentTab(session.NewTabRequest{
			ServerID:       req.ServerID,
			Name:           req.Name,
			Agent:          req.Agent,
			ExtraArgs:      req.ExtraArgs,
			WorkDir:        req.WorkDir,
			ResumeID:       req.ResumeID,
			Worktree:       req.Worktree,
			WorktreeBranch: req.Branch,
			CustomCommand:  req.CustomCommand,
		})
	} else {
		newIdx, err = inst.NewWindowWithNameOn(req.ServerID, req.Name, req.WorkDir)
	}
	if err != nil {
		return -1, err
	}
	if err := PersistOrRollback(
		func() error { return d.Storage.UpdateInstance(inst) },
		func() error { return inst.DeleteWindow(newIdx) },
	); err != nil {
		return -1, err
	}
	return newIdx, nil
}

// CloseTab closes a tab into the trash, from where it can be restored.
func CloseTab(d Deps, sessionID string, windowIdx int, expectedProjectID string) error {
	done, err := d.Begin(expectedProjectID)
	if err != nil {
		return err
	}
	defer done()
	return d.Storage.TrashTab(sessionID, windowIdx)
}

// RenameTab renames a tab, in tmux and in the store.
func RenameTab(d Deps, sessionID string, windowIdx int, name, expectedProjectID string) error {
	// Logged at every exit, because a tab name that goes missing leaves nothing
	// behind to look at: the name lives in tmux and in the store, and if the two
	// ever disagree there is no way afterwards to tell which step failed. A
	// renamed tab reverting to its default has been reported and could not be
	// traced for exactly this reason.
	done, err := d.Begin(expectedProjectID)
	if err != nil {
		log.Printf("[RenameTab] refused session=%s win=%d name=%q: %v", sessionID, windowIdx, name, err)
		return err
	}
	defer done()
	inst, err := d.Storage.GetInstance(sessionID)
	if err != nil {
		log.Printf("[RenameTab] session not found session=%s win=%d name=%q: %v", sessionID, windowIdx, name, err)
		return err
	}
	oldName, err := inst.RenameWindow(windowIdx, name)
	if err != nil {
		log.Printf("[RenameTab] tmux rename failed session=%s win=%d name=%q: %v", sessionID, windowIdx, name, err)
		return err
	}
	if err := PersistOrRollback(
		func() error { return d.Storage.UpdateInstance(inst) },
		func() error {
			_, rollbackErr := inst.RenameWindow(windowIdx, oldName)
			return rollbackErr
		},
	); err != nil {
		log.Printf("[RenameTab] not persisted, rolled back session=%s win=%d %q→%q: %v",
			sessionID, windowIdx, oldName, name, err)
		return err
	}
	log.Printf("[RenameTab] session=%s win=%d %q→%q (main=%v)",
		sessionID, windowIdx, oldName, name, windowIdx == inst.GetMainWindowIndex())
	return nil
}
