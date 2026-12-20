package openapi

import (
	"context"
	"net/http"
)

// FavoritesMediaType adds organizers to the six original saved-item types.
const FavoritesMediaType = "application/vnd.life-ustc.favorites+json"

// AcceptFavorites opts a saved-item request into the expanded representation.
// Older servers may return the original JSON response instead.
//
//	resp, err := client.ListSavedItems(ctx, params, openapi.AcceptFavorites)
func AcceptFavorites(_ context.Context, request *http.Request) error {
	request.Header.Set("Accept", FavoritesMediaType+", application/json;q=0.9")
	return nil
}
