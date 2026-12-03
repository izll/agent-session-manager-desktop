//go:build !windows

package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"

	"strings"
	"sync"
	"testing"
	"time"

	"github.com/creack/pty"
	"github.com/gorilla/websocket"
	"golang.org/x/crypto/ssh"

	"github.com/izll/agent-session-manager-desktop/core/ideapi"
	"github.com/izll/agent-session-manager-desktop/remote"
	"github.com/izll/agent-session-manager-desktop/remote/protocol"
	"github.com/izll/agent-session-manager-desktop/session"
)

// testServer is a "server" inside the test: an SSH one on loopback whose commands run
// here, on the test's own multiplexer, with a helper that speaks the app's protocol.
type testServer struct {
	path string // the PATH its commands run with
}

// connectTestServer puts a connection to one into the app's pool, as connectionFor leaves
// it there; nothing is dialled for it again.
func connectTestServer(t *testing.T, app *App, id string) *serverConnection {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	config := &ssh.ServerConfig{PasswordCallback: func(_ ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
		if string(password) != "pw" {
			return nil, errors.New("wrong")
		}
		return nil, nil
	}}
	config.AddHostKey(signer)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	server := &testServer{path: filepath.Dir(session.TmuxBinary()) + string(os.PathListSeparator) + os.Getenv("PATH")}
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		_, channels, requests, err := ssh.NewServerConn(conn, config)
		if err != nil {
			return
		}
		go ssh.DiscardRequests(requests)
		for channel := range channels {
			if one, in, err := channel.Accept(); err == nil {
				go server.serve(one, in)
			}
		}
	}()
	client, err := remote.Dial(t.Context(), &remote.Target{ID: id, Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port,
		User: "u", AuthMethod: "password", KnownHostKey: ssh.FingerprintSHA256(signer.PublicKey())}, &remote.Credentials{Password: "pw"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	helper, err := remote.StartHelper(client)
	if err != nil {
		t.Fatal(err)
	}
	connection := &serverConnection{client: client, helper: helper, executor: remote.NewExecutor(helper, "web", "")}
	app.servers.put(id, connection)
	t.Cleanup(func() { app.servers.drop(id) })
	return connection
}

func (s *testServer) command(line string) *exec.Cmd {
	cmd := exec.Command("sh", "-c", line)
	cmd.Env = append(os.Environ(), "PATH="+s.path, "TERM=xterm-256color", "TMUX=")
	return cmd
}

// serve answers one channel: the helper's, or a command in a terminal.
func (s *testServer) serve(channel ssh.Channel, requests <-chan *ssh.Request) {
	size := pty.Winsize{Cols: 80, Rows: 24}
	var terminal *os.File
	var mu sync.Mutex
	for request := range requests {
		ok := true
		switch request.Type {
		case "pty-req":
			term := int(binary.BigEndian.Uint32(request.Payload)) + 4
			size.Cols = uint16(binary.BigEndian.Uint32(request.Payload[term:]))
			size.Rows = uint16(binary.BigEndian.Uint32(request.Payload[term+4:]))
		case "window-change":
			mu.Lock()
			if terminal != nil {
				_ = pty.Setsize(terminal, &pty.Winsize{Cols: uint16(binary.BigEndian.Uint32(request.Payload)),
					Rows: uint16(binary.BigEndian.Uint32(request.Payload[4:]))})
			}
			mu.Unlock()
		case "exec":
			line := string(request.Payload[4:])
			if strings.Contains(line, "--stdio") {
				go s.helper(channel)
				break
			}
			cmd := s.command(line)
			file, err := pty.StartWithSize(cmd, &size)
			if err != nil {
				ok = false
				break
			}
			mu.Lock()
			terminal = file
			mu.Unlock()
			go func() { _, _ = io.Copy(file, channel); _ = cmd.Process.Kill() }()
			go func() {
				_, _ = io.Copy(channel, file)
				_ = cmd.Wait()
				channel.Close()
				mu.Lock()
				terminal = nil
				mu.Unlock()
				file.Close()
			}()
		default:
			ok = false
		}
		if request.WantReply {
			_ = request.Reply(ok, nil)
		}
	}
}

func (s *testServer) helper(channel ssh.Channel) {
	in, out := json.NewDecoder(channel), json.NewEncoder(channel)
	for {
		var request protocol.Request
		if in.Decode(&request) != nil {
			return
		}
		var params protocol.RunParams
		_ = json.Unmarshal(request.Params, &params)
		cmd := s.command(params.Command)
		cmd.Stdin = strings.NewReader(params.Stdin)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		_ = cmd.Run()
		result, _ := json.Marshal(protocol.RunResult{Output: stdout.String(), Stderr: stderr.String(), ExitCode: cmd.ProcessState.ExitCode()})
		_ = out.Encode(protocol.Response{ID: request.ID, Result: result})
	}
}

// onAServer is a session here with a tab on a server, which runs there.
func onAServer(t *testing.T, command string) (*recordingIDE, func(args ...string) string, string) {
	t.Helper()
	app := ideTestApp(t)
	app.ctx = t.Context()
	tmux := appTestTmux(t)
	app.termServer = NewTerminalServer(app.storage, 0)
	app.termServer.app = app
	app.termServer.beginAttach = app.beginTerminalAttach
	connectTestServer(t, app, "srv")
	inst := &session.Instance{ID: "s1", Name: "api", Path: t.TempDir(), Status: session.StatusRunning, Agent: session.AgentClaude,
		FollowedWindows: []session.FollowedWindow{{ID: "t-web", Index: 10000, Name: "web", Agent: session.AgentClaude, ServerID: "srv", WorkDir: t.TempDir()}}}
	if err := app.storage.AddInstance(inst); err != nil {
		t.Fatal(err)
	}
	target := inst.TmuxSessionName() + ":10000"
	tmux("new-session", "-d", "-s", inst.TmuxSessionName(), "-x", "100", "-y", "30", "sleep 600")
	tmux("new-window", "-d", "-t", target, command)
	return newRecordingIDE(app), tmux, target
}

// dialIDE opens the stream an attach named, on a server as startup runs it.
func dialIDE(t *testing.T, b *recordingIDE, query string) *websocket.Conn {
	t.Helper()
	attached, err := b.Attach(ideP, "s1", 10000)
	if err != nil {
		t.Fatal(err)
	}
	if attached.Stream == nil || attached.Stream.Protocol != ideapi.StreamProtocol || attached.Argv != nil || attached.Env != nil {
		t.Fatalf("%+v", attached)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: ideapi.NewServer(b, "secret", "1")}
	go server.Serve(listener)
	t.Cleanup(func() { server.Close() })
	ws, _, err := websocket.DefaultDialer.Dial("ws://"+listener.Addr().String()+attached.Stream.Path+query,
		http.Header{"Authorization": {"Bearer secret"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ws.Close() })
	return ws
}

// seen gathers what a stream sends.
type seen struct {
	mu   sync.Mutex
	text strings.Builder
	err  error
}

func watch(ws *websocket.Conn) *seen {
	s := &seen{}
	go func() {
		for {
			_, data, err := ws.ReadMessage()
			s.mu.Lock()
			s.text.Write(data)
			s.err = err
			s.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	return s
}
func (s *seen) has(text string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Contains(s.text.String(), text)
}
func (s *seen) closedWith(code int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return websocket.IsCloseError(s.err, code)
}

// A tab on a server, shown in the IDE: its screen comes, what is typed goes, its window
// takes the terminal's size, and a second terminal of the tab leaves the first in place.
func TestATabOnAServerIsShownInTheIDE(t *testing.T) {
	b, tmux, target := onAServer(t, "stty -echo; echo árvíz; exec cat")
	first := dialIDE(t, b, "?cols=120&rows=40")
	screen := watch(first)
	eventually(t, "nothing shown", func() bool { return screen.has("árvíz") })
	size := func() string { return tmux("display-message", "-p", "-t", target, "#{window_width}x#{window_height}") }
	eventually(t, "not the terminal's size: "+size(), func() bool { return size() == "120x40" })
	if err := first.WriteMessage(websocket.TextMessage, []byte("typed here\r")); err != nil {
		t.Fatal(err)
	}
	eventually(t, "not typed", func() bool { return screen.has("typed here") })

	second := dialIDE(t, b, "?cols=90&rows=25")
	other := watch(second)
	eventually(t, "the second shows nothing", func() bool { return other.has("typed here") })
	_ = second.WriteMessage(websocket.BinaryMessage, append([]byte{0}, "from the second\r"...))
	eventually(t, "the first was dropped", func() bool { return screen.has("from the second") })
	_ = second.WriteMessage(websocket.BinaryMessage, []byte{1, 0, 95, 0, 28})
	eventually(t, "the size did not follow", func() bool { return size() == "95x28" })

	_ = second.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	count := func() int {
		b.app.termServer.mu.RLock()
		defer b.app.termServer.mu.RUnlock()
		return len(b.app.termServer.conns)
	}
	eventually(t, "the second was not forgotten", func() bool { return count() == 1 })

	// Gone on the server: the stream says the terminal ended, and the next attach why
	// there is none.
	tmux("kill-window", "-t", target)
	tmux("kill-session", "-t", "asmgr_view_"+strings.ReplaceAll(target, ":", "_"))
	eventually(t, "not told", func() bool { return screen.closedWith(websocket.CloseNormalClosure) })
	if _, err := b.Attach(ideP, "s1", 10000); !errors.Is(err, errIDETabStopped) {
		t.Fatalf("an ended tab: %v", err)
	}
}

// The tab open in the app's window too, twice over, as after a reconnect: neither drops
// the other, and the tab's window still takes the size of the terminal in use.
func TestTheWindowAndTheIDEShareATabOnAServer(t *testing.T) {
	b, tmux, target := onAServer(t, "stty -echo; echo árvíz; exec cat")
	ts := b.app.termServer
	// The app routes a tab to its server as it loads the session; here, an attach does.
	if _, err := b.Attach(ideP, "s1", 10000); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(ts.handleTerminal))
	t.Cleanup(server.Close)
	open := func() *websocket.Conn {
		ws, _, err := websocket.DefaultDialer.Dial(terminalEndpoint(server, url.Values{"session": {"s1"}, "window": {"10000"},
			"project": {""}, "token": {ts.AuthToken()}}), nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ws.Close() })
		return ws
	}
	first := watch(open())
	eventually(t, "the window shows nothing", func() bool { return first.has("árvíz") })
	window := open()
	inWindow := watch(window)
	eventually(t, "the window shows nothing again", func() bool { return inWindow.has("árvíz") })

	ide := dialIDE(t, b, "?cols=120&rows=40")
	inIDE := watch(ide)
	eventually(t, "the IDE shows nothing", func() bool { return inIDE.has("árvíz") })
	_ = ide.WriteMessage(websocket.TextMessage, []byte("from the ide\r"))
	eventually(t, "not in the window", func() bool { return inWindow.has("from the ide") })
	size := func() string {
		return tmux("display-message", "-p", "-t", target, "#{window_width}x#{window_height}")
	}
	eventually(t, "the IDE's size was not taken", func() bool { return size() == "120x40" })
}

// Switching the project closes the IDE's terminals as it closes the window's, and says so.
func TestAProjectSwitchEndsTheIDEsTerminals(t *testing.T) {
	b, _, _ := onAServer(t, "cat")
	screen := watch(dialIDE(t, b, ""))
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if err := b.app.termServer.CloseConnections(ctx); err != nil {
		t.Fatal(err)
	}
	eventually(t, "not told", func() bool { return screen.closedWith(websocket.CloseGoingAway) })
	if err := b.app.termServer.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := b.OpenTerminal(ideP, "s1", 10000, 0, 0); !errors.Is(err, errIDENoTerminal) {
		t.Fatalf("while stopping: %v", err)
	}
}

// The window that owns the project is the only one to attach, as for a local tab.
func TestAStreamIsHeldToTheProject(t *testing.T) {
	b, _, _ := onAServer(t, "cat")
	if _, err := b.OpenTerminal("other", "s1", 10000, 0, 0); !errors.Is(err, ideapi.ErrNotOpen) {
		t.Errorf("another project: %v", err)
	}
	if _, err := b.OpenTerminal(ideP, "s1", 10001, 0, 0); !errors.Is(err, ideapi.ErrNoSuchTab) {
		t.Errorf("no tab: %v", err)
	}
	if _, err := b.OpenTerminal(ideP, "s1", b.mainIndex(t), 0, 0); !errors.Is(err, errIDEHere) {
		t.Errorf("a local tab: %v", err)
	}
	b.app.projectGate.Locked = false
	if _, err := b.OpenTerminal(ideP, "s1", 10000, 0, 0); !errors.Is(err, ideapi.ErrOwnedByDesktop) {
		t.Errorf("not the owner: %v", err)
	}
	if _, err := b.Attach(ideP, "s1", 10000); !errors.Is(err, ideapi.ErrOwnedByDesktop) {
		t.Errorf("attach, not the owner: %v", err)
	}
}

func (r *recordingIDE) mainIndex(t *testing.T) int {
	t.Helper()
	inst, err := r.app.storage.GetInstance("s1")
	if err != nil {
		t.Fatal(err)
	}
	return inst.GetMainWindowIndex()
}

// A server that was never checked is not dialled, and the IDE is told why in the
// window's words.
func TestAServerNotCheckedIsSaid(t *testing.T) {
	app := ideTestApp(t)
	app.ctx = t.Context()
	if err := app.storage.UpdateServers(func(list *session.ServerList) error {
		list.Servers = append(list.Servers, session.Server{ID: "srv", Name: "web", Host: "127.0.0.1", User: "u"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	addIDESession(t, app, &session.Instance{ID: "s1", Name: "api", Agent: session.AgentClaude, FollowedWindows: []session.FollowedWindow{
		{Index: 10000, Agent: session.AgentClaude, ServerID: "srv", WorkDir: "/srv/x"}}})
	_, err := newRecordingIDE(app).Attach(ideP, "s1", 10000)
	var refusal ideapi.Refusal
	if !errors.As(err, &refusal) || refusal.Status != http.StatusBadGateway || !strings.Contains(refusal.Message, "web has not been checked yet") {
		t.Fatalf("%v", err)
	}
}

// What is typed by the app into a tab on a server goes there: a saved command, and a task.
func TestACommandRunsInATabOnAServer(t *testing.T) {
	b, tmux, target := onAServer(t, "stty -echo; exec cat")
	id, err := b.app.SaveCommand("", "greet", "hello {{who:world}}", "", "", true, session.RunInCurrent)
	if err != nil {
		t.Fatal(err)
	}
	if at, err := b.RunSavedCommand(ideP, "s1", 10000, id, map[string]string{"who": "server"}); err != nil || at != ideapi.NoTab {
		t.Fatalf("%d, %v", at, err)
	}
	screen := func() string { return tmux("capture-pane", "-p", "-t", target) }
	eventually(t, "not typed there", func() bool { return strings.Contains(screen(), "hello server") })
	if runners, err := b.Runners(ideP, "s1", 10000); err != nil || len(runners) != 0 {
		t.Errorf("this computer's folder was asked: %v, %v", runners, err)
	}
	task, err := b.NewTask(ideP, "s1", ideapi.TaskEdit{Title: ptrTo("plan"), Tab: ptrTo(10000)})
	if err != nil || task.Tab != 10000 {
		t.Fatalf("%+v, %v", task, err)
	}
	if err := b.SendTask(ideP, "s1", task.ID, "", ideapi.NoTab); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the task was not typed there", func() bool { return strings.Contains(screen(), "## Task: plan") })
}
