package statusweep

import (
	"os"
	"strings"
	"testing"
)

// readSource reads a file of this package, with a Windows checkout's line
// endings undone.
func readSource(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("reading %s: %v", name, err)
	}
	return strings.ReplaceAll(string(data), "\r\n", "\n")
}

// functionBody is the text of the function starting at signature.
func functionBody(t *testing.T, source, signature string) string {
	t.Helper()
	at := strings.Index(source, signature)
	if at < 0 {
		t.Fatalf("%s is gone; this test needs rewriting", signature)
	}
	rest := source[at:]
	end := strings.Index(rest, "\n}\n")
	if end < 0 {
		t.Fatalf("could not find the end of %s", signature)
	}
	return rest[:end]
}

// Terminal directories were saved only when a session or tab was stopped, and
// a machine that restarts stops nothing. The poll saves them while the
// sessions run, through the targeted write that leaves the rest of the record
// alone, and only while this instance holds the project.
func TestThePollSavesTerminalDirectories(t *testing.T) {
	poll := functionBody(t, readSource(t, "sweep.go"), "func (s *Sweeper) Sweep(")
	if !strings.Contains(poll, "if mayPersist && saveTerminalDirs {") ||
		!strings.Contains(poll, "terminalDirs[inst.ID] = dirs") ||
		!strings.Contains(poll, "s.Storage.RecordTerminalDirsForProject(projectID, terminalDirs)") {
		t.Error("the poll does not save where the terminal tabs are, so a restart " +
			"brings them back where they were last stopped")
	}
}

// The pane read a tab's unreachable and missing marks from TabStatuses, which
// carries only agent tabs and only for sessions with more than one — so a
// terminal tab, or a session's single agent tab, never showed either. Every
// such tab goes into TabAvailability, taken before that filter.
func TestEveryUnavailableTabIsReported(t *testing.T) {
	source := readSource(t, "sweep.go")
	at := strings.Index(source, "for _, ts := range tabStatuses {")
	if at < 0 {
		t.Fatal("the per-tab loop is gone; this test needs rewriting")
	}
	loop := source[at:]
	loop = loop[:strings.Index(loop, "if ts.Agent != string(session.AgentTerminal) && validActivityWindows[ts.WindowIdx] {")]
	if !strings.Contains(loop, "if ts.Unreachable || ts.Missing {") ||
		!strings.Contains(loop, "sr.unavailable = append(sr.unavailable") {
		t.Error("unavailable tabs are collected after the agent filter, or not at all")
	}
	if !strings.Contains(source, "result.TabAvailability[sr.instID] = sr.unavailable") {
		t.Error("the collected tabs never reach the update")
	}
}

// The sidebar sweep is what the pollers share. One session on a slow server
// must not withhold the whole tick, and an unreachable server must not collect
// one goroutine per session per tick.
func TestTheSidebarSweepIsBoundedAndCapped(t *testing.T) {
	body := functionBody(t, readSource(t, "sweep.go"), "func (s *Sweeper) Sweep(")
	if !strings.Contains(body, "sweepBudget") {
		t.Error("the sidebar sweep has no overall deadline; one slow session " +
			"withholds the tick from every other session")
	}
	if !strings.Contains(body, "maxConcurrentSessions") {
		t.Error("the sidebar sweep has no concurrency cap")
	}
}
