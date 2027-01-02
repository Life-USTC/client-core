package portal

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
)

// Operation describes one named, read-only query. Input and output are JSON
// schemas of the public Go contract, after normalization of the upstream data.
type Operation struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	input       func() (*jsonschema.Schema, error)
	output      func() (*jsonschema.Schema, error)
	call        func(context.Context, *Client, json.RawMessage) (any, error)
}

type Contract struct {
	Name        string             `json:"name"`
	Description string             `json:"description"`
	Input       *jsonschema.Schema `json:"input"`
	Output      *jsonschema.Schema `json:"output"`
}

func (op Operation) Schema() (Contract, error) {
	if op.input == nil || op.output == nil {
		return Contract{}, invalidInput("operation")
	}
	in, err := op.input()
	if err != nil {
		return Contract{}, err
	}
	out, err := op.output()
	if err != nil {
		return Contract{}, err
	}
	return Contract{Name: op.Name, Description: op.Description, Input: in, Output: out}, nil
}

// Query fields share the same date format and positive identifiers.
// An omitted optional field selects the default in the typed method.
func inputSchema[I any]() (*jsonschema.Schema, error) {
	schema, err := jsonschema.For[I](nil)
	if err != nil {
		return nil, err
	}
	for name, field := range schema.Properties {
		switch name {
		case "date":
			field.Format = "date"
		case "id", "categoryId", "semesterId", "tagId", "page", "pageSize", "zoneNum", "courseNum":
			one := float64(1)
			field.Minimum = &one
		case "keyword":
			if slices.Contains(schema.Required, name) {
				one := 1
				field.MinLength = &one
			}
		}
	}
	return schema, nil
}

func operation[I, O any](name, description string, method func(*Client, context.Context, I) (O, error)) Operation {
	return Operation{
		Name: name, Description: description,
		input:  inputSchema[I],
		output: func() (*jsonschema.Schema, error) { return jsonschema.For[O](nil) },
		call: func(ctx context.Context, c *Client, raw json.RawMessage) (any, error) {
			var in I
			if len(raw) == 0 {
				raw = json.RawMessage("{}")
			}
			schema, err := inputSchema[I]()
			if err != nil {
				return nil, err
			}
			resolved, err := schema.Resolve(nil)
			if err != nil {
				return nil, err
			}
			var params any
			if json.Unmarshal(raw, &params) != nil || resolved.Validate(params) != nil || json.Unmarshal(raw, &in) != nil {
				return nil, invalidInput("parameters")
			}
			return method(c, ctx, in)
		},
	}
}

// Keep one sorted index for dispatch and discovery. Callers of Operations
// receive a copy so they can sort or filter it without affecting Lookup.
var operationIndex = buildOperationIndex()

func buildOperationIndex() []Operation {
	ops := slices.Concat(
		homeOperations(), learningOperations(), newsOperations(), teachingOperations(),
		serviceOperations(), summaryOperations(), academicOperations(), pageOperations(),
		journalOperations(), weatherOperations(), directoryOperations(), youngOperations(),
	)
	slices.SortFunc(ops, func(a, b Operation) int { return strings.Compare(a.Name, b.Name) })
	return ops
}

// Operations lists the read-only queries by name.
func Operations() []Operation {
	return slices.Clone(operationIndex)
}

// Lookup resolves a query without making a network request.
func Lookup(name string) (Operation, bool) {
	i, ok := slices.BinarySearchFunc(operationIndex, name, func(op Operation, name string) int {
		return strings.Compare(op.Name, name)
	})
	if !ok {
		return Operation{}, false
	}
	return operationIndex[i], true
}

var ErrOperation = errors.New("portal: unknown operation")

// Call dispatches a JSON object to a typed query. A nil input means {}.
func (c *Client) Call(ctx context.Context, name string, input json.RawMessage) (any, error) {
	op, ok := Lookup(name)
	if !ok {
		return nil, ErrOperation
	}
	if c == nil {
		return nil, invalidInput("client")
	}
	return op.call(ctx, c, input)
}
