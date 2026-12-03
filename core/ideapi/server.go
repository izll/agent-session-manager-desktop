package ideapi

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

// APIVersion changes when a client written for an older one would misread the answers.
const APIVersion = 1

// keepAlive: how often the event stream says something, so a dead client is noticed
// and a proxy does not close a quiet stream.
const keepAlive = 15 * time.Second

// NewServer serves backend over HTTP, to requests carrying token only.
func NewServer(backend Backend, token, version string) http.Handler {
	s := &server{backend: backend, token: token, version: version}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/version", s.handleVersion)
	mux.HandleFunc("GET /v1/projects", s.handleProjects)
	mux.HandleFunc("POST /v1/projects/{p}/open", s.handleOpen)
	mux.HandleFunc("GET /v1/projects/{p}/snapshot", s.handleSnapshot)
	mux.HandleFunc("GET /v1/projects/{p}/events", s.handleEvents)
	mux.HandleFunc("POST /v1/projects/{p}/sessions", s.handleNewSession)
	mux.HandleFunc("POST /v1/projects/{p}/sessions/{s}/start", s.handleStart)
	mux.HandleFunc("POST /v1/projects/{p}/sessions/{s}/stop", s.handleStop)
	mux.HandleFunc("POST /v1/projects/{p}/sessions/{s}/rename", s.handleRename)
	mux.HandleFunc("POST /v1/projects/{p}/sessions/{s}/tabs", s.handleNewTab)
	mux.HandleFunc("DELETE /v1/projects/{p}/sessions/{s}/tabs/{i}", s.handleCloseTab)
	mux.HandleFunc("POST /v1/projects/{p}/sessions/{s}/tabs/{i}/attach", s.handleAttach)
	mux.HandleFunc("POST /v1/projects/{p}/sessions/{s}/color", s.handleSessionColor)
	mux.HandleFunc("POST /v1/projects/{p}/sessions/{s}/favorite", s.handleFavorite)
	mux.HandleFunc("POST /v1/projects/{p}/sessions/{s}/group", s.handleSetGroup)
	mux.HandleFunc("POST /v1/projects/{p}/groups/{g}/color", s.handleGroupColor)
	mux.HandleFunc("POST /v1/projects/{p}/groups/{g}/collapsed", s.handleGroupCollapsed)
	mux.HandleFunc("POST /v1/projects/{p}/sessions/{s}/tabs/{i}/rename", s.handleRenameTab)
	mux.HandleFunc("POST /v1/projects/{p}/sessions/{s}/tabs/{i}/color", s.handleTabColor)
	mux.HandleFunc("POST /v1/shutdown", s.handleShutdown)
	s.tabRoutes(mux)
	return s.authorised(mux)
}

type server struct {
	backend Backend
	token   string
	version string
}

func (s *server) authorised(next http.Handler) http.Handler {
	want := []byte("Bearer " + s.token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), want) != 1 {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *server) handleVersion(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, map[string]any{"version": s.version, "api": APIVersion})
}

func (s *server) handleProjects(w http.ResponseWriter, _ *http.Request) {
	projects, err := s.backend.Projects()
	reply(w, nonNil(projects), err)
}

func (s *server) handleOpen(w http.ResponseWriter, r *http.Request) {
	done(w, s.backend.Open(r.PathValue("p")))
}

func (s *server) handleShutdown(w http.ResponseWriter, _ *http.Request) {
	done(w, s.backend.Shutdown())
}

func (s *server) handleSnapshot(w http.ResponseWriter, r *http.Request) {
	snapshot, err := s.backend.Snapshot(r.PathValue("p"))
	reply(w, complete(snapshot), err)
}

func (s *server) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	project := r.PathValue("p")
	first, err := s.backend.Snapshot(project)
	if err != nil {
		reply(w, nil, err)
		return
	}
	changes, stop := s.backend.Subscribe(project)
	defer stop()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	send := func(snapshot Snapshot) bool {
		data, err := json.Marshal(complete(snapshot))
		if err != nil {
			return true
		}
		if _, err := fmt.Fprintf(w, "event: snapshot\ndata: %s\n\n", data); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}
	if !send(first) {
		return
	}
	tick := time.NewTicker(keepAlive)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case snapshot, open := <-changes:
			if !open || !send(snapshot) {
				return
			}
		case <-tick.C:
			if _, err := fmt.Fprint(w, ": keepalive\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func (s *server) handleNewSession(w http.ResponseWriter, r *http.Request) {
	var body struct{ Name, Path, Agent string }
	if !readBody(w, r, &body) {
		return
	}
	session, err := s.backend.NewSession(r.PathValue("p"), body.Name, body.Path, body.Agent)
	reply(w, session, err)
}

func (s *server) handleStart(w http.ResponseWriter, r *http.Request) {
	done(w, s.backend.Start(r.PathValue("p"), r.PathValue("s")))
}

func (s *server) handleStop(w http.ResponseWriter, r *http.Request) {
	done(w, s.backend.Stop(r.PathValue("p"), r.PathValue("s")))
}

func (s *server) handleRename(w http.ResponseWriter, r *http.Request) {
	var body struct{ Name string }
	if !readBody(w, r, &body) {
		return
	}
	done(w, s.backend.Rename(r.PathValue("p"), r.PathValue("s"), body.Name))
}

func (s *server) handleNewTab(w http.ResponseWriter, r *http.Request) {
	var body struct{ Agent, Name string }
	if !readBody(w, r, &body) {
		return
	}
	tab, err := s.backend.NewTab(r.PathValue("p"), r.PathValue("s"), body.Agent, body.Name)
	reply(w, tab, err)
}

func (s *server) handleCloseTab(w http.ResponseWriter, r *http.Request) {
	index, ok := tabIndex(w, r)
	if ok {
		done(w, s.backend.CloseTab(r.PathValue("p"), r.PathValue("s"), index))
	}
}

func (s *server) handleAttach(w http.ResponseWriter, r *http.Request) {
	index, ok := tabIndex(w, r)
	if !ok {
		return
	}
	attach, err := s.backend.Attach(r.PathValue("p"), r.PathValue("s"), index)
	reply(w, attach, err)
}

func (s *server) handleSessionColor(w http.ResponseWriter, r *http.Request) {
	var body Colors
	if readBody(w, r, &body) {
		done(w, s.backend.SetSessionColor(r.PathValue("p"), r.PathValue("s"), body))
	}
}

func (s *server) handleFavorite(w http.ResponseWriter, r *http.Request) {
	var body struct{ Favorite bool }
	if readBody(w, r, &body) {
		done(w, s.backend.SetFavorite(r.PathValue("p"), r.PathValue("s"), body.Favorite))
	}
}

func (s *server) handleSetGroup(w http.ResponseWriter, r *http.Request) {
	var body struct {
		GroupID string `json:"groupId"`
	}
	if readBody(w, r, &body) {
		done(w, s.backend.SetGroup(r.PathValue("p"), r.PathValue("s"), body.GroupID))
	}
}

func (s *server) handleGroupColor(w http.ResponseWriter, r *http.Request) {
	var body Colors
	if readBody(w, r, &body) {
		done(w, s.backend.SetGroupColor(r.PathValue("p"), r.PathValue("g"), body))
	}
}

func (s *server) handleGroupCollapsed(w http.ResponseWriter, r *http.Request) {
	var body struct{ Collapsed bool }
	if readBody(w, r, &body) {
		done(w, s.backend.SetGroupCollapsed(r.PathValue("p"), r.PathValue("g"), body.Collapsed))
	}
}

func (s *server) handleRenameTab(w http.ResponseWriter, r *http.Request) {
	index, ok := tabIndex(w, r)
	var body struct{ Name string }
	if ok && readBody(w, r, &body) {
		done(w, s.backend.RenameTab(r.PathValue("p"), r.PathValue("s"), index, body.Name))
	}
}

func (s *server) handleTabColor(w http.ResponseWriter, r *http.Request) {
	index, ok := tabIndex(w, r)
	var body struct {
		TextColor string `json:"textColor"`
		BgColor   string `json:"bgColor"`
	}
	if ok && readBody(w, r, &body) {
		done(w, s.backend.SetTabColor(r.PathValue("p"), r.PathValue("s"), index, body.TextColor, body.BgColor))
	}
}

func tabIndex(w http.ResponseWriter, r *http.Request) (int, bool) {
	index, err := strconv.Atoi(r.PathValue("i"))
	if err != nil || index < 0 {
		writeError(w, http.StatusBadRequest, ErrNoSuchTab.Error())
		return 0, false
	}
	return index, true
}

func readBody(w http.ResponseWriter, r *http.Request, into any) bool {
	return readBodyUpTo(w, r, 64<<10, http.StatusBadRequest, into)
}

// readBodyUpTo decodes a body of at most limit bytes; a longer one is refused with
// tooLong.
func readBodyUpTo(w http.ResponseWriter, r *http.Request, limit int64, tooLong int, into any) bool {
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit)).Decode(into)
	if err == nil {
		return true
	}
	var over *http.MaxBytesError
	if tooLong != http.StatusBadRequest && errors.As(err, &over) {
		writeError(w, tooLong, "the request is too large")
		return false
	}
	writeError(w, http.StatusBadRequest, "bad request body")
	return false
}

// complete gives lists as empty rather than null: the client reads "no groups", not
// "no answer".
func complete(s Snapshot) Snapshot {
	s.Groups = nonNil(s.Groups)
	s.Sessions = nonNil(s.Sessions)
	for i := range s.Sessions {
		s.Sessions[i].Tabs = nonNil(s.Sessions[i].Tabs)
	}
	return s
}

func nonNil[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}

func reply(w http.ResponseWriter, value any, err error) {
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, value)
}

func done(w http.ResponseWriter, err error) {
	if err != nil {
		writeFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// failures are the errors a client is told in a word it knows, with their status.
var failures = []struct {
	err    error
	status int
}{
	{ErrOwnedByDesktop, http.StatusConflict},
	{ErrNotOpen, http.StatusConflict},
	{ErrNoSuchProject, http.StatusNotFound},
	{ErrNotHeadless, http.StatusForbidden},
	{ErrChanged, http.StatusConflict},
	{ErrNoSuchTab, http.StatusBadRequest},
}

func writeFailure(w http.ResponseWriter, err error) {
	for _, known := range failures {
		if errors.Is(err, known.err) {
			writeError(w, known.status, known.err.Error())
			return
		}
	}
	var refusal Refusal
	if errors.As(err, &refusal) {
		writeError(w, refusal.Status, refusal.Message)
		return
	}
	writeError(w, http.StatusInternalServerError, err.Error())
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
