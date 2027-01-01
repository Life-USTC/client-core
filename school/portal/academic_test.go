package portal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/Life-USTC/client-core/pagination"
	"github.com/Life-USTC/client-core/school"
)

type academicTestTransport func(*http.Request) (*http.Response, error)

func (f academicTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestCheckBlackboardOnlyReadsCalendarIndex(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		want   error
	}{
		{200, `{"calendars":[]}`, nil},
		{200, `{"calendars":[{"id":"course_123"}]}`, nil},
		{200, `{"error":"private-info"}`, school.ErrSchemaChanged},
		{200, `{}`, school.ErrSchemaChanged},
		{200, `null`, school.ErrSchemaChanged},
		{200, `{"calendars":null}`, school.ErrSchemaChanged},
		{403, "private-info", school.ErrPermissionDenied},
		{200, "<html>private-info</html>", school.ErrSchemaChanged},
	} {
		calls := 0
		auth := func(context.Context, school.Credentials, []school.LoginTarget) (*http.Client, error) {
			return &http.Client{Transport: academicTestTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.Method != "GET" || r.URL.Path != "/webapps/calendar/calendarData/calendars" {
					t.Fatal("unexpected request during Blackboard check")
				}
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body)), Request: r}, nil
			})}, nil
		}
		s := school.NewClientWithOptions(school.Credentials{}, school.ProgramUndergraduate, school.Options{Authenticator: auth})
		err := NewClient(nil, "").WithSchool(s).CheckBlackboard(t.Context())
		if calls != 1 || !errors.Is(err, tc.want) || (err != nil && strings.Contains(err.Error(), "private-info")) {
			t.Fatalf("status %d, calls %d, err %v", tc.status, calls, err)
		}
	}
}

func TestCatalogLoginPreservesSchoolFailure(t *testing.T) {
	failure := &school.Failure{Service: "Catalog", Operation: "sign-in", Kind: school.ErrIdentityRequired}
	err := sessionError(t.Context(), failure)
	if !errors.Is(err, ErrSession) || !errors.Is(err, school.ErrIdentityRequired) {
		t.Fatalf("unexpected session error: %v", err)
	}
}

func TestAcademicErrorPreservesCatalogPageLimit(t *testing.T) {
	failure := &school.Failure{Service: "Catalog", Operation: "read lesson pages", Kind: pagination.ErrPageLimit}
	err := academicError(t.Context(), failure)
	if !errors.Is(err, ErrResponse) || !errors.Is(err, pagination.ErrPageLimit) || !errors.Is(err, failure) {
		t.Fatalf("lost catalog failure: %v", err)
	}
}

func TestAcademicErrorsKeepSanitizedSchoolFailures(t *testing.T) {
	for _, tc := range []struct {
		name, landing, body string
		status              int
		school, portal      error
	}{
		{"account disabled", "https://jw.ustc.edu.cn/ucas-sso/error?student=private-student", "<p class=error>账号已禁用，请联系管理员</p>private-response", 200, school.ErrAccountDisabled, ErrSession},
		{"login redirected", "https://id.ustc.edu.cn/cas/login?service=private-student", "private-response", 200, school.ErrSessionExpired, ErrSession},
		{"rate limited", "https://jw.ustc.edu.cn/for-std/exam-arrange?student=private-student", "private-response", 429, school.ErrRateLimited, ErrTransport},
	} {
		t.Run(tc.name, func(t *testing.T) {
			landing, err := url.Parse(tc.landing)
			if err != nil {
				t.Fatal(err)
			}
			auth := func(context.Context, school.Credentials, []school.LoginTarget) (*http.Client, error) {
				return &http.Client{Transport: academicTestTransport(func(req *http.Request) (*http.Response, error) {
					if req.URL.Path != "/for-std/exam-arrange" {
						t.Fatal("unexpected academic operation")
					}
					final := req.Clone(req.Context())
					final.URL = landing
					return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body)), Request: final}, nil
				})}, nil
			}
			academic := school.NewClientWithOptions(school.Credentials{}, school.ProgramUndergraduate, school.Options{Authenticator: auth})
			_, err = NewClient(nil, "").WithSchool(academic).Exams(t.Context(), ExamQuery{})
			failure, ok := errors.AsType[*school.Failure](err)
			if !ok || !errors.Is(err, tc.school) || !errors.Is(err, tc.portal) ||
				!errors.Is(err, ErrResponse) || failure.Service != "JW" || failure.StatusCode != tc.status {
				t.Fatalf("unexpected academic failure: %v", err)
			}
			if strings.Contains(err.Error(), "private-") || strings.Contains(fmt.Sprintf("%#v", failure), "private-") {
				t.Fatal("academic failure contains service request or response details")
			}
		})
	}
}
