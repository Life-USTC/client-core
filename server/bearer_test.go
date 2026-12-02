package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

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
