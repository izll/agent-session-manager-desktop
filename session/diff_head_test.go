package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// deletedAndMoved is a repository where one file was deleted, one deleted with git rm,
// one moved with an edit and one moved with git mv: what "git add -N ." takes out of an
// index, or never had in it.
func deletedAndMoved(t *testing.T) (*Instance, string) {
	t.Helper()
	repo := newDiffRepo(t)
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	long := strings.Repeat("a line\n", 20)
	write("gone.txt", "gone\n")
	write("removed.txt", "removed\n")
	write("old.txt", long)
	write("from.txt", "from\n"+strings.Repeat("another\n", 20))
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-qm", "files")
	if err := os.Remove(filepath.Join(repo, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "rm", "-q", "removed.txt")
	if err := os.Remove(filepath.Join(repo, "old.txt")); err != nil {
		t.Fatal(err)
	}
	write("new.txt", long+"one more\n")
	runGit(t, repo, "mv", "from.txt", "to.txt")
	return &Instance{Path: repo}, repo
}

func exists(repo, name string) bool {
	_, err := os.Stat(filepath.Join(repo, name))
	return err == nil
}

// The window's uncommitted view has what is gone, and what moved as moved — in its list,
// in the whole diff and in a file's own.
func TestTheUncommittedDiffHasTheDeletedAndTheMoved(t *testing.T) {
	inst, _ := deletedAndMoved(t)
	files, err := inst.GetFullDiffFileList()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, f := range files {
		got[f.Path] = f.Status + " " + f.OldPath
	}
	for path, want := range map[string]string{"gone.txt": "deleted", "removed.txt": "deleted", "new.txt": "renamed old.txt", "to.txt": "renamed from.txt"} {
		if !strings.HasPrefix(got[path], want) {
			t.Errorf("%s: %q, want %q", path, got[path], want)
		}
	}
	if len(files) != 4 {
		t.Errorf("files: %v", got)
	}
	if all := inst.GetFullDiff(); all.Error != nil || !strings.Contains(all.Content, "deleted file mode") {
		t.Errorf("the whole diff has no deleted file: %v", all.Error)
	}
	if f, err := inst.GetFullDiffForFile("gone.txt", false); err != nil || f == nil || f.Status != "deleted" {
		t.Errorf("gone.txt: %+v, %v", f, err)
	}
	if f, err := inst.GetFullDiffForFile("new.txt", false); err != nil || f == nil || f.Status != "renamed" || f.OldPath != "old.txt" || f.Added != 1 {
		t.Errorf("new.txt: %+v, %v", f, err)
	}
}

// Reverting one brings it back, however it went; a moved one goes back where it was,
// rather than its new file being deleted and nothing restored.
func TestRevertingTheDeletedAndTheMoved(t *testing.T) {
	inst, repo := deletedAndMoved(t)
	for _, path := range []string{"gone.txt", "removed.txt", "new.txt", "to.txt"} {
		if err := inst.RevertFile(path, ""); err != nil {
			t.Errorf("%s: %v", path, err)
		}
	}
	for name, want := range map[string]bool{"gone.txt": true, "removed.txt": true, "old.txt": true, "new.txt": false, "from.txt": true, "to.txt": false} {
		if exists(repo, name) != want {
			t.Errorf("%s exists: %v", name, !want)
		}
	}
	if left := strings.TrimSpace(runGit(t, repo, "status", "--porcelain")); left != "" {
		t.Errorf("left: %s", left)
	}
}

// A file taken out of the index but still there has a committed version: it is restored,
// not deleted as one git never had.
func TestRevertingAFileOnlyTheIndexForgotDoesNotDeleteIt(t *testing.T) {
	inst, repo := deletedAndMoved(t)
	if err := inst.RevertFile("gone.txt", ""); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "rm", "-q", "--cached", "gone.txt")
	if err := inst.RevertFile("gone.txt", ""); err != nil || !exists(repo, "gone.txt") {
		t.Fatalf("exists %v, %v", exists(repo, "gone.txt"), err)
	}
}

// One change of a moved file undone leaves it where it is now.
func TestRevertingAHunkOfAMovedFileDoesNotMoveItBack(t *testing.T) {
	inst, repo := deletedAndMoved(t)
	f, err := inst.GetFullDiffForFile("new.txt", false)
	if err != nil || f == nil || len(f.Hunks) != 1 {
		t.Fatalf("%+v, %v", f, err)
	}
	if err := inst.RevertHunk(f.Hunks[0].Patch); err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(filepath.Join(repo, "new.txt"))
	if err != nil || strings.Contains(string(text), "one more") || exists(repo, "old.txt") {
		t.Fatalf("%v, old there: %v", err, exists(repo, "old.txt"))
	}
}
