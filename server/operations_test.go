package server

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/Life-USTC/client-core/server/openapi"
)

func TestOperationTargetEscapesParameters(t *testing.T) {
	method, target, err := OperationTarget(
		"https://example.com/base%20path/?old=1#old",
		"community_user_get",
		map[string]string{"identifier": "name/含+%?"},
		url.Values{"name": {"C++", "two words"}},
	)
	if err != nil {
		t.Fatal(err)
	}
	const expected = "https://example.com/base%20path/api/community/users/name%2F%E5%90%AB+%25%3F?name=C%2B%2B&name=two%20words"
	if method != http.MethodGet || target != expected {
		t.Fatalf("got %s %s, want GET %s", method, target, expected)
	}
	if _, _, err := OperationTarget("https://example.com", "community_user_get", nil, nil); err == nil {
		t.Fatal("accepted a missing identifier")
	}
}

func TestOperationTargetsMatchContract(t *testing.T) {
	data, _, err := openapi.Source()
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]map[string]json.RawMessage
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	// Use the declared parameters independently of the template matcher.
	count := 0
	for path, item := range doc.Paths {
		for verb, raw := range item {
			switch verb {
			case "get", "post", "put", "patch", "delete", "head", "options", "trace":
			default:
				continue
			}
			var op struct {
				ID         string `json:"operationId"`
				Parameters []struct{ In, Name string }
			}
			if err := json.Unmarshal(raw, &op); err != nil {
				t.Fatal(err)
			}
			if op.ID == "" {
				continue
			}
			count++
			params := make(map[string]string)
			want := "https://example.test/prefix" + path
			for _, p := range op.Parameters {
				if p.In == "path" {
					params[p.Name] = "part/" + p.Name
					want = strings.ReplaceAll(want, "{"+p.Name+"}", "part%2F"+p.Name)
				}
			}
			method, target, err := OperationTarget("https://example.test/prefix/", op.ID, params, nil)
			if err != nil || method != strings.ToUpper(verb) || target != want {
				t.Errorf("%s: got %s %s, %v, want %s %s", op.ID, method, target, err, verb, want)
			}
		}
	}
	list, err := operations()
	if err != nil || count == 0 || len(list) != count {
		t.Fatalf("indexed %d of %d operations, err=%v", len(list), count, err)
	}
}

func TestOperationTableRejectsDuplicateIDs(t *testing.T) {
	list := make(operationTable)
	if err := list.add("getItem", "GET", "/items/{id}"); err != nil {
		t.Fatal(err)
	}
	if err := list.add("getItem", "POST", "/other"); err == nil {
		t.Fatal("duplicate operation ID replaced the original mapping")
	}
}

func BenchmarkLoadOperations(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		if _, err := loadOperations(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSectionTarget(b *testing.B) {
	params := map[string]string{"jwId": "178547"}
	query := url.Values{"locale": {"en-us"}}
	b.ReportAllocs()
	for b.Loop() {
		if _, _, err := OperationTarget("https://example.test", "getSection", params, query); err != nil {
			b.Fatal(err)
		}
	}
}
