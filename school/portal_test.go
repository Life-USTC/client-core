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
