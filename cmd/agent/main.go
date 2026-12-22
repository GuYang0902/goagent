// Command agent runs a minimal ReAct agent against an OpenAI-compatible API.
package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"goagent/internal/agent"
	"goagent/internal/llm"
	"goagent/internal/tool"
)

func main() {
	baseURL := envOr("OPENAI_BASE_URL", "https://api.openai.com/v1")
	apiKey := os.Getenv("OPENAI_API_KEY")
	model := envOr("OPENAI_MODEL", "gpt-4o-mini")

	if apiKey == "" {
		fmt.Fprintln(os.Stderr, "OPENAI_API_KEY is required (also set OPENAI_BASE_URL / OPENAI_MODEL for other providers)")
		os.Exit(1)
	}

	tools := tool.NewRegistry()
	if err := tool.Calculator(tools); err != nil {
		fmt.Fprintln(os.Stderr, "register tool:", err)
		os.Exit(1)
	}

	client := llm.New(baseURL, apiKey, model)
	ag := agent.New(client, tools,
		agent.WithMaxTurns(8),
		agent.WithSystemPrompt("You are a helpful assistant. Use the calculator tool for arithmetic."),
		agent.WithOnDelta(func(s string) { fmt.Print(s) }),
	)

	input := strings.Join(os.Args[1:], " ")
	if input == "" {
		input = "What is 12 multiplied by 7? Then explain why the result is even."
	}

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	answer, err := ag.Run(ctx, input)
	if err != nil {
		fmt.Fprintln(os.Stderr, "\nagent error:", err)
		os.Exit(1)
	}
	fmt.Println("\n\n--- final answer ---")
	fmt.Println(answer)
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
