package main

import (
	"context"
	"fmt"
	"log"
	"net/url"

	"github.com/izll/agent-session-manager-desktop/core/attach"
	"github.com/izll/agent-session-manager-desktop/core/ideapi"
	"github.com/izll/agent-session-manager-desktop/session"
)

// The terminal of a tab on a server, for the IDE: the attach is the window's own
// (attachRemote), its bytes go over the IDE's API (ideapi.StreamProtocol). Why not over
// the window's /terminal is said there.

var (
	errIDEHere       = ideapi.BadRequest("the tab runs on this computer: attach answers the command that shows it")
	errIDENoTerminal = ideapi.Conflict("the app is not ready to show terminals")
)

// attachElsewhere answers an attach to a tab on a server with where its terminal is
// streamed. What can be wrong is found here, where it is answered in a sentence a client
// can show: not every one reads the answer to a WebSocket that was refused.
func (b *ideBackend) attachElsewhere(project, id string, index int) (ideapi.Attach, error) {
	if _, err := b.liveElsewhere(id, index); err != nil {
		return ideapi.Attach{}, err
	}
	return ideapi.Attach{Stream: &ideapi.Stream{
		Path: fmt.Sprintf("/v1/projects/%s/sessions/%s/tabs/%d/stream",
			url.PathEscape(project), url.PathEscape(id), index),
		Protocol: ideapi.StreamProtocol,
	}}, nil
}

// liveElsewhere is a tab that runs on a server, with the connection to it open.
func (b *ideBackend) liveElsewhere(id string, index int) (ideTab, error) {
	tab, err := b.tabReached(id, index)
	if err != nil {
		return tab, err
	}
	if !tab.remote() {
		return tab, errIDEHere
	}
	return tab, ideRefusal(tab.live())
}

// OpenTerminal attaches to a tab on a server. The dial comes before the gate, as a
// project switch waits for what is past that.
func (b *ideBackend) OpenTerminal(project, id string, index, cols, rows int) (ideapi.Terminal, error) {
	if err := b.writable(project); err != nil {
		return nil, err
	}
	ts := b.app.termServer
	if ts == nil {
		return nil, errIDENoTerminal
	}
	if _, err := b.liveElsewhere(id, index); err != nil {
		return nil, err
	}
	ctx, handled, ok := ts.beginHandler()
	if !ok {
		return nil, errIDENoTerminal
	}
	defer handled()
	done, ok := b.app.beginTerminalAttach(ideapi.StorageID(project))
	if !ok {
		return nil, errIDEAttachRefused
	}
	// Until the terminal is registered, so a switch of the project either refuses
	// this or finds it among what it has to close.
	defer done()
	// Found again: the project may have been another one before the gate.
	tab, err := b.tab(id, index)
	if err != nil {
		return nil, err
	}
	target := attach.WindowTarget(tab.inst.TmuxSessionName(), index)
	followTerminals(ctx, tab, target)
	attached, remote := ts.attachRemote(tab.inst, index, target, cols, rows)
	if !remote {
		return nil, errIDEHere
	}
	if attached.err != nil {
		return nil, unreachable(attached.err)
	}
	return openIDETerminal(ts, fmt.Sprintf("%s-%d", id, index), attached.stream)
}

// unreachable is an error of the server's as the API answers one.
func unreachable(err error) error {
	if said := ideRefusal(err); said != err {
		return said
	}
	return ideapi.Unreachable(err.Error())
}

// ideTerminal is an attach among the terminal server's own connections, so that
// switching the project and closing the app end it as they end the window's.
type ideTerminal struct {
	*termConn
}

func openIDETerminal(ts *TerminalServer, tab string, stream session.TerminalStream) (ideapi.Terminal, error) {
	tc := &termConn{ptmx: stream, done: make(chan struct{})}
	// A name of its own: by the tab's, the window's connection to it would be taken
	// for an older one and dropped, and dictation would type in here.
	name := fmt.Sprintf("ide %s %p", tab, tc)
	if !ts.registerConnection(name, tc) {
		tc.closeTransport()
		return nil, errIDENoTerminal
	}
	go func() {
		<-tc.done
		ts.mu.Lock()
		delete(ts.conns, name)
		ts.mu.Unlock()
		// The three a registered connection is counted for.
		ts.connWG.Add(-3)
		log.Printf("[ide] terminal closed: %s", tab)
	}()
	return ideTerminal{tc}, nil
}

func (t ideTerminal) Read(p []byte) (int, error)  { return t.ptmx.Read(p) }
func (t ideTerminal) Write(p []byte) (int, error) { return t.writeInput(p) }
func (t ideTerminal) Resize(cols, rows int) error { return session.SetTerminalSize(t.ptmx, cols, rows) }
func (t ideTerminal) Ended() <-chan struct{}      { return t.done }
func (t ideTerminal) Close() error                { t.closeTransport(); return nil }

// followTerminals has the tab's window on the server take the size of the terminal last
// used. The window's own attach sets it to a size set by hand, as it does for a local
// tab; there it then sets that size, and on a server nothing does: after the app's second
// attach a tab no longer follows any terminal. Focus goes to the agent, as in the window.
// Both are preferences, and a multiplexer that refuses one still attaches.
func followTerminals(ctx context.Context, tab ideTab, target string) {
	ctx, cancel := context.WithTimeout(ctx, session.TmuxCommandTimeout)
	defer cancel()
	server := tab.inst.ExecutorOn(tab.inst.ServerForWindow(tab.index))
	_ = server.Run(ctx, "set-option", "-w", "-t", target, "window-size", "latest")
	_ = server.Run(ctx, "set-option", "-g", "focus-events", "on")
}
