package session

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"github.com/bobbyjohnstx/tinycode/internal/bus"
	"github.com/bobbyjohnstx/tinycode/internal/llm"
	"github.com/bobbyjohnstx/tinycode/internal/permission"
	"github.com/bobbyjohnstx/tinycode/internal/provider"
)

const (
	maxIterations                   = 200
	maxConsecutiveToolFailures      = 10
	consecutiveToolFailureWarnEvery = 3
)

type ProcessorConfig struct {
	SessionID       string
	Agent           string
	Model           *provider.Model
	MaxSubagents    int
	SystemPrompt    string
	Compaction      CompactionConfig
	AgentPerms      []string
	DoomThreshold   int
	GoalActive      bool // when true, doomThreshold uses GoalDoomThreshold(base)
	AutoContinueMax int
	Directory       string
	// CompactionFailures seeds the durable compact breaker across prompts.
	CompactionFailures int
	CompactionModel    string
	SmallModel         string
	Temperature        *float64
	TopP               *float64
	MaxTokens          *int
	MaxIterations      int
	TokenBudget        int
	ThinkingBudget     *int
	// VLLMThinkingTokenBudget is the default thinking_token_budget for vLLM
	// models from provider.vllm.options.thinking_token_budget (nil = unset).
	VLLMThinkingTokenBudget *int
	// ThinkingBudgetDisabled is seeded when a prior request in this session
	// was rejected by vLLM for setting thinking_token_budget.
	ThinkingBudgetDisabled bool
	Perms                  *permission.Service
	Ruleset                permission.Ruleset
	UserDisplayText        string
	// OnAgentSwitch is called when the active agent changes (e.g. plan_enter/plan_exit).
	// The callback receives the new agent name. Used to update agent-scoped hooks.
	OnAgentSwitch func(newAgent string)
}

type Processor struct {
	config                 ProcessorConfig
	client                 llm.Client
	tools                  ToolExecutor
	bus                    *bus.Bus
	messages               []Message
	priorSummary           string
	compactionCount        int
	elisionDone            bool
	aborted                bool
	compacted              bool
	recentToolCalls        []ToolCallSignature
	autoContinueCount      int
	answerFollowUpUsed     bool
	userExtraParts         []Part
	thinkingBudgetDisabled bool
	mu                     sync.Mutex
}

func NewProcessor(config ProcessorConfig, client llm.Client, tools ToolExecutor, eventBus *bus.Bus) *Processor {
	return &Processor{
		config:                 config,
		client:                 client,
		tools:                  tools,
		bus:                    eventBus,
		compactionCount:        config.CompactionFailures,
		thinkingBudgetDisabled: config.ThinkingBudgetDisabled,
	}
}

// CompactionFailures returns consecutive compact failures (for durable budget).
func (p *Processor) CompactionFailures() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.compactionCount
}

// ThinkingBudgetDisabled reports whether thinking_token_budget must be omitted
// from all further requests in this session (a vLLM 400 disabled it).
func (p *Processor) ThinkingBudgetDisabled() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.thinkingBudgetDisabled
}

// RecentToolCalls returns the doom-loop window (for carry across prompts).
func (p *Processor) RecentToolCalls() []ToolCallSignature {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]ToolCallSignature(nil), p.recentToolCalls...)
}

// SetRecentToolCalls seeds the doom-loop window from a prior prompt.
func (p *Processor) SetRecentToolCalls(sigs []ToolCallSignature) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.recentToolCalls = append([]ToolCallSignature(nil), sigs...)
}

func (p *Processor) SetMessages(messages []Message) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.messages = messages
}

// SetUserExtraParts sets additional parts (e.g. images) to include in the
// next user message alongside the text.
func (p *Processor) SetUserExtraParts(parts []Part) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.userExtraParts = parts
}

func (p *Processor) Messages() []Message {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]Message(nil), p.messages...)
}

func (p *Processor) Abort() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.aborted = true
}

func (p *Processor) isAborted() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.aborted
}

func (p *Processor) maxIter() int {
	if p.config.MaxIterations > 0 {
		return p.config.MaxIterations
	}
	return maxIterations
}

type ProcessResult struct {
	Messages  []Message
	Usage     TokenUsage
	Error     error
	Aborted   bool
	Compacted bool   // true if history was compacted during this turn
	Agent     string // current agent name; differs from the input agent when plan_enter/plan_exit switched mid-turn
}

// Process runs the main processor loop. Helper methods are in processor_loop.go.
func (p *Processor) Process(ctx context.Context, userMessage string) *ProcessResult {
	return p.ProcessWithID(ctx, userMessage, "")
}

func (p *Processor) ProcessWithID(ctx context.Context, userMessage, messageID string) (result *ProcessResult) {
	defer func() {
		if result != nil {
			p.mu.Lock()
			result.Compacted = p.compacted
			result.Agent = p.config.Agent
			p.mu.Unlock()
		}
	}()

	p.mu.Lock()
	p.aborted = false
	p.elisionDone = false
	p.autoContinueCount = 0
	p.answerFollowUpUsed = false
	p.compacted = false
	p.mu.Unlock()

	p.addUserMessage(userMessage, messageID)

	totalUsage := TokenUsage{}
	var consecutiveToolFailures int
	var hadPriorToolCalls bool
	var toolIntentRetried bool
	iteration := 0

	for {
		iteration++
		if iteration > p.maxIter() {
			return &ProcessResult{
				Messages: p.Messages(),
				Usage:    totalUsage,
				Error:    fmt.Errorf("processor exceeded %d iterations", p.maxIter()),
			}
		}
		slog.Info("processor loop iteration", "sessionID", p.config.SessionID, "iteration", iteration, "messageCount", len(p.Messages()))

		if result := p.checkAbortAndContext(ctx, iteration, totalUsage); result != nil {
			return result
		}

		assistantMsg, usage, stepErr := p.runLLMStep(ctx, iteration)
		assistantMsg, usage, stepErr = p.recoverStreamBudget(ctx, iteration, assistantMsg, usage, stepErr)

		if stepErr != nil {
			if result := p.handleLLMError(ctx, stepErr, totalUsage, iteration); result != nil {
				return result
			}
			continue
		}

		totalUsage.Input += usage.Input
		totalUsage.Output += usage.Output
		totalUsage.Reasoning += usage.Reasoning
		totalUsage.Cache.Read += usage.Cache.Read
		totalUsage.Cache.Write += usage.Cache.Write

		if p.config.TokenBudget > 0 && totalUsage.Input+totalUsage.Output > p.config.TokenBudget {
			slog.Warn("token budget exceeded", "sessionID", p.config.SessionID, "budget", p.config.TokenBudget, "used", totalUsage.Input+totalUsage.Output)
			return &ProcessResult{
				Messages: p.Messages(),
				Usage:    totalUsage,
				Error:    fmt.Errorf("token budget exceeded: used %d of %d", totalUsage.Input+totalUsage.Output, p.config.TokenBudget),
			}
		}

		assistantMsg.Tokens = &MsgUsage{
			Input:     usage.Input,
			Output:    usage.Output,
			Reasoning: usage.Reasoning,
			Cache: CacheUsage{
				Read:  usage.Cache.Read,
				Write: usage.Cache.Write,
			},
		}

		p.mu.Lock()
		p.messages = append(p.messages, *assistantMsg)
		p.mu.Unlock()

		p.bus.Publish("session.message", map[string]any{
			"sessionID": p.config.SessionID,
			"message":   *assistantMsg,
		})

		if err := p.checkCompaction(ctx, *usage); err != nil {
			return &ProcessResult{
				Messages: p.Messages(),
				Usage:    totalUsage,
				Error:    err,
			}
		}

		toolCalls := extractToolCalls(assistantMsg)
		hadToolCalls := len(toolCalls) > 0
		p.logLLMResponse(assistantMsg, toolCalls, usage, iteration)

		if len(toolCalls) == 0 {
			lastTextLen := 0
			for _, part := range assistantMsg.Parts {
				if part.Type == PartText {
					lastTextLen += len(part.Text)
				}
			}
			if p.tryAutoContinue(hadPriorToolCalls, lastTextLen) {
				continue
			}
			// Detect model describing tool actions in text without calling tools.
			// Inject a system hint so the next turn nudges the model to use tools.
			// Only retry once to avoid infinite loops with models that keep talking.
			if !toolIntentRetried {
				if text := extractAssistantText(assistantMsg); detectToolIntent(text) {
					toolIntentRetried = true
					slog.Warn("tool intent detected in text without tool_call",
						"sessionID", p.config.SessionID, "iteration", iteration)
					p.bus.Publish("session.warning", map[string]any{
						"sessionID": p.config.SessionID,
						"message":   "Model described a file operation but did not call a tool. Retrying with a hint.",
					})
					p.injectToolIntentHint()
					continue
				}
			}
			if !messageHasVisibleAnswer(assistantMsg) && !hadPriorToolCalls && !messageHasReasoning(assistantMsg) {
				slog.Warn("empty LLM response", "sessionID", p.config.SessionID, "iteration", iteration)
				p.bus.Publish("session.warning", map[string]any{
					"sessionID": p.config.SessionID,
					"message":   "Model returned an empty response — try rephrasing, starting a new session, or switching models.",
				})
				return &ProcessResult{
					Messages: p.Messages(),
					Usage:    totalUsage,
					Error:    fmt.Errorf("model returned empty response"),
				}
			}
			slog.Info("processor done (no tool calls)", "sessionID", p.config.SessionID, "iteration", iteration)
			return &ProcessResult{
				Messages: p.Messages(),
				Usage:    totalUsage,
			}
		}

		if result := p.checkDoomLoop(toolCalls, totalUsage); result != nil {
			return result
		}

		stop, result, failures := p.runToolCalls(ctx, toolCalls, totalUsage, consecutiveToolFailures, iteration)
		consecutiveToolFailures = failures
		if stop {
			return result
		}

		// Check abort immediately after tool execution so we don't start
		// another LLM call when the user has already pressed escape.
		if result := p.checkAbortAndContext(ctx, iteration, totalUsage); result != nil {
			return result
		}

		hadPriorToolCalls = hadToolCalls
	}
}
