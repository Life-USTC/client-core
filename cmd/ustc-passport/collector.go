package main

import (
	"encoding/json"
	"io"

	"github.com/Life-USTC/client-core/school/collector"
)

func runCollector(input io.Reader, output io.Writer) error {
	var call struct {
		Operation string          `json:"operation"`
		Arguments json.RawMessage `json:"arguments"`
		Decision  bool            `json:"decision"`
	}
	if err := json.NewDecoder(input).Decode(&call); err != nil {
		return err
	}
	var response any
	var err error
	if call.Decision {
		response, err = collector.Decide(call.Operation, call.Arguments)
	} else {
		response, err = collector.Build(call.Operation, call.Arguments)
	}
	encoder := json.NewEncoder(output)
	if err != nil {
		return encoder.Encode(struct {
			Error string `json:"error"`
			Kind  string `json:"error_kind"`
		}{Error: err.Error(), Kind: collector.ErrorKind(err)})
	}
	return encoder.Encode(response)
}
