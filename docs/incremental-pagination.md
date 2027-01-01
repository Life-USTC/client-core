# Incremental pagination

`pagination.Progress` records the item count and next request after a caller
accepts a numbered page. Callers validate responses, decide whether another
page exists, and own HTTP, cancellation, deduplication and merge policy.
See the [implementation sketch](incremental-pagination-sketch.md).

## Partial and complete results

An interactive reader can show each accepted batch beside loading state. An
interrupted reader retains the accepted rows, surfaces the error and can offer
an explicit continuation. Continuation requests the same next page. A request failure leaves the progress
value unchanged. A changed query, date range,
backend or account starts a separate read.

Keep accepted rows distinct from the last complete snapshot. An error before
the first batch leaves the result unknown. A successful empty traversal can
clear a previous complete snapshot.

For exports, cache replacement and unique-match decisions, use the caller's
complete-result checks before acting. Buffered callers can collect all pages
before exposing one result. A page-specific command can return its original
page envelope.

## Progress and termination

The caller defines whether an accepted page has a successor. It can use the
first response's page bound, current response metadata, or strict validation of
both. A short or empty page can advance the traversal if the caller accepts it
and reports a next page. The received count includes repeated IDs unless the
caller filters them before recording progress.

The core value performs no I/O and carries no account, request, persistence or
retry state. Cursor-based traversal uses a separate contract.
