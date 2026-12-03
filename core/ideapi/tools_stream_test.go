package ideapi

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// fakeTerminal prints what is put into out and notes what it is told.
type fakeTerminal struct {
	out     chan []byte
	ended   chan struct{}
	failing bool

	mu     sync.Mutex
	told   []string
	closed chan struct{}
	once   sync.Once
}

func newFakeTerminal() *fakeTerminal {
	return &fakeTerminal{out: make(chan []byte, 8), ended: make(chan struct{}), closed: make(chan struct{})}
}

func (f *fakeTerminal) Read(p []byte) (int, error) {
	select {
	case data, open := <-f.out:
		if !open {
			return 0, io.EOF
		}
		return copy(p, data), nil
	case <-f.closed:
		return 0, io.EOF
	}
}
func (f *fakeTerminal) note(what string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.told = append(f.told, what)
}
func (f *fakeTerminal) Write(p []byte) (int, error) {
	if f.failing {
		return 0, errors.New("gone")
	}
	f.note(fmt.Sprintf("%q", p))
	return len(p), nil
}
func (f *fakeTerminal) Resize(cols, rows int) error {
	f.note(fmt.Sprintf("%dx%d", cols, rows))
	return nil
}
func (f *fakeTerminal) Close() error           { f.once.Do(func() { close(f.closed) }); return nil }
func (f *fakeTerminal) Ended() <-chan struct{} { return f.ended }

func (f *fakeTerminal) heard() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.told, " ")
}

func dialStream(t *testing.T, server *httptest.Server, query string, header http.Header) (*websocket.Conn, *http.Response, error) {
	t.Helper()
	conn, res, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+testTab+"/stream"+query, header)
	if err == nil {
		t.Cleanup(func() { conn.Close() })
		_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	}
	return conn, res, err
}

func withToken(more ...string) http.Header {
	header := http.Header{"Authorization": {"Bearer secret"}}
	for i := 0; i+1 < len(more); i += 2 {
		header.Set(more[i], more[i+1])
	}
	return header
}

func openStream(t *testing.T, terminal *fakeTerminal) *websocket.Conn {
	t.Helper()
	conn, _, err := dialStream(t, serve(t, &toolsFake{terminal: terminal}), "?cols=100&rows=30", withToken())
	if err != nil {
		t.Fatal(err)
	}
	return conn
}

func wantClose(t *testing.T, conn *websocket.Conn, code int) {
	t.Helper()
	_, _, err := conn.ReadMessage()
	var closed *websocket.CloseError
	if !errors.As(err, &closed) || closed.Code != code {
		t.Fatalf("got %v, want a close with %d", err, code)
	}
}

func isClosed(t *testing.T, terminal *fakeTerminal) {
	t.Helper()
	select {
	case <-terminal.closed:
	case <-time.After(10 * time.Second):
		t.Fatal("the attach was left behind")
	}
}

// Only the IDE gets a terminal: a page is refused by its Origin though it had the
// token, and anything without the token before that.
func TestOnlyTheIDEOpensATerminal(t *testing.T) {
	for _, c := range []struct {
		name   string
		header http.Header
		status int
	}{
		{"no token", nil, 401},
		{"another token", http.Header{"Authorization": {"Bearer wrong"}}, 401},
		{"a page", withToken("Origin", "https://example.com"), 403},
		{"a local page", withToken("Origin", "http://127.0.0.1:8080"), 403},
		{"the app's window", withToken("Origin", "wails://wails"), 403},
		{"a sandboxed page", withToken("Origin", "null"), 403},
	} {
		backend := &toolsFake{terminal: newFakeTerminal()}
		_, res, err := dialStream(t, serve(t, backend), "?token=secret", c.header)
		if err == nil || res == nil || res.StatusCode != c.status {
			t.Errorf("%s: %v %v", c.name, res, err)
		}
		if len(backend.calls) != 0 {
			t.Errorf("%s reached the backend", c.name)
		}
	}
	status, body := call(t, serve(t, &toolsFake{}), "GET", testTab+"/stream", "secret", "")
	if status != http.StatusUpgradeRequired || !strings.Contains(body, `"error"`) {
		t.Errorf("without a WebSocket: %d %s", status, body)
	}
}

// What is wrong is said in a status before there is a WebSocket.
func TestAnAttachThatFailsIsAnsweredInAStatus(t *testing.T) {
	_, res, err := dialStream(t, serve(t, &toolsFake{fakeBackend: fakeBackend{refuse: Conflict("the tab is stopped")}}), "", withToken())
	if err == nil || res == nil || res.StatusCode != http.StatusConflict {
		t.Fatalf("%v %v", res, err)
	}
	if body, _ := io.ReadAll(res.Body); !strings.Contains(string(body), "the tab is stopped") {
		t.Fatalf("%s", body)
	}
}

func TestATerminalStartsAtItsClientsSize(t *testing.T) {
	for query, want := range map[string]string{
		"?cols=100&rows=30": "terminal s2 100 30", "": "terminal s2 0 0", "?cols=5&rows=30": "terminal s2 0 0",
		"?cols=100": "terminal s2 0 0", "?cols=1001&rows=30": "terminal s2 0 0", "?cols=x&rows=y": "terminal s2 0 0",
	} {
		backend := &toolsFake{terminal: newFakeTerminal()}
		conn, _, err := dialStream(t, serve(t, backend), query, withToken())
		if err != nil {
			t.Fatal(err)
		}
		conn.Close()
		if got := strings.Join(backend.calls, "|"); strings.ReplaceAll(got, " ", "") != strings.ReplaceAll(want, " ", "") {
			t.Errorf("%q: %s", query, got)
		}
	}
}

// The protocol, both ways, as docs/api.md has it.
func TestWhatIsSaidOverAStream(t *testing.T) {
	terminal := newFakeTerminal()
	conn := openStream(t, terminal)
	// Half a character is passed on as it came: the client puts them together.
	for _, output := range [][]byte{[]byte("\x1b[2Járv"), {0xc3}, {0xad}} {
		terminal.out <- output
		kind, data, err := conn.ReadMessage()
		if err != nil || kind != websocket.BinaryMessage || !bytes.Equal(data, output) {
			t.Fatalf("%d %q %v", kind, data, err)
		}
	}
	for _, m := range []struct {
		kind int
		data []byte
	}{
		{websocket.TextMessage, []byte("ls\r")},
		{websocket.TextMessage, []byte("\x01")}, // Ctrl+A, not a resize
		{websocket.BinaryMessage, []byte{0x00, 0x1b, '[', 'M', 0xff}},
		{websocket.BinaryMessage, []byte{0x00}},
		{websocket.BinaryMessage, []byte{0x01, 0x00, 0x78, 0x00, 0x28}},
		{websocket.BinaryMessage, []byte{0x01, 0x00, 0x05, 0x00, 0x28}}, // too narrow
		{websocket.BinaryMessage, []byte{0x01, 0x00, 0x78}},
		{websocket.BinaryMessage, []byte{0x02, 0x01}},
		{websocket.BinaryMessage, nil},
		{websocket.TextMessage, []byte("é")},
	} {
		if err := conn.WriteMessage(m.kind, m.data); err != nil {
			t.Fatal(err)
		}
	}
	want := `"ls\r" "\x01" "\x1b[M\xff" 120x40 "é"`
	for deadline := time.Now().Add(10 * time.Second); terminal.heard() != want; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the terminal was told %s", terminal.heard())
		}
	}
	// The client hangs up: the attach ends with it.
	_ = conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	isClosed(t, terminal)
}

// Why a stream ends is in its close.
func TestAStreamSaysWhyItEnds(t *testing.T) {
	t.Run("the terminal ended", func(t *testing.T) {
		terminal := newFakeTerminal()
		conn := openStream(t, terminal)
		terminal.out <- []byte("[exited]")
		close(terminal.out)
		if _, data, err := conn.ReadMessage(); err != nil || string(data) != "[exited]" {
			t.Fatalf("%q %v", data, err)
		}
		wantClose(t, conn, websocket.CloseNormalClosure)
		isClosed(t, terminal)
	})
	t.Run("the app closed it, its output silent", func(t *testing.T) {
		terminal := newFakeTerminal()
		conn := openStream(t, terminal)
		close(terminal.ended)
		wantClose(t, conn, websocket.CloseGoingAway)
		isClosed(t, terminal)
	})
	t.Run("the terminal takes no input", func(t *testing.T) {
		terminal := newFakeTerminal()
		terminal.failing = true
		conn := openStream(t, terminal)
		_ = conn.WriteMessage(websocket.TextMessage, []byte("x"))
		wantClose(t, conn, websocket.CloseInternalServerErr)
		isClosed(t, terminal)
	})
	t.Run("too long a message", func(t *testing.T) {
		terminal := newFakeTerminal()
		conn := openStream(t, terminal)
		_ = conn.WriteMessage(websocket.TextMessage, bytes.Repeat([]byte{'x'}, maxStreamMessage+1))
		// With the rest of the message unread, the close itself may be lost.
		if _, _, err := conn.ReadMessage(); err == nil {
			t.Fatal("not ended")
		}
		isClosed(t, terminal)
		if terminal.heard() != "" {
			t.Fatal("passed on")
		}
	})
}
