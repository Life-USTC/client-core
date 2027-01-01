package life

import (
	"context"
	"errors"
	"net/http"

	"github.com/Life-USTC/client-core/school"
	"github.com/Life-USTC/client-core/school/portal"
)

// CampusOptions configures direct queries to USTC services. PortalToken and
// Identity select a previously authorized mobile portal session. School
// optionally supplies a school client for non-portal academic authorization.
type CampusOptions struct {
	HTTPClient  *http.Client
	PortalToken string
	Identity    school.Program
	School      *school.Client
}

// Campus groups typed USTC queries. Its services share the underlying portal
// client and any per-service sessions it establishes.
type Campus struct {
	Academic AcademicService
	Portal   PortalService
	Young    YoungService
}

// NewCampus prepares a client without making requests. Pass zero options for
// public sources or provide the caller's explicit token and academic role.
// A supplied School client and a portal authorization are mutually exclusive.
func NewCampus(opts CampusOptions) (*Campus, error) {
	var client *portal.Client
	if opts.PortalToken != "" || opts.Identity != "" {
		if opts.School != nil {
			return nil, errors.New("choose one USTC academic authorization")
		}
		var err error
		client, err = portal.NewAuthenticatedClient(opts.HTTPClient, opts.PortalToken, string(opts.Identity))
		if err != nil {
			return nil, err
		}
	} else {
		client = portal.NewClient(opts.HTTPClient, "")
		if opts.School != nil {
			client = client.WithSchool(opts.School)
		}
	}
	return &Campus{
		Academic: AcademicService{client: client},
		Portal:   PortalService{Client: client},
		Young:    YoungService{client: client},
	}, nil
}

// AcademicService reads the caller's academic records.
type AcademicService struct{ client *portal.Client }

// Semesters returns the semesters available for the selected academic role.
func (s AcademicService) Semesters(ctx context.Context) ([]school.Semester, error) {
	return s.client.AcademicSemesters(ctx, portal.Empty{})
}

// Schedule returns the caller's course table for the selected semester.
func (s AcademicService) Schedule(ctx context.Context, semesterID int) (portal.Curriculum, error) {
	return s.client.Curriculum(ctx, portal.LessonQuery{SemesterID: semesterID})
}

// Exams returns the caller's exams. A zero semesterID uses the service default.
func (s AcademicService) Exams(ctx context.Context, semesterID int) ([]school.ExamItem, error) {
	return s.client.Exams(ctx, portal.ExamQuery{SemesterID: semesterID})
}

// Scores returns the caller's course results.
func (s AcademicService) Scores(ctx context.Context) ([]school.ScoreItem, error) {
	return s.client.Scores(ctx, portal.Empty{})
}

// Homework returns the caller's homework.
func (s AcademicService) Homework(ctx context.Context) ([]school.HomeworkItem, error) {
	return s.client.Homework(ctx, portal.Empty{})
}

// PortalService exposes the typed campus portal operations.
type PortalService struct{ *portal.Client }

// Messages returns notifications in the caller's mobile portal.
func (s PortalService) Messages(ctx context.Context) (portal.PersonalMessages, error) {
	return s.Client.Messages(ctx, portal.Empty{})
}

// YoungService reads second-classroom activities from USTC.
type YoungService struct{ client *portal.Client }

// YoungEventOptions selects an activity page and registration window.
type YoungEventOptions struct {
	Page     int
	PageSize int
	Ended    bool
}

// Events returns a page of active activities, or activities whose
// registration has ended when opts.Ended is true.
func (s YoungService) Events(ctx context.Context, opts YoungEventOptions) (portal.YoungPage, error) {
	page := portal.Page{Page: opts.Page, PageSize: opts.PageSize}
	if opts.Ended {
		return s.client.YoungEnded(ctx, page)
	}
	return s.client.YoungActive(ctx, page)
}
