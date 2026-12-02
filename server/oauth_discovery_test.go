package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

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
