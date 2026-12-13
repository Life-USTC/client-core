package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/oauth2"
)

// ErrOAuthMetadataUnavailable distinguishes transport and HTTP failures from
// an invalid successful response. A caller can use it for a stale cache policy.
var ErrOAuthMetadataUnavailable = errors.New("OAuth metadata unavailable")

// DiscoverOAuthMetadata reads the OAuth authorization server metadata using
// the server's supported well-known routes, in order.
func DiscoverOAuthMetadata[T any](ctx context.Context, client *http.Client, baseURL string) (T, error) {
	return discoverOAuthMetadata[T](ctx, client, baseURL, false)
}

// DiscoverOAuthMetadataWithFallback also tries the next route when a server
// returns an invalid successful payload. Clients without a stale metadata
// cache can use this to preserve compatibility with older deployments.
func DiscoverOAuthMetadataWithFallback[T any](ctx context.Context, client *http.Client, baseURL string) (T, error) {
	return discoverOAuthMetadata[T](ctx, client, baseURL, true)
}

func discoverOAuthMetadata[T any](ctx context.Context, client *http.Client, baseURL string, skipInvalid bool) (T, error) {
	var empty T
	var lastErr error
	for _, path := range []string{
		"/.well-known/oauth-authorization-server/api/auth",
		"/api/auth/.well-known/openid-configuration",
		"/.well-known/oauth-authorization-server",
		"/.well-known/openid-configuration",
	} {
		if err := ctx.Err(); err != nil {
			return empty, err
		}
		resp, err := Do(ctx, client, http.MethodGet, strings.TrimRight(baseURL, "/")+path, nil, nil)
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode == http.StatusOK {
			var result T
			err := json.NewDecoder(resp.Body).Decode(&result)
			_ = resp.Body.Close()
			if err == nil || !skipInvalid {
				return result, err
			}
			lastErr = fmt.Errorf("%s: decode metadata: %w", path, err)
			continue
		}
		lastErr = fmt.Errorf("%s returned HTTP %d", path, resp.StatusCode)
		_ = resp.Body.Close()
	}
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	return empty, fmt.Errorf("%w: %v", ErrOAuthMetadataUnavailable, lastErr)
}

// OAuthClientRegistration describes a public dynamic client registration.
type OAuthClientRegistration struct {
	ClientName              string   `json:"client_name"`
	ApplicationType         string   `json:"application_type,omitempty"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
	GrantTypes              []string `json:"grant_types"`
	Scope                   string   `json:"scope"`
	RedirectURIs            []string `json:"redirect_uris,omitempty"`
	ResponseTypes           []string `json:"response_types,omitempty"`
}

// RegisterOAuthClient registers a public client with the advertised endpoint.
func RegisterOAuthClient[T any](ctx context.Context, client *http.Client, endpoint string, registration OAuthClientRegistration) (T, error) {
	var result T
	data, err := json.Marshal(registration)
	if err != nil {
		return result, err
	}
	resp, err := Do(ctx, client, http.MethodPost, endpoint, bytes.NewReader(data), http.Header{"Content-Type": {"application/json"}})
	if err != nil {
		return result, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return result, fmt.Errorf("client registration failed (HTTP %d)", resp.StatusCode)
	}
	err = json.NewDecoder(resp.Body).Decode(&result)
	return result, err
}

// OAuthRefreshForm creates a refresh grant while preserving repeated resources.
func OAuthRefreshForm(clientID, refreshToken, scope string, resources []string) url.Values {
	form := url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {clientID},
		"refresh_token": {refreshToken},
	}
	if scope = strings.TrimSpace(scope); scope != "" {
		form.Set("scope", scope)
	}
	addOAuthResources(form, resources)
	return form
}

// OAuthDeviceAuthorization requests a device code for a client.
func OAuthDeviceAuthorization(ctx context.Context, client *http.Client, endpoint, clientID, scope string, resources []string) (*oauth2.DeviceAuthResponse, error) {
	form := url.Values{"client_id": {clientID}, "scope": {scope}}
	addOAuthResources(form, resources)
	start := time.Now()
	body, status, err := requestOAuthForm(ctx, client, endpoint, form)
	if err != nil {
		return nil, err
	}
	var authorization oauth2.DeviceAuthResponse
	if err := json.Unmarshal(body, &authorization); err != nil {
		return nil, fmt.Errorf("device authorization returned %d with invalid JSON", status)
	}
	// Match oauth2.Config.DeviceAuth. The decoder anchors expires_in at
	// decode time, so account for time spent waiting for the response.
	if !authorization.Expiry.IsZero() {
		authorization.Expiry = authorization.Expiry.Add(-time.Since(start))
	}
	return &authorization, nil
}

// OAuthDeviceToken requests a token once. The client chooses whether and when to poll.
func OAuthDeviceToken(ctx context.Context, client *http.Client, endpoint, clientID, deviceCode string, resources []string, now func() time.Time) (*oauth2.Token, error) {
	form := url.Values{
		"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
		"client_id":   {clientID},
		"device_code": {deviceCode},
	}
	addOAuthResources(form, resources)
	return OAuthTokenRequest(ctx, client, endpoint, form, now)
}

func addOAuthResources(form url.Values, resources []string) {
	for _, resource := range resources {
		if resource = strings.TrimSpace(resource); resource != "" {
			form.Add("resource", resource)
		}
	}
}

// OAuthTokenRequest sends a token grant and decodes the response.
func OAuthTokenRequest(ctx context.Context, client *http.Client, endpoint string, form url.Values, now func() time.Time) (*oauth2.Token, error) {
	body, status, err := requestOAuthForm(ctx, client, endpoint, form)
	if err != nil {
		return nil, err
	}
	token, err := DecodeOAuthToken(body, now)
	if err != nil {
		return nil, fmt.Errorf("token response returned %d with invalid JSON", status)
	}
	return token, nil
}

// DecodeOAuthToken retains response extensions such as scope and id_token.
func DecodeOAuthToken(body []byte, now func() time.Time) (*oauth2.Token, error) {
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	accessToken, _ := raw["access_token"].(string)
	tokenType, _ := raw["token_type"].(string)
	refreshToken, _ := raw["refresh_token"].(string)
	lifetime := oauthTokenLifetime(raw["expires_in"])
	token := &oauth2.Token{
		AccessToken:  strings.TrimSpace(accessToken),
		TokenType:    strings.TrimSpace(tokenType),
		RefreshToken: strings.TrimSpace(refreshToken),
		ExpiresIn:    lifetime,
	}
	if lifetime > 0 {
		if now == nil {
			now = time.Now
		}
		token.Expiry = now().Add(time.Duration(lifetime) * time.Second)
	}
	return token.WithExtra(raw), nil
}

func oauthTokenLifetime(value any) int64 {
	var seconds int64
	switch value := value.(type) {
	case float64:
		if value != math.Trunc(value) || value < 1 || value > float64(math.MaxInt64/int64(time.Second)) {
			return 0
		}
		seconds = int64(value)
	case string:
		var err error
		seconds, err = strconv.ParseInt(strings.TrimSpace(value), 10, 64)
		if err != nil {
			return 0
		}
	}
	if seconds < 1 || seconds > math.MaxInt64/int64(time.Second) {
		return 0
	}
	return seconds
}

func requestOAuthForm(ctx context.Context, client *http.Client, endpoint string, form url.Values) ([]byte, int, error) {
	resp, err := PostOAuthForm(ctx, client, endpoint, form, http.Header{"Accept": {"application/json"}})
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var payload struct {
			Code        string `json:"error"`
			Description string `json:"error_description"`
			URI         string `json:"error_uri"`
		}
		_ = json.Unmarshal(body, &payload)
		return nil, resp.StatusCode, &oauth2.RetrieveError{
			Response:         resp,
			Body:             body,
			ErrorCode:        payload.Code,
			ErrorDescription: payload.Description,
			ErrorURI:         payload.URI,
		}
	}
	return body, resp.StatusCode, nil
}
