package school

import (
	"context"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"
)

func TestPortalTokenNeverFallsBackToPasswordOrOTP(t *testing.T) {
	fail := func(context.Context, Credentials, []LoginTarget) (*http.Client, error) {
		t.Fatal("token path called a browser or legacy authenticator")
		return nil, nil
	}
	c := NewClientWithOptions(Credentials{PortalToken: "synthetic", Identity: "invalid", Username: "legacy", Password: "legacy", TOTP: "legacy"}, ProgramGraduate, Options{
		Transport: casFixtureTransport(t, nil), Authenticator: fail, OTPAuthenticator: fail,
	})
	if _, err := c.newAuthenticatedClient(t.Context(), LoginTarget{}); err == nil {
		t.Fatal("accepted invalid identity")
	}
}

func TestPortalServiceRequiresActualSession(t *testing.T) {
	for _, path := range []string{"/login", "/for-std/course-table", "/for-std/course-table/123"} {
		jar, _ := cookiejar.New(nil)
		client := &http.Client{Jar: jar, Transport: portalServiceTransport{path: path}}
		target := LoginTarget{LoginURL: "https://id.ustc.edu.cn/cas/login?service=jw", ExpectedHost: "jw.ustc.edu.cn", PostLoginURLs: []string{"https://jw.ustc.edu.cn/for-std/course-table"}}
		err := authenticateTokenTarget(t.Context(), client, target)
		if (err == nil) != (path == "/for-std/course-table/123") {
			t.Fatalf("path %s: %v", path, err)
		}
	}
}

func TestPortalCatalogUsesSessionCallback(t *testing.T) {
	for _, issueCookie := range []bool{true, false} {
		c := NewClientWithOptions(Credentials{PortalToken: "synthetic", Identity: "graduate"}, ProgramUndergraduate, Options{
			Transport: courseTableTransport(func(r *http.Request) (*http.Response, error) {
				status, body := 200, ""
				headers := make(http.Header)
				switch r.URL.Host + r.URL.Path {
				case "i.ustc.edu.cn/common/direct-third-url":
					status = 302
					headers.Set("Location", "https://id.ustc.edu.cn/cas/bootstrap")
				case "id.ustc.edu.cn/cas/bootstrap":
					headers.Add("Set-Cookie", "SOURCEID_TGC=fixture; Path=/cas/; Secure")
				case "id.ustc.edu.cn/gate/getUser":
					body = `{"objectId":"graduate","username":"SA123"}`
				case "id.ustc.edu.cn/cas/api/user/identity/find/graduate":
					body = `{"code":200,"data":{"identities":[{"identityId":"graduate","identityCategoryCode":"03","value":"SA123"}]}}`
				case "id.ustc.edu.cn/cas/login":
					service := r.URL.Query().Get("service")
					if service != "https://catalog.ustc.edu.cn/ustc_cas_login?next=https://catalog.ustc.edu.cn/" {
						t.Fatal("Catalog login did not target the ticket callback")
					}
					status = 302
					headers.Set("Location", service+"&ticket=fixture")
				case "catalog.ustc.edu.cn/ustc_cas_login":
					status = 302
					headers.Set("Location", "https://catalog.ustc.edu.cn/")
					if issueCookie {
						headers.Add("Set-Cookie", "ustc_cas_auth=fixture; Path=/; Secure")
					}
				case "catalog.ustc.edu.cn/", "catalog.ustc.edu.cn/api/restricted":
				default:
					t.Fatal("unexpected Catalog authentication request")
				}
				return &http.Response{StatusCode: status, Header: headers, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
			}),
		})
		_, err := c.newCatalogClient(t.Context())
		if (err == nil) != issueCookie {
			t.Fatalf("issued session=%t: %v", issueCookie, err)
		}
	}
}

type portalServiceTransport struct{ path string }

func (p portalServiceTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	status := 200
	headers := make(http.Header)
	if r.URL.Host == "id.ustc.edu.cn" || r.URL.Path == "/for-std/course-table" && p.path != "/for-std/course-table" {
		status = 302
		headers.Set("Location", "https://jw.ustc.edu.cn"+p.path)
	}
	return &http.Response{StatusCode: status, Header: headers, Body: io.NopCloser(strings.NewReader("fixture")), Request: r}, nil
}

func TestPortalServiceRedirectUsesIDCASCookie(t *testing.T) {
	jar, _ := cookiejar.New(nil)
	origin, _ := url.Parse("https://id.ustc.edu.cn/cas/login")
	jar.SetCookies(origin, []*http.Cookie{{Name: "SOURCEID_TGC", Value: "fixture", Path: "/cas/", Secure: true}})
	seen := false
	client := &http.Client{Jar: jar, Transport: portalRedirectTransport{t: t, seen: &seen}}
	err := authenticateTokenTarget(t.Context(), client, LoginTarget{LoginURL: "https://jw.ustc.edu.cn/ucas-sso/login", ExpectedHost: "jw.ustc.edu.cn"})
	if err != nil || !seen {
		t.Fatalf("CAS redirect: seen=%t error=%v", seen, err)
	}
}

func TestGraduatePortalKeepsSameHostRedirectOnHTTPS(t *testing.T) {
	const host = "yjs1.ustc.edu.cn"
	for _, tc := range []struct {
		location string
		ok       bool
	}{
		{"http://" + host + "/gsapp/index.do?view=schedule", true},
		{"http://" + host + ":8080/gsapp/", false},
		{"http://user@" + host + "/gsapp/", false},
		{"http://other.ustc.edu.cn/gsapp/", false},
		{"https://other.ustc.edu.cn/gsapp/", false},
	} {
		t.Run(tc.location, func(t *testing.T) {
			jar, _ := cookiejar.New(nil)
			seen := false
			client := &http.Client{Jar: jar, Transport: courseTableTransport(func(r *http.Request) (*http.Response, error) {
				if r.URL.Scheme != "https" || r.URL.Host != host || r.URL.User != nil {
					t.Fatal("unexpected origin")
				}
				res := &http.Response{Request: r, Header: make(http.Header), Body: http.NoBody, StatusCode: http.StatusOK}
				if r.URL.Path == "/start" {
					res.StatusCode = http.StatusFound
					res.Header.Set("Set-Cookie", "session=fixture; Secure; Path=/")
					res.Header.Set("Location", tc.location)
					return res, nil
				}
				if r.URL.RequestURI() != "/gsapp/index.do?view=schedule" || r.Header.Get("Referer") != "" ||
					r.Header.Get("Cookie") != "session=fixture" {
					t.Fatal("unexpected request after redirect")
				}
				seen = true
				return res, nil
			})}
			target := LoginTarget{LoginURL: "https://" + host + "/start", ExpectedHost: host}
			err := authenticateTokenTarget(t.Context(), client, target)
			if (err == nil) != tc.ok || seen != tc.ok {
				t.Fatalf("incorrect redirect handling: seen=%t error=%v", seen, err)
			}
		})
	}
}

type portalRedirectTransport struct {
	t    *testing.T
	seen *bool
}

func (p portalRedirectTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	status := 302
	headers := make(http.Header)
	switch r.URL.Host + r.URL.Path {
	case "jw.ustc.edu.cn/ucas-sso/login":
		headers.Set("Location", "https://passport.ustc.edu.cn/login?service=jw")
	case "id.ustc.edu.cn/cas/login":
		*p.seen = true
		if r.Header.Get("Cookie") != "SOURCEID_TGC=fixture" {
			p.t.Fatal("CAS cookie lost during alias normalization")
		}
		headers.Set("Location", "https://jw.ustc.edu.cn/home")
	case "jw.ustc.edu.cn/home":
		status = 200
	default:
		p.t.Fatal("unexpected redirect destination")
	}
	return &http.Response{StatusCode: status, Header: headers, Body: io.NopCloser(strings.NewReader("fixture")), Request: r}, nil
}
