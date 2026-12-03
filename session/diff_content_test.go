package session

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

// The two sides of every kind of change, against HEAD as the uncommitted diff is.
func TestTheSidesOfAChange(t *testing.T) {
	repo := newDiffRepo(t)
	long := strings.Repeat("a line that stays\n", 30)
	writeFile(t, repo, "edited.txt", "old\n")
	writeFile(t, repo, "gone.txt", "was here\n")
	writeFile(t, repo, "before name.txt", long)
	writeFile(t, repo, "bin", "a\x00b")
	writeFile(t, repo, "empty", "")
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-m", "initial")
	writeFile(t, repo, "edited.txt", "new\n")
	writeFile(t, repo, "added.txt", "added\n")
	writeFile(t, repo, "latin1.txt", "\xe1rv\xedz")
	writeFile(t, repo, "big.txt", strings.Repeat("x", MaxDiffSideBytes+1))
	if err := os.Remove(filepath.Join(repo, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(repo, "before name.txt"), filepath.Join(repo, "after.txt")); err != nil {
		t.Fatal(err)
	}
	inst := &Instance{Path: repo}
	for path, want := range map[string]DiffSides{
		"edited.txt":    {Before: "old\n", After: "new\n", BeforeExists: true, AfterExists: true},
		"gone.txt":      {Before: "was here\n", BeforeExists: true},
		"added.txt":     {After: "added\n", AfterExists: true},
		"after.txt":     {Before: long, After: long, BeforeExists: true, AfterExists: true},
		"bin":           {BeforeExists: true, AfterExists: true, Binary: true},
		"empty":         {BeforeExists: true, AfterExists: true},
		"latin1.txt":    {AfterExists: true, Binary: true},
		"big.txt":       {AfterExists: true, Binary: true},
		"never/was.txt": {},
	} {
		got, err := inst.UncommittedSides(path)
		if err != nil || *got != want {
			t.Errorf("%s: %+v, %v", path, got, err)
		}
	}
}

// The window's list misses these two; the plugin is promised them.
func TestUncommittedChangesHaveTheDeletedAndTheRenamed(t *testing.T) {
	repo := newDiffRepo(t)
	writeFile(t, repo, "gone.txt", "was here\n")
	writeFile(t, repo, "old.txt", strings.Repeat("a line that stays\n", 30))
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-m", "initial")
	writeFile(t, repo, "added.txt", "added\n")
	if err := os.Remove(filepath.Join(repo, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(repo, "old.txt"), filepath.Join(repo, "new.txt")); err != nil {
		t.Fatal(err)
	}
	files, err := (&Instance{Path: repo}).UncommittedChanges()
	got := map[string]string{}
	for _, f := range files {
		got[f.Path] = f.Status + " " + f.OldPath
	}
	want := map[string]string{"added.txt": "added ", "gone.txt": "deleted ", "new.txt": "renamed old.txt"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%v, %v", got, err)
	}
	if status := runGit(t, repo, "diff", "--cached", "--name-only"); status != "" {
		t.Fatalf("the user's index was touched: %q", status)
	}
}

// Nothing outside the root is read, however the path says it.
func TestTheSidesOfAChangeStayInTheRoot(t *testing.T) {
	outside := t.TempDir()
	writeFile(t, outside, "secret", "secret")
	repo := newDiffRepo(t)
	writeFile(t, repo, "a.txt", "a")
	if err := os.Mkdir(filepath.Join(repo, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-m", "initial")
	paths := []string{"", ".", "../x", "sub/../../x", "sub/../a.txt", filepath.Join(outside, "secret"), "/etc/passwd", "sub"}
	if runtime.GOOS != "windows" {
		for link, target := range map[string]string{"file": filepath.Join(outside, "secret"), "dir": outside} {
			if err := os.Symlink(target, filepath.Join(repo, link)); err != nil {
				t.Fatal(err)
			}
		}
		paths = append(paths, "file", "dir/secret", "dir/missing")
	}
	for _, path := range paths {
		if got, err := (&Instance{Path: repo}).UncommittedSides(path); !errors.Is(err, ErrOutsideDiffRoot) {
			t.Errorf("%q: %+v, %v", path, got, err)
		}
	}
}

// Git stores a link as the path it holds; the disk's side has to be the same thing.
func TestALinkInsideTheRootIsItsTarget(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need a privilege on Windows")
	}
	repo := newDiffRepo(t)
	writeFile(t, repo, "a.txt", "a")
	writeFile(t, repo, "b.txt", "b")
	if err := os.Symlink("a.txt", filepath.Join(repo, "link")); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-m", "initial")
	if err := os.Remove(filepath.Join(repo, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("b.txt", filepath.Join(repo, "link")); err != nil {
		t.Fatal(err)
	}
	got, err := (&Instance{Path: repo}).UncommittedSides("link")
	if err != nil || got.Before != "a.txt" || got.After != "b.txt" {
		t.Fatalf("%+v, %v", got, err)
	}
}

// Before the first commit nothing has a before.
func TestARepositoryWithoutCommitsHasNoBefore(t *testing.T) {
	repo := newDiffRepo(t)
	writeFile(t, repo, "a.txt", "a")
	got, err := (&Instance{Path: repo}).UncommittedSides("a.txt")
	if err != nil || got.BeforeExists || got.After != "a" {
		t.Fatalf("%+v, %v", got, err)
	}
}
