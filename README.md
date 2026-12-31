# Life@USTC Client Core

Client Core is the Go library for integration with the Life@USTC Server and the
USTC academic systems. Applications acquire and persist their own credentials and
present the results. The Server remains authoritative for permissions and
persisted records.

## Choose a Go version

Use a [published release](https://github.com/Life-USTC/client-core/releases)
for a stable dependency. To compare the latest Core version with the one a
consumer actually builds, run these read-only checks from the CLI or Bot
module root.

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
| `server` | REST and OAuth request transport, bearer authentication and refresh |
| `server/openapi` | Canonical Server contract and generated Go client |
| `server/mcp` | MCP session and tool requests to the Server |
| `school` | Authenticated undergraduate and graduate queries, including JW, YJS1, Blackboard and static course imports |
| `school/collector` | Catalog, JW, Young and Blackboard request descriptions and response validation for Static collectors |
| `ustc` | USTC request construction, decoding and TOTP primitives |
| `passport` | Shared USTC browser sign-in flow and form controls |
| `passport/chromium` | Optional browser adapter for Go clients when CAS issues an OTP challenge |
| `bus` | Exact and estimated stop times within a single shuttle trip |
| `calendar`, `young`, `pagination` | Shared date windows, activity filters and pagination progress |

The [iOS repository](https://github.com/Life-USTC/Life-USTC) owns
its Go mobile shim, Swift wrappers and XCFramework build. Static uses the
`cmd/ustc-passport` helper through local pipes for native HTTP sign-in, browser
sign-in, school request descriptions and response validation. The native flow
includes device fingerprints, CAS risk fields, anti-bot proof-of-work and OTP.
Static owns browser and HTTP sessions, scheduling and SQLite snapshots.
Credentials belong to the application or its caller-provided authenticator.

## Check the iOS adapter

In your iOS checkout, inspect the app's `LifeClientCore` dependency before
choosing a build path.

```sh
grep -A2 '^  LifeClientCore:' project.yml
if test -f Packages/LifeClientCore/Mobile/go.mod; then
  go -C Packages/LifeClientCore/Mobile list -m -json github.com/Life-USTC/client-core
fi
```

An external `url` and `revision` identify the earlier Swift package. A local
`path` identifies the [iOS-owned adapter](https://github.com/Life-USTC/Life-USTC/pull/200).
That checkout builds the XCFramework using the Core version selected by
`Mobile/go.mod`. Follow its README for the native build.

For a local adapter checkout, prepare the shared fixtures before running the
Go tests. This step copies test data from the selected Core module without
building an XCFramework.

```sh
scripts/prepare-client-core.sh --fixtures-only
go -C Packages/LifeClientCore/Mobile test -race -count=1 ./...
go -C Packages/LifeClientCore/Mobile vet ./...
```

Core's [Apple CI job](.github/workflows/ci.yml) checks a fixed iOS revision.
From this repository, find the exact adapter pin with
`git grep -A1 'repository: Life-USTC/Life-USTC' -- .github/workflows/ci.yml`.
CI temporarily replaces the adapter's Go dependency with the Core checkout,
builds the bindings and tests them on macOS and the iOS simulator. This
checks compatibility with that adapter. Check the app's own pin and CI
separately for delivery.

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
`gh workflow run ci.yml --ref "$branch"`. Confirm that both **Go** and
**Apple** pass on the latest commit. A newer sync can change the head while
checks are running.
