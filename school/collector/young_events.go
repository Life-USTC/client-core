package collector

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// YoungEventPage is the pagination metadata used by a collector while it keeps
// the original records for its chosen destination.
type YoungEventPage struct {
	Total int      `json:"total"`
	IDs   []string `json:"ids"`
}

type responseError struct {
	kind    string
	message string
}

func (e responseError) Error() string { return e.message }

// ErrorKind distinguishes malformed data from a service-reported failure for
// callers that use different error types for those conditions.
func ErrorKind(err error) string {
	if failure, ok := err.(responseError); ok {
		return failure.kind
	}
	return "value"
}

// InspectYoungEventPage validates the response shape and per-page identities.
func InspectYoungEventPage(data []byte, list string) (YoungEventPage, error) {
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(data, &payload); err != nil || payload == nil {
		return YoungEventPage{}, responseError{"type", fmt.Sprintf("Young endpoint %s returned non-object payload", list)}
	}
	if !bytes.Equal(payload["success"], []byte("true")) {
		var message string
		_ = json.Unmarshal(payload["message"], &message)
		return YoungEventPage{}, responseError{"service", fmt.Sprintf("Young endpoint %s failed: %s", list, message)}
	}
	var result map[string]json.RawMessage
	if err := json.Unmarshal(payload["result"], &result); err != nil || result == nil {
		return YoungEventPage{}, responseError{"service", fmt.Sprintf("Young endpoint %s returned no result object", list)}
	}
	total, err := strconv.Atoi(string(result["total"]))
	if err != nil {
		return YoungEventPage{}, responseError{"type", "Young endpoint returned an invalid total"}
	}
	if total < 0 {
		return YoungEventPage{}, responseError{"value", "Young endpoint returned a negative total"}
	}
	var records []map[string]json.RawMessage
	if total == 0 && (len(result["records"]) == 0 || bytes.Equal(result["records"], []byte("null"))) {
		return YoungEventPage{Total: total, IDs: []string{}}, nil
	}
	if err := json.Unmarshal(result["records"], &records); err != nil || records == nil {
		return YoungEventPage{}, responseError{"type", "Young endpoint returned non-list records"}
	}
	ids := make([]string, 0, len(records))
	unique := make(map[string]bool, len(records))
	for _, record := range records {
		if record == nil {
			return YoungEventPage{}, responseError{"type", "Young endpoint returned a malformed record"}
		}
		id, err := youngRecordID(record["id"], list)
		if err != nil {
			return YoungEventPage{}, err
		}
		if unique[id] {
			return YoungEventPage{}, fmt.Errorf("Young endpoint %s returned duplicate event id %s", list, id)
		}
		unique[id] = true
		ids = append(ids, id)
	}
	return YoungEventPage{Total: total, IDs: ids}, nil
}

func youngRecordID(data json.RawMessage, list string) (string, error) {
	if len(data) == 0 || !youngIDPrefix(data[0]) {
		return "", responseError{"type", fmt.Sprintf("Young endpoint %s returned a record without id", list)}
	}
	var id string
	if data[0] == '"' {
		if err := json.Unmarshal(data, &id); err != nil {
			return "", err
		}
	} else {
		id = string(data)
		if strings.ContainsAny(id, ".eE") {
			return "", responseError{"type", fmt.Sprintf("Young endpoint %s returned a record without id", list)}
		}
		if id == "-0" {
			id = "0"
		}
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return "", fmt.Errorf("Young endpoint %s returned an empty id", list)
	}
	return id, nil
}

func youngIDPrefix(first byte) bool {
	return first == '"' || first == '-' || (first >= '0' && first <= '9')
}

func validateYoungPageSequence(page YoungEventPage, list string, pageSize int, previousTotal *int, previousIDs []string) (bool, error) {
	if previousTotal != nil && *previousTotal != page.Total {
		return false, fmt.Errorf("Young endpoint %s changed total between pages", list)
	}
	if len(page.IDs) > pageSize {
		return false, fmt.Errorf("Young endpoint %s returned an oversized page", list)
	}
	seen := make(map[string]bool, len(previousIDs))
	for _, id := range previousIDs {
		seen[id] = true
	}
	for _, id := range page.IDs {
		if seen[id] {
			return false, fmt.Errorf("Young endpoint %s repeated event id %s", list, id)
		}
	}
	count := len(previousIDs) + len(page.IDs)
	switch {
	case count == page.Total:
		return true, nil
	case len(page.IDs) == 0:
		return false, fmt.Errorf("Young endpoint %s ended before returning its total", list)
	case count > page.Total:
		return false, fmt.Errorf("Young endpoint %s returned more records than its total", list)
	default:
		return false, nil
	}
}
