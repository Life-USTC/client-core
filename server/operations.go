package server

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"sync"

	"github.com/Life-USTC/client-core/server/openapi"
)

type operation struct {
	method     string
	path       string
	parameters []string
}

type operationTable map[string]operation

var (
	operations    = sync.OnceValues(loadOperations)
	pathParameter = regexp.MustCompile(`\{[^{}]+\}`)
)

func loadOperations() (operationTable, error) {
	list := make(operationTable)
	if err := openapi.VisitOperations(list.add); err != nil {
		return nil, err
	}
	return list, nil
}

func (list operationTable) add(id, method, path string) error {
	if _, exists := list[id]; exists {
		return fmt.Errorf("duplicate Server operation %q", id)
	}
	list[id] = operation{method: method, path: path, parameters: pathParameter.FindAllString(path, -1)}
	return nil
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
	if len(entry.parameters) != len(pathParameters) {
		return "", "", fmt.Errorf("wrong number of path parameters for Server operation %q", operationID)
	}
	path := strings.TrimSuffix(target.EscapedPath(), "/") + entry.path
	for _, placeholder := range entry.parameters {
		name := placeholder[1 : len(placeholder)-1]
		value, ok := pathParameters[name]
		if !ok {
			return "", "", fmt.Errorf("missing path parameter %q for Server operation %q", name, operationID)
		}
		segment := url.PathEscape(value)
		if segment == "." || segment == ".." {
			segment = strings.ReplaceAll(segment, ".", "%2E")
		}
		path = strings.Replace(path, placeholder, segment, 1)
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
