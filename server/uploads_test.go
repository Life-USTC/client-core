package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

func TestUploadFileReplaysTheSameBytesAfterRefresh(t *testing.T) {
	steps := make(chan string, 4)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read upload request: %v", err)
		}
		switch {
		case r.Method == http.MethodPut:
			if string(body) != "abc" || r.ContentLength != 3 || r.URL.Query().Get("key") != "attachment" || r.Header.Get("Content-Type") != "text/plain" {
				t.Errorf("upload bytes = %q, length = %d, URL = %s, headers = %v", body, r.ContentLength, r.URL, r.Header)
			}
			steps <- r.Header.Get("Authorization")
			if r.Header.Get("Authorization") == "Bearer old" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = io.WriteString(w, `{"success":true}`)
		case strings.HasSuffix(r.URL.Path, "/complete"):
			steps <- "complete"
			var values map[string]any
			if err := json.Unmarshal(body, &values); err != nil || values["key"] != "attachment" || values["filename"] != "demo.txt" {
				t.Errorf("invalid completion %s (%v)", body, err)
			}
			_, _ = io.WriteString(w, `{"upload":{"id":"demo","key":"attachment"}}`)
		default:
			steps <- "reserve"
			var values map[string]any
			if err := json.Unmarshal(body, &values); err != nil || values["size"] != "3" || values["contentType"] != "text/plain" {
				t.Errorf("invalid reservation %s (%v)", body, err)
			}
			_, _ = io.WriteString(w, `{"key":"attachment"}`)
		}
	})
	host := httptest.NewServer(handler)
	defer host.Close()
	transport, err := NewBearerTransport(host.URL, host.Client().Transport, &BearerToken{Value: "old"}, func(context.Context) (*BearerToken, error) {
		return &BearerToken{Value: "new"}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	client := NewRESTClient(host.URL, &http.Client{Transport: transport})
	result, err := UploadFile(t.Context(), client, UploadInput{Filename: "demo.txt", ContentType: "text/plain", Size: 3, Body: strings.NewReader("abc")})
	close(steps)
	if err != nil || result.Key != "attachment" || result.Completion.Upload.Id != "demo" {
		t.Fatalf("upload = %#v, %v", result, err)
	}
	var got []string
	for step := range steps {
		got = append(got, step)
	}
	if !reflect.DeepEqual(got, []string{"reserve", "Bearer old", "Bearer new", "complete"}) {
		t.Fatalf("upload steps = %v", got)
	}
}

func TestUploadReservationUsesServerOriginAndExactKey(t *testing.T) {
	const base = "https://example.invalid/"
	const path = "/api/workspace/uploads/object"
	if got, err := UploadReservationTarget(base, path+"?key=literal%2Bkey", "literal+key", 1, 2, 2, 0); err != nil || got != base+path[1:]+"?key=literal%2Bkey" {
		t.Fatalf("reservation = %q, %v", got, err)
	}
	if _, err := UploadReservationTarget(base, "https://other.invalid"+path+"?key=attachment", "attachment", 1, 2, 2, 0); !errors.Is(err, ErrInvalidAttachmentTarget) {
		t.Fatalf("foreign reservation returned %v", err)
	}
	for _, target := range []string{path + "?key=attachment&key=attachment", path + "?key=attachment&extra=1", path + "?key=unrelated", path + "?key=attachment#fragment"} {
		if _, err := UploadReservationTarget(base, target, "attachment", 1, 2, 2, 0); err == nil {
			t.Fatalf("accepted reservation target %q", target)
		}
	}
	if AttachmentRequestAllowed(base, "https://example.invalid:8443"+path, http.MethodPut) ||
		!AttachmentRequestAllowed(base, "https://example.invalid:443"+path, http.MethodPut) ||
		AttachmentRequestAllowed(base, base+path, http.MethodPost) {
		t.Fatal("attachment request origin and method rules changed")
	}
}

func TestUploadFileDoesNotSendBytesAfterRedirect(t *testing.T) {
	for _, status := range []int{http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			var redirected, completed atomic.Int32
			other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				redirected.Add(1)
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"success":true}`)
			}))
			defer other.Close()
			origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case r.Method == http.MethodPut:
					http.Redirect(w, r, other.URL, status)
				case strings.HasSuffix(r.URL.Path, "/complete"):
					completed.Add(1)
					_, _ = io.WriteString(w, `{"upload":{"id":"demo"}}`)
				default:
					_, _ = io.WriteString(w, `{"key":"attachment"}`)
				}
			}))
			defer origin.Close()
			_, err := UploadFile(t.Context(), NewRESTClient(origin.URL, origin.Client()), UploadInput{
				Filename: "fixture.txt", ContentType: "text/plain", Size: 3, Body: strings.NewReader("abc"),
			})
			if err == nil || redirected.Load() != 0 || completed.Load() != 0 {
				t.Fatalf("redirect gave %v with %d foreign requests and %d completed uploads", err, redirected.Load(), completed.Load())
			}
		})
	}
}

func TestUploadRetryDoesNotAttachBytesToRedirectedGet(t *testing.T) {
	var redirectGets atomic.Int32
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPut:
			http.Redirect(w, r, "/redirected", http.StatusFound)
		case r.URL.Path == "/redirected":
			redirectGets.Add(1)
			body, err := io.ReadAll(r.Body)
			if r.Method != http.MethodGet || err != nil || len(body) != 0 {
				t.Errorf("redirected GET received a body of %d bytes, err = %v", len(body), err)
			}
			if r.Header.Get("Authorization") == "Bearer old" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = io.WriteString(w, `{"success":true}`)
		case strings.HasSuffix(r.URL.Path, "/complete"):
			t.Error("upload completed after redirect")
			_, _ = io.WriteString(w, `{"upload":{"id":"demo"}}`)
		default:
			_, _ = io.WriteString(w, `{"key":"attachment"}`)
		}
	}))
	defer host.Close()
	transport, err := NewBearerTransport(host.URL, host.Client().Transport, &BearerToken{Value: "old"}, func(context.Context) (*BearerToken, error) {
		return &BearerToken{Value: "new"}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = UploadFile(t.Context(), NewRESTClient(host.URL, &http.Client{Transport: transport}), UploadInput{
		Filename: "fixture.txt", ContentType: "text/plain", Size: 3, Body: strings.NewReader("abc"),
	})
	if err == nil || redirectGets.Load() != 2 {
		t.Fatalf("redirected upload result = %v, GET count = %d", err, redirectGets.Load())
	}
}
