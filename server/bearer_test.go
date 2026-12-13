package server

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestBearerRefreshFailureIsBoundedAndPrivate(t *testing.T) {
	for _, tc := range []struct {
		name     string
		lifetime time.Duration
		status   int
		requests int
	}{
		{"expired", -time.Minute, 401, 0},
		{"refresh window accepted", 30 * time.Second, 200, 1},
		{"refresh window rejected", 30 * time.Second, 401, 1},
		{"fresh but rejected", time.Hour, 401, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cause := errors.New("private provider response")
			refreshes, requests := 0, 0
			base := roundTripFunc(func(r *http.Request) (*http.Response, error) {
				requests++
				if r.Header.Get("Authorization") != "Bearer first" {
					t.Fatal("unexpected authorization")
				}
				return &http.Response{StatusCode: tc.status, Body: http.NoBody}, nil
			})
			tr, err := NewBearerTransport("https://example.test", base,
				&BearerToken{Value: "first", ExpiresAt: time.Now().Add(tc.lifetime)},
				func(context.Context) (*BearerToken, error) {
					refreshes++
					return nil, cause
				})
			if err != nil {
				t.Fatal(err)
			}
			response, err := Do(t.Context(), &http.Client{Transport: tr}, http.MethodGet, "https://example.test/tasks", nil, nil)
			if response != nil {
				response.Body.Close()
			}
			if refreshes != 1 || requests != tc.requests {
				t.Fatalf("got %d refreshes and %d forwarded requests", refreshes, requests)
			}
			if tc.status == 200 {
				if err != nil || response == nil || response.StatusCode != tc.status {
					t.Fatalf("valid token was not used: %v", err)
				}
			} else if !errors.Is(err, ErrRefreshFailed) || !errors.Is(err, cause) || strings.Contains(err.Error(), "private") {
				t.Fatalf("unexpected refresh error: %v", err)
			}
		})
	}
}

func TestBearerEarlyRefreshOutcomeStopsFurtherAttempts(t *testing.T) {
	for _, tc := range []struct {
		name     string
		token    *BearerToken
		err      error
		want     error
		requests int
	}{
		{"rotated but rejected", &BearerToken{Value: "second"}, nil, ErrSessionExpired, 1},
		{"persistence failed", nil, errors.Join(ErrRefreshFailed, errors.New("private path")), ErrRefreshFailed, 0},
		{"no replacement", nil, nil, ErrRefreshFailed, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls, refreshes := 0, 0
			base := roundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				if tc.token != nil && r.Header.Get("Authorization") != "Bearer second" {
					t.Error("replacement token was not used")
				}
				return &http.Response{StatusCode: http.StatusUnauthorized, Body: http.NoBody}, nil
			})
			first := &BearerToken{Value: "first", ExpiresAt: time.Now().Add(30 * time.Second)}
			tr, err := NewBearerTransport("https://example.test", base, first, func(context.Context) (*BearerToken, error) {
				refreshes++
				return tc.token, tc.err
			})
			if err != nil {
				t.Fatal(err)
			}
			_, err = Do(t.Context(), &http.Client{Transport: tr}, http.MethodGet, "https://example.test/tasks", nil, nil)
			if refreshes != 1 || calls != tc.requests || !errors.Is(err, tc.want) || strings.Contains(err.Error(), "private") {
				t.Errorf("refreshes=%d, calls=%d, err=%v", refreshes, calls, err)
			}
		})
	}
}

type trackedRequestBody struct {
	io.Reader
	closed bool
}

func (b *trackedRequestBody) Close() error {
	b.closed = true
	return nil
}

func TestBearerCancellationClosesBodiesWithoutReplaying(t *testing.T) {
	for _, stage := range []string{"early", "after 401", "reopening body"} {
		expiry := time.Now().Add(time.Hour)
		if stage == "early" {
			expiry = time.Now().Add(-time.Minute)
		}
		ctx, cancel := context.WithCancel(t.Context())
		calls := 0
		base := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			r.Body.Close()
			return &http.Response{StatusCode: http.StatusUnauthorized, Body: http.NoBody}, nil
		})
		first := &BearerToken{Value: "first", ExpiresAt: expiry}
		tr, err := NewBearerTransport("https://example.test", base, first, func(context.Context) (*BearerToken, error) {
			if stage != "reopening body" {
				cancel()
			}
			return &BearerToken{Value: "second"}, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		body := &trackedRequestBody{Reader: strings.NewReader("fixture")}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://example.test/tasks", body)
		if err != nil {
			t.Fatal(err)
		}
		reopened := &trackedRequestBody{Reader: strings.NewReader("fixture")}
		req.GetBody = func() (io.ReadCloser, error) {
			if stage != "reopening body" {
				t.Fatal("reopened a cancelled write")
			}
			cancel()
			return reopened, nil
		}
		_, err = tr.RoundTrip(req)
		wantCalls := 1
		if stage == "early" {
			wantCalls = 0
		}
		if !errors.Is(err, context.Canceled) || !body.closed || calls != wantCalls || reopened.closed != (stage == "reopening body") {
			t.Errorf("%s: calls=%d, closed=%v and %v, err=%v", stage, calls, body.closed, reopened.closed, err)
		}
		cancel()
	}
}

func TestBearerCancelledWaiterDoesNotWaitForAnotherRefresh(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		resume := make(chan struct{})
		base := roundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
		})
		expired := &BearerToken{Value: "first", ExpiresAt: time.Now().Add(-time.Minute)}
		tr, err := NewBearerTransport("https://example.test", base, expired, func(context.Context) (*BearerToken, error) {
			<-resume
			return &BearerToken{Value: "second"}, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		get := func(ctx context.Context) error {
			response, err := Do(ctx, &http.Client{Transport: tr}, http.MethodGet, "https://example.test/tasks", nil, nil)
			if response != nil {
				response.Body.Close()
			}
			return err
		}
		owner := make(chan error, 1)
		go func() { owner <- get(t.Context()) }()
		defer func() {
			close(resume)
			if err := <-owner; err != nil {
				t.Error(err)
			}
		}()
		synctest.Wait()
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { done <- get(ctx) }()
		synctest.Wait()
		cancel()
		synctest.Wait()
		select {
		case err := <-done:
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("waiter error = %v", err)
			}
		default:
			t.Error("cancelled request still waiting for another refresh")
		}
	})
}

func TestBearerTransportReplaysConcurrentWritesAfterOneRefresh(t *testing.T) {
	var refreshes atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil || string(body) != "fixture" {
			t.Error("write request body was changed during retry")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch r.Header.Get("Authorization") {
		case "Bearer first":
			w.WriteHeader(http.StatusUnauthorized)
		case "Bearer second":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Error("missing client authorization")
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer api.Close()
	transport, err := NewBearerTransport(api.URL, api.Client().Transport, &BearerToken{
		Value: "first", ExpiresAt: time.Now().Add(time.Hour),
	}, func(context.Context) (*BearerToken, error) {
		refreshes.Add(1)
		return &BearerToken{Value: "second", ExpiresAt: time.Now().Add(time.Hour)}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: transport}
	var requests sync.WaitGroup
	for range 10 {
		requests.Go(func() {
			resp, err := Do(t.Context(), client, http.MethodPost, api.URL, strings.NewReader("fixture"), nil)
			if err != nil {
				t.Error(err)
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusNoContent {
				t.Errorf("write returned %s", resp.Status)
			}
		})
	}
	requests.Wait()
	if got := refreshes.Load(); got != 1 {
		t.Errorf("performed %d refreshes, want 1", got)
	}
}

func TestBearerTransportKeepsAuthorizationOnItsOrigin(t *testing.T) {
	cdn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("a different origin received server authorization")
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer cdn.Close()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fixture" {
			t.Error("server did not receive client authorization")
		}
		http.Redirect(w, r, cdn.URL, http.StatusFound)
	}))
	defer api.Close()
	transport, err := NewBearerTransport(api.URL, nil, &BearerToken{Value: "fixture"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := Do(t.Context(), &http.Client{Transport: transport}, http.MethodGet, api.URL, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Errorf("redirected request returned %s", resp.Status)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (roundTrip roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return roundTrip(request)
}

func TestBearerTransportNormalizesItsOriginPort(t *testing.T) {
	base := roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if request.Header.Get("Authorization") != "Bearer fixture" {
			t.Error("server did not receive client authorization")
		}
		return &http.Response{StatusCode: http.StatusNoContent, Body: http.NoBody}, nil
	})
	transport, err := NewBearerTransport("https://example.test:443", base, &BearerToken{Value: "fixture"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := Do(t.Context(), &http.Client{Transport: transport}, http.MethodGet, "https://example.test", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
}
