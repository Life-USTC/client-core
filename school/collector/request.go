// Package collector describes school requests made by the static data collectors.
// A collector supplies its authenticated transport and chooses what to persist.
package collector

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// Request describes one operation on a school service.
type Request struct {
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"`
	JSON    any               `json:"json,omitempty"`
}

// Build resolves a named operation and its JSON arguments. Destinations for
// operations with school authentication are fixed by their service.
func Build(operation string, args json.RawMessage) (Request, error) {
	service, _, _ := strings.Cut(operation, ".")
	switch service {
	case "catalog":
		return catalogRequest(operation, args)
	case "jw":
		return jwRequest(operation, args)
	case "young":
		return youngRequest(operation, args)
	case "blackboard":
		return blackboardRequest(operation, args)
	default:
		return Request{}, errors.New("unknown collector operation")
	}
}

// Decide evaluates a response or supplies a control profile to a caller-owned
// browser or HTTP transport.
func Decide(operation string, args json.RawMessage) (any, error) {
	service, _, _ := strings.Cut(operation, ".")
	switch service {
	case "catalog":
		return catalogDecision(operation, args)
	case "jw":
		return jwDecision(operation, args)
	case "passport":
		return passportDecision(operation, args)
	case "young":
		return youngDecision(operation, args)
	case "blackboard":
		return blackboardDecision(operation, args)
	default:
		return nil, errors.New("unknown collector decision")
	}
}

func get(endpoint string) Request {
	return Request{Method: http.MethodGet, URL: endpoint}
}

func postJSON(endpoint string, body any) Request {
	return Request{Method: http.MethodPost, URL: endpoint, JSON: body}
}

func decodeArgs(data json.RawMessage, dst any) error {
	if len(data) == 0 || string(data) == "null" {
		return nil
	}
	if err := json.Unmarshal(data, dst); err != nil {
		return fmt.Errorf("invalid collector arguments: %w", err)
	}
	return nil
}
