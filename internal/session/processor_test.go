package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/bobbyjohnstx/tinycode/internal/bus"
	"github.com/bobbyjohnstx/tinycode/internal/llm"
	"github.com/bobbyjohnstx/tinycode/internal/provider"
)

type stubToolExecutor struct{}

func (s *stubToolExecutor) Execute(_ context.Context, _ string, _ json.RawMessage, _ string) (string, bool, error) {
	return "", false, nil
}

func (s *stubToolExecutor) ToolDefs(_ []string) []llm.Tool {
	return nil
}

func TestEffectiveModelID(t *testing.T) {
	if got := effectiveModelID(nil); got != "" {
		t.Errorf("nil model = %q, want empty", got)
	}
	if got := effectiveModelID(&provider.Model{ID: "display"}); got != "display" {
		t.Errorf("no API.ID = %q, want display", got)
	}
	if got := effectiveModelID(&provider.Model{ID: "display", API: provider.ModelAPI{ID: "api-id"}}); got != "api-id" {
		t.Errorf("with API.ID = %q, want api-id", got)
	}
}

func TestBuildRequest_UsesAPIID(t *testing.T) {
	p := &Processor{
		config: ProcessorConfig{
			SessionID: "ses-test",
			Model: &provider.Model{
				ID:  "display-id",
				API: provider.ModelAPI{ID: "profiled-api-id"},
			},
		},
		tools: &stubToolExecutor{},
		bus:   bus.New(),
	}
	p.messages = []Message{{
		ID: "msg-1", SessionID: "ses-test", Role: RoleUser,
		Parts: []Part{TextPart("hi")}, CreatedAt: time.Now(),
	}}
	req := p.buildRequest()
	if req.Model != "profiled-api-id" {
		t.Errorf("request model = %q, want profiled-api-id", req.Model)
	}
}

func TestBuildRequest_ParallelToolResults(t *testing.T) {
	p := &Processor{
		config: ProcessorConfig{
			SessionID:    "ses-test",
			SystemPrompt: "You are a test assistant.",
			Model:        &provider.Model{ID: "test-model"},
		},
		tools: &stubToolExecutor{},
		bus:   bus.New(),
	}

	p.messages = []Message{
		{
			ID:        "msg-1",
			SessionID: "ses-test",
			Role:      RoleUser,
			Parts:     []Part{TextPart("Do three things")},
			CreatedAt: time.Now(),
		},
		{
			ID:        "msg-2",
			SessionID: "ses-test",
			Role:      RoleAssistant,
			Parts: []Part{
				ToolCallPart("call-1", "read", `{"path":"a.go"}`),
				ToolCallPart("call-2", "read", `{"path":"b.go"}`),
				ToolCallPart("call-3", "read", `{"path":"c.go"}`),
			},
			CreatedAt: time.Now(),
		},
		{
			ID:        "msg-3",
			SessionID: "ses-test",
			Role:      RoleTool,
			Parts: []Part{
				ToolResultPart("call-1", "read", "contents of a.go", false),
				ToolResultPart("call-2", "read", "contents of b.go", false),
				ToolResultPart("call-3", "read", "contents of c.go", false),
			},
			CreatedAt: time.Now(),
		},
	}

	req := p.buildRequest()

	// Expected messages: system + user + assistant + 3 tool results = 6
	if len(req.Messages) != 6 {
		t.Fatalf("expected 6 messages, got %d", len(req.Messages))
	}

	// Verify system message
	if req.Messages[0].Role != "system" {
		t.Errorf("expected message[0] role 'system', got %q", req.Messages[0].Role)
	}

	// Verify user message
	if req.Messages[1].Role != "user" {
		t.Errorf("expected message[1] role 'user', got %q", req.Messages[1].Role)
	}

	// Verify assistant message with 3 tool calls
	assistantMsg := req.Messages[2]
	if assistantMsg.Role != "assistant" {
		t.Errorf("expected message[2] role 'assistant', got %q", assistantMsg.Role)
	}
	if len(assistantMsg.ToolCalls) != 3 {
		t.Fatalf("expected 3 tool calls on assistant message, got %d", len(assistantMsg.ToolCalls))
	}

	// Verify each tool result is a separate message with correct ToolCallID
	expectedToolIDs := []string{"call-1", "call-2", "call-3"}
	expectedContents := []string{"contents of a.go", "contents of b.go", "contents of c.go"}

	for i, idx := range []int{3, 4, 5} {
		msg := req.Messages[idx]
		if msg.Role != "tool" {
			t.Errorf("expected message[%d] role 'tool', got %q", idx, msg.Role)
		}
		if msg.ToolCallID != expectedToolIDs[i] {
			t.Errorf("expected message[%d] ToolCallID %q, got %q", idx, expectedToolIDs[i], msg.ToolCallID)
		}
		content, ok := msg.Content.(string)
		if !ok {
			t.Errorf("expected message[%d] Content to be string, got %T", idx, msg.Content)
			continue
		}
		if content != expectedContents[i] {
			t.Errorf("expected message[%d] Content %q, got %q", idx, expectedContents[i], content)
		}
	}
}

func TestBuildRequest_SingleToolResult(t *testing.T) {
	p := &Processor{
		config: ProcessorConfig{
			SessionID: "ses-test",
			Model:     &provider.Model{ID: "test-model"},
		},
		tools: &stubToolExecutor{},
		bus:   bus.New(),
	}

	p.messages = []Message{
		{
			ID:        "msg-1",
			SessionID: "ses-test",
			Role:      RoleUser,
			Parts:     []Part{TextPart("Do one thing")},
			CreatedAt: time.Now(),
		},
		{
			ID:        "msg-2",
			SessionID: "ses-test",
			Role:      RoleAssistant,
			Parts: []Part{
				ToolCallPart("call-1", "read", `{"path":"a.go"}`),
			},
			CreatedAt: time.Now(),
		},
		{
			ID:        "msg-3",
			SessionID: "ses-test",
			Role:      RoleTool,
			Parts: []Part{
				ToolResultPart("call-1", "read", "file contents", false),
			},
			CreatedAt: time.Now(),
		},
	}

	req := p.buildRequest()

	// Expected: user + assistant + 1 tool result = 3 (no system prompt)
	if len(req.Messages) != 3 {
		t.Fatalf("expected 3 messages, got %d", len(req.Messages))
	}

	toolMsg := req.Messages[2]
	if toolMsg.Role != "tool" {
		t.Errorf("expected role 'tool', got %q", toolMsg.Role)
	}
	if toolMsg.ToolCallID != "call-1" {
		t.Errorf("expected ToolCallID 'call-1', got %q", toolMsg.ToolCallID)
	}
}

// Verify assistant messages preserve multiple tool calls in a single message.
func TestBuildRequest_AssistantToolCalls(t *testing.T) {
	p := &Processor{
		config: ProcessorConfig{
			SessionID: "ses-test",
			Model:     &provider.Model{ID: "test-model"},
		},
		tools: &stubToolExecutor{},
		bus:   bus.New(),
	}

	p.messages = []Message{
		{
			ID:        "msg-1",
			SessionID: "ses-test",
			Role:      RoleUser,
			Parts:     []Part{TextPart("Hello")},
			CreatedAt: time.Now(),
		},
		{
			ID:        "msg-2",
			SessionID: "ses-test",
			Role:      RoleAssistant,
			Parts: []Part{
				ToolCallPart("tc-a", "bash", `{"cmd":"ls"}`),
				ToolCallPart("tc-b", "read", `{"path":"x"}`),
			},
			CreatedAt: time.Now(),
		},
	}

	req := p.buildRequest()

	// user + assistant = 2
	if len(req.Messages) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(req.Messages))
	}

	assistant := req.Messages[1]
	if len(assistant.ToolCalls) != 2 {
		t.Fatalf("expected 2 tool calls, got %d", len(assistant.ToolCalls))
	}
	if assistant.ToolCalls[0].ID != "tc-a" {
		t.Errorf("expected first tool call ID 'tc-a', got %q", assistant.ToolCalls[0].ID)
	}
	if assistant.ToolCalls[1].ID != "tc-b" {
		t.Errorf("expected second tool call ID 'tc-b', got %q", assistant.ToolCalls[1].ID)
	}
}

// filteringToolExecutor returns different tool sets based on agentPerms.
type filteringToolExecutor struct{}

func (f *filteringToolExecutor) Execute(_ context.Context, _ string, _ json.RawMessage, _ string) (string, bool, error) {
	return "", false, nil
}

func (f *filteringToolExecutor) ToolDefs(agentPerms []string) []llm.Tool {
	allTools := []llm.Tool{
		{Type: "function", Function: llm.ToolFunction{Name: "read"}},
		{Type: "function", Function: llm.ToolFunction{Name: "write"}},
		{Type: "function", Function: llm.ToolFunction{Name: "edit"}},
		{Type: "function", Function: llm.ToolFunction{Name: "grep"}},
		{Type: "function", Function: llm.ToolFunction{Name: "bash"}},
	}
	if len(agentPerms) == 0 {
		return allTools
	}
	allowed := make(map[string]bool, len(agentPerms))
	for _, p := range agentPerms {
		allowed[p] = true
	}
	var filtered []llm.Tool
	for _, t := range allTools {
		if allowed[t.Function.Name] {
			filtered = append(filtered, t)
		}
	}
	return filtered
}

func TestBuildRequest_AgentPermsFilter(t *testing.T) {
	p := &Processor{
		config: ProcessorConfig{
			SessionID:    "ses-perms",
			Model:        &provider.Model{ID: "test-model"},
			SystemPrompt: "Test",
			AgentPerms:   []string{"read", "grep"},
		},
		tools: &filteringToolExecutor{},
		bus:   bus.New(),
	}

	p.messages = []Message{
		{
			ID:        "msg-1",
			SessionID: "ses-perms",
			Role:      RoleUser,
			Parts:     []Part{TextPart("Hello")},
			CreatedAt: time.Now(),
		},
	}

	req := p.buildRequest()

	if len(req.Tools) != 2 {
		t.Fatalf("expected 2 tools, got %d", len(req.Tools))
	}

	toolNames := make(map[string]bool)
	for _, tool := range req.Tools {
		toolNames[tool.Function.Name] = true
	}

	if !toolNames["read"] {
		t.Error("expected 'read' tool to be present")
	}
	if !toolNames["grep"] {
		t.Error("expected 'grep' tool to be present")
	}
	if toolNames["write"] {
		t.Error("'write' tool should not be present")
	}
	if toolNames["edit"] {
		t.Error("'edit' tool should not be present")
	}
	if toolNames["bash"] {
		t.Error("'bash' tool should not be present")
	}
}

func TestBuildRequest_NoAgentPermsReturnsAll(t *testing.T) {
	p := &Processor{
		config: ProcessorConfig{
			SessionID: "ses-no-perms",
			Model:     &provider.Model{ID: "test-model"},
		},
		tools: &filteringToolExecutor{},
		bus:   bus.New(),
	}

	p.messages = []Message{
		{
			ID:        "msg-1",
			SessionID: "ses-no-perms",
			Role:      RoleUser,
			Parts:     []Part{TextPart("Hello")},
			CreatedAt: time.Now(),
		},
	}

	req := p.buildRequest()

	if len(req.Tools) != 5 {
		t.Fatalf("expected 5 tools (all), got %d", len(req.Tools))
	}
}

func TestBuildRequest_TemperatureTopPMaxTokens(t *testing.T) {
	temp := 0.7
	topP := 0.9
	maxTok := 4096
	p := &Processor{
		config: ProcessorConfig{
			SessionID:   "ses-params",
			Model:       &provider.Model{ID: "test-model"},
			Temperature: &temp,
			TopP:        &topP,
			MaxTokens:   &maxTok,
		},
		tools: &stubToolExecutor{},
		bus:   bus.New(),
	}

	p.messages = []Message{
		{ID: "msg-1", SessionID: "ses-params", Role: RoleUser, Parts: []Part{TextPart("Hello")}, CreatedAt: time.Now()},
	}

	req := p.buildRequest()

	if req.Temperature == nil || *req.Temperature != 0.7 {
		t.Errorf("expected temperature 0.7, got %v", req.Temperature)
	}
	if req.TopP == nil || *req.TopP != 0.9 {
		t.Errorf("expected top_p 0.9, got %v", req.TopP)
	}
	if req.MaxTokens == nil || *req.MaxTokens != 4096 {
		t.Errorf("expected max_tokens 4096, got %v", req.MaxTokens)
	}
}

// --- Issue #111: Doom-loop detection ---

func TestIsDoomLoop_Detected(t *testing.T) {
	sigs := []ToolCallSignature{
		{Name: "bash", Args: `{"command":"ls"}`},
		{Name: "bash", Args: `{"command":"ls"}`},
		{Name: "bash", Args: `{"command":"ls"}`},
	}
	if !isDoomLoop(sigs, 3) {
		t.Error("expected doom loop to be detected")
	}
}

func TestIsDoomLoop_ReadOnlyNeedsDoubleThreshold(t *testing.T) {
	// 3 identical reads should NOT trigger at threshold 3 (needs 6)
	sigs3 := []ToolCallSignature{
		{Name: "read", Args: `{"path":"a.go"}`},
		{Name: "read", Args: `{"path":"a.go"}`},
		{Name: "read", Args: `{"path":"a.go"}`},
	}
	if isDoomLoop(sigs3, 3) {
		t.Error("3 identical reads should not trigger doom at threshold 3")
	}
	// 6 identical reads SHOULD trigger at threshold 3
	sigs6 := []ToolCallSignature{
		{Name: "read", Args: `{"path":"a.go"}`},
		{Name: "read", Args: `{"path":"a.go"}`},
		{Name: "read", Args: `{"path":"a.go"}`},
		{Name: "read", Args: `{"path":"a.go"}`},
		{Name: "read", Args: `{"path":"a.go"}`},
		{Name: "read", Args: `{"path":"a.go"}`},
	}
	if !isDoomLoop(sigs6, 3) {
		t.Error("6 identical reads should trigger doom at threshold 3 (double)")
	}
}

func TestIsDoomLoop_NotDetected_DifferentCalls(t *testing.T) {
	sigs := []ToolCallSignature{
		{Name: "read", Args: `{"path":"a.go"}`},
		{Name: "read", Args: `{"path":"b.go"}`},
		{Name: "read", Args: `{"path":"a.go"}`},
	}
	if isDoomLoop(sigs, 3) {
		t.Error("expected no doom loop with different args")
	}
}

func TestIsDoomLoop_NotDetected_TooFew(t *testing.T) {
	sigs := []ToolCallSignature{
		{Name: "read", Args: `{"path":"a.go"}`},
		{Name: "read", Args: `{"path":"a.go"}`},
	}
	if isDoomLoop(sigs, 3) {
		t.Error("expected no doom loop with fewer calls than threshold")
	}
}

func TestIsDoomLoop_DifferentNames(t *testing.T) {
	sigs := []ToolCallSignature{
		{Name: "read", Args: `{"path":"a.go"}`},
		{Name: "write", Args: `{"path":"a.go"}`},
		{Name: "read", Args: `{"path":"a.go"}`},
	}
	if isDoomLoop(sigs, 3) {
		t.Error("expected no doom loop with different tool names")
	}
}

// --- Issue #111: Auto-continue ---

func TestProcessor_AutoContinue(t *testing.T) {
	// Scenario: tool call -> text response (triggers auto-continue) -> final text
	client := &mockLLMClient{
		responses: []mockResponse{
			// First call: tool call
			{events: []llm.Event{
				{Type: llm.EventToolCallBegin, ToolCallID: "call_1", ToolName: "read"},
				{Type: llm.EventToolCallEnd, ToolCallID: "call_1", ToolName: "read", ToolCallArgs: `{"path":"a.go"}`},
				{Type: llm.EventFinish, FinishReason: "tool_calls"},
			}},
			// Second call: text only (triggers auto-continue since prior had tool calls)
			{events: []llm.Event{
				{Type: llm.EventTextDelta, Text: "I read the file."},
				{Type: llm.EventFinish, FinishReason: "stop"},
			}},
			// Third call (after nudge): final text
			{events: []llm.Event{
				{Type: llm.EventTextDelta, Text: "All done."},
				{Type: llm.EventFinish, FinishReason: "stop"},
			}},
		},
	}

	tools := &mockToolExecutor{
		results: map[string]string{"read": "file contents"},
	}

	b := bus.New()
	defer b.Close()

	p := NewProcessor(ProcessorConfig{
		SessionID:       "ses_autocont",
		Model:           &provider.Model{ID: "test-model"},
		Compaction:      DefaultCompactionConfig(),
		AutoContinueMax: 1, // allow 1 auto-continue
	}, client, tools, b)

	result := p.Process(context.Background(), "read file")
	if result.Error != nil {
		t.Fatalf("unexpected error: %v", result.Error)
	}

	// Expect: user, assistant(tool), tool-result, assistant(text), user(nudge), assistant(final)
	if len(result.Messages) < 6 {
		t.Fatalf("expected at least 6 messages with auto-continue, got %d", len(result.Messages))
	}

	// Find the nudge message
	foundNudge := false
	for _, msg := range result.Messages {
		if msg.Role == RoleUser {
			for _, part := range msg.Parts {
				if part.Type == PartText && part.Text == "Continue with your next step." {
					foundNudge = true
				}
			}
		}
	}
	if !foundNudge {
		t.Error("expected auto-continue nudge message")
	}
}

// --- Issue #114: External directory detection ---

func TestIsInsideDirectory(t *testing.T) {
	tests := []struct {
		path   string
		dir    string
		inside bool
	}{
		{"/project/src/main.go", "/project", true},
		{"/project/src/../src/main.go", "/project", true},
		{"/other/file.go", "/project", false},
		{"/project", "/project", true},
		{"/projectx/file.go", "/project", false},
	}

	for _, tt := range tests {
		got := isInsideDirectory(tt.path, tt.dir)
		if got != tt.inside {
			t.Errorf("isInsideDirectory(%q, %q) = %v, want %v", tt.path, tt.dir, got, tt.inside)
		}
	}
}

func TestExtractPathsFromArgs(t *testing.T) {
	args := `{"file_path": "/tmp/test.go", "other": "value"}`
	paths := extractPathsFromArgs(args)
	if len(paths) != 1 || paths[0] != "/tmp/test.go" {
		t.Errorf("expected [/tmp/test.go], got %v", paths)
	}

	args2 := `{"path": "/tmp/a.go", "directory": "/tmp/dir"}`
	paths2 := extractPathsFromArgs(args2)
	if len(paths2) != 2 {
		t.Errorf("expected 2 paths, got %d: %v", len(paths2), paths2)
	}

	empty := extractPathsFromArgs(`{"command": "ls"}`)
	if len(empty) != 0 {
		t.Errorf("expected no paths, got %v", empty)
	}
}

func TestExtractPathsFromArgs_ExpandedKeys(t *testing.T) {
	keys := []string{
		"file_path", "path", "file", "directory", "dir", "folder",
		"target", "destination", "source", "src", "dest", "location",
		"root", "base_path", "working_directory", "cwd",
	}
	for _, key := range keys {
		args := fmt.Sprintf(`{%q: "/outside/path"}`, key)
		paths := extractPathsFromArgs(args)
		if len(paths) != 1 {
			t.Errorf("key %q: expected 1 path, got %d: %v", key, len(paths), paths)
			continue
		}
		if paths[0] != "/outside/path" {
			t.Errorf("key %q: expected /outside/path, got %q", key, paths[0])
		}
	}
}

func TestExtractPathsFromArgs_PatternNotTreatedAsPath(t *testing.T) {
	paths := extractPathsFromArgs(`{"pattern": "*.go", "path": "/project/src"}`)
	if len(paths) != 1 || paths[0] != "/project/src" {
		t.Fatalf("expected only path key, got %v", paths)
	}
}

func TestExtractPathsFromArgs_PatchPaths(t *testing.T) {
	args := `{"patch": "*** Update File: /outside/a.go\n--- a/src/b.go\n+++ b/src/b.go\n@@ -1 +1 @@\n-old\n+new\n"}`
	paths := extractPathsFromArgs(args)
	want := map[string]bool{"/outside/a.go": true, "src/b.go": true}
	if len(paths) != len(want) {
		t.Fatalf("got %v, want keys %v", paths, want)
	}
	for _, p := range paths {
		if !want[p] {
			t.Errorf("unexpected path %q", p)
		}
	}
}

// --- Issue #128: Proactive overflow detection ---

func TestProcessor_ProactiveCompaction(t *testing.T) {
	// Simulate high token usage that should trigger proactive compaction.
	// The model has context=100000, output=4096.
	// Reserve = max(20000, 4096) = 20000, threshold = 80000.
	// We'll report usage of 85000 input tokens.
	client := &mockLLMClient{
		responses: []mockResponse{
			{events: []llm.Event{
				{Type: llm.EventTextDelta, Text: "response"},
				{Type: llm.EventFinish, FinishReason: "stop", Usage: &llm.Usage{PromptTokens: 85000, CompletionTokens: 100}},
			}},
		},
	}

	b := bus.New()
	defer b.Close()

	p := NewProcessor(ProcessorConfig{
		SessionID:       "ses_overflow",
		Model:           &provider.Model{ID: "test-model", Limit: provider.ModelLimit{Context: 100000, Output: 4096}},
		Compaction:      DefaultCompactionConfig(),
		AutoContinueMax: -1,
	}, client, &stubToolExecutor{}, b)

	// The proactive compaction will try to compact, but with only 1 message
	// it will be a no-op (FindPreserveBoundary returns 0). That's fine - we
	// just verify no crash and the process completes.
	result := p.Process(context.Background(), "test query")
	if result.Error != nil {
		t.Fatalf("unexpected error: %v", result.Error)
	}
}

func TestProcessor_BelowThreshold_NoCompaction(t *testing.T) {
	// Usage below threshold should not trigger compaction.
	client := &mockLLMClient{
		responses: []mockResponse{
			{events: []llm.Event{
				{Type: llm.EventTextDelta, Text: "response"},
				{Type: llm.EventFinish, FinishReason: "stop", Usage: &llm.Usage{PromptTokens: 50000, CompletionTokens: 100}},
			}},
		},
	}

	b := bus.New()
	defer b.Close()

	p := NewProcessor(ProcessorConfig{
		SessionID:       "ses_no_overflow",
		Model:           &provider.Model{ID: "test-model", Limit: provider.ModelLimit{Context: 100000, Output: 4096}},
		Compaction:      DefaultCompactionConfig(),
		AutoContinueMax: -1,
	}, client, &stubToolExecutor{}, b)

	result := p.Process(context.Background(), "test query")
	if result.Error != nil {
		t.Fatalf("unexpected error: %v", result.Error)
	}
	if p.compactionCount != 0 {
		t.Errorf("expected no compaction, but compactionCount=%d", p.compactionCount)
	}
}

// --- Issue #89: statusFromError anchored HTTP matching ---

func TestStatusFromError_PositiveMatches(t *testing.T) {
	tests := []struct {
		msg  string
		want int
	}{
		{"HTTP 500: internal server error", 500},
		{"HTTP 429: too many requests", 429},
		{"HTTP 400: bad request", 400},
		{"HTTP 401: unauthorized", 401},
		{"HTTP 403: forbidden", 403},
		{"HTTP 404: not found", 404},
		{"HTTP 413: request entity too large", 413},
		{"HTTP 503: service unavailable", 503},
	}
	for _, tt := range tests {
		got := statusFromError(fmt.Errorf("%s", tt.msg))
		if got != tt.want {
			t.Errorf("statusFromError(%q) = %d, want %d", tt.msg, got, tt.want)
		}
	}
}

func TestStatusFromError_NegativeNonMatches(t *testing.T) {
	tests := []struct {
		msg string
	}{
		{"5003 tokens remaining"},
		{"response took 429ms"},
		{"error code 500"},
		{"port 4003 is unavailable"},
		{"processed 413 items"},
		{"read 503 bytes from stream"},
	}
	for _, tt := range tests {
		got := statusFromError(fmt.Errorf("%s", tt.msg))
		if got != 0 {
			t.Errorf("statusFromError(%q) = %d, want 0 (should not match)", tt.msg, got)
		}
	}
}

// --- Issue #95: buildRequest preserves multiple text parts ---

// --- Issue #149: MaxIterations budget ---

func TestMaxIter_DefaultWhenZero(t *testing.T) {
	p := &Processor{
		config: ProcessorConfig{MaxIterations: 0},
	}
	if p.maxIter() != 200 {
		t.Errorf("expected default 200, got %d", p.maxIter())
	}
}

func TestMaxIter_CustomValue(t *testing.T) {
	p := &Processor{
		config: ProcessorConfig{MaxIterations: 5},
	}
	if p.maxIter() != 5 {
		t.Errorf("expected 5, got %d", p.maxIter())
	}
}

func TestProcessor_MaxIterationsExceeded(t *testing.T) {
	// Mock client that always returns tool calls, forcing iteration.
	client := &mockLLMClient{
		responses: []mockResponse{
			{events: []llm.Event{
				{Type: llm.EventToolCallBegin, ToolCallID: "call_1", ToolName: "read"},
				{Type: llm.EventToolCallEnd, ToolCallID: "call_1", ToolName: "read", ToolCallArgs: `{"path":"a.go"}`},
				{Type: llm.EventFinish, FinishReason: "tool_calls"},
			}},
			{events: []llm.Event{
				{Type: llm.EventToolCallBegin, ToolCallID: "call_2", ToolName: "read"},
				{Type: llm.EventToolCallEnd, ToolCallID: "call_2", ToolName: "read", ToolCallArgs: `{"path":"b.go"}`},
				{Type: llm.EventFinish, FinishReason: "tool_calls"},
			}},
		},
	}

	tools := &mockToolExecutor{
		results: map[string]string{"read": "file contents"},
	}

	b := bus.New()
	defer b.Close()

	p := NewProcessor(ProcessorConfig{
		SessionID:       "ses_maxiter",
		Model:           &provider.Model{ID: "test-model"},
		Compaction:      DefaultCompactionConfig(),
		AutoContinueMax: -1,
		MaxIterations:   1,
	}, client, tools, b)

	result := p.Process(context.Background(), "read file")
	if result.Error == nil {
		t.Fatal("expected error for exceeding max iterations")
	}
	if result.Error.Error() != "processor exceeded 1 iterations" {
		t.Errorf("unexpected error message: %v", result.Error)
	}
}

func TestBuildRequest_MultipleTextParts(t *testing.T) {
	p := &Processor{
		config: ProcessorConfig{
			SessionID: "ses-multi-text",
			Model:     &provider.Model{ID: "test-model"},
		},
		tools: &stubToolExecutor{},
		bus:   bus.New(),
	}

	p.messages = []Message{
		{
			ID:        "msg-1",
			SessionID: "ses-multi-text",
			Role:      RoleAssistant,
			Parts: []Part{
				TextPart("First thought."),
				TextPart("Second thought."),
				TextPart("Third thought."),
			},
			CreatedAt: time.Now(),
		},
	}

	req := p.buildRequest()

	if len(req.Messages) != 1 {
		t.Fatalf("expected 1 message, got %d", len(req.Messages))
	}

	content, ok := req.Messages[0].Content.(string)
	if !ok {
		t.Fatalf("expected Content to be string, got %T", req.Messages[0].Content)
	}

	expected := "First thought.\nSecond thought.\nThird thought."
	if content != expected {
		t.Errorf("expected content %q, got %q", expected, content)
	}
}

func TestProcessor_MultiTurnAccumulation(t *testing.T) {
	client := &mockLLMClient{
		responses: []mockResponse{
			{events: []llm.Event{
				{Type: llm.EventTextDelta, Text: "Response 1"},
				{Type: llm.EventFinish, FinishReason: "stop", Usage: &llm.Usage{PromptTokens: 10, CompletionTokens: 5}},
			}},
			{events: []llm.Event{
				{Type: llm.EventTextDelta, Text: "Response 2"},
				{Type: llm.EventFinish, FinishReason: "stop", Usage: &llm.Usage{PromptTokens: 20, CompletionTokens: 5}},
			}},
			{events: []llm.Event{
				{Type: llm.EventTextDelta, Text: "Response 3"},
				{Type: llm.EventFinish, FinishReason: "stop", Usage: &llm.Usage{PromptTokens: 30, CompletionTokens: 5}},
			}},
		},
	}

	b := bus.New()
	defer b.Close()

	p := NewProcessor(ProcessorConfig{
		SessionID:  "ses_multi",
		Model:      &provider.Model{ID: "test-model"},
		Compaction: DefaultCompactionConfig(),
	}, client, &mockToolExecutor{}, b)

	// Turn 1
	r1 := p.Process(context.Background(), "turn 1")
	if r1.Error != nil {
		t.Fatalf("turn 1 error: %v", r1.Error)
	}
	if len(r1.Messages) != 2 {
		t.Fatalf("turn 1: expected 2 messages (user+assistant), got %d", len(r1.Messages))
	}

	// Turn 2 — processor already holds turn 1 messages
	r2 := p.Process(context.Background(), "turn 2")
	if r2.Error != nil {
		t.Fatalf("turn 2 error: %v", r2.Error)
	}
	if len(r2.Messages) != 4 {
		t.Fatalf("turn 2: expected 4 messages, got %d", len(r2.Messages))
	}

	expectedRoles := []Role{RoleUser, RoleAssistant, RoleUser, RoleAssistant}
	for i, msg := range r2.Messages {
		if msg.Role != expectedRoles[i] {
			t.Errorf("message[%d] role=%s, want %s", i, msg.Role, expectedRoles[i])
		}
	}

	// Turn 3
	r3 := p.Process(context.Background(), "turn 3")
	if r3.Error != nil {
		t.Fatalf("turn 3 error: %v", r3.Error)
	}
	if len(r3.Messages) != 6 {
		t.Fatalf("turn 3: expected 6 messages, got %d", len(r3.Messages))
	}

	lastMsg := r3.Messages[len(r3.Messages)-1]
	if lastMsg.Role != RoleAssistant {
		t.Errorf("last message role=%s, want assistant", lastMsg.Role)
	}
	var text string
	for _, part := range lastMsg.Parts {
		if part.Type == PartText {
			text = part.Text
		}
	}
	if text != "Response 3" {
		t.Errorf("last message text=%q, want %q", text, "Response 3")
	}
}

func TestProcessor_MultiTurnWithToolCalls(t *testing.T) {
	client := &mockLLMClient{
		responses: []mockResponse{
			// Turn 1: tool call then text
			{events: []llm.Event{
				{Type: llm.EventToolCallBegin, ToolCallID: "call_1", ToolName: "read"},
				{Type: llm.EventToolCallEnd, ToolCallID: "call_1", ToolName: "read", ToolCallArgs: `{"path":"a.go"}`},
				{Type: llm.EventFinish, FinishReason: "tool_calls"},
			}},
			{events: []llm.Event{
				{Type: llm.EventTextDelta, Text: "Read a.go"},
				{Type: llm.EventFinish, FinishReason: "stop", Usage: &llm.Usage{PromptTokens: 10, CompletionTokens: 5}},
			}},
			// Turn 2: text only
			{events: []llm.Event{
				{Type: llm.EventTextDelta, Text: "No tools needed"},
				{Type: llm.EventFinish, FinishReason: "stop", Usage: &llm.Usage{PromptTokens: 20, CompletionTokens: 3}},
			}},
		},
	}

	tools := &mockToolExecutor{results: map[string]string{"read": "package main"}}
	b := bus.New()
	defer b.Close()

	p := NewProcessor(ProcessorConfig{
		SessionID:       "ses_multi_tool",
		Model:           &provider.Model{ID: "test-model"},
		Compaction:      DefaultCompactionConfig(),
		AutoContinueMax: -1,
	}, client, tools, b)

	// Turn 1: user → tool_call → tool_result → assistant
	r1 := p.Process(context.Background(), "read a.go")
	if r1.Error != nil {
		t.Fatalf("turn 1 error: %v", r1.Error)
	}
	if len(r1.Messages) != 4 {
		t.Fatalf("turn 1: expected 4 messages (user, assistant-tool, tool-result, assistant-text), got %d", len(r1.Messages))
	}

	// Turn 2: processor has all 4 prior messages
	r2 := p.Process(context.Background(), "summarize")
	if r2.Error != nil {
		t.Fatalf("turn 2 error: %v", r2.Error)
	}
	// 4 from turn 1 + user + assistant = 6
	if len(r2.Messages) != 6 {
		t.Fatalf("turn 2: expected 6 messages, got %d", len(r2.Messages))
	}

	// Verify the tool result from turn 1 is still present
	toolResultFound := false
	for _, msg := range r2.Messages {
		for _, part := range msg.Parts {
			if part.Type == PartToolResult && part.ToolResult == "package main" {
				toolResultFound = true
			}
		}
	}
	if !toolResultFound {
		t.Error("tool result from turn 1 not found in turn 2 messages")
	}
}

// --- Issue #222: Panic recovery in tool goroutines ---

// panicToolExecutor panics on Execute to test recovery.
type panicToolExecutor struct{}

func (p *panicToolExecutor) Execute(_ context.Context, name string, _ json.RawMessage, _ string) (string, bool, error) {
	panic("unexpected nil pointer in " + name)
}

func (p *panicToolExecutor) ToolDefs(_ []string) []llm.Tool {
	return nil
}

func TestProcessor_ToolPanicRecovery(t *testing.T) {
	client := &mockLLMClient{
		responses: []mockResponse{
			{events: []llm.Event{
				{Type: llm.EventToolCallBegin, ToolCallID: "call_1", ToolName: "read"},
				{Type: llm.EventToolCallEnd, ToolCallID: "call_1", ToolName: "read", ToolCallArgs: `{"path":"a.go"}`},
				{Type: llm.EventFinish, FinishReason: "tool_calls"},
			}},
			// After the recovered panic result, the model responds with text.
			{events: []llm.Event{
				{Type: llm.EventTextDelta, Text: "Tool failed, stopping."},
				{Type: llm.EventFinish, FinishReason: "stop", Usage: &llm.Usage{PromptTokens: 10, CompletionTokens: 5}},
			}},
		},
	}

	b := bus.New()
	defer b.Close()

	p := NewProcessor(ProcessorConfig{
		SessionID:       "ses_panic",
		Model:           &provider.Model{ID: "test-model"},
		Compaction:      DefaultCompactionConfig(),
		AutoContinueMax: -1,
	}, client, &panicToolExecutor{}, b)

	result := p.Process(context.Background(), "read a.go")
	if result.Error != nil {
		t.Fatalf("unexpected process error: %v", result.Error)
	}

	// The panicking tool should produce a tool result with the panic message,
	// not crash the process.
	foundPanicResult := false
	for _, msg := range result.Messages {
		for _, part := range msg.Parts {
			if part.Type == PartToolResult && part.ToolError {
				if part.ToolResult == "tool panicked: unexpected nil pointer in read" {
					foundPanicResult = true
				}
			}
		}
	}
	if !foundPanicResult {
		t.Error("expected a tool result containing the panic message")
	}
}

func TestRecoverStreamBudget_AsksOnceForTheReport(t *testing.T) {
	client := &mockLLMClient{
		responses: []mockResponse{{
			events: []llm.Event{
				{Type: llm.EventTextDelta, Text: "main.go drops the error"},
				{Type: llm.EventFinish, FinishReason: "stop"},
			},
		}},
	}
	b := bus.New()
	defer b.Close()
	p := NewProcessor(ProcessorConfig{
		SessionID: "ses_test",
		Model:     &provider.Model{ID: "test-model"},
	}, client, &stubToolExecutor{}, b)
	p.SetMessages([]Message{{
		Role:  RoleTool,
		Parts: []Part{ToolResultPart("call", "read", "contents", false)},
	}})

	partial := &Message{Parts: []Part{TextPart("found a bug")}}
	kept, _, err := p.recoverStreamBudget(context.Background(), 1, partial, &TokenUsage{}, llm.ErrStreamBudget)
	if err != nil {
		t.Fatalf("partial answer error: %v", err)
	}
	if !messageHasVisibleAnswer(kept) {
		t.Fatal("expected to keep the partial answer")
	}
	if client.callCount != 0 {
		t.Fatalf("partial answer made %d calls, want 0", client.callCount)
	}

	got, _, err := p.recoverStreamBudget(context.Background(), 2, &Message{
		Parts: []Part{ReasoningPart("thinking forever")},
	}, &TokenUsage{}, llm.ErrStreamBudget)
	if err != nil {
		t.Fatalf("follow-up error: %v", err)
	}
	if got == nil || !strings.Contains(got.Parts[0].Text, "drops the error") {
		t.Fatalf("follow-up answer = %#v", got)
	}
	var nudged bool
	for _, msg := range p.Messages() {
		for _, part := range msg.Parts {
			if part.Type == PartText && part.Text == answerFollowUp {
				nudged = true
			}
		}
	}
	if !nudged {
		t.Fatal("expected one report request")
	}

	_, _, err = p.recoverStreamBudget(context.Background(), 3, &Message{
		Parts: []Part{ReasoningPart("again")},
	}, &TokenUsage{}, llm.ErrStreamBudget)
	if !errors.Is(err, llm.ErrStreamBudget) {
		t.Fatalf("second cap error = %v, want stream budget", err)
	}
	if client.callCount != 1 {
		t.Fatalf("calls = %d, want 1", client.callCount)
	}
}

// A reasoning-loop stop keeps the same partial-answer recovery as a
// stream-budget stop: the partial message (reasoning + visible text) is
// kept and the loop error is surfaced.
func TestRecoverStreamBudget_KeepsPartialAnswerOnReasoningLoop(t *testing.T) {
	client := &mockLLMClient{responses: []mockResponse{}}
	b := bus.New()
	defer b.Close()
	p := NewProcessor(ProcessorConfig{
		SessionID: "ses_loop_partial",
		Model:     &provider.Model{ID: "test-model"},
	}, client, &stubToolExecutor{}, b)
	p.SetMessages([]Message{{
		Role:  RoleTool,
		Parts: []Part{ToolResultPart("call", "read", "contents", false)},
	}})

	partial := &Message{Parts: []Part{
		ReasoningPart("But wait, but wait, but wait..."),
		TextPart("partial answer found"),
	}}
	kept, usage, err := p.recoverStreamBudget(context.Background(), 1, partial, &TokenUsage{}, llm.ErrReasoningLoop)
	if err != nil {
		t.Fatalf("expected partial answer kept with no error, got %v", err)
	}
	if kept == nil || !messageHasVisibleAnswer(kept) {
		t.Fatal("expected the partial answer to be kept")
	}
	if client.callCount != 0 {
		t.Fatalf("kept partial answer made %d calls, want 0", client.callCount)
	}
	_ = usage
}

// --- Issue #749: recoverStreamBudget accumulates token usage ---

func TestRecoverStreamBudget_AccumulatesTokenUsage(t *testing.T) {
	client := &mockLLMClient{
		responses: []mockResponse{{
			events: []llm.Event{
				{Type: llm.EventTextDelta, Text: "here is the report"},
				{Type: llm.EventFinish, FinishReason: "stop", Usage: &llm.Usage{
					PromptTokens:        200,
					CompletionTokens:    50,
					CacheCreationTokens: 30,
					CacheReadTokens:     20,
				}},
			},
		}},
	}
	b := bus.New()
	defer b.Close()
	p := NewProcessor(ProcessorConfig{
		SessionID: "ses_test",
		Model:     &provider.Model{ID: "test-model"},
	}, client, &stubToolExecutor{}, b)
	p.SetMessages([]Message{{
		Role:  RoleTool,
		Parts: []Part{ToolResultPart("call", "read", "contents", false)},
	}})

	firstUsage := &TokenUsage{
		Input:     100,
		Output:    40,
		Reasoning: 10,
		Cache:     CacheUsage{Read: 5, Write: 15},
	}

	// No visible answer triggers the follow-up call.
	got, usage, err := p.recoverStreamBudget(context.Background(), 1, &Message{
		Parts: []Part{ReasoningPart("thinking")},
	}, firstUsage, llm.ErrStreamBudget)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got == nil || !strings.Contains(got.Parts[0].Text, "here is the report") {
		t.Fatalf("unexpected message: %#v", got)
	}

	// Verify both calls' tokens are accumulated.
	if usage.Input != 300 {
		t.Errorf("Input = %d, want 300 (100+200)", usage.Input)
	}
	if usage.Output != 90 {
		t.Errorf("Output = %d, want 90 (40+50)", usage.Output)
	}
	if usage.Reasoning != 10 {
		t.Errorf("Reasoning = %d, want 10 (10+0)", usage.Reasoning)
	}
	if usage.Cache.Read != 25 {
		t.Errorf("Cache.Read = %d, want 25 (5+20)", usage.Cache.Read)
	}
	if usage.Cache.Write != 45 {
		t.Errorf("Cache.Write = %d, want 45 (15+30)", usage.Cache.Write)
	}
}

// --- Issue #728: Compaction summary must use user role ---

func TestProcessor_Compact_SummaryIsAssistantRole(t *testing.T) {
	// The compaction summary must be RoleAssistant to avoid consecutive
	// user messages when preserved[0] is also a user message (#984).
	client := &mockLLMClient{
		responses: []mockResponse{
			{events: []llm.Event{
				{Type: llm.EventTextDelta, Text: "compacted summary"},
				{Type: llm.EventFinish, FinishReason: "stop"},
			}},
		},
	}

	b := bus.New()
	defer b.Close()

	p := NewProcessor(ProcessorConfig{
		SessionID:       "ses_compact_role",
		Model:           &provider.Model{ID: "test-model", Limit: provider.ModelLimit{Context: 100000, Output: 4096}},
		Compaction:      CompactionConfig{MaxPreserve: 500, MaskObservations: true},
		AutoContinueMax: -1,
	}, client, &stubToolExecutor{}, b)

	// Seed enough messages so FindPreserveBoundary returns > 1.
	now := time.Now()
	var msgs []Message
	for i := 0; i < 20; i++ {
		role := RoleUser
		if i%2 == 1 {
			role = RoleAssistant
		}
		msgs = append(msgs, Message{
			ID:        fmt.Sprintf("msg_%d", i),
			SessionID: "ses_compact_role",
			Role:      role,
			Parts:     []Part{TextPart(strings.Repeat("word ", 200))},
			CreatedAt: now.Add(time.Duration(i) * time.Second),
		})
	}
	p.SetMessages(msgs)

	compacted, err := p.Compact(context.Background())
	if err != nil {
		t.Fatalf("Compact error: %v", err)
	}
	if !compacted {
		t.Fatal("expected compaction to occur")
	}

	result := p.Messages()
	if len(result) == 0 {
		t.Fatal("expected at least 1 message after compaction")
	}
	if result[0].Role != RoleAssistant {
		t.Errorf("compaction summary role = %q, want %q", result[0].Role, RoleAssistant)
	}
}

func TestProcessor_Compact_ReasoningOnlyKeepsMessages(t *testing.T) {
	client := &mockLLMClient{
		responses: []mockResponse{
			{events: []llm.Event{
				{Type: llm.EventReasoningDelta, Text: "thinking about the summary"},
			}},
		},
	}

	b := bus.New()
	defer b.Close()

	p := NewProcessor(ProcessorConfig{
		SessionID:       "ses_compact_reasoning",
		Model:           &provider.Model{ID: "test-model", Limit: provider.ModelLimit{Context: 100000, Output: 4096}},
		Compaction:      CompactionConfig{MaxPreserve: 500, MaskObservations: true},
		AutoContinueMax: -1,
	}, client, &stubToolExecutor{}, b)

	now := time.Now()
	var msgs []Message
	for i := 0; i < 20; i++ {
		role := RoleUser
		if i%2 == 1 {
			role = RoleAssistant
		}
		msgs = append(msgs, Message{
			ID:        fmt.Sprintf("msg_%d", i),
			SessionID: "ses_compact_reasoning",
			Role:      role,
			Parts:     []Part{TextPart(strings.Repeat("word ", 200))},
			CreatedAt: now.Add(time.Duration(i) * time.Second),
		})
	}
	p.SetMessages(msgs)
	before := p.Messages()

	compacted, err := p.Compact(context.Background())
	if err == nil {
		t.Fatal("expected error when compaction emits only reasoning")
	}
	if compacted {
		t.Fatal("expected compaction not to replace history")
	}

	after := p.Messages()
	if len(after) != len(before) {
		t.Fatalf("message count = %d, want %d", len(after), len(before))
	}
	for i := range before {
		if after[i].ID != before[i].ID || after[i].Role != before[i].Role {
			t.Fatalf("message %d = %+v, want %+v", i, after[i], before[i])
		}
	}
}

func shortHistory(sessionID string, n int) []Message {
	now := time.Now()
	msgs := make([]Message, n)
	for i := 0; i < n; i++ {
		role := RoleUser
		if i%2 == 1 {
			role = RoleAssistant
		}
		msgs[i] = Message{
			ID:        fmt.Sprintf("msg_%d", i),
			SessionID: sessionID,
			Role:      role,
			Parts:     []Part{TextPart("hi")},
			CreatedAt: now.Add(time.Duration(i) * time.Second),
		}
	}
	return msgs
}

func TestCheckCompaction_UsesPerIterationTokens(t *testing.T) {
	// Each step reports 50k input. Cumulative would be 100k (over the 80k
	// threshold); per-iteration stays under and must not compact.
	client := &mockLLMClient{
		responses: []mockResponse{
			{events: []llm.Event{
				{Type: llm.EventToolCallBegin, ToolCallID: "c1", ToolName: "read"},
				{Type: llm.EventToolCallEnd, ToolCallID: "c1", ToolName: "read", ToolCallArgs: `{"path":"a.go"}`},
				{Type: llm.EventFinish, FinishReason: "tool_calls", Usage: &llm.Usage{PromptTokens: 50000, CompletionTokens: 10}},
			}},
			{events: []llm.Event{
				{Type: llm.EventTextDelta, Text: "done"},
				{Type: llm.EventFinish, FinishReason: "stop", Usage: &llm.Usage{PromptTokens: 50000, CompletionTokens: 5}},
			}},
		},
	}
	b := bus.New()
	defer b.Close()
	p := NewProcessor(ProcessorConfig{
		SessionID:       "ses_per_iter",
		Model:           &provider.Model{ID: "test-model", Limit: provider.ModelLimit{Context: 100000, Output: 4096}},
		Compaction:      DefaultCompactionConfig(),
		AutoContinueMax: -1,
	}, client, &mockToolExecutor{results: map[string]string{"read": "ok"}}, b)

	result := p.Process(context.Background(), "go")
	if result.Error != nil {
		t.Fatalf("Process: %v", result.Error)
	}
	if p.compactionCount != 0 {
		t.Fatalf("compactionCount = %d, want 0 (cumulative would have tripped)", p.compactionCount)
	}
	if p.compacted {
		t.Fatal("history was compacted from cumulative tokens")
	}
}

func TestCheckCompaction_ForcesWhenEstimatorKeepsHistory(t *testing.T) {
	client := &mockLLMClient{
		responses: []mockResponse{
			{events: []llm.Event{
				{Type: llm.EventTextDelta, Text: "summary of earlier reads"},
				{Type: llm.EventFinish, FinishReason: "stop"},
			}},
		},
	}
	b := bus.New()
	defer b.Close()
	p := NewProcessor(ProcessorConfig{
		SessionID: "ses_force",
		Model:     &provider.Model{ID: "test-model", Limit: provider.ModelLimit{Context: 10000, Output: 1024}},
		Compaction: CompactionConfig{
			Auto:        true,
			MaxPreserve: MaxPreserveRecentTokens,
			MaxMessages: 0,
		},
		AutoContinueMax: -1,
	}, client, &stubToolExecutor{}, b)
	p.SetMessages(shortHistory("ses_force", 6))

	if err := p.checkCompaction(context.Background(), TokenUsage{Input: 9000}); err != nil {
		t.Fatalf("checkCompaction: %v", err)
	}
	got := p.Messages()
	if len(got) >= 6 {
		t.Fatalf("message count = %d, want history shrunk", len(got))
	}
	if got[0].Role != RoleAssistant || !strings.Contains(got[0].Parts[0].Text, "summary of earlier reads") {
		t.Fatalf("summary = %+v", got[0])
	}
	if p.compactionCount != 0 {
		t.Fatalf("compactionCount = %d after success, want 0", p.compactionCount)
	}
}

func TestCheckCompaction_StopsWhenForcedSummaryEmpty(t *testing.T) {
	client := &mockLLMClient{
		responses: []mockResponse{
			{events: []llm.Event{
				{Type: llm.EventReasoningDelta, Text: "only thinking"},
			}},
		},
	}
	b := bus.New()
	defer b.Close()
	p := NewProcessor(ProcessorConfig{
		SessionID: "ses_force_empty",
		Model:     &provider.Model{ID: "test-model", Limit: provider.ModelLimit{Context: 10000, Output: 1024}},
		Compaction: CompactionConfig{
			Auto:        true,
			MaxPreserve: MaxPreserveRecentTokens,
			MaxMessages: 0,
		},
		AutoContinueMax: -1,
	}, client, &stubToolExecutor{}, b)
	p.SetMessages(shortHistory("ses_force_empty", 6))

	err := p.checkCompaction(context.Background(), TokenUsage{Input: 9000})
	if err == nil {
		t.Fatal("expected compaction failure to stop the processor")
	}
	if len(p.Messages()) != 6 {
		t.Fatalf("message count = %d, want 6", len(p.Messages()))
	}
}

func TestProcess_CompactionErrorKeepsAssistantMessage(t *testing.T) {
	client := &mockLLMClient{
		responses: []mockResponse{
			{events: []llm.Event{
				{Type: llm.EventTextDelta, Text: "visible answer"},
				{Type: llm.EventFinish, FinishReason: "stop", Usage: &llm.Usage{PromptTokens: 9000, CompletionTokens: 5}},
			}},
		},
	}
	b := bus.New()
	defer b.Close()
	p := NewProcessor(ProcessorConfig{
		SessionID: "ses_keep_asst",
		Model:     &provider.Model{ID: "test-model", Limit: provider.ModelLimit{Context: 10000, Output: 1024}},
		Compaction: CompactionConfig{
			Auto:        true,
			MaxPreserve: MaxPreserveRecentTokens,
			MaxMessages: 0,
		},
		AutoContinueMax: -1,
	}, client, &stubToolExecutor{}, b)
	p.SetMessages(shortHistory("ses_keep_asst", 6))
	p.compactionCount = compactionCircuitBreakerThreshold

	result := p.Process(context.Background(), "continue")
	if result.Error == nil {
		t.Fatal("expected compaction circuit breaker to stop Process")
	}
	found := false
	for _, m := range result.Messages {
		if m.Role == RoleAssistant {
			for _, part := range m.Parts {
				if strings.Contains(part.Text, "visible answer") {
					found = true
				}
			}
		}
	}
	if !found {
		t.Fatalf("assistant message missing from error result: %+v", result.Messages)
	}
}

func TestHandleLLMError_NoProgressDoesNotRetry(t *testing.T) {
	client := &mockLLMClient{
		responses: []mockResponse{
			{events: []llm.Event{
				{Type: llm.EventReasoningDelta, Text: "no text"},
			}},
		},
	}
	b := bus.New()
	defer b.Close()
	p := NewProcessor(ProcessorConfig{
		SessionID:       "ses_overflow_nop",
		Model:           &provider.Model{ID: "test-model", Limit: provider.ModelLimit{Context: 10000, Output: 1024}},
		Compaction:      CompactionConfig{MaxPreserve: MaxPreserveRecentTokens},
		AutoContinueMax: -1,
	}, client, &stubToolExecutor{}, b)
	p.SetMessages(shortHistory("ses_overflow_nop", 6))

	result := p.handleLLMError(context.Background(), errors.New("context_length_exceeded"), TokenUsage{}, 1)
	if result == nil {
		t.Fatal("expected stop (not retry) when forced compaction makes no progress")
	}
	if result.Error == nil {
		t.Fatal("expected error when forced compaction fails")
	}
}

func intPtr(n int) *int { return &n }

func TestClampMaxTokens(t *testing.T) {
	tests := []struct {
		name      string
		maxTokens *int
		model     *provider.Model
		want      *int
	}{
		{"normal clamp", intPtr(32768), &provider.Model{Limit: provider.ModelLimit{Output: 8192}}, intPtr(8192)},
		{"fallback to context", intPtr(32768), &provider.Model{Limit: provider.ModelLimit{Context: 16384}}, intPtr(16384)},
		{"both zero no-op", intPtr(32768), &provider.Model{Limit: provider.ModelLimit{}}, intPtr(32768)},
		{"nil model no-op", intPtr(32768), nil, intPtr(32768)},
		{"under limit no-op", intPtr(4096), &provider.Model{Limit: provider.ModelLimit{Output: 8192}}, intPtr(4096)},
		{"nil MaxTokens no-op", nil, &provider.Model{Limit: provider.ModelLimit{Output: 8192}}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := llm.Request{MaxTokens: tt.maxTokens}
			clampMaxTokens(&req, tt.model)
			if tt.want == nil {
				if req.MaxTokens != nil {
					t.Errorf("expected nil MaxTokens, got %d", *req.MaxTokens)
				}
			} else if req.MaxTokens == nil {
				t.Errorf("expected %d, got nil", *tt.want)
			} else if *req.MaxTokens != *tt.want {
				t.Errorf("got %d, want %d", *req.MaxTokens, *tt.want)
			}
		})
	}
}

func TestRecoverStreamBudget_SurfacesReasoning(t *testing.T) {
	// The retry also hits ErrStreamBudget, with reasoning but no visible text.
	client := &mockLLMClient{
		responses: []mockResponse{{
			events: []llm.Event{
				{Type: llm.EventReasoningDelta, Text: "deep analysis of the problem"},
				{Type: llm.EventError, Error: llm.ErrStreamBudget},
			},
		}},
	}
	b := bus.New()
	defer b.Close()
	p := NewProcessor(ProcessorConfig{
		SessionID: "ses_reason",
		Model:     &provider.Model{ID: "test-model"},
	}, client, &stubToolExecutor{}, b)
	p.SetMessages([]Message{{
		Role:  RoleTool,
		Parts: []Part{ToolResultPart("call", "read", "contents", false)},
	}})

	got, _, err := p.recoverStreamBudget(context.Background(), 1, &Message{
		Parts: []Part{ReasoningPart("initial thinking")},
	}, &TokenUsage{}, llm.ErrStreamBudget)
	if err != nil {
		t.Fatalf("expected nil error when reasoning is surfaced, got: %v", err)
	}
	if got == nil {
		t.Fatal("expected non-nil message")
	}
	found := false
	for _, part := range got.Parts {
		if part.Type == PartText && strings.HasPrefix(part.Text, "[From model reasoning] ") {
			found = true
			if !strings.Contains(part.Text, "deep analysis of the problem") {
				t.Errorf("reasoning text not surfaced: %q", part.Text)
			}
		}
	}
	if !found {
		t.Fatal("expected reasoning to be surfaced as text part")
	}
}

func TestRecoverStreamBudget_NilUsageOnRecoveryFailure(t *testing.T) {
	client := &mockLLMClient{
		responses: []mockResponse{
			{err: errors.New("upstream unavailable")},
		},
	}
	b := bus.New()
	defer b.Close()
	p := NewProcessor(ProcessorConfig{
		SessionID: "ses_nil_usage",
		Model:     &provider.Model{ID: "test-model"},
	}, client, &stubToolExecutor{}, b)
	p.SetMessages([]Message{{
		Role:  RoleTool,
		Parts: []Part{ToolResultPart("call", "read", "contents", false)},
	}})

	got, usage, err := p.recoverStreamBudget(context.Background(), 1, &Message{
		Parts: []Part{ReasoningPart("thinking")},
	}, nil, llm.ErrStreamBudget)
	if err == nil {
		t.Fatal("expected recovery error")
	}
	if usage == nil {
		t.Fatal("expected non-nil usage even when both calls lack usage")
	}
	if got != nil && messageHasVisibleAnswer(got) {
		t.Fatalf("unexpected answer: %#v", got)
	}
}

// --- Issue #984: Consecutive same-role merge in buildRequest ---

func TestBuildRequest_MergesConsecutiveSameRole(t *testing.T) {
	tests := []struct {
		name      string
		messages  []Message
		sysprompt string
		wantRoles []string
	}{
		{
			name: "two consecutive user messages merged",
			messages: []Message{
				{ID: "m1", Role: RoleUser, Parts: []Part{TextPart("first")}},
				{ID: "m2", Role: RoleUser, Parts: []Part{TextPart("second")}},
			},
			wantRoles: []string{"user"},
		},
		{
			name: "user then assistant kept separate",
			messages: []Message{
				{ID: "m1", Role: RoleUser, Parts: []Part{TextPart("question")}},
				{ID: "m2", Role: RoleAssistant, Parts: []Part{TextPart("answer")}},
			},
			wantRoles: []string{"user", "assistant"},
		},
		{
			name: "assistant with tool calls not merged with assistant text",
			messages: []Message{
				{ID: "m1", Role: RoleAssistant, Parts: []Part{ToolCallPart("tc1", "read", `{"path":"a"}`)}},
				{ID: "m2", Role: RoleAssistant, Parts: []Part{TextPart("done")}},
			},
			wantRoles: []string{"assistant", "assistant"},
		},
		{
			name: "post-compaction: system, assistant summary, user prompt",
			messages: []Message{
				{ID: "m1", Role: RoleAssistant, Parts: []Part{TextPart("summary")}},
				{ID: "m2", Role: RoleUser, Parts: []Part{TextPart("new prompt")}},
			},
			sysprompt: "sys",
			wantRoles: []string{"system", "assistant", "user"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &Processor{
				config: ProcessorConfig{
					SessionID:    "ses-merge",
					SystemPrompt: tt.sysprompt,
					Model:        &provider.Model{ID: "test-model"},
				},
				tools: &stubToolExecutor{},
				bus:   bus.New(),
			}
			p.messages = tt.messages

			req := p.buildRequest()

			if len(req.Messages) != len(tt.wantRoles) {
				t.Fatalf("expected %d messages, got %d", len(tt.wantRoles), len(req.Messages))
			}
			for i, wantRole := range tt.wantRoles {
				if req.Messages[i].Role != wantRole {
					t.Errorf("message[%d].Role = %q, want %q", i, req.Messages[i].Role, wantRole)
				}
			}
		})
	}
}

func TestBuildRequest_MergedContentJoined(t *testing.T) {
	p := &Processor{
		config: ProcessorConfig{
			SessionID: "ses-merge-content",
			Model:     &provider.Model{ID: "test-model"},
		},
		tools: &stubToolExecutor{},
		bus:   bus.New(),
	}
	p.messages = []Message{
		{ID: "m1", Role: RoleUser, Parts: []Part{TextPart("alpha")}},
		{ID: "m2", Role: RoleUser, Parts: []Part{TextPart("beta")}},
	}

	req := p.buildRequest()
	if len(req.Messages) != 1 {
		t.Fatalf("expected 1 message, got %d", len(req.Messages))
	}
	content, ok := req.Messages[0].Content.(string)
	if !ok {
		t.Fatalf("expected string content, got %T", req.Messages[0].Content)
	}
	if content != "alpha\n\nbeta" {
		t.Errorf("merged content = %q, want %q", content, "alpha\n\nbeta")
	}
}

// --- Issue #985: Empty LLM response detection ---

func TestProcessorLoop_EmptyResponse_ReturnsError(t *testing.T) {
	t.Run("no prior tool calls returns error", func(t *testing.T) {
		// Model returns empty response (no text, no tool calls).
		client := &mockLLMClient{
			responses: []mockResponse{
				{events: []llm.Event{
					{Type: llm.EventFinish, FinishReason: "stop", Usage: &llm.Usage{PromptTokens: 10, CompletionTokens: 0}},
				}},
			},
		}

		b := bus.New()
		defer b.Close()

		sub := b.Subscribe("session.warning")
		defer sub.Unsubscribe()

		p := NewProcessor(ProcessorConfig{
			SessionID:       "ses_empty",
			Model:           &provider.Model{ID: "test-model"},
			Compaction:      DefaultCompactionConfig(),
			AutoContinueMax: -1,
		}, client, &stubToolExecutor{}, b)

		result := p.Process(context.Background(), "hello")
		if result.Error == nil {
			t.Fatal("expected error for empty response")
		}
		if !strings.Contains(result.Error.Error(), "empty response") {
			t.Errorf("error = %q, want it to contain 'empty response'", result.Error)
		}

		// Verify bus received a warning event.
		select {
		case evt := <-sub.C:
			m, ok := evt.Properties.(map[string]any)
			if !ok {
				t.Fatalf("expected map properties, got %T", evt.Properties)
			}
			if _, ok := m["message"]; !ok {
				t.Error("expected 'message' key in warning event")
			}
		default:
			t.Error("expected session.warning event for empty response")
		}
	})

	t.Run("with prior tool calls returns normally", func(t *testing.T) {
		// Model does a tool call, gets result, then returns empty text.
		// Since hadPriorToolCalls is true, this should NOT error.
		client := &mockLLMClient{
			responses: []mockResponse{
				// First response: tool call
				{events: []llm.Event{
					{Type: llm.EventToolCallBegin, ToolCallID: "call_1", ToolName: "read"},
					{Type: llm.EventToolCallEnd, ToolCallID: "call_1", ToolName: "read", ToolCallArgs: `{"path":"a.go"}`},
					{Type: llm.EventFinish, FinishReason: "tool_calls"},
				}},
				// Second response: empty (no text, no tool calls)
				{events: []llm.Event{
					{Type: llm.EventFinish, FinishReason: "stop", Usage: &llm.Usage{PromptTokens: 10, CompletionTokens: 0}},
				}},
			},
		}

		tools := &mockToolExecutor{
			results: map[string]string{"read": "file contents"},
		}

		b := bus.New()
		defer b.Close()

		p := NewProcessor(ProcessorConfig{
			SessionID:       "ses_empty_with_tools",
			Model:           &provider.Model{ID: "test-model"},
			Compaction:      DefaultCompactionConfig(),
			AutoContinueMax: -1,
		}, client, tools, b)

		result := p.Process(context.Background(), "read file")
		if result.Error != nil {
			t.Fatalf("unexpected error: %v", result.Error)
		}
	})
}
