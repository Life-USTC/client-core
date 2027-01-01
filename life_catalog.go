package life

import (
	"context"
	"errors"
	"iter"

	"github.com/Life-USTC/client-core/server/openapi"
)

// CatalogService reads public campus information from Life@USTC.
type CatalogService struct {
	rest    *openapi.Client
	Courses CourseService
}

// CurrentSemester returns the current semester from the public catalog.
func (s CatalogService) CurrentSemester(ctx context.Context) (*openapi.SemesterSchema, error) {
	return readModel[openapi.SemesterSchema](s.rest.GetCurrentSemester(ctx))
}

// CourseService looks up courses by their public JW identifier or filters.
type CourseService struct{ rest *openapi.Client }

type (
	// CourseListOptions contains course filters and pagination.
	CourseListOptions = openapi.ListCoursesParams
	// CourseOptions contains options for a course detail request.
	CourseOptions = openapi.GetCourseParams
)

// Get returns a course by its public JW ID.
func (s CourseService) Get(ctx context.Context, jwID int64, opts CourseOptions) (*openapi.CourseDetailSchema, error) {
	if jwID <= 0 {
		return nil, errors.New("course JW ID must be positive")
	}
	return readModel[openapi.CourseDetailSchema](s.rest.GetCourse(ctx, jwID, &opts))
}

// List returns a page of courses with the Server's pagination metadata.
func (s CourseService) List(ctx context.Context, opts CourseListOptions) (*openapi.PaginatedCourseResponseSchema, error) {
	result, err := readModel[openapi.PaginatedCourseResponseSchema](s.rest.ListCourses(ctx, &opts))
	if err != nil {
		return nil, err
	}
	if result.Data == nil {
		return nil, ErrInvalidResponse
	}
	if err := validatePage(PageInfo(result.Pagination), len(result.Data), opts.Page); err != nil {
		return nil, err
	}
	return result, nil
}

// Pages yields successive course pages starting at opts.Page, or at page one
// when omitted. A zero maxPages uses pagination.DefaultMaxPages.
func (s CourseService) Pages(ctx context.Context, opts CourseListOptions, maxPages int) iter.Seq2[*openapi.PaginatedCourseResponseSchema, error] {
	return iteratePages(ctx, opts.Page, maxPages, func(ctx context.Context, page int64) (*openapi.PaginatedCourseResponseSchema, *PageInfo, error) {
		request := opts
		request.Page = &page
		result, err := s.List(ctx, request)
		if err != nil {
			return nil, nil, err
		}
		info := PageInfo(result.Pagination)
		return result, &info, nil
	})
}
