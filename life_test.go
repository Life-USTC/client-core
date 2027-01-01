package life_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	life "github.com/Life-USTC/client-core"
	"github.com/Life-USTC/client-core/pagination"
	"github.com/Life-USTC/client-core/server"
)

type localTransport func(*http.Request) (*http.Response, error)

func (f localTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func sendJSON(w http.ResponseWriter, body string) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, body)
}

func TestServerServices(t *testing.T) {
	t.Parallel()
	var refreshes atomic.Int32
	var calendarReads atomic.Int32
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodGet || !strings.HasPrefix(r.URL.Path, "/life/") {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		auth := r.Header.Get("Authorization")
		path := strings.TrimPrefix(r.URL.Path, "/life")
		if strings.HasPrefix(path, "/api/catalog/") {
			if auth != "" {
				t.Error("public catalog received the private bearer token")
			}
		} else if auth != "Bearer test-current" {
			t.Error("private operation lacked the refreshed bearer token")
			w.WriteHeader(401)
			return
		}

		switch path {
		case "/api/account/profile":
			sendJSON(w, `{"id":"demo"}`)
		case "/api/workspace/overview":
			sendJSON(w, `{"counts":{"pendingHomeworks":4}}`)
		case "/api/workspace/schedules":
			if r.URL.Query().Get("dateFrom") != "2027-01-04" {
				t.Error("schedule omitted its date filter")
			}
			sendJSON(w, `{"schedules":[{"id":2}]}`)
		case "/api/workspace/calendar/events":
			if calendarReads.Add(1) == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			sendJSON(w, `{"data":[{"id":"event-1"}]}`)
		case "/api/workspace/exams":
			sendJSON(w, `{"data":[{"id":81}]}`)
		case "/api/catalog/semesters/current":
			sendJSON(w, `{"id":16}`)
		case "/api/catalog/courses/309":
			sendJSON(w, `{"id":23,"jwId":309}`)
		default:
			t.Errorf("unexpected path %s", path)
			w.WriteHeader(404)
		}
	})
	host := httptest.NewServer(h)
	defer host.Close()

	c, err := life.NewClient(life.Options{
		BaseURL: host.URL + "/life", HTTPClient: host.Client(),
		Token: &server.BearerToken{Value: "test-expired", ExpiresAt: time.Now().Add(-time.Hour)},
		Refresh: func(context.Context) (*server.BearerToken, error) {
			refreshes.Add(1)
			return &server.BearerToken{Value: "test-current"}, nil
		},
		ReadPolicy: &server.ReadPolicy{
			MaxConcurrent: 1, MaxRetries: 1,
			MinRetryDelay: time.Millisecond, MaxRetryDelay: 2 * time.Millisecond,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if term, err := c.Catalog.CurrentSemester(t.Context()); err != nil || term.Id != 16 {
		t.Fatalf("semester result: %v, %v", term, err)
	}
	if detail, err := c.Catalog.Courses.Get(t.Context(), 309, life.CourseOptions{}); err != nil || detail.JwId != 309 {
		t.Fatalf("course result: %v, %v", detail, err)
	}
	if refreshes.Load() != 0 {
		t.Fatal("public requests triggered token refresh")
	}
	if profile, err := c.Account.Profile(t.Context()); err != nil || profile.Id != "demo" {
		t.Fatalf("profile result: %v, %v", profile, err)
	}
	if ws, err := c.Workspace.Overview(t.Context(), life.OverviewOptions{}); err != nil || ws.Counts.PendingHomeworks != 4 {
		t.Fatalf("overview result: %v, %v", ws, err)
	}
	start := "2027-01-04"
	if schedule, err := c.Workspace.Schedule(t.Context(), life.ScheduleOptions{DateFrom: &start}); err != nil ||
		len(schedule.Schedules) != 1 || schedule.Schedules[0].Id != 2 {
		t.Fatalf("schedule result: %v, %v", schedule, err)
	}
	if calendar, err := c.Workspace.Calendar(t.Context(), life.CalendarOptions{}); err != nil ||
		len(calendar.Data) != 1 || calendar.Data[0].Id != "event-1" {
		t.Fatalf("calendar result: %v, %v", calendar, err)
	}
	if exams, err := c.Workspace.Exams(t.Context(), life.ExamOptions{}); err != nil || len(exams.Data) != 1 || exams.Data[0].Id != 81 {
		t.Fatalf("exam result: %v, %v", exams, err)
	}
	if refreshes.Load() != 1 || calendarReads.Load() != 2 {
		t.Fatalf("got %d refreshes and %d calendar reads", refreshes.Load(), calendarReads.Load())
	}
	resp, err := c.REST().AccountProfileGet(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("REST escape hatch returned HTTP %d", resp.StatusCode)
	}
}

func TestPagedCatalog(t *testing.T) {
	t.Parallel()
	var requests atomic.Int32
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		q := r.URL.Query()
		if r.URL.Path != "/api/catalog/courses" || q.Get("search") != "Research & design" || q.Get("pageSize") != "1" {
			t.Error("course filters were not preserved")
		}
		switch q.Get("page") {
		case "1":
			sendJSON(w, `{"data":[{"nameCn":"研究","jwId":8}],"pagination":{"page":1,"pageSize":1,"total":2,"totalPages":2}}`)
		case "2":
			sendJSON(w, `{"data":[{"nameCn":"设计","jwId":9}],"pagination":{"page":2,"pageSize":1,"total":2,"totalPages":2}}`)
		default:
			t.Error("unexpected course page")
			w.WriteHeader(400)
		}
	}))
	defer host.Close()
	c, err := life.NewClient(life.Options{BaseURL: host.URL})
	if err != nil {
		t.Fatal(err)
	}

	search, size := "Research & design", int64(1)
	opts := life.CourseListOptions{Search: &search, PageSize: &size}
	for page, err := range c.Catalog.Courses.Pages(t.Context(), opts, 2) {
		if err != nil || page.Data[0].JwId != 8 {
			t.Fatalf("first page: %v, %v", page, err)
		}
		break
	}
	if requests.Load() != 1 {
		t.Fatal("iterator prefetched after early stop")
	}
	var courses []int
	for page, err := range c.Catalog.Courses.Pages(t.Context(), opts, 2) {
		if err != nil {
			t.Fatal(err)
		}
		courses = append(courses, page.Data[0].JwId)
	}
	if !reflect.DeepEqual(courses, []int{8, 9}) || requests.Load() != 3 {
		t.Fatalf("page order: %v, requests %d", courses, requests.Load())
	}

	var gotError bool
	for _, err := range c.Catalog.Courses.Pages(t.Context(), opts, 1) {
		if err != nil {
			if !errors.Is(err, pagination.ErrPageLimit) {
				t.Fatal(err)
			}
			gotError = true
		}
	}
	if !gotError || requests.Load() != 4 {
		t.Fatalf("page limit not respected, requests %d", requests.Load())
	}
}

func TestCourseListRejectsMissingAndRepeatedJWIDs(t *testing.T) {
	t.Parallel()
	for _, data := range []string{`[{},{"jwId":8}]`, `[{"jwId":8},{"jwId":8}]`} {
		host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			sendJSON(w, fmt.Sprintf(`{"data":%s,"pagination":{"page":1,"pageSize":2,"total":2,"totalPages":1}}`, data))
		}))
		t.Cleanup(host.Close)
		c, err := life.NewClient(life.Options{BaseURL: host.URL})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.Catalog.Courses.List(t.Context(), life.CourseListOptions{}); !errors.Is(err, life.ErrInvalidResponse) {
			t.Fatalf("list accepted invalid course IDs: %v", err)
		}
	}
}

func TestCoursePagesRejectRepeatedJWIDsAcrossPages(t *testing.T) {
	t.Parallel()
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page := r.URL.Query().Get("page")
		if page != "1" && page != "2" {
			t.Error("unexpected course page", page)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		sendJSON(w, fmt.Sprintf(`{"data":[{"jwId":8}],"pagination":{"page":%s,"pageSize":1,"total":2,"totalPages":2}}`, page))
	}))
	t.Cleanup(host.Close)
	c, err := life.NewClient(life.Options{BaseURL: host.URL})
	if err != nil {
		t.Fatal(err)
	}
	pages := c.Catalog.Courses.Pages(t.Context(), life.CourseListOptions{}, 0)
	for range 2 {
		var accepted int
		var gotError bool
		for _, err := range pages {
			if err != nil {
				if !errors.Is(err, life.ErrInvalidResponse) {
					t.Fatalf("unexpected pagination error: %v", err)
				}
				gotError = true
			} else {
				accepted++
			}
		}
		if accepted != 1 || !gotError {
			t.Fatalf("accepted %d pages, rejected repeated ID = %v", accepted, gotError)
		}
	}
}

func TestTodoShapes(t *testing.T) {
	t.Parallel()
	const task = `{"id":"study 1/2?%","title":"Read","completed":true,"priority":"high"}`
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.EscapedPath() == "/api/workspace/todos/study%201%2F2%3F%25" {
			sendJSON(w, task)
			return
		}
		if r.URL.Path != "/api/workspace/todos" {
			t.Error("unexpected todo route")
			w.WriteHeader(404)
			return
		}
		switch r.URL.Query().Get("page") {
		case "":
			sendJSON(w, `{"todos":[`+task+`],"counts":{"completed":1}}`)
		case "1", "2":
			p := r.URL.Query().Get("page")
			sendJSON(w, fmt.Sprintf(`{"data":[%s],"meta":{"counts":{"completed":1}},"pagination":{"page":%s,"pageSize":1,"total":2,"totalPages":2}}`, task, p))
		default:
			t.Error("unexpected todo page")
			w.WriteHeader(400)
		}
	}))
	defer host.Close()
	c, err := life.NewClient(life.Options{BaseURL: host.URL})
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := c.Workspace.Todos.List(t.Context(), life.TodoListOptions{})
	if err != nil || legacy.Pagination != nil || legacy.Counts.Completed != 1 || len(legacy.Items) != 1 ||
		legacy.Items[0].Title != "Read" || !legacy.Items[0].Completed {
		t.Fatalf("legacy todo response: %+v, %v", legacy, err)
	}
	item, err := c.Workspace.Todos.Get(t.Context(), legacy.Items[0].Id)
	if err != nil || item.Id != legacy.Items[0].Id {
		t.Fatalf("todo result: %+v, %v", item, err)
	}
	size := int64(1)
	var accepted, rejected int
	for page, err := range c.Workspace.Todos.Pages(t.Context(), life.TodoListOptions{PageSize: &size}, 2) {
		if err != nil {
			if !errors.Is(err, life.ErrInvalidResponse) {
				t.Fatal(err)
			}
			rejected++
			continue
		}
		if page.Pagination == nil || page.Pagination.Page != 1 || page.Counts.Completed != 1 {
			t.Fatalf("todo page: %+v", page)
		}
		accepted++
	}
	if accepted != 1 || rejected != 1 {
		t.Fatalf("accepted %d pages and rejected %d", accepted, rejected)
	}
}

func TestSDKResponseErrors(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name string
		code int
		body string
	}{
		{"unauthorized", 401, "private provider rejection"},
		{"invalid JSON", 200, `{"secret":`},
		{"missing detail", 200, `{}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(test.code)
				_, _ = io.WriteString(w, test.body)
			}))
			defer host.Close()
			c, err := life.NewClient(life.Options{BaseURL: host.URL})
			if err != nil {
				t.Fatal(err)
			}
			_, err = c.Account.Profile(t.Context())
			if test.code == 401 {
				e, ok := errors.AsType[*life.ResponseError](err)
				if !ok || e.StatusCode != 401 || strings.Contains(err.Error(), test.body) {
					t.Fatalf("expected safe HTTP 401, got %v", err)
				}
			} else if !errors.Is(err, life.ErrInvalidResponse) {
				t.Fatalf("expected invalid response, got %v", err)
			}
		})
	}

	redirected := &http.Client{Transport: localTransport(func(r *http.Request) (*http.Response, error) {
		return nil, context.Canceled
	})}
	c, err := life.NewClient(life.Options{BaseURL: "https://example.test", HTTPClient: redirected})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Workspace.Todos.Get(t.Context(), "private-id")
	if !errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "private-id") {
		t.Fatalf("expected only cancellation, got %v", err)
	}
}

func TestNewClientRejectsInvalidOptions(t *testing.T) {
	t.Parallel()
	for _, base := range []string{
		"/relative",
		"ftp://example.test",
		"https://user:password@example.test",
		"https://example.test:70000",
		"https://example.test:",
		"https://example.test?",
		"https://example.test?private=data",
		"https://example.test#",
	} {
		_, err := life.NewClient(life.Options{BaseURL: base})
		if err == nil || strings.Contains(err.Error(), base) {
			t.Errorf("base URL validation returned %v", err)
		}
	}
	refresh := func(context.Context) (*server.BearerToken, error) {
		return nil, errors.New("must never refresh during construction")
	}
	for _, opts := range []life.Options{
		{BaseURL: "https://example.test", Refresh: refresh},
		{BaseURL: "https://example.test", Token: &server.BearerToken{Value: " "}},
	} {
		if _, err := life.NewClient(opts); err == nil {
			t.Error("accepted unusable credential options")
		}
	}
}
