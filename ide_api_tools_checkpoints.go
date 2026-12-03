package main

import (
	"errors"

	"github.com/izll/agent-session-manager-desktop/core/ideapi"
	"github.com/izll/agent-session-manager-desktop/core/view"
	"github.com/izll/agent-session-manager-desktop/session"
)

// The checkpoints of a tab's repository, for the IDE. What restores one is the window's
// own method, which takes a checkpoint of what it replaces first; what the window says
// before it does comes with the list. Nothing here changes the stored sessions.

// Checkpoints lists them by the tab's folder of now, as the window's dialog opens on.
func (b *ideBackend) Checkpoints(project, id string, index int) (out ideapi.Checkpoints, err error) {
	err = b.read(project, func() error {
		folder, err := b.checkpointFolder(id, index)
		if err != nil {
			return err
		}
		found, err := b.app.ListCheckpoints(id, index, folder)
		if err != nil {
			return ideRefusal(err)
		}
		busy := agentWorks(b.lastPass(), id)
		out = ideapi.Checkpoints{Folder: folder, Root: found.Root, AgentBusy: busy, Confirm: checkpointConfirm(busy)}
		for _, c := range found.Checkpoints {
			out.Checkpoints = append(out.Checkpoints, checkpointOf(c))
		}
		return nil
	})
	return out, err
}

// checkpointFolder is where the tab works. The server comes first, as in the window: a
// folder there can have its namesake on this computer.
func (b *ideBackend) checkpointFolder(id string, index int) (string, error) {
	tab, err := b.tab(id, index)
	if err != nil {
		return "", err
	}
	if tab.remote() {
		return "", ideRefusal(errors.New("error.checkpointsRemote"))
	}
	return b.app.GetTabWorkingDirectory(id, index), nil
}

// agentWorks: any tab's agent, since each can write into the same tree. A restore is not
// refused for it, as "busy" is read off a screen and may be wrong.
func agentWorks(pass view.SidebarUpdate, id string) bool {
	for _, tab := range pass.TabStatuses[id] {
		if tab.Activity == "busy" && tab.Agent != string(session.AgentTerminal) {
			return true
		}
	}
	return pass.Activities[id] == "busy"
}

func checkpointConfirm(busy bool) ideapi.CheckpointConfirm {
	agent := "checkpoints.restoreStopAgent"
	if busy {
		agent = "checkpoints.restoreAgentBusy"
	}
	return ideapi.CheckpointConfirm{
		Restore: englishTexts()["checkpoints.restoreMessage"] + "\n\n" + englishTexts()[agent],
		Delete:  englishTexts()["checkpoints.deleteMessage"],
	}
}

func checkpointOf(c Checkpoint) ideapi.Checkpoint {
	return ideapi.Checkpoint{ID: c.ID, Hash: c.Hash, Created: sameTime(c.Created), Label: c.Label, Kind: c.Kind,
		RestoredFrom: c.RestoredFrom, Session: c.Session, StatsKnown: c.StatsKnown,
		Files: c.Files, Insertions: c.Insertions, Deletions: c.Deletions}
}

// onCheckpoints makes a change to them, for a tab that is one: much of the app takes an
// index it has no record of for the session's own window.
func (b *ideBackend) onCheckpoints(project, id string, index int, do func(pid string) error) error {
	return b.act(project, func(pid string) error {
		if _, err := b.tab(id, index); err != nil {
			return err
		}
		return ideRefusal(do(pid))
	})
}

func (b *ideBackend) NewCheckpoint(project, id string, index int, folder, label string) (out ideapi.Checkpoint, err error) {
	err = b.onCheckpoints(project, id, index, func(pid string) error {
		made, err := b.app.CreateCheckpoint(id, index, folder, label, pid)
		out = checkpointOf(made)
		return err
	})
	return out, err
}

func (b *ideBackend) RestoreCheckpoint(project, id string, index int, folder, checkpoint string) (out ideapi.CheckpointRestored, err error) {
	err = b.onCheckpoints(project, id, index, func(pid string) error {
		done, err := b.app.RestoreCheckpoint(id, index, folder, checkpoint, pid)
		out = ideapi.CheckpointRestored{Before: checkpointOf(done.Before), Written: done.Written, Removed: done.Removed}
		return err
	})
	return out, err
}

func (b *ideBackend) DeleteCheckpoint(project, id string, index int, folder, checkpoint string) error {
	return b.onCheckpoints(project, id, index, func(pid string) error {
		return b.app.DeleteCheckpoint(id, index, folder, checkpoint, pid)
	})
}
