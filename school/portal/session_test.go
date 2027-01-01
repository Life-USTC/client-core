package portal

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	login "github.com/Life-USTC/client-core/passport/portal"
	"github.com/Life-USTC/client-core/school"
)

const authSessionToken = "portal-fixture"

type authSessionTransport func(*http.Request) (*http.Response, error)

func (f authSessionTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func authSessionResponse(req *http.Request, status int, headers http.Header, body string) (*http.Response, error) {
	return &http.Response{
		Request: req, StatusCode: status, Header: headers, Body: io.NopCloser(strings.NewReader(body)),
	}, nil
}

func authSessionRedirect(req *http.Request, target string) (*http.Response, error) {
	return authSessionResponse(req, http.StatusFound, http.Header{"Location": {target}}, "")
}

type authSessionFixture struct {
	t          *testing.T
	bootstraps atomic.Int32
}

func (f *authSessionFixture) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Header.Get("Token") != "" || strings.Contains(req.Header.Get("Cookie"), "caller=") ||
		strings.Contains(req.Header.Get("Referer"), authSessionToken) {
		f.t.Error("received credentials outside their intended request")
	}
	switch req.URL.Host + req.URL.Path {
	case "i.ustc.edu.cn/common/direct-third-url":
		f.bootstraps.Add(1)
		if req.URL.Query().Get("token") != authSessionToken || req.Header.Get("Cookie") != "" {
			f.t.Error("expected a token and an empty cookie jar at bootstrap")
		}
		return authSessionRedirect(req, "https://id.ustc.edu.cn/gate/cas-success")
	case "id.ustc.edu.cn/gate/cas-success":
		return authSessionResponse(req, http.StatusOK, http.Header{
			"Set-Cookie": {"SOURCEID_TGC=fixture; Path=/cas/; Secure; HttpOnly"},
		}, "")
	case "id.ustc.edu.cn/gate/getUser":
		return authSessionResponse(req, http.StatusOK, nil, `{"objectId":"graduate","username":"SA0000"}`)
	case "id.ustc.edu.cn/cas/api/user/identity/find/graduate":
		return authSessionResponse(req, http.StatusOK, nil,
			`{"code":200,"data":{"identities":[{"identityId":"graduate","identityCategoryCode":"03","value":"SA0000"}]}}`)
	case "i.ustc.edu.cn/common/actionCasLogin", "app.ustc.edu.cn/appsquare/wap/default/index":
		if req.Header.Get("X-Requested-With") == "" {
			if req.Header.Get("Cookie") != "" {
				f.t.Error("service sign-in received cookies from another session")
			}
			return authSessionRedirect(req, "https://passport.ustc.edu.cn/login?"+url.Values{
				"service": {"https://" + req.URL.Host + "/fixture-callback"},
			}.Encode())
		}
		if req.URL.Host == servicesHost {
			f.checkServiceCookie(req)
			return authSessionResponse(req, http.StatusOK, nil, `{"e":0,"d":{"name":"示例指南","classify":[]}}`)
		}
	case "id.ustc.edu.cn/cas/login":
		target := req.URL.Query().Get("service")
		if (target != "https://"+homeHost+"/fixture-callback" && target != "https://"+servicesHost+"/fixture-callback") ||
			req.Header.Get("Cookie") != "SOURCEID_TGC=fixture" || req.Header.Get("Referer") != "" {
			f.t.Error("unexpected CAS service, cookie or referrer")
		}
		return authSessionRedirect(req, target+"?ticket=ST-fixture")
	case "i.ustc.edu.cn/fixture-callback", "app.ustc.edu.cn/fixture-callback":
		if req.URL.Query().Get("ticket") != "ST-fixture" || req.Header.Get("Cookie") != "" || req.Header.Get("Referer") != "" {
			f.t.Error("unexpected callback ticket, cookie or referrer")
		}
		// A domain cookie detects accidental sharing between the two hosts.
		return authSessionResponse(req, http.StatusOK, http.Header{
			"Set-Cookie": {"service=" + req.URL.Host + "; Domain=ustc.edu.cn; Path=/; Secure"},
		}, "")
	case "i.ustc.edu.cn/site/v2/app-index":
		f.checkServiceCookie(req)
		return authSessionResponse(req, http.StatusOK, nil, `{"e":0,"d":[{"id":"section","title":"示例栏目","show":true}]}`)
	}
	f.t.Errorf("unexpected fixture request to %s%s", req.URL.Host, req.URL.Path)
	return nil, errors.New("unexpected fixture request")
}

func (f *authSessionFixture) checkServiceCookie(req *http.Request) {
	if req.Header.Get("Cookie") != "service="+req.URL.Host || req.Header.Get("X-Requested-With") != "XMLHttpRequest" {
		f.t.Error("business request omitted its own service cookie or AJAX header")
	}
}

func TestSessionClientUsesOnlyThePortalGrant(t *testing.T) {
	fixture := &authSessionFixture{t: t}
	session := login.Session{PortalToken: authSessionToken}
	hc := &http.Client{Transport: authSessionTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Query().Has("access_token") || req.Header.Get("Authorization") != "" {
			t.Fatal("unrelated credential on a portal request")
		}
		return fixture.RoundTrip(req)
	})}
	client, info, err := NewSessionClient(t.Context(), hc, session)
	if err != nil || info.Current != "graduate" || len(info.Available) != 1 {
		t.Fatalf("identity discovery failed: %v", err)
	}
	if hc.Jar != nil || fixture.bootstraps.Load() != 1 {
		t.Fatal("expected one independent identity lookup")
	}
	for range 2 {
		result, err := client.TeachingDirectory(t.Context(), Empty{})
		if err != nil || result.Name != "示例指南" {
			t.Fatalf("service query failed: %v", err)
		}
	}
	if fixture.bootstraps.Load() != 2 {
		t.Fatal("queries did not reuse the service session")
	}
	session.PortalToken = ""
	if c, _, err := NewSessionClient(t.Context(), hc, session); !errors.Is(err, login.ErrToken) || c != nil {
		t.Fatal("an empty session cannot authorize a portal query")
	}
}

func TestSessionClientRejectsUnclearRole(t *testing.T) {
	fixture := &authSessionFixture{t: t}
	hc := &http.Client{Transport: authSessionTransport(func(req *http.Request) (*http.Response, error) {
		if strings.HasPrefix(req.URL.Path, "/cas/api/user/identity/find/") {
			return authSessionResponse(req, http.StatusOK, nil, `{"code":200,"data":{"identities":[
				{"identityId":"one","identityCategoryCode":"02","value":"A"},
				{"identityId":"two","identityCategoryCode":"03","value":"B"}
			]}}`)
		}
		if req.Method != http.MethodGet {
			t.Fatal("identity discovery changed the active user")
		}
		return fixture.RoundTrip(req)
	})}
	client, info, err := NewSessionClient(t.Context(), hc, login.Session{PortalToken: authSessionToken})
	if client != nil || !errors.Is(err, login.ErrIdentity) || info.Current != "" || len(info.Available) != 2 {
		t.Fatal("expected both options and no automatic identity switch")
	}
}

func TestAuthenticatedClientSessions(t *testing.T) {
	fixture := &authSessionFixture{t: t}
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	origin := &url.URL{Scheme: "https", Host: homeHost, Path: "/"}
	jar.SetCookies(origin, []*http.Cookie{{Name: "caller", Value: "fixture", Domain: "ustc.edu.cn", Path: "/"}})
	client, err := NewAuthenticatedClient(&http.Client{Jar: jar, Transport: fixture}, authSessionToken, "graduate")
	if err != nil {
		t.Fatal(err)
	}
	if got := fixture.bootstraps.Load(); got != 0 {
		t.Fatalf("bootstraps at construction = %d, want 0", got)
	}
	start := make(chan struct{})
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			<-start
			sections, err := client.HomeSections(t.Context(), Empty{})
			if err != nil || len(sections) != 1 || sections[0].ID != "section" {
				t.Errorf("home sections = %v, err = %v", sections, err)
			}
		})
	}
	close(start)
	group.Wait()
	if got := fixture.bootstraps.Load(); got != 1 {
		t.Fatalf("home bootstraps = %d, want 1", got)
	}
	guide, err := client.TeachingDirectory(t.Context(), Empty{})
	if err != nil || guide.Name != "示例指南" {
		t.Fatalf("guide = %v, err = %v", guide, err)
	}
	if got := fixture.bootstraps.Load(); got != 2 {
		t.Fatalf("total bootstraps = %d, want 2", got)
	}
	if cookies := jar.Cookies(origin); len(cookies) != 1 || cookies[0].Name != "caller" || cookies[0].Value != "fixture" {
		t.Fatal("the caller's jar was modified")
	}
}

func TestAuthenticatedClientRetriesAfterSessionFailure(t *testing.T) {
	fixture := &authSessionFixture{t: t}
	var entries, queries int
	transport := authSessionTransport(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case "/common/actionCasLogin":
			entries++
			if entries == 1 {
				return authSessionRedirect(req, "https://example.invalid/?ticket=ST-fixture")
			}
		case "/site/v2/app-index":
			queries++
			if queries == 1 {
				return authSessionResponse(req, http.StatusOK, nil, `{"e":10043}`)
			}
		}
		return fixture.RoundTrip(req)
	})
	client, err := NewAuthenticatedClient(&http.Client{Transport: transport}, authSessionToken, "graduate")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []error{ErrSession, ErrSession, nil, nil} {
		_, err := client.HomeSections(t.Context(), Empty{})
		if !errors.Is(err, want) {
			t.Fatalf("query error = %v, want %v", err, want)
		}
	}
	if entries != 3 || queries != 3 || fixture.bootstraps.Load() != 3 {
		t.Fatalf("entries = %d, queries = %d, bootstraps = %d, want 3 of each", entries, queries, fixture.bootstraps.Load())
	}
}

func TestAuthenticatedClientUsesHTTPTimeoutForCatalogSession(t *testing.T) {
	const timeout = 2 * time.Second
	client, err := NewAuthenticatedClient(&http.Client{
		Timeout: timeout,
		Transport: authSessionTransport(func(req *http.Request) (*http.Response, error) {
			if req.URL.Host != homeHost || req.URL.Path != "/common/direct-third-url" {
				t.Fatal("expected Catalog to establish its own campus portal session")
			}
			deadline, ok := req.Context().Deadline()
			if !ok || time.Until(deadline) > timeout {
				t.Fatal("Catalog authentication ignored the caller's HTTP timeout")
			}
			return nil, context.DeadlineExceeded
		}),
	}, authSessionToken, "graduate")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Semesters(t.Context(), Empty{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("unexpected Catalog query error: %v", err)
	}
}

func TestAuthenticatedClientKeepsBootstrapErrorCategories(t *testing.T) {
	for _, tc := range []struct {
		name   string
		path   string
		status int
		body   string
		want   error
		kind   error
	}{
		{"missing identity", "/cas/api/user/identity/find/graduate", http.StatusOK,
			`{"code":200,"data":{"identities":[]}}`, ErrSession, login.ErrIdentity},
		{"malformed profile", "/gate/getUser", http.StatusOK, "private-profile-body", ErrResponse, login.ErrResponse},
		{"upstream outage", "/gate/getUser", http.StatusServiceUnavailable, "private-upstream-body", ErrTransport, login.ErrUpstream},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := &authSessionFixture{t: t}
			transport := authSessionTransport(func(req *http.Request) (*http.Response, error) {
				if req.URL.Path == tc.path {
					return authSessionResponse(req, tc.status, nil, tc.body)
				}
				return fixture.RoundTrip(req)
			})
			client, err := NewAuthenticatedClient(&http.Client{Transport: transport}, authSessionToken, "graduate")
			if err != nil {
				t.Fatal(err)
			}
			if _, err = client.HomeSections(t.Context(), Empty{}); !errors.Is(err, tc.want) || !errors.Is(err, tc.kind) {
				t.Fatalf("query error = %v, want %v and %v", err, tc.want, tc.kind)
			}
			if strings.Contains(err.Error(), authSessionToken) || strings.Contains(err.Error(), "private-") {
				t.Fatal("query error includes request or response data")
			}
		})
	}
}

func TestTransientServiceStatusDoesNotInvalidateLogin(t *testing.T) {
	for _, tc := range []struct {
		status int
		want   error
	}{
		{http.StatusTooManyRequests, school.ErrRateLimited},
		{http.StatusServiceUnavailable, school.ErrUpstreamUnavailable},
		{http.StatusGatewayTimeout, context.DeadlineExceeded},
	} {
		hc := http.Client{Transport: authSessionTransport(func(req *http.Request) (*http.Response, error) {
			return authSessionResponse(req, tc.status, nil, "private-upstream-body")
		})}
		_, queryErr := NewClient(&hc, authSessionToken).HomeSections(t.Context(), Empty{})
		for _, err := range []error{
			queryErr,
			enterService(t.Context(), hc, homeHost),
			sessionError(t.Context(), &login.Failure{Stage: "private-stage", StatusCode: tc.status, Kind: login.ErrUpstream}),
		} {
			if !errors.Is(err, tc.want) || !errors.Is(err, ErrTransport) || errors.Is(err, ErrSession) ||
				strings.Contains(err.Error(), "private-") || strings.Contains(err.Error(), authSessionToken) {
				t.Fatalf("HTTP %d misclassified: %v", tc.status, err)
			}
		}
	}
}

func TestYoungSessionRejection(t *testing.T) {
	for _, tc := range []struct {
		body     string
		expected error
	}{
		{`{"message":"Token失效，请重新登录"}`, ErrSession},
		{`{"message":"服务器错误"}`, ErrResponse},
	} {
		c := NewClient(&http.Client{Transport: authSessionTransport(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host != youngHost || r.Header.Get("X-Access-Token") != "manual" || r.Header.Get("Token") != "" {
				t.Fatal("wrong token scope")
			}
			return authSessionResponse(r, http.StatusInternalServerError, nil, tc.body)
		})}, authSessionToken).WithYoungToken("manual")
		if _, err := c.YoungActive(t.Context(), Page{}); !errors.Is(err, tc.expected) {
			t.Errorf("unexpected error %v", err)
		}
	}
}

func TestAuthenticatedClientPublicRequest(t *testing.T) {
	hc := &http.Client{Transport: authSessionTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != facultyHost || r.Header.Get("Token") != "" || r.Header.Get("X-Access-Token") != "" || r.Header.Get("Cookie") != "" {
			t.Fatal("public request triggered authentication or included credentials")
		}
		return authSessionResponse(r, http.StatusOK, nil, `{"totalnum":0,"pageindex":0,"totalpage":0,"teacherData":[]}`)
	})}
	c, err := NewAuthenticatedClient(hc, authSessionToken, "graduate")
	if err != nil {
		t.Fatal(err)
	}
	page, err := c.WithYoungToken("manual").Faculty(t.Context(), FacultyQuery{})
	if err != nil || page.Page != 1 {
		t.Fatalf("unexpected first page %d, %v", page.Page, err)
	}
}
