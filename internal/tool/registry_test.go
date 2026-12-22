package tool

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestRegistry(t *testing.T) {
	t.Run("register and invoke", func(t *testing.T) {
		r := NewRegistry()
		if err := Calculator(r); err != nil {
			t.Fatalf("Calculator: %v", err)
		}
		got, err := r.Invoke(context.Background(), "calculator", `{"a":6,"b":7,"op":"multiply"}`)
		if err != nil {
			t.Fatalf("Invoke: %v", err)
		}
		if got != "42" {
			t.Errorf("result = %q, want 42", got)
		}
	})
	t.Run("unknown tool", func(t *testing.T) {
		r := NewRegistry()
		_, err := r.Invoke(context.Background(), "missing", `{}`)
		if !errors.Is(err, ErrToolNotFound) {
			t.Fatalf("error = %v, want ErrToolNotFound", err)
		}
	})
	t.Run("duplicate registration", func(t *testing.T) {
		r := NewRegistry()
		_ = Calculator(r)
		if err := Calculator(r); err == nil {
			t.Fatal("expected duplicate error")
		}
	})
}

func TestSpecs(t *testing.T) {
	r := NewRegistry()
	_ = Calculator(r)
	specs := r.Specs()
	if len(specs) != 1 {
		t.Fatalf("specs = %d, want 1", len(specs))
	}
	if specs[0].Type != "function" || specs[0].Function.Name != "calculator" {
		t.Fatalf("spec = %+v", specs[0])
	}
	if !strings.Contains(string(specs[0].Function.Parameters), "multiply") {
		t.Errorf("parameters missing op enum: %s", specs[0].Function.Parameters)
	}
}

func TestCalculatorHandler(t *testing.T) {
	tests := []struct {
		name    string
		args    string
		want    string
		wantErr bool
	}{
		{name: "add", args: `{"a":2,"b":3,"op":"add"}`, want: "5"},
		{name: "subtract", args: `{"a":10,"b":4,"op":"subtract"}`, want: "6"},
		{name: "multiply", args: `{"a":-3,"b":5,"op":"multiply"}`, want: "-15"},
		{name: "divide", args: `{"a":9,"b":2,"op":"divide"}`, want: "4.5"},
		{name: "division by zero", args: `{"a":1,"b":0,"op":"divide"}`, wantErr: true},
		{name: "unknown op", args: `{"a":1,"b":2,"op":"mod"}`, wantErr: true},
		{name: "malformed args", args: `not-json`, wantErr: true},
	}

	r := NewRegistry()
	_ = Calculator(r)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := r.Invoke(context.Background(), "calculator", tt.args)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("Invoke: %v", err)
			}
			if got != tt.want {
				t.Errorf("result = %q, want %q", got, tt.want)
			}
		})
	}
}
