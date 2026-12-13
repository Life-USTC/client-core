package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/oauth2"
)

// OAuthPublicGrantConfig holds the advertised endpoints and the application
// choices for a public OAuth client. Pass either an authorization endpoint and
// redirect URI, or a device authorization endpoint, as appropriate.
type OAuthPublicGrantConfig struct {
	AuthorizationEndpoint       string
	DeviceAuthorizationEndpoint string
	TokenEndpoint               string
	ClientID                    string
	RedirectURI                 string
	Scopes                      []string
	Resource                    string
}

// OAuthPublicGrant runs authorization-code and device grants using the
// application-supplied HTTP transport. Browser and credential storage are
// managed by the application.
type OAuthPublicGrant struct {
	client   *http.Client
	config   oauth2.Config
	resource string
}

// NewOAuthPublicGrant configures a public OAuth client using advertised URLs.
func NewOAuthPublicGrant(client *http.Client, settings OAuthPublicGrantConfig) *OAuthPublicGrant {
	return &OAuthPublicGrant{
		client: client,
		config: oauth2.Config{
			ClientID:    settings.ClientID,
			RedirectURL: settings.RedirectURI,
			Scopes:      append([]string(nil), settings.Scopes...),
			Endpoint: oauth2.Endpoint{
				AuthURL:       settings.AuthorizationEndpoint,
				DeviceAuthURL: settings.DeviceAuthorizationEndpoint,
				TokenURL:      settings.TokenEndpoint,
				// Public clients use client_id without a secret. Probing another
				// style on a rejection can turn access_denied into slow_down.
				AuthStyle: oauth2.AuthStyleInParams,
			},
		},
		resource: settings.Resource,
	}
}

// AuthorizationURL begins a fresh browser sign-in using a PKCE S256 challenge.
func (g *OAuthPublicGrant) AuthorizationURL(state, challenge string) string {
	return g.config.AuthCodeURL(state,
		oauth2.SetAuthURLParam("code_challenge", challenge),
		oauth2.SetAuthURLParam("code_challenge_method", "S256"),
		oauth2.SetAuthURLParam("prompt", "login"),
	)
}

// ExchangeCode completes the browser grant after the redirect is accepted.
func (g *OAuthPublicGrant) ExchangeCode(ctx context.Context, code, verifier string) (*oauth2.Token, error) {
	return g.config.Exchange(g.withClient(ctx), code,
		oauth2.VerifierOption(verifier),
		oauth2.SetAuthURLParam("resource", g.resource),
	)
}

// RequestDeviceCode starts a device grant and returns the user-facing code.
func (g *OAuthPublicGrant) RequestDeviceCode(ctx context.Context) (*oauth2.DeviceAuthResponse, error) {
	device, err := g.config.DeviceAuth(g.withClient(ctx), oauth2.SetAuthURLParam("resource", g.resource))
	if err != nil {
		return nil, err
	}
	if _, err := OAuthDeviceAuthorizationLifetime(device, time.Now()); err != nil {
		return nil, err
	}
	return device, nil
}

// PollDeviceToken follows the device grant polling interval and expiry until
// the user approves, rejects, or the context is canceled.
func (g *OAuthPublicGrant) PollDeviceToken(ctx context.Context, device *oauth2.DeviceAuthResponse) (*oauth2.Token, error) {
	return g.config.DeviceAccessToken(g.withClient(ctx), device, oauth2.SetAuthURLParam("resource", g.resource))
}

func (g *OAuthPublicGrant) withClient(ctx context.Context) context.Context {
	if g.client == nil {
		return ctx
	}
	return context.WithValue(ctx, oauth2.HTTPClient, g.client)
}

// OAuthAuthorizationCodeForm creates a token grant for a public client whose
// native transport sends the form directly.
func OAuthAuthorizationCodeForm(clientID, redirectURI, code, verifier string) url.Values {
	return url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {clientID},
		"redirect_uri":  {redirectURI},
		"code":          {code},
		"code_verifier": {verifier},
	}
}

// OAuthNativeCodeRegistration describes a public native authorization-code
// client that uses a caller-supplied redirect URI.
func OAuthNativeCodeRegistration(clientName, redirectURI string, scopes []string) OAuthClientRegistration {
	registration := oauthNativeRegistration(clientName, "authorization_code", scopes)
	registration.RedirectURIs = []string{redirectURI}
	registration.ResponseTypes = []string{"code"}
	return registration
}

// OAuthNativeDeviceRegistration describes a public native device client.
func OAuthNativeDeviceRegistration(clientName string, scopes []string) OAuthClientRegistration {
	return oauthNativeRegistration(clientName, "urn:ietf:params:oauth:grant-type:device_code", scopes)
}

func oauthNativeRegistration(clientName, grantType string, scopes []string) OAuthClientRegistration {
	return OAuthClientRegistration{
		ClientName:              clientName,
		ApplicationType:         "native",
		TokenEndpointAuthMethod: "none",
		GrantTypes:              []string{grantType, "refresh_token"},
		Scope:                   strings.Join(scopes, " "),
	}
}

// OAuthResourceFromMetadata uses the advertised issuer as the grant resource
// and falls back to the configured Server URL.
func OAuthResourceFromMetadata(baseURL string, metadata map[string]any) string {
	issuer, _ := metadata["issuer"].(string)
	if issuer = strings.TrimRight(strings.TrimSpace(issuer), "/"); issuer != "" {
		return issuer
	}
	return strings.TrimRight(baseURL, "/")
}

// OAuthScopesFromMetadata verifies that the Server advertises the scopes the
// calling application requests and returns them in the application's order.
func OAuthScopesFromMetadata(metadata map[string]any, requested []string) ([]string, error) {
	rawScopes, ok := metadata["scopes_supported"].([]any)
	if !ok || len(rawScopes) == 0 {
		return nil, errors.New("server OAuth metadata does not advertise scopes_supported")
	}
	seen := make(map[string]struct{}, len(rawScopes))
	for _, rawScope := range rawScopes {
		scope, ok := rawScope.(string)
		if scope = strings.TrimSpace(scope); !ok || scope == "" {
			return nil, errors.New("server OAuth metadata contains an invalid supported scope")
		}
		seen[scope] = struct{}{}
	}
	for _, scope := range requested {
		if _, supported := seen[scope]; !supported {
			return nil, fmt.Errorf("server OAuth metadata does not advertise required scope %q", scope)
		}
	}
	return append([]string(nil), requested...), nil
}
