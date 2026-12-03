package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"syscall"
)

// asmgr-desktop --serve: the phone's page and the IDE's API without the desktop
// window, for a machine nobody sits at, or a user who keeps the app closed. With
// --no-mobile only the IDE's, which is how the IDE plugin starts it.
//
// It is the same backend: the sweep, the watchers, the terminal bridge. It serves only
// if it owns the project, which an open desktop window does, so the two never let
// devices in to the same terminals side by side. A window started later takes the
// project over from it (ide_handoff.go).

type serveOptions struct {
	port int
	pair bool
	// noMobile serves the IDE only.
	noMobile bool
}

func parseServeArgs(args []string) (serveOptions, error) {
	opts := serveOptions{port: defaultMobilePort}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--pair":
			opts.pair = true
		case "--no-mobile":
			opts.noMobile = true
		case "--port":
			if i+1 >= len(args) {
				return opts, errors.New("--port needs a number")
			}
			port, err := strconv.Atoi(args[i+1])
			if err != nil || port < 1024 || port > 65535 {
				return opts, errMobilePort
			}
			opts.port = port
			i++
		default:
			return opts, fmt.Errorf("unknown option %q (use --port N, --pair and --no-mobile)", args[i])
		}
	}
	if opts.noMobile && opts.pair {
		return opts, errors.New("--pair pairs a phone, which --no-mobile turns off")
	}
	return opts, nil
}

// runHeadless starts the backend without a window and serves until interrupted.
func runHeadless(args []string) int {
	opts, err := parseServeArgs(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// The IDE ends a headless run this way, and a window started later asks it to.
	ctx, quit := context.WithCancel(ctx)
	defer quit()
	app := NewApp()
	app.quitHeadless = quit
	app.mobileOff = opts.noMobile
	windowless := headlessContext(ctx)
	app.startup(windowless)
	if app.storage == nil {
		fmt.Fprintln(os.Stderr, "could not open the settings; see the log")
		return 1
	}
	code := serveHeadless(ctx, app, opts, os.Stdout)
	app.shutdown(windowless)
	return code
}

// serveHeadless serves the phone's page on an app already started, until ctx ends;
// the IDE's API is already served, as startup serves it with or without a window.
// It does not change the desktop's own setting: serving from the command line is a
// choice for this run.
func serveHeadless(ctx context.Context, app *App, opts serveOptions, out io.Writer) int {
	if !app.projectGate.Locked {
		fmt.Fprintf(out, "Another asmgr (pid %d) has this project open. Close it, or turn mobile access on there.\n", app.projectGate.OtherInstancePID)
		return 1
	}
	if opts.noMobile {
		fmt.Fprintln(out, "Serving the IDE only; the phone page is off.")
		<-ctx.Done()
		return 0
	}
	if err := app.startMobile(opts.port); err != nil {
		fmt.Fprintf(out, "Could not serve on 127.0.0.1:%d: %v\n", opts.port, err)
		return 1
	}
	defer app.stopMobile()
	fmt.Fprintf(out, "Serving the phone page on http://127.0.0.1:%d\n", opts.port)
	fmt.Fprintf(out, "To reach it from a phone: tailscale serve --bg http://127.0.0.1:%d\n", opts.port)
	if opts.pair {
		pairing, err := app.CreateMobilePairing()
		if err != nil {
			fmt.Fprintf(out, "Could not make a pairing code: %v\n", err)
			return 1
		}
		fmt.Fprintf(out, "Pair a phone (once, until %s): %s\n", pairing.ExpiresAt.Local().Format("15:04"), pairing.URL)
	}
	<-ctx.Done()
	return 0
}
