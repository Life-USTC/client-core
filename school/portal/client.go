// Package portal reads USTC mobile services with caller-provided or independent CAS sessions.
package portal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Life-USTC/client-core/school"
	"github.com/PuerkitoBio/goquery"
)

const maxResponse = 32 << 20 // One semester includes thousands of sections.

var (
	ErrInput     = errors.New("portal: invalid query")
	ErrSession   = errors.New("portal: service session required or access denied")
	ErrResponse  = errors.New("portal: unexpected service response")
	ErrTransport = errors.New("portal: request failed")
	ErrTooLarge  = errors.New("portal: response exceeds size limit")
)

// Client owns the session policy for its HTTP requests. Its fields are private
// so that they cannot be marshaled as part of a command result.
type Client struct {
	sessions   *serviceSessions
	academic   *school.Client
	httpClient http.Client
	token      string
	youngToken string
}

// NewClient copies the HTTP client configuration and shares its jar. The optional
// portal token is sent only to the portal origin, never to a linked service.
func NewClient(client *http.Client, token string) *Client {
	var hc http.Client
	if client != nil {
		hc = *client
	}
	if hc.Timeout == 0 {
		hc.Timeout = 30 * time.Second
	}
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{httpClient: hc, token: token}
}

// Empty denotes a query without parameters.
type Empty struct{}

// Page numbers start at one. Omitted values select the service defaults.
type Page struct {
	Page     int `json:"page,omitempty" jsonschema:"Page number starting at 1"`
	PageSize int `json:"pageSize,omitempty" jsonschema:"Number of results per page"`
}

func (p Page) values(defaultSize int) (url.Values, error) {
	if p.Page == 0 {
		p.Page = 1
	}
	if p.PageSize == 0 {
		p.PageSize = defaultSize
	}
	if p.Page < 1 {
		return nil, invalidInput("page")
	}
	if p.PageSize < 1 {
		return nil, invalidInput("pageSize")
	}
	return url.Values{"page": {strconv.Itoa(p.Page)}, "pageSize": {strconv.Itoa(p.PageSize)}}, nil
}

func invalidInput(field string) error { return fmt.Errorf("%w: %s", ErrInput, field) }

func (c *Client) get(ctx context.Context, host, path string, q url.Values, out any) error {
	return c.request(ctx, http.MethodGet, host, path, q, out)
}

func (c *Client) postForm(ctx context.Context, host, path string, q url.Values, out any) error {
	return c.request(ctx, http.MethodPost, host, path, q, out)
}

func requestError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return context.DeadlineExceeded
	}
	if errors.Is(err, context.Canceled) {
		return context.Canceled
	}
	return ErrTransport
}

// A temporary failure can occur at the CAS handoff or at the final service.
// Neither is a reason to discard a session or ask the caller to sign in again.
func transientStatus(status int) error {
	var kind error
	switch {
	case status == http.StatusTooManyRequests:
		kind = school.ErrRateLimited
	case status == http.StatusRequestTimeout || status == http.StatusGatewayTimeout:
		kind = context.DeadlineExceeded
	case status >= 500 && status < 600:
		kind = school.ErrUpstreamUnavailable
	default:
		return nil
	}
	return academicFailure{detail: &school.Failure{Service: "Portal", StatusCode: status, Kind: kind}, kind: ErrTransport}
}

// Only package-defined routes reach this transport. Never include upstream
// errors, redirect locations, HTML sign-in pages or query strings in diagnostics.
func (c *Client) fetch(ctx context.Context, method, host, path string, q url.Values, accept string) ([]byte, error) {
	if c == nil {
		return nil, invalidInput("client")
	}
	u := url.URL{Scheme: "https", Host: host, Path: path}
	var body io.Reader
	if method == http.MethodPost {
		body = strings.NewReader(q.Encode())
	} else {
		u.RawQuery = q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return nil, ErrTransport
	}
	req.Header.Set("Accept", accept)
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if host == homeHost && c.token != "" {
		if len(c.token) > 16384 || strings.ContainsAny(c.token, "\r\n") {
			return nil, ErrSession
		}
		req.Header.Set("Token", c.token)
	}
	if host == homeHost || host == servicesHost {
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
		req.Header.Set("Accept", "application/json, text/plain, */*")
		req.Header.Set("Referer", "https://"+host+path)
	}
	hc := c.httpClient
	youngToken := c.youngToken
	var active *serviceSession
	if c.needsSession(host) {
		active, err = c.sessionFor(ctx, host)
		if err != nil {
			return nil, err
		}
		hc.Jar = active.jar
		youngToken = active.youngToken
	}
	if host == youngHost && youngToken != "" {
		if len(youngToken) > 16384 || strings.ContainsAny(youngToken, "\r\n") {
			return nil, ErrSession
		}
		req.Header.Set("X-Access-Token", youngToken)
	}
	// Direct school sessions are opt-in. Only cookies for this request take precedence.
	if active == nil && host == teachingHost && c.academic != nil && (hc.Jar == nil || len(hc.Jar.Cookies(req.URL)) == 0) {
		service, err := c.academic.CatalogSession(ctx)
		if err != nil {
			return nil, academicError(ctx, err)
		}
		if service == nil {
			return nil, ErrSession
		}
		hc = *service
		hc.CheckRedirect = c.httpClient.CheckRedirect
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, requestError(ctx, err)
	}
	defer resp.Body.Close()
	reject := func() ([]byte, error) {
		if active != nil {
			c.sessions.hosts.CompareAndDelete(host, active)
		}
		return nil, ErrSession
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden || resp.StatusCode/100 == 3 {
		return reject()
	}
	if resp.StatusCode != http.StatusOK {
		// Young also reports an expired service token as HTTP 500.
		if host == youngHost && resp.StatusCode == http.StatusInternalServerError {
			var failure struct {
				Message string `json:"message"`
			}
			if json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&failure) == nil &&
				strings.Contains(strings.ToLower(failure.Message), "token") &&
				(strings.Contains(failure.Message, "失效") || strings.Contains(failure.Message, "过期")) {
				return reject()
			}
		}
		if err := transientStatus(resp.StatusCode); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("%w: HTTP %d", ErrResponse, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil {
		return nil, requestError(ctx, err)
	}
	if len(data) > maxResponse {
		return nil, ErrTooLarge
	}
	data = bytes.TrimSpace(data)
	if accept == "application/json" && bytes.HasPrefix(data, []byte("<")) {
		return reject()
	}
	if host == homeHost || host == servicesHost {
		var status struct {
			Code int `json:"e"`
		}
		if json.Unmarshal(data, &status) == nil && ((host == homeHost && (status.Code == 10042 || status.Code == 10043)) ||
			(host == servicesHost && status.Code == 10013)) {
			return reject()
		}
	}
	return data, nil
}

func (c *Client) document(ctx context.Context, host, path string) (*goquery.Document, error) {
	data, err := c.fetch(ctx, http.MethodGet, host, path, nil, "text/html")
	if err != nil {
		return nil, err
	}
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(data))
	if err != nil {
		return nil, ErrResponse
	}
	return doc, nil
}

func (c *Client) request(ctx context.Context, method, host, path string, q url.Values, out any) error {
	data, err := c.fetch(ctx, method, host, path, q, "application/json")
	if err != nil {
		return err
	}
	if bytes.Equal(data, []byte("null")) || json.Unmarshal(data, out) != nil {
		return ErrResponse
	}
	return nil
}

type envelope[T any] struct {
	Code *int `json:"e"`
	Data *T   `json:"d"`
}

func getData[T any](ctx context.Context, c *Client, host, path string, q url.Values) (T, error) {
	return readData[T](ctx, c, http.MethodGet, host, path, q)
}

func postData[T any](ctx context.Context, c *Client, host, path string, q url.Values) (T, error) {
	return readData[T](ctx, c, http.MethodPost, host, path, q)
}

func readData[T any](ctx context.Context, c *Client, method, host, path string, q url.Values) (T, error) {
	var result envelope[T]
	var zero T
	if err := c.request(ctx, method, host, path, q, &result); err != nil {
		return zero, err
	}
	if result.Code == nil || *result.Code != 0 || result.Data == nil {
		return zero, ErrResponse
	}
	return *result.Data, nil
}
