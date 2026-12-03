package main

import (
	"context"
	"sort"
	"strings"
	"testing"

	"github.com/izll/agent-session-manager-desktop/core/projectgate"
	"github.com/izll/agent-session-manager-desktop/session"
)

// The desktop reaps its own mirrors, at start and at quit, and nobody else's.
// The IDE daemon attaches to the same sessions through mirrors of its own;
// killing them would drop the IDE's terminals whenever the desktop starts or
// quits, so they carry another infix and the cleanup must leave them alone.
func TestDesktopCleanupLeavesOtherFrontEndsMirrorsAlone(t *testing.T) {
	storage := guardedTestStorage(t)
	inst := &session.Instance{ID: "asm_claude_work_1", Name: "work", Path: t.TempDir(), Status: session.StatusStopped}
	if err := storage.AddInstance(inst); err != nil {
		t.Fatal(err)
	}
	app := &App{storage: storage, projectGate: projectgate.Gate{Locked: true}}

	listing := strings.Join([]string{
		"asm_claude_work_1",
		"asm_claude_work_1_gui_0_1700000000000",
		"asm_claude_work_1_ide_0_1700000000001",
		"asm_claude_other_2_gui_0_1700000000002",
	}, "\n") + "\n"
	oldList, oldKill := cleanupTmuxList, cleanupTmuxKill
	t.Cleanup(func() { cleanupTmuxList, cleanupTmuxKill = oldList, oldKill })
	cleanupTmuxList = func(context.Context) ([]byte, error) { return []byte(listing), nil }

	for name, cleanup := range map[string]func(context.Context){
		"orphans": app.cleanupOrphanedGUISessions,
		"quit":    app.cleanupAllGUISessions,
	} {
		var killed []string
		cleanupTmuxKill = func(_ context.Context, target string) error {
			killed = append(killed, target)
			return nil
		}
		cleanup(context.Background())
		sort.Strings(killed)
		if strings.Join(killed, ",") != "asm_claude_work_1_gui_0_1700000000000" {
			t.Errorf("%s killed %v; want only this project's own desktop mirror", name, killed)
		}
	}
}
