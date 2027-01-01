package portal

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/net/publicsuffix"
)

const (
	youngTestCallback = "https://young.ustc.edu.cn/login/sc-wisdom-group-learning/"
	youngTestTicket   = "ST-fixture-once"
	youngTestToken    = "fixture-service-token"
)

type youngSessionTransport func(*http.Request) (*http.Response, error)

func (f youngSessionTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func youngSessionTestClient(t *testing.T, transport youngSessionTransport) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List})
	if err != nil {
		t.Fatal(err)
	}
	cas := &url.URL{Scheme: "https", Host: "id.ustc.edu.cn", Path: "/cas/"}
	jar.SetCookies(cas, []*http.Cookie{{Name: "SOURCEID_TGC", Value: "fixture-cas", Path: "/cas/", Secure: true}})
	return &http.Client{Jar: jar, Transport: transport}
}

func youngSessionTestResponse(req *http.Request, code int, headers http.Header, body string) *http.Response {
	return &http.Response{Request: req, StatusCode: code, Header: headers, Body: io.NopCloser(strings.NewReader(body))}
}

func TestYoungSession(t *testing.T) {
	var requests int
	client := youngSessionTestClient(t, func(req *http.Request) (*http.Response, error) {
		requests++
		if req.Header.Get("Token") != "" || req.Header.Get("X-Access-Token") != "" {
			t.Fatal("the authentication request carried a portal or Young token")
		}
		switch req.URL.Host + req.URL.Path {
		case "id.ustc.edu.cn/cas/login":
			if req.URL.Query().Get("service") != youngTestCallback || req.Header.Get("Cookie") != "SOURCEID_TGC=fixture-cas" {
				t.Fatal("CAS request omitted the Young service or existing CAS session")
			}
			return youngSessionTestResponse(req, http.StatusFound, http.Header{
				"Location": {youngTestCallback + "?ticket=" + youngTestTicket},
			}, ""), nil
		case "young.ustc.edu.cn/login/sc-wisdom-group-learning/":
			if req.URL.Query().Get("ticket") != youngTestTicket || req.Header.Get("Cookie") != "" || req.Header.Get("Referer") != "" {
				t.Fatal("Young callback carried unexpected authentication headers")
			}
			return youngSessionTestResponse(req, http.StatusOK, http.Header{
				"Set-Cookie": {"young_callback=fixture; Path=/login/; Secure"},
			}, ""), nil
		case "young.ustc.edu.cn/login/wisdom-group-learning-bg/cas/client/checkSsoLogin":
			if req.URL.Query().Get("ticket") != youngTestTicket || req.URL.Query().Get("service") != youngTestCallback {
				t.Fatal("ticket exchange did not carry the expected CAS ticket and service")
			}
			if req.Header.Get("Accept") != "application/json" || req.Header.Get("Referer") != youngTestCallback ||
				req.Header.Get("Cookie") != "young_callback=fixture" {
				t.Fatal("ticket exchange did not carry the expected headers")
			}
			return youngSessionTestResponse(req, http.StatusOK, nil, `{"success":true,"result":{"token":"`+youngTestToken+`"}}`), nil
		default:
			t.Fatal("unexpected Young session request")
			return nil, nil
		}
	})
	token, err := youngSession(context.Background(), client)
	if err != nil || token != youngTestToken || requests != 3 {
		t.Fatalf("session success = %t, requests = %d, err = %v", token == youngTestToken, requests, err)
	}
}

func TestYoungSessionRejectsUnsafeRedirects(t *testing.T) {
	for _, tc := range []struct {
		name         string
		target       string
		fromCallback bool
	}{
		{"external origin", "https://example.invalid/?ticket=" + youngTestTicket, false},
		{"insecure callback", "http://young.ustc.edu.cn/login/sc-wisdom-group-learning/", false},
		{"unexpected Young path", "https://young.ustc.edu.cn/other", false},
		{"redirect after callback", "https://id.ustc.edu.cn/cas/login?ticket=" + youngTestTicket, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests int
			client := youngSessionTestClient(t, func(req *http.Request) (*http.Response, error) {
				requests++
				switch {
				case requests == 1 && tc.fromCallback:
					return youngSessionTestResponse(req, http.StatusFound, http.Header{
						"Location": {youngTestCallback + "?ticket=" + youngTestTicket},
					}, ""), nil
				case requests == 1 || (requests == 2 && tc.fromCallback):
					return youngSessionTestResponse(req, http.StatusFound, http.Header{"Location": {tc.target}}, ""), nil
				default:
					t.Fatal("followed an unsafe redirect")
					return nil, nil
				}
			})
			token, err := youngSession(context.Background(), client)
			if !errors.Is(err, ErrSession) || token != "" || strings.Contains(err.Error(), youngTestTicket) {
				t.Fatalf("unexpected redirect rejection, err = %v", err)
			}
		})
	}
}

func TestYoungSessionExchangeFailures(t *testing.T) {
	for _, tc := range []struct {
		name string
		send func(*http.Request) (*http.Response, error)
		want error
	}{
		{"redirect", func(req *http.Request) (*http.Response, error) {
			return youngSessionTestResponse(req, http.StatusTemporaryRedirect, http.Header{
				"Location": {youngTestCallback + "?ticket=" + youngTestTicket},
			}, ""), nil
		}, ErrSession},
		{"transport error", func(req *http.Request) (*http.Response, error) { return nil, errors.New(req.URL.String()) }, ErrTransport},
		{"malformed payload", func(req *http.Request) (*http.Response, error) {
			return youngSessionTestResponse(req, http.StatusOK, nil, youngTestToken), nil
		}, ErrResponse},
		{"rejected exchange", func(req *http.Request) (*http.Response, error) {
			return youngSessionTestResponse(req, http.StatusOK, nil, `{"success":false,"result":{"token":"`+youngTestToken+`"}}`), nil
		}, ErrSession},
		{"oversized payload", func(req *http.Request) (*http.Response, error) {
			return youngSessionTestResponse(req, http.StatusOK, nil, strings.Repeat("x", maxYoungSessionResponse+1)), nil
		}, ErrTooLarge},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests int
			client := youngSessionTestClient(t, func(req *http.Request) (*http.Response, error) {
				requests++
				switch requests {
				case 1:
					return youngSessionTestResponse(req, http.StatusFound, http.Header{
						"Location": {youngTestCallback + "?ticket=" + youngTestTicket},
					}, ""), nil
				case 2:
					return youngSessionTestResponse(req, http.StatusOK, nil, ""), nil
				case 3:
					return tc.send(req)
				default:
					t.Fatal("the session exchange retried or followed a redirect")
					return nil, nil
				}
			})
			token, err := youngSession(context.Background(), client)
			if !errors.Is(err, tc.want) || token != "" || requests != 3 ||
				strings.Contains(err.Error(), youngTestTicket) || strings.Contains(err.Error(), youngTestToken) {
				t.Fatalf("unexpected exchange result, requests = %d, err = %v", requests, err)
			}
		})
	}
}
