package main

import (
	"context"
	"log"

	"github.com/izll/agent-session-manager-desktop/core/emit"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Events and error reports to the window, the one place that knows whether there is
// one. Without a window, as with --serve, Wails has no runtime in the context, and
// its calls end the whole process.

type headlessKey struct{}

// headlessContext marks a context as having no window behind it.
func headlessContext(parent context.Context) context.Context {
	return context.WithValue(parent, headlessKey{}, true)
}

func windowless(ctx context.Context) bool {
	return ctx == nil || ctx.Value(headlessKey{}) != nil
}

// wailsEmitter sends events to the Wails window behind its context. Only
// emitterFor makes one, so it never meets a context without a window.
type wailsEmitter struct{ ctx context.Context }

func (w wailsEmitter) Emit(name string, data ...any) {
	runtime.EventsEmit(w.ctx, name, data...)
}

// emitterFor is the emitter for ctx: the window if there is one, otherwise
// nothing, so headless mode never reaches the Wails runtime.
func emitterFor(ctx context.Context) emit.Emitter {
	if windowless(ctx) {
		return emit.Discard
	}
	return wailsEmitter{ctx}
}

// emitEvent sends an event to the window, if there is one.
func emitEvent(ctx context.Context, name string, data ...interface{}) {
	emitterFor(ctx).Emit(name, data...)
}

// quitWindow closes the window and ends the app, if there is a window.
func quitWindow(ctx context.Context) {
	if windowless(ctx) {
		return
	}
	runtime.Quit(ctx)
}

// logStartupError reports a failure the user should see, to the window when there is
// one and to the log always.
func logStartupError(ctx context.Context, message string) {
	log.Print(message)
	if windowless(ctx) {
		return
	}
	runtime.LogError(ctx, message)
}
