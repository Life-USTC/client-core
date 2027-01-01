package life

import (
	"context"
	"fmt"
	"iter"

	"github.com/Life-USTC/client-core/pagination"
)

// PageInfo is pagination metadata from the Server.
type PageInfo struct {
	Page       int `json:"page"`
	PageSize   int `json:"pageSize"`
	Total      int `json:"total"`
	TotalPages int `json:"totalPages"`
}

func validatePage(info PageInfo, count int, requested *int64) error {
	if info.Page < 1 || info.PageSize < 1 || info.Total < 0 ||
		(requested != nil && int64(info.Page) != *requested) {
		return fmt.Errorf("%w: invalid pagination", ErrInvalidResponse)
	}
	pages := info.Total / info.PageSize
	if info.Total%info.PageSize != 0 {
		pages++
	}
	if info.TotalPages != max(pages, 1) && (pages != 0 || info.TotalPages != 0) {
		return fmt.Errorf("%w: invalid page count", ErrInvalidResponse)
	}
	var expected int
	if info.Page <= pages {
		expected = min(info.PageSize, info.Total-(info.Page-1)*info.PageSize)
	}
	if expected != count {
		return fmt.Errorf("%w: unexpected number of page items", ErrInvalidResponse)
	}
	return nil
}

func iteratePages[T any](ctx context.Context, first *int64, maxPages int, fetch func(context.Context, int64) (*T, *PageInfo, error)) iter.Seq2[*T, error] {
	page := int64(1)
	if first != nil {
		page = *first
	}
	return func(yield func(*T, error) bool) {
		if page != int64(int(page)) {
			yield(nil, pagination.ErrInvalidTraversal)
			return
		}
		var previous PageInfo
		readPage := func(ctx context.Context, n int) (pagination.Page[*T], error) {
			model, info, err := fetch(ctx, int64(n))
			if err != nil {
				return pagination.Page[*T]{}, err
			}
			if info == nil && n != 1 {
				return pagination.Page[*T]{}, fmt.Errorf("%w: server did not return pagination", ErrInvalidResponse)
			}
			if previous.Page != 0 && (info == nil || info.Total != previous.Total || info.PageSize != previous.PageSize) {
				return pagination.Page[*T]{}, fmt.Errorf("%w: pagination changed between pages", ErrInvalidResponse)
			}
			if info != nil {
				previous = *info
			}
			return pagination.Page[*T]{Items: []*T{model}, HasMore: info != nil && n < info.TotalPages}, nil
		}
		for items, err := range pagination.Iterate(ctx, int(page), maxPages, readPage) {
			if err != nil {
				yield(nil, err)
				return
			}
			if !yield(items[0], nil) {
				return
			}
		}
	}
}
