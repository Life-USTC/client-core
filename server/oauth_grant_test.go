package server

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

func TestOAuthPublicGrantBrowserAuthorizationAndExchange(t *testing.T) {
	const redirect = "http://127.0.0.1:46289/callback"
	const resource = "https://life.example/api/auth"
	tokenEndpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/oauth/token" {
			t.Errorf("unexpected token request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		username, password, ok := r.BasicAuth()
		if !ok || username != "client-1" || password != "" {
			t.Errorf("token request did not use the library's initial client authentication style")
		}
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse token request: %v", err)
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		want := url.Values{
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
