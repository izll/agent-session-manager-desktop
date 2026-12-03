package main

import (
	"strings"
	"testing"

	"github.com/izll/agent-session-manager-desktop/session"
)

func TestResolveResumeIDValidatesStoredFallback(t *testing.T) {
	exists := func(_ session.AgentType, id string) bool { return id == "valid-id" }

	if got, clear := resolveResumeID(session.AgentClaude, "", "valid-id", exists); got != "valid-id" || clear {
		t.Fatalf("stored valid fallback = (%q, %v), want (valid-id, false)", got, clear)
	}
	if got, clear := resolveResumeID(session.AgentClaude, "", "missing-id", exists); got != "" || !clear {
		t.Fatalf("missing stored fallback = (%q, %v), want empty and clear", got, clear)
	}
	if got, clear := resolveResumeID(session.AgentClaude, "unsafe id;", "valid-id", exists); got != "" || !clear {
		t.Fatalf("unsafe request = (%q, %v), want empty and clear", got, clear)
	}
}

func TestForkCreationPathsRollbackExternalProcessesOnPersistenceFailure(t *testing.T) {
	text := readTextFile(t, "app.go")
	for _, marker := range []string{
		"func (a *App) ForkToNewTab",
		"func (a *App) ForkToNewSession",
	} {
		start := strings.Index(text, marker)
		if start < 0 {
			t.Fatalf("missing %s", marker)
		}
		end := strings.Index(text[start+len(marker):], "\nfunc ")
		body := text[start:]
		if end >= 0 {
			body = text[start : start+len(marker)+end]
		}
		if !strings.Contains(body, "persistOrRollbackExternalMutation(") {
			t.Fatalf("%s persists an external tmux mutation without rollback", marker)
		}
	}
}

func TestStartPathsRollbackExternalProcessesOnPersistenceFailure(t *testing.T) {
	text := readTextFile(t, "app.go")
	for _, marker := range []string{
		"func (a *App) StartSessionWithResume(",
		"func (a *App) RestartTab(",
		"func (a *App) RestartTabWithResume(",
	} {
		start := strings.Index(text, marker)
		if start < 0 {
			t.Fatalf("missing %s", marker)
		}
		end := strings.Index(text[start+len(marker):], "\nfunc ")
		body := text[start:]
		if end >= 0 {
			body = text[start : start+len(marker)+end]
		}
		if !strings.Contains(body, "persistOrRollbackExternalMutation(") {
			t.Fatalf("%s leaves a live process behind when persistence fails", marker)
		}
		if strings.Contains(marker, "RestartTab") && !strings.Contains(body, "RestopWindow(windowIdx)") {
			t.Fatalf("%s must restore a dead pane without killing its tmux session", marker)
		}
	}
}
