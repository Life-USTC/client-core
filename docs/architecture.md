# Client Core architecture

| Owner | Responsibilities |
| --- | --- |
| Life@USTC Server | Records, authorization, persisted changes and the API contract |
| Client Core | Typed Go clients, university protocols, response validation and shared calculations |
| Caller | Credentials, account changes, persistence, synchronization decisions and presentation |

Use [`life`](sdk.md) for common queries and [`server/openapi`](../server/openapi)
for the generated Server client. University integrations live in [`school`](../school),
with [`passport`](../passport) for sign-in and [`ustc`](../ustc) for protocol parsing.

## Calendar calculations

[`calendar`](../calendar) uses the caller's clock and first weekday. It splits
inclusive date ranges into request windows and bundles Asia/Shanghai timezone data.

## Response and data boundaries

Keep nullability, order and provider-specific fields in the owning parser.
A missing collection can indicate a failed request. Only use an explicit empty
result to clear persisted records. See [pagination](incremental-pagination.md)
and [school protocols](ustc.md).

## Verification

From the module root, use a Server checkout whose `origin/main` contains
the [pinned revision](../server/openapi/provenance.json).

```sh
go test -race -count=1 ./...
go vet ./...
bash server/openapi/sync.sh verify /path/to/server
go generate ./server/openapi
git diff --exit-code -- server/openapi
```

For the scheduled OpenAPI sync, match CI to the exact head.

```sh
branch=automation/openapi-contract
sha=$(gh pr view "$branch" --json headRefOid --jq .headRefOid)
gh run list --workflow ci.yml --commit "$sha" --json event,status,conclusion,url
```

Review the changes before approving a pending run. If no run exists, use
`gh workflow run ci.yml --ref "$branch"`. Recheck the head after new pushes.
