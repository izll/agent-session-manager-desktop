package main

import (
	"errors"
	"strings"

	"github.com/izll/agent-session-manager-desktop/core/ideapi"
	"github.com/izll/agent-session-manager-desktop/session"
)

// The changes of a tab beyond those its diff opens on: of another folder, and since the
// session started. A folder is picked from the list made here and never taken as the
// caller names it, so no request can point the diff at a folder the app has nothing to
// do with; the paths below it are guarded as they always were.

var (
	errIDENotADiffFolder = ideapi.BadRequest("that is not one of the tab's diff folders")
	errIDENoStart        = ideapi.Conflict("where the session started is not known: it was not started in a git repository")
	errIDEStartElsewhere = ideapi.Conflict("the session was not started in this repository, so there is nothing to compare it with here")
)

// workTreeTop is the top of the git work tree a folder is in, as git names it; "" for
// one that is in none.
func workTreeTop(folder string) string {
	if folder == "" {
		return ""
	}
	top, cancel := session.GitCommandTimed("-C", folder, "rev-parse", "--show-toplevel")
	defer cancel()
	out, err := top.Output()
	if err != nil {
		return ""
	}
	return strings.TrimRight(string(out), "\r\n")
}

func (b *ideBackend) DiffFolders(project, id string, index int) (out []ideapi.DiffFolder, err error) {
	err = b.read(project, func() error {
		_, out, err = b.diffFolders(id, index)
		return err
	})
	return out, err
}

// diffFolders lists every work tree the window can turn the tab's diff to, each once:
// two folders of one work tree have the same changes.
func (b *ideBackend) diffFolders(id string, index int) (*session.Instance, []ideapi.DiffFolder, error) {
	tab, err := b.tab(id, index)
	if err != nil {
		return nil, nil, err
	}
	if tab.remote() {
		return nil, nil, errIDEElsewhere
	}
	chosen := b.app.GetDiffFolder(id, index)
	shown := session.CanonicalProjectPath(workTreeTop(chosen.Path))
	var folders []ideapi.DiffFolder
	at := map[string]int{}
	add := func(folder, kind string) *ideapi.DiffFolder {
		top := workTreeTop(folder)
		if top == "" {
			return nil
		}
		key := session.CanonicalProjectPath(top)
		if _, listed := at[key]; !listed {
			at[key] = len(folders)
			folders = append(folders, ideapi.DiffFolder{Path: top, Kind: kind, Shown: key == shown})
		}
		return &folders[at[key]]
	}
	add(chosen.TabDir, "tab")
	if chosen.Custom {
		add(chosen.Path, "chosen")
	}
	for _, linked := range b.app.GetTabLinkedFolders(id, index) {
		if linked.IsGitRepo {
			add(linked.Path, "linked")
		}
	}
	trees, err := b.app.GetDiffWorktrees(id, index)
	if err != nil {
		return nil, nil, err
	}
	for _, tree := range trees {
		if folder := add(tree.Path, "worktree"); folder != nil {
			folder.Branch, folder.Detached = tree.Branch, tree.Detached
		}
	}
	return tab.inst, folders, nil
}

// viewed is the tab's session rooted where view asks, ready for its scope.
func (b *ideBackend) viewed(id string, index int, view ideapi.DiffView) (*session.Instance, error) {
	inst, err := b.rootedAt(id, index, view.Folder)
	if err != nil || view.Scope != ideapi.ScopeSession {
		return inst, err
	}
	if inst.BaseCommitSHA == "" {
		return nil, errIDENoStart
	}
	start, cancel := session.GitCommandTimed("-C", inst.BrowseRoot, "rev-parse", "--verify", "--quiet", "--end-of-options", inst.BaseCommitSHA+"^{commit}")
	defer cancel()
	if start.Run() != nil {
		return nil, errIDEStartElsewhere
	}
	return inst, nil
}

// rootedAt compares folders resolved: the caller may name one through a link, and is
// given the listed one.
func (b *ideBackend) rootedAt(id string, index int, folder string) (*session.Instance, error) {
	if folder == "" {
		return b.diffInstance(id, index)
	}
	inst, folders, err := b.diffFolders(id, index)
	if err != nil {
		return nil, err
	}
	wanted := session.CanonicalProjectPath(folder)
	for _, listed := range folders {
		if session.CanonicalProjectPath(listed.Path) == wanted {
			inst.BrowseRoot = listed.Path
			return inst, nil
		}
	}
	return nil, errIDENotADiffFolder
}

func (b *ideBackend) ChangesIn(project, id string, index int, view ideapi.DiffView) (out ideapi.Changes, err error) {
	err = b.read(project, func() error {
		inst, err := b.viewed(id, index, view)
		if err != nil {
			return err
		}
		list := inst.GetFullDiffFileList
		if view.Scope == ideapi.ScopeSession {
			list = inst.GetSessionDiffFileList
		}
		files, err := list()
		if err != nil {
			return err
		}
		out.Root = inst.BrowseRoot
		for _, f := range files {
			out.Files = append(out.Files, ideapi.Change{Path: f.Path, OldPath: f.OldPath, Status: f.Status,
				Added: f.Added, Removed: f.Removed, Binary: f.Binary})
		}
		return nil
	})
	return out, err
}

func (b *ideBackend) ChangeContentIn(project, id string, index int, view ideapi.DiffView, path string) (out ideapi.ChangeContent, err error) {
	err = b.read(project, func() error {
		inst, err := b.viewed(id, index, view)
		if err != nil {
			return err
		}
		read := inst.UncommittedSides
		if view.Scope == ideapi.ScopeSession {
			read = inst.SidesSinceStart
		}
		sides, err := read(path)
		if errors.Is(err, session.ErrOutsideDiffRoot) {
			return ideapi.BadRequest(err.Error())
		}
		if err != nil {
			return err
		}
		out = ideapi.ChangeContent(*sides)
		return nil
	})
	return out, err
}
