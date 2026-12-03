package ideapi

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
)

// The second part of docs/api.md: what a tab can be told, the code it works on, its
// notes, and the edits of the list the first part has not.

// MaxPromptBytes is the longest text one prompt takes. The multiplexer holds all of
// it, and no agent reads that much as one message.
const MaxPromptBytes = 1 << 20

// The bodies that carry a text of the user's. A character can take six bytes as JSON
// ("\u0000"); a note has many pages.
const (
	maxPromptBody = 6*MaxPromptBytes + 1<<10
	maxNotesBody  = 16 << 20
)

// ReplyActions are the quick replies the window offers for a waiting tab. The app
// takes no other key from a client.
var ReplyActions = []string{"enter", "esc", "y", "n", "1", "2", "3"}

func (s *server) tabRoutes(mux *http.ServeMux) {
	const session = "/v1/projects/{p}/sessions/{s}"
	const tab = session + "/tabs/{i}"
	mux.HandleFunc("POST "+tab+"/yolo", s.handleYolo)
	mux.HandleFunc("POST "+tab+"/start", onTab(s.backend.StartTab))
	mux.HandleFunc("POST "+tab+"/stop", onTab(s.backend.StopTab))
	mux.HandleFunc("POST "+tab+"/restart", onTab(s.backend.RestartTab))
	mux.HandleFunc("POST "+tab+"/redraw", onTab(s.backend.RedrawTab))
	mux.HandleFunc("DELETE "+session, s.handleDeleteSession)
	mux.HandleFunc("POST /v1/projects/{p}/groups", s.handleNewGroup)
	mux.HandleFunc("POST /v1/projects/{p}/groups/{g}/rename", s.handleRenameGroup)
	mux.HandleFunc("DELETE /v1/projects/{p}/groups/{g}", s.handleDeleteGroup)
	mux.HandleFunc("POST "+tab+"/fork", s.handleFork)
	mux.HandleFunc("GET "+tab+"/conversations", s.handleConversations)
	mux.HandleFunc("POST "+tab+"/resume", s.handleResume)
	mux.HandleFunc("POST "+session+"/tabs/order", s.handleTabOrder)
	mux.HandleFunc("POST "+session+"/move", s.handleMoveSession)
	mux.HandleFunc("POST "+tab+"/prompt", s.handlePrompt)
	mux.HandleFunc("POST "+tab+"/reply", s.handleReply)
	mux.HandleFunc("GET "+tab+"/changes", s.handleChanges)
	mux.HandleFunc("GET "+tab+"/changes/content", s.handleChangeContent)
	mux.HandleFunc("GET "+tab+"/notes", s.handleNotes)
	mux.HandleFunc("PUT "+tab+"/notes", s.handleSetNotes)
	mux.HandleFunc("GET /v1/usage", s.handleUsage)
}

// onTab handles a call that needs nothing but the tab.
func onTab(do func(project, session string, index int) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if index, ok := tabIndex(w, r); ok {
			done(w, do(r.PathValue("p"), r.PathValue("s"), index))
		}
	}
}

func (s *server) handleYolo(w http.ResponseWriter, r *http.Request) {
	index, ok := tabIndex(w, r)
	if !ok {
		return
	}
	yolo, err := s.backend.CycleYolo(r.PathValue("p"), r.PathValue("s"), index)
	reply(w, map[string]bool{"yolo": yolo}, err)
}

func (s *server) handleDeleteSession(w http.ResponseWriter, r *http.Request) {
	done(w, s.backend.DeleteSession(r.PathValue("p"), r.PathValue("s")))
}

// groupName reads the name a group is to have, which cannot be blank: the list would
// show a row with nothing to hold on to.
func groupName(w http.ResponseWriter, r *http.Request) (string, bool) {
	var body struct{ Name string }
	if !readBody(w, r, &body) {
		return "", false
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		writeError(w, http.StatusBadRequest, "a group needs a name")
	}
	return name, name != ""
}

func (s *server) handleNewGroup(w http.ResponseWriter, r *http.Request) {
	if name, ok := groupName(w, r); ok {
		group, err := s.backend.NewGroup(r.PathValue("p"), name)
		reply(w, group, err)
	}
}

func (s *server) handleRenameGroup(w http.ResponseWriter, r *http.Request) {
	if name, ok := groupName(w, r); ok {
		done(w, s.backend.RenameGroup(r.PathValue("p"), r.PathValue("g"), name))
	}
}

func (s *server) handleDeleteGroup(w http.ResponseWriter, r *http.Request) {
	done(w, s.backend.DeleteGroup(r.PathValue("p"), r.PathValue("g")))
}

func (s *server) handleFork(w http.ResponseWriter, r *http.Request) {
	index, ok := tabIndex(w, r)
	var body struct{ Target, Name string }
	if !ok || !readBody(w, r, &body) {
		return
	}
	if body.Target != ForkToTab && body.Target != ForkToSession {
		writeError(w, http.StatusBadRequest, `target is "tab" or "session"`)
		return
	}
	fork, err := s.backend.Fork(r.PathValue("p"), r.PathValue("s"), index, body.Target, strings.TrimSpace(body.Name))
	reply(w, fork, err)
}

func (s *server) handleConversations(w http.ResponseWriter, r *http.Request) {
	index, ok := tabIndex(w, r)
	if !ok {
		return
	}
	conversations, err := s.backend.Conversations(r.PathValue("p"), r.PathValue("s"), index)
	reply(w, nonNil(conversations), err)
}

func (s *server) handleResume(w http.ResponseWriter, r *http.Request) {
	index, ok := tabIndex(w, r)
	var body struct{ ID string }
	if !ok || !readBody(w, r, &body) {
		return
	}
	// The app reads an empty id as "the saved one, or a new conversation".
	if body.ID == "" {
		writeError(w, http.StatusBadRequest, "which conversation is not said")
		return
	}
	done(w, s.backend.Resume(r.PathValue("p"), r.PathValue("s"), index, body.ID))
}

func (s *server) handleTabOrder(w http.ResponseWriter, r *http.Request) {
	var body struct{ Order []int }
	if !readBody(w, r, &body) {
		return
	}
	if len(body.Order) == 0 {
		writeError(w, http.StatusBadRequest, "bad request body")
		return
	}
	done(w, s.backend.SetTabOrder(r.PathValue("p"), r.PathValue("s"), body.Order))
}

// handleMoveSession tells "before": "" — the end — from no "before" at all.
func (s *server) handleMoveSession(w http.ResponseWriter, r *http.Request) {
	var body struct{ Before *string }
	if !readBody(w, r, &body) {
		return
	}
	if body.Before == nil {
		writeError(w, http.StatusBadRequest, "bad request body")
		return
	}
	done(w, s.backend.MoveSession(r.PathValue("p"), r.PathValue("s"), *body.Before))
}

func (s *server) handlePrompt(w http.ResponseWriter, r *http.Request) {
	index, ok := tabIndex(w, r)
	var body struct {
		Text   string
		Submit bool
	}
	if !ok || !readBodyUpTo(w, r, maxPromptBody, http.StatusRequestEntityTooLarge, &body) {
		return
	}
	switch {
	case body.Text == "":
		writeError(w, http.StatusBadRequest, "there is no text to type")
	case len(body.Text) > MaxPromptBytes:
		writeError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("the text is longer than %d KB", MaxPromptBytes>>10))
	default:
		done(w, s.backend.Prompt(r.PathValue("p"), r.PathValue("s"), index, body.Text, body.Submit))
	}
}

func (s *server) handleReply(w http.ResponseWriter, r *http.Request) {
	index, ok := tabIndex(w, r)
	var body struct{ Action string }
	if !ok || !readBody(w, r, &body) {
		return
	}
	if !slices.Contains(ReplyActions, body.Action) {
		writeError(w, http.StatusBadRequest, "action is one of "+strings.Join(ReplyActions, ", "))
		return
	}
	done(w, s.backend.Reply(r.PathValue("p"), r.PathValue("s"), index, body.Action))
}

func (s *server) handleChanges(w http.ResponseWriter, r *http.Request) {
	index, ok := tabIndex(w, r)
	if !ok {
		return
	}
	view, ok := diffView(w, r)
	if !ok {
		return
	}
	changes, err := s.changes(r.PathValue("p"), r.PathValue("s"), index, view)
	changes.Files = nonNil(changes.Files)
	reply(w, changes, err)
}

func (s *server) handleChangeContent(w http.ResponseWriter, r *http.Request) {
	index, ok := tabIndex(w, r)
	if !ok {
		return
	}
	path := r.URL.Query().Get("path")
	if path == "" {
		writeError(w, http.StatusBadRequest, "which file is not said")
		return
	}
	view, ok := diffView(w, r)
	if !ok {
		return
	}
	content, err := s.changeContent(r.PathValue("p"), r.PathValue("s"), index, view, path)
	reply(w, content, err)
}

// notesIndex is tabIndex that also takes SessionNotes.
func notesIndex(w http.ResponseWriter, r *http.Request) (int, bool) {
	if r.PathValue("i") == fmt.Sprint(SessionNotes) {
		return SessionNotes, true
	}
	return tabIndex(w, r)
}

func (s *server) handleNotes(w http.ResponseWriter, r *http.Request) {
	if index, ok := notesIndex(w, r); ok {
		notes, err := s.backend.Notes(r.PathValue("p"), r.PathValue("s"), index)
		replyNotes(w, notes, err)
	}
}

func (s *server) handleSetNotes(w http.ResponseWriter, r *http.Request) {
	index, ok := notesIndex(w, r)
	var body Notes
	if !ok || !readBodyUpTo(w, r, maxNotesBody, http.StatusRequestEntityTooLarge, &body) {
		return
	}
	// Left out, not empty: taken for an empty list, it would wipe the note.
	if body.Pages == nil {
		writeError(w, http.StatusBadRequest, "bad request body")
		return
	}
	notes, err := s.backend.SetNotes(r.PathValue("p"), r.PathValue("s"), index, body)
	replyNotes(w, notes, err)
}

func replyNotes(w http.ResponseWriter, notes Notes, err error) {
	notes.Pages = nonNil(notes.Pages)
	reply(w, notes, err)
}

func (s *server) handleUsage(w http.ResponseWriter, _ *http.Request) {
	usage, err := s.backend.Usage()
	reply(w, nonNil(usage), err)
}
