package session

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

// MaxDiffSideBytes is the longest file shown whole, before and after. A longer one
// is reported as one there is no text of.
const MaxDiffSideBytes = 5 << 20

// ErrOutsideDiffRoot refuses a path that is not a file's below the diff's root.
var ErrOutsideDiffRoot = errors.New("the path is not a file inside the diff's root")

var errNoBaseCommit = errors.New("the commit the session started at is not known")

// DiffSides is a changed file whole, as the diff's base has it and as it is on disk.
// Binary says there is no text to show: both texts are empty then.
type DiffSides struct {
	Before, After             string
	BeforeExists, AfterExists bool
	Binary                    bool
}

// UncommittedSides reads both sides of one file of the uncommitted diff. rel is as
// that diff names files, so the instance has to be rooted (BrowseRoot) where git's
// own paths start: the top of the work tree.
func (i *Instance) UncommittedSides(rel string) (*DiffSides, error) {
	return i.sidesSince("HEAD", rel, i.GetFullDiffFileList)
}

// SidesSinceStart is UncommittedSides of the diff since the session started.
func (i *Instance) SidesSinceStart(rel string) (*DiffSides, error) {
	if i.BaseCommitSHA == "" {
		return nil, errNoBaseCommit
	}
	if err := validateBaseCommitRef(i.BaseCommitSHA); err != nil {
		return nil, err
	}
	return i.sidesSince(i.BaseCommitSHA, rel, i.GetSessionDiffFileList)
}

// sidesSince reads a file as the commit base has it and as it is on disk; list is the
// diff between the two, which knows what was renamed.
func (i *Instance) sidesSince(base, rel string, list func() ([]DiffFileSummary, error)) (*DiffSides, error) {
	if !localFilePath(rel) {
		return nil, ErrOutsideDiffRoot
	}
	after, afterExists, err := i.diskSide(rel)
	if err != nil {
		return nil, err
	}
	before, beforeExists, err := i.committedSide(base, rel)
	if err != nil {
		return nil, err
	}
	if !beforeExists && afterExists {
		// Nothing under this name: a new file, or one that had another.
		if before, beforeExists, err = i.renamedSide(base, rel, list); err != nil {
			return nil, err
		}
	}
	sides := &DiffSides{BeforeExists: beforeExists, AfterExists: afterExists}
	if !isDiffText(before) || !isDiffText(after) {
		sides.Binary = true
		return sides, nil
	}
	sides.Before, sides.After = string(before), string(after)
	return sides, nil
}

// localFilePath is the check by the look of it: relative, and with no ".." even where
// it would lead back inside.
func localFilePath(rel string) bool {
	local := filepath.FromSlash(rel)
	return rel != "" && !strings.HasPrefix(rel, "/") && filepath.IsLocal(local) && filepath.Clean(local) != "." &&
		!slices.Contains(strings.Split(filepath.ToSlash(local), "/"), "..")
}

// isDiffText reports whether a side can be shown as text. Not UTF-8 is not: it would
// reach the client with other characters in place of its own.
func isDiffText(content []byte) bool {
	return len(content) <= MaxDiffSideBytes && bytes.IndexByte(content, 0) < 0 && utf8.Valid(content)
}

// diskSide reads the file as it is now. A link inside the root is read as git reads
// it, which is the path it holds; one leading out is refused like any other way out.
func (i *Instance) diskSide(rel string) (content []byte, exists bool, err error) {
	abs, _, err := i.resolveBrowsePath(rel)
	if err != nil {
		if i.absentInsideTree(rel) {
			return nil, false, nil
		}
		return nil, false, ErrOutsideDiffRoot
	}
	named := filepath.Join(i.gitDir(), filepath.FromSlash(rel))
	if info, err := os.Lstat(named); err == nil && info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(named)
		return []byte(filepath.ToSlash(target)), true, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, false, err
	}
	// Opening a fifo would wait for a writer; a directory has no content.
	if !info.Mode().IsRegular() {
		return nil, false, ErrOutsideDiffRoot
	}
	file, err := os.Open(abs)
	if err != nil {
		return nil, false, err
	}
	defer file.Close()
	content, err = io.ReadAll(io.LimitReader(file, MaxDiffSideBytes+1))
	return content, true, err
}

// absentInsideTree is missingInsideTree for a file whose folder may have gone with
// it: the nearest folder that is left has to be inside the root.
func (i *Instance) absentInsideTree(rel string) bool {
	for path := filepath.ToSlash(filepath.Clean(filepath.FromSlash(rel))); path != "."; path = filepath.ToSlash(filepath.Dir(path)) {
		if i.missingInsideTree(path) {
			return true
		}
	}
	return false
}

// committedSide reads the file as the commit base has it, no more of it than is needed
// to know it is too long.
func (i *Instance) committedSide(base, rel string) (content []byte, exists bool, err error) {
	object := base + ":" + filepath.ToSlash(filepath.Clean(filepath.FromSlash(rel)))
	find, cancelFind := GitCommandTimed("-C", i.gitDir(), "rev-parse", "--verify", "--quiet", "--end-of-options", object)
	defer cancelFind()
	if err := find.Run(); err != nil {
		if find.ProcessState == nil || !find.ProcessState.Exited() {
			return nil, false, err
		}
		return nil, false, nil
	}
	read, cancelRead := GitCommandTimed("-C", i.gitDir(), "cat-file", "blob", object)
	defer cancelRead()
	out, err := read.StdoutPipe()
	if err != nil {
		return nil, false, err
	}
	if err := read.Start(); err != nil {
		return nil, false, err
	}
	content, readErr := io.ReadAll(io.LimitReader(out, MaxDiffSideBytes+1))
	if len(content) > MaxDiffSideBytes {
		// The rest is not wanted, and git would wait for somebody to take it.
		cancelRead()
		_ = read.Wait()
		return content, true, nil
	}
	if err := errors.Join(readErr, read.Wait()); err != nil {
		// There, but no file: a submodule.
		return nil, false, nil
	}
	return content, true, nil
}

// renamedSide reads the file rel was before it was renamed, if it was.
func (i *Instance) renamedSide(base, rel string, list func() ([]DiffFileSummary, error)) (content []byte, exists bool, err error) {
	files, err := list()
	if err != nil {
		return nil, false, err
	}
	for _, file := range files {
		if file.Path == rel && file.Status == "renamed" && file.OldPath != "" {
			return i.committedSide(base, file.OldPath)
		}
	}
	return nil, false, nil
}
