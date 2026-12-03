package main

import (
	"strings"
	"testing"
)

// The attach PTY must carry a UTF-8 locale.
//
// tmux decides whether to run in UTF-8 mode from LC_ALL/LC_CTYPE/LANG. A GUI
// launch inherits none of them — measured on macOS, the running app had no
// locale variable at all and `launchctl getenv LANG` was empty — so tmux falls
// back to a non-UTF-8 mode and mangles multi-byte characters on their way to
// the client.
//
// What makes this worth pinning with a test is how convincingly it imitates
// other faults. The pane's own contents stay correct (capture-pane showed
// "Zoltán" intact), so accented letters, box drawing and emoji come out as
// replacement blocks regardless of renderer or font. It was chased through the
// canvas renderer, Unicode width tables, glyph caches and font stacks before
// the environment turned out to be the cause.
//
// The environment itself is built by core/attach.Env, whose test checks the
// variables; this checks the desktop's attach still runs with it.
func TestAttachSetsUTF8Locale(t *testing.T) {
	src := readTextFile(t, "terminal_ws.go")

	at := strings.Index(src, "attach.Args(windowTarget)")
	if at < 0 {
		t.Fatal("attach command not found; if it moved, update this test")
	}
	// The environment is assembled just after the command is built.
	window := src[at:]
	if end := strings.Index(window, "StartTerminal"); end > 0 {
		window = window[:end]
	}
	if !strings.Contains(window, "cmd.Env = attach.Env(os.Environ())") {
		t.Error("the attach no longer runs with attach.Env — tmux will not run in " +
			"UTF-8 mode when the app is launched from a menu, and every multi-byte " +
			"character reaches the terminal mangled")
	}
}
