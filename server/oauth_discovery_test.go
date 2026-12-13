package server

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCancelledDiscoveryStopsBeforeFallback(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls := 0
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		calls++
		cancel()
		return nil, ctx.Err()
	})}
	_, err := DiscoverOAuthMetadataWithFallback[struct{}](ctx, client, "https://example.test")
	if !errors.Is(err, context.Canceled) || calls != 1 {
		t.Errorf("discovery issued %d requests and returned %v", calls, err)
	}
}

func TestOAuthSetupErrorsReportStageAndStatusWithoutBody(t *testing.T) {
	preview := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/register" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"error":"access_denied","error_description":"private-provider-detail"}`)
			return
		}
		http.Error(w, "private-proxy-page", http.StatusServiceUnavailable)
	}))
	defer preview.Close()

	_, err := DiscoverOAuthMetadata[struct{}](t.Context(), preview.Client(), preview.URL)
	if !errors.Is(err, ErrOAuthMetadataUnavailable) || !strings.Contains(err.Error(), "503") ||
		strings.Contains(err.Error(), "private") {
		t.Fatalf("discovery error = %v", err)
	}
	_, err = RegisterOAuthClient[struct{}](t.Context(), preview.Client(), preview.URL+"/register", OAuthClientRegistration{})
	if err == nil || !strings.Contains(err.Error(), "registration") || !strings.Contains(err.Error(), "403") ||
		strings.Contains(err.Error(), "private") {
		t.Fatalf("registration error = %v", err)
	}
}

func TestOAuthDiscoveryCanTryALegacyEndpointAfterInvalidMetadata(t *testing.T) {
	preview := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/.well-known/oauth-authorization-server/api/auth":
			_, _ = io.WriteString(w, "{")
		case "/api/auth/.well-known/openid-configuration":
			_, _ = io.WriteString(w, `{"issuer":"fixture"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer preview.Close()
	type metadata struct{ Issuer string }
	if _, err := DiscoverOAuthMetadata[metadata](t.Context(), preview.Client(), preview.URL); err == nil {
		t.Fatal("expected cached discovery to reject an invalid successful response")
	}
	result, err := DiscoverOAuthMetadataWithFallback[metadata](t.Context(), preview.Client(), preview.URL)
	if err != nil || result.Issuer != "fixture" {
		t.Fatalf("legacy discovery = %+v, %v", result, err)
	}
}
