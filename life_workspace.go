package life

import (
	"context"

	"github.com/Life-USTC/client-core/server/openapi"
)

// WorkspaceService reads personal Life@USTC workspace data.
type WorkspaceService struct {
	rest  *openapi.Client
	Todos TodoService
}

type (
	// OverviewOptions contains filters for the personal summary.
	OverviewOptions = openapi.WorkspaceOverviewGetParams
	// ScheduleOptions contains filters for the subscribed class schedule.
	ScheduleOptions = openapi.WorkspaceScheduleListParams
	// CalendarOptions selects a calendar date range and page.
	CalendarOptions = openapi.GetApiWorkspaceCalendarEventsParams
	// ExamOptions contains filters and pagination for subscribed exams.
	ExamOptions = openapi.WorkspaceExamListParams
)

// Overview returns the compact personal workspace summary.
func (s WorkspaceService) Overview(ctx context.Context, opts OverviewOptions) (*openapi.CompactOverviewResponseSchema, error) {
	return readModel[openapi.CompactOverviewResponseSchema](s.rest.WorkspaceOverviewGet(ctx, &opts))
}

// Schedule returns class meetings for the user's subscribed sections.
func (s WorkspaceService) Schedule(ctx context.Context, opts ScheduleOptions) (*openapi.SubscribedSchedulesResponseSchema, error) {
	return readModel[openapi.SubscribedSchedulesResponseSchema](s.rest.WorkspaceScheduleList(ctx, &opts))
}

// Calendar returns one page of the user's personal calendar events.
func (s WorkspaceService) Calendar(ctx context.Context, opts CalendarOptions) (*openapi.PersonalCalendarPageSchema, error) {
	return readModel[openapi.PersonalCalendarPageSchema](s.rest.GetApiWorkspaceCalendarEvents(ctx, &opts))
}

// Exams returns one page of the user's subscribed exams.
func (s WorkspaceService) Exams(ctx context.Context, opts ExamOptions) (*openapi.SubscribedExamsResponseSchema, error) {
	return readModel[openapi.SubscribedExamsResponseSchema](s.rest.WorkspaceExamList(ctx, &opts))
}
