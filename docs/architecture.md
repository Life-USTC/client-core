# Client Core architecture

Client Core provides shared Go implementations of Life@USTC and university
protocols. Packages expose typed Go APIs for request construction, response
decoding, calculations and data projections. Consumers manage their credentials,
account lifecycle, persistence and presentation. Binding and packaging decisions
belong to consumers.

| Owner | Responsibilities |
| --- | --- |
| Life@USTC Server | Canonical records, scopes, authorization, persisted mutations and upstream integration |
| Client Core | Go clients, university protocols, request construction, response decoding and shared calculations |
| Caller | Credential acquisition and storage, platform integration, synchronization decisions and presentation |

Changes to the Server contract follow the pinned provenance and regeneration
process in the repository README. Protocol changes belong in the package that
owns the request and response behavior. [Core #32](https://github.com/Life-USTC/client-core/issues/32)
records the consolidation of the shared clients.

## Calendar calculations

The calendar package accepts explicit timestamps or ISO civil dates, a
day/week/month period and a first weekday. It returns inclusive `from` and `to`
dates and partitions them into contiguous request windows of at most 366 days.
It bundles Asia/Shanghai timezone data for environments without host zoneinfo.

Callers select the calendar convention explicitly, including Sunday or Monday
week starts. The calculation uses the supplied clock and performs no I/O.
Callers manage cancellation, account changes and stale results around requests.

## Response and data boundaries

Shared parsers preserve the selected protocol's nullability, ordering and
field distinctions. Choose distinct parsers when a provider exposes different
formats. Keep an unknown format visible as an error where decoding requires a
specific schema.

For paginated reads, callers determine which pages to accept and when a result
is complete. The shared progress value records accepted results and the next
request. See [incremental pagination](incremental-pagination.md).
