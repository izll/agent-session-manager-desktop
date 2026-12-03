package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/izll/agent-session-manager-desktop/session"
)

func TestParseWorktreeList(t *testing.T) {
	porcelain := "worktree /src/app\nHEAD 1111\nbranch refs/heads/main\n\n" +
		"worktree /src/app-worktrees/feat\nHEAD 2222\nbranch refs/heads/feature/x\nlocked\n\n" +
		"worktree /src/app-worktrees/detached\nHEAD 3333\ndetached\n\n" +
		"worktree /src/app-worktrees/gone\nHEAD 4444\nbranch refs/heads/gone\nprunable gitdir file points to non-existent location\n\n" +
		"worktree /src/bare.git\nbare\n"
	got := parseWorktreeList(porcelain)
	want := []Worktree{
		{Path: "/src/app", Branch: "main"},
		{Path: "/src/app-worktrees/feat", Branch: "feature/x"},
		{Path: "/src/app-worktrees/detached", Branch: "", Detached: true},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: %+v, want %+v", i, got[i], want[i])
		}
	}
	if parseWorktreeList("") != nil && len(parseWorktreeList("")) != 0 {
		t.Error("nothing should be no worktrees")
	}
}

// The worktrees of the repository the diff shows, the one it shows marked; a removed
// one is not offered.
func TestTheDiffsRepositoryListsItsWorktrees(t *testing.T) {
	app, parent, inner, _ := diffFolderTestApp(t, session.FollowedWindow{ID: "w", Index: 1, Name: "w", Agent: session.AgentTerminal})
	dashboardGit(t, inner, "add", ".")
	dashboardGit(t, inner, "commit", "-m", "first")
	feat := filepath.Join(parent, "inner-worktrees", "feat")
	gone := filepath.Join(parent, "inner-worktrees", "gone")
	dashboardGit(t, inner, "worktree", "add", "-b", "feat", feat)
	dashboardGit(t, inner, "worktree", "add", "-b", "gone", gone)
	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}
	inst, _ := app.storage.GetInstance("s")
	inst.FollowedWindows[0].WorkDir = inner
	if err := app.storage.UpdateInstance(inst); err != nil {
		t.Fatal(err)
	}

	list, err := app.GetDiffWorktrees("s", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("list = %+v", list)
	}
	if list[0].Path != inner || list[0].Branch != "main" || !list[0].Current {
		t.Errorf("main: %+v", list[0])
	}
	if list[1].Path != feat || list[1].Branch != "feat" || list[1].Current {
		t.Errorf("feat: %+v", list[1])
	}

	// The session's folder is no repository: no worktrees, and no error either.
	if list, err := app.GetDiffWorktrees("s", 0); err != nil || len(list) != 0 {
		t.Errorf("no repository: %+v, %v", list, err)
	}
}
