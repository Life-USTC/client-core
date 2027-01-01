# Incremental pagination

Use `Catalog.Courses.Pages` or `Workspace.Todos.Pages` for the typed clients.
For a custom numbered API, [`pagination.Iterate`](../pagination/iterate.go)
accepts a fetch function that validates each page and reports whether more
data exists. Stopping the loop stops the requests.

## Partial and complete results

An interactive view can show accepted rows while fetching the next batch.
On failure, mark those rows incomplete. For exports, cache replacement or
unique matches, wait for the traversal to finish successfully. An empty
completed traversal can clear a previous snapshot.

## Progress and termination

For explicit continuation, keep [`pagination.Progress`](../pagination/example_test.go)
with the rows. Advance after accepting a page, even if it is empty. Retry a
failed request at the same page. Changing the account, backend or query starts
a fresh traversal. Received counts include duplicates unless the caller
filters them before advancing.
