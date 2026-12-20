package openapi_test

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/Life-USTC/client-core/server"
	"github.com/Life-USTC/client-core/server/openapi"
)

func TestSavedItemsDirectory(t *testing.T) {
	const base = "https://example.test"
	typ, search, page, size := openapi.ListSavedItemsParamsTypeEvent, "讲座 + 100%", 2, 20
	req, err := openapi.NewListSavedItemsRequest(base, &openapi.ListSavedItemsParams{
		Type: &typ, Search: &search, Page: &page, PageSize: &size,
	})
	if err != nil {
		t.Fatal(err)
	}
	method, target, err := server.OperationTarget(base, "listSavedItems", nil, url.Values{
		"search": {search}, "page": {"2"}, "pageSize": {"20"}, "type": {"event"},
	})
	if err != nil {
		t.Fatal(err)
	}
	canonical, err := url.Parse(target)
	if err != nil {
		t.Fatal(err)
	}
	if method != http.MethodGet || req.Method != method || req.Body != nil || canonical.Path != "/api/workspace/saved-items" || req.URL.Path != canonical.Path || req.URL.Query().Encode() != canonical.Query().Encode() {
		t.Fatalf("list query diverged: %s %s, %s %s", req.Method, req.URL, method, target)
	}
	response, err := openapi.ParseListSavedItemsResponse(&http.Response{
		StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}},
		Body: io.NopCloser(strings.NewReader(`{"data":[{"id":"001%社","type":"event","title":"讲座","subtitle":null,"path":"/catalog/young-events/001%25%E7%A4%BE","savedAt":"2026-12-20T08:00:00Z"}],"pagination":{"page":2,"pageSize":20,"total":21,"totalPages":2}}`)),
	})
	if err != nil {
		t.Fatal(err)
	}
	list := response.JSON200
	if list == nil || list.Pagination.Total != 21 || len(list.Data) != 1 {
		t.Fatal("incomplete saved page")
	}
	event := list.Data[0]
	if event.Type != openapi.SavedItemTypeEvent || event.Id != "001%社" || event.Path != "/catalog/young-events/001%25%E7%A4%BE" || event.Subtitle != nil || event.SavedAt.IsZero() {
		t.Fatalf("lost event identity or metadata: %#v", event)
	}
}

func TestSavedItemOperations(t *testing.T) {
	const base = "https://example.test"
	for _, record := range []struct {
		kind openapi.SavedItemType
		id   string
	}{
		{openapi.SavedItemTypeSection, "9902002"}, {openapi.SavedItemTypeCourse, "9901002"},
		{openapi.SavedItemTypeTeacher, "2"}, {openapi.SavedItemTypeEvent, "001%社"},
		{openapi.SavedItemTypePublication, "01abc"}, {openapi.SavedItemTypeRoom, "3A101"},
	} {
		t.Run(string(record.kind), func(t *testing.T) {
			check := func(operation, method string, req *http.Request, err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
				got, target, err := server.OperationTarget(base, operation, map[string]string{"type": string(record.kind), "id": record.id}, nil)
				if err != nil {
					t.Fatal(err)
				}
				expected := base + "/api/workspace/saved-items/" + string(record.kind) + "/" + url.PathEscape(record.id)
				if method != got || req.Method != method || target != expected || req.URL.String() != expected || req.Body != nil {
					t.Fatalf("%s diverged: %s %s, %s %s", operation, req.Method, req.URL, got, target)
				}
			}
			get, err := openapi.NewGetSavedItemRequest(base, openapi.GetSavedItemParamsType(record.kind), record.id)
			check("getSavedItem", http.MethodGet, get, err)
			save, err := openapi.NewSaveItemRequest(base, openapi.SaveItemParamsType(record.kind), record.id)
			check("saveItem", http.MethodPut, save, err)
			remove, err := openapi.NewRemoveSavedItemRequest(base, openapi.RemoveSavedItemParamsType(record.kind), record.id)
			check("removeSavedItem", http.MethodDelete, remove, err)
		})
	}
}
