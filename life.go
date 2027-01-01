// Package life provides typed clients for Life@USTC and USTC campus services.
package life

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Life-USTC/client-core/server"
	"github.com/Life-USTC/client-core/server/openapi"
)

// Options configures a Life@USTC Server client. BaseURL must be an absolute
// HTTP or HTTPS URL. HTTPClient is copied, and its transport and jar are
// shared. An omitted HTTPClient uses a 30-second timeout.
type Options struct {
	BaseURL    string
	HTTPClient *http.Client

	// Token and Refresh authorize private requests. Refresh requires an
	// initial token. The caller obtains credentials and persists updates.
	Token   *server.BearerToken
	Refresh func(context.Context) (*server.BearerToken, error)

	// ReadPolicy optionally limits concurrency and retries safe reads.
	ReadPolicy *server.ReadPolicy
}

// Client groups common operations. Catalog requests use the supplied HTTP
// transport without the optional BearerToken, so public reads do not refresh
// it. The other services and REST use the authenticated transport.
type Client struct {
	Account   AccountService
	Catalog   CatalogService
	Workspace WorkspaceService

	rest *openapi.Client
}

// NewClient prepares the Life@USTC client without making requests.
func NewClient(opts Options) (*Client, error) {
	if !validBaseURL(opts.BaseURL) {
		return nil, errors.New("invalid Life@USTC base URL")
	}
	if opts.Token != nil && strings.TrimSpace(opts.Token.Value) == "" {
		return nil, errors.New("Life@USTC access token is empty")
	}
	if opts.Refresh != nil && opts.Token == nil {
		return nil, errors.New("Life@USTC refresh requires an initial access token")
	}
	publicHTTP := http.Client{Timeout: 30 * time.Second}
	if opts.HTTPClient != nil {
		publicHTTP = *opts.HTTPClient
	}
	if opts.ReadPolicy != nil {
		transport, err := server.NewReadTransport(publicHTTP.Transport, *opts.ReadPolicy)
		if err != nil {
			return nil, err
		}
		publicHTTP.Transport = transport
	}
	public := server.NewRESTClient(opts.BaseURL, &publicHTTP)
	rest := public
	if opts.Token != nil {
		privateHTTP := publicHTTP
		initial := *opts.Token
		transport, err := server.NewBearerTransport(opts.BaseURL, publicHTTP.Transport, &initial, opts.Refresh)
		if err != nil {
			return nil, err
		}
		privateHTTP.Transport = transport
		rest = server.NewRESTClient(opts.BaseURL, &privateHTTP)
	}
	return &Client{
		Account:   AccountService{rest: rest},
		Catalog:   CatalogService{rest: public, Courses: CourseService{rest: public}},
		Workspace: WorkspaceService{rest: rest, Todos: TodoService{rest: rest}},
		rest:      rest,
	}, nil
}

func validBaseURL(value string) bool {
	base, err := url.Parse(value)
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") ||
		base.Hostname() == "" || base.User != nil || base.ForceQuery ||
		base.RawQuery != "" || strings.Contains(value, "#") || strings.HasSuffix(base.Host, ":") {
		return false
	}
	if port := base.Port(); port != "" {
		number, err := strconv.ParseUint(port, 10, 16)
		return err == nil && number != 0
	}
	return true
}

// REST returns the underlying OpenAPI client for operations outside the
// high-level API. Configure request editors before sharing it with other goroutines.
func (c *Client) REST() *openapi.Client { return c.rest }

// AccountService reads the user's Life@USTC profile.
type AccountService struct{ rest *openapi.Client }

// Profile returns the account profile for the current authorization.
func (s AccountService) Profile(ctx context.Context) (*openapi.MeResponseSchema, error) {
	profile, err := readModel[openapi.MeResponseSchema](s.rest.AccountProfileGet(ctx))
	if err != nil {
		return nil, err
	}
	if profile.Id == "" {
		return nil, ErrInvalidResponse
	}
	return profile, nil
}
