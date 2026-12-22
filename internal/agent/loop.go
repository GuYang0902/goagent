// Package agent implements the ReAct (reason + act) loop.
package agent

import (
	"context"
	"errors"
	"fmt"

	"goagent/internal/llm"
	"goagent/internal/tool"
)

// ErrMaxTurns is returned when no final answer is produced in time.
var ErrMaxTurns = errors.New("agent exceeded max turns")

// Model is the smallest model capability the agent depends on. Depending on
// this interface (not *llm.Client) makes the loop testable with a fake.
type Model interface {
	Chat(ctx context.Context, messages []llm.Message, tools []llm.ToolSpec, onDelta func(string)) (llm.Message, error)
}

// Agent drives a model and a tool registry in a loop.
type Agent struct {
	model    Model
	tools    *tool.Registry
	maxTurns int
	system   string
	onDelta  func(string)
}

// Option customises an Agent at construction time.
type Option func(*Agent)

// WithSystemPrompt sets the system instruction.
func WithSystemPrompt(s string) Option {
	return func(a *Agent) { a.system = s }
}

// WithMaxTurns bounds the number of model calls per Run.
func WithMaxTurns(n int) Option {
	return func(a *Agent) {
		if n > 0 {
			a.maxTurns = n
		}
	}
}

// WithOnDelta streams text fragments to the caller as they arrive.
func WithOnDelta(fn func(string)) Option {
	return func(a *Agent) { a.onDelta = fn }
}

// New builds an Agent with sensible defaults.
func New(model Model, tools *tool.Registry, opts ...Option) *Agent {
	a := &Agent{
		model:    model,
		tools:    tools,
		maxTurns: 8,
		system:   "You are a helpful assistant. Use tools when needed.",
	}
	for _, opt := range opts {
		opt(a)
	}
	return a
}

// Run executes one ReAct loop for a single user input:
// reason (call model) -> act (invoke tools) -> observe (feed results back).
func (a *Agent) Run(ctx context.Context, input string) (string, error) {
	messages := []llm.Message{
		{Role: llm.RoleSystem, Content: a.system},
		{Role: llm.RoleUser, Content: input},
	}

	for turn := 1; turn <= a.maxTurns; turn++ {
		// Check cancellation at the top of every iteration: goroutines must
		// have a clear exit path.
		if err := ctx.Err(); err != nil {
			return "", err
		}

		assistant, err := a.model.Chat(ctx, messages, a.tools.Specs(), a.onDelta)
		if err != nil {
			return "", fmt.Errorf("turn %d: chat: %w", turn, err)
		}
		messages = append(messages, assistant)

		// No tool calls means the model produced its final answer.
		if len(assistant.ToolCalls) == 0 {
			return assistant.Content, nil
		}

		for _, call := range assistant.ToolCalls {
			result, err := a.tools.Invoke(ctx, call.Function.Name, call.Function.Arguments)
			if err != nil {
				// Feed the error back so the model can correct itself.
				result = fmt.Sprintf("error: %v", err)
			}
			messages = append(messages, llm.Message{
				Role:       llm.RoleTool,
				ToolCallID: call.ID,
				Content:    result,
			})
		}
	}

	return "", fmt.Errorf("%w (%d turns)", ErrMaxTurns, a.maxTurns)
}
