package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"golang.org/x/oauth2"
)

// ValidateOAuthDeviceAuthorization checks the required fields independently
// of the caller's clock. Use OAuthDeviceAuthorizationLifetime before sign-in.
func ValidateOAuthDeviceAuthorization(response *oauth2.DeviceAuthResponse) error {
	switch {
	case response == nil:
		return errors.New("device authorization response missing")
	case strings.TrimSpace(response.DeviceCode) == "":
		return errors.New("device authorization response missing device_code")
	case strings.TrimSpace(response.UserCode) == "":
		return errors.New("device authorization response missing user_code")
	case strings.TrimSpace(response.VerificationURI) == "" && strings.TrimSpace(response.VerificationURIComplete) == "":
		return errors.New("device authorization response missing verification_uri")
	case response.Expiry.IsZero():
		return errors.New("device authorization response missing expires_in")
	default:
		return nil
	}
}

// OAuthDeviceAuthorizationLifetime validates the instructions and returns the
// time left on the device code. A client using its own session clock can add
// this duration without rounding the deadline up or renewing an expired code.
func OAuthDeviceAuthorizationLifetime(response *oauth2.DeviceAuthResponse, now time.Time) (time.Duration, error) {
	if err := ValidateOAuthDeviceAuthorization(response); err != nil {
		return 0, err
	}
	remaining := response.Expiry.Sub(now)
	if remaining <= 0 {
		return 0, errors.New("device authorization has expired")
	}
	return remaining, nil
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
		err = RedactOAuthRejection(err)
		if response.Response != nil && response.Response.StatusCode == http.StatusBadRequest && !json.Valid(response.Body) {
			return OAuthDevicePollFailed, fmt.Errorf("token poll returned invalid JSON (%d): %w", http.StatusBadRequest, err)
		}
	}

	if strings.Contains(err.Error(), "read failed") {
		return OAuthDevicePollFailed, fmt.Errorf("token poll response read failed: %w", err)
	}
	return OAuthDevicePollFailed, fmt.Errorf("token poll failed: %w", err)
}
