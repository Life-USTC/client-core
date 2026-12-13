package openapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"testing"

	"github.com/Life-USTC/client-core/server/openapi"
)

// Existing consumers use both the generated interfaces and bare builder.
var (
	_ func(openapi.ClientInterface, context.Context, ...openapi.RequestEditorFn) (*http.Response, error)                                = openapi.ClientInterface.CatalogLinkList
	_ func(openapi.ClientWithResponsesInterface, context.Context, ...openapi.RequestEditorFn) (*openapi.CatalogLinkListResponse, error) = openapi.ClientWithResponsesInterface.CatalogLinkListWithResponse
	_ func(string) (*http.Request, error)                                                                                               = openapi.NewCatalogLinkListRequest
	_ func(openapi.ClientInterface, context.Context, ...openapi.RequestEditorFn) (*http.Response, error)                                = openapi.ClientInterface.GetMetadata
	_ func(openapi.ClientWithResponsesInterface, context.Context, ...openapi.RequestEditorFn) (*openapi.GetMetadataResponse, error)     = openapi.ClientWithResponsesInterface.GetMetadataWithResponse
	_ func(string) (*http.Request, error)                                                                                               = openapi.NewGetMetadataRequest
)

func TestCatalogLinkListEditors(t *testing.T) {
	const query = "图书馆 + A&B"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet || req.URL.Path != "/api/catalog/links" {
			t.Errorf("unexpected request %s %s", req.Method, req.URL.Path)
		}
		if req.URL.Query().Get("locale") != "en-us" || req.URL.Query().Get("query") != query ||
			!slices.Equal(req.URL.Query()["keep"], []string{"one", "two"}) {
			t.Errorf("wrong query: %q", req.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"links":[]}`)
	}))
	defer server.Close()
	before := func(_ context.Context, req *http.Request) error {
		req.URL.RawQuery = "keep=one&keep=two&locale=zh-cn"
		return nil
	}
	client, err := openapi.NewClient(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	filter := openapi.CatalogLinkListParams{Query: query, Locale: "en-us"}
	resp, err := client.CatalogLinkList(t.Context(), before, filter.Edit)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	req, err := openapi.NewCatalogLinkListRequest(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if err := (openapi.CatalogLinkListParams{}).Edit(t.Context(), req); err != nil || req.URL.RawQuery != "" {
		t.Fatalf("default query changed: %s, %v", req.URL, err)
	}
	bad := openapi.CatalogLinkListParams{Query: query, Locale: "bad"}
	if err := bad.Edit(t.Context(), req); err == nil || req.URL.RawQuery != "" {
		t.Fatal("invalid locale must fail without partially editing the request")
	}
}

func TestMetadataLocaleEditor(t *testing.T) {
	req, err := openapi.NewGetMetadataRequest("https://example.test")
	if err != nil {
		t.Fatal(err)
	}
	if err := (openapi.GetMetadataParams{}).Edit(t.Context(), req); err != nil || req.URL.RawQuery != "" {
		t.Fatalf("default query changed: %s, %v", req.URL, err)
	}
	for _, locale := range []openapi.GetMetadataParamsLocale{"zh-cn", "en-us", "", "fr-fr"} {
		const before = "keep=1&keep=2&locale=previous"
		req.URL.RawQuery = before
		params := openapi.GetMetadataParams{Locale: &locale}
		err := params.Edit(t.Context(), req)
		if locale == "" || locale == "fr-fr" {
			if err == nil || req.URL.RawQuery != before {
				t.Errorf("invalid locale %q edited the query or returned no error: %s, %v", locale, req.URL, err)
			}
		} else if err != nil || req.URL.RawQuery != "keep=1&keep=2&locale="+string(locale) {
			t.Errorf("locale %q: %s, %v", locale, req.URL, err)
		}
	}
}

func TestCatalogOverlayMatchesEmbeddedContract(t *testing.T) {
	raw, _, err := openapi.Source()
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Paths map[string]struct {
			Get struct {
				OperationID string `json:"operationId"`
				Parameters  []struct {
					Name     string
					In       string
					Required bool
					Schema   struct {
						Enum    []string
						Default any
					}
				}
			}
		}
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	list := spec.Paths["/api/catalog/links"].Get
	if list.OperationID != "catalog_link_list" {
		t.Fatal("catalog link operation ID changed")
	}
	params := make(map[string][]string)
	for _, p := range list.Parameters {
		if p.Required || p.In != "query" {
			t.Errorf("review catalog link parameter %s before adapting the generator overlay", p.Name)
		}
		params[p.Name] = p.Schema.Enum
	}
	if !reflect.DeepEqual(params, map[string][]string{"query": nil, "locale": {"zh-cn", "en-us"}}) {
		t.Fatalf("review CatalogLinkListParams and client-overlay.yaml for %v", params)
	}
	metadata := spec.Paths["/api/catalog/metadata"].Get
	if metadata.OperationID != "getMetadata" || len(metadata.Parameters) != 1 {
		t.Fatalf("review GetMetadataParams and client-overlay.yaml for %+v", metadata)
	}
	p := metadata.Parameters[0]
	if p.Required || p.In != "query" || p.Name != "locale" || p.Schema.Default != "zh-cn" || !slices.Equal(p.Schema.Enum, []string{"en-us", "zh-cn"}) {
		t.Fatalf("metadata locale query changed: %+v", p)
	}
	for _, category := range []openapi.CatalogLinkListResponseSchemaLinksCategory{
		openapi.Academic, openapi.Campus, openapi.Community, openapi.Services,
	} {
		if !category.Valid() {
			t.Fatalf("unknown catalog link category %q", category)
		}
	}
}
