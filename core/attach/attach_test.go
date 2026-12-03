package attach

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

// fakeTmux answers multiplexer commands from a script and records them.
type fakeTmux struct {
	calls  [][]string
	ctxs   []context.Context
	answer func(args []string) ([]byte, error)
}

func (f *fakeTmux) run(ctx context.Context, args ...string) ([]byte, error) {
	f.calls = append(f.calls, args)
	f.ctxs = append(f.ctxs, ctx)
	if f.answer == nil {
		return nil, nil
	}
	return f.answer(args)
}

func (f *fakeTmux) commands() []string {
	var out []string
	for _, call := range f.calls {
		out = append(out, strings.Join(call, " "))
	}
	return out
}

var at = time.UnixMilli(1700000000123)

type handlerKey struct{}

// The infix is what tells whose a mirror is. The desktop's cleanup kills every
// _gui_ mirror of its sessions, so the IDE's carry another one.
func TestMirrorNamesCarryTheInfix(t *testing.T) {
	if got := MirrorName("asm_claude_work_1", 3, DesktopInfix, at); got != "asm_claude_work_1_gui_3_1700000000123" {
		t.Errorf("desktop mirror: %q", got)
	}
	ide := PlanAttach("asm_claude_work_1", 3, IDEInfix, at)
	if ide.Mirror != "asm_claude_work_1_ide_3_1700000000123" || ide.Base != "asm_claude_work_1" || ide.Window != 3 {
		t.Errorf("ide plan: %+v", ide)
	}
	if base, ok := MirrorBase(ide.Mirror, IDEInfix); !ok || base != "asm_claude_work_1" {
		t.Errorf("ide mirror base: %q, %v", base, ok)
	}
	if _, ok := MirrorBase(ide.Mirror, DesktopInfix); ok {
		t.Error("an IDE mirror reads as a desktop one, so the desktop would reap it")
	}
	for _, name := range []string{"asm_claude_work_1", "_gui_0_1", "anything"} {
		if _, ok := MirrorBase(name, DesktopInfix); ok {
			t.Errorf("%q is not a mirror", name)
		}
	}
	if _, ok := MirrorBase(ide.Mirror, ""); ok {
		t.Error("an empty infix matched; a caller without one would reap everything")
	}
}

func TestMirrorsPicksOnlyTheInfix(t *testing.T) {
	listing := "base_1\nbase_1_gui_0_5\r\nbase_1_ide_0_6\nother_2_gui_1_7\n"
	got := Mirrors(listing, DesktopInfix)
	want := []Mirror{{"base_1_gui_0_5", "base_1"}, {"other_2_gui_1_7", "other_2"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("desktop mirrors: %+v", got)
	}
	if got := Mirrors(listing, IDEInfix); !reflect.DeepEqual(got, []Mirror{{"base_1_ide_0_6", "base_1"}}) {
		t.Errorf("ide mirrors: %+v", got)
	}
}

func TestReapMirrorsKillsOnlyItsOwnThatReapAllows(t *testing.T) {
	tmux := &fakeTmux{answer: func(args []string) ([]byte, error) {
		if args[0] == "list-sessions" {
			return []byte("base_1\nbase_1_gui_0_5\nbase_1_ide_0_6\nbase_2_ide_0_7\n"), nil
		}
		return nil, nil
	}}
	ReapMirrors(context.Background(), tmux.run, IDEInfix, func(base string) bool { return base == "base_1" })
	want := []string{"list-sessions -F #{session_name}", "kill-session -t base_1_ide_0_6"}
	if got := tmux.commands(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
}

// The commands an attach that goes as planned runs, in order.
func TestThePlannedSetup(t *testing.T) {
	plan := PlanAttach("base", 2, IDEInfix, at)
	m := plan.Mirror
	want := [][]string{
		{"new-session", "-d", "-s", m, "-x", "221", "-y", "44"},
		{"set-option", "-t", m, "mouse", "on"},
		{"link-window", "-k", "-s", "base:2", "-t", m + ":2"},
		{"set-option", "-t", m, "window-size", "manual"},
		{"set-window-option", "-t", m, "aggressive-resize", "off"},
		{"set-option", "-t", m, "status", "off"},
		{"set-option", "-g", "focus-events", "on"},
		{"select-window", "-t", m + ":2"},
	}
	if got := plan.Setup(); !reflect.DeepEqual(got, want) {
		t.Errorf("setup:\n got %q\nwant %q", got, want)
	}
	if got := Args(WindowTarget("$7", 2)); !reflect.DeepEqual(got, []string{"attach-session", "-t", "$7:2"}) {
		t.Errorf("attach: %q", got)
	}
}

// A menu launch inherits TERM=dumb and no locale: tmux then refuses to attach,
// or runs without UTF-8 and mangles every multi-byte character.
func TestTheAttachEnvironment(t *testing.T) {
	environ := []string{"HOME=/h", "TERM=dumb"}
	env := Env(environ)
	want := []string{"HOME=/h", "TERM=dumb", "TERM=xterm-256color", "LANG=en_US.UTF-8", "LC_ALL=en_US.UTF-8"}
	if !reflect.DeepEqual(env, want) {
		t.Errorf("got %q", env)
	}
	if len(environ) != 2 {
		t.Error("the caller's environment was changed")
	}
}

// tmux replaces the placeholder with -k; psmux keeps it and puts the window at
// the next free index. Either way the mirror ends up holding only the window,
// and the attach is aimed where it landed.
func TestBuildMirrorKeepsOnlyTheLinkedWindow(t *testing.T) {
	plan := PlanAttach("base", 0, IDEInfix, at)
	tmux := &fakeTmux{answer: func(args []string) ([]byte, error) {
		switch {
		case args[0] == "display-message":
			return []byte("@42\n"), nil
		case args[0] == "list-windows" && strings.Contains(args[len(args)-1], "window_id"):
			return []byte("0 @9\n1 @42\n"), nil
		case args[0] == "list-windows":
			return []byte("0\n1\n"), nil
		}
		return nil, nil
	}}
	ctx := context.WithValue(context.Background(), handlerKey{}, "handler")
	target, window := plan.BuildMirror(ctx, tmux.run)
	if target != plan.Mirror || window != 1 {
		t.Errorf("attach to %s:%d, want %s:1", target, window, plan.Mirror)
	}
	if got := tmux.commands(); got[len(got)-1] != "kill-window -t "+plan.Mirror+":0" {
		t.Errorf("the placeholder was not removed: %q", got)
	}
	for i, used := range tmux.ctxs {
		if used != ctx {
			t.Errorf("command %q ran outside the caller's context", tmux.calls[i])
		}
	}
}

func TestBuildMirrorLeavesAMirrorItCannotReadAlone(t *testing.T) {
	plan := PlanAttach("base", 4, DesktopInfix, at)
	tmux := &fakeTmux{answer: func(args []string) ([]byte, error) {
		if args[0] == "display-message" {
			return nil, errors.New("no window id")
		}
		return nil, nil
	}}
	if target, window := plan.BuildMirror(context.Background(), tmux.run); target != plan.Mirror || window != 4 {
		t.Errorf("got %s:%d", target, window)
	}
	for _, command := range tmux.commands() {
		if strings.HasPrefix(command, "kill-window") {
			t.Errorf("guessed and killed a window: %q", command)
		}
	}
}

func TestBuildMirrorFallsBack(t *testing.T) {
	plan := PlanAttach("base", 1, DesktopInfix, at)

	// No mirror at all: straight to the session.
	tmux := &fakeTmux{answer: func(args []string) ([]byte, error) { return nil, errors.New("refused") }}
	if target, window := plan.BuildMirror(context.Background(), tmux.run); target != "base" || window != 1 {
		t.Errorf("without a mirror: %s:%d", target, window)
	}
	if len(tmux.calls) != 1 {
		t.Errorf("went on after the mirror failed: %q", tmux.commands())
	}

	// A mirror the window cannot be linked into: grouped with the session.
	tmux = &fakeTmux{answer: func(args []string) ([]byte, error) {
		if args[0] == "link-window" {
			return nil, errors.New("refused")
		}
		return nil, nil
	}}
	if target, window := plan.BuildMirror(context.Background(), tmux.run); target != plan.Mirror || window != 1 {
		t.Errorf("grouped: %s:%d", target, window)
	}
	got := tmux.commands()[3:]
	want := []string{
		"kill-session -t " + plan.Mirror,
		"new-session -d -s " + plan.Mirror + " -t base",
		"set-option -t " + plan.Mirror + " mouse on",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("grouped fallback: %q", got)
	}
}

// A tab whose window is gone is not running, even while its session is: the
// attach would print the multiplexer's "can't find window N" into the pane.
func TestAliveAsksAboutTheWindow(t *testing.T) {
	tmux := &fakeTmux{answer: func(args []string) ([]byte, error) {
		if args[2] == "base:8" {
			return nil, errors.New("can't find window 8")
		}
		return nil, nil
	}}
	if err := Alive(context.Background(), tmux.run, "base", 8); err == nil {
		t.Error("a missing window passed")
	}
	if got := tmux.commands(); !reflect.DeepEqual(got, []string{"has-session -t base", "has-session -t base:8"}) {
		t.Errorf("got %q", got)
	}
	if err := Alive(context.Background(), tmux.run, "base", 0); err != nil {
		t.Errorf("a live window failed: %v", err)
	}
}

// The IDE's mirrors: one whose session is gone goes at once, attached or not; one
// nobody watches goes after the grace; everything else stays.
func TestReapIDEMirrors(t *testing.T) {
	now := time.Unix(1700000000, 0)
	fresh := now.Add(-time.Second).Unix()
	old := now.Add(-IDEMirrorGrace - time.Second).Unix()
	line := func(name, attached string, created int64) string {
		return name + "\t" + attached + "\t" + strconv.FormatInt(created, 10) + "\n"
	}
	listing := line("base_1", "1", old) +
		line("base_1_ide_0_1", "0", old) + // nobody attached, past the grace
		line("base_1_ide_1_2", "0", fresh) + // nobody attached yet, just made
		line("base_1_ide_2_3", "1", old) + // watched
		line("base_1_gui_0_4", "0", old) + // the desktop's
		line("gone_2_ide_0_5", "1", fresh) // its session is gone
	tmux := &fakeTmux{answer: func(args []string) ([]byte, error) {
		if args[0] == "list-sessions" {
			return []byte(listing), nil
		}
		return nil, nil
	}}
	ReapIDEMirrors(context.Background(), tmux.run, now)
	want := []string{
		"list-sessions -F #{session_name}\t#{session_attached}\t#{session_created}",
		"kill-session -t base_1_ide_0_1",
		"kill-session -t gone_2_ide_0_5",
	}
	if got := tmux.commands(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
}

func TestReapIDEMirrorsWithoutAServerDoesNothing(t *testing.T) {
	tmux := &fakeTmux{answer: func([]string) ([]byte, error) { return nil, errors.New("no server running") }}
	ReapIDEMirrors(context.Background(), tmux.run, time.Now())
	if len(tmux.calls) != 1 {
		t.Errorf("got %q", tmux.commands())
	}
}
