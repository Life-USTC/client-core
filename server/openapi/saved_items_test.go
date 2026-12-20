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

func TestFavoritesRepresentation(t *testing.T) {
	const base = "https://example.test"
	kind := openapi.ListSavedItemsParamsTypeOrganizer
	req, err := openapi.NewListSavedItemsRequest(base, &openapi.ListSavedItemsParams{Type: &kind})
	if err != nil {
		t.Fatal(err)
	}
	if err := openapi.AcceptFavorites(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	const media = "application/vnd.life-ustc.favorites+json"
	if req.Header.Get("Accept") != media+", application/json;q=0.9" || req.URL.Query().Get("type") != "organizer" {
		t.Fatalf("wrong organizer request: %s %s", req.URL, req.Header.Get("Accept"))
	}
	if !kind.Valid() || !openapi.FavoriteTypeOrganizer.Valid() || openapi.SavedItemType("organizer").Valid() {
		t.Fatal("the legacy and expanded saved-item contracts must remain distinct")
	}

	reply := func(body string) *http.Response {
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {media}}, Body: io.NopCloser(strings.NewReader(body))}
	}
	const id = "school:fixture-%25"
	const path = "/catalog/young-organizers/school%3Afixture-%2525"
	page, err := openapi.ParseListSavedItemsResponse(reply(`{"data":[{"type":"organizer","id":"school:fixture-%25","title":"学生会","path":"/catalog/young-organizers/school%3Afixture-%2525","subtitle":null,"savedAt":"2026-12-20T08:00:00Z"}],"pagination":{"page":1,"pageSize":20,"total":1,"totalPages":1}}`))
	if err != nil {
		t.Fatal(err)
	}
	favorites := page.GetApplicationvndLifeUstcFavoritesJSON200()
	if page.JSON200 != nil || favorites == nil || len(favorites.Data) != 1 || favorites.Pagination.Total != 1 {
		t.Fatal("expanded favorites were not decoded")
	}
	if host := favorites.Data[0]; host.Type != openapi.FavoriteTypeOrganizer || host.Id != id || host.Path != path || host.Title != "学生会" {
		t.Fatalf("wrong organizer: %#v", host)
	}

	const active = `{"type":"organizer","id":"school:fixture-%25","saved":true}`
	added, err := openapi.ParseSaveItemResponse(reply(active))
	if err != nil {
		t.Fatal(err)
	}
	read, err := openapi.ParseGetSavedItemResponse(reply(active))
	if err != nil {
		t.Fatal(err)
	}
	removed, err := openapi.ParseRemoveSavedItemResponse(reply(`{"type":"organizer","id":"school:fixture-%25","saved":false}`))
	if err != nil {
		t.Fatal(err)
	}
	for name, state := range map[string]*openapi.FavoriteState{"add": added.GetApplicationvndLifeUstcFavoritesJSON200(), "get": read.GetApplicationvndLifeUstcFavoritesJSON200(), "remove": removed.GetApplicationvndLifeUstcFavoritesJSON200()} {
		if state == nil || state.Id != id || state.Type != openapi.FavoriteStateTypeOrganizer || state.Saved != (name != "remove") {
			t.Errorf("%s: got %#v", name, state)
		}
	}
}

func TestSavedItemOperations(t *testing.T) {
	const base = "https://example.test"
	for _, record := range []struct {
		kind openapi.FavoriteType
		id   string
	}{
		{openapi.FavoriteTypeSection, "9902002"}, {openapi.FavoriteTypeCourse, "9901002"},
		{openapi.FavoriteTypeTeacher, "2"}, {openapi.FavoriteTypeEvent, "001%社"},
		{openapi.FavoriteTypeOrganizer, "school:fixture-%25"},
		{openapi.FavoriteTypePublication, "01abc"}, {openapi.FavoriteTypeRoom, "3A101"},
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
