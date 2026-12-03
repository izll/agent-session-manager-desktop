package main

import (
	"cmp"
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/izll/agent-session-manager-desktop/core/ideapi"
	"github.com/izll/agent-session-manager-desktop/session"
)

// The window's search over everything said, for the IDE: the agents' histories, the
// terminals' scrollback and the notes of the open project. The index is the app's own,
// read at the first search. What is added here is where a hit can be opened: the window
// opens notes only, and the IDE has the tabs at hand.

const (
	// ideHistoryFresh is how old a reading of the histories still counts as fresh. One
	// takes seconds with long histories.
	ideHistoryFresh = time.Minute
	// ideAppHits is how many hits of a kind the app looks for at most.
	ideAppHits = 200
)

var errIDEHitGone = ideapi.Refusal{Status: http.StatusNotFound, Message: "this hit is no longer known; search again"}

type ideSearch struct {
	turn  ideTurn
	texts ideTurn

	mu sync.Mutex
	// index and readAt tell how old the app's index is, as far as a search here saw
	// it made; the app itself does not say.
	index  *session.HistoryIndex
	readAt time.Time
}

// isFresh: the index was seen made, and not long ago. One the window made is of an
// unknown age.
func (s *ideSearch) isFresh(index *session.HistoryIndex, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.index == index && now.Sub(s.readAt) < ideHistoryFresh
}

func (s *ideSearch) saw(index *session.HistoryIndex, readAt time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.index, s.readAt = index, readAt
}

func (b *ideBackend) historyIndex() *session.HistoryIndex {
	b.app.historyMu.Lock()
	defer b.app.historyMu.Unlock()
	return b.app.historyIndex
}

func (b *ideBackend) Search(ctx context.Context, project string, query ideapi.SearchQuery) (ideapi.SearchResults, error) {
	if err := b.open(project); err != nil {
		return ideapi.SearchResults{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, ideSlowBudget)
	defer cancel()
	return inTurn(ctx, &b.insight.search.turn, func() (out ideapi.SearchResults, err error) {
		err = b.read(project, func() error {
			out, err = b.search(query)
			return err
		})
		if err != nil {
			return ideapi.SearchResults{}, err
		}
		return out, nil
	})
}

func (b *ideBackend) search(query ideapi.SearchQuery) (out ideapi.SearchResults, err error) {
	known, began := b.historyIndex(), time.Now()
	if query.Fresh && known != nil && !b.insight.search.isFresh(known, began) {
		if err := b.app.InitHistorySearch(); err != nil {
			return out, err
		}
	}
	found, err := b.app.GlobalSearch(query.Text)
	if err != nil {
		return out, err
	}
	index := b.historyIndex()
	if index != known {
		b.insight.search.saw(index, began)
	}
	out.Truncated = len(found) > query.Limit || len(found) >= ideAppHits
	found = found[:min(len(found), query.Limit)]
	if len(found) == 0 {
		return out, nil
	}
	instances, _, err := b.app.storage.LoadAll()
	if err != nil {
		return out, err
	}
	tabs := newTabFinder(instances)
	for _, one := range found {
		if one.Kind == historyKindNote {
			out.Hits = append(out.Hits, tabs.noteHit(one))
		} else {
			out.Hits = append(out.Hits, tabs.historyHit(one, index))
		}
	}
	return out, nil
}

// tabFinder tells which tab a hit is opened in.
type tabFinder struct {
	instances []*session.Instance
	// mains keeps the sessions' main windows, which the multiplexer is asked for.
	mains map[string]int
}

func newTabFinder(instances []*session.Instance) *tabFinder {
	return &tabFinder{instances: instances, mains: map[string]int{}}
}

func (f *tabFinder) main(inst *session.Instance) int {
	index, known := f.mains[inst.ID]
	if !known {
		index = inst.GetMainWindowIndex()
		f.mains[inst.ID] = index
	}
	return index
}

// nowhere is a hit no tab is known for.
func nowhere(hit ideapi.SearchHit) ideapi.SearchHit {
	hit.Open, hit.SessionID, hit.Index = ideapi.OpenNothing, "", -1
	return hit
}

func (f *tabFinder) noteHit(found HistoryEntryInfo) ideapi.SearchHit {
	hit := nowhere(ideapi.SearchHit{ID: found.ID, Kind: ideapi.HitNote, Snippet: found.Content,
		PageID: found.PageID, PageTitle: found.PageTitle})
	// The project's own note is no session's, and the IDE has no place for it.
	if found.NoteScope == string(session.NoteScopeProject) {
		return hit
	}
	hit.Open, hit.SessionID, hit.Index = ideapi.OpenNote, found.SessionID, ideapi.SessionNotes
	if found.NoteScope != string(session.NoteScopeTab) {
		return hit
	}
	hit.Index = found.WindowIdx
	if found.TabID == session.MainTabID {
		for _, inst := range f.instances {
			if inst.ID == found.SessionID {
				hit.Index = f.main(inst)
				return hit
			}
		}
		return nowhere(hit)
	}
	return hit
}

func (f *tabFinder) historyHit(found HistoryEntryInfo, index *session.HistoryIndex) ideapi.SearchHit {
	hit := nowhere(ideapi.SearchHit{ID: found.ID, Kind: ideapi.HitConversation, Agent: found.Agent, Snippet: found.Content})
	if found.Agent == string(session.AgentTerminal) {
		hit.Kind = ideapi.HitTerminal
	} else {
		hit.ConversationID = found.SessionID
	}
	if index == nil {
		return hit
	}
	// Its folder and its time, which the window does not show.
	entry, ok := index.GetEntry(found.ID)
	if !ok {
		return hit
	}
	hit.Path = entry.Path
	// Aider keeps no times; what stands there is when it was read.
	if entry.Agent != session.AgentAider {
		hit.At = ideTime(entry.Timestamp)
	}
	if hit.Kind == ideapi.HitTerminal {
		return f.terminal(hit, entry)
	}
	return f.conversation(hit, entry)
}

// terminal finds the tab a scrollback was read from. The index keeps the session's
// folder and conversation but not the tab, so it is named only when there is just one
// it can be.
func (f *tabFinder) terminal(hit ideapi.SearchHit, entry session.HistoryEntry) ideapi.SearchHit {
	matches := 0
	for _, inst := range f.instances {
		if inst.Path != entry.Path || inst.ResumeSessionID != entry.SessionID {
			continue
		}
		for _, fw := range inst.FollowedWindows {
			if fw.Agent == session.AgentTerminal && !fw.Stopped {
				matches++
				hit.Open, hit.SessionID, hit.Index = ideapi.OpenTab, inst.ID, fw.Index
			}
		}
	}
	if matches != 1 {
		return nowhere(hit)
	}
	return hit
}

// conversation finds the tab that is on it, or else one that can be restarted on it:
// of the same agent, in the folder the agent keeps it for. The histories are this
// computer's, so tabs on servers are not looked at.
func (f *tabFinder) conversation(hit ideapi.SearchHit, entry session.HistoryEntry) ideapi.SearchHit {
	if entry.SessionID == "" {
		return hit
	}
	resumable := session.AgentConfigs[entry.Agent].SupportsResume && session.IsSafeResumeID(entry.SessionID)
	for _, inst := range f.instances {
		type tab struct {
			agent  session.AgentType
			resume string
			server string
			index  func() int
		}
		tabs := []tab{{inst.Agent, inst.ResumeSessionID, inst.ServerID, func() int { return f.main(inst) }}}
		for _, fw := range inst.FollowedWindows {
			tabs = append(tabs, tab{cmp.Or(fw.Agent, inst.Agent), fw.ResumeSessionID, fw.RunsOn(inst.ServerID), func() int { return fw.Index }})
		}
		for _, t := range tabs {
			if t.agent != entry.Agent || t.server != "" {
				continue
			}
			if t.resume == entry.SessionID {
				hit.Open, hit.SessionID, hit.Index = ideapi.OpenTab, inst.ID, t.index()
				return hit
			}
			if hit.Open == ideapi.OpenNothing && resumable && keptFor(entry, inst.Path) && inst.UsesSessionDirectory(t.index()) {
				hit.Open, hit.SessionID, hit.Index = ideapi.OpenResume, inst.ID, t.index()
			}
		}
	}
	return hit
}

// keptFor tells whether the agent finds the conversation when it is started in folder.
// Claude Code goes by the name of the directory the history is in; the folder a
// conversation says it was in can be one below.
func keptFor(entry session.HistoryEntry, folder string) bool {
	if entry.Agent != session.AgentClaude {
		return entry.Path == folder
	}
	name := "-" + strings.TrimPrefix(strings.ReplaceAll(folder, "/", "-"), "-")
	return filepath.Base(filepath.Dir(entry.SessionFile)) == name
}

// SearchText is the window's preview. Where that has none — a terminal, an agent whose
// history is one list, a conversation too long to show or deleted since — it is what
// the index holds of the hit.
func (b *ideBackend) SearchText(ctx context.Context, project, id string) (ideapi.SearchText, error) {
	if err := b.open(project); err != nil {
		return ideapi.SearchText{}, err
	}
	return inTurn(ctx, &b.insight.search.texts, func() (out ideapi.SearchText, err error) {
		err = b.read(project, func() error {
			out, err = b.searchText(id)
			return err
		})
		if err != nil {
			return ideapi.SearchText{}, err
		}
		return out, nil
	})
}

func (b *ideBackend) searchText(id string) (out ideapi.SearchText, err error) {
	if session.IsNoteResultID(id) {
		sources, err := b.app.storage.LoadNoteSources()
		if err != nil {
			return out, err
		}
		if _, ok := session.FindNote(sources, id); !ok {
			return out, errIDEHitGone
		}
		out.Text, err = b.app.GetHistoryPreview(id)
		return out, err
	}
	index := b.historyIndex()
	if index == nil {
		return out, errIDEHitGone
	}
	entry, ok := index.GetEntry(id)
	if !ok {
		return out, errIDEHitGone
	}
	out.Text, err = b.app.GetHistoryPreview(id)
	if err != nil || out.Text == "" {
		return ideapi.SearchText{Text: entry.Content, Partial: err != nil}, nil
	}
	return out, nil
}
