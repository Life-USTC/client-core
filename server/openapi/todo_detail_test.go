package openapi_test

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Life-USTC/client-core/server"
	"github.com/Life-USTC/client-core/server/openapi"
)

func TestGetTodo(t *testing.T) {
	const host = "https://example.test"
	const id = "study 1/2?%"
	req, err := openapi.NewGetTodoRequest(host, id)
	if err != nil {
		t.Fatal(err)
	}
	method, target, err := server.OperationTarget(host, "getTodo", map[string]string{"id": id}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if method != http.MethodGet || target != host+"/api/workspace/todos/study%201%2F2%3F%25" ||
		req.Method != method || req.URL.String() != target || req.Body != nil {
		t.Fatalf("generated request %s %s and mobile target %s %s must read the same task", req.Method, req.URL, method, target)
	}

	parse := func(status int, body string) *openapi.GetTodoResponse {
		t.Helper()
		response, err := openapi.ParseGetTodoResponse(&http.Response{
			StatusCode: status,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(body)),
		})
		if err != nil {
			t.Fatal(err)
		}
		return response
	}
	item := parse(http.StatusOK, `{
		"id":"study 1/2?%","title":"阅读","content":null,"priority":"high","completed":true,
		"dueAt":null,"createdAt":"2026-12-01T09:00:00+08:00","updatedAt":"2026-12-03T09:00:00+08:00"
	}`).JSON200
	if item == nil || item.Id != id || item.Title != "阅读" || !item.Completed ||
		item.Priority != openapi.TodoItemSchemaPriorityHigh || item.Content != nil || item.DueAt != nil ||
		!item.UpdatedAt.After(item.CreatedAt) {
		t.Fatal("expected a single task with its original ID and nullable fields")
	}
	for _, status := range []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusNotFound} {
		response := parse(status, `{"error":"Unavailable"}`)
		rejection := map[int]*openapi.OpenApiErrorSchema{
			http.StatusBadRequest:   response.JSON400,
			http.StatusUnauthorized: response.JSON401,
			http.StatusNotFound:     response.JSON404,
		}[status]
		if response.JSON200 != nil || rejection == nil || rejection.Error != "Unavailable" {
			t.Errorf("expected a typed error without task data for HTTP %d", status)
		}
	}
}
