package statusweep

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/izll/agent-session-manager-desktop/session"
)

// ClaudeConversationID says which conversation the Claude process in a tmux
// window is on, empty when it cannot tell. It bounds the external process probes
// and lets the sweep stop before project and terminal teardown.
func ClaudeConversationID(ctx context.Context, tmuxSession string, windowIdx int) string {
	// Get the PID of the process in the tmux pane
	target := fmt.Sprintf("%s:%d", tmuxSession, windowIdx)
	commandCtx, cancel := context.WithTimeout(ctx, session.TmuxCommandTimeout)
	livePID, alive := session.LivePanePIDContext(commandCtx, target)
	cancel()
	if !alive {
		return ""
	}
	panePID := strconv.Itoa(livePID)

	// Look at the pane's own process first, then its children.
	//
	// The pane process is USUALLY the agent itself: a tab runs the agent
	// directly, so tmux reports its pid, and the children are the MCP servers it
	// spawned. Checking only children — which this did — therefore inspected
	// every MCP server and never the agent. It went unnoticed because the id it
	// was looking for is one we put on the command line ourselves at launch, so
	// the value was already known; what it could never see was the user moving
	// the tab to a different conversation.
	//
	// Children still matter: a tab whose command is a shell wrapper has the
	// agent one level down.
	pids := []string{panePID}
	commandCtx, cancel = context.WithTimeout(ctx, session.TmuxCommandTimeout)
	childOut, childErr := session.CommandContext(commandCtx, "pgrep", "-P", panePID).Output()
	cancel()
	if childErr == nil {
		pids = append(pids, strings.Fields(string(childOut))...)
	}
	candidatePIDs := pids

	// Ask Claude which conversation it is on, before falling back to reading the
	// arguments it was started with.
	//
	// Those arguments are fixed at launch. Running /resume inside a session
	// switches the same process to another conversation without restarting it,
	// so from then on argv names the conversation the user moved AWAY from —
	// which is what got resumed on restart, or nothing at all when the session
	// was started from the picker with no id on the command line.
	if id := session.ClaudeSessionIDForPIDs(candidatePIDs); id != "" {
		return id
	}

	// Check each child process for --resume or --session-id flag
	for _, pidStr := range candidatePIDs {
		cmdline, err := os.ReadFile(fmt.Sprintf("/proc/%s/cmdline", pidStr))
		if err != nil {
			continue
		}
		// cmdline is null-separated
		args := strings.Split(string(cmdline), "\x00")
		for i, arg := range args {
			if (arg == "--resume" || arg == "--session-id") && i+1 < len(args) && args[i+1] != "" {
				candidate := args[i+1]
				// This value comes from the argv of a process running INSIDE
				// the agent's pane — it is not trusted input. Reject anything
				// that isn't a safe ID shape so a hostile agent can't smuggle
				// shell metacharacters into a later respawn-pane command.
				if !session.IsSafeResumeID(candidate) {
					log.Printf("[getClaudeSessionIDFromTmux] PID %s %s value rejected (unsafe shape)", pidStr, arg)
					continue
				}
				log.Printf("[getClaudeSessionIDFromTmux] found a session ID from PID %s (flag %s)", pidStr, arg)
				return candidate
			}
		}
	}

	return ""
}

// captureResumeIDs records which conversation each tab of an agent that never
// puts it on the command line is on. Only the owner calls it: it writes.
func (s *Sweeper) captureResumeIDs(ctx context.Context, projectID string, inst *session.Instance) {
	if inst.NeedsCodexResumeCapture() {
		if _, err := s.Storage.CaptureCodexResumeIDsForProjectContext(ctx, projectID, inst.ID); err != nil {
			log.Printf("[SidebarPoll] failed to capture Codex session IDs for session=%s: %v", inst.ID, err)
		}
	}
	// Cursor is read the same way and for the same reason: its chat id is
	// never on the command line, so the only place it exists is the store
	// the running process holds open.
	if inst.NeedsCursorResumeCapture() {
		if _, err := s.Storage.CaptureCursorResumeIDsForProjectContext(ctx, projectID, inst.ID); err != nil {
			log.Printf("[SidebarPoll] failed to capture Cursor chat IDs for session=%s: %v", inst.ID, err)
		}
	}
	// Antigravity the same way: the presence lock is the only live record
	// of which conversation a pane is on.
	if inst.NeedsAntigravityResumeCapture() {
		if _, err := s.Storage.CaptureAntigravityResumeIDsForProjectContext(ctx, projectID, inst.ID); err != nil {
			log.Printf("[SidebarPoll] failed to capture Antigravity conversation IDs for session=%s: %v", inst.ID, err)
		}
	}
}

// followConversations auto-detects which conversation the Claude and Gemini
// tabs are on, so that resume works correctly after an app or machine restart,
// and saves what changed when this process may write. It reports whether a
// change was saved.
func (s *Sweeper) followConversations(ctx context.Context, projectID string, inst *session.Instance, states map[int]session.TabState, mayPersist bool) bool {
	needSave := false
	// Detected on every poll, not only while nothing is recorded: /resume
	// inside a session moves it to another conversation, and stopping at the
	// first answer left us pointing at the one the user had left behind.
	// Detection reads Claude's own record of what each process is on, so a
	// value that disagrees is the stale one; finding nothing changes nothing.
	if inst.Agent == session.AgentClaude && s.Readings.conversationCheckDue(tabReadingKey(inst.ID, 0), states, 0, time.Now()) {
		if sid := ClaudeConversationID(ctx, inst.TmuxSessionName(), 0); sid != "" && sid != inst.ResumeSessionID {
			log.Printf("[SidebarPoll] refreshed conversation ID for session=%s", inst.ID)
			inst.ResumeSessionID = sid
			needSave = true
		}
	}

	// Auto-detect Claude session ID for followed windows (tabs)
	for idx := range inst.FollowedWindows {
		fw := &inst.FollowedWindows[idx]
		// Only for tabs on this computer.
		//
		// The lookup asks the local multiplexer for a pane pid and then
		// reads that process's command line. For a tab on a server the
		// index belongs to another machine's multiplexer, and tmux answers
		// for whatever pane it does have — so the LOCAL session's
		// conversation id was written onto every remote tab, which then
		// tried to resume a conversation that does not exist there and
		// came up with "no conversation found".
		if fw.Agent == session.AgentClaude && fw.RunsOn(inst.ServerID) == "" &&
			s.Readings.conversationCheckDue(tabReadingKey(inst.ID, fw.Index), states, fw.Index, time.Now()) {
			if sid := ClaudeConversationID(ctx, inst.TmuxSessionName(), fw.Index); sid != "" && sid != fw.ResumeSessionID {
				log.Printf("[SidebarPoll] refreshed Claude conversation ID for tab=%s/%d", inst.ID, fw.Index)
				fw.ResumeSessionID = sid
				needSave = true
			}
		}
	}

	// Auto-detect Gemini session ID from filesystem
	// Gemini creates session files at ~/.gemini/tmp/<hash>/chats/session-*.json on startup
	// Collect already-assigned Gemini IDs to avoid giving the same ID to multiple tabs
	var geminiExcludeIDs []string
	if inst.Agent == session.AgentGemini && inst.ResumeSessionID != "" {
		geminiExcludeIDs = append(geminiExcludeIDs, inst.ResumeSessionID)
	}
	for _, fw := range inst.FollowedWindows {
		if fw.Agent == session.AgentGemini && fw.ResumeSessionID != "" {
			geminiExcludeIDs = append(geminiExcludeIDs, fw.ResumeSessionID)
		}
	}

	if inst.ResumeSessionID == "" && inst.Agent == session.AgentGemini {
		if sid := session.DetectGeminiSessionID(inst.Path, geminiExcludeIDs...); sid != "" {
			inst.ResumeSessionID = sid
			geminiExcludeIDs = append(geminiExcludeIDs, sid)
			needSave = true
			log.Printf("[SidebarPoll] auto-detected Gemini conversation ID for session=%s", inst.ID)
		}
	}

	// Auto-detect Gemini session ID for followed windows (tabs)
	for idx := range inst.FollowedWindows {
		fw := &inst.FollowedWindows[idx]
		if fw.ResumeSessionID == "" && fw.Agent == session.AgentGemini {
			if sid := session.DetectGeminiSessionID(inst.Path, geminiExcludeIDs...); sid != "" {
				fw.ResumeSessionID = sid
				geminiExcludeIDs = append(geminiExcludeIDs, sid)
				needSave = true
				log.Printf("[SidebarPoll] auto-detected Gemini conversation ID for tab=%s/%d", inst.ID, fw.Index)
			}
		}
	}

	if !mayPersist || !needSave {
		return false
	}
	if err := s.Storage.MergeResumeSessionIDsForProject(projectID, inst); err != nil {
		log.Printf("[SidebarPoll] failed to save auto-detected session IDs for session=%s: %v", inst.ID, err)
		return false
	}
	return true
}
