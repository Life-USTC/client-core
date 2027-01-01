package server

import (
	"errors"
	"net/url"
	"strings"
	"testing"
)

func TestBrowserOAuthAuthorizationWithPKCE(t *testing.T) {
	const verifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	const challenge = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
	if got := OAuthCodeChallenge(verifier); got != challenge {
		t.Fatalf("challenge %q", got)
	}
	target, err := OAuthAuthorizationURL("https://example.test/mount?unused=1", "client-1", "app://auth/callback",
		"state", challenge, "openid profile")
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(target)
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	if parsed.Path != "/mount/api/auth/oauth2/authorize" || query.Get("code_challenge") != challenge ||
		query.Get("code_challenge_method") != "S256" || query.Get("scope") != "openid profile" ||
		query.Has("unused") || strings.Contains(parsed.RawQuery, "+") {
		t.Fatalf("unexpected authorization URL %q", target)
	}
}

func TestBrowserOAuthCallbackIsBoundToRedirectAndState(t *testing.T) {
	const redirect = "app://auth/callback"
	const state = "expected"
	code, err := OAuthAuthorizationCode(redirect+"?state=expected&code=literal+code", redirect, state)
	if err != nil || code != "literal+code" {
		t.Fatalf("code %q, err %v", code, err)
	}
	for _, invalid := range []string{
		"app://auth:9/callback?state=expected&code=value",
		"app://user@auth/callback?state=expected&code=value",
		"app://auth/wrong?state=expected&code=value",
		redirect + "?state=other&code=value",
		redirect + "?state=expected&state=other&code=value",
		redirect + "?state=expected&code=value&code=other",
		redirect + "?state=expected&code=",
		redirect + "?state=expected&error&code=value",
		redirect + "?state=expected&code=value#fragment",
	} {
		if _, err := OAuthAuthorizationCode(invalid, redirect, state); !errors.Is(err, ErrInvalidOAuthCallback) {
			t.Errorf("invalid callback %q: error %v", invalid, err)
		}
	}
}
