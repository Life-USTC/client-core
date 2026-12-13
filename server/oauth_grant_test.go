package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"golang.org/x/oauth2"
)

func TestDeviceAuthorizationDoesNotExtendDeadlineWhileReading(t *testing.T) {
	deadline := make(chan time.Time, 1)
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		deadline <- time.Now().Add(10 * time.Minute)
		_, _ = w.Write([]byte(`{"device_code":"fixture-device","user_code":"fixture-user","verification_uri":"https://example.test/verify","expires_in":600}`))
	}))
	t.Cleanup(endpoint.Close)
	device, err := OAuthDeviceAuthorization(t.Context(), endpoint.Client(), endpoint.URL, "client", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if latest := <-deadline; device.Expiry.After(latest) || !device.Expiry.After(time.Now()) {
		t.Fatalf("expiry = %v, want a future deadline no later than %v", device.Expiry, latest)
	}
}

func TestPublicGrantChecksDeviceInstructionsBeforeReturning(t *testing.T) {
	for _, tc := range []struct {
		name, field string
		value       any
	}{
		{"blank device code", "device_code", " "},
		{"empty user code", "user_code", ""},
		{"blank link", "verification_uri", "  "},
		{"missing lifetime", "expires_in", nil},
		{"already expired", "expires_in", -1},
		{"valid", "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.FormValue("resource") != "fixture-resource" {
					t.Errorf("unexpected device request %s %v", r.Method, r.PostForm)
				}
				data := map[string]any{
					"device_code": "fixture-device", "user_code": "fixture-user",
					"verification_uri": "https://example.test/verify", "expires_in": 600,
				}
				if tc.value == nil {
					delete(data, tc.field)
				} else {
					data[tc.field] = tc.value
				}
				_ = json.NewEncoder(w).Encode(data)
			}))
			t.Cleanup(endpoint.Close)
			grant := NewOAuthPublicGrant(endpoint.Client(), OAuthPublicGrantConfig{
				DeviceAuthorizationEndpoint: endpoint.URL, ClientID: "fixture-client", Resource: "fixture-resource",
			})
			device, err := grant.RequestDeviceCode(t.Context())
			if tc.field == "" {
				if err != nil || device == nil || device.UserCode != "fixture-user" || !device.Expiry.After(time.Now()) {
					t.Fatalf("device grant = %v, error = %v", device, err)
				}
				return
			}
			if device != nil || err == nil || strings.Contains(err.Error(), "fixture-") {
				t.Fatalf("unusable response accepted or sensitive fields in error: %v, %v", device, err)
			}
		})
	}
}

func TestOAuthPublicGrantPollsOncePerInterval(t *testing.T) {
	for _, tc := range []struct {
		name    string
		replies []string
		want    OAuthDevicePollStatus
	}{
		{"denied", []string{"access_denied"}, OAuthDevicePollDenied},
		{"pending then denied", []string{"authorization_pending", "access_denied"}, OAuthDevicePollDenied},
		{"expired", []string{"expired_token"}, OAuthDevicePollExpired},
		{"pending then approved", []string{"authorization_pending", ""}, OAuthDevicePollApproved},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				calls := 0
				client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					calls++
					if calls > len(tc.replies) || time.Since(start) != time.Duration(calls)*time.Second {
						t.Fatalf("unexpected poll %d at %v", calls, time.Since(start))
					}
					if r.Header.Get("Authorization") != "" || r.FormValue("client_id") != "client-1" ||
						r.PostForm.Has("client_secret") || r.PostForm.Get("device_code") != "device-1" ||
						r.PostForm.Get("resource") != "https://life.example/api/auth" {
						t.Fatal("unexpected public client token request")
					}
					status, body := http.StatusOK, `{"access_token":"fixture-access","token_type":"Bearer"}`
					if code := tc.replies[calls-1]; code != "" {
						status, body = http.StatusBadRequest, `{"error":"`+code+`"}`
					}
					return &http.Response{
						StatusCode: status,
						Header:     http.Header{"Content-Type": {"application/json"}},
						Body:       io.NopCloser(strings.NewReader(body)),
					}, nil
				})}
				grant := NewOAuthPublicGrant(client, OAuthPublicGrantConfig{
					ClientID: "client-1", TokenEndpoint: "https://life.example/oauth/token", Resource: "https://life.example/api/auth",
				})
				token, err := grant.PollDeviceToken(t.Context(), &oauth2.DeviceAuthResponse{
					DeviceCode: "device-1", Interval: 1, Expiry: start.Add(time.Minute),
				})
				got, err := ClassifyOAuthDevicePollError(err)
				if calls != len(tc.replies) || got != tc.want || err != nil || (token != nil) != (tc.want == OAuthDevicePollApproved) {
					t.Fatalf("poll count %d, result %v, token present %t, error %v", calls, got, token != nil, err)
				}
			})
		})
	}
}

func TestOAuthPublicGrantBrowserAuthorizationAndExchange(t *testing.T) {
	const redirect = "http://127.0.0.1:46289/callback"
	const resource = "https://life.example/api/auth"
	tokenEndpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/oauth/token" {
			t.Errorf("unexpected token request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "" {
			t.Error("public client must not use an Authorization header")
		}
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse token request: %v", err)
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		want := url.Values{
			"client_id":     {"client-1"},
			"grant_type":    {"authorization_code"},
			"code":          {"code-1"},
			"code_verifier": {"verifier-1"},
			"redirect_uri":  {redirect},
			"resource":      {resource},
		}
		if !reflect.DeepEqual(r.PostForm, want) {
			t.Errorf("token grant = %v, want %v", r.PostForm, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"fixture-access","refresh_token":"fixture-refresh","token_type":"Bearer","expires_in":3600,"scope":"offline_access"}`))
	}))
	t.Cleanup(tokenEndpoint.Close)

	grant := NewOAuthPublicGrant(tokenEndpoint.Client(), OAuthPublicGrantConfig{
		AuthorizationEndpoint: "https://example.test/oauth/authorize?tenant=1",
		TokenEndpoint:         tokenEndpoint.URL + "/oauth/token",
		ClientID:              "client-1",
		RedirectURI:           redirect,
		Scopes:                []string{"offline_access", "workspace.todo:read"},
		Resource:              resource,
	})
	authURL, err := url.Parse(grant.AuthorizationURL("state-1", "challenge-1"))
	if err != nil {
		t.Fatal(err)
	}
	wantQuery := url.Values{
		"tenant":                {"1"},
		"prompt":                {"login"},
		"client_id":             {"client-1"},
		"response_type":         {"code"},
		"redirect_uri":          {redirect},
		"state":                 {"state-1"},
		"code_challenge":        {"challenge-1"},
		"code_challenge_method": {"S256"},
		"scope":                 {"offline_access workspace.todo:read"},
	}
	if authURL.Host != "example.test" || authURL.Path != "/oauth/authorize" ||
		!reflect.DeepEqual(authURL.Query(), wantQuery) ||
		!strings.Contains(authURL.RawQuery, "scope=offline_access+workspace.todo%3Aread") {
		t.Fatalf("unexpected authorization URL %s", authURL)
	}
	token, err := grant.ExchangeCode(t.Context(), "code-1", "verifier-1")
	if err != nil {
		t.Fatal(err)
	}
	if token.AccessToken != "fixture-access" || token.RefreshToken != "fixture-refresh" || token.Extra("scope") != "offline_access" {
		t.Fatal("token response lost grant fields")
	}
}

func TestOAuthAuthorizationCodeFormForNativeTransport(t *testing.T) {
	form := OAuthAuthorizationCodeForm("client-1", "lifeustc://oauth/callback", "code-1", "verifier-1")
	want := url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {"client-1"},
		"redirect_uri":  {"lifeustc://oauth/callback"},
		"code":          {"code-1"},
		"code_verifier": {"verifier-1"},
	}
	if !reflect.DeepEqual(form, want) {
		t.Fatalf("authorization code form = %v, want %v", form, want)
	}
}
