package school

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"
)

// loopbackTransport routes all supported mock hosts to one listener while
// retaining the original URL for http.Client's redirect and cookie rules.
func loopbackTransport(t *testing.T, handler http.Handler) http.RoundTripper {
	t.Helper()
	listener := httptest.NewServer(handler)
	t.Cleanup(listener.Close)
	target, err := url.Parse(listener.URL)
	if err != nil {
		t.Fatal(err)
	}
	return courseTableTransport(func(original *http.Request) (*http.Response, error) {
		req := original.Clone(original.Context())
		req.Host = original.URL.Host
		req.URL.Scheme = target.Scheme
		req.URL.Host = target.Host
		res, err := listener.Client().Transport.RoundTrip(req)
		if res != nil {
			res.Request = original
		}
		return res, err
	})
}

func TestJWExamsThroughCASSession(t *testing.T) {
	t.Parallel()
	transport := loopbackTransport(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Host == "id.ustc.edu.cn" && r.Method == http.MethodGet && r.URL.Path == "/cas/login":
			http.SetCookie(w, &http.Cookie{Name: "CAS_SESSION", Value: "fixture", Path: "/cas", Secure: true})
			_, _ = fmt.Fprint(w, casTestLoginHTML)
		case r.Host == "id.ustc.edu.cn" && r.Method == http.MethodPost && r.URL.Path == "/cas/login":
			cookie, err := r.Cookie("CAS_SESSION")
			if err != nil || cookie.Value != "fixture" || r.FormValue("username") != "fixture-user" ||
				r.FormValue("password") == "fixture-password" || r.FormValue("password") == "" {
				t.Error("login request did not carry a CAS session and encrypted credentials")
				http.Error(w, "invalid test login", http.StatusBadRequest)
				return
			}
			http.Redirect(w, r, "https://jw.ustc.edu.cn/session", http.StatusFound)
		case r.Host == "jw.ustc.edu.cn" && r.URL.Path == "/session":
			if _, err := r.Cookie("CAS_SESSION"); err != http.ErrNoCookie {
				t.Error("CAS cookie reached the JW host")
			}
			http.SetCookie(w, &http.Cookie{Name: "JW_SESSION", Value: "ready", Path: "/", Secure: true})
			http.Redirect(w, r, "/home", http.StatusFound)
		case r.Host == "jw.ustc.edu.cn":
			cookie, err := r.Cookie("JW_SESSION")
			if err != nil || cookie.Value != "ready" {
				t.Error("JW request did not carry the service session")
				http.Error(w, "missing test session", http.StatusUnauthorized)
				return
			}
			switch r.URL.Path {
			case "/home", "/for-std/course-table":
				w.WriteHeader(http.StatusNoContent)
			case "/for-std/exam-arrange":
				_, _ = fmt.Fprint(w, `<table><tbody><tr><td>Algebra</td><td>M.01</td><td>Final</td><td>Tomorrow</td></tr></tbody></table>`)
			default:
				http.NotFound(w, r)
			}
		default:
			http.NotFound(w, r)
		}
	}))

	school := NewClientWithOptions(Credentials{Username: "fixture-user", Password: "fixture-password"}, ProgramUndergraduate, Options{Transport: transport})
	got, err := school.FetchExams(context.Background())
	want := []ExamItem{{CourseName: "Algebra", LessonCode: "M.01", ExamType: "Final", DateTime: "Tomorrow"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("exams = %#v, %v; want %#v", got, err, want)
	}
}

func TestNativeGraduateCourseLookup(t *testing.T) {
	t.Parallel()
	transport := loopbackTransport(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/a_ustc/api/cas/index":
			if r.Host != "app.ustc.edu.cn" && r.Host != "id.ustc.edu.cn" {
				t.Error("graduate session request used an unexpected host")
			}
			w.WriteHeader(http.StatusNoContent)
		case "/cas/login":
			service := r.URL.Query().Get("service")
			if r.Host != "id.ustc.edu.cn" || service != "https://app.ustc.edu.cn/a_ustc/api/cas/index?redirect=https://app.ustc.edu.cn/site/timeTableQuery/index" {
				t.Errorf("graduate CAS target = %s %s", r.Host, service)
			}
			w.WriteHeader(http.StatusNoContent)
		case "/xkjg/wap/default/get-index":
			_, _ = fmt.Fprint(w, `{"d":{"lists":[{"course_name":"Algebra (M.01)"}]}}`)
		case "/catalog/curriculum/20252/courses.json":
			_, _ = fmt.Fprint(w, `[{"id":7,"lesson_code":"M.01"},{"id":3,"lessonCode":"M.02"}]`)
		default:
			t.Errorf("unexpected graduate application request: %s %s", r.Host, r.URL)
			http.NotFound(w, r)
		}
	}))
	client := NewNativeClient(&http.Client{Transport: transport})
	ctx := context.Background()
	if err := client.EstablishGraduateAppSession(ctx); err != nil {
		t.Fatal(err)
	}
	ids, err := client.FetchGraduateCourseIDs(ctx, "https://fixture.invalid/catalog", "20252")
	if err != nil || !reflect.DeepEqual(ids, []int{7}) {
		t.Fatalf("graduate course IDs = %v, %v; want [7]", ids, err)
	}
}
