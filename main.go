package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"sync"
)

// JSONRPCMessage represents a JSON-RPC 2.0 message
// ID can be string, number, or null per JSON-RPC 2.0 spec
type JSONRPCMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *JSONRPCError   `json:"error,omitempty"`
}

// JSONRPCError represents a JSON-RPC error object
type JSONRPCError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

// SessionUpdate represents the update field in session/update params
type SessionUpdate struct {
	SessionUpdate string          `json:"sessionUpdate"`
	Content       json.RawMessage `json:"content,omitempty"`
	ToolCallID    string          `json:"toolCallId,omitempty"`
	Status        string          `json:"status,omitempty"`
	Title         string          `json:"title,omitempty"`
	Locations     json.RawMessage `json:"locations,omitempty"`
	Kind          string          `json:"kind,omitempty"`
}

// ThinkingBuffer consolidates fragmented thinking chunks
type ThinkingBuffer struct {
	sessionID string
	buffer    strings.Builder
	active    bool
	mu        sync.Mutex
}

// NewThinkingBuffer creates a new thinking buffer
func NewThinkingBuffer() *ThinkingBuffer {
	return &ThinkingBuffer{}
}

// Add appends text to the thinking buffer
func (tb *ThinkingBuffer) Add(sessionID string, text string) {
	tb.mu.Lock()
	defer tb.mu.Unlock()

	if !tb.active || tb.sessionID != sessionID {
		tb.sessionID = sessionID
		tb.buffer.Reset()
		tb.active = true
	}

	tb.buffer.WriteString(text)
}

// Flush returns the consolidated thinking content and resets the buffer
func (tb *ThinkingBuffer) Flush() string {
	tb.mu.Lock()
	defer tb.mu.Unlock()

	if !tb.active {
		return ""
	}

	content := tb.buffer.String()
	tb.buffer.Reset()
	tb.active = false
	return content
}

// IsActive returns whether the buffer is currently accumulating
func (tb *ThinkingBuffer) IsActive() bool {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	return tb.active
}

func logToFile(file *os.File, prefix, message string) {
	if file != nil {
		fmt.Fprintf(file, "[%s] %s\n", prefix, message)
	}
}

func isValidJSONRPC(msg *JSONRPCMessage) bool {
	if msg.JSONRPC != "2.0" {
		return false
	}
	// Must have either method (request/notification) or result/error (response)
	hasMethod := msg.Method != ""
	hasResult := msg.Result != nil || msg.Error != nil
	return hasMethod || hasResult
}

// extractTextContent extracts text from a content object
func extractTextContent(contentJSON json.RawMessage) string {
	var content struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(contentJSON, &content); err == nil {
		return content.Text
	}
	return ""
}

// createConsolidatedThinkingMessage creates a single thinking message with consolidated content
func createConsolidatedThinkingMessage(sessionID, consolidatedText string) string {
	update := SessionUpdate{
		SessionUpdate: "agent_thought_chunk",
		Content: json.RawMessage(fmt.Sprintf(`{"type":"text","text":%s}`,
			jsonEscape(consolidatedText))),
	}

	params := map[string]any{
		"sessionId": sessionID,
		"update":    update,
	}

	msg := JSONRPCMessage{
		JSONRPC: "2.0",
		Method:  "session/update",
		Params:  mustMarshal(params),
	}

	return string(mustMarshal(msg))
}

func jsonEscape(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func mustMarshal(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, os.Kill)
	defer cancel()

	// Setup logging
	var logFile *os.File
	if logPath := os.Getenv("BOB_ACP_WRAPPER_LOG"); logPath != "" {
		var err error
		logFile, err = os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
		if err != nil {
			slog.ErrorContext(ctx, "Failed to open log file", "err", err)
		} else {
			defer logFile.Close()
		}
	}

	if os.Getenv("BOB_ACP_WRAPPER_DEBUG") == "1" || os.Getenv("BOB_ACP_WRAPPER_DEBUG") == "true" {
		slog.SetLogLoggerLevel(slog.LevelDebug)
	}

	// Find bob executable
	bobPath, err := exec.LookPath("bob")
	if err != nil {
		slog.ErrorContext(ctx, "Failed to find bob executable", "err", err)
		os.Exit(1)
	}

	slog.DebugContext(ctx, "Starting bob-acp-wrapper with thinking consolidation", "path", bobPath)

	// Spawn Bob Shell with --experimental-acp flag
	cmd := exec.CommandContext(ctx, bobPath, "--experimental-acp")

	// Setup pipes
	stdin, err := cmd.StdinPipe()
	if err != nil {
		slog.ErrorContext(ctx, "Failed to create stdin pipe", "err", err)
		os.Exit(1)
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		slog.ErrorContext(ctx, "Failed to create stdout pipe", "err", err)
		os.Exit(1)
	}

	stderr, err := cmd.StderrPipe()
	if err != nil {
		slog.ErrorContext(ctx, "Failed to create stderr pipe", "err", err)
		os.Exit(1)
	}

	// Start Bob Shell
	if err := cmd.Start(); err != nil {
		slog.ErrorContext(ctx, "Failed to start bob", "err", err)
		os.Exit(1)
	}

	slog.DebugContext(ctx, "Bob Shell started", "PID", cmd.Process.Pid)

	// Create thinking buffer for consolidating fragmented thinking chunks
	thinkingBuffer := NewThinkingBuffer()

	// Proxy stdin in goroutine
	stdinDone := make(chan struct{})
	go func() {
		defer close(stdinDone)
		scanner := bufio.NewScanner(os.Stdin)
		for scanner.Scan() {
			line := scanner.Text()
			logToFile(logFile, "CLIENT->WRAPPER", line)

			// Forward to Bob
			if _, err := fmt.Fprintln(stdin, line); err != nil {
				slog.DebugContext(ctx, "Error writing to Bob stdin", "err", err)
				return
			}
		}
		if err := scanner.Err(); err != nil {
			slog.DebugContext(ctx, "Error reading from stdin", "err", err)
		}
		// Close stdin to Bob when our stdin closes
		stdin.Close()
		slog.DebugContext(ctx, "Stdin closed, Bob should exit")
	}()

	// Handle stderr in goroutine
	go func() {
		scanner := bufio.NewScanner(stderr)
		for scanner.Scan() {
			line := scanner.Text()
			logToFile(logFile, "BOB-STDERR", line)
			slog.DebugContext(ctx, "STDERR", "content", line)
		}

		if scanner.Err() != nil {
			slog.DebugContext(ctx, "Error reading from stderr", "err", scanner.Err())
		}
	}()

	// Filter and emit stdout with thinking consolidation
	scanner := bufio.NewScanner(stdout)
	for scanner.Scan() {
		line := scanner.Text()
		logToFile(logFile, "BOB->WRAPPER", line)

		// Try to parse as JSON-RPC
		var msg JSONRPCMessage
		if err := json.Unmarshal([]byte(line), &msg); err == nil {
			// Validate JSON-RPC structure
			if !isValidJSONRPC(&msg) {
				slog.DebugContext(ctx, "Invalid JSON-RPC structure", "content", line)
				continue
			}

			// Check if this is a session/update notification
			if msg.Method == "session/update" {
				var params struct {
					SessionID string        `json:"sessionId"`
					Update    SessionUpdate `json:"update"`
				}

				if err := json.Unmarshal(msg.Params, &params); err == nil {
					// Handle agent_thought_chunk - buffer it
					if params.Update.SessionUpdate == "agent_thought_chunk" {
						text := extractTextContent(params.Update.Content)
						thinkingBuffer.Add(params.SessionID, text)
						slog.DebugContext(ctx, "Buffered thinking chunk", "content", text)
						continue // Don't emit yet
					}

					// Handle tool_call - flush thinking buffer if active
					if params.Update.SessionUpdate == "tool_call" {
						if thinkingBuffer.IsActive() {
							consolidated := thinkingBuffer.Flush()
							if consolidated != "" {
								consolidatedMsg := createConsolidatedThinkingMessage(params.SessionID, consolidated)
								logToFile(logFile, "WRAPPER->CLIENT", consolidatedMsg)
								fmt.Println(consolidatedMsg)
								slog.DebugContext(ctx, fmt.Sprintf("Flushed consolidated thinking (%d chars)", len(consolidated)))
							}
						}
					}

					// Handle agent_message_chunk - check if thinking ended
					if params.Update.SessionUpdate == "agent_message_chunk" {
						text := extractTextContent(params.Update.Content)
						// If we see </thinking>, flush the buffer
						if strings.Contains(text, "</thinking>") && thinkingBuffer.IsActive() {
							consolidated := thinkingBuffer.Flush()
							if consolidated != "" {
								consolidatedMsg := createConsolidatedThinkingMessage(params.SessionID, consolidated)
								logToFile(logFile, "WRAPPER->CLIENT", consolidatedMsg)
								fmt.Println(consolidatedMsg)
								slog.DebugContext(ctx, fmt.Sprintf("Flushed thinking on </thinking> tag (%d chars)", len(consolidated)))
							}
						}
					}
				}
			}

			// Emit the original message (except buffered thinking chunks)
			logToFile(logFile, "WRAPPER->CLIENT", line)
			fmt.Println(line)
		} else {
			// Not valid JSON - drop it (debug output)
			slog.DebugContext(ctx, "Non-JSON output (filtered)", "content", line)
		}
	}

	if scanner.Err() != nil {
		slog.DebugContext(ctx, "Error reading from stdout", "err", scanner.Err())
	}

	// Wait for Bob to exit
	if err := cmd.Wait(); err != nil {
		slog.DebugContext(ctx, "Bob Shell exited with error", "err", err)
		os.Exit(1)
	}

	slog.DebugContext(ctx, "Bob Shell exited cleanly")
}
