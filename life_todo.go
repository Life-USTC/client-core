package life

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"strings"
	"unicode"

	"github.com/Life-USTC/client-core/server/openapi"
)

// TodoService reads the user's Life@USTC todos.
type TodoService struct{ rest *openapi.Client }

// TodoListOptions contains task filters. Setting Page or PageSize requests a
// paginated response from servers supporting it. Limit selects the legacy list.
type TodoListOptions = openapi.ListTodosParams

// TodoCounts summarizes completion and deadlines as reported by the Server.
type TodoCounts struct {
	Completed  int `json:"completed"`
	Incomplete int `json:"incomplete"`
	Overdue    int `json:"overdue"`
}

// TodoPage normalizes the two todo lists supported by the Server. Pagination
// is nil for the legacy summary response.
type TodoPage struct {
	Items      []openapi.TodoItemSchema `json:"items"`
	Counts     TodoCounts               `json:"counts"`
	Pagination *PageInfo                `json:"pagination,omitempty"`
}

type todoListResponse struct {
	Data []openapi.TodoItemSchema `json:"data"`
	Meta *struct {
		Counts *TodoCounts `json:"counts"`
	} `json:"meta"`
	Pagination *PageInfo                `json:"pagination"`
	Todos      []openapi.TodoItemSchema `json:"todos"`
	Counts     *TodoCounts              `json:"counts"`
}

// List reads a todo summary or a single page and returns the same Go model
// for both server response formats.
func (s TodoService) List(ctx context.Context, opts TodoListOptions) (*TodoPage, error) {
	wire, err := readModel[todoListResponse](s.rest.ListTodos(ctx, &opts))
	if err != nil {
		return nil, err
	}
	var result TodoPage
	switch {
	case wire.Data != nil && wire.Pagination != nil && wire.Meta != nil && wire.Meta.Counts != nil && wire.Todos == nil:
		if err := validatePage(*wire.Pagination, len(wire.Data), opts.Page); err != nil {
			return nil, err
		}
		result = TodoPage{Items: wire.Data, Counts: *wire.Meta.Counts, Pagination: wire.Pagination}
	case wire.Todos != nil && wire.Counts != nil && wire.Data == nil && wire.Pagination == nil:
		result = TodoPage{Items: wire.Todos, Counts: *wire.Counts}
	default:
		return nil, fmt.Errorf("%w: incomplete todo list", ErrInvalidResponse)
	}

	seen := make(map[string]bool, len(result.Items))
	for _, item := range result.Items {
		if strings.TrimSpace(item.Id) == "" || seen[item.Id] {
			return nil, fmt.Errorf("%w: missing or repeated todo ID", ErrInvalidResponse)
		}
		seen[item.Id] = true
	}
	return &result, nil
}

// Pages yields successive todo pages starting at opts.Page, or at page one
// when omitted. It uses PageSize rather than Limit. A legacy server can yield
// its summary once when starting at page one. A zero maxPages uses
// pagination.DefaultMaxPages.
func (s TodoService) Pages(ctx context.Context, opts TodoListOptions, maxPages int) iter.Seq2[*TodoPage, error] {
	return func(yield func(*TodoPage, error) bool) {
		seen := make(map[string]bool)
		pages := iteratePages(ctx, opts.Page, maxPages, func(ctx context.Context, page int64) (*TodoPage, *PageInfo, error) {
			request := opts
			request.Page = &page
			request.Limit = nil
			result, err := s.List(ctx, request)
			if err != nil {
				return nil, nil, err
			}
			for _, item := range result.Items {
				if seen[item.Id] {
					return nil, nil, fmt.Errorf("%w: repeated todo ID across pages", ErrInvalidResponse)
				}
				seen[item.Id] = true
			}
			return result, result.Pagination, nil
		})
		pages(yield)
	}
}

// Get reads one task by its opaque ID.
func (s TodoService) Get(ctx context.Context, id string) (*openapi.TodoItemSchema, error) {
	if strings.TrimSpace(id) == "" || id == "." || id == ".." || strings.ContainsFunc(id, unicode.IsControl) {
		return nil, errors.New("invalid todo ID")
	}
	result, err := readModel[openapi.TodoItemSchema](s.rest.GetTodo(ctx, id))
	if err != nil {
		return nil, err
	}
	if result.Id != id {
		return nil, fmt.Errorf("%w: todo ID does not match the request", ErrInvalidResponse)
	}
	return result, nil
}
