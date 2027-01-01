package pagination

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"math"
)

// DefaultMaxPages bounds a traversal when the caller does not supply a limit.
const DefaultMaxPages = 10_000

var (
	// ErrInvalidTraversal means the first page, limit or fetch function is invalid.
	ErrInvalidTraversal = errors.New("invalid pagination traversal")
	// ErrPageLimit means the traversal needs another page beyond its limit.
	ErrPageLimit = errors.New("pagination limit reached")
)

// Page is an accepted batch. The fetch function decides whether the provider
// reports another page and validates any provider-specific response metadata.
type Page[T any] struct {
	Items   []T
	HasMore bool
}

// Iterate yields numbered pages in order. A zero maxPages uses
// DefaultMaxPages. A new iteration starts with firstPage and performs no
// prefetching. A failed or cancelled fetch stops the traversal with one
// error. Reaching the page limit yields an error only if another page is
// required. The caller can stop after any batch.
func Iterate[T any](ctx context.Context, firstPage, maxPages int, fetch func(context.Context, int) (Page[T], error)) iter.Seq2[[]T, error] {
	if maxPages == 0 {
		maxPages = DefaultMaxPages
	}
	return func(yield func([]T, error) bool) {
		if firstPage <= 0 || maxPages < 0 || fetch == nil {
			yield(nil, ErrInvalidTraversal)
			return
		}

		progress := NewProgress(firstPage)
		for pages := 0; progress.NextPage() != 0; pages++ {
			page := progress.NextPage()
			if err := ctx.Err(); err != nil {
				yield(nil, err)
				return
			}
			if pages == maxPages {
				yield(nil, fmt.Errorf("%w: maximum %d pages", ErrPageLimit, maxPages))
				return
			}
			result, err := fetch(ctx, page)
			if ctx.Err() != nil {
				err = ctx.Err()
			}
			if err != nil {
				yield(nil, fmt.Errorf("read page %d: %w", page, err))
				return
			}
			if !yield(result.Items, nil) {
				return
			}
			if result.HasMore && page == math.MaxInt {
				yield(nil, fmt.Errorf("%w: page number overflow", ErrPageLimit))
				return
			}
			progress = progress.AfterPage(len(result.Items), result.HasMore)
		}
	}
}
