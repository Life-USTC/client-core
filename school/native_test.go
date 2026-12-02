package school

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/Life-USTC/client-core/ustc"
)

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
