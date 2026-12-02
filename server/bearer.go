package server

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

var (
	ErrSessionExpired    = errors.New("server session expired")
	ErrRefreshFailed     = errors.New("failed to refresh server session")
	ErrBodyNotReplayable = errors.New("request body cannot be replayed after session refresh")
)

// BearerToken contains the data needed to use and refresh an authorized request.
// The caller retains any refresh token and its storage.
type BearerToken struct {
	Value     string
	ExpiresAt time.Time
}

type BearerTransport struct {
	base    http.RoundTripper
	origin  *url.URL
	refresh func(context.Context) (*BearerToken, error)

	mu       sync.Mutex
	token    *BearerToken
	revision uint64
}

type bearerReplayKey struct{}

type requestBodyFactory func() (io.ReadCloser, error)

// NewBearerTransport adds authorization only to requests for baseURL's origin.
// Refresh is serialized per transport. Callers may persist new credentials in
// that callback and can inject their own underlying transport.
func NewBearerTransport(baseURL string, base http.RoundTripper, token *BearerToken, refresh func(context.Context) (*BearerToken, error)) (*BearerTransport, error) {
	origin, err := url.Parse(baseURL)
	if err != nil || origin.Host == "" || (origin.Scheme != "https" && origin.Scheme != "http") || origin.User != nil {
		return nil, errors.New("invalid server URL")
	}
	if base == nil {
		base = http.DefaultTransport
	}
	return &BearerTransport{base: base, origin: origin, token: token, refresh: refresh}, nil
}

func (t *BearerTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if !sameHTTPOrigin(t.origin, request.URL) {
		return t.base.RoundTrip(request)
	}

	t.mu.Lock()
	refreshed := t.token != nil && !t.token.ExpiresAt.IsZero() &&
		time.Until(t.token.ExpiresAt) <= time.Minute && t.refreshToken(request.Context())
	token, revision := t.token, t.revision
	t.mu.Unlock()
	if token == nil {
		return t.base.RoundTrip(request)
	}

	authorized := authorizedRequest(request, token)
	response, err := t.base.RoundTrip(authorized)
	if err != nil || response.StatusCode != http.StatusUnauthorized {
		return response, err
	}
	_ = response.Body.Close()
	if refreshed {
		return nil, ErrSessionExpired
	}
	t.mu.Lock()
	available := t.revision != revision || t.refreshToken(request.Context())
	token = t.token
	t.mu.Unlock()
	if !available {
		return nil, ErrRefreshFailed
	}
	getBody := request.GetBody
	if request.Method == http.MethodPut && request.Body != nil && request.Body != http.NoBody {
		if factory, ok := request.Context().Value(bearerReplayKey{}).(requestBodyFactory); ok {
			getBody = factory
		}
	}
	if request.Body != nil && request.Body != http.NoBody && getBody == nil {
		return nil, ErrBodyNotReplayable
	}

	replay := authorizedRequest(request, token)
	if getBody != nil {
		replay.Body, err = getBody()
		if err != nil {
			return nil, err
		}
	}
	response, err = t.base.RoundTrip(replay)
	if err == nil && response.StatusCode == http.StatusUnauthorized {
		_ = response.Body.Close()
		return nil, ErrSessionExpired
	}
	return response, err
}

func sameHTTPOrigin(base, target *url.URL) bool {
	return base != nil && target != nil && (base.Scheme == "http" || base.Scheme == "https") &&
		base.Scheme == target.Scheme && base.User == nil && target.User == nil &&
		base.Hostname() != "" && strings.EqualFold(base.Hostname(), target.Hostname()) &&
		httpPort(base) == httpPort(target)
}

// BearerAuthorization formats a secure Server request's authorization value.
func BearerAuthorization(accessToken string) string {
	if accessToken == "" {
		return ""
	}
	return "Bearer " + accessToken
}

func httpPort(target *url.URL) string {
	if port := target.Port(); port != "" {
		return port
	}
	if target.Scheme == "https" {
		return "443"
	}
	return "80"
}

func authorizedRequest(request *http.Request, token *BearerToken) *http.Request {
	authorized := request.Clone(request.Context())
	if authorized.Header == nil {
		authorized.Header = make(http.Header)
	}
	authorized.Header.Set("Authorization", BearerAuthorization(token.Value))
	return authorized
}

// refreshToken is called with the transport mutex held.
func (t *BearerTransport) refreshToken(ctx context.Context) bool {
	if t.refresh == nil || ctx.Err() != nil {
		return false
	}
	token, err := t.refresh(ctx)
	if err != nil || token == nil {
		return false
	}
	t.token = token
	t.revision++
	return true
}
