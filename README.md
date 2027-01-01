# Life@USTC Core SDK

Query [Life@USTC](https://life-ustc.tiankaima.dev) and USTC campus services from Go.
Use `life.NewClient` for the public catalog and personal workspace, or `life.NewCampus` for university records.

Install from the main branch with Go 1.26+. Earlier [releases](https://github.com/Life-USTC/core-sdk/releases) use the original module path.

```sh
go get github.com/Life-USTC/core-sdk@main
```

From this checkout, run `go run ./examples/semester` to [look up the current semester](examples/semester/main.go) without signing in.

[SDK guide](docs/sdk.md) · [Portal (中文)](docs/portal.md) · [CLI](https://github.com/Life-USTC/cli) · [MIT](LICENSE)

## Review an OpenAPI sync

[Verify the pinned Server contract and CI results](docs/architecture.md#verification).
