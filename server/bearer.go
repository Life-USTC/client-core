package server

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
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

	// One refresh at a time. A cancelled request can stop waiting for the owner.
	gate     chan struct{}
	token    *BearerToken
	revision uint64
}

type bearerReplayKey struct{}

type requestBodyFactory func() (io.ReadCloser, error)

// NewBearerTransport adds authorization only to requests for baseURL's origin.
// Refresh runs at most once per request. A failed early refresh can use a
// still-valid token. Return an error wrapping ErrRefreshFailed to disallow
// that fallback, for example when new credentials could not be persisted.
func NewBearerTransport(baseURL string, base http.RoundTripper, token *BearerToken, refresh func(context.Context) (*BearerToken, error)) (*BearerTransport, error) {
	origin, err := url.Parse(baseURL)
	if err != nil || origin.Host == "" || (origin.Scheme != "https" && origin.Scheme != "http") || origin.User != nil {
		return nil, errors.New("invalid server URL")
	}
	if base == nil {
		base = http.DefaultTransport
	}
	return &BearerTransport{base: base, origin: origin, token: token, refresh: refresh, gate: make(chan struct{}, 1)}, nil
}

func (t *BearerTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if !sameHTTPOrigin(t.origin, request.URL) {
		return t.base.RoundTrip(request)
	}

	auth, err := t.authorization(request.Context(), nil)
	if err != nil {
		if request.Body != nil {
			_ = request.Body.Close()
		}
		return nil, err
	}
	if auth.token == nil {
		return t.base.RoundTrip(request)
	}

	authorized := authorizedRequest(request, auth.token)
	response, err := t.base.RoundTrip(authorized)
	if err != nil || response.StatusCode != http.StatusUnauthorized {
		return response, err
	}
	_ = response.Body.Close()
	retry, err := t.authorization(request.Context(), &auth)
	if err != nil {
		return nil, err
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

	replay := authorizedRequest(request, retry.token)
	if getBody != nil {
		replay.Body, err = getBody()
		if err != nil {
			return nil, err
		}
		if err := replay.Context().Err(); err != nil {
			if replay.Body != nil {
				_ = replay.Body.Close()
			}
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

type bearerAttempt struct {
	token    *BearerToken
	revision uint64
	// If an early refresh already ran, return its outcome on 401 instead of
	// attempting another exchange with the same refresh credentials.
	onUnauthorized error
}

func (t *BearerTransport) authorization(ctx context.Context, rejected *bearerAttempt) (bearerAttempt, error) {
	select {
	case <-ctx.Done():
		return bearerAttempt{}, ctx.Err()
	case t.gate <- struct{}{}:
		defer func() { <-t.gate }()
	}
	if err := ctx.Err(); err != nil {
		return bearerAttempt{}, err
	}

	current := bearerAttempt{token: t.token, revision: t.revision}
	if rejected == nil {
		if t.token == nil || t.refresh == nil || t.token.ExpiresAt.IsZero() || time.Until(t.token.ExpiresAt) > time.Minute {
			return current, nil
		}
	} else {
		if rejected.revision != current.revision {
			return current, nil // Another request already refreshed the token.
		}
		if rejected.onUnauthorized != nil {
			return bearerAttempt{}, rejected.onUnauthorized
		}
		if t.refresh == nil {
			return bearerAttempt{}, ErrRefreshFailed
		}
	}

	token, err := t.refresh(ctx)
	if err == nil && token != nil {
		t.token = token
		t.revision++
		return bearerAttempt{token: token, revision: t.revision, onUnauthorized: ErrSessionExpired}, ctx.Err()
	}
	if canceled := ctx.Err(); canceled != nil {
		return bearerAttempt{}, canceled
	}
	current.onUnauthorized = ErrRefreshFailed
	if err != nil {
		current.onUnauthorized = &bearerRefreshError{cause: err}
	}
	if rejected != nil || errors.Is(err, ErrRefreshFailed) || !time.Now().Before(t.token.ExpiresAt) {
		return bearerAttempt{}, current.onUnauthorized
	}
	return current, nil
}

// Callers can classify the cause without printing provider or storage details.
type bearerRefreshError struct{ cause error }

func (e *bearerRefreshError) Error() string        { return ErrRefreshFailed.Error() }
func (e *bearerRefreshError) Is(target error) bool { return target == ErrRefreshFailed }
func (e *bearerRefreshError) Unwrap() error        { return e.cause }
