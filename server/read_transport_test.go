package server

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

type readTestBody struct {
	io.Reader
	closed bool
}

func (b *readTestBody) Close() error {
	b.closed = true
	return nil
}

func TestReadTransportHonorsRetryAfterAndClosesDiscardedResponses(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, header string
		start        time.Duration
		requests     int
	}{
		{name: "numeric Retry-After", header: "2", start: 2 * time.Second, requests: 2},
		{name: "date Retry-After", header: "date", start: 4 * time.Second, requests: 2},
		{name: "above time budget", header: "6", requests: 1},
		{name: "overflows seconds", header: "12345678901234567890123456", requests: 1},
		{name: "local backoff", start: 250 * time.Millisecond, requests: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				header := tc.header
				if header == "date" {
					header = start.Add(4 * time.Second).UTC().Format(http.TimeFormat)
				}
				body := &readTestBody{Reader: strings.NewReader("try later")}
				attempts := 0
				base := roundTripFunc(func(*http.Request) (*http.Response, error) {
					attempts++
					if attempts == 1 {
						return &http.Response{StatusCode: http.StatusTooManyRequests, Body: body, Header: http.Header{
							"Retry-After": {header},
						}}, nil
					}
					if time.Since(start) != tc.start || !body.closed {
						t.Errorf("retry started after %v, prior response closed %v", time.Since(start), body.closed)
					}
					return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
				})
				transport, err := NewReadTransport(base, ReadPolicy{MaxRetries: 1})
				if err != nil {
					t.Fatal(err)
				}
				response, err := transport.RoundTrip(newReadTestRequest(t, t.Context(), http.MethodGet, nil))
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = response.Body.Close() }()
				if attempts != tc.requests {
					t.Fatalf("got %d requests, want %d", attempts, tc.requests)
				}
				if tc.requests == 1 {
					if response.StatusCode != http.StatusTooManyRequests || body.closed {
						t.Fatal("initial response was not returned intact")
					}
				} else if response.StatusCode != http.StatusOK {
					t.Fatal("retry did not return the successful response")
				}
			})
		})
	}
}

func TestReadTransportOnlyRetriesTemporaryReadResponses(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, method string
		status       int
		body         io.Reader
		err          error
		wantCalls    int
	}{
		{name: "unauthorized", method: http.MethodGet, status: 401, wantCalls: 1},
		{name: "forbidden", method: http.MethodGet, status: 403, wantCalls: 1},
		{name: "session refresh error", method: http.MethodGet, err: ErrRefreshFailed, wantCalls: 1},
		{name: "write", method: http.MethodPost, status: 503, wantCalls: 1},
		{name: "read with explicit body", method: http.MethodGet, status: 503, body: strings.NewReader("payload"), wantCalls: 1},
		{name: "head", method: http.MethodHead, status: 504, wantCalls: 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				calls := 0
				base := roundTripFunc(func(request *http.Request) (*http.Response, error) {
					calls++
					if request.Body != nil {
						_ = request.Body.Close()
					}
					if tt.err != nil {
						return nil, tt.err
					}
					return &http.Response{StatusCode: tt.status, Body: http.NoBody}, nil
				})
				transport, err := NewReadTransport(base, ReadPolicy{MaxRetries: 2})
				if err != nil {
					t.Fatal(err)
				}
				response, err := transport.RoundTrip(newReadTestRequest(t, t.Context(), tt.method, tt.body))
				if calls != tt.wantCalls || !errors.Is(err, tt.err) {
					t.Fatalf("got %d requests and error %v", calls, err)
				}
				if response != nil {
					_ = response.Body.Close()
					if response.StatusCode != tt.status {
						t.Fatalf("unexpected response status %d", response.StatusCode)
					}
				}
			})
		})
	}
}

func TestReadTransportCancelsDuringBackoff(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var attempts int
		body := &readTestBody{Reader: strings.NewReader("try later")}
		transport, err := NewReadTransport(roundTripFunc(func(*http.Request) (*http.Response, error) {
			attempts++
			return &http.Response{StatusCode: http.StatusServiceUnavailable, Body: body}, nil
		}), ReadPolicy{MaxConcurrent: 1, MaxRetries: 1})
		if err != nil {
			t.Fatal(err)
		}

		result := make(chan error, 1)
		go func() {
			_, err := transport.RoundTrip(newReadTestRequest(t, ctx, http.MethodGet, nil))
			result <- err
		}()
		synctest.Wait()
		cancel()
		if err := <-result; !errors.Is(err, context.Canceled) || attempts != 1 || !body.closed || len(transport.slots) != 0 {
			t.Fatalf("got %v, %d attempts, response closed %v and %d active reads", err, attempts, body.closed, len(transport.slots))
		}
	})
}

func TestReadTransportWorksInsideBearerTransport(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var headers []string
		base := roundTripFunc(func(request *http.Request) (*http.Response, error) {
			headers = append(headers, request.Header.Get("Authorization"))
			status := http.StatusOK
			switch len(headers) {
			case 1:
				status = http.StatusUnauthorized
			case 2:
				status = http.StatusServiceUnavailable
			}
			return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader("body"))}, nil
		})
		read, err := NewReadTransport(base, ReadPolicy{MaxConcurrent: 1, MaxRetries: 1})
		if err != nil {
			t.Fatal(err)
		}
		refreshes := 0
		bearer, err := NewBearerTransport("https://campus.example.test", read,
			&BearerToken{Value: "before"}, func(context.Context) (*BearerToken, error) {
				refreshes++
				return &BearerToken{Value: "after"}, nil
			})
		if err != nil {
			t.Fatal(err)
		}
		response, err := bearer.RoundTrip(newReadTestRequest(t, t.Context(), http.MethodGet, nil))
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		if response.StatusCode != http.StatusOK || refreshes != 1 ||
			!slices.Equal(headers, []string{"Bearer before", "Bearer after", "Bearer after"}) ||
			len(read.slots) != 0 {
			t.Fatalf("got status %d, %d refreshes and requests %v", response.StatusCode, refreshes, headers)
		}
	})
}

func TestReadTransportKeepsCapacityUntilBodyConsumedOrClosed(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		transport, err := NewReadTransport(roundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("result"))}, nil
		}), ReadPolicy{MaxConcurrent: 1})
		if err != nil {
			t.Fatal(err)
		}
		first, err := transport.RoundTrip(newReadTestRequest(t, t.Context(), http.MethodGet, nil))
		if err != nil {
			t.Fatal(err)
		}
		results := make(chan error, 1)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		go func() {
			response, err := transport.RoundTrip(newReadTestRequest(t, ctx, http.MethodGet, nil))
			if response != nil {
				defer func() { _ = response.Body.Close() }()
			}
			results <- err
		}()
		synctest.Wait()
		if len(results) != 0 {
			t.Fatal("another read was dispatched before the caller finished reading")
		}
		cancel()
		if err := <-results; !errors.Is(err, context.Canceled) {
			t.Fatalf("queued read returned %v", err)
		}
		if _, err := io.ReadAll(first.Body); err != nil || len(transport.slots) != 0 {
			t.Fatalf("body EOF did not release capacity, %v", err)
		}
		_ = first.Body.Close()

		other, err := transport.RoundTrip(newReadTestRequest(t, t.Context(), http.MethodGet, nil))
		if err != nil {
			t.Fatal(err)
		}
		if err := other.Body.Close(); err != nil || len(transport.slots) != 0 {
			t.Fatalf("body Close did not release capacity, %v", err)
		}
	})
}

func newReadTestRequest(t *testing.T, ctx context.Context, method string, body io.Reader) *http.Request {
	t.Helper()
	request, err := http.NewRequestWithContext(ctx, method, "https://campus.example.test/resource", body)
	if err != nil {
		t.Fatal(err)
	}
	return request
}
