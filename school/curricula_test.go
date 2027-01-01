package school

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Life-USTC/client-core/ustc"
)

type curriculumRequests struct {
	mu              sync.Mutex
	catalogSessions int
	jwSessions      int
	catalogTerms    int
	jwTerms         int
	studentPages    int
	tableReads      []string
	catalogReads    []string
}

func curriculumFixture(t *testing.T, counts *curriculumRequests, catalogStatus int, expireJWThrough int) *Client {
	t.Helper()
	const semesters = `[{"id":1,"code":"first"},{"id":2,"code":"second"},{"id":1,"code":"duplicate"},{"id":3,"code":"empty"}]`
	const details = `[{"id":42,"code":"COURSE.1","course":{"nameZh":"Course"}}]`
	return NewClientWithOptions(Credentials{}, ProgramUndergraduate, Options{
		Authenticator: func(_ context.Context, _ Credentials, targets []LoginTarget) (*http.Client, error) {
			host := targets[0].ExpectedHost
			var jwSession int
			counts.mu.Lock()
			switch host {
			case "catalog.ustc.edu.cn":
				counts.catalogSessions++
			case "jw.ustc.edu.cn":
				counts.jwSessions++
				jwSession = counts.jwSessions
			default:
				counts.mu.Unlock()
				t.Fatalf("unexpected authentication target %s", host)
			}
			counts.mu.Unlock()
			return &http.Client{Transport: courseTableTransport(func(r *http.Request) (*http.Response, error) {
				if r.URL.Hostname() != host {
					t.Fatalf("request for %s used a %s session", r.URL.Hostname(), host)
				}
				counts.mu.Lock()
				defer counts.mu.Unlock()
				switch {
				case r.URL.String() == ustc.CatalogSemestersURL:
					counts.catalogTerms++
					return importParserResponse(r, catalogStatus, semesters), nil
				case r.URL.String() == ustc.ScoreSemestersURL:
					counts.jwTerms++
					return importParserResponse(r, http.StatusOK, semesters), nil
				case r.URL.String() == ustc.CourseTablePageURL:
					counts.studentPages++
					final := r.Clone(r.Context())
					var err error
					final.URL, err = url.Parse(fmt.Sprintf("%s/info/%d", ustc.CourseTablePageURL, jwSession))
					if err != nil {
						t.Fatal(err)
					}
					return importParserResponse(final, http.StatusOK, ""), nil
				case r.URL.Path == "/for-std/course-table/get-data":
					sem := r.URL.Query().Get("semesterId")
					dataID := r.URL.Query().Get("dataId")
					counts.tableReads = append(counts.tableReads, sem+"/"+dataID)
					if dataID != fmt.Sprint(jwSession) {
						t.Fatalf("session %d used student identifier %s", jwSession, dataID)
					}
					switch {
					case sem == "2" && jwSession <= expireJWThrough:
						return importParserResponse(r, http.StatusUnauthorized, "expired"), nil
					case sem == "3":
						return importParserResponse(r, http.StatusOK, `{"lessonIds":[]}`), nil
					default:
						return importParserResponse(r, http.StatusOK, `{"lessonIds":[42]}`), nil
					}
				case strings.HasPrefix(r.URL.Path, "/api/teach/lesson/list-for-teach/"):
					counts.catalogReads = append(counts.catalogReads, r.URL.Path)
					return importParserResponse(r, http.StatusOK, details), nil
				default:
					t.Fatalf("unexpected curriculum request %s", r.URL.Path)
					return nil, errors.New("unexpected request")
				}
			})}, nil
		},
	})
}

func TestCurriculaReusesTermListAndServiceSessions(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		status     int
		expireJW   int
		jwSessions int
		jwTerms    int
		tableReads []string
	}{
		{"same sessions for three semesters", http.StatusOK, 0, 1, 0, []string{"1/1", "2/1", "3/1"}},
		{"reuse the JW catalog fallback session", http.StatusForbidden, 0, 1, 1, []string{"1/1", "2/1", "3/1"}},
		{"replace expired JW session and student identifier", http.StatusOK, 1, 2, 0, []string{"1/1", "2/1", "2/2", "3/2"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var counts curriculumRequests
			client := curriculumFixture(t, &counts, tc.status, tc.expireJW)
			var offered []int
			for result, err := range client.Curricula(t.Context()) {
				semesterID := result.Semester.ID
				offered = append(offered, semesterID)
				if semesterID == 3 {
					if !IsNoLessonData(err) || len(result.Items) != 0 {
						t.Fatalf("empty semester = %#v, %v", result, err)
					}
					continue
				}
				if err != nil || len(result.Items) != 1 || result.Items[0].LessonCode != "COURSE.1" {
					t.Fatalf("curriculum = %#v, %v", result, err)
				}
			}
			if !slices.Equal(offered, []int{1, 2, 3}) {
				t.Fatalf("offered semesters = %v", offered)
			}
			if counts.catalogSessions != 1 || counts.catalogTerms != 1 || counts.jwSessions != tc.jwSessions ||
				counts.jwTerms != tc.jwTerms || counts.studentPages != tc.jwSessions || !slices.Equal(counts.tableReads, tc.tableReads) ||
				len(counts.catalogReads) != 2 {
				t.Fatalf("curriculum requests = %#v", &counts)
			}
		})
	}
}

func TestCurriculaStopsAfterOneFailedSessionRecovery(t *testing.T) {
	t.Parallel()
	var counts curriculumRequests
	client := curriculumFixture(t, &counts, http.StatusOK, 2)
	var offered []int
	for result, err := range client.Curricula(t.Context()) {
		id := result.Semester.ID
		offered = append(offered, id)
		if (id == 1 && err != nil) || (id == 2 && !errors.Is(err, ErrSessionExpired)) {
			t.Fatalf("semester %d reported %v", id, err)
		}
	}
	if !slices.Equal(offered, []int{1, 2}) || counts.jwSessions != 2 ||
		!slices.Equal(counts.tableReads, []string{"1/1", "2/1", "2/2"}) ||
		len(counts.catalogReads) != 1 {
		t.Fatalf("curricula after failure = %v, requests = %#v", offered, &counts)
	}
}

func TestCurriculaCancellationAndEarlyStop(t *testing.T) {
	t.Parallel()
	var counts curriculumRequests
	client := curriculumFixture(t, &counts, http.StatusOK, 0)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var iterations int
	for result, err := range client.Curricula(ctx) {
		iterations++
		if iterations == 1 {
			if result.Semester.ID != 1 || err != nil {
				t.Fatalf("first curriculum = %#v, %v", result, err)
			}
			cancel()
		} else if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected cancellation, got %v", err)
		}
	}
	if iterations != 2 || len(counts.tableReads) != 1 {
		t.Fatalf("after cancellation iterations=%d requests=%#v", iterations, &counts)
	}

	read := client.Curricula(t.Context())
	for range read {
		break
	}
	for range read {
		break
	}
	if counts.catalogSessions != 3 || counts.jwSessions != 3 || !slices.Equal(counts.tableReads, []string{"1/1", "1/2", "1/3"}) {
		t.Fatalf("iterator calls should use independent sessions and honor early stops: %#v", &counts)
	}
}

func TestConcurrentCurriculaUseIndependentSessions(t *testing.T) {
	t.Parallel()
	var counts curriculumRequests
	client := curriculumFixture(t, &counts, http.StatusOK, 0)
	seq := client.Curricula(t.Context())
	var reads sync.WaitGroup
	for range 2 {
		reads.Go(func() {
			for result, err := range seq {
				if err != nil || len(result.Items) != 1 {
					t.Errorf("curriculum = %#v, %v", result, err)
				}
				break
			}
		})
	}
	reads.Wait()
	slices.Sort(counts.tableReads)
	if counts.catalogSessions != 2 || counts.jwSessions != 2 || !slices.Equal(counts.tableReads, []string{"1/1", "1/2"}) {
		t.Fatalf("concurrent iterations shared session data: %#v", &counts)
	}
}

func TestCurriculaReusesGraduateSession(t *testing.T) {
	t.Parallel()
	fixtures := graduateScheduleFixtures(`{}`)
	firstRow := fixtures[1]
	firstRow.form = ustc.YJS1ScheduleRowsForm("20251")
	transport := graduateFixtureClient(t, []graduateRequestFixture{fixtures[0], firstRow, fixtures[1]})
	authentications := 0
	c := NewClientWithOptions(Credentials{}, ProgramGraduate, Options{
		Authenticator: func(_ context.Context, _ Credentials, targets []LoginTarget) (*http.Client, error) {
			authentications++
			if targets[0].ExpectedHost != "yjs1.ustc.edu.cn" {
				t.Fatalf("unexpected graduate auth targets = %v", targets)
			}
			return transport, nil
		},
	})
	var ids []int
	for result, err := range c.Curricula(t.Context()) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, result.Semester.ID)
	}
	if !slices.Equal(ids, []int{20251, 20252}) || authentications != 1 {
		t.Fatalf("graduate semesters = %v, authentications = %d", ids, authentications)
	}
}
