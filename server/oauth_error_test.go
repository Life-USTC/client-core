package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"golang.org/x/oauth2"
)

func TestRedactOAuthRejection(t *testing.T) {
	for _, tc := range []struct{ code, want string }{
		{"invalid_grant", "OAuth request rejected: invalid_grant (HTTP 400)"},
		{"private-code", "OAuth request rejected (HTTP 400)"},
		{"", "OAuth request rejected (HTTP 400)"},
	} {
		cause := &oauth2.RetrieveError{
			Response:         &http.Response{StatusCode: 400, Status: "400 private-reason"},
			ErrorCode:        tc.code,
			ErrorDescription: "private-description",
			ErrorURI:         "https://example.test/private",
			Body:             []byte("private-body"),
		}
		initial := fmt.Errorf("private-context: %w", cause)
		err := RedactOAuthRejection(initial)
		if err.Error() != tc.want {
			t.Fatalf("summary = %q, want %q", err, tc.want)
		}
		var original *oauth2.RetrieveError
		if !errors.Is(err, initial) || !errors.As(err, &original) || original != cause ||
			original.ErrorDescription != "private-description" {
			t.Fatal("the original error must remain available for protocol handling")
		}
	}
	if got := RedactOAuthRejection(&oauth2.RetrieveError{}); got.Error() != "OAuth request rejected" {
		t.Fatalf("missing HTTP response = %v", got)
	}
	if RedactOAuthRejection(nil) != nil || RedactOAuthRejection(context.Canceled) != context.Canceled {
		t.Fatal("changed an unrelated error")
	}
}
