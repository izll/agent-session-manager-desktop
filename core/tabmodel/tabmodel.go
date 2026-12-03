// Package tabmodel tells which model, and which reasoning effort, a tab's agent
// is using, for a status bar.
//
// Claude Code and Codex name the model of every answer in their conversation logs, so
// the tab's model is the last thing its log says about it: the last answer's model, or
// a /model switch logged after it — Claude logs "Set model to `Opus 5.5`" the moment it
// is chosen, before any answer uses it. A spawned agent's answers are in the same log,
// often on another model, and are not the tab's.
//
// The conversation is the one the tab's live process is on: after /resume that is not
// the one stored with the tab. Claude's own record of its processes says which; the
// stored one is the fallback. Only tabs on this computer: a server's logs are there.
//
// It lives outside the desktop app so a headless daemon reads the same answer
// from the same logs, with the same caches.
package tabmodel

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/izll/agent-session-manager-desktop/session"
	"github.com/izll/agent-session-manager-desktop/tokenusage"
)

// Model is a tab's model, as far as its log tells.
type Model struct {
	// Model is the model's id ("claude-opus-5-5"), or the name a /model switch gave
	// ("Opus 5.5"); empty when the log names none, or there is no log to read.
	Model string `json:"model"`
	// Switched: chosen with /model since the last answer.
	Switched bool `json:"switched"`
	// At is when, as the log has it (RFC 3339).
	At string `json:"at"`
	// Conversation is the log's conversation id.
	Conversation string `json:"conversation"`
	// Effort is the reasoning effort ("low" … "max", "auto"): the last answer's, or
	// one set since with /effort. Empty where the log does not say.
	Effort string `json:"effort"`
}

// LogTail is how much of a log's end is read: the last answer is near it.
const LogTail = 1 << 20

// ForTab reads the model of one tab's agent from this machine's logs. A tab
// that is not there, or whose logs cannot be found, has the zero Model.
func ForTab(storage *session.Storage, sessionID string, windowIdx int) Model {
	inst, err := storage.GetInstance(sessionID)
	if err != nil {
		return Model{}
	}
	roots, err := tokenusage.DefaultRoots()
	if err != nil {
		return Model{}
	}
	return ForInstance(inst, windowIdx, roots)
}

// ForInstance is ForTab for a session already loaded, with the log
// directories given.
func ForInstance(inst *session.Instance, windowIdx int, roots tokenusage.Roots) Model {
	agent, stored, ok := tabAgent(inst, windowIdx)
	if !ok || inst.ServerForWindow(windowIdx) != "" {
		return Model{}
	}
	switch agent {
	case session.AgentClaude:
		conversation := liveConversationOfTab(inst, windowIdx, filepath.Join(roots.Claude, "sessions"))
		if conversation == "" {
			conversation = stored
		}
		return readTabModel(findClaudeLog(roots.Claude, conversation), conversation, latestClaudeModel)
	case session.AgentCodex:
		model := Model{Conversation: stored}
		if path := findCodexLog(roots.Codex, stored); path != "" {
			model = readCodexModel(path)
			model.Conversation = stored
		}
		return model
	}
	return Model{}
}

// tabAgent gives a tab's agent and stored conversation; false for a tab that is not there.
func tabAgent(inst *session.Instance, windowIdx int) (session.AgentType, string, bool) {
	if record := inst.GetFollowedWindowRecord(windowIdx); record != nil {
		agent := record.Agent
		if agent == "" {
			agent = inst.Agent
		}
		return agent, record.ResumeSessionID, true
	}
	if windowIdx == inst.GetMainWindowIndex() {
		return inst.Agent, inst.ResumeSessionID, true
	}
	return "", "", false
}

func readTabModel(path, conversation string, latest func([]byte) (Model, bool)) Model {
	if path == "" {
		return Model{Conversation: conversation}
	}
	tail, err := readTail(path, LogTail)
	if err != nil {
		return Model{Conversation: conversation}
	}
	model, _ := latest(tail)
	model.Conversation = conversation
	return model
}

// readTail reads up to limit bytes from a file's end, starting at a whole line.
func readTail(path string, limit int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	start := int64(0)
	if info.Size() > limit {
		start = info.Size() - limit
	}
	if _, err := file.Seek(start, io.SeekStart); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(file, limit))
	if err != nil {
		return nil, err
	}
	if start > 0 {
		if cut := bytes.IndexByte(data, '\n'); cut >= 0 {
			data = data[cut+1:]
		}
	}
	return data, nil
}

// eachLineBackwards hands the log's lines to visit from the last, until it says stop.
func eachLineBackwards(log []byte, visit func([]byte) bool) {
	for end := len(log); end > 0; {
		start := bytes.LastIndexByte(log[:end], '\n')
		line := bytes.TrimSpace(log[start+1 : end])
		end = start
		if start < 0 {
			end = 0
		}
		if len(line) > 0 && !visit(line) {
			return
		}
	}
}

// latestClaudeModel is the last word on the model, and on the effort, in a Claude
// conversation log. An answer settles both — it names its model and the effort it was
// made with; a /model or /effort since settles its own.
func latestClaudeModel(log []byte) (Model, bool) {
	var found Model
	haveModel, haveEffort := false, false
	eachLineBackwards(log, func(line []byte) bool {
		if !bytes.Contains(line, []byte(`"model"`)) && !bytes.Contains(line, []byte("Set model to")) &&
			!bytes.Contains(line, []byte("ffort level")) {
			return true
		}
		var entry struct {
			Type        string `json:"type"`
			IsSidechain bool   `json:"isSidechain"`
			Timestamp   string `json:"timestamp"`
			Effort      string `json:"effort"`
			Message     struct {
				Model   string          `json:"model"`
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(line, &entry) != nil || entry.IsSidechain {
			return true
		}
		if entry.Type == "assistant" && entry.Message.Model != "" && entry.Message.Model != "<synthetic>" {
			if !haveModel {
				found.Model, found.At, haveModel = entry.Message.Model, entry.Timestamp, true
			}
			if !haveEffort {
				found.Effort, haveEffort = entry.Effort, true
			}
			return false
		}
		var content string
		if entry.Type == "user" && json.Unmarshal(entry.Message.Content, &content) == nil {
			if name, switched := switchedModelName(content); switched && !haveModel {
				found.Model, found.Switched, found.At, haveModel = name, true, entry.Timestamp, true
			}
			if effort, set := switchedEffort(content); set && !haveEffort {
				found.Effort, haveEffort = effort, true
			}
		}
		return !(haveModel && haveEffort)
	})
	return found, haveModel
}

// effortSwitch reads the effort /effort set, or reported, from its logged output:
// "Set effort level to max …", "Effort level set to auto", "Current effort level: max".
var effortSwitch = regexp.MustCompile(`(?:Set effort level to|Effort level set to|Current effort level:)\s+([A-Za-z]+)`)

func switchedEffort(content string) (string, bool) {
	match := effortSwitch.FindStringSubmatch(content)
	if match == nil {
		return "", false
	}
	return strings.ToLower(match[1]), true
}

// terminalCodes are the bold and colour codes some versions log names with.
var terminalCodes = regexp.MustCompile("\x1b\\[[0-9;]*m")

// switchedModelName reads the model a /model command set, from its logged output:
// "Set model to `Opus 5.5` and saved as your default…".
func switchedModelName(content string) (string, bool) {
	content = terminalCodes.ReplaceAllString(content, "")
	const marker = "Set model to "
	at := strings.Index(content, marker)
	if at < 0 {
		return "", false
	}
	rest := content[at+len(marker):]
	if strings.HasPrefix(rest, "`") {
		if end := strings.Index(rest[1:], "`"); end >= 0 {
			return rest[1 : end+1], true
		}
	}
	for _, stop := range []string{" and saved", "<", "\n"} {
		if end := strings.Index(rest, stop); end >= 0 {
			rest = rest[:end]
		}
	}
	rest = strings.TrimSpace(rest)
	return rest, rest != ""
}

// latestCodexModel is the model of the last turn in a Codex rollout.
func latestCodexModel(log []byte) (Model, bool) {
	var found Model
	ok := false
	eachLineBackwards(log, func(line []byte) bool {
		if !bytes.Contains(line, []byte(`"model"`)) {
			return true
		}
		var entry struct {
			Timestamp string `json:"timestamp"`
			Payload   struct {
				Model  string `json:"model"`
				Effort string `json:"effort"`
			} `json:"payload"`
		}
		if json.Unmarshal(line, &entry) != nil || entry.Payload.Model == "" {
			return true
		}
		found, ok = Model{Model: entry.Payload.Model, At: entry.Timestamp, Effort: entry.Payload.Effort}, true
		return false
	})
	return found, ok
}

// Where a conversation's log is: a directory walk the first time, then remembered.
var modelLogPaths sync.Map // conversation id → path

func findClaudeLog(root, conversation string) string {
	if conversation == "" || strings.ContainsAny(conversation, `/\`) {
		return ""
	}
	return rememberedLog("claude:"+conversation, func() string {
		matches, _ := filepath.Glob(filepath.Join(root, "projects", "*", conversation+".jsonl"))
		if len(matches) == 0 {
			return ""
		}
		return matches[0]
	})
}

func findCodexLog(root, conversation string) string {
	if conversation == "" || strings.ContainsAny(conversation, `/\`) {
		return ""
	}
	return rememberedLog("codex:"+conversation, func() string {
		for _, dir := range []string{"sessions", "archived_sessions"} {
			for _, pattern := range []string{
				filepath.Join(root, dir, "*", "*", "*", "rollout-*-"+conversation+".jsonl"),
				filepath.Join(root, dir, "rollout-*-"+conversation+".jsonl"),
			} {
				if matches, _ := filepath.Glob(pattern); len(matches) > 0 {
					return matches[0]
				}
			}
		}
		return ""
	})
}

// rememberedLog keeps a found path while the file is there; a miss is looked for again.
func rememberedLog(key string, find func() string) string {
	if known, ok := modelLogPaths.Load(key); ok {
		if _, err := os.Stat(known.(string)); err == nil {
			return known.(string)
		}
		modelLogPaths.Delete(key)
	}
	path := find()
	if path != "" {
		modelLogPaths.Store(key, path)
	}
	return path
}

// Codex names its model and effort only where a turn starts, and one turn can write
// megabytes after it, past any tail. So its log is read through once, and after that
// only what has been added since; the last turn's start found so far is kept.
type codexModelRead struct {
	offset int64
	model  Model
}

var codexModels sync.Map // path → codexModelRead

func readCodexModel(path string) Model {
	var kept codexModelRead
	if known, ok := codexModels.Load(path); ok {
		kept = known.(codexModelRead)
	}
	file, err := os.Open(path)
	if err != nil {
		return kept.model
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return kept.model
	}
	// Shorter than where it was left: another file under the name. Read it afresh.
	if info.Size() < kept.offset {
		kept = codexModelRead{}
	}
	if info.Size() == kept.offset {
		return kept.model
	}
	if _, err := file.Seek(kept.offset, io.SeekStart); err != nil {
		return kept.model
	}
	// Line by line, so a log of hundreds of megabytes is never held whole; only the
	// turns' starts are parsed.
	reader := bufio.NewReaderSize(file, 256<<10)
	for {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			// The last line not yet finished: read when it is.
			break
		}
		kept.offset += int64(len(line))
		if bytes.Contains(line, []byte(`"turn_context"`)) {
			if model, ok := latestCodexModel(line); ok {
				kept.model = model
			}
		}
	}
	codexModels.Store(path, kept)
	return kept.model
}
