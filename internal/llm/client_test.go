package llm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientChat(t *testing.T) {
	const sse = "data: {\"choices\":[{\"delta\":{\"content\":\"Hi\"}}]}\n\n" +
		"data: [DONE]\n\n"

	t.Run("success", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/chat/completions" {
				t.Errorf("path = %s", r.URL.Path)
			}
			if got := r.Header.Get("Authorization"); got != "Bearer test-key" {
				t.Errorf("Authorization = %q", got)
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte(sse))
		}))
		defer srv.Close()

		client := New(srv.URL, "test-key", "test-model")
		var deltas strings.Builder
		msg, err := client.Chat(context.Background(), []Message{{Role: RoleUser, Content: "hello"}}, nil, func(s string) {
			deltas.WriteString(s)
		})
		if err != nil {
			t.Fatalf("Chat: %v", err)
		}
		if msg.Content != "Hi" || deltas.String() != "Hi" {
			t.Errorf("content = %q, deltas = %q", msg.Content, deltas.String())
		}
	})

	t.Run("non-200 status", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
		}))
		defer srv.Close()

		client := New(srv.URL, "bad", "test-model")
		if _, err := client.Chat(context.Background(), nil, nil, nil); err == nil {
			t.Fatal("expected error for non-200 response")
		}
	})
}

func TestParseStream(t *testing.T) {
	tests := []struct {
		name      string
		payload   string
		wantText  string
		wantName  string
		wantArgs  string
		wantCalls int
		wantErr   bool
	}{
		{
			name: "text only",
			payload: "data: {\"choices\":[{\"delta\":{\"content\":\"Hello\"}}]}\n\n" +
				"data: {\"choices\":[{\"delta\":{\"content\":\" world\"}}]}\n\n" +
				"data: [DONE]\n\n",
			wantText: "Hello world",
		},
		{
			name: "tool call accumulated across chunks",
			payload: "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"call_1\",\"type\":\"function\",\"function\":{\"name\":\"calc\",\"arguments\":\"{\\\"a\\\":\"}}]}}]}\n\n" +
				"data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"function\":{\"arguments\":\"1,\\\"b\\\":2}\"}}]}}]}\n\n" +
				"data: [DONE]\n\n",
			wantName:  "calc",
			wantArgs:  `{"a":1,"b":2}`,
			wantCalls: 1,
		},
		{
			name: "text and two tool calls",
			payload: "data: {\"choices\":[{\"delta\":{\"content\":\"thinking\"}}]}\n\n" +
				"data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"c0\",\"type\":\"function\",\"function\":{\"name\":\"first\",\"arguments\":\"{}\"}}]}}]}\n\n" +
				"data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":1,\"id\":\"c1\",\"type\":\"function\",\"function\":{\"name\":\"second\",\"arguments\":\"{}\"}}]}}]}\n\n" +
				"data: [DONE]\n\n",
			wantText:  "thinking",
			wantCalls: 2,
			wantName:  "first",
		},
		{
			name:    "api error in stream",
			payload: "data: {\"error\":{\"message\":\"rate limited\"}}\n\n",
			wantErr: true,
		},
		{
			name:    "malformed json chunk",
			payload: "data: not-json\n\n",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var deltas strings.Builder
			msg, err := parseStream(strings.NewReader(tt.payload), func(s string) {
				deltas.WriteString(s)
			})
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("parseStream: %v", err)
			}
			if msg.Content != tt.wantText {
				t.Errorf("content = %q, want %q", msg.Content, tt.wantText)
			}
			if deltas.String() != tt.wantText {
				t.Errorf("deltas = %q, want %q", deltas.String(), tt.wantText)
			}
			if len(msg.ToolCalls) != tt.wantCalls {
				t.Fatalf("tool calls = %d, want %d", len(msg.ToolCalls), tt.wantCalls)
			}
			if tt.wantName != "" {
				if msg.ToolCalls[0].Function.Name != tt.wantName {
					t.Errorf("tool name = %q, want %q", msg.ToolCalls[0].Function.Name, tt.wantName)
				}
			}
			if tt.wantArgs != "" {
				if msg.ToolCalls[0].Function.Arguments != tt.wantArgs {
					t.Errorf("arguments = %q, want %q", msg.ToolCalls[0].Function.Arguments, tt.wantArgs)
				}
			}
		})
	}
}
