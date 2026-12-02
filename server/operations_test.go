package server

import (
	"net/http"
	"net/url"
	"testing"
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
