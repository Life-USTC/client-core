package openapi

import (
	"context"
	"errors"
	"net/http"
)

// Keep the original category names even when another schema shares a value
// and oapi-codegen qualifies the generated constants with the schema name.
const (
	Academic  = CatalogLinkListResponseSchemaLinksCategoryAcademic
	Campus    = CatalogLinkListResponseSchemaLinksCategoryCampus
	Community = CatalogLinkListResponseSchemaLinksCategoryCommunity
	Services  = CatalogLinkListResponseSchemaLinksCategoryServices
)

// CatalogLinkListParams supplies optional search and language filters without
// changing CatalogLinkList's variadic signature. Empty fields leave the request
// untouched, including any values set by an earlier editor.
type CatalogLinkListParams struct {
	Query  string
	Locale CatalogLinkListResponseSchemaLinksLocale
}

// Edit applies the filters to a catalog link request. For example:
//
//	params := openapi.CatalogLinkListParams{Query: "图书馆", Locale: "zh-cn"}
//	resp, err := client.CatalogLinkList(ctx, params.Edit)
func (p CatalogLinkListParams) Edit(_ context.Context, req *http.Request) error {
	if p.Locale != "" && !p.Locale.Valid() {
		return errors.New("catalog link locale must be zh-cn or en-us")
	}
	if p.Query == "" && p.Locale == "" {
		return nil
	}
	values := req.URL.Query()
	if p.Query != "" {
		values.Set("query", p.Query)
	}
	if p.Locale != "" {
		values.Set("locale", string(p.Locale))
	}
	req.URL.RawQuery = values.Encode()
	return nil
}
