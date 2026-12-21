// Package tabmodel tells which model, and which reasoning effort, a tab's agent
// is using, for a status bar.
//
// Claude Code, Codex and Gemini CLI name the model of every answer in their
// conversation logs, and Cursor in its chat's store, so
// the tab's model is the last thing its log says about it: the last answer's model, or
// a /model switch logged after it — Claude logs "Set model to `Opus 5.5`" the moment it
// is chosen, before any answer uses it. A spawned agent's answers are in the same log,
// often on another model, and are not the tab's.
//
// The conversation is the one the tab's live process is on: after /resume that is not
// the one stored with the tab. Claude's own record of its processes says which; the
// stored one is the fallback. Only tabs on this computer: a server's logs are there.
//
// Gemini logs no effort. Cursor's is the end of its model's name
// ("gpt-5.6-sol-medium"), and is shown apart from it.
//
// It lives outside the desktop app so a headless daemon reads the same answer
// from the same logs, with the same caches.
package tabmodel

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/izll/agent-session-manager-desktop/session"
	"github.com/izll/agent-session-manager-desktop/tokenusage"

	_ "modernc.org/sqlite"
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
	case session.AgentGemini:
		model := Model{Conversation: stored}
		if path := findGeminiChat(otherAgentDirs().Gemini, stored); path != "" {
			model = readGeminiModel(path)
			model.Conversation = stored
		}
		return model
	case session.AgentCursor:
		model := Model{Conversation: stored}
		if path := findCursorStore(otherAgentDirs().Cursor, stored); path != "" {
			model = readCursorModel(path)
			model.Conversation = stored
		}
		return model
	}
	return Model{}
}

// agentDirs are where Gemini CLI and Cursor keep their chats, which the token
// counter's Roots do not cover.
type agentDirs struct {
	Gemini string // ~/.gemini
	Cursor string // ~/.cursor
}

// otherAgentDirs gives this machine's agentDirs; replaced in tests.
var otherAgentDirs = func() agentDirs {
	home, err := os.UserHomeDir()
	if err != nil {
		return agentDirs{}
	}
	return agentDirs{Gemini: filepath.Join(home, ".gemini"), Cursor: filepath.Join(home, ".cursor")}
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

// fileStamp tells whether a file has changed since it was last read.
type fileStamp struct {
	size    int64
	modTime time.Time
}

func stampOf(path string) (fileStamp, bool) {
	info, err := os.Stat(path)
	if err != nil {
		return fileStamp{}, false
	}
	return fileStamp{size: info.Size(), modTime: info.ModTime()}, true
}

// readModel is a model read from a file, kept until the file (or files) change.
type readModel struct {
	stamps [2]fileStamp
	model  Model
}

// --- Gemini CLI ---

// Gemini keeps a chat in ~/.gemini/tmp/<project>/chats/session-<time>-<id[:8]>.json,
// or .jsonl since 2026-09. One chat can have several files (one a run); the
// newest whose sessionId is the tab's is the one going on.

// geminiWideTail is how far back an answer is looked for in a .jsonl when the
// usual tail has none: a "$set" of the message list is one line, and can be long.
const geminiWideTail = 16 << 20

// geminiChatLimit is the largest old-style whole-file chat read: it is one JSON
// document, read whole.
const geminiChatLimit = 16 << 20

var geminiSessionIDField = regexp.MustCompile(`"sessionId"\s*:\s*"([^"]+)"`)

var geminiChatIDs sync.Map // path → sessionId: a chat file's id does not change

func findGeminiChat(root, conversation string) string {
	if root == "" || len(conversation) < 8 || !session.IsSafeResumeID(conversation) {
		return ""
	}
	prefix := conversation[:8]
	var matches []string
	for _, ext := range []string{".json", ".jsonl"} {
		found, _ := filepath.Glob(filepath.Join(root, "tmp", "*", "chats", "session-*-"+prefix+ext))
		matches = append(matches, found...)
	}
	type candidate struct {
		path    string
		modTime time.Time
	}
	candidates := make([]candidate, 0, len(matches))
	for _, path := range matches {
		if stamp, ok := stampOf(path); ok {
			candidates = append(candidates, candidate{path, stamp.modTime})
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].modTime.After(candidates[j].modTime) })
	for _, c := range candidates {
		if geminiChatID(c.path) == conversation {
			return c.path
		}
	}
	return ""
}

// geminiChatID is the sessionId near a chat file's start: the first line of a
// .jsonl, the first field of a .json.
func geminiChatID(path string) string {
	if known, ok := geminiChatIDs.Load(path); ok {
		return known.(string)
	}
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	head, err := io.ReadAll(io.LimitReader(file, 64<<10))
	if err != nil {
		return ""
	}
	match := geminiSessionIDField.FindSubmatch(head)
	if match == nil {
		return ""
	}
	id := string(match[1])
	geminiChatIDs.Store(path, id)
	return id
}

var geminiModels sync.Map // path → readModel

// readGeminiModel reads the model of a Gemini chat's last answer, again only when
// the file has changed.
func readGeminiModel(path string) Model {
	stamp, ok := stampOf(path)
	if !ok {
		return Model{}
	}
	if known, ok := geminiModels.Load(path); ok && known.(readModel).stamps[0] == stamp {
		return known.(readModel).model
	}
	var model Model
	if strings.HasSuffix(path, ".jsonl") {
		model = readGeminiJSONLModel(path, stamp.size)
	} else if stamp.size <= geminiChatLimit {
		if data, err := os.ReadFile(path); err == nil {
			model, _ = latestGeminiModelInChat(data)
		}
	}
	geminiModels.Store(path, readModel{stamps: [2]fileStamp{stamp}, model: model})
	return model
}

func readGeminiJSONLModel(path string, size int64) Model {
	for _, limit := range []int64{LogTail, geminiWideTail} {
		tail, err := readTail(path, limit)
		if err != nil {
			return Model{}
		}
		if model, ok := latestGeminiModel(tail); ok {
			return model
		}
		if size <= limit {
			break
		}
	}
	return Model{}
}

// geminiMessage is what a Gemini message says of its model.
type geminiMessage struct {
	Type      string `json:"type"`
	Model     string `json:"model"`
	Timestamp string `json:"timestamp"`
}

// lastGeminiAnswer is the last of messages that is an answer naming its model.
// A patch's update need not repeat the type: one with a model is an answer's.
func lastGeminiAnswer(messages []geminiMessage) (Model, bool) {
	for i := len(messages) - 1; i >= 0; i-- {
		m := messages[i]
		if m.Model != "" && (m.Type == "gemini" || m.Type == "") {
			return Model{Model: m.Model, At: m.Timestamp}, true
		}
	}
	return Model{}, false
}

// latestGeminiModel is the model of the last answer in a Gemini .jsonl: a message
// written whole, one in a "$set" of the message list, or a "$patch" update to one.
func latestGeminiModel(log []byte) (Model, bool) {
	var found Model
	ok := false
	eachLineBackwards(log, func(line []byte) bool {
		if !bytes.Contains(line, []byte(`"model"`)) {
			return true
		}
		var entry struct {
			geminiMessage
			Messages []geminiMessage `json:"messages"`
			Set      struct {
				Messages []geminiMessage `json:"messages"`
			} `json:"$set"`
			Patch struct {
				Updates []geminiMessage `json:"updates"`
			} `json:"$patch"`
		}
		if json.Unmarshal(line, &entry) != nil {
			return true
		}
		if entry.Type == "gemini" && entry.Model != "" {
			found, ok = Model{Model: entry.Model, At: entry.Timestamp}, true
			return false
		}
		for _, messages := range [][]geminiMessage{entry.Patch.Updates, entry.Set.Messages, entry.Messages} {
			if found, ok = lastGeminiAnswer(messages); ok {
				return false
			}
		}
		return true
	})
	return found, ok
}

// latestGeminiModelInChat is the model of the last answer in an old-style
// session-*.json, one document with the messages in it.
func latestGeminiModelInChat(data []byte) (Model, bool) {
	var chat struct {
		Messages []geminiMessage `json:"messages"`
	}
	if json.Unmarshal(data, &chat) != nil {
		return Model{}, false
	}
	return lastGeminiAnswer(chat.Messages)
}

// --- Cursor ---

// Cursor keeps a chat in ~/.cursor/chats/<md5 of the project>/<chatId>/store.db,
// a SQLite database cursor-agent holds open while it runs. Its "blobs" are the
// messages, without a time: the newest is the highest row. An answer's parts name
// their model (providerOptions.cursor.modelName); the chat's metadata names the
// model last chosen, "default" being auto.

// cursorStoreTimeout bounds one read of a store: never a wait on cursor-agent.
const cursorStoreTimeout = 2 * time.Second

// cursorRowsScanned is how many of the newest blobs are looked through for an answer.
const cursorRowsScanned = 400

var cursorModelNameField = regexp.MustCompile(`"modelName"\s*:\s*"([^"]+)"`)

// cursorEffort is the effort on the end of a Cursor model's name.
var cursorEffort = regexp.MustCompile(`^(.+)-(minimal|low|medium|high|xhigh|max)$`)

// cursorModelAndEffort parts a Cursor model name from the effort on its end:
// "claude-opus-5-thinking-high" is "claude-opus-5-thinking" at "high".
func cursorModelAndEffort(name string) (model, effort string) {
	if name == "default" {
		return "auto", ""
	}
	if match := cursorEffort.FindStringSubmatch(name); match != nil {
		return match[1], match[2]
	}
	return name, ""
}

func findCursorStore(root, chatID string) string {
	if root == "" || chatID == "" || !session.IsSafeResumeID(chatID) {
		return ""
	}
	return rememberedLog("cursor:"+chatID, func() string {
		matches, _ := filepath.Glob(filepath.Join(root, "chats", "*", chatID, "store.db"))
		if len(matches) == 0 {
			return ""
		}
		return matches[0]
	})
}

// readOnlyStoreDSN opens a store so that it cannot be written: the "file:" form,
// without which mode=ro is taken for part of the name, and query_only besides.
func readOnlyStoreDSN(path string) string {
	clean := filepath.ToSlash(filepath.Clean(path))
	if !strings.HasPrefix(clean, "/") {
		clean = "/" + clean // a Windows drive letter follows the third slash
	}
	return "file://" + (&url.URL{Path: clean}).EscapedPath() +
		"?mode=ro&_pragma=query_only(1)&_pragma=busy_timeout(200)"
}

var cursorModels sync.Map // path → readModel

// readCursorModel reads a Cursor chat's model, again only when its store (or the
// write-ahead log beside it) has changed. Any failure is no model.
func readCursorModel(path string) Model {
	stamp, ok := stampOf(path)
	if !ok {
		return Model{}
	}
	walStamp, _ := stampOf(path + "-wal")
	stamps := [2]fileStamp{stamp, walStamp}
	if known, ok := cursorModels.Load(path); ok && known.(readModel).stamps == stamps {
		return known.(readModel).model
	}
	name := latestCursorModelName(path)
	var model Model
	if name != "" {
		model.Model, model.Effort = cursorModelAndEffort(name)
	}
	cursorModels.Store(path, readModel{stamps: stamps, model: model})
	return model
}

// latestCursorModelName is the model of the store's last answer, or else the one
// its metadata says was last used.
func latestCursorModelName(path string) string {
	db, err := sql.Open("sqlite", readOnlyStoreDSN(path))
	if err != nil {
		return ""
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), cursorStoreTimeout)
	defer cancel()
	if name := lastCursorAnswerModel(ctx, db); name != "" {
		return name
	}
	return cursorLastUsedModel(ctx, db)
}

func lastCursorAnswerModel(ctx context.Context, db *sql.DB) string {
	rows, err := db.QueryContext(ctx, `SELECT data FROM blobs ORDER BY rowid DESC LIMIT ?`, cursorRowsScanned)
	if err != nil {
		return ""
	}
	defer rows.Close()
	for rows.Next() {
		var data []byte
		if rows.Scan(&data) != nil {
			return ""
		}
		// Only the JSON messages: the others are binary, and quote parts of them.
		if len(data) == 0 || data[0] != '{' || !bytes.Contains(data, []byte(`"modelName"`)) {
			continue
		}
		if names := cursorModelNameField.FindAllSubmatch(data, -1); len(names) > 0 {
			return string(names[len(names)-1][1])
		}
	}
	return ""
}

// cursorLastUsedModel reads lastUsedModel from the chat's metadata, which Cursor
// stores as hex-encoded JSON (plain JSON accepted too).
func cursorLastUsedModel(ctx context.Context, db *sql.DB) string {
	rows, err := db.QueryContext(ctx, `SELECT value FROM meta`)
	if err != nil {
		return ""
	}
	defer rows.Close()
	for rows.Next() {
		var value string
		if rows.Scan(&value) != nil {
			return ""
		}
		data := []byte(strings.TrimSpace(value))
		if len(data) > 0 && data[0] != '{' {
			if decoded, err := hex.DecodeString(string(data)); err == nil {
				data = decoded
			}
		}
		var meta struct {
			LastUsedModel string `json:"lastUsedModel"`
		}
		if json.Unmarshal(data, &meta) == nil && meta.LastUsedModel != "" {
			return meta.LastUsedModel
		}
	}
	return ""
}
