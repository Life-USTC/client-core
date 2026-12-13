package openapi

import (
	"context"
	"errors"
	"net/http"
)

// GetMetadataParams adds optional filters without changing GetMetadata's
// variadic signature. A nil Locale preserves the existing query.
type GetMetadataParams struct {
	Locale *GetMetadataParamsLocale
}

// GetMetadataParamsLocale selects the language of public filter labels.
type GetMetadataParamsLocale string

func (l GetMetadataParamsLocale) Valid() bool {
	return l == "zh-cn" || l == "en-us"
}

// Edit applies the locale to a generated metadata request.
//
//	locale := openapi.GetMetadataParamsLocale("en-us")
//	params := openapi.GetMetadataParams{Locale: &locale}
//	resp, err := client.GetMetadata(ctx, params.Edit)
func (p GetMetadataParams) Edit(_ context.Context, req *http.Request) error {
	if p.Locale == nil {
		return nil
	}
	if !p.Locale.Valid() {
		return errors.New("metadata locale must be zh-cn or en-us")
	}
	query := req.URL.Query()
	query.Set("locale", string(*p.Locale))
	req.URL.RawQuery = query.Encode()
	return nil
}
