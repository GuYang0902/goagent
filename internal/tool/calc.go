package tool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
)

type calcArgs struct {
	A  float64 `json:"a"`
	B  float64 `json:"b"`
	Op string  `json:"op"`
}

// Calculator registers a sample arithmetic tool. It demonstrates how a tool
// validates its inputs and returns errors that the agent feeds back to the model.
func Calculator(r *Registry) error {
	return r.Register(Tool{
		Name:        "calculator",
		Description: "Perform basic arithmetic. op must be add, subtract, multiply or divide.",
		Parameters: json.RawMessage(`{
			"type":"object",
			"properties":{
				"a":{"type":"number","description":"first operand"},
				"b":{"type":"number","description":"second operand"},
				"op":{"type":"string","enum":["add","subtract","multiply","divide"]}
			},
			"required":["a","b","op"]
		}`),
		Handler: func(ctx context.Context, raw json.RawMessage) (string, error) {
			var args calcArgs
			if err := json.Unmarshal(raw, &args); err != nil {
				return "", fmt.Errorf("invalid calculator args: %w", err)
			}

			var result float64
			switch args.Op {
			case "add":
				result = args.A + args.B
			case "subtract":
				result = args.A - args.B
			case "multiply":
				result = args.A * args.B
			case "divide":
				if args.B == 0 {
					return "", errors.New("division by zero")
				}
				result = args.A / args.B
			default:
				return "", fmt.Errorf("unknown op %q", args.Op)
			}
			return strconv.FormatFloat(result, 'f', -1, 64), nil
		},
	})
}
