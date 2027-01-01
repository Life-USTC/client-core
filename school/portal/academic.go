package portal

import (
	"context"
	"errors"

	"github.com/Life-USTC/client-core/pagination"
	"github.com/Life-USTC/client-core/school"
	"github.com/Life-USTC/client-core/ustc"
)

// WithSchool returns a copy that can also dispatch the existing authenticated
// academic queries. The caller selects the program and authentication policy.
func (c *Client) WithSchool(s *school.Client) *Client {
	copy := *c
	copy.academic = s
	// Replacing the academic client can change the Catalog identity. Do not
	// let either copy reuse a session established with the other credentials.
	if src := c.sessions; src != nil && c.academic != s {
		copy.sessions = &serviceSessions{token: src.token, identity: src.identity, timeout: src.timeout}
	}
	return &copy
}

type Curriculum struct {
	Semester school.Semester         `json:"semester"`
	Items    []school.CurriculumItem `json:"items"`
}

// Curriculum reads the caller's selected sections through the academic client.
func (c *Client) Curriculum(ctx context.Context, in LessonQuery) (Curriculum, error) {
	if in.SemesterID <= 0 {
		return Curriculum{}, invalidInput("semesterId")
	}
	if c.academic == nil {
		return Curriculum{}, ErrSession
	}
	term, sections, err := c.academic.FetchCurriculum(ctx, in.SemesterID)
	if err != nil {
		return Curriculum{}, academicError(ctx, err)
	}
	return Curriculum{Semester: term, Items: sections}, nil
}

type ExamQuery struct {
	SemesterID int `json:"semesterId,omitempty"`
}

func (c *Client) Exams(ctx context.Context, in ExamQuery) ([]school.ExamItem, error) {
	if in.SemesterID < 0 {
		return nil, invalidInput("semesterId")
	}
	if c.academic == nil {
		return nil, ErrSession
	}
	var semesters []int
	if in.SemesterID > 0 {
		semesters = []int{in.SemesterID}
	}
	rows, err := c.academic.FetchExams(ctx, semesters...)
	return rows, academicError(ctx, err)
}

// Scores returns graded sections without the provider-specific raw summary.
func (c *Client) Scores(ctx context.Context, _ Empty) ([]school.ScoreItem, error) {
	if c.academic == nil {
		return nil, ErrSession
	}
	result, err := c.academic.FetchScores(ctx)
	return result.Items, academicError(ctx, err)
}

// CheckBlackboard verifies calendar access for the selected school session.
func (c *Client) CheckBlackboard(ctx context.Context) error {
	if c.academic == nil {
		return ErrSession
	}
	return academicError(ctx, c.academic.CheckBlackboard(ctx))
}

func (c *Client) Homework(ctx context.Context, _ Empty) ([]school.HomeworkItem, error) {
	if c.academic == nil {
		return nil, ErrSession
	}
	rows, err := c.academic.FetchHomework(ctx)
	return rows, academicError(ctx, err)
}

func (c *Client) AcademicSemesters(ctx context.Context, _ Empty) ([]school.Semester, error) {
	if c.academic == nil {
		return nil, ErrSession
	}
	rows, err := c.academic.FetchSemesters(ctx)
	return rows, academicError(ctx, err)
}

// Keep ErrResponse for existing callers and expose more specific school errors.
func academicError(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, context.Canceled) {
		return context.Canceled
	}
	failure, _ := errors.AsType[*school.Failure](err)
	for _, category := range []struct{ schoolKind, portalKind error }{
		{school.ErrAccountDisabled, ErrSession},
		{school.ErrIdentityRequired, ErrSession},
		{school.ErrPermissionDenied, ErrSession},
		{school.ErrSessionExpired, ErrSession},
		{ustc.ErrCASOTPRequired, ErrSession},
		{school.ErrRateLimited, ErrTransport},
		{school.ErrUpstreamUnavailable, ErrTransport},
		{school.ErrTransport, ErrTransport},
		{context.DeadlineExceeded, ErrTransport},
		{school.ErrNoLessonData, ErrResponse},
		{school.ErrSchemaChanged, ErrResponse},
		{pagination.ErrPageLimit, ErrResponse},
	} {
		if errors.Is(err, category.schoolKind) {
			detail := category.schoolKind
			if failure != nil {
				detail = failure
			}
			return academicFailure{detail, category.portalKind}
		}
	}
	return ErrResponse
}

type academicFailure struct {
	detail error
	kind   error
}

func (f academicFailure) Error() string { return f.detail.Error() }

func (f academicFailure) Unwrap() []error {
	if f.kind == ErrResponse {
		return []error{f.detail, ErrResponse}
	}
	return []error{f.detail, f.kind, ErrResponse}
}

func academicOperations() []Operation {
	return []Operation{
		operation("academic.semesters", "当前教学身份的可用学期", (*Client).AcademicSemesters),
		operation("academic.curriculum", "当前教学身份的学期课表", (*Client).Curriculum),
		operation("academic.exams", "当前教学身份的考试安排", (*Client).Exams),
		operation("academic.scores", "当前教学身份的课程成绩", (*Client).Scores),
		operation("academic.homework", "当前教学身份的作业", (*Client).Homework),
	}
}
