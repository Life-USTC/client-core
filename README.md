# Life@USTC Client Core

Client Core integrates Go programs with the Life@USTC Server, USTC academic
systems and the mobile portal. Callers manage their own credentials and
present the results. The Server remains authoritative for permissions and
persisted records.

## Choose a Go version

Use a [published release](https://github.com/Life-USTC/client-core/releases)
for a stable dependency. To compare the latest Core version with the one a
consumer actually builds, run these read-only checks from the importing Go module's root.

```sh
go list -m github.com/Life-USTC/client-core@latest
go list -m -json github.com/Life-USTC/client-core
```

The first command resolves `@latest`. The second reports the selected
`Version`. It can be a tag or a Go pseudo-version pinning a commit between
releases. For example, the public semester section index landed in
[#76](https://github.com/Life-USTC/client-core/pull/76) after `v0.12.0`.
Check `Replace` for a local override before comparing results. Keep the
consumer's `go.mod` and `go.sum` together when updating its pin.

## Packages

| Package | Responsibility |
| --- | --- |
| [`life`](docs/sdk.md) | Typed account, catalog, workspace and campus queries, pagination and read policies |
| `server` | REST and OAuth request transport, bearer authentication and refresh |
| `server/openapi` | Canonical Server contract and generated Go client |
| `server/mcp` | MCP session and tool requests to the Server |
| `school` | Authenticated undergraduate and graduate queries, including JW, YJS1, Blackboard and static course imports |
| [`school/portal`](docs/portal.md) | Read-only mobile portal and campus queries, feature directory and JSON Schemas |
| `school/collector` | Catalog, JW, Young and Blackboard request descriptions and response validation for data collectors |
| `ustc` | USTC request construction, decoding and TOTP primitives |
| `passport` | Shared USTC browser sign-in flow and form controls |
| [`passport/portal`](docs/portal.md#会话和权限) | Existing portal grants and teaching identity discovery |
| `passport/chromium` | Optional browser adapter for Go clients when CAS issues an OTP challenge |
| `bus` | Exact and estimated stop times within a single shuttle trip |
| `calendar`, `young`, `pagination` | Shared date windows, activity filters and pagination progress |

`cmd/ustc-passport` exposes browser sign-in, school request descriptions and
response validation over local pipes. Callers own their credentials, session
persistence, platform adapters and presentation.

See the [portal package guide](docs/portal.md) for typed queries, session
reuse, and offline discovery of features and operation schemas.

## Verify a Core change

Run from the Core module root with a Server checkout whose `origin/main`
contains the commit in [provenance.json](server/openapi/provenance.json).
Verification compares the snapshot with that commit, even if the Server
working tree is on another revision.

```sh
go test -race -count=1 ./...
go vet ./...
bash server/openapi/sync.sh verify /path/to/server
go generate ./server/openapi
git diff --exit-code -- server/openapi
```

The school tests exercise controlled HTTP responses and browser authentication
states. Core also owns the scheduled OpenAPI sync.

See the [architecture](docs/architecture.md) and the [USTC integration
notes](docs/ustc.md) for client behavior and verification boundaries.

## Review an OpenAPI sync

The scheduled job checks the generated contract before it opens or updates
`automation/openapi-contract`. Review the pinned Server revision and generated
diff, then find CI for that exact head from a Client Core checkout.

```sh
branch=automation/openapi-contract
sha=$(gh pr view "$branch" --json headRefOid --jq .headRefOid)
gh run list --workflow ci.yml --commit "$sha" --json event,status,conclusion,url
```

Open the run URL if approval is pending. Review the proposed changes before
approving the run. If no CI run exists, start one with
`gh workflow run ci.yml --ref "$branch"`. Confirm that **Go** passes on the latest
commit. A newer sync can change the head while checks are running.
