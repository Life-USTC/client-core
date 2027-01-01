# Accepted-page progress sketch

Example for a caller collecting numbered pages.

The shared value holds only the next requested page and the number of received
items. `pagination.NewProgress(firstPage)` starts at an explicit positive page.
`AfterPage(itemCount, hasMore)` returns a new value after the adapter accepts
that page. `NextPage() == 0` means the adapter reported no further page.
`ReceivedCount()` counts supplied rows, including duplicates.
Calls use counts from decoded arrays and already validated page numbers.

```go
progress := pagination.NewProgress(1)
for progress.NextPage() != 0 {
    page, err := fetch(progress.NextPage())
    if err != nil { return err } // Preserve adapter's current error contract.
    // Existing adapter validation, record append and has-more calculation.
    progress = progress.AfterPage(len(page.Data), hasMore)
}
// Existing final collection validation still runs before output or persistence.
```

The caller defines `hasMore` after validating the response. A caller can use the
first response's total page count or the latest response's metadata, depending
on the operation. Page numbers always advance by one after accepted pages.

An interactive caller can publish accepted rows and next-page progress before
awaiting the next request. Check that the query and account still match before
publishing. On interruption, retain the existing rows and progress so an
explicit continuation requests the failed page. A fresh query starts with a
fresh progress value. Buffered readers can validate the completed traversal
before emitting a result.
