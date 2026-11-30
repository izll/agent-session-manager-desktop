package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"asmgr-desktop/session"
	"asmgr-desktop/tokenusage"
)

// Which model a tab's agent uses, for the status bar.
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

// TabModel is a tab's model, as far as its log tells.
type TabModel struct {
	// Model is the model's id ("claude-opus-5-5"), or the name a /model switch gave
	// ("Opus 5.5"); empty when the log names none, or there is no log to read.
	Model string `json:"model"`
	// Switched: chosen with /model since the last answer.
	Switched bool `json:"switched"`
	// At is when, as the log has it (RFC 3339).
	At string `json:"at"`
	// Conversation is the log's conversation id.
	Conversation string `json:"conversation"`
}

// modelLogTail is how much of a log's end is read: the last answer is near it.
const modelLogTail = 1 << 20

// GetTabModel reads the model of one tab's agent.
func (a *App) GetTabModel(sessionID string, windowIdx int) TabModel {
	inst, err := a.storage.GetInstance(sessionID)
	if err != nil {
		return TabModel{}
	}
	agent, stored, ok := tabAgent(inst, windowIdx)
	if !ok || inst.ServerForWindow(windowIdx) != "" {
		return TabModel{}
	}
	roots, err := tokenusage.DefaultRoots()
	if err != nil {
		return TabModel{}
	}
	switch agent {
	case session.AgentClaude:
		conversation := liveConversationOfTab(inst, windowIdx, filepath.Join(roots.Claude, "sessions"))
		if conversation == "" {
			conversation = stored
		}
		return readTabModel(findClaudeLog(roots.Claude, conversation), conversation, latestClaudeModel)
	case session.AgentCodex:
		return readTabModel(findCodexLog(roots.Codex, stored), stored, latestCodexModel)
	}
	return TabModel{}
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

func readTabModel(path, conversation string, latest func([]byte) (TabModel, bool)) TabModel {
	if path == "" {
		return TabModel{Conversation: conversation}
	}
	tail, err := readTail(path, modelLogTail)
	if err != nil {
		return TabModel{Conversation: conversation}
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

// latestClaudeModel is the last word on the model in a Claude conversation log.
func latestClaudeModel(log []byte) (TabModel, bool) {
	var found TabModel
	ok := false
	eachLineBackwards(log, func(line []byte) bool {
		if !bytes.Contains(line, []byte(`"model"`)) && !bytes.Contains(line, []byte("Set model to")) {
			return true
		}
		var entry struct {
			Type        string `json:"type"`
			IsSidechain bool   `json:"isSidechain"`
			Timestamp   string `json:"timestamp"`
			Message     struct {
				Model   string          `json:"model"`
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(line, &entry) != nil || entry.IsSidechain {
			return true
		}
		if entry.Type == "assistant" && entry.Message.Model != "" && entry.Message.Model != "<synthetic>" {
			found, ok = TabModel{Model: entry.Message.Model, At: entry.Timestamp}, true
			return false
		}
		var content string
		if entry.Type == "user" && json.Unmarshal(entry.Message.Content, &content) == nil {
			if name, switched := switchedModelName(content); switched {
				found, ok = TabModel{Model: name, Switched: true, At: entry.Timestamp}, true
				return false
			}
		}
		return true
	})
	return found, ok
}

// switchedModelName reads the model a /model command set, from its logged output:
// "Set model to `Opus 5.5` and saved as your default…".
func switchedModelName(content string) (string, bool) {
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
func latestCodexModel(log []byte) (TabModel, bool) {
	var found TabModel
	ok := false
	eachLineBackwards(log, func(line []byte) bool {
		if !bytes.Contains(line, []byte(`"model"`)) {
			return true
		}
		var entry struct {
			Timestamp string `json:"timestamp"`
			Payload   struct {
				Model string `json:"model"`
			} `json:"payload"`
		}
		if json.Unmarshal(line, &entry) != nil || entry.Payload.Model == "" {
			return true
		}
		found, ok = TabModel{Model: entry.Payload.Model, At: entry.Timestamp}, true
		return false
	})
	return found, ok
}

// conversationOfPane is the conversation of the Claude process running under a pane.
func conversationOfPane(panePID int, processes []claudeProcess, parent map[int]int) string {
	for _, process := range processes {
		for at, steps := process.pid, 0; at > 1 && steps < 64; at, steps = parent[at], steps+1 {
			if at == panePID {
				return process.conversationID
			}
		}
	}
	return ""
}

// liveConversationOfTab asks which conversation the tab's Claude process is on now.
func liveConversationOfTab(inst *session.Instance, windowIdx int, sessionsDir string) string {
	processes := liveClaudeProcesses(sessionsDir, processStillOriginal)
	if len(processes) == 0 {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), session.TmuxCommandTimeout)
	defer cancel()
	// With the window's index: a window that is gone is answered for by another.
	output, err := session.TmuxCommandContext(ctx, "display-message", "-p",
		"-t", inst.TmuxSessionName()+":"+strconv.Itoa(windowIdx), "#{window_index} #{pane_pid}").Output()
	if err != nil {
		return ""
	}
	fields := strings.Fields(string(output))
	if len(fields) != 2 || fields[0] != strconv.Itoa(windowIdx) {
		return ""
	}
	panePID, err := strconv.Atoi(fields[1])
	if err != nil {
		return ""
	}
	table, err := session.CommandContext(ctx, "ps", "-A", "-o", "pid=,ppid=").Output()
	if err != nil {
		return ""
	}
	return conversationOfPane(panePID, processes, parseParents(string(table)))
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

// normalStatusModelDisplay keeps the setting to what the status bar knows; anything
// else is the default, highlighted, stored as empty.
func normalStatusModelDisplay(mode string) string {
	switch mode {
	case "plain", "off":
		return mode
	}
	return ""
}
