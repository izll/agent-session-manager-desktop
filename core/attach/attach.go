// Package attach is how a terminal attaches to one tab of a session: through a
// mirror session of its own that holds only that tab's window.
//
// Attaching to the session itself would put every client on its active window,
// so a tab switch in one viewer would move every other one. A session grouped
// with it (`new-session -t base`) shares all its windows, and tmux pushes the
// base session's active-window redraw to every grouped client, whichever window
// it shows — an agent working in one tab streamed its full redraw into every
// other tab's terminal, which made typing in the visible one stutter. So the
// mirror is an empty session with only the target window LINKED into it: the
// same window object, fully live, and nothing else that could reach the client.
//
// Mirrors are named <session><infix><window>_<unix ms>. The infix says whose
// they are: each front end reaps its own on start and quit, and must never take
// another's — the desktop's cleanup kills every <id>_gui_* mirror of a session
// it owns, so another front end uses an infix of its own.
package attach

import (
	"context"
	"fmt"
	"log"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/izll/agent-session-manager-desktop/session"
)

const (
	// DesktopInfix marks the desktop app's mirrors.
	DesktopInfix = "_gui_"
	// IDEInfix marks the mirrors of the IDE daemon, which the desktop's
	// cleanup leaves alone.
	IDEInfix = "_ide_"
)

// placeholderCols and placeholderRows size the mirror before its window
// arrives. Generous, so nothing is laid out narrow in between; the client's
// own size follows at attach.
const (
	placeholderCols = "221"
	placeholderRows = "44"
)

// Runner runs one multiplexer command and returns what it printed.
type Runner func(ctx context.Context, args ...string) ([]byte, error)

// Local runs on this computer's multiplexer, each command bounded by
// session.TmuxCommandTimeout so a wedged server cannot hold an attach forever.
func Local(ctx context.Context, args ...string) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	commandCtx, cancel := context.WithTimeout(ctx, session.TmuxCommandTimeout)
	defer cancel()
	return session.TmuxCommandContext(commandCtx, args...).Output()
}

// MirrorName names a new mirror of base's window. The time keeps two viewers
// of one tab from colliding.
func MirrorName(base string, window int, infix string, now time.Time) string {
	return fmt.Sprintf("%s%s%d_%d", base, infix, window, now.UnixMilli())
}

// MirrorBase is the session a mirror was made for, if name is a mirror with
// this infix. The first match is the right one: session IDs are
// asm_<agent>_<name>_<timestamp>, so what precedes the infix is the base.
// An empty infix names no mirror, so a misconfigured caller reaps nothing.
func MirrorBase(name, infix string) (string, bool) {
	if infix == "" {
		return "", false
	}
	idx := strings.Index(name, infix)
	if idx <= 0 {
		return "", false
	}
	return name[:idx], true
}

// Mirror is one mirror session found in a listing.
type Mirror struct {
	Name string
	Base string
}

// Mirrors picks the mirrors with infix out of a `list-sessions -F
// '#{session_name}'` listing.
func Mirrors(listing, infix string) []Mirror {
	var found []Mirror
	for _, name := range strings.Split(strings.TrimSpace(listing), "\n") {
		name = strings.TrimRight(name, "\r")
		if base, ok := MirrorBase(name, infix); ok {
			found = append(found, Mirror{Name: name, Base: base})
		}
	}
	return found
}

// ReapMirrors kills the mirrors with infix whose base session reap says to.
// A mirror whose base belongs to someone else — another project, another
// front end — must be left out by reap, or its viewer loses the terminal.
func ReapMirrors(ctx context.Context, run Runner, infix string, reap func(base string) bool) {
	out, err := run(ctx, "list-sessions", "-F", "#{session_name}")
	if err != nil || len(out) == 0 {
		return
	}
	for _, mirror := range Mirrors(string(out), infix) {
		if reap(mirror.Base) {
			_, _ = run(ctx, "kill-session", "-t", mirror.Name)
		}
	}
}

// Plan is the attach of one window of base through a mirror named Mirror.
type Plan struct {
	Base   string
	Window int
	Mirror string
}

// PlanAttach plans the attach of base's window through a new mirror marked
// with infix.
func PlanAttach(base string, window int, infix string, now time.Time) Plan {
	return Plan{Base: base, Window: window, Mirror: MirrorName(base, window, infix, now)}
}

// Setup is every command an attach that goes as planned runs, in order: the
// mirror, the link, then the options and the window selection. Removing what
// else the mirror holds is decided against the live multiplexer, so it is
// not here; BuildMirror does it.
func (p Plan) Setup() [][]string {
	setup := p.createMirror()
	setup = append(setup, p.linkWindow())
	return append(setup, Options(p.Mirror, p.Window)...)
}

// createMirror is the empty placeholder session, with its own throwaway
// window 0.
//
// The mouse is turned on in it because the mirror is what the terminal
// actually attaches to, and session options are per session: set only on the
// base session it does not reach this one. Without it the wheel does nothing
// in a pane — tmux's WheelUpPane binding is present but never fires — seen on
// a machine whose global default is `mouse off`.
func (p Plan) createMirror() [][]string {
	return [][]string{
		{"new-session", "-d", "-s", p.Mirror, "-x", placeholderCols, "-y", placeholderRows},
		{"set-option", "-t", p.Mirror, "mouse", "on"},
	}
}

// linkWindow links the target window into the mirror at the same index; -k
// replaces the placeholder if it collides. Same window object, so the agent
// keeps running, and only this window is in the mirror.
func (p Plan) linkWindow() []string {
	return []string{"link-window", "-k",
		"-s", fmt.Sprintf("%s:%d", p.Base, p.Window),
		"-t", fmt.Sprintf("%s:%d", p.Mirror, p.Window)}
}

// groupedFallback replaces a mirror the window could not be linked into with
// one grouped with the base: the tab still works, only without the isolation.
func (p Plan) groupedFallback() [][]string {
	return [][]string{
		{"kill-session", "-t", p.Mirror},
		{"new-session", "-d", "-s", p.Mirror, "-t", p.Base},
		// Same reason as in createMirror: a session created here needs the mouse too.
		{"set-option", "-t", p.Mirror, "mouse", "on"},
	}
}

// BuildMirror makes the mirror on this computer and says what to attach to:
// the mirror and the index the window landed at in it, or the base session
// itself and its window when no mirror could be made.
//
// Callers that can only attach directly — a multiplexer without working links
// (session.MirrorSupported), a tab on another machine — do not call it.
func (p Plan) BuildMirror(ctx context.Context, run Runner) (target string, window int) {
	create := p.createMirror()
	if _, err := run(ctx, create[0]...); err != nil {
		log.Printf("Failed to create mirror session %s: %v, falling back to direct attach", p.Mirror, err)
		return p.Base, p.Window
	}
	_, _ = run(ctx, create[1]...)

	if _, err := run(ctx, p.linkWindow()...); err != nil {
		log.Printf("link-window failed for %s win %d: %v, falling back to grouped", p.Base, p.Window, err)
		for _, args := range p.groupedFallback() {
			_, _ = run(ctx, args...)
		}
		return p.Mirror, p.Window
	}

	// Leave the mirror holding exactly the linked window.
	//
	// -k is meant to replace a colliding window, and tmux does — so linking
	// onto index 0 needed no cleanup there. psmux keeps both: it puts the
	// linked window at the next free index and leaves its own placeholder
	// active at 0, so attaching showed an empty shell instead of the agent.
	//
	// Rather than trust either behaviour, find where the linked window actually
	// ended up and drop everything else. If it cannot be found, nothing is
	// removed — an over-full mirror still works, while killing the wrong window
	// would take the agent with it.
	linked, ok := linkedWindowIndex(ctx, run, p.Mirror, p.Base, p.Window)
	if !ok {
		return p.Mirror, p.Window
	}
	for _, idx := range windowIndexes(ctx, run, p.Mirror) {
		if idx != linked {
			_, _ = run(ctx, "kill-window", "-t", fmt.Sprintf("%s:%d", p.Mirror, idx))
		}
	}
	return p.Mirror, linked
}

// Options are the session settings an attach to target's window needs. They
// apply to a direct attach as much as to a mirror; failures are ignored by
// every caller, because each is a preference and a multiplexer that rejects
// one still attaches.
func Options(target string, window int) [][]string {
	return [][]string{
		// Window sizing stays manual so one client's resize can't drag
		// another's. Without it psmux defaults to `window-size latest`, which
		// resizes to whichever client connected most recently — so opening a
		// second tab reshapes the first one's window underneath it. It is not a
		// complete fix on psmux, which sizes per SESSION rather than per window;
		// the frontend therefore also re-announces the active tab's size on
		// every switch.
		{"set-option", "-t", target, "window-size", "manual"},
		{"set-window-option", "-t", target, "aggressive-resize", "off"},
		// The front end draws its own status; tmux's would take a line of the pane.
		{"set-option", "-t", target, "status", "off"},
		// Let focus reach the agent. Without it Claude Code prints a notice into
		// its own UI — "tmux focus-events off · add 'set -g focus-events on' to
		// ~/.tmux.conf and reattach" — which lands in the middle of its frame and
		// reads as a rendering fault. Global because it is a server option;
		// psmux accepts it.
		{"set-option", "-g", "focus-events", "on"},
		{"select-window", "-t", WindowTarget(target, window)},
	}
}

// WindowTarget names a window of a session as the multiplexer addresses it.
//
// An attach names the window, not just the session, so the connection is
// pinned to its tab: derived from the session's ACTIVE window instead, opening
// another tab moved the target out from under the older tab's client, and its
// keystrokes went to the new tab's window.
func WindowTarget(target string, window int) string {
	return fmt.Sprintf("%s:%d", target, window)
}

// Args are the multiplexer arguments that attach a client to windowTarget.
func Args(windowTarget string) []string {
	return []string{"attach-session", "-t", windowTarget}
}

// Env is environ with what the attached client needs to draw correctly.
func Env(environ []string) []string {
	env := append([]string(nil), environ...)
	// Force a sane TERM. Launched from a desktop menu instead of a shell, a
	// process inherits TERM=dumb (or none), and tmux refuses to attach with
	// "open terminal failed: terminal does not support clear". xterm.js speaks
	// xterm-256color.
	env = append(env, "TERM=xterm-256color")
	// Force a UTF-8 locale for the same reason.
	//
	// tmux decides whether to run in UTF-8 mode from LC_ALL/LC_CTYPE/LANG. A GUI
	// launch inherits none of them — `launchctl getenv LANG` is empty on macOS,
	// and a .desktop launch is no better — so tmux falls back to a non-UTF-8
	// mode and mangles every multi-byte character on its way to the client. The
	// pane's own contents stay correct (capture-pane shows "Zoltán" intact),
	// which is what makes this look like a font or renderer fault.
	return append(env, "LANG=en_US.UTF-8", "LC_ALL=en_US.UTF-8")
}

// Alive reports whether base's window exists. The window too, not only the
// session: a tab whose window died — an agent that is not installed dies the
// instant it opens — passes on the strength of the session existing, and the
// attach then prints the multiplexer's own "can't find window N" into the pane.
func Alive(ctx context.Context, run Runner, base string, window int) error {
	if _, err := run(ctx, "has-session", "-t", base); err != nil {
		return err
	}
	_, err := run(ctx, "has-session", "-t", WindowTarget(base, window))
	return err
}

// windowIndexes lists the window indexes present in a mirror session.
func windowIndexes(ctx context.Context, run Runner, mirror string) []int {
	out, err := run(ctx, "list-windows", "-t", mirror, "-F", "#{window_index}")
	if err != nil {
		return nil
	}
	var idx []int
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if n, convErr := strconv.Atoi(strings.TrimSpace(line)); convErr == nil {
			idx = append(idx, n)
		}
	}
	return idx
}

// linkedWindowIndex reports where a window from the base session ended up in
// the mirror.
//
// Matched on window_id, which a link preserves — the same window object appears
// in both sessions — because the INDEX is not preserved: tmux honours the one
// asked for, psmux picks the next free one. Returns false when the id cannot be
// established, so the caller can leave the mirror alone rather than guess.
func linkedWindowIndex(ctx context.Context, run Runner, mirror, base string, baseIdx int) (int, bool) {
	wantOut, err := run(ctx, "display-message", "-p", "-t", WindowTarget(base, baseIdx), "#{window_id}")
	if err != nil {
		return 0, false
	}
	want := strings.TrimSpace(string(wantOut))
	if want == "" {
		return 0, false
	}

	listOut, err := run(ctx, "list-windows", "-t", mirror, "-F", "#{window_index} #{window_id}")
	if err != nil {
		return 0, false
	}
	for _, line := range strings.Split(strings.TrimSpace(string(listOut)), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || fields[1] != want {
			continue
		}
		if n, convErr := strconv.Atoi(fields[0]); convErr == nil {
			return n, true
		}
	}
	return 0, false
}

// Attachment is a local attach made ready by Prepare.
type Attachment struct {
	// Target is the session the client attaches to — by id where the
	// multiplexer gives one — and Window the tab's index in it.
	Target string
	Window int
	// Mirror is the mirror this attach made, which Release kills; empty when
	// the client attaches to the session itself.
	Mirror string
	// Args are the multiplexer arguments, without the binary; Env is the
	// environment to run them with.
	Args []string
	Env  []string
}

// Prepare makes everything ready to attach to base's window on this computer
// and says how to: the mirror, its options, and the command. The attach
// itself — the process and its pty — is the caller's, as is Release once the
// client is gone.
//
// Tabs on another machine cannot be prepared here: the mirror is built out of
// local multiplexer commands.
func Prepare(ctx context.Context, base string, window int, infix string, environ []string) (Attachment, error) {
	if err := Alive(ctx, Local, base, window); err != nil {
		return Attachment{}, fmt.Errorf("%s:%d is not running: %w", base, window, err)
	}
	target, owned := base, ""
	if session.MirrorSupported() {
		plan := PlanAttach(base, window, infix, time.Now())
		target, window = plan.BuildMirror(ctx, Local)
		if target == plan.Mirror {
			owned = plan.Mirror
		}
	}
	for _, args := range Options(target, window) {
		_, _ = Local(ctx, args...)
	}
	// By id rather than by name: on psmux two clients aimed at two different
	// sessions by name were both bound to the same one. Ids resolve exactly;
	// a failed lookup keeps the name, the behaviour there was before.
	if id := session.SessionIDForContext(ctx, target); id != "" {
		target = id
	}
	return Attachment{
		Target: target,
		Window: window,
		Mirror: owned,
		Args:   Args(WindowTarget(target, window)),
		Env:    Env(environ),
	}, nil
}

// Command is the attach as a process to start under a pty.
func (a Attachment) Command(ctx context.Context) *exec.Cmd {
	cmd := session.TmuxCommandContext(ctx, a.Args...)
	cmd.Env = a.Env
	return cmd
}

// Release kills the attach's own mirror, if it made one. The session itself
// is never touched.
func (a Attachment) Release(ctx context.Context) {
	if a.Mirror != "" {
		_, _ = Local(ctx, "kill-session", "-t", a.Mirror)
	}
}

// IDEMirrorGrace is how long an IDE mirror nobody is attached to is kept: its
// terminal may still be starting.
const IDEMirrorGrace = 30 * time.Second

// ReapIDEMirrors kills the IDE's mirrors that are no longer anybody's. One whose
// session is gone goes at once, attached or not: a stop kills the desktop's own
// mirrors and then the session, and a window still linked into an IDE mirror
// survives that, its agent running on. One nobody is attached to goes once it
// is older than IDEMirrorGrace. Sessions themselves, and the desktop's own
// mirrors, are never touched.
func ReapIDEMirrors(ctx context.Context, run Runner, now time.Time) {
	out, err := run(ctx, "list-sessions", "-F", "#{session_name}\t#{session_attached}\t#{session_created}")
	if err != nil || len(out) == 0 {
		return
	}
	type listed struct{ name, attached, created string }
	var all []listed
	exists := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if fields := strings.Split(strings.TrimRight(line, "\r"), "\t"); len(fields) == 3 {
			all = append(all, listed{fields[0], fields[1], fields[2]})
			exists[fields[0]] = true
		}
	}
	for _, s := range all {
		base, mirror := MirrorBase(s.name, IDEInfix)
		if !mirror {
			continue
		}
		if exists[base] {
			created, err := strconv.ParseInt(s.created, 10, 64)
			if s.attached != "0" || err != nil || now.Sub(time.Unix(created, 0)) < IDEMirrorGrace {
				continue
			}
		}
		_, _ = run(ctx, "kill-session", "-t", s.name)
	}
}
