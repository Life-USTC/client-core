// Package server implements access to the Life@USTC Server.
package server

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/Life-USTC/client-core/server/openapi"
)

// NewRESTClient binds the Server contract to a client supplied by the caller.
// The caller can supply a transport for its credentials, limits and tests.
func NewRESTClient(baseURL string, client *http.Client, editors ...openapi.RequestEditorFn) *openapi.Client {
	if client == nil {
		client = http.DefaultClient
	}
	return &openapi.Client{
		Server:         strings.TrimRight(baseURL, "/") + "/",
		Client:         client,
		RequestEditors: editors,
	}
}

// Do sends a Server request with the caller's context, body and headers.
// It leaves response status handling and reading the body to the caller.
func Do(ctx context.Context, client *http.Client, method, target string, body io.Reader, headers http.Header) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, err
	}
	if headers != nil {
		request.Header = headers.Clone()
	}
	if client == nil {
		client = http.DefaultClient
	}
	return client.Do(request)
}

// PostOAuthForm sends a token or device-authorization request. It preserves
// multiple resource parameters and any client headers, such as User-Agent.
func PostOAuthForm(ctx context.Context, client *http.Client, endpoint string, values url.Values, headers http.Header) (*http.Response, error) {
	formHeaders := headers.Clone()
	if formHeaders == nil {
		formHeaders = make(http.Header)
	}
	formHeaders.Set("Content-Type", "application/x-www-form-urlencoded")
	return Do(ctx, client, http.MethodPost, endpoint, strings.NewReader(values.Encode()), formHeaders)
}
