# Life@USTC Client Core

A Go SDK for [Life@USTC](https://life-ustc.tiankaima.dev) and the University
of Science and Technology of China (USTC). Look up courses, read a personal
schedule or build a campus service into your own app. For terminal use, see
the [Life@USTC CLI](https://github.com/Life-USTC/CLI).

## Try a public query

From this checkout, run the [semester example](examples/semester/main.go)
with Go 1.26 or later. It calls `client.Catalog.CurrentSemester(ctx)` and
prints the current term in Chinese. No login needed.

```sh
go run ./examples/semester
```

To use the same API in your own Go module, install the main branch and import
`github.com/Life-USTC/client-core` as `life`. [Tagged releases](https://github.com/Life-USTC/client-core/releases)
can lag behind these examples. Commit the selected version in `go.mod` and `go.sum`.

```sh
go get github.com/Life-USTC/client-core@main
```

## Choose a client

| Data source | Start with | What you can read |
| --- | --- | --- |
| Life@USTC Server | [`life.NewClient`](life.go) | Public catalog, account, personal schedule and todos |
| USTC systems | [`life.NewCampus`](life_campus.go) | Academic records, portal messages and second-classroom activities |

The two clients use separate grants. Your application obtains and stores
credentials. See the [Go examples](example_test.go) for a paginated workspace
query and a university semester query.

- [SDK guide](docs/sdk.md) covers authorization, cancellation and errors.
- [Portal guide (中文)](docs/portal.md) shows how to discover operations and JSON Schemas offline.
- [USTC integration notes](docs/ustc.md) explain differences between school systems.

## Review an OpenAPI sync

Check the [pinned Server revision](server/openapi/provenance.json), review the
generated diff and confirm **Go** passes on the latest PR commit.
[Verification and CI commands](docs/architecture.md#verification)

[MIT license](LICENSE)
