package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"golang.org/x/oauth2"
)

func TestValidateOAuthDeviceAuthorizationPreservesAcceptedResponses(t *testing.T) {
	valid := oauth2.DeviceAuthResponse{
		DeviceCode:              "device-code",
		UserCode:                "USER-CODE",
		VerificationURIComplete: "https://example.test/verify?code=USER-CODE",
		Expiry:                  time.Unix(1, 0),
	}
	if err := ValidateOAuthDeviceAuthorization(&valid); err != nil {
		t.Fatal(err)
	}

	for _, tt := range []struct {
		field  string
		mutate func(*oauth2.DeviceAuthResponse)
	}{
		{"device_code", func(r *oauth2.DeviceAuthResponse) { r.DeviceCode = "" }},
		{"user_code", func(r *oauth2.DeviceAuthResponse) { r.UserCode = "" }},
		{"verification_uri", func(r *oauth2.DeviceAuthResponse) { r.VerificationURIComplete = "" }},
		{"device_code", func(r *oauth2.DeviceAuthResponse) { r.DeviceCode = "   " }},
		{"user_code", func(r *oauth2.DeviceAuthResponse) { r.UserCode = "\t" }},
		{"verification_uri", func(r *oauth2.DeviceAuthResponse) { r.VerificationURIComplete = " " }},
		{"expires_in", func(r *oauth2.DeviceAuthResponse) { r.Expiry = time.Time{} }},
	} {
		t.Run(tt.field, func(t *testing.T) {
			input := valid
			tt.mutate(&input)
			want := "device authorization response missing " + tt.field
			if err := ValidateOAuthDeviceAuthorization(&input); err == nil || err.Error() != want {
				t.Fatalf("got %v, want %q", err, want)
			}
		})
	}
	if err := ValidateOAuthDeviceAuthorization(nil); err == nil || err.Error() != "device authorization response missing" {
		t.Fatalf("unexpected nil response error %v", err)
	}
}

func TestDeviceAuthorizationLifetimePreservesDeadline(t *testing.T) {
	now := time.Unix(100, 0)
	device := &oauth2.DeviceAuthResponse{
		DeviceCode: "device", UserCode: "user",
		VerificationURIComplete: "https://example.test/verify?code=user",
		Expiry:                  now.Add(250 * time.Millisecond),
	}
	if got, err := OAuthDeviceAuthorizationLifetime(device, now); err != nil || got != 250*time.Millisecond {
		t.Fatalf("remaining = %v, error = %v", got, err)
	}
	for _, at := range []time.Time{device.Expiry, device.Expiry.Add(time.Second)} {
		if got, err := OAuthDeviceAuthorizationLifetime(device, at); got != 0 || err == nil {
			t.Fatalf("at %v, remaining = %v, error = %v", at, got, err)
		}
	}
}

func TestClassifyOAuthDevicePollErrors(t *testing.T) {
	for _, tt := range []struct {
		code string
		want OAuthDevicePollStatus
	}{
		{"authorization_pending", OAuthDevicePollPending},
		{"slow_down", OAuthDevicePollSlowDown},
		{"expired_token", OAuthDevicePollExpired},
		{"invalid_grant", OAuthDevicePollInvalid},
		{"access_denied", OAuthDevicePollDenied},
	} {
		t.Run(tt.code, func(t *testing.T) {
			input := fmt.Errorf("token endpoint: %w", &oauth2.RetrieveError{ErrorCode: tt.code})
			got, err := ClassifyOAuthDevicePollError(input)
			if got != tt.want || err != nil {
				t.Fatalf("got %v (%v), want %v", got, err, tt.want)
			}
		})
	}
	deadline := fmt.Errorf("poll timed out: %w", context.DeadlineExceeded)
	if got, err := ClassifyOAuthDevicePollError(deadline); got != OAuthDevicePollPending || err != nil {
		t.Fatalf("deadline classified as %v (%v)", got, err)
	}
}

func TestClassifyOAuthDevicePollFailuresPreservesErrorDetails(t *testing.T) {
	for _, tt := range []struct {
		input  error
		prefix string
	}{
		{
			&oauth2.RetrieveError{
				Response: &http.Response{StatusCode: http.StatusBadRequest, Status: "400 Bad Request"},
				Body:     []byte("not JSON"),
			},
			"token poll returned invalid JSON (400): ",
		},
		{errors.New("read failed"), "token poll response read failed: "},
		{context.Canceled, "token poll failed: "},
	} {
		got, err := ClassifyOAuthDevicePollError(tt.input)
		if got != OAuthDevicePollFailed || !errors.Is(err, tt.input) || !strings.HasPrefix(err.Error(), tt.prefix) {
			t.Errorf("got %v (%v), want wrapped prefix %q", got, err, tt.prefix)
		}
		if strings.Contains(err.Error(), "not JSON") {
			t.Fatal("token poll error exposed the response body")
		}
	}
}
