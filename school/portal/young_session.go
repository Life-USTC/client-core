package portal

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	login "github.com/Life-USTC/client-core/passport/portal"
	"github.com/Life-USTC/client-core/school/collector"
)

const maxYoungSessionResponse = 1 << 20

// youngSession starts a Young service session from the caller's CAS session.
func youngSession(ctx context.Context, hc *http.Client) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if hc == nil || hc.Jar == nil {
		return "", ErrSession
	}

	entry, err := collector.Build("young.sso", nil)
	if err != nil {
		return "", ErrResponse
	}
	req, err := http.NewRequestWithContext(ctx, entry.Method, entry.URL, nil)
	if err != nil {
		return "", ErrResponse
	}
	service, err := url.Parse(req.URL.Query().Get("service"))
	if err != nil || !collector.ServiceRedirectAllowed(youngHost, entry.URL) || service.Host != youngHost {
		return "", ErrResponse
	}
	normalizeCASLogin(req)
	req.Header.Set("User-Agent", login.UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml")

	client := *hc
	client.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if len(via) >= 10 || strings.EqualFold(via[len(via)-1].URL.Host, youngHost) ||
			!collector.ServiceRedirectAllowed(youngHost, next.URL.String()) {
			return http.ErrUseLastResponse
		}
		if strings.EqualFold(next.URL.Host, youngHost) && next.URL.EscapedPath() != service.EscapedPath() {
			return http.ErrUseLastResponse
		}
		normalizeCASLogin(next)
		next.Header.Del("Referer")
		return nil
	}

	res, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("Young CAS navigation: %w", requestError(ctx, err))
	}
	_ = res.Body.Close()
	if err := transientStatus(res.StatusCode); err != nil {
		return "", err
	}
	if res.StatusCode != http.StatusOK || res.Request == nil || res.Request.URL == nil {
		return "", fmt.Errorf("Young CAS callback: %w", ErrSession)
	}
	args, err := json.Marshal(struct {
		CallbackURL string `json:"callback_url"`
	}{res.Request.URL.String()})
	if err != nil {
		return "", ErrResponse
	}
	exchange, err := collector.Build("young.session_exchange", args)
	if err != nil {
		return "", fmt.Errorf("Young CAS callback: %w", ErrSession)
	}

	req, err = http.NewRequestWithContext(ctx, exchange.Method, exchange.URL, nil)
	if err != nil {
		return "", ErrResponse
	}
	for name, value := range exchange.Headers {
		req.Header.Set(name, value)
	}
	req.Header.Set("User-Agent", login.UserAgent)
	// The exchange uses a single-use CAS ticket. Submit it once to Young.
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	res, err = client.Do(req)
	if err != nil {
		return "", fmt.Errorf("Young session exchange: %w", requestError(ctx, err))
	}
	defer res.Body.Close()
	if err := transientStatus(res.StatusCode); err != nil {
		return "", err
	}
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Young session exchange: %w", ErrSession)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxYoungSessionResponse+1))
	if err != nil {
		return "", fmt.Errorf("Young session response: %w", requestError(ctx, err))
	}
	if len(body) > maxYoungSessionResponse {
		return "", ErrTooLarge
	}
	args, err = json.Marshal(struct {
		Payload json.RawMessage `json:"payload"`
	}{body})
	if err != nil {
		return "", fmt.Errorf("Young session payload: %w", ErrResponse)
	}
	value, err := collector.Decide("young.session_token", args)
	token, ok := value.(string)
	if err != nil || !ok || len(token) > 16384 {
		return "", fmt.Errorf("Young session token: %w", ErrSession)
	}
	return token, nil
}
