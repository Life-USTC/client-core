package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"golang.org/x/oauth2"
)

// ValidateOAuthDeviceAuthorization checks that a device authorization
// response can be presented to a user and polled until expiry.
func ValidateOAuthDeviceAuthorization(response *oauth2.DeviceAuthResponse) error {
	switch {
	case response == nil:
		return errors.New("device authorization response missing")
	case response.DeviceCode == "":
		return errors.New("device authorization response missing device_code")
	case response.UserCode == "":
		return errors.New("device authorization response missing user_code")
	case response.VerificationURI == "" && response.VerificationURIComplete == "":
		return errors.New("device authorization response missing verification_uri")
	case response.Expiry.IsZero():
		return errors.New("device authorization response missing expires_in")
	default:
		return nil
	}
}

// OAuthDevicePollStatus describes the protocol result of one device token poll.
type OAuthDevicePollStatus int

const (
	OAuthDevicePollApproved OAuthDevicePollStatus = iota
	OAuthDevicePollPending
	OAuthDevicePollSlowDown
	OAuthDevicePollExpired
	OAuthDevicePollInvalid
	OAuthDevicePollDenied
	OAuthDevicePollFailed
)

// ClassifyOAuthDevicePollError translates one device token poll's error into a
// protocol status. The caller owns scheduling, notification and persistence.
func ClassifyOAuthDevicePollError(err error) (OAuthDevicePollStatus, error) {
	if err == nil {
		return OAuthDevicePollApproved, nil
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return OAuthDevicePollPending, nil
	}

	var response *oauth2.RetrieveError
	if errors.As(err, &response) {
		switch response.ErrorCode {
		case "authorization_pending":
			return OAuthDevicePollPending, nil
		case "slow_down":
			return OAuthDevicePollSlowDown, nil
		case "expired_token":
			return OAuthDevicePollExpired, nil
		case "invalid_grant":
			return OAuthDevicePollInvalid, nil
		case "access_denied":
			return OAuthDevicePollDenied, nil
		}
		if response.Response != nil && response.Response.StatusCode == http.StatusBadRequest && !json.Valid(response.Body) {
			return OAuthDevicePollFailed, fmt.Errorf("token poll returned invalid JSON (%d): %w", http.StatusBadRequest, err)
		}
	}

	if strings.Contains(err.Error(), "read failed") {
		return OAuthDevicePollFailed, fmt.Errorf("token poll response read failed: %w", err)
	}
	return OAuthDevicePollFailed, fmt.Errorf("token poll failed: %w", err)
}
