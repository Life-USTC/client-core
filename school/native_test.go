package school

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/Life-USTC/client-core/ustc"
)

func TestNativeScoreListRequiresCompleteResponse(t *testing.T) {
	// A fragment can still be valid JSON and look like an empty report.
	const body = `{"semesters":[]}`
	for _, status := range []int{http.StatusOK, http.StatusPartialContent, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var calls int
			client := NewNativeClient(&http.Client{Transport: courseTableTransport(func(req *http.Request) (*http.Response, error) {
				calls++
				if req.Method != http.MethodGet || req.URL.String() != ustc.ScalarScoreListURL(1) || req.Header.Get("Range") != "" {
					t.Fatal("expected one full grade report request")
				}
				return importParserResponse(req, status, body), nil
			})})
			data, err := client.FetchScoreList(t.Context(), 1)
			if calls != 1 {
				t.Fatalf("requested the report %d times", calls)
			}
			if status == http.StatusOK {
				if err != nil || string(data) != body {
					t.Fatal("complete grade report was not preserved")
				}
				return
			}
			if data != nil || err == nil || strings.Contains(err.Error(), body) || strings.Contains(err.Error(), "trainTypeId") {
				t.Fatal("expected only an error without the report or query")
			}
		})
	}
}

func TestNativeGraduateAppCoursesUseOnlyTheAppSession(t *testing.T) {
	const body = `{"d":{"lists":[{"course_name":"Algebra (M.01)"},{"course_name":"Optics (P.02)"}]}}`
	var calls int
	client := NewNativeClient(&http.Client{Transport: courseTableTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Method != http.MethodGet || req.URL.String() != ustc.GraduateAppCoursesURL || req.Body != nil {
			t.Fatal("expected only the graduate app GET")
		}
		return importParserResponse(req, http.StatusOK, body), nil
	})})
	data, err := client.FetchGraduateAppCourses(t.Context())
	if err != nil || string(data) != body || calls != 1 {
		t.Fatalf("graduate response changed or extra requests made: calls=%d err=%v", calls, err)
	}
	codes, err := ustc.ParseGraduateAppCourseCodes(data)
	if err != nil || !slices.Equal(codes, []string{"M.01", "P.02"}) {
		t.Fatal("could not parse graduate selections locally")
	}
}

func TestNativeGraduateAppCoursesDiscardPartialResponse(t *testing.T) {
	client := NewNativeClient(&http.Client{Transport: courseTableTransport(func(req *http.Request) (*http.Response, error) {
		res := importParserResponse(req, http.StatusOK, "")
		res.Body = io.NopCloser(io.MultiReader(strings.NewReader("private-selection"), iotest.ErrReader(io.ErrUnexpectedEOF)))
		return res, nil
	})})
	data, err := client.FetchGraduateAppCourses(t.Context())
	if data != nil || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal("an interrupted selection must return only the read error")
	}
}

func TestNativeGraduateFailureStopsBeforePublicLookup(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		cancel bool
	}{
		{"rejected", http.StatusForbidden, false},
		{"partial", http.StatusPartialContent, false},
		{"malformed", http.StatusOK, false},
		{"canceled", 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			privateText := "private-selection"
			if tc.status == http.StatusPartialContent {
				privateText = `{"d":{"lists":[{"course_name":"Algebra (M.01)"}]}}`
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			client := NewNativeClient(&http.Client{Transport: courseTableTransport(func(req *http.Request) (*http.Response, error) {
				if req.URL.String() != ustc.GraduateAppCoursesURL {
					t.Fatal("unexpected follow-up request")
				}
				if tc.cancel {
					cancel()
					return nil, req.Context().Err()
				}
				return importParserResponse(req, tc.status, privateText), nil
			})})
			ids, err := client.FetchGraduateCourseIDs(ctx, "https://fixture.invalid", "461")
			if ids != nil || err == nil || strings.Contains(err.Error(), privateText) {
				t.Fatal("failed selection should not expose a payload or return IDs")
			}
			if tc.cancel && !errors.Is(err, context.Canceled) {
				t.Fatal("lost cancellation")
			}
		})
	}
}

func TestNativeBlackboardHandlesFinalAnchorLikeTheBrowser(t *testing.T) {
	const firstLink = "https://www.bb.ustc.edu.cn/nginx_auth/login.php"
	const finalLink = "https://example.test/final"
	networkErr := errors.New("offline")
	for _, tc := range []struct {
		name       string
		finalHTML  string
		wantFollow bool
	}{
		{name: "malformed", finalHTML: `<a href="https://[broken">Invalid</a><a href="https://example.test/ignored">Later</a>`},
		{name: "first anchor missing href", finalHTML: `<a>Missing href</a><a href="https://example.test/ignored">Later</a>`},
		{name: "usable final link", finalHTML: `<a href="https://example.test/final">Continue</a>`, wantFollow: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home, err := url.Parse(ustc.NativeBlackboardHomeURL)
			if err != nil {
				t.Fatal(err)
			}
			var requests []string
			session := NewNativeClient(&http.Client{Transport: courseTableTransport(func(req *http.Request) (*http.Response, error) {
				requests = append(requests, req.URL.String())
				switch req.URL.String() {
				case ustc.NativeBlackboardCASLoginURL:
					landing := req.Clone(req.Context())
					landing.URL = home
					return importParserResponse(landing, http.StatusOK, `<a href="login.php">Continue</a>`), nil
				case firstLink:
					return importParserResponse(req, http.StatusOK, tc.finalHTML), nil
				case finalLink:
					return nil, networkErr
				default:
					t.Fatalf("unexpected request %s", req.URL)
					return nil, nil
				}
			})})
			ready, err := session.EstablishBlackboardSession(context.Background())
			expected := []string{ustc.NativeBlackboardCASLoginURL, firstLink}
			if tc.wantFollow {
				expected = append(expected, finalLink)
				if ready || !errors.Is(err, networkErr) {
					t.Fatalf("ready=%v err=%v; want network error", ready, err)
				}
			} else if !ready || err != nil {
				t.Fatalf("ready=%v err=%v; want ready without following malformed anchor", ready, err)
			}
			if !slices.Equal(requests, expected) {
				t.Fatalf("requests=%v; want %v", requests, expected)
			}
		})
	}
}
