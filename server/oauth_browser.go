package server

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/url"
	"strings"
)

var ErrInvalidOAuthCallback = errors.New("invalid OAuth callback")

// OAuthCodeVerifier generates 256 bits of randomness for PKCE and browser state.
func OAuthCodeVerifier() (string, error) {
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(random[:]), nil
}

func OAuthCodeChallenge(verifier string) string {
	digest := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(digest[:])
}

// OAuthAuthorizationURL creates an authorization-code request with PKCE S256.
func OAuthAuthorizationURL(baseURL, clientID, redirectURI, state, challenge, scope string) (string, error) {
	endpoint, err := oauthBrowserEndpoint(baseURL, "authorize")
	if err != nil {
		return "", err
	}
	query := url.Values{
		"client_id":             {clientID},
		"redirect_uri":          {redirectURI},
		"response_type":         {"code"},
		"state":                 {state},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
		"scope":                 {scope},
	}
	endpoint.RawQuery = strings.ReplaceAll(query.Encode(), "+", "%20")
	return endpoint.String(), nil
}

func OAuthTokenEndpoint(baseURL string) (string, error) {
	endpoint, err := oauthBrowserEndpoint(baseURL, "token")
	if err != nil {
		return "", err
	}
	return endpoint.String(), nil
}

func oauthBrowserEndpoint(baseURL, endpoint string) (*url.URL, error) {
	base, err := url.Parse(baseURL)
	if err != nil || base.Host == "" || base.User != nil ||
		(base.Scheme != "http" && base.Scheme != "https") {
		return nil, errors.New("invalid Server base URL")
	}
	base.RawQuery, base.Fragment, base.RawFragment = "", "", ""
	base.ForceQuery = false
	return base.JoinPath("api/auth/oauth2", endpoint), nil
}

// OAuthAuthorizationCode binds the callback to both the expected redirect and
// a single state value before exposing its authorization code.
func OAuthAuthorizationCode(callbackURL, redirectURI, expectedState string) (string, error) {
	expected, err := url.Parse(redirectURI)
	if err != nil || expected.Scheme == "" || expected.Host == "" || expectedState == "" {
		return "", ErrInvalidOAuthCallback
	}
	callback, err := url.Parse(callbackURL)
	if err != nil || callback.Scheme != expected.Scheme || callback.Host != expected.Host ||
		callback.Path != expected.Path || callback.User != nil || strings.Contains(callbackURL, "#") {
		return "", ErrInvalidOAuthCallback
	}
	// Native clients treat a raw '+' as a literal plus in callback URLs.
	query, err := url.ParseQuery(strings.ReplaceAll(callback.RawQuery, "+", "%2B"))
	state, code := query["state"], query["code"]
	if err != nil || query.Has("error") || len(state) != 1 || len(code) != 1 ||
		subtle.ConstantTimeCompare([]byte(state[0]), []byte(expectedState)) != 1 || code[0] == "" {
		return "", ErrInvalidOAuthCallback
	}
	return code[0], nil
}
