package ideapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gorilla/websocket"
)

// The terminal of a tab on a server, as a WebSocket on this API.
//
// The app's own /terminal, which its window uses, is not given out for this. It keeps
// one connection for a tab and drops the older one, as a page that connects again needs;
// with the tab open in the window and in the IDE the two would throw each other out for
// as long as both come back. It also carries its token in the address, and takes the
// size of its client for the window's.

// StreamProtocol names the messages below; other ones would get another name.
const StreamProtocol = "asmgr-terminal.v1"

// The first byte of a binary message from the client. What starts with another is left
// alone, for a later client to say more. A text message is input too.
const (
	streamInput = 0x00
	// streamResize is followed by the columns and the rows, two bytes each, the
	// high one first.
	streamResize = 0x01
)

const (
	// maxStreamMessage is the app's own limit for one message to a terminal.
	maxStreamMessage = 1 << 20
	// streamWriteTimeout ends a terminal whose client stopped reading. The
	// server's output waits meanwhile.
	streamWriteTimeout = 30 * time.Second
	// streamCloseWait is how long the client's answer to a close is waited for.
	// Hanging up at once may lose the close, and with it the reason.
	streamCloseWait = time.Second
)

// The sizes a terminal may have: a smaller one is a pane not laid out yet.
const (
	minStreamCols, maxStreamCols = 10, 1000
	minStreamRows, maxStreamRows = 3, 500
)

// fromWebPage: every page that can ask for a WebSocket comes with an Origin, and the
// IDE has none to send. The token is asked for as anywhere on this API, in a header no
// page can set on a WebSocket; this is for the day one can.
func fromWebPage(r *http.Request) bool { return len(r.Header.Values("Origin")) > 0 }

var streamUpgrader = websocket.Upgrader{
	ReadBufferSize:  32 << 10,
	WriteBufferSize: 32 << 10,
	CheckOrigin:     func(r *http.Request) bool { return !fromWebPage(r) },
}

// handleStream attaches first and takes the WebSocket then, so that whatever is wrong
// is answered as elsewhere on this API, in a status and a sentence.
func (s *server) handleStream(w http.ResponseWriter, r *http.Request) {
	index, ok := tabIndex(w, r)
	if !ok {
		return
	}
	if fromWebPage(r) {
		writeError(w, http.StatusForbidden, "a web page cannot open a terminal")
		return
	}
	if !websocket.IsWebSocketUpgrade(r) {
		writeError(w, http.StatusUpgradeRequired, "a terminal is opened as a WebSocket")
		return
	}
	cols, rows := streamSize(r.URL.Query().Get("cols"), r.URL.Query().Get("rows"))
	terminal, err := s.backend.OpenTerminal(r.PathValue("p"), r.PathValue("s"), index, cols, rows)
	if err != nil {
		writeFailure(w, err)
		return
	}
	defer terminal.Close()
	ws, err := streamUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer ws.Close()
	ws.SetReadLimit(maxStreamMessage)
	over := make(chan struct{})
	defer close(over)
	go func() {
		select {
		case <-terminal.Ended():
		case <-r.Context().Done():
		case <-over:
			return
		}
		endStream(ws, websocket.CloseGoingAway, "the app closed the terminal")
	}()
	go sendOutput(ws, terminal)
	takeInput(ws, terminal)
}

// endStream says why it ends. takeInput then reads on, until the client's answer or
// the end of its patience, and hangs up.
func endStream(ws *websocket.Conn, code int, reason string) {
	now := time.Now()
	_ = ws.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, reason), now.Add(streamCloseWait))
	_ = ws.SetReadDeadline(now.Add(streamCloseWait))
}

// sendOutput passes on what the terminal prints, until it ends.
func sendOutput(ws *websocket.Conn, terminal Terminal) {
	buf := make([]byte, 32<<10)
	for {
		n, err := terminal.Read(buf)
		if n > 0 {
			_ = ws.SetWriteDeadline(time.Now().Add(streamWriteTimeout))
			if ws.WriteMessage(websocket.BinaryMessage, buf[:n]) != nil {
				// Nobody reads, or a close has gone out already. Ends takeInput.
				_ = ws.SetReadDeadline(time.Now().Add(streamCloseWait))
				return
			}
		}
		if err == nil {
			continue
		}
		select {
		case <-terminal.Ended():
			// Ended by the app, which the other close says.
		default:
			endStream(ws, websocket.CloseNormalClosure, "the terminal has ended")
		}
		return
	}
}

// takeInput passes on what the client types, until it or the terminal goes.
func takeInput(ws *websocket.Conn, terminal Terminal) {
	for {
		kind, data, err := ws.ReadMessage()
		if err != nil {
			return
		}
		input := data
		if kind == websocket.BinaryMessage {
			input = nil
			switch {
			case len(data) > 0 && data[0] == streamInput:
				input = data[1:]
			case len(data) == 5 && data[0] == streamResize:
				cols, rows := int(data[1])<<8|int(data[2]), int(data[3])<<8|int(data[4])
				if sizeFits(cols, rows) {
					_ = terminal.Resize(cols, rows)
				}
			}
		}
		if len(input) == 0 {
			continue
		}
		if _, err := terminal.Write(input); err != nil {
			endStream(ws, websocket.CloseInternalServerErr, "the terminal takes no input")
			return
		}
	}
}

func sizeFits(cols, rows int) bool {
	return cols >= minStreamCols && cols <= maxStreamCols && rows >= minStreamRows && rows <= maxStreamRows
}

// streamSize reads the size asked for; one that does not fit is none.
func streamSize(colsText, rowsText string) (cols, rows int) {
	cols, colsErr := strconv.Atoi(colsText)
	rows, rowsErr := strconv.Atoi(rowsText)
	if colsErr != nil || rowsErr != nil || !sizeFits(cols, rows) {
		return 0, 0
	}
	return cols, rows
}
