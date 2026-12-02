package collector

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

const (
	YoungTreeMaxBytes = 16 * 1024 * 1024
	youngTreeDepthMax = 64
	youngTreeNodesMax = 20_000
)

// YoungReferencedIDs extracts the source IDs mentioned by Young event records.
// Values in actual arrays are opaque, while string values are lists of IDs.
func YoungReferencedIDs(records []map[string]any) (ids []string, complete bool) {
	unique := map[string]bool{}
	complete = true
	for _, record := range records {
		for _, field := range []string{"organizer", "sponsor"} {
			switch value := record[field].(type) {
			case []any:
				for _, item := range value {
					if id, ok := item.(string); ok && strings.TrimSpace(id) != "" {
						unique[id] = true
					} else {
						complete = false
					}
				}
			case string:
				if value == "" {
					continue
				}
				for item := range strings.SplitSeq(value, ",") {
					if id := strings.TrimSpace(item); id != "" {
						unique[id] = true
					} else {
						complete = false
					}
				}
			default:
				complete = false
			}
		}
	}
	ids = make([]string, 0, len(unique))
	for id := range unique {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids, complete
}

// YoungReferencedTreeNames validates the tree and projects entries referenced
// by collected event records. Returned values contain only IDs and names.
func YoungReferencedTreeNames(data []byte, referenced []string) (map[string]string, error) {
	if len(data) > YoungTreeMaxBytes {
		return nil, errors.New("Young organization tree exceeds the parse limit")
	}
	var tree struct {
		Success bool            `json:"success"`
		Result  json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(data, &tree); err != nil || !tree.Success {
		return nil, errors.New("Young organization tree did not succeed")
	}
	var roots []any
	if err := json.Unmarshal(tree.Result, &roots); err != nil || len(roots) == 0 {
		return nil, errors.New("Young organization tree is empty or malformed")
	}
	refs := make(map[string]bool, len(referenced))
	for _, id := range referenced {
		refs[id] = true
	}
	seen, names := map[string]bool{}, map[string]string{}
	type entry struct {
		node   any
		parent string
		depth  int
	}
	stack := make([]entry, 0, len(roots))
	for _, node := range roots {
		stack = append(stack, entry{node: node, depth: 1})
	}
	for len(stack) > 0 {
		current := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		node, ok := current.node.(map[string]any)
		if !ok || current.depth > youngTreeDepthMax || len(seen) >= youngTreeNodesMax {
			return nil, errors.New("Young organization tree exceeds its shape bounds")
		}
		id, hasID := node["id"].(string)
		title, hasTitle := node["title"].(string)
		parent, hasParent := node["parentId"].(string)
		if !hasID || strings.TrimSpace(id) == "" || seen[id] || node["key"] != id || node["value"] != id ||
			!hasTitle || strings.TrimSpace(title) == "" || node["departName"] != title || !hasParent ||
			(current.depth > 1 && parent != current.parent) {
			return nil, errors.New("Young organization tree has inconsistent identities")
		}
		seen[id] = true
		if refs[id] {
			names[id] = title
		}
		if raw := node["children"]; raw != nil {
			children, ok := raw.([]any)
			if !ok {
				return nil, errors.New("Young organization tree has malformed children")
			}
			for _, child := range children {
				stack = append(stack, entry{node: child, parent: id, depth: current.depth + 1})
			}
		}
	}
	for _, root := range roots {
		if seen[root.(map[string]any)["parentId"].(string)] {
			return nil, errors.New("Young organization tree has an internal root parent")
		}
	}
	return names, nil
}
