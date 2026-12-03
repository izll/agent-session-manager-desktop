package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/izll/agent-session-manager-desktop/session"
)

// JSONRPCRequest represents a JSON-RPC 2.0 request
type JSONRPCRequest struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      int64       `json:"id"`
	Method  string      `json:"method"`
	Params  interface{} `json:"params,omitempty"`
}

// JSONRPCResponse represents a JSON-RPC 2.0 response
type JSONRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int64           `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *JSONRPCError   `json:"error,omitempty"`
}

// JSONRPCMessage represents any JSON-RPC 2.0 message (request, response, or notification)
type JSONRPCMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      *int64          `json:"id,omitempty"`     // nil for notifications
	Method  string          `json:"method,omitempty"` // empty for responses
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *JSONRPCError   `json:"error,omitempty"`
}

// JSONRPCError represents a JSON-RPC 2.0 error
type JSONRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func (e *JSONRPCError) Error() string {
	return fmt.Sprintf("JSON-RPC error %d: %s", e.Code, e.Message)
}

// Tool represents an MCP tool definition
type Tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

// ToolCallResult represents the result of a tool call
type ToolCallResult struct {
	Content []ContentBlock `json:"content"`
	IsError bool           `json:"isError,omitempty"`
}

// ContentBlock represents a content block in a tool result
type ContentBlock struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

// Client represents an MCP client that communicates with a server via stdio
type Client struct {
	cmd          *exec.Cmd
	stdin        io.WriteCloser
	stdout       io.ReadCloser
	stderr       io.ReadCloser
	scanner      *bufio.Scanner
	requestID    int64
	tools        []Tool
	stateMu      sync.Mutex // protects running state
	stdinMu      sync.Mutex // protects stdin writes
	responseChan map[int64]chan *JSONRPCResponse
	responseMu   sync.RWMutex
	running      bool
	runID        uint64
	projectRoot  string
	serverReady  chan struct{}
	readyOnce    sync.Once
	processDone  chan struct{}
	doneOnce     sync.Once
}

const maxMCPMessageSize = 16 * 1024 * 1024

// Keep runtime execution reproducible. Upgrades should be deliberate and
// validated with the MCP integration tests instead of silently following latest.
const taskMasterPackage = "task-master-ai@0.43.1"

// NewClient creates a new MCP client
// Uses Claude Code provider by default (no API key required)
func NewClient(projectRoot string) *Client {
	return &Client{
		projectRoot:  projectRoot,
		responseChan: make(map[int64]chan *JSONRPCResponse),
		serverReady:  make(chan struct{}),
	}
}

// Start starts the MCP server process
func (c *Client) Start() error {
	return c.StartContext(context.Background())
}

// StartContext starts the MCP server process and aborts every startup phase
// when ctx is cancelled. The process remains alive after a successful return;
// callers stop it through Stop.
func (c *Client) StartContext(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	c.stateMu.Lock()
	if c.running {
		c.stateMu.Unlock()
		return nil
	}
	if err := ctx.Err(); err != nil {
		c.stateMu.Unlock()
		return err
	}
	c.serverReady = make(chan struct{})
	c.readyOnce = sync.Once{}
	c.processDone = make(chan struct{})
	c.doneOnce = sync.Once{}
	c.runID++
	runID := c.runID

	// Start the task-master-ai MCP server via npx
	// Uses Claude Code provider by default - no API key required
	// The server is headless and lives as long as the app does, so on Windows
	// its console window would sit on screen for the whole session.
	c.cmd = session.CommandContext(ctx, "npx", "-y", taskMasterPackage)
	c.cmd.Env = append(os.Environ(),
		"TASK_MASTER_TOOLS=all",
		"TASK_MASTER_AI_PROVIDER=claude-code",
		"TASK_MASTER_AI_MODEL=sonnet",
	)

	if c.projectRoot != "" {
		c.cmd.Dir = c.projectRoot
	}

	var err error
	c.stdin, err = c.cmd.StdinPipe()
	if err != nil {
		c.stateMu.Unlock()
		return fmt.Errorf("failed to get stdin pipe: %w", err)
	}

	c.stdout, err = c.cmd.StdoutPipe()
	if err != nil {
		c.stateMu.Unlock()
		return fmt.Errorf("failed to get stdout pipe: %w", err)
	}

	c.stderr, err = c.cmd.StderrPipe()
	if err != nil {
		c.stateMu.Unlock()
		return fmt.Errorf("failed to get stderr pipe: %w", err)
	}

	if err := c.cmd.Start(); err != nil {
		c.stateMu.Unlock()
		return fmt.Errorf("failed to start MCP server: %w", err)
	}

	c.scanner = newMCPScanner(c.stdout)
	scanner := c.scanner
	stderr := c.stderr
	serverReady := c.serverReady
	processDone := c.processDone
	c.running = true
	c.stateMu.Unlock() // Release lock before starting goroutines

	// Start response reader goroutine - must start BEFORE waiting
	// This allows us to respond to server probes (ping, roots/list)
	go c.readResponses(runID, scanner)

	// Start stderr reader goroutine (for debugging)
	go c.readStderr(runID, stderr, serverReady)

	// Wait for the server to start up (or timeout after 30 seconds)
	// During this time, readResponses() handles any server probes
	fmt.Println("MCP: waiting for server to start...")
	select {
	case <-serverReady:
		fmt.Println("MCP: server is ready, initializing...")
	case <-processDone:
		return fmt.Errorf("MCP server stopped before initialization")
	case <-ctx.Done():
		_ = c.Stop()
		return ctx.Err()
	case <-time.After(30 * time.Second):
		fmt.Println("MCP: timeout waiting for server, trying to initialize anyway...")
	}

	// Initialize connection and list tools
	if err := c.initialize(ctx); err != nil {
		c.Stop()
		return fmt.Errorf("failed to initialize MCP connection: %w", err)
	}

	return nil
}

func newMCPScanner(reader io.Reader) *bufio.Scanner {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), maxMCPMessageSize)
	return scanner
}

// Stop stops the MCP server process
func (c *Client) Stop() error {
	c.stateMu.Lock()
	wasRunning := c.running
	c.running = false
	c.runID++ // make reader completion from this process stale
	stdin, stdout, stderr, cmd := c.stdin, c.stdout, c.stderr, c.cmd
	c.stdin, c.stdout, c.stderr, c.cmd = nil, nil, nil, nil
	c.doneOnce.Do(func() {
		if c.processDone != nil {
			close(c.processDone)
		}
	})
	c.stateMu.Unlock()

	if wasRunning {
		c.failPending(fmt.Errorf("MCP client stopped"))
	}
	c.closeProcess(stdin, stdout, stderr, cmd)
	return nil
}

func (c *Client) closeProcess(stdin io.WriteCloser, stdout, stderr io.ReadCloser, cmd *exec.Cmd) {
	// Closing the pipe first is intentional: a child that stopped reading can
	// leave a writer blocked while it holds stdinMu. Close wakes that writer;
	// the lock/unlock below is then only a barrier before the process is reaped.
	// Writers keep a local pipe snapshot, so clearing c.stdin under stateMu does
	// not create a nil dereference.
	if stdin != nil {
		_ = stdin.Close()
	}
	c.stdinMu.Lock()
	c.stdinMu.Unlock()
	if stdout != nil {
		_ = stdout.Close()
	}
	if stderr != nil {
		_ = stderr.Close()
	}

	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}
}

// IsRunning returns true if the MCP server is running
func (c *Client) IsRunning() bool {
	c.stateMu.Lock()
	defer c.stateMu.Unlock()
	return c.running
}

// readResponses reads JSON-RPC messages from the server (responses and requests)
func (c *Client) readResponses(runID uint64, scanner *bufio.Scanner) {
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}

		// Skip non-JSON lines (warnings, logs, etc.)
		trimmed := line
		for len(trimmed) > 0 && trimmed[0] == ' ' {
			trimmed = trimmed[1:]
		}
		if len(trimmed) == 0 || trimmed[0] != '{' {
			fmt.Printf("MCP stdout: non-JSON message (%d bytes)\n", len(line))
			continue
		}

		var msg JSONRPCMessage
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			fmt.Printf("MCP: failed to parse message: %v\n", err)
			continue
		}

		// Check if this is a server request (has method AND id)
		if msg.Method != "" && msg.ID != nil {
			c.handleServerRequest(runID, msg)
			continue
		}

		// Check if this is a notification (has method but no id)
		if msg.Method != "" && msg.ID == nil {
			fmt.Printf("MCP notification: %s\n", msg.Method)
			continue
		}

		// Otherwise it's a response to our request
		if msg.ID != nil {
			fmt.Printf("MCP <<< response id=%d (%d bytes)\n", *msg.ID, len(line))
			response := &JSONRPCResponse{
				JSONRPC: msg.JSONRPC,
				ID:      *msg.ID,
				Result:  msg.Result,
				Error:   msg.Error,
			}

			c.responseMu.RLock()
			ch, ok := c.responseChan[response.ID]
			c.responseMu.RUnlock()

			if ok {
				select {
				case ch <- response:
				default:
				}
			} else {
				fmt.Printf("MCP: received response for unknown request ID %d\n", response.ID)
			}
		}
	}

	err := scanner.Err()
	if err == nil {
		err = io.EOF
	}
	c.failRun(runID, fmt.Errorf("MCP response stream ended: %w", err))
}

// failRun transitions the current process to a failed state and wakes all
// requests immediately. A stale reader from an earlier process cannot fail a
// newly started run.
func (c *Client) failRun(runID uint64, err error) {
	c.stateMu.Lock()
	if c.runID != runID || !c.running {
		c.stateMu.Unlock()
		return
	}
	c.running = false
	stdin, stdout, stderr, cmd := c.stdin, c.stdout, c.stderr, c.cmd
	c.stdin, c.stdout, c.stderr, c.cmd = nil, nil, nil, nil
	c.doneOnce.Do(func() {
		if c.processDone != nil {
			close(c.processDone)
		}
	})
	c.stateMu.Unlock()

	fmt.Printf("MCP: %v\n", err)
	c.failPending(err)
	c.closeProcess(stdin, stdout, stderr, cmd)
}

func (c *Client) failPending(err error) {
	response := &JSONRPCResponse{Error: &JSONRPCError{Code: -32000, Message: err.Error()}}
	c.responseMu.RLock()
	defer c.responseMu.RUnlock()
	for _, ch := range c.responseChan {
		select {
		case ch <- response:
		default:
		}
	}
}

// handleServerRequest handles requests from the server to the client
func (c *Client) handleServerRequest(runID uint64, msg JSONRPCMessage) {
	fmt.Printf("MCP server request: %s (id=%d)\n", msg.Method, *msg.ID)

	var result interface{}

	switch msg.Method {
	case "ping":
		// Respond to ping
		result = map[string]interface{}{}

	case "roots/list":
		// Return list of filesystem roots the client has access to
		result = map[string]interface{}{
			"roots": []map[string]interface{}{
				{
					"uri":  "file://" + c.projectRoot,
					"name": "Project Root",
				},
			},
		}

	case "sampling/createMessage":
		// We don't support sampling, return error
		c.sendErrorResponse(runID, *msg.ID, -32601, "Method not supported: sampling/createMessage")
		return

	default:
		fmt.Printf("MCP: unknown server request method: %s\n", msg.Method)
		c.sendErrorResponse(runID, *msg.ID, -32601, "Method not found: "+msg.Method)
		return
	}

	c.sendSuccessResponse(runID, *msg.ID, result)
}

// sendSuccessResponse sends a successful response to a server request
func (c *Client) sendSuccessResponse(runID uint64, id int64, result interface{}) {
	response := map[string]interface{}{
		"jsonrpc": "2.0",
		"id":      id,
		"result":  result,
	}

	data, err := json.Marshal(response)
	if err != nil {
		fmt.Printf("MCP: failed to marshal response: %v\n", err)
		return
	}

	fmt.Printf("MCP >>> response id=%d (%d bytes)\n", id, len(data))
	if err := c.writeForRun(runID, data); err != nil {
		c.failRun(runID, fmt.Errorf("failed to write MCP response: %w", err))
	}
}

// sendErrorResponse sends an error response to a server request
func (c *Client) sendErrorResponse(runID uint64, id int64, code int, message string) {
	response := map[string]interface{}{
		"jsonrpc": "2.0",
		"id":      id,
		"error": map[string]interface{}{
			"code":    code,
			"message": message,
		},
	}

	data, err := json.Marshal(response)
	if err != nil {
		fmt.Printf("MCP: failed to marshal error response: %v\n", err)
		return
	}

	fmt.Printf("MCP >>> error response id=%d code=%d (%d bytes)\n", id, code, len(data))
	if err := c.writeForRun(runID, data); err != nil {
		c.failRun(runID, fmt.Errorf("failed to write MCP error response: %w", err))
	}
}

// writeForRun serializes writes with stdin closure and verifies that the
// writer still belongs to the process that produced the message. Without the
// run check, a late server request from a stopped process can be written into
// a newly started MCP process; without the nil check Stop can make Fprintf
// dereference a nil io.WriteCloser.
func (c *Client) writeForRun(runID uint64, data []byte) error {
	c.stdinMu.Lock()
	defer c.stdinMu.Unlock()

	c.stateMu.Lock()
	if !c.running || c.runID != runID || c.stdin == nil {
		c.stateMu.Unlock()
		return fmt.Errorf("MCP client run is no longer active")
	}
	stdin := c.stdin
	c.stateMu.Unlock()

	_, err := fmt.Fprintf(stdin, "%s\n", data)
	return err
}

// readStderr reads and logs stderr from the server
func (c *Client) readStderr(runID uint64, stderr io.Reader, serverReady chan struct{}) {
	scanner := newMCPScanner(stderr)
	serverReadySignaled := false
	for scanner.Scan() {
		line := scanner.Text()
		fmt.Printf("MCP stderr message (%d bytes)\n", len(line))

		// Signal when server is ready (look for "Registered X tools successfully")
		if !serverReadySignaled && (strings.Contains(line, "tools successfully") || strings.Contains(line, "Registered") && strings.Contains(line, "tools")) {
			serverReadySignaled = true
			c.stateMu.Lock()
			current := c.runID == runID && c.running && c.serverReady == serverReady
			if current {
				c.readyOnce.Do(func() { close(serverReady) })
			}
			c.stateMu.Unlock()
			fmt.Println("MCP: server ready signal received")
		}
	}
}

// sendRequest sends a JSON-RPC request and waits for the response
func (c *Client) sendRequest(method string, params interface{}) (*JSONRPCResponse, error) {
	return c.sendRequestWithTimeout(method, params, 60*time.Second)
}

// sendRequestWithTimeout sends a JSON-RPC request with a custom timeout
func (c *Client) sendRequestWithTimeout(method string, params interface{}, timeout time.Duration) (*JSONRPCResponse, error) {
	return c.sendRequestWithContext(context.Background(), method, params, timeout)
}

// sendRequestWithContext also observes the lifecycle that owns a request. MCP
// startup uses it for initialize/tools-list: without this, StartContext stopped
// observing cancellation as soon as the server-ready phase finished and could
// remain stuck in either initialization request for the full 60-second timeout.
func (c *Client) sendRequestWithContext(ctx context.Context, method string, params interface{}, timeout time.Duration) (*JSONRPCResponse, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c.stateMu.Lock()
	if !c.running || c.stdin == nil {
		c.stateMu.Unlock()
		return nil, fmt.Errorf("MCP client not running")
	}
	runID := c.runID
	c.stateMu.Unlock()
	id := atomic.AddInt64(&c.requestID, 1)

	request := JSONRPCRequest{
		JSONRPC: "2.0",
		ID:      id,
		Method:  method,
		Params:  params,
	}

	data, err := json.Marshal(request)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// Create response channel
	responseCh := make(chan *JSONRPCResponse, 1)
	c.responseMu.Lock()
	c.responseChan[id] = responseCh
	c.responseMu.Unlock()

	defer func() {
		c.responseMu.Lock()
		delete(c.responseChan, id)
		c.responseMu.Unlock()
	}()

	// Send request
	fmt.Printf("MCP >>> request method=%s id=%d (%d bytes)\n", method, id, len(data))
	err = c.writeForRun(runID, data)
	if err != nil {
		c.failRun(runID, fmt.Errorf("failed to write MCP request: %w", err))
		return nil, fmt.Errorf("failed to send request: %w", err)
	}

	// Wait for response with timeout
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case response := <-responseCh:
		if response.Error != nil {
			return nil, response.Error
		}
		return response, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
		return nil, fmt.Errorf("request timeout after %v for method %s", timeout, method)
	}
}

// initialize initializes the MCP connection
func (c *Client) initialize(ctx context.Context) error {
	// Send initialize request with sampling and roots capabilities
	initParams := map[string]interface{}{
		"protocolVersion": "2024-11-05",
		"capabilities": map[string]interface{}{
			"sampling": map[string]interface{}{},
			"roots": map[string]interface{}{
				"listChanged": true,
			},
		},
		"clientInfo": map[string]string{
			"name":    "asmgr-desktop",
			"version": "0.1.0",
		},
	}

	_, err := c.sendRequestWithContext(ctx, "initialize", initParams, 60*time.Second)
	if err != nil {
		return fmt.Errorf("initialize failed: %w", err)
	}

	// Send initialized notification
	notif := JSONRPCRequest{
		JSONRPC: "2.0",
		Method:  "notifications/initialized",
	}
	data, _ := json.Marshal(notif)
	fmt.Printf("MCP >>> notification method=%s (%d bytes)\n", notif.Method, len(data))
	c.stateMu.Lock()
	runID := c.runID
	c.stateMu.Unlock()
	if err := c.writeForRun(runID, data); err != nil {
		return fmt.Errorf("failed to send initialized notification: %w", err)
	}

	// List available tools
	return c.listTools(ctx)
}

// listTools retrieves the list of available tools from the server
func (c *Client) listTools(ctx context.Context) error {
	response, err := c.sendRequestWithContext(ctx, "tools/list", map[string]interface{}{}, 60*time.Second)
	if err != nil {
		return fmt.Errorf("tools/list failed: %w", err)
	}

	var result struct {
		Tools []Tool `json:"tools"`
	}

	if err := json.Unmarshal(response.Result, &result); err != nil {
		return fmt.Errorf("failed to parse tools list: %w", err)
	}

	c.tools = result.Tools
	fmt.Printf("MCP: loaded %d tools\n", len(c.tools))

	return nil
}

// GetTools returns the list of available tools
func (c *Client) GetTools() []Tool {
	return c.tools
}

// CallTool calls an MCP tool with the given arguments
func (c *Client) CallTool(name string, args map[string]interface{}) (*ToolCallResult, error) {
	return c.CallToolWithTimeout(name, args, 60*time.Second)
}

// CallToolWithTimeout calls an MCP tool with a custom timeout
func (c *Client) CallToolWithTimeout(name string, args map[string]interface{}, timeout time.Duration) (*ToolCallResult, error) {
	if !c.IsRunning() {
		return nil, fmt.Errorf("MCP client not running")
	}

	// Add projectRoot to args if not present
	if c.projectRoot != "" {
		if _, ok := args["projectRoot"]; !ok {
			args["projectRoot"] = c.projectRoot
		}
	}

	params := map[string]interface{}{
		"name":      name,
		"arguments": args,
	}

	response, err := c.sendRequestWithTimeout("tools/call", params, timeout)
	if err != nil {
		return nil, fmt.Errorf("tool call failed: %w", err)
	}

	var result ToolCallResult
	if err := json.Unmarshal(response.Result, &result); err != nil {
		return nil, fmt.Errorf("failed to parse tool result: %w", err)
	}

	return &result, nil
}

// GetToolResultText extracts text from a tool call result
func GetToolResultText(result *ToolCallResult) string {
	if result == nil || len(result.Content) == 0 {
		return ""
	}

	var text strings.Builder
	for _, block := range result.Content {
		if block.Type == "text" {
			text.WriteString(block.Text)
		}
	}
	return text.String()
}

const maxToolErrorTextBytes = 4 << 10

// GetToolResultErrorText bounds provider-controlled diagnostics before they
// become a Wails error. A single MCP message is intentionally allowed to be
// much larger for successful task payloads, but reflecting that entire body
// through an error path can allocate and serialize megabytes for no benefit.
func GetToolResultErrorText(result *ToolCallResult) string {
	if result == nil {
		return ""
	}
	var text strings.Builder
	remaining := maxToolErrorTextBytes
	truncated := false
	for _, block := range result.Content {
		if block.Type != "text" || remaining == 0 {
			if block.Type == "text" && block.Text != "" {
				truncated = true
			}
			continue
		}
		if len(block.Text) <= remaining {
			text.WriteString(block.Text)
			remaining -= len(block.Text)
			continue
		}
		prefix := block.Text[:remaining]
		for prefix != "" && !utf8.ValidString(prefix) {
			prefix = prefix[:len(prefix)-1]
		}
		text.WriteString(prefix)
		remaining = 0
		truncated = true
	}
	if truncated {
		text.WriteString("… [provider error truncated]")
	}
	return text.String()
}
