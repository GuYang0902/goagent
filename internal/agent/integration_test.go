package agent

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"goagent/internal/llm"
	"goagent/internal/tool"
)

// TestAgentEndToEndWithMockServer exercises the full chain: agent loop ->
// llm client (real HTTP/SSE) -> tool registry -> back to model -> final answer.
func TestAgentEndToEndWithMockServer(t *testing.T) {
	var calls atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct {
				Role string `json:"role"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode request: %v", err)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")

		n := calls.Add(1)
		switch n {
		case 1:
			// First turn: ask to call the calculator tool.
			_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"Let me compute. \"}}]}\n\n"))
			_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"call_1\",\"type\":\"function\",\"function\":{\"name\":\"calculator\",\"arguments\":\"{\\\"a\\\":12,\\\"b\\\":7,\\\"op\\\":\\\"multiply\\\"}\"}}]}}]}\n\n"))
			_, _ = w.Write([]byte("data: [DONE]\n\n"))
		case 2:
			// Second turn: model sees tool result and answers.
			if len(req.Messages) == 0 || req.Messages[len(req.Messages)-1].Role != "tool" {
				t.Errorf("second turn missing tool result message: %+v", req.Messages)
			}
			_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"The answer is 84.\"}}]}\n\n"))
			_, _ = w.Write([]byte("data: [DONE]\n\n"))
		default:
			t.Errorf("unexpected call %d", n)
		}
	}))
	defer srv.Close()

	client := llm.New(srv.URL, "test-key", "test-model")
	registry := tool.NewRegistry()
	if err := tool.Calculator(registry); err != nil {
		t.Fatalf("Calculator: %v", err)
	}

	var streamed strings.Builder
	ag := New(client, registry,
		WithMaxTurns(5),
		WithOnDelta(func(s string) { streamed.WriteString(s) }),
	)

	answer, err := ag.Run(context.Background(), "What is 12 times 7?")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if answer != "The answer is 84." {
		t.Errorf("answer = %q, want %q", answer, "The answer is 84.")
	}
	if !strings.Contains(streamed.String(), "Let me compute.") {
		t.Errorf("streaming missed first-turn delta: %q", streamed.String())
	}
	if calls.Load() != 2 {
		t.Errorf("http calls = %d, want 2", calls.Load())
	}
}
