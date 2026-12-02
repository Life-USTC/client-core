package portal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"
)

func TestBootstrapFailuresPreserveCategoryWithoutSecrets(t *testing.T) {
	for _, tt := range []struct {
		name      string
		status    int
		transport error
		want      error
	}{
		{"upstream", 503, nil, ErrUpstream},
		{"throttled", 429, nil, ErrUpstream},
		{"session", 401, nil, ErrSession},
		{"transport", 0, errors.New("private upstream URL and cookie"), ErrTransport},
		{"timeout", 0, fmt.Errorf("private upstream URL: %w", context.DeadlineExceeded), context.DeadlineExceeded},
	} {
		t.Run(tt.name, func(t *testing.T) {
			jar, _ := cookiejar.New(nil)
			client := &http.Client{Jar: jar, Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
				if tt.transport != nil {
					return nil, tt.transport
				}
				return &http.Response{StatusCode: tt.status, Body: io.NopCloser(strings.NewReader("private response")), Header: make(http.Header), Request: r}, nil
			})}
			err := Authenticate(t.Context(), client, "private-token", "graduate")
			var failure *Failure
			if !errors.Is(err, tt.want) || errors.Is(err, ErrToken) || !errors.As(err, &failure) || failure.Stage != "bootstrap" || failure.StatusCode != tt.status {
				t.Fatalf("wrong classification: %v", err)
			}
			if strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), "https://") {
				t.Fatal("upstream details leaked")
			}
		})
	}
}

func TestMalformedUserIsNotReportedAsExpiredToken(t *testing.T) {
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("not user JSON")), Header: make(http.Header), Request: r}, nil
	})}
	err := Authenticate(t.Context(), client, "private-token", "graduate")
	var failure *Failure
	if !errors.Is(err, ErrResponse) || !errors.As(err, &failure) || failure.Stage != "bootstrap user" {
		t.Fatalf("wrong classification: %v", err)
	}
}
