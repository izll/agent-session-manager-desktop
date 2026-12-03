package main

import (
	"github.com/izll/agent-session-manager-desktop/core/ideapi"
	"github.com/izll/agent-session-manager-desktop/session"
)

// Tabs moved between sessions, and sessions merged, from the IDE. Each refusal is the
// app's own, asked before the move so it can be told from a failure, and asked again by
// the move itself.

// errIDEOnlyTab: the app merges the session of an only tab, which removes it. The window
// asks the user first; here that has to be asked for by its name.
var errIDEOnlyTab = ideapi.Conflict("this is the session's only tab: merge the session instead")

var errIDENoTarget = ideapi.BadRequest("there is no such session to move it to")

// moveTargets lists the other sessions, with why each would refuse what goes there.
func (b *ideBackend) moveTargets(from string, refusal func(to *session.Instance) string) ([]ideapi.MoveTarget, error) {
	instances, _, err := b.app.storage.LoadAll()
	if err != nil {
		return nil, err
	}
	var out []ideapi.MoveTarget
	for _, inst := range instances {
		if inst.ID != from {
			out = append(out, ideapi.MoveTarget{SessionID: inst.ID, Name: inst.Name, Refusal: refusal(inst)})
		}
	}
	return out, nil
}

func (b *ideBackend) MoveTargets(project, id string, index int) (out ideapi.MoveTargets, err error) {
	err = b.read(project, func() error {
		tab, err := b.tab(id, index)
		if err != nil {
			return err
		}
		out.OnlyTab = tab.inst.IsOnlyTab(index)
		out.NewSession = ideText(tab.inst.SplitRefusal(index))
		out.Sessions, err = b.moveTargets(id, func(to *session.Instance) string {
			if out.OnlyTab {
				return errIDEOnlyTab.Error()
			}
			return ideText(tab.inst.MoveRefusal(index, to))
		})
		return err
	})
	return out, err
}

// moveTarget is the session something is to go into.
func (b *ideBackend) moveTarget(id string) (*session.Instance, error) {
	instances, _, err := b.app.storage.LoadAll()
	if err != nil {
		return nil, err
	}
	for _, inst := range instances {
		if inst.ID == id {
			return inst, nil
		}
	}
	return nil, errIDENoTarget
}

func refusedMove(reason string) error {
	if reason == "" {
		return nil
	}
	return ideapi.Conflict(ideText(reason))
}

func (b *ideBackend) MoveTab(project, id string, index int, to ideapi.TabMove) (out ideapi.Moved, err error) {
	err = b.change(project, func(pid string) error {
		tab, err := b.tab(id, index)
		if err != nil {
			return err
		}
		if to.Target == ideapi.MoveToNew {
			if err := refusedMove(tab.inst.SplitRefusal(index)); err != nil {
				return err
			}
			moved, err := b.app.MoveTabToNewSession(id, index, to.Name, pid)
			return movedTo(&out, moved, err)
		}
		target, err := b.moveTarget(to.SessionID)
		if err != nil {
			return err
		}
		if tab.inst.IsOnlyTab(index) && target.ID != id {
			return errIDEOnlyTab
		}
		if err := refusedMove(tab.inst.MoveRefusal(index, target)); err != nil {
			return err
		}
		moved, err := b.app.MoveTabToSession(id, index, to.SessionID, pid)
		return movedTo(&out, moved, err)
	})
	return out, err
}

func movedTo(out *ideapi.Moved, moved *TabMoveResult, err error) error {
	if err != nil {
		return ideRefusal(err)
	}
	*out = ideapi.Moved{SessionID: moved.SessionID, SessionName: moved.SessionName, Index: moved.WindowIdx,
		TabsMoved: moved.TabsMoved, TasksMoved: moved.TasksMoved}
	return nil
}

func (b *ideBackend) MergeTargets(project, id string) (out []ideapi.MoveTarget, err error) {
	err = b.read(project, func() error {
		inst, err := b.app.storage.GetInstance(id)
		if err != nil {
			return err
		}
		out, err = b.moveTargets(id, func(to *session.Instance) string { return ideText(inst.MergeRefusal(to)) })
		return err
	})
	return out, err
}

func (b *ideBackend) MergeSession(project, id, into string) (out ideapi.Moved, err error) {
	begun := false
	err = b.change(project, func(pid string) error {
		inst, err := b.app.storage.GetInstance(id)
		if err != nil {
			return err
		}
		target, err := b.moveTarget(into)
		if err != nil {
			return err
		}
		if err := refusedMove(inst.MergeRefusal(target)); err != nil {
			return err
		}
		begun = true
		moved, err := b.app.MergeSessionInto(id, into, pid)
		return movedTo(&out, moved, err)
	})
	if err != nil && begun {
		// A merge that fails part way keeps the tabs it has moved.
		b.tellChanged()
	}
	return out, err
}
