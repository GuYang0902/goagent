// Package tool provides a minimal tool registry for agents.
package tool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"goagent/internal/llm"
)

// ErrToolNotFound is returned when the model asks for an unregistered tool.
var ErrToolNotFound = errors.New("tool not found")

// Handler executes a tool with JSON-encoded arguments.
type Handler func(ctx context.Context, args json.RawMessage) (string, error)

// Tool is a single callable capability exposed to the model.
type Tool struct {
	Name        string
	Description string
	Parameters  json.RawMessage
	Handler     Handler
}

// Registry stores tools by name and converts them to API tool specs.
type Registry struct {
	tools map[string]Tool
}

// NewRegistry creates an empty registry.
func NewRegistry() *Registry {
	return &Registry{tools: make(map[string]Tool)}
}

// Register adds a tool. Names must be non-empty and unique.
func (r *Registry) Register(t Tool) error {
	if t.Name == "" {
		return errors.New("tool name is empty")
	}
	if t.Handler == nil {
		return fmt.Errorf("tool %q has no handler", t.Name)
	}
	if _, exists := r.tools[t.Name]; exists {
		return fmt.Errorf("tool %q already registered", t.Name)
	}
	r.tools[t.Name] = t
	return nil
}

// Specs returns tool definitions sorted by name for deterministic requests.
func (r *Registry) Specs() []llm.ToolSpec {
	names := make([]string, 0, len(r.tools))
	for name := range r.tools {
		names = append(names, name)
	}
	sort.Strings(names)

	specs := make([]llm.ToolSpec, 0, len(names))
	for _, name := range names {
		t := r.tools[name]
		specs = append(specs, llm.ToolSpec{
			Type: "function",
			Function: llm.FunctionDef{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  t.Parameters,
			},
		})
	}
	return specs
}

// Invoke dispatches a call by tool name.
func (r *Registry) Invoke(ctx context.Context, name, args string) (string, error) {
	t, ok := r.tools[name]
	if !ok {
		return "", fmt.Errorf("%w: %s", ErrToolNotFound, name)
	}
	return t.Handler(ctx, json.RawMessage(args))
}
