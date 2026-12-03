package ideapi

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	// MaxGitTabs is how many tabs one question about git takes: what a list shows at
	// once, not a whole project.
	MaxGitTabs = 64
	// maxNamedSessions bounds a list of sessions in a request.
	maxNamedSessions = 500
	// maxSearchBytes is what the app's own search takes.
	maxSearchBytes = 1024
	// defaultHits and maxHits are how many hits a search answers.
	defaultHits = 50
	maxHits     = 200
	// maxTokenDays is ten years: further back nothing was recorded.
	maxTokenDays = 3660
)

// activityDays are the periods the app keeps its activity statistics for.
var activityDays = []int{7, 30, 90}

func (s *server) insightRoutes(mux *http.ServeMux) {
	const project = "/v1/projects/{p}"
	mux.HandleFunc("GET "+project+"/git", s.handleGitStates)
	mux.HandleFunc("GET "+project+"/github", s.handleGitHubOpen)
	mux.HandleFunc("GET "+project+"/duplicates", s.handleDuplicates)
	mux.HandleFunc("GET "+project+"/interrupted", s.handleInterrupted)
	mux.HandleFunc("POST "+project+"/interrupted/reopen", s.handleReopenInterrupted)
	mux.HandleFunc("POST "+project+"/interrupted/dismiss", s.handleDismissInterrupted)
	mux.HandleFunc("GET "+project+"/search", s.handleSearch)
	mux.HandleFunc("GET "+project+"/search/text", s.handleSearchText)
	mux.HandleFunc("GET "+project+"/activity", s.handleActivity)
	mux.HandleFunc("GET /v1/tokens", s.handleTokens)
	mux.HandleFunc("POST /v1/tokens/refresh", s.handleRefreshTokens)
}

// tabRefs reads ?tab=<session>:<index>, once for each tab. The index is what follows
// the last colon.
func tabRefs(values []string) ([]TabRef, error) {
	var refs []TabRef
	for _, value := range values {
		at := strings.LastIndex(value, ":")
		if at <= 0 {
			return nil, BadRequest("a tab is named <session>:<index>")
		}
		index, err := strconv.Atoi(value[at+1:])
		if err != nil || index < 0 {
			return nil, BadRequest("a tab is named <session>:<index>")
		}
		if ref := (TabRef{SessionID: value[:at], Index: index}); !slices.Contains(refs, ref) {
			refs = append(refs, ref)
		}
		if len(refs) > MaxGitTabs {
			return nil, BadRequest(fmt.Sprintf("at most %d tabs can be asked about at once", MaxGitTabs))
		}
	}
	if len(refs) == 0 {
		return nil, BadRequest("which tabs is not said")
	}
	return refs, nil
}

func (s *server) handleGitStates(w http.ResponseWriter, r *http.Request) {
	refs, err := tabRefs(r.URL.Query()["tab"])
	if err != nil {
		writeFailure(w, err)
		return
	}
	states, err := s.backend.GitStates(r.Context(), r.PathValue("p"), refs)
	reply(w, nonNil(states), err)
}

func (s *server) handleGitHubOpen(w http.ResponseWriter, r *http.Request) {
	sessions := r.URL.Query()["session"]
	if len(sessions) > maxNamedSessions {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("at most %d sessions can be named", maxNamedSessions))
		return
	}
	open, err := s.backend.GitHubOpen(r.Context(), r.PathValue("p"), sessions)
	open.Sessions = nonNil(open.Sessions)
	for i := range open.Sessions {
		open.Sessions[i].Tabs = nonNil(open.Sessions[i].Tabs)
	}
	reply(w, open, err)
}

func (s *server) handleDuplicates(w http.ResponseWriter, r *http.Request) {
	duplicates, err := s.backend.Duplicates(r.PathValue("p"))
	for i := range duplicates {
		duplicates[i].Places = nonNil(duplicates[i].Places)
		duplicates[i].Tabs = nonNil(duplicates[i].Tabs)
	}
	reply(w, nonNil(duplicates), err)
}

func (s *server) handleInterrupted(w http.ResponseWriter, r *http.Request) {
	work, err := s.backend.Interrupted(r.PathValue("p"))
	work.Sessions = nonNil(work.Sessions)
	for i := range work.Sessions {
		work.Sessions[i].Agents = nonNil(work.Sessions[i].Agents)
	}
	reply(w, work, err)
}

// namedSessions reads {sessions: [id…]}, each once: a session named twice would be
// reopened and then reported as no longer there to reopen.
func namedSessions(w http.ResponseWriter, r *http.Request) ([]string, bool) {
	var body struct{ Sessions []string }
	if !readBody(w, r, &body) {
		return nil, false
	}
	var ids []string
	for _, id := range body.Sessions {
		if id != "" && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 || len(ids) > maxNamedSessions {
		writeError(w, http.StatusBadRequest, "bad request body")
		return nil, false
	}
	return ids, true
}

func (s *server) handleReopenInterrupted(w http.ResponseWriter, r *http.Request) {
	if ids, ok := namedSessions(w, r); ok {
		reopened, err := s.backend.ReopenInterrupted(r.PathValue("p"), ids)
		reply(w, nonNil(reopened), err)
	}
}

func (s *server) handleDismissInterrupted(w http.ResponseWriter, r *http.Request) {
	if ids, ok := namedSessions(w, r); ok {
		done(w, s.backend.DismissInterrupted(r.PathValue("p"), ids))
	}
}

// number reads a query parameter, with what it is when left out and the range it may
// be in.
func number(r *http.Request, name string, unsaid, least, most int) (int, error) {
	value := r.URL.Query().Get(name)
	if value == "" {
		return unsaid, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < least || n > most {
		return 0, BadRequest(fmt.Sprintf("%s is a number from %d to %d", name, least, most))
	}
	return n, nil
}

func (s *server) handleSearch(w http.ResponseWriter, r *http.Request) {
	text := strings.TrimSpace(r.URL.Query().Get("q"))
	limit, err := number(r, "limit", defaultHits, 1, maxHits)
	switch {
	case err != nil:
	case text == "" || !utf8.ValidString(text):
		err = BadRequest("there is no text to look for")
	case len(text) > maxSearchBytes:
		err = BadRequest("the text to look for is too long")
	}
	if err != nil {
		writeFailure(w, err)
		return
	}
	fresh := r.URL.Query().Get("fresh") == "true"
	results, err := s.backend.Search(r.Context(), r.PathValue("p"), SearchQuery{Text: text, Fresh: fresh, Limit: limit})
	results.Hits = nonNil(results.Hits)
	reply(w, results, err)
}

func (s *server) handleSearchText(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "which hit is not said")
		return
	}
	text, err := s.backend.SearchText(r.Context(), r.PathValue("p"), id)
	reply(w, text, err)
}

func (s *server) handleActivity(w http.ResponseWriter, r *http.Request) {
	days, err := number(r, "days", activityDays[0], 0, maxTokenDays)
	if err == nil && !slices.Contains(activityDays, days) {
		err = BadRequest("days is 7, 30 or 90")
	}
	if err != nil {
		writeFailure(w, err)
		return
	}
	report, err := s.backend.ActivityReport(r.PathValue("p"), days)
	report.Series = nonNil(report.Series)
	report.Agents = nonNil(report.Agents)
	report.Sessions = nonNil(report.Sessions)
	reply(w, report, err)
}

func (s *server) handleTokens(w http.ResponseWriter, r *http.Request) {
	days, err := number(r, "days", 7, 0, maxTokenDays)
	if err != nil {
		writeFailure(w, err)
		return
	}
	report, err := s.backend.TokenReport(r.Context(), days)
	report.Sessions = nonNil(report.Sessions)
	report.Projects = nonNil(report.Projects)
	report.Models = nonNil(report.Models)
	report.Machines = nonNil(report.Machines)
	reply(w, report, err)
}

func (s *server) handleRefreshTokens(w http.ResponseWriter, _ *http.Request) {
	done(w, s.backend.RefreshTokens())
}
