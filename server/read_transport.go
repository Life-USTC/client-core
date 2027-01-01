package server

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ReadPolicy sets optional limits for GET and HEAD requests with no body.
type ReadPolicy struct {
	// MaxConcurrent bounds active reads through response body consumption
	// or close. Zero leaves concurrency to the underlying transport.
	MaxConcurrent int
	// MaxRetries is the number of retries after the first attempt. Accepted
	// values are 0 through 5. Zero disables retries.
	MaxRetries int
	// MinRetryDelay and MaxRetryDelay bound the exponential backoff. Zero
	// uses 250 ms and 5 s respectively. A Retry-After longer than the
	// maximum causes the original response to be returned immediately.
	MinRetryDelay, MaxRetryDelay time.Duration
}

// ReadTransport limits concurrent reads and optionally retries a small set
// of temporary HTTP statuses. Keep it underneath BearerTransport so retries
// repeat a single authorized read without triggering another token refresh.
type ReadTransport struct {
	base   http.RoundTripper
	policy ReadPolicy
	slots  chan struct{}
}

// NewReadTransport wraps base. A nil base uses http.DefaultTransport.
func NewReadTransport(base http.RoundTripper, policy ReadPolicy) (*ReadTransport, error) {
	if policy.MaxConcurrent < 0 || policy.MaxRetries < 0 || policy.MaxRetries > 5 ||
		policy.MinRetryDelay < 0 || policy.MaxRetryDelay < 0 {
		return nil, errors.New("invalid read transport limits")
	}
	if policy.MinRetryDelay == 0 {
		policy.MinRetryDelay = 250 * time.Millisecond
	}
	if policy.MaxRetryDelay == 0 {
		policy.MaxRetryDelay = 5 * time.Second
	}
	if policy.MinRetryDelay > policy.MaxRetryDelay {
		return nil, errors.New("minimum retry delay exceeds maximum")
	}
	if base == nil {
		base = http.DefaultTransport
	}
	transport := &ReadTransport{base: base, policy: policy}
	if policy.MaxConcurrent != 0 {
		transport.slots = make(chan struct{}, policy.MaxConcurrent)
	}
	return transport, nil
}

// RoundTrip applies the read policy to bodyless GET and HEAD requests. It
// passes all other methods, protocol upgrades, authorization responses and
// transport errors through without retrying them.
func (t *ReadTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if (request.Method != http.MethodGet && request.Method != http.MethodHead) ||
		(request.Body != nil && request.Body != http.NoBody) ||
		request.Header.Get("Upgrade") != "" {
		return t.base.RoundTrip(request)
	}

	ctx := request.Context()
	release := func() {}
	if t.slots != nil {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case t.slots <- struct{}{}:
			release = func() { <-t.slots }
		}
	}
	defer func() { release() }()

	delay := t.policy.MinRetryDelay
	for attempt := 0; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		response, err := t.base.RoundTrip(request.Clone(ctx))
		if err != nil || response == nil {
			return response, err
		}
		wait, retry := retryDelay(response, delay, t.policy.MaxRetryDelay)
		if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= wait {
			retry = false
		}
		if !retry || attempt >= t.policy.MaxRetries {
			if t.slots != nil && response.Body != nil && response.Body != http.NoBody &&
				response.StatusCode != http.StatusSwitchingProtocols {
				response.Body = &limitedReadBody{ReadCloser: response.Body, release: release}
				release = func() {}
			}
			return response, nil
		}
		if response.Body != nil {
			_ = response.Body.Close()
		}

		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
		// Compute the capped backoff without overflowing a time.Duration.
		delay += min(delay, t.policy.MaxRetryDelay-delay)
	}
}

// CloseIdleConnections closes idle connections if base supports it.
func (t *ReadTransport) CloseIdleConnections() {
	if closer, ok := t.base.(interface{ CloseIdleConnections() }); ok {
		closer.CloseIdleConnections()
	}
}

func retryDelay(response *http.Response, backoff, maximum time.Duration) (time.Duration, bool) {
	switch response.StatusCode {
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
	default:
		return 0, false
	}
	value := strings.TrimSpace(response.Header.Get("Retry-After"))
	if value == "" {
		return backoff, true
	}
	if strings.Trim(value, "0123456789") == "" {
		seconds, err := strconv.ParseUint(value, 10, 64)
		if err != nil || seconds > uint64(maximum/time.Second) {
			return 0, false
		}
		return max(backoff, time.Duration(seconds)*time.Second), true
	}
	if date, err := http.ParseTime(value); err == nil {
		delay := time.Until(date)
		return max(backoff, delay), delay <= maximum
	}
	return backoff, true
}

type limitedReadBody struct {
	io.ReadCloser
	once    sync.Once
	release func()
}

func (b *limitedReadBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err == io.EOF {
		b.once.Do(b.release)
	}
	return n, err
}

func (b *limitedReadBody) Close() error {
	defer b.once.Do(b.release)
	return b.ReadCloser.Close()
}
