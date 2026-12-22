package agent

import (
	"context"
	"errors"
	"strings"
	"testing"

	"goagent/internal/llm"
	"goagent/internal/tool"
)

// fakeModel returns scripted responses and records the prompts it receives.
type fakeModel struct {
	responses []llm.Message
	err       error
	calls     int
	prompts   [][]llm.Message
}

func (f *fakeModel) Chat(ctx context.Context, messages []llm.Message, tools []llm.ToolSpec, onDelta func(string)) (llm.Message, error) {
	f.calls++
	f.prompts = append(f.prompts, messages)
	if f.err != nil {
		return llm.Message{}, f.err
	}
	if f.calls <= len(f.responses) {
		resp := f.responses[f.calls-1]
		if onDelta != nil && resp.Content != "" {
			onDelta(resp.Content)
		}
		return resp, nil
	}
	return llm.Message{Role: llm.RoleAssistant, Content: "done"}, nil
}

func newTestRegistry(t *testing.T) *tool.Registry {
	t.Helper()
	r := tool.NewRegistry()
	if err := tool.Calculator(r); err != nil {
		t.Fatalf("Calculator: %v", err)
	}
	return r
}

func TestAgentRun(t *testing.T) {
	toolCall := func(name, args string) llm.ToolCall {
		return llm.ToolCall{
			ID: "call_1", Type: "function",
			Function: llm.FunctionCall{Name: name, Arguments: args},
		}
	}

	tests := []struct {
		name       string
		responses  []llm.Message
		modelErr   error
		maxTurns   int
		wantAnswer string
		wantErrIs  error
		wantErrMsg string
		wantCalls  int
	}{
		{
			name:       "final answer without tools",
			responses:  []llm.Message{{Role: llm.RoleAssistant, Content: "42"}},
			wantAnswer: "42",
			wantCalls:  1,
		},
		{
			name: "tool call then final answer",
			responses: []llm.Message{
				{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{toolCall("calculator", `{"a":6,"b":7,"op":"multiply"}`)}},
				{Role: llm.RoleAssistant, Content: "The answer is 42."},
			},
			wantAnswer: "The answer is 42.",
			wantCalls:  2,
		},
		{
			name: "unknown tool error fed back to model",
			responses: []llm.Message{
				{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{toolCall("missing", `{}`)}},
				{Role: llm.RoleAssistant, Content: "I cannot do that."},
			},
			wantAnswer: "I cannot do that.",
			wantCalls:  2,
		},
		{
			name: "exceeds max turns",
			responses: []llm.Message{
				{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{toolCall("calculator", `{"a":1,"b":1,"op":"add"}`)}},
			},
			maxTurns:  1,
			wantErrIs: ErrMaxTurns,
			wantCalls: 1,
		},
		{
			name:       "model error wrapped with turn",
			modelErr:   errors.New("network down"),
			wantErrMsg: "turn 1: chat: network down",
			wantCalls:  1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeModel{responses: tt.responses, err: tt.modelErr}
			opts := []Option{}
			if tt.maxTurns > 0 {
				opts = append(opts, WithMaxTurns(tt.maxTurns))
			}
			ag := New(fake, newTestRegistry(t), opts...)

			got, err := ag.Run(context.Background(), "question")

			if tt.wantErrIs != nil || tt.wantErrMsg != "" {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				if tt.wantErrIs != nil && !errors.Is(err, tt.wantErrIs) {
					t.Errorf("error = %v, want errors.Is %v", err, tt.wantErrIs)
				}
				if tt.wantErrMsg != "" && err.Error() != tt.wantErrMsg {
					t.Errorf("error = %q, want %q", err.Error(), tt.wantErrMsg)
				}
				return
			}
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			if got != tt.wantAnswer {
				t.Errorf("answer = %q, want %q", got, tt.wantAnswer)
			}
			if fake.calls != tt.wantCalls {
				t.Errorf("model calls = %d, want %d", fake.calls, tt.wantCalls)
			}
		})
	}
}

func TestOptions(t *testing.T) {
	t.Run("system prompt and onDelta are applied", func(t *testing.T) {
		fake := &fakeModel{responses: []llm.Message{{Role: llm.RoleAssistant, Content: "ok"}}}
		var streamed strings.Builder
		ag := New(fake, newTestRegistry(t),
			WithSystemPrompt("custom system"),
			WithOnDelta(func(s string) { streamed.WriteString(s) }),
		)
		if _, err := ag.Run(context.Background(), "q"); err != nil {
			t.Fatalf("Run: %v", err)
		}
		if got := fake.prompts[0][0].Content; got != "custom system" {
			t.Errorf("system prompt = %q, want %q", got, "custom system")
		}
		if streamed.String() != "ok" {
			t.Errorf("streamed = %q, want ok", streamed.String())
		}
	})
	t.Run("maxTurns ignores non-positive", func(t *testing.T) {
		ag := New(&fakeModel{}, newTestRegistry(t), WithMaxTurns(0))
		if ag.maxTurns != 8 {
			t.Errorf("maxTurns = %d, want default 8", ag.maxTurns)
		}
	})
}

func TestAgentRunContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	fake := &fakeModel{}
	ag := New(fake, newTestRegistry(t))

	_, err := ag.Run(ctx, "question")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if fake.calls != 0 {
		t.Errorf("model calls = %d, want 0 (must exit before calling model)", fake.calls)
	}
}

func TestToolResultAppearsInPrompt(t *testing.T) {
	fake := &fakeModel{responses: []llm.Message{
		{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{{
			ID: "call_x", Type: "function",
			Function: llm.FunctionCall{Name: "calculator", Arguments: `{"a":2,"b":3,"op":"add"}`},
		}}},
		{Role: llm.RoleAssistant, Content: "done"},
	}}
	ag := New(fake, newTestRegistry(t))
	if _, err := ag.Run(context.Background(), "compute"); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(fake.prompts) != 2 {
		t.Fatalf("prompts = %d, want 2", len(fake.prompts))
	}
	second := fake.prompts[1]
	last := second[len(second)-1]
	if last.Role != llm.RoleTool || last.ToolCallID != "call_x" || last.Content != "5" {
		t.Fatalf("last message = %+v, want tool result with id call_x and content 5", last)
	}
	if !strings.Contains(second[0].Content, "helpful") {
		t.Errorf("system prompt missing in second turn: %+v", second[0])
	}
}
