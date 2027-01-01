package pagination

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"
)

func TestIterateStartsAtRequestedPageAndDoesNotPrefetch(t *testing.T) {
	t.Parallel()
	var requests []int
	fetch := func(_ context.Context, page int) (Page[int], error) {
		requests = append(requests, page)
		return Page[int]{Items: []int{page}, HasMore: page < 4}, nil
	}
	batches := Iterate(t.Context(), 2, 0, fetch)
	if len(requests) != 0 {
		t.Fatal("constructed iterator fetched a page")
	}
	for batch, err := range batches {
		if err != nil || !slices.Equal(batch, []int{2}) {
			t.Fatalf("unexpected first batch %v, %v", batch, err)
		}
		break
	}
	if !slices.Equal(requests, []int{2}) {
		t.Fatalf("unexpected requests %v", requests)
	}
	for _, err := range batches {
		if err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(requests, []int{2, 2, 3, 4}) {
		t.Fatalf("unexpected requests %v", requests)
	}
}

func TestIterateReportsFailureAfterAcceptedBatches(t *testing.T) {
	t.Parallel()
	broken := errors.New("invalid provider metadata")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	tests := []struct {
		name      string
		context   context.Context
		first     int
		limit     int
		failAfter int
		err       error
	}{
		{name: "invalid first page", context: t.Context(), first: 0, err: ErrInvalidTraversal},
		{name: "invalid limit", context: t.Context(), first: 1, limit: -1, err: ErrInvalidTraversal},
		{name: "limit", context: t.Context(), first: 1, limit: 2, failAfter: 2, err: ErrPageLimit},
		{name: "overflow", context: t.Context(), first: math.MaxInt, failAfter: 1, err: ErrPageLimit},
		{name: "fetch failure", context: t.Context(), first: 1, failAfter: 1, err: broken},
		{name: "cancelled fetch", context: ctx, first: 1, failAfter: 1, err: context.Canceled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requests := 0
			fetch := func(_ context.Context, _ int) (Page[int], error) {
				requests++
				if requests > tt.failAfter {
					switch tt.err {
					case broken:
						return Page[int]{}, broken
					case context.Canceled:
						cancel()
					default:
						t.Fatal("requested page after reaching a limit")
					}
				}
				// An empty batch can still have a successor.
				return Page[int]{HasMore: true}, nil
			}
			accepted, failures := 0, 0
			for _, err := range Iterate(tt.context, tt.first, tt.limit, fetch) {
				if err == nil {
					accepted++
				} else {
					if !errors.Is(err, tt.err) {
						t.Errorf("got %v, want %v", err, tt.err)
					}
					failures++
				}
			}
			if accepted != tt.failAfter || failures != 1 {
				t.Fatalf("got %d batches and %d failures", accepted, failures)
			}
		})
	}
}
