# Go SDK

The [public example](../examples/semester/main.go) and [authenticated examples](../example_test.go)
compile with `go test ./...`. Only the public query runs without credentials.

## Life@USTC

`life.NewClient` routes catalog requests through the supplied HTTP client
without adding the workspace bearer token. For private requests, pass a token
in [`Options`](../life.go). Reuse the client so concurrent requests share the
result of the optional `Refresh` callback. The client keeps the replacement
token in memory. Persist it in the callback if it must survive a restart.

Pass a context with a deadline to each call. `ReadPolicy` can bound concurrency
and retry safe reads. For large results, see [pagination](incremental-pagination.md).
Use `errors.As` with `*life.ResponseError` for HTTP status failures and
`errors.Is` with `life.ErrInvalidResponse` for unusable successful responses.
`client.REST()` exposes the [generated client](../server/openapi) for other endpoints.

## USTC campus services

`life.NewCampus` accepts zero options for public data. For academic queries,
supply a [portal grant and role](portal.md#会话和权限) or a configured `school.Client`.
Choose a semester ID from `campus.Academic.Semesters` for `Schedule`.
A Life@USTC catalog ID belongs to a different namespace.

During a full `school.Client.Curricula` import, skip a semester only when
`school.IsNoLessonData(err)` confirms it is empty. Use `errors.As` with
`*school.Failure` to inspect the service, operation and status, and `errors.Is`
to distinguish [access, transport and decoding failures](../school/errors.go).
