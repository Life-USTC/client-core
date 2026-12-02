# Life@USTC Client Core

Client Core is the Go library for integration with the Life@USTC Server and the
USTC academic systems. Applications acquire and persist their own credentials and
present the results. The Server remains authoritative for permissions and
persisted records.

| Package | Responsibility |
| --- | --- |
| `server` | REST and OAuth request transport, bearer authentication and refresh |
| `server/openapi` | Canonical Server contract and generated Go client |
| `server/mcp` | MCP session and tool requests to the Server |
| `school` | Authenticated undergraduate and graduate queries, including JW, YJS1, Blackboard and static course imports |
| `school/collector` | Catalog, JW, Young and Blackboard request descriptions and response validation for Static collectors |
| `ustc` | USTC request construction, decoding and TOTP primitives |
| `passport` | Shared USTC browser sign-in flow and form controls |
| `passport/chromium` | Optional browser adapter for Go clients when CAS issues an OTP challenge |
| `calendar`, `young`, `pagination` | Shared date windows, activity filters and pagination progress |

The CLI and Bot import the module at an explicit release. The iOS repository owns
its Go mobile shim, Swift wrappers and XCFramework build. Static uses the
`cmd/ustc-passport` helper through local pipes for browser sign-in, school
request descriptions and response validation. Static owns browser and HTTP
sessions, scheduling and SQLite snapshots. Credentials belong to the
application or its caller-provided authenticator.

Run the Go suite and verify the OpenAPI snapshot against the pinned Server
commit:

```sh
go test -race -count=1 ./...
go vet ./...
bash server/openapi/sync.sh verify /path/to/server
go generate ./server/openapi
```

The school tests exercise controlled HTTP responses and browser authentication
states. A Core CI consumer job builds and tests the iOS-owned bridge against the
Core revision under review. Core also owns the scheduled OpenAPI sync.

See the [architecture](docs/architecture.md) and the [USTC integration
notes](docs/ustc.md) for client behavior and verification boundaries.
