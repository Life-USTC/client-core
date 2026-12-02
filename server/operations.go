package server

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"sync"

	"github.com/Life-USTC/client-core/server/openapi"
)

type operation struct {
	method string
	path   string
}

var (
	operations    = sync.OnceValues(loadOperations)
	pathParameter = regexp.MustCompile(`\{([^{}]+)\}`)
)

func loadOperations() (map[string]operation, error) {
	data, _, err := openapi.Source()
	if err != nil {
		return nil, err
	}
	var contract struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(data, &contract); err != nil {
		return nil, fmt.Errorf("decode Server operations: %w", err)
	}
	list := make(map[string]operation)
	for path, operations := range contract.Paths {
		for method, raw := range operations {
			switch method {
			case "get", "post", "put", "patch", "delete", "head", "options", "trace":
			default:
				continue
			}
			var entry struct {
				ID string `json:"operationId"`
			}
			if err := json.Unmarshal(raw, &entry); err != nil {
				return nil, fmt.Errorf("decode %s %s: %w", method, path, err)
			}
			if entry.ID == "" {
				continue
			}
			if _, exists := list[entry.ID]; exists {
				return nil, fmt.Errorf("duplicate Server operation %q", entry.ID)
			}
			list[entry.ID] = operation{method: strings.ToUpper(method), path: path}
		}
	}
	return list, nil
}

// OperationTarget resolves the method and URL of a pinned Server operation.
// Path parameters are keyed by their OpenAPI names and encoded as single
// segments. Query values are already projected by the feature using them.
func OperationTarget(baseURL, operationID string, pathParameters map[string]string, query url.Values) (string, string, error) {
	list, err := operations()
	if err != nil {
		return "", "", err
	}
	entry, found := list[operationID]
	if !found {
		return "", "", fmt.Errorf("unknown Server operation %q", operationID)
	}
	target, err := url.Parse(baseURL)
	if err != nil || target == nil || target.Host == "" || target.User != nil ||
		(target.Scheme != "https" && target.Scheme != "http") {
		return "", "", fmt.Errorf("invalid Server base URL")
	}
	expectedNames := pathParameter.FindAllStringSubmatch(entry.path, -1)
	if len(expectedNames) != len(pathParameters) {
		return "", "", fmt.Errorf("wrong number of path parameters for Server operation %q", operationID)
	}
	path := strings.TrimSuffix(target.EscapedPath(), "/") + entry.path
	for _, expected := range expectedNames {
		value, ok := pathParameters[expected[1]]
		if !ok {
			return "", "", fmt.Errorf("missing path parameter %q for Server operation %q", expected[1], operationID)
		}
		segment := url.PathEscape(value)
		if segment == "." || segment == ".." {
			segment = strings.ReplaceAll(segment, ".", "%2E")
		}
		path = strings.Replace(path, expected[0], segment, 1)
	}
	target.Path, err = url.PathUnescape(path)
	if err != nil {
		return "", "", fmt.Errorf("decode Server operation path: %w", err)
	}
	target.RawPath = path
	target.RawQuery = strings.ReplaceAll(query.Encode(), "+", "%20")
	target.ForceQuery = false
	target.Fragment, target.RawFragment = "", ""
	return entry.method, target.String(), nil
}
