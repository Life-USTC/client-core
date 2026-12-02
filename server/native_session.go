package server

import (
	"encoding/json"
	"net/http"
)

// AuthorizationRetry describes the steps needed after a rejected request.
// The application owns token storage, cancellation and refresh synchronization.
type AuthorizationRetry struct {
	Retry   bool
	Refresh bool
}

func PlanAuthorizationRetry(status int, canRetry, hasRefreshToken, tokenUnchanged bool) AuthorizationRetry {
	retry := status == http.StatusUnauthorized && canRetry && hasRefreshToken
	return AuthorizationRetry{Retry: retry, Refresh: retry && tokenUnchanged}
}

// OAuthGrantRejected reports an explicitly invalidated refresh token.
func OAuthGrantRejected(status int, body []byte) bool {
	if status != http.StatusBadRequest {
		return false
	}
	var response struct {
		Error string `json:"error"`
	}
	return json.Unmarshal(body, &response) == nil && response.Error == "invalid_grant"
}
