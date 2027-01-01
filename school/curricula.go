package school

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"net/http"

	"github.com/Life-USTC/client-core/ustc"
)

// Curriculum contains one semester's teaching schedule.
type Curriculum struct {
	Semester Semester         `json:"semester"`
	Items    []CurriculumItem `json:"items"`
}

// Curricula reads the available semesters and yields their teaching schedules
// in catalog order. Each iteration establishes its own authenticated sessions
// and shares them across semesters. The iterator stops when the caller stops
// reading or a terminal error occurs. For undergraduate records, missing lessons
// yield semester metadata and an IsNoLessonData error. Iteration may continue.
func (c *Client) Curricula(ctx context.Context) iter.Seq2[Curriculum, error] {
	return func(yield func(Curriculum, error) bool) {
		sessions := curriculumSessions{school: c}
		semesters, err := sessions.semesters(ctx)
		if err != nil {
			yield(Curriculum{}, err)
			return
		}
		seen := make(map[int]struct{}, len(semesters))
		for _, semester := range semesters {
			if err := ctx.Err(); err != nil {
				yield(Curriculum{Semester: semester}, err)
				return
			}
			if _, exists := seen[semester.ID]; exists {
				continue
			}
			seen[semester.ID] = struct{}{}
			result, err := sessions.curriculum(ctx, semester)
			if err != nil {
				result.Semester = semester
			}
			if !yield(result, err) || (err != nil && !IsNoLessonData(err)) {
				return
			}
		}
	}
}

type curriculumSessions struct {
	school      *Client
	catalog     *http.Client
	jw          *http.Client
	graduate    *http.Client
	jwStudentID string
}

// readWithCurriculumSession retries once when a previously authenticated
// session expires. Only read operations use it, including read-only YJS1
// forms. Authentication failures and non-session errors are returned.
func readWithCurriculumSession[T any](ctx context.Context, cached **http.Client, start func(context.Context) (*http.Client, error), read func(*http.Client) (T, error)) (T, error) {
	var zero T
	for {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		reused := *cached != nil
		if !reused {
			client, err := start(ctx)
			if ctx.Err() != nil {
				return zero, ctx.Err()
			}
			if err != nil {
				return zero, err
			}
			*cached = client
		}
		result, err := read(*cached)
		if errors.Is(err, ErrSessionExpired) {
			*cached = nil
			if reused {
				continue
			}
		}
		return result, err
	}
}

func (s *curriculumSessions) startJW(ctx context.Context) (*http.Client, error) {
	s.jwStudentID = ""
	return s.school.newJWClient(ctx)
}

func (s *curriculumSessions) startGraduate(ctx context.Context) (*http.Client, error) {
	return s.school.newGraduateYJS1Client(ctx, ustc.YJS1ScheduleAppURL)
}

func (s *curriculumSessions) semesters(ctx context.Context) ([]Semester, error) {
	if !s.school.program.IsGraduate() {
		return s.undergraduateSemesters(ctx)
	}
	terms, err := readWithCurriculumSession(ctx, &s.graduate, s.startGraduate, func(client *http.Client) ([]ustc.YJS1Semester, error) {
		return fetchGraduateYJS1Terms(ctx, client, ustc.YJS1ScheduleAppURL, ustc.YJS1ScheduleTermURL, ustc.YJS1ScheduleTermsForm())
	})
	if err != nil {
		return nil, err
	}
	semesters := make([]Semester, len(terms))
	for i, term := range terms {
		semesters[i] = Semester(term)
	}
	return semesters, nil
}

func (s *curriculumSessions) undergraduateSemesters(ctx context.Context) ([]Semester, error) {
	semesters, err := readWithCurriculumSession(ctx, &s.catalog, s.school.newCatalogClient, func(client *http.Client) ([]Semester, error) {
		return fetchCatalogSemesters(ctx, client)
	})
	var failure *Failure
	if !errors.As(err, &failure) || failure.StatusCode < 300 || errors.Is(err, ErrRateLimited) || errors.Is(err, ErrAccountDisabled) {
		return semesters, err
	}
	return readWithCurriculumSession(ctx, &s.jw, func(ctx context.Context) (*http.Client, error) {
		client, loginErr := s.startJW(ctx)
		if loginErr != nil && ctx.Err() == nil {
			var jwFailure *Failure
			if errors.As(loginErr, &jwFailure) && jwFailure.Kind != ErrTransport {
				return nil, loginErr
			}
			return nil, err
		}
		return client, loginErr
	}, func(client *http.Client) ([]Semester, error) {
		return fetchJWScoreSemesters(ctx, client)
	})
}

func fetchCatalogSemesters(ctx context.Context, client *http.Client) ([]Semester, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ustc.CatalogSemestersURL, nil)
	if err != nil {
		return nil, err
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, requestFailure(ctx, serviceCatalog, "fetch semesters", err)
	}
	defer func() { _ = res.Body.Close() }()
	if err := schoolResponseError(res, serviceCatalog); err != nil {
		return nil, err
	}

	var data json.RawMessage
	if err := json.NewDecoder(res.Body).Decode(&data); err != nil {
		return nil, schemaFailure(serviceCatalog, "decode semesters", err)
	}
	parsed, err := ustc.ParseUndergraduateSemesters(data)
	if err != nil {
		return nil, schemaFailure(serviceCatalog, "decode semesters", err)
	}
	return undergraduateSemesters(parsed), nil
}

func (s *curriculumSessions) curriculum(ctx context.Context, semester Semester) (Curriculum, error) {
	if !s.school.program.IsGraduate() {
		return s.undergraduateCurriculum(ctx, []Semester{semester}, semester.ID)
	}
	items, err := readWithCurriculumSession(ctx, &s.graduate, s.startGraduate, func(client *http.Client) ([]CurriculumItem, error) {
		return fetchGraduateCurriculumRows(ctx, client, semester)
	})
	return Curriculum{Semester: semester, Items: items}, err
}

type curriculumTable struct {
	semester  Semester
	lessonIDs []int
	lessons   []catalogLesson
}

func (s *curriculumSessions) undergraduateCurriculum(ctx context.Context, semesters []Semester, semesterID int) (Curriculum, error) {
	table, err := readWithCurriculumSession(ctx, &s.jw, s.startJW, func(client *http.Client) (curriculumTable, error) {
		if s.jwStudentID == "" {
			id, err := fetchStudentID(ctx, client)
			if err != nil {
				return curriculumTable{}, err
			}
			s.jwStudentID = id
		}
		semester, lessonIDs, lessons, err := pickCurriculumSemester(ctx, client, semesters, semesterID, s.jwStudentID)
		return curriculumTable{semester: semester, lessonIDs: lessonIDs, lessons: lessons}, err
	})
	if err != nil {
		return Curriculum{}, err
	}

	lessons := table.lessons
	if table.semester.Name() != "" {
		catalogLessons, err := readWithCurriculumSession(ctx, &s.catalog, s.school.newCatalogClient, func(client *http.Client) ([]catalogLesson, error) {
			return fetchCatalogLessons(ctx, client, table.semester.ID)
		})
		switch {
		case err == nil:
			lessons = catalogLessons
		case ctx.Err() != nil:
			return Curriculum{}, ctx.Err()
		case len(lessons) == 0:
			return Curriculum{}, err
		}
	}
	if len(lessons) == 0 {
		return Curriculum{}, fmt.Errorf("no lesson details returned for semester %d: %w", table.semester.ID, ErrSchemaChanged)
	}

	set := make(map[int]struct{}, len(table.lessonIDs))
	for _, id := range table.lessonIDs {
		set[id] = struct{}{}
	}

	items := make([]CurriculumItem, 0, len(set))
	for _, lesson := range lessons {
		if _, ok := set[lesson.ID]; ok {
			items = append(items, lesson.toCurriculumItem(table.semester.ID))
		}
	}
	SortCurriculum(items)
	return Curriculum{Semester: table.semester, Items: items}, nil
}
