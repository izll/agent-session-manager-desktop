package ideapi

import (
	"context"

	"github.com/izll/agent-session-manager-desktop/core/view"
	"github.com/izll/agent-session-manager-desktop/session"
)

// What the app knows about the sessions beyond the list itself: where their git
// stands, what waits on GitHub, what a restart interrupted, what was said in them and
// what it cost. All but a few marks (AddInsight) is asked for when it is shown: the
// snapshot goes out every second and must stay cheap.

// TabRef names a tab in a question about several.
type TabRef struct {
	SessionID string
	Index     int
}

// TabGit is the git state of the folder a tab is in.
type TabGit struct {
	SessionID string `json:"sessionId"`
	Index     int    `json:"index"`
	// Path is the tab's working directory, where its shell has gone to.
	Path string `json:"path"`
	// OnServer: the tab runs on a server, and nothing else is said of it. What lies
	// under the same path here is another checkout.
	OnServer   bool `json:"onServer"`
	Repository bool `json:"repository"`
	// Branch is "detached@<hash>" without one.
	Branch string `json:"branch"`
	// Upstream is "" for a branch that has none; Ahead and Behind are then 0.
	Upstream string `json:"upstream"`
	Ahead    int    `json:"ahead"`
	Behind   int    `json:"behind"`
	// Unpushed counts the commits on no remote branch, a branch never pushed included.
	// It says something only when UnpushedKnown does.
	Unpushed      int  `json:"unpushed"`
	UnpushedKnown bool `json:"unpushedKnown"`
}

// GitHubNumbers are open pull requests and issues, counted as the app's settings say.
type GitHubNumbers struct {
	PullRequests int `json:"pullRequests"`
	Issues       int `json:"issues"`
	// ReviewRequests is 0 when the settings hide them.
	ReviewRequests int `json:"reviewRequests"`
}

// GitHubTab is one tab's repository and its numbers.
type GitHubTab struct {
	Index int    `json:"index"`
	Repo  string `json:"repo"`
	GitHubNumbers
}

// GitHubSession is what the session list shows of one session.
type GitHubSession struct {
	SessionID string `json:"sessionId"`
	// Mode is where the numbers go: "tabs" each tab's own row, "session" the
	// session's.
	Mode string `json:"mode"`
	// Total is every repository of the tabs counted once.
	Total GitHubNumbers `json:"total"`
	Tabs  []GitHubTab   `json:"tabs"`
}

// GitHubOpen are the numbers of the sessions that have any to show.
type GitHubOpen struct {
	// Off: the settings hide the counts, and nothing was asked.
	Off bool `json:"off"`
	// HighlightIssues: open issues are to stand out.
	HighlightIssues bool            `json:"highlightIssues"`
	Sessions        []GitHubSession `json:"sessions"`
}

// TabUpdate is an agent's own notice that a newer version waits.
type TabUpdate struct {
	Kind string `json:"kind"` // available, installed-restart
	// Blocking: the agent does nothing until the notice is answered.
	Blocking bool `json:"blocking"`
	// Current, Version and Command are "" when the notice does not name them.
	Current string `json:"current"`
	Version string `json:"version"`
	Command string `json:"command"`
}

// Duplicate is one Claude conversation open in several places at once, which write over
// each other in its one history.
type Duplicate struct {
	ConversationID string `json:"conversationId"`
	// Places names each of them; "" is a Claude running outside the app.
	Places []string       `json:"places"`
	Tabs   []DuplicateTab `json:"tabs"`
}

// DuplicateTab is one of the places that is a tab of this project.
type DuplicateTab struct {
	SessionID string `json:"sessionId"`
	Index     int    `json:"index"`
	// Place is this tab's own entry in Places.
	Place int `json:"place"`
}

// InterruptedSession is one that was running when the machine, or the multiplexer,
// went away.
type InterruptedSession struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Path  string `json:"path"`
	Agent string `json:"agent"`
	Color string `json:"color"`
	// Server is "" for this computer.
	Server string `json:"server"`
	// Agents are those of the tabs that would come back, each once.
	Agents []string `json:"agents"`
	// ReopenTabs of TotalTabs come back running, the others stopped.
	ReopenTabs int `json:"reopenTabs"`
	TotalTabs  int `json:"totalTabs"`
}

// InterruptedWork is what can be picked up again.
type InterruptedWork struct {
	// Mode is the app's setting: "ask", "auto" (the window reopens them by itself) or
	// "off", which offers none.
	Mode     string               `json:"mode"`
	Sessions []InterruptedSession `json:"sessions"`
}

// Reopened is how one session's reopening went.
type Reopened struct {
	ID    string `json:"id"`
	OK    bool   `json:"ok"`
	Error string `json:"error"`
}

// How a search hit is opened.
const (
	// OpenTab: the conversation, or the terminal, is in that tab now.
	OpenTab = "tab"
	// OpenResume: that tab can be restarted on the conversation.
	OpenResume = "resume"
	// OpenNote: it is in that tab's note, or the session's.
	OpenNote = "note"
	// OpenNothing: no tab has it; there is its text.
	OpenNothing = ""
)

// What a search hit is.
const (
	HitConversation = "conversation"
	HitTerminal     = "terminal"
	HitNote         = "note"
)

// SearchHit is one place the text was found.
type SearchHit struct {
	// ID is what its text is asked for with, until the histories are read again.
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Agent   string `json:"agent"`
	Snippet string `json:"snippet"`
	// At is RFC 3339, "" when not known.
	At string `json:"at"`
	// Path is the folder it was said in, "" for a note.
	Path string `json:"path"`
	// ConversationID is "" when the history does not say.
	ConversationID string `json:"conversationId"`
	// Open says what SessionID and Index are. Without it they are "" and -1.
	Open      string `json:"open"`
	SessionID string `json:"sessionId"`
	// Index is SessionNotes for a session's own note.
	Index int `json:"index"`
	// PageID and PageTitle are the note's page.
	PageID    string `json:"pageId"`
	PageTitle string `json:"pageTitle"`
}

// SearchResults are the hits: notes first, then the newest first.
type SearchResults struct {
	Hits []SearchHit `json:"hits"`
	// Truncated: more was found than is answered.
	Truncated bool `json:"truncated"`
}

// SearchQuery is what is looked for.
type SearchQuery struct {
	Text string
	// Fresh reads the histories again first, rather than search them as they were
	// when they were last read.
	Fresh bool
	Limit int
}

// SearchText is the whole text a hit is in.
type SearchText struct {
	Text string `json:"text"`
	// Partial: the conversation is too long to send, or gone, and this is the one
	// message the text was found in.
	Partial bool `json:"partial"`
}

// TokenSums are tokens used. What is new — what a share is a share of — is Input,
// Output and CacheWrite; cache reads are the whole conversation again at every turn.
type TokenSums struct {
	Input      int64 `json:"input"`
	Output     int64 `json:"output"`
	CacheRead  int64 `json:"cacheRead"`
	CacheWrite int64 `json:"cacheWrite"`
	Responses  int64 `json:"responses"`
	// Subagent is the part of what is new that subagents used.
	Subagent int64 `json:"subagent"`
}

// New is what the lists are ordered by.
func (s TokenSums) New() int64 { return s.Input + s.Output + s.CacheWrite }

// TokenSession is a session's use, of any project — or, without a SessionID, that of a
// folder where agents ran outside the app.
type TokenSession struct {
	SessionID string `json:"sessionId"`
	Name      string `json:"name"`
	// ProjectID is "" outside the app.
	ProjectID   string `json:"projectId"`
	ProjectName string `json:"projectName"`
	// Machine is one of the report's machines.
	Machine       string   `json:"machine"`
	Folder        string   `json:"folder"`
	Agents        []string `json:"agents"`
	Models        []string `json:"models"`
	Conversations int      `json:"conversations"`
	LastAt        string   `json:"lastAt"`
	TokenSums
}

// TokenProject is a project's use; the one without an ID is everything outside the app.
type TokenProject struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	TokenSums
}

// TokenModel is a model's use. Model is "" when the log does not name it.
type TokenModel struct {
	Model string `json:"model"`
	TokenSums
}

// TokenMachine is a machine whose logs are read, and how fresh its numbers are.
type TokenMachine struct {
	ID string `json:"id"`
	// Name is "" for this computer.
	Name  string `json:"name"`
	Local bool   `json:"local"`
	// Enabled: it is counted. One switched off in the app has no numbers.
	Enabled    bool   `json:"enabled"`
	LastScanAt string `json:"lastScanAt"`
	Error      string `json:"error"`
	TokenSums
}

// TokenReport is the tokens used over some days, each list the largest first.
type TokenReport struct {
	// Days is as asked, today included; 0 is everything recorded.
	Days int `json:"days"`
	// Scanning: the logs are being read now, and the numbers still grow.
	Scanning bool           `json:"scanning"`
	Total    TokenSums      `json:"total"`
	Sessions []TokenSession `json:"sessions"`
	// SessionCount is how many there are; Sessions holds the largest.
	SessionCount int            `json:"sessionCount"`
	Projects     []TokenProject `json:"projects"`
	Models       []TokenModel   `json:"models"`
	Machines     []TokenMachine `json:"machines"`
}

// ActivityTimes is how long agents were seen doing what.
type ActivityTimes struct {
	BusyMs    int64 `json:"busyMs"`
	WaitingMs int64 `json:"waitingMs"`
	IdleMs    int64 `json:"idleMs"`
}

// ActivityTotals are the times, with how long was looked and how often an agent began
// to wait for the user.
type ActivityTotals struct {
	ActivityTimes
	ObservedMs    int64 `json:"observedMs"`
	WaitingEvents int64 `json:"waitingEvents"`
}

// ActivityDay is one day, "2026-12-03".
type ActivityDay struct {
	Date string `json:"date"`
	ActivityTimes
}

// ActivityAgent is one agent's part; SharePercent is of all the busy time.
type ActivityAgent struct {
	Agent string `json:"agent"`
	ActivityTotals
	SharePercent float64 `json:"sharePercent"`
}

// ActivitySession is one session's part. It may have been deleted since.
type ActivitySession struct {
	SessionID string   `json:"sessionId"`
	Name      string   `json:"name"`
	Agents    []string `json:"agents"`
	ActivityTotals
}

// ActivityReport is a project's activity over some days, as far as the app was running
// to see it.
type ActivityReport struct {
	Days          int            `json:"days"`
	RecordingFrom string         `json:"recordingFrom"`
	UpdatedAt     string         `json:"updatedAt"`
	Total         ActivityTotals `json:"total"`
	BusyPercent   float64        `json:"busyPercent"`
	// Series has every day, the oldest first.
	Series []ActivityDay   `json:"series"`
	Agents []ActivityAgent `json:"agents"`
	// Sessions are the ten busiest.
	Sessions []ActivitySession `json:"sessions"`
}

// InsightBackend answers the questions above. Those that can take long end with the
// request's context.
type InsightBackend interface {
	// GitStates leaves out a tab that is gone, or whose git did not answer in time.
	GitStates(ctx context.Context, project string, tabs []TabRef) ([]TabGit, error)
	// GitHubOpen takes the sessions wanted; none is every one.
	GitHubOpen(ctx context.Context, project string, sessions []string) (GitHubOpen, error)
	Duplicates(project string) ([]Duplicate, error)
	Interrupted(project string) (InterruptedWork, error)
	// ReopenInterrupted starts them one after another; one failing does not stop the
	// rest.
	ReopenInterrupted(project string, sessions []string) ([]Reopened, error)
	// DismissInterrupted: they are not offered again until they have run again.
	DismissInterrupted(project string, sessions []string) error
	Search(ctx context.Context, project string, query SearchQuery) (SearchResults, error)
	SearchText(ctx context.Context, project, hit string) (SearchText, error)
	TokenReport(ctx context.Context, days int) (TokenReport, error)
	// RefreshTokens starts reading the logs, on servers too, and does not wait for it.
	RefreshTokens() error
	ActivityReport(project string, days int) (ActivityReport, error)
}

// AddInsight adds to a snapshot what the app's list marks on a session: an agent's
// update notice and a resumed conversation, where the settings show them, and the name
// of the server it runs on. serverName is asked for servers only, once for each.
func AddInsight(s *Snapshot, instances []*session.Instance, u view.SidebarUpdate, settings *session.Settings, serverName func(serverID string) string) {
	if settings == nil {
		settings = &session.Settings{}
	}
	byID := make(map[string]*session.Instance, len(instances))
	for _, inst := range instances {
		byID[inst.ID] = inst
	}
	names := map[string]string{"": ""}
	nameOf := func(id string) string {
		name, known := names[id]
		if !known {
			name = serverName(id)
			names[id] = name
		}
		return name
	}
	for i := range s.Sessions {
		out := &s.Sessions[i]
		inst := byID[out.ID]
		if inst == nil {
			continue
		}
		out.Server = nameOf(inst.ServerID)
		out.Resumed = settings.ShowResumeBadge && inst.ResumeSessionID != ""
		for t := range out.Tabs {
			tab := &out.Tabs[t]
			tab.Server = nameOf(inst.ServerForWindow(tab.Index))
			if settings.ShowUpdateBadge && tab.State != "stopped" {
				tab.Update = updateOf(u.TabStatuses[out.ID], tab.Index)
			}
		}
	}
}

func updateOf(read []view.TabStatusInfo, index int) *TabUpdate {
	for _, status := range read {
		if status.WindowIdx == index && status.Update != nil {
			n := status.Update
			return &TabUpdate{Kind: string(n.Kind), Blocking: n.Blocking, Current: n.Current, Version: n.Version, Command: n.Command}
		}
	}
	return nil
}
