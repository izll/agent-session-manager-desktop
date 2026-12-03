package tabmodel

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/izll/agent-session-manager-desktop/session"
)

// Claude Code writes ~/.claude/sessions/<pid>.json for each process it runs, naming
// the conversation the process is on now, /resume included. That record is what
// says which conversation a tab is on, and, read across every process, which
// conversation is open twice.

// ClaudeProcess is one running Claude Code process and the conversation it is on.
type ClaudeProcess struct {
	PID            int
	ConversationID string
}

// LiveClaudeProcesses reads the session records whose process is still the one that
// wrote them. A record outlives its process, and the number can be handed to another
// one since: where the system says when a process started, that has to match too.
func LiveClaudeProcesses(dir string, alive func(pid int, procStart string) bool) []ClaudeProcess {
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	var live []ClaudeProcess
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		var record struct {
			PID       int    `json:"pid"`
			SessionID string `json:"sessionId"`
			ProcStart string `json:"procStart"`
		}
		if json.Unmarshal(data, &record) != nil || record.PID <= 0 || record.SessionID == "" {
			continue
		}
		if alive(record.PID, record.ProcStart) {
			live = append(live, ClaudeProcess{record.PID, record.SessionID})
		}
	}
	return live
}

// ProcessStillOriginal checks a pid, and on Linux its start time against the record's.
func ProcessStillOriginal(pid int, procStart string) bool {
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return runtime.GOOS != "linux" && session.ProcessAlive(pid)
	}
	if procStart == "" {
		return true
	}
	fields := strings.Fields(string(stat[strings.LastIndexByte(string(stat), ')')+1:]))
	return len(fields) > 19 && fields[19] == procStart
}

// ParseParents reads `ps -A -o pid=,ppid=` into each pid's parent.
func ParseParents(output string) map[int]int {
	parent := map[int]int{}
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		pid, err1 := strconv.Atoi(fields[0])
		ppid, err2 := strconv.Atoi(fields[1])
		if err1 == nil && err2 == nil {
			parent[pid] = ppid
		}
	}
	return parent
}

// conversationOfPane is the conversation of the Claude process running under a pane.
func conversationOfPane(panePID int, processes []ClaudeProcess, parent map[int]int) string {
	for _, process := range processes {
		for at, steps := process.PID, 0; at > 1 && steps < 64; at, steps = parent[at], steps+1 {
			if at == panePID {
				return process.ConversationID
			}
		}
	}
	return ""
}

// liveConversationOfTab asks which conversation the tab's Claude process is on now.
func liveConversationOfTab(inst *session.Instance, windowIdx int, sessionsDir string) string {
	processes := LiveClaudeProcesses(sessionsDir, ProcessStillOriginal)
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
	return conversationOfPane(panePID, processes, ParseParents(string(table)))
}
