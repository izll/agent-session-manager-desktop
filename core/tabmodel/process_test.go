package tabmodel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOnlyRecordsOfLiveProcessesCount(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("10.json", `{"pid":10,"sessionId":"aaa","procStart":"5"}`)
	write("11.json", `{"pid":11,"sessionId":"aaa","procStart":"6"}`)
	write("12.json", `{"pid":12,"sessionId":"bbb","procStart":"7"}`)
	// Its process is gone, or its number went to another one since.
	write("13.json", `{"pid":13,"sessionId":"aaa","procStart":"8"}`)
	write("bad.json", `{"pid":0,"sessionId":"aaa"}`)
	write("broken.json", `{`)
	write("14.key", `not a record`)
	alive := func(pid int, start string) bool { return pid != 13 }
	got := LiveClaudeProcesses(dir, alive)
	if len(got) != 3 {
		t.Fatalf("got %+v", got)
	}
}

func TestAProcessIsKnownByWhenItStarted(t *testing.T) {
	self := os.Getpid()
	stat, err := os.ReadFile("/proc/self/stat")
	if err != nil {
		t.Skip("no /proc here")
	}
	fields := strings.Fields(string(stat[strings.LastIndexByte(string(stat), ')')+1:]))
	if !ProcessStillOriginal(self, fields[19]) {
		t.Fatal("this process was not recognised")
	}
	if ProcessStillOriginal(self, "1") {
		t.Fatal("another start time passed")
	}
}

// After /resume the process is on another conversation than the one stored: the
// process tree, read from ps, leads from the pane to it.
func TestParentsAreReadFromPs(t *testing.T) {
	parent := ParseParents(" 10 100\n 11 50\n garbage\n 50 200\n")
	if len(parent) != 3 || parent[10] != 100 || parent[11] != 50 || parent[50] != 200 {
		t.Fatalf("got %v", parent)
	}
}
