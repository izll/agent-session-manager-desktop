package main

import (
	"path"
	"path/filepath"
	"strings"
)

// The worktrees of the repository the diff shows.
//
// A repository can have several checkouts — git worktrees — each on its own branch,
// often one per agent. The diff's folder menu lists them, so the diff can be turned
// to another one's changes as to any folder. Read where the tab works: on its server
// for a tab on one.

// Worktree is one checkout of a repository.
type Worktree struct {
	Path string `json:"path"`
	// Branch is the checked-out branch, without refs/heads/; empty when detached.
	Branch   string `json:"branch"`
	Detached bool   `json:"detached"`
	// Current marks the one the diff shows now.
	Current bool `json:"current"`
}

// parseWorktreeList reads `git worktree list --porcelain`. A bare repository has no
// checkout to show, and a prunable one is gone from disk; neither is listed.
func parseWorktreeList(porcelain string) []Worktree {
	var list []Worktree
	for _, block := range strings.Split(strings.ReplaceAll(porcelain, "\r\n", "\n"), "\n\n") {
		var tree Worktree
		skip := false
		for _, line := range strings.Split(block, "\n") {
			key, value, _ := strings.Cut(line, " ")
			switch key {
			case "worktree":
				tree.Path = value
			case "branch":
				tree.Branch = strings.TrimPrefix(value, "refs/heads/")
			case "detached":
				tree.Detached = true
			case "bare", "prunable":
				skip = true
			}
		}
		if tree.Path != "" && !skip {
			list = append(list, tree)
		}
	}
	return list
}

// GetDiffWorktrees lists the worktrees of the repository a tab's diff shows, the one
// it shows marked. Outside a repository there are none, which is not an error.
func (a *App) GetDiffWorktrees(sessionID string, windowIdx int) ([]Worktree, error) {
	inst, err := a.storage.GetInstance(sessionID)
	if err != nil {
		return nil, err
	}
	dir := a.GetDiffFolder(sessionID, windowIdx).Path
	if dir == "" {
		return []Worktree{}, nil
	}
	top, err := inst.GitOnWindow(windowIdx, "-C", dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return []Worktree{}, nil
	}
	out, err := inst.GitOnWindow(windowIdx, "-C", dir, "worktree", "list", "--porcelain")
	if err != nil {
		return []Worktree{}, nil
	}
	current := cleanGitPath(string(top))
	list := parseWorktreeList(string(out))
	local := inst.ServerForWindow(windowIdx) == ""
	for i := range list {
		list[i].Current = cleanGitPath(list[i].Path) == current
		// Git prints forward slashes on Windows too; a folder on this computer is
		// handed back in its own form. A server's paths are left as the server has them.
		if local {
			list[i].Path = filepath.FromSlash(list[i].Path)
		}
	}
	if list == nil {
		list = []Worktree{}
	}
	return list, nil
}

// cleanGitPath compares paths as git prints them: forward slashes on every platform.
func cleanGitPath(p string) string {
	return path.Clean(strings.ReplaceAll(strings.TrimSpace(p), `\`, "/"))
}
