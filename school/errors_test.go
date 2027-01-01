package school

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/Life-USTC/client-core/ustc"
)

func assertSchoolFailure(t *testing.T, err, kind error, service string, status int, private ...string) {
	t.Helper()
	failure, ok := errors.AsType[*Failure](err)
	if !ok || !errors.Is(err, kind) || failure.Service != service || failure.StatusCode != status {
		t.Fatalf("failure = %v (%#v), want %s / %v / %d", err, failure, service, kind, status)
	}
	for _, value := range private {
		if strings.Contains(err.Error(), value) || strings.Contains(fmt.Sprintf("%#v", failure), value) ||
			strings.Contains(fmt.Sprint(errors.Unwrap(failure)), value) {
			t.Fatalf("failure leaked provider information: %v", err)
		}
	}
}

func TestJWCourseTableFailureCategories(t *testing.T) {
	const privateQuery = "ticket=private-ticket&student=private-student"
	const privateBody = "private-response"
	for _, tc := range []struct {
		name, landing, body string
		status              int
		want                error
	}{
		{"disabled account query", "https://jw.ustc.edu.cn/ucas-sso/error?reason=" + url.QueryEscape("账号已被禁用") + "&" + privateQuery, privateBody, 200, ErrAccountDisabled},
		{"disabled account page", "https://jw.ustc.edu.cn/ucas-sso/error?" + privateQuery, "<main>Login <p role=alert>Account is disabled.</p>" + privateBody + "</main>", 200, ErrAccountDisabled},
		{"unknown SSO refusal", "https://jw.ustc.edu.cn/ucas-sso/error?" + privateQuery, privateBody, 200, ErrPermissionDenied},
		{"ambiguous wording", "https://jw.ustc.edu.cn/ucas-sso/error?" + privateQuery, "<p class=error>If your account has been disabled, contact support.</p>", 200, ErrPermissionDenied},
		{"login reached", "https://id.ustc.edu.cn/cas/login?" + privateQuery, privateBody, 200, ErrSessionExpired},
		{"valid endpoint cannot supply ID in query", ustc.CourseTablePageURL + "?next=/course-table/123&" + privateQuery, privateBody, 200, ErrSchemaChanged},
		{"foreign endpoint", "https://jw.ustc.edu.cn.invalid/ucas-sso/error?" + privateQuery, "Account is disabled", 200, ErrSchemaChanged},
		{"status unauthorized", ustc.CourseTablePageURL + "?" + privateQuery, privateBody, 401, ErrSessionExpired},
		{"status forbidden", ustc.CourseTablePageURL + "?" + privateQuery, privateBody, 403, ErrPermissionDenied},
		{"status rate limited", ustc.CourseTablePageURL + "?" + privateQuery, privateBody, 429, ErrRateLimited},
		{"status unavailable", ustc.CourseTablePageURL + "?" + privateQuery, privateBody, 503, ErrUpstreamUnavailable},
		{"status timeout", ustc.CourseTablePageURL + "?" + privateQuery, privateBody, 504, context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target, err := url.Parse(tc.landing)
			if err != nil {
				t.Fatal(err)
			}
			client := &http.Client{Transport: courseTableTransport(func(req *http.Request) (*http.Response, error) {
				final := req.Clone(req.Context())
				final.URL = target
				return importParserResponse(final, tc.status, tc.body), nil
			})}
			for _, fetch := range []func(context.Context) (string, error){
				func(ctx context.Context) (string, error) { return fetchStudentID(ctx, client) },
				NewNativeClient(client).FetchStudentID,
			} {
				id, err := fetch(t.Context())
				if id != "" {
					t.Fatal("failed request returned an ID")
				}
				status := tc.status
				if tc.want == ErrSchemaChanged {
					status = 0
				}
				assertSchoolFailure(t, err, tc.want, serviceJW, status, privateBody, "private-ticket", "private-student")
			}
		})
	}
}

func TestJWExpiredServiceRedirect(t *testing.T) {
	client := &http.Client{Transport: courseTableTransport(func(req *http.Request) (*http.Response, error) {
		res := importParserResponse(req, http.StatusFound, "private-response")
		res.Header.Set("Location", "https://id.ustc.edu.cn/cas/login?ticket=private-ticket")
		return res, nil
	}), CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	_, err := fetchStudentID(t.Context(), client)
	assertSchoolFailure(t, err, ErrSessionExpired, serviceJW, http.StatusFound, "private-ticket", "private-response")
}

func TestJWTransportFailureKeepsTimeoutAndHidesURL(t *testing.T) {
	client := &http.Client{Transport: courseTableTransport(func(req *http.Request) (*http.Response, error) {
		return nil, fmt.Errorf("%w: URL %s", context.DeadlineExceeded, req.URL)
	})}
	_, _, err := fetchCurrentCourseTable(t.Context(), client, 1, "private-student")
	assertSchoolFailure(t, err, context.DeadlineExceeded, serviceJW, 0, "private-student", "get-data", "dataId")
	if _, ok := errors.AsType[*url.Error](err); ok {
		t.Fatal("transport failure exposed the request URL")
	}
}

func TestPortalIdentityJWRefusalIsClassified(t *testing.T) {
	const endpoint = "https://jw.ustc.edu.cn/ucas-sso/login"
	client := &http.Client{Transport: courseTableTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() == endpoint {
			res := importParserResponse(req, http.StatusFound, "")
			res.Header.Set("Location", "/ucas-sso/error?request=private-request")
			return res, nil
		}
		if req.URL.Path != "/ucas-sso/error" {
			t.Fatal("unexpected request")
		}
		return importParserResponse(req, http.StatusOK, "<p role=alert>账户已被禁用</p>"), nil
	})}
	err := authenticateTokenTarget(t.Context(), client, LoginTarget{LoginURL: endpoint, ExpectedHost: "jw.ustc.edu.cn"})
	assertSchoolFailure(t, err, ErrAccountDisabled, serviceJW, http.StatusOK, "private-request")
}

func TestJWRefusalStopsPasswordSignInRetries(t *testing.T) {
	const rejected = "https://jw.ustc.edu.cn/ucas-sso/error?username=private-user"
	transport := casFixtureTransport(t, []casRequestFixture{
		{url: casTestJWLogin, status: http.StatusSeeOther, location: rejected},
		{url: rejected, body: "<p class=error>账号禁用</p>"},
	})
	c := NewClientWithOptions(Credentials{}, ProgramUndergraduate, Options{Transport: transport})
	client, err := c.newJWClient(t.Context())
	if client != nil {
		t.Fatal("authentication refusal returned a client")
	}
	assertSchoolFailure(t, err, ErrAccountDisabled, serviceJW, http.StatusOK, "private-user")
}

func TestJWEmptyCourseTableDiffersFromInvalidSchema(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       error
	}{
		{"empty", `{"studentTableVm":{"lessonIds":[]}}`, ErrNoLessonData},
		{"error envelope", `{"error":"private-student"}`, ErrSchemaChanged},
		{"missing lesson IDs", `{"studentTableVm":{}}`, ErrSchemaChanged},
		{"null lesson IDs", `{"lessonIds":null}`, ErrSchemaChanged},
		{"null record", `null`, ErrSchemaChanged},
		{"invalid", `{"lessonIds":["private-student"]}`, ErrSchemaChanged},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &http.Client{Transport: courseTableTransport(func(req *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: http.StatusOK, Request: req, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})}
			_, _, err := fetchCurrentCourseTable(t.Context(), client, 123, "private-student")
			assertSchoolFailure(t, err, tc.want, serviceJW, 0, "private-student", "123")
			if IsNoLessonData(err) != (tc.want == ErrNoLessonData) {
				t.Fatalf("IsNoLessonData = %t for %v", IsNoLessonData(err), err)
			}
		})
	}
}
