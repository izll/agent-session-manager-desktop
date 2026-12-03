package main

import (
	"errors"
	"net/http"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/izll/agent-session-manager-desktop/core/ideapi"
	"github.com/izll/agent-session-manager-desktop/session"
)

// diffFixture is a session in a repository with a second checkout, with a repository
// linked to its tab, and one the app has nothing to do with.
type diffFixture struct {
	b                           *recordingIDE
	repo, tree, linked, foreign string
}

func newDiffFixture(t *testing.T) diffFixture {
	t.Helper()
	app := ideTestApp(t)
	f := diffFixture{b: newRecordingIDE(app), repo: gitBranchListRepo(t), linked: gitBranchListRepo(t), foreign: gitBranchListRepo(t)}
	f.tree = filepath.Join(t.TempDir(), "tree")
	start := strings.TrimSpace(dashboardGit(t, f.repo, "rev-parse", "HEAD"))
	dashboardGit(t, f.repo, "worktree", "add", "-b", "side", f.tree)
	addIDESession(t, app, &session.Instance{ID: "s1", Name: "api", Path: f.repo, Agent: session.AgentClaude, BaseCommitSHA: start,
		LinkedDirs: []string{f.linked, t.TempDir(), filepath.Join(f.linked, "gone")}})
	// Since the start: one change committed and a file renamed, another not committed.
	dashboardWriteFile(t, f.repo, "tracked.txt", "committed\n")
	dashboardWriteFile(t, f.repo, "long.txt", "1\n2\n3\n4\n5\n6\n")
	dashboardGit(t, f.repo, "add", ".")
	dashboardGit(t, f.repo, "commit", "-m", "work")
	dashboardWriteFile(t, f.repo, "fresh.txt", "fresh\n")
	dashboardWriteFile(t, f.tree, "side.txt", "side\n")
	dashboardWriteFile(t, f.linked, "tracked.txt", "linked\n")
	dashboardWriteFile(t, f.foreign, "tracked.txt", "secret\n")
	return f
}

func sameFolder(a, b string) bool {
	return session.CanonicalProjectPath(a) == session.CanonicalProjectPath(b)
}

func pathsOf(c ideapi.Changes) []string {
	var out []string
	for _, f := range c.Files {
		out = append(out, f.Path)
	}
	return out
}

func TestTheDiffFoldersAreTheWorkTreesTheWindowOffers(t *testing.T) {
	f := newDiffFixture(t)
	got, err := f.b.DiffFolders(ideP, "s1", 0)
	if err != nil || len(got) != 3 {
		t.Fatalf("%+v, %v", got, err)
	}
	for i, want := range []ideapi.DiffFolder{{Path: f.repo, Kind: "tab", Branch: "main", Shown: true}, {Path: f.linked, Kind: "linked"},
		{Path: f.tree, Kind: "worktree", Branch: "side"}} {
		if !sameFolder(got[i].Path, want.Path) {
			t.Errorf("%d: %+v, want %s", i, got[i], want.Path)
		}
		want.Path = got[i].Path
		if got[i] != want {
			t.Errorf("%d: %+v, want %+v", i, got[i], want)
		}
	}
	// Turned to the other checkout: that is shown, and is the chosen one.
	if err := f.b.app.SetSessionDiffDir("s1", f.tree, ""); err != nil {
		t.Fatal(err)
	}
	got, err = f.b.DiffFolders(ideP, "s1", 0)
	if err != nil || len(got) != 3 || got[0].Shown || got[1].Kind != "chosen" || !got[1].Shown || got[1].Branch != "side" {
		t.Fatalf("%+v, %v", got, err)
	}
}

// Each listed folder has its own changes; any other is refused, however it is named.
func TestTheChangesAreOfAListedFolderOnly(t *testing.T) {
	f := newDiffFixture(t)
	in := func(folder string) ideapi.DiffView {
		return ideapi.DiffView{Scope: ideapi.ScopeUncommitted, Folder: folder}
	}
	for folder, want := range map[string]string{f.repo: "fresh.txt", f.tree: "side.txt", f.linked: "tracked.txt"} {
		got, err := f.b.ChangesIn(ideP, "s1", 0, in(folder))
		if err != nil || !sameFolder(got.Root, folder) || !reflect.DeepEqual(pathsOf(got), []string{want}) {
			t.Errorf("%s: %+v, %v", folder, got, err)
		}
		for _, path := range []string{"../x", "/etc/passwd", "a/../../x", ".", ""} {
			if _, err := f.b.ChangeContentIn(ideP, "s1", 0, in(folder), path); !refusedWith(err, http.StatusBadRequest) {
				t.Errorf("%s of %s: %v", path, folder, err)
			}
		}
	}
	content, err := f.b.ChangeContentIn(ideP, "s1", 0, in(f.linked), "tracked.txt")
	if err != nil || content.Before != "initial\n" || content.After != "linked\n" {
		t.Fatalf("%+v, %v", content, err)
	}
	for _, folder := range []string{f.foreign, filepath.Dir(f.repo), "/", ".", filepath.Join(f.repo, "..", filepath.Base(f.foreign)), filepath.Join(f.repo, ".git")} {
		if _, err := f.b.ChangesIn(ideP, "s1", 0, in(folder)); !errors.Is(err, errIDENotADiffFolder) {
			t.Errorf("changes of %s: %v", folder, err)
		}
		if _, err := f.b.ChangeContentIn(ideP, "s1", 0, in(folder), "tracked.txt"); !errors.Is(err, errIDENotADiffFolder) {
			t.Errorf("content of %s: %v", folder, err)
		}
	}
}

// Since the start: what was committed in the meantime too, and each file as it was then.
func TestTheChangesSinceTheSessionStarted(t *testing.T) {
	f := newDiffFixture(t)
	since := func(folder string) ideapi.DiffView {
		return ideapi.DiffView{Scope: ideapi.ScopeSession, Folder: folder}
	}
	got, err := f.b.ChangesIn(ideP, "s1", 0, since(""))
	if err != nil || !reflect.DeepEqual(pathsOf(got), []string{"fresh.txt", "long.txt", "tracked.txt"}) {
		t.Fatalf("%+v, %v", got, err)
	}
	content, err := f.b.ChangeContentIn(ideP, "s1", 0, since(""), "tracked.txt")
	if err != nil || content != (ideapi.ChangeContent{Before: "initial\n", After: "committed\n", BeforeExists: true, AfterExists: true}) {
		t.Fatalf("%+v, %v", content, err)
	}
	if content, err = f.b.ChangeContentIn(ideP, "s1", 0, since(""), "long.txt"); err != nil || content.BeforeExists || !content.AfterExists {
		t.Fatalf("%+v, %v", content, err)
	}
	// Renamed and committed since: the side before is under the old name.
	dashboardGit(t, f.repo, "checkout", "--", ".")
	dashboardGit(t, f.repo, "mv", "tracked.txt", "moved.txt")
	dashboardWriteFile(t, f.repo, "moved.txt", "initial\n")
	dashboardGit(t, f.repo, "add", ".")
	dashboardGit(t, f.repo, "commit", "-m", "renamed")
	if content, err = f.b.ChangeContentIn(ideP, "s1", 0, since(""), "moved.txt"); err != nil || content.Before != "initial\n" {
		t.Fatalf("%+v, %v", content, err)
	}
	// Another checkout has the start too; another repository does not.
	if got, err = f.b.ChangesIn(ideP, "s1", 0, since(f.tree)); err != nil || !reflect.DeepEqual(pathsOf(got), []string{"side.txt"}) {
		t.Fatalf("%+v, %v", got, err)
	}
	// The repositories start with the same commit; one more tells them apart.
	inst, _ := f.b.app.storage.GetInstance("s1")
	inst.BaseCommitSHA = strings.TrimSpace(dashboardGit(t, f.repo, "rev-parse", "HEAD"))
	if err := f.b.app.storage.UpdateInstance(inst); err != nil {
		t.Fatal(err)
	}
	if _, err := f.b.ChangesIn(ideP, "s1", 0, since(f.linked)); !errors.Is(err, errIDEStartElsewhere) {
		t.Errorf("of another repository: %v", err)
	}
	inst.BaseCommitSHA = ""
	if err := f.b.app.storage.UpdateInstance(inst); err != nil {
		t.Fatal(err)
	}
	if _, err := f.b.ChangesIn(ideP, "s1", 0, since("")); !errors.Is(err, errIDENoStart) {
		t.Errorf("of a start not known: %v", err)
	}
}
