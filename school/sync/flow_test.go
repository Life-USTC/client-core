package schoolsync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/Life-USTC/client-core/school"
	"github.com/Life-USTC/client-core/server"
)

type fixtureSchool struct{}

func (fixtureSchool) FetchSemesters(context.Context) ([]school.Semester, error) {
	return []school.Semester{{ID: 20252, SemesterCn: "2026年春季学期"}}, nil
}

func (fixtureSchool) FetchCurriculum(_ context.Context, id int) (school.Semester, []school.CurriculumItem, error) {
	if id != 20252 {
		return school.Semester{}, nil, fmt.Errorf("unexpected semester %d", id)
	}
	return school.Semester{ID: id, SemesterCn: "2026年春季学期"},
		[]school.CurriculumItem{{SemesterID: id, LessonCode: "M.01", CourseName: "Algebra"}}, nil
}

func (fixtureSchool) FetchHomework(context.Context) ([]school.HomeworkItem, error) {
	return []school.HomeworkItem{{
		Title: "Matrices", CourseName: "Algebra", LessonCode: "M.01", SemesterCode: "2026SP",
		EndAt: "2026-06-02 23:59:00", Status: "submitted",
	}}, nil
}

func TestCurriculumSyncThroughServer(t *testing.T) {
	t.Parallel()
	for _, dryRun := range []bool{false, true} {
		t.Run(fmt.Sprintf("dryRun=%v", dryRun), func(t *testing.T) {
			requests := make(chan string, 10)
			mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests <- r.Method + " " + r.URL.Path
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/api/catalog/semesters":
					if r.URL.Query().Get("page") != "1" {
						t.Error("missing first semester page")
					}
					_, _ = fmt.Fprint(w, `{"data":[{"id":7,"jwId":20252,"code":"20252","nameCn":"2026年春季学期"}],"pagination":{"total":1,"totalPages":1}}`)
				case "/api/catalog/sections/match-codes":
					verifyJSONRequest(t, r, map[string]any{"codes": []any{"M.01"}, "semesterId": "7"})
					_, _ = fmt.Fprint(w, `{"matchedCodes":["M.01"],"unmatchedCodes":[],"sections":[{"id":12,"code":"M.01"}]}`)
				case "/api/workspace/subscriptions/batch":
					verifyJSONRequest(t, r, map[string]any{"action": "add", "sectionIds": []any{float64(12)}, "semesterId": "7"})
					_, _ = fmt.Fprint(w, `{}`)
				default:
					http.NotFound(w, r)
				}
			}))
			defer mock.Close()
			sync := New(server.NewRESTClient(mock.URL, mock.Client()), nil)
			result, err := sync.Curriculum(context.Background(), []Source{{Program: school.ProgramUndergraduate, Client: fixtureSchool{}}}, dryRun)
			if err != nil || !slices.Equal(result.SectionIDs, []int{12}) || result.DryRun != dryRun {
				t.Fatalf("curriculum = %#v, %v", result, err)
			}
			want := []string{"GET /api/catalog/semesters", "POST /api/catalog/sections/match-codes"}
			if !dryRun {
				want = append(want, "POST /api/workspace/subscriptions/batch")
			}
			verifyRequests(t, requests, want)
		})
	}
}

func TestCurriculumSyncUsesBatchReaderAndStopsOnErrors(t *testing.T) {
	t.Parallel()
	for _, terminal := range []error{nil, school.ErrSessionExpired} {
		t.Run(fmt.Sprint(terminal), func(t *testing.T) {
			const sectionEndpoint = "/api/catalog/sections/match-codes"
			requests := make(chan string, 10)
			mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests <- r.URL.Path
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/api/catalog/semesters":
					_, _ = fmt.Fprint(w, `{"data":[{"id":7,"jwId":20252,"code":"20252","nameCn":"2026年春季学期"}],"pagination":{"total":1,"totalPages":1}}`)
				case sectionEndpoint:
					_, _ = fmt.Fprint(w, `{"matchedCodes":["M.01"],"unmatchedCodes":[],"sections":[{"id":12,"code":"M.01"}]}`)
				default:
					t.Errorf("unexpected server request %s", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer mock.Close()
			sync := New(server.NewRESTClient(mock.URL, mock.Client()), nil)
			reader := &batchSchool{t: t, terminal: terminal}
			result, err := sync.Curriculum(t.Context(), []Source{{Program: school.ProgramUndergraduate, Client: reader}}, true)
			if reader.batches != 1 {
				t.Fatalf("batch calls = %d", reader.batches)
			}
			if terminal != nil {
				if !errors.Is(err, terminal) {
					t.Fatalf("expected terminal error, got %v", err)
				}
				verifyRequests(t, requests, nil)
				return
			}
			if err != nil || !slices.Equal(result.SectionIDs, []int{12}) || len(result.Skipped) != 1 {
				t.Fatalf("curriculum = %#v, %v", result, err)
			}
			verifyRequests(t, requests, []string{"/api/catalog/semesters", sectionEndpoint})
		})
	}
}

type batchSchool struct {
	fixtureSchool
	t        *testing.T
	batches  int
	terminal error
}

func (s *batchSchool) FetchSemesters(context.Context) ([]school.Semester, error) {
	s.t.Fatal("batch reader invoked the legacy semester API")
	return nil, nil
}

func (s *batchSchool) FetchCurriculum(context.Context, int) (school.Semester, []school.CurriculumItem, error) {
	s.t.Fatal("batch reader invoked the legacy curriculum API")
	return school.Semester{}, nil, nil
}

func (s *batchSchool) Curricula(ctx context.Context) iter.Seq2[school.Curriculum, error] {
	s.batches++
	return func(yield func(school.Curriculum, error) bool) {
		sem, items, err := s.fixtureSchool.FetchCurriculum(ctx, 20252)
		if !yield(school.Curriculum{Semester: sem, Items: items}, err) {
			return
		}
		if !yield(school.Curriculum{Semester: school.Semester{ID: 20251}}, school.ErrNoLessonData) {
			return
		}
		if s.terminal != nil {
			yield(school.Curriculum{Semester: school.Semester{ID: 20242}}, s.terminal)
		}
	}
}

func TestHomeworkSyncThroughServer(t *testing.T) {
	t.Parallel()
	requests := make(chan string, 10)
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- r.Method + " " + r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/catalog/semesters":
			_, _ = fmt.Fprint(w, `{"data":[{"id":7,"jwId":20252,"code":"20252","nameCn":"2026年春季学期"}],"pagination":{"total":1,"totalPages":1}}`)
		case r.URL.Path == "/api/catalog/sections/match-codes":
			verifyJSONRequest(t, r, map[string]any{"codes": []any{"M.01"}, "semesterId": "7"})
			_, _ = fmt.Fprint(w, `{"matchedCodes":["M.01"],"unmatchedCodes":[],"sections":[{"id":12,"code":"M.01"}]}`)
		case r.URL.Path == "/api/community/section-homeworks" && r.Method == http.MethodGet:
			if r.URL.Query().Get("sectionId") != "12" || r.URL.Query().Get("includeDeleted") != "false" {
				t.Errorf("section homework lookup query = %v", r.URL.Query())
			}
			_, _ = fmt.Fprint(w, `{"data":[],"pagination":{"total":0,"totalPages":0}}`)
		case r.URL.Path == "/api/community/section-homeworks" && r.Method == http.MethodPost:
			verifyJSONRequest(t, r, map[string]any{
				"sectionId": "12", "title": "Matrices", "submissionDueAt": "2026-06-02T23:59:00+08:00",
			})
			_, _ = fmt.Fprint(w, `{"homework":{"id":"hw-12","title":"Matrices"}}`)
		case r.URL.Path == "/api/workspace/homeworks/hw-12/completion":
			verifyJSONRequest(t, r, map[string]any{"completed": true})
			_, _ = fmt.Fprint(w, `{}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer mock.Close()
	sync := New(server.NewRESTClient(mock.URL, mock.Client()), nil)
	result, err := sync.Homework(context.Background(), []Source{{Program: school.ProgramUndergraduate, Client: fixtureSchool{}}}, 0, false)
	if err != nil || len(result.Created) != 1 || len(result.CompletionUpdated) != 1 ||
		result.Created[0].Action != "created" || result.CompletionUpdated[0].CompletionAction != "updated" {
		t.Fatalf("homework sync = %#v, %v", result, err)
	}
	verifyRequests(t, requests, []string{
		"GET /api/catalog/semesters", "POST /api/catalog/sections/match-codes",
		"GET /api/community/section-homeworks", "POST /api/community/section-homeworks",
		"PUT /api/workspace/homeworks/hw-12/completion",
	})
}

func verifyJSONRequest(t *testing.T, request *http.Request, want map[string]any) {
	t.Helper()
	var payload map[string]any
	if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
		t.Errorf("decode request for %s: %v", request.URL.Path, err)
		return
	}
	for key, value := range want {
		gotJSON, _ := json.Marshal(payload[key])
		wantJSON, _ := json.Marshal(value)
		if string(gotJSON) != string(wantJSON) {
			t.Errorf("%s request field %s = %s, want %s", request.URL.Path, key, gotJSON, wantJSON)
		}
	}
}

func verifyRequests(t *testing.T, requests chan string, want []string) {
	t.Helper()
	close(requests)
	got := make([]string, 0, len(requests))
	for request := range requests {
		got = append(got, request)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("requests = %v, want %v", got, want)
	}
}
