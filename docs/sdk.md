# Go SDK

Import the root package as `life` to query Life@USTC and the university's
campus services. Choose a specific released version of
`github.com/Life-USTC/client-core` in your Go module.

## Life@USTC

`NewClient` accepts the server URL, an optional HTTP client and an optional
bearer token. The caller obtains credentials and owns any persisted state. An
optional refresh callback returns a new bearer token after updating that state.
A single active client shares the refresh result across its authenticated
requests. Public catalog operations use the supplied HTTP client without the
optional bearer token.

```go
package example

import (
	"context"
	"fmt"

	life "github.com/Life-USTC/client-core"
	"github.com/Life-USTC/client-core/server"
)

func printWorkspace(ctx context.Context, accessToken string) error {
	platform, err := life.NewClient(life.Options{
		BaseURL: "https://life-ustc.tiankaima.dev",
		Token:   &server.BearerToken{Value: accessToken},
	})
	if err != nil {
		return err
	}
	profile, err := platform.Account.Profile(ctx)
	if err != nil {
		return err
	}
	fmt.Println(profile.Id)

	size := int64(50)
	for page, err := range platform.Workspace.Todos.Pages(ctx, life.TodoListOptions{PageSize: &size}, 0) {
		if err != nil {
			return err
		}
		for _, todo := range page.Items {
			fmt.Println(todo.Title)
		}
	}
	return nil
}
```

- `Workspace.Todos.List` accepts filters and returns the same model for a
  paginated response and a legacy summary. `TodoPage.Pagination` is nil for a
  legacy summary. `Get` reads one todo by its opaque ID.
- `Workspace.Overview`, `Schedule`, `Calendar` and `Exams` return typed
  OpenAPI models for personal data.
- `Catalog.Courses.List` fetches a single page. `Catalog.Courses.Get` expects
  the public JW ID. `Catalog.CurrentSemester` reads the public term directory.
- The `Pages` methods on todos and courses accept a maximum number of pages.
  Zero uses the shared default. Iteration starts with the requested page or
  page one, validates pagination and stops when the caller breaks the loop.
  Abandon the partial result if a complete snapshot is required and the iterator
  reports an error.
- `Options.ReadPolicy` can limit concurrent reads and enable bounded retries
  for safe GET and HEAD requests. Each call accepts a context for its own
  deadline or cancellation.
- The high-level methods report HTTP statuses through `*life.ResponseError`
  and invalid payloads through `life.ErrInvalidResponse`. Credential refresh
  errors remain identifiable through the `server` package. `REST()` exposes
  the underlying OpenAPI client for other operations and raw responses.

## USTC campus services

Construct a campus client with the caller's existing portal token and explicit
teaching identity. With zero options you can query public campus sources. Use
`CampusOptions.School` to inject a school client with another supported method
of academic authorization. Each service can reuse its underlying session
during the life of the campus client.

```go
package example

import (
	"context"
	"fmt"

	life "github.com/Life-USTC/client-core"
	"github.com/Life-USTC/client-core/school"
)

func printCampusSchedule(ctx context.Context, portalToken string, semesterID int) error {
	campus, err := life.NewCampus(life.CampusOptions{
		PortalToken: portalToken,
		Identity:    school.ProgramUndergraduate,
	})
	if err != nil {
		return err
	}
	schedule, err := campus.Academic.Schedule(ctx, semesterID)
	if err != nil {
		return err
	}
	fmt.Println(schedule.Semester.Name(), len(schedule.Items))
	return nil
}
```

`Campus.Academic` also exposes `Semesters`, `Exams`, `Scores` and
`Homework`. `Campus.Portal.Messages` reads personal notifications and the
portal service exposes the remaining typed portal queries. Use
`Campus.Young.Events` to read a page of second-classroom activities. See
[the portal package guide](portal.md) for the available services and identity
selection.

For a full schedule import, iterate over `school.Client.Curricula(ctx)` to
reuse each service session across semesters. `school.IsNoLessonData(err)`
identifies an empty semester that the loop may skip. Other errors stop the
iterator. Use `errors.Is` with `school.ErrSessionExpired`, `ErrPermissionDenied`,
`ErrIdentityRequired` or `ErrAccountDisabled` to distinguish access problems.
Only an explicit account-disabled message on a recognized JW error page
indicates a disabled account. Invalid responses, rate limits, upstream outages
and transport errors have separate categories. With `var failure *school.Failure`,
`errors.As(err, &failure)` exposes the service, operation and HTTP status
without disclosing the request URL or response body.
