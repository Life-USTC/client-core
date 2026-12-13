package server

import (
	"errors"
	"fmt"

	"golang.org/x/oauth2"
)

// RedactOAuthRejection replaces the printable text of an OAuth rejection with
// a known protocol code and HTTP status when available. Callers can still use
// errors.As to handle the original response. Other errors pass through.
func RedactOAuthRejection(err error) error {
	var rejected *oauth2.RetrieveError
	if !errors.As(err, &rejected) || rejected == nil {
		return err
	}

	message := "OAuth request rejected"
	switch rejected.ErrorCode {
	case "invalid_request", "invalid_client", "invalid_grant", "invalid_scope", "invalid_target",
		"unauthorized_client", "unsupported_grant_type", "access_denied", "expired_token",
		"authorization_pending", "slow_down", "server_error", "temporarily_unavailable":
		message += ": " + rejected.ErrorCode
	}
	if response := rejected.Response; response != nil && response.StatusCode > 0 {
		message += fmt.Sprintf(" (HTTP %d)", response.StatusCode)
	}
	return &oauthRejection{message: message, cause: err}
}

type oauthRejection struct {
	message string
	cause   error
}

func (e *oauthRejection) Error() string { return e.message }
func (e *oauthRejection) Unwrap() error { return e.cause }
