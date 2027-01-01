package school

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"

	"github.com/Life-USTC/client-core/passport"
	"github.com/Life-USTC/client-core/passport/portal"
	"github.com/Life-USTC/client-core/ustc"
	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/publicsuffix"
)

const authAttempts = 3

const schoolUserAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/136.0.0.0 Safari/537.36"

// LoginTarget describes one school service session required by a data request.
type LoginTarget struct {
	LoginURL      string
	ExpectedHost  string
	PostLoginURLs []string
}

func (c *Client) newJWClient(ctx context.Context) (*http.Client, error) {
	return c.newAuthenticatedClient(ctx, LoginTarget{
		LoginURL:      ustc.CASJWLoginURL,
		ExpectedHost:  "jw.ustc.edu.cn",
		PostLoginURLs: []string{"https://jw.ustc.edu.cn/home", "https://jw.ustc.edu.cn/for-std/course-table"},
	})
}

func (c *Client) newBlackboardClient(ctx context.Context) (*http.Client, error) {
	return c.newAuthenticatedClientForTargets(ctx, []LoginTarget{
		{
			LoginURL:      ustc.BlackboardNginxAuthLoginURL(ustc.BlackboardCalendarPageURL),
			ExpectedHost:  "www.bb.ustc.edu.cn",
			PostLoginURLs: []string{ustc.BlackboardCalendarPageURL},
		},
		{
			LoginURL:      ustc.CASBlackboardLoginURL,
			ExpectedHost:  "www.bb.ustc.edu.cn",
			PostLoginURLs: []string{ustc.BlackboardCalendarPageURL, ustc.BlackboardCalendarsURL},
		},
	})
}

// CatalogSession establishes an authenticated Catalog session for additional
// read-only queries. The caller owns the returned client and cookie jar.
func (c *Client) CatalogSession(ctx context.Context) (*http.Client, error) {
	return c.newCatalogClient(ctx)
}

func (c *Client) newCatalogClient(ctx context.Context) (*http.Client, error) {
	loginURL := ustc.CASCatalogLoginURL
	if c.creds.PortalToken != "" || c.creds.Identity != "" {
		loginURL = ustc.CASServiceLoginURL("https://catalog.ustc.edu.cn/ustc_cas_login?next=https://catalog.ustc.edu.cn/")
	}
	return c.newAuthenticatedClient(ctx, LoginTarget{
		LoginURL:      loginURL,
		ExpectedHost:  "catalog.ustc.edu.cn",
		PostLoginURLs: []string{"https://catalog.ustc.edu.cn/", "https://catalog.ustc.edu.cn/api/restricted"},
	})
}

func (c *Client) newAuthenticatedClient(ctx context.Context, target LoginTarget) (*http.Client, error) {
	return c.newAuthenticatedClientForTargets(ctx, []LoginTarget{target})
}

func (c *Client) newAuthenticatedClientForTargets(ctx context.Context, targets []LoginTarget) (*http.Client, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.creds.PortalToken != "" || c.creds.Identity != "" {
		client, err := c.newSchoolHTTPClient()
		if err != nil {
			return nil, err
		}
		if err = portal.Authenticate(ctx, client, c.creds.PortalToken, c.creds.Identity); err != nil {
			return nil, portalAuthenticationFailure(ctx, err)
		}
		for _, target := range targets {
			if err = authenticateTokenTarget(ctx, client, target); err != nil {
				if errors.Is(err, portal.ErrTransport) {
					return nil, requestFailure(ctx, serviceForHost(target.ExpectedHost), "establish portal session", err)
				}
				return nil, err
			}
		}
		return client, nil
	}
	if c.options.Authenticator != nil {
		return c.runAuthenticator(ctx, c.options.Authenticator, targets)
	}
	for attempt := 1; attempt <= authAttempts; attempt++ {
		client, err := c.openAuthenticatedClientForTargets(ctx, targets)
		if err == nil {
			return client, nil
		}
		if errors.Is(err, ustc.ErrCASOTPRequired) {
			if c.options.OTPAuthenticator != nil && strings.TrimSpace(c.creds.TOTP) != "" {
				client, err := c.runAuthenticator(ctx, c.options.OTPAuthenticator, targets)
				if err != nil {
					return nil, err
				}
				for _, target := range targets {
					if err := primeAuthenticatedSession(ctx, client, target); err != nil {
						return nil, err
					}
				}
				return client, nil
			}
			return nil, err
		}
		if errors.Is(err, ErrAccountDisabled) || errors.Is(err, ErrPermissionDenied) || errors.Is(err, ErrRateLimited) {
			return nil, err
		}
		if attempt == authAttempts {
			return nil, err
		}
		timer := time.NewTimer(time.Duration(attempt) * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
	return nil, fmt.Errorf("failed to authenticate")
}

func portalAuthenticationFailure(ctx context.Context, err error) error {
	status := 0
	if failure, ok := errors.AsType[*portal.Failure](err); ok {
		status = failure.StatusCode
	}
	const operation = "establish portal session"
	switch status {
	case http.StatusForbidden, http.StatusTooManyRequests, http.StatusRequestTimeout, http.StatusGatewayTimeout:
		classified := statusFailure(serviceCAS, operation, status)
		classified.matchCause = func(target error) bool { return errors.Is(err, target) }
		return classified
	}
	kind := ErrSchemaChanged
	switch {
	case errors.Is(err, portal.ErrIdentity):
		kind = ErrIdentityRequired
	case errors.Is(err, portal.ErrToken), errors.Is(err, portal.ErrSession), errors.Is(err, portal.ErrSwitch):
		kind = ErrSessionExpired
	case errors.Is(err, portal.ErrUpstream):
		kind = ErrUpstreamUnavailable
	case errors.Is(err, portal.ErrTransport), errors.Is(err, context.Canceled), isTimeout(err):
		return requestFailure(ctx, serviceCAS, operation, err)
	}
	classified := failureWithCause(serviceCAS, operation, kind, err)
	classified.StatusCode = status
	return classified
}

func (c *Client) runAuthenticator(ctx context.Context, authenticate Authenticator, targets []LoginTarget) (*http.Client, error) {
	client, err := authenticate(ctx, c.creds, targets)
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, fmt.Errorf("school authenticator returned no HTTP client")
	}
	return client, nil
}

func (c *Client) openAuthenticatedClientForTargets(ctx context.Context, targets []LoginTarget) (*http.Client, error) {
	client, err := c.newSchoolHTTPClient()
	if err != nil {
		return nil, err
	}
	for _, target := range targets {
		if err := authenticateClient(ctx, client, c.creds, target); err != nil {
			return nil, err
		}
	}
	return client, nil
}

func authenticateClient(ctx context.Context, client *http.Client, creds Credentials, target LoginTarget) error {
	loginPage, err := fetchCASLoginPage(ctx, client, target.LoginURL)
	if err != nil {
		if errors.Is(err, ustc.ErrCASAlreadyAuthenticated) {
			finalURL, parseErr := url.Parse(loginPage.URL)
			if parseErr != nil || !strings.EqualFold(finalURL.Host, target.ExpectedHost) {
				return fmt.Errorf("school login did not reach %s", target.ExpectedHost)
			}
			return primeAuthenticatedSession(ctx, client, target)
		}
		return err
	}

	formURL, err := url.Parse(loginPage.URL)
	if err != nil || !trustedCASURL(formURL) {
		return fmt.Errorf("school login returned a form outside USTC CAS")
	}
	form, err := ustc.CASLoginForm(loginPage, creds.Username, creds.Password)
	if err != nil {
		return schemaFailure(serviceCAS, "prepare login form", err)
	}

	finalURL, body, err := submitCASLogin(ctx, client, loginPage, form)
	if err != nil {
		return err
	}
	if err := ustc.CheckCASLoginResult(finalURL, body, target.ExpectedHost); err != nil {
		if challenge := classifyOTPChallenge(finalURL, body, errors.Is(err, ustc.ErrCASOTPRequired)); challenge != nil {
			return challenge
		}
		if errors.Is(err, ustc.ErrCASOTPRequired) {
			return fmt.Errorf("school login challenge was outside USTC CAS")
		}
		return failureWithCause(serviceForHost(target.ExpectedHost), "sign-in", ErrPermissionDenied, err)
	}
	if err := primeAuthenticatedSession(ctx, client, target); err != nil {
		return err
	}
	return nil
}

func (c *Client) newSchoolHTTPClient() (*http.Client, error) {
	jar, err := cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List})
	if err != nil {
		return nil, fmt.Errorf("create cookie jar: %w", err)
	}
	timeout := c.options.HTTPTimeout
	if timeout == 0 {
		timeout = time.Minute
	}
	return &http.Client{
		Jar:       jar,
		Timeout:   timeout,
		Transport: c.options.Transport,
	}, nil
}

func fetchCASLoginPage(ctx context.Context, client *http.Client, loginURL string) (ustc.CASLoginPage, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, loginURL, nil)
	if err != nil {
		return ustc.CASLoginPage{}, requestFailure(ctx, serviceCAS, "build login request", err)
	}
	req.Header.Set("User-Agent", schoolUserAgent)

	res, err := client.Do(req)
	if err != nil {
		return ustc.CASLoginPage{}, requestFailure(ctx, serviceCAS, "open login page", err)
	}
	defer func() { _ = res.Body.Close() }()
	if !completeStatus(res.StatusCode) {
		return ustc.CASLoginPage{}, statusFailure(serviceCAS, "open login page", res.StatusCode)
	}
	if err := jwRefusal(res); err != nil {
		return ustc.CASLoginPage{}, err
	}
	final := responseURL(res)
	if final == nil {
		return ustc.CASLoginPage{}, schemaFailure(serviceCAS, "decode login page", nil)
	}

	body, err := io.ReadAll(res.Body)
	if err != nil {
		return ustc.CASLoginPage{}, requestFailure(ctx, serviceCAS, "read login page", err)
	}

	page, err := ustc.ParseCASLoginPage(body, final)
	if err != nil {
		if challenge := classifyOTPChallenge(final, body, false); challenge != nil {
			return ustc.CASLoginPage{}, challenge
		}
		if !errors.Is(err, ustc.ErrCASAlreadyAuthenticated) {
			return ustc.CASLoginPage{}, schemaFailure(serviceCAS, "decode login page", err)
		}
	}
	return page, err
}

func trustedCASURL(u *url.URL) bool {
	return u != nil && u.Scheme == "https" && u.User == nil && (u.Port() == "" || u.Port() == "443") &&
		(strings.EqualFold(u.Hostname(), "id.ustc.edu.cn") || strings.EqualFold(u.Hostname(), "passport.ustc.edu.cn"))
}

func classifyOTPChallenge(u *url.URL, body []byte, legacyMarker bool) error {
	if !trustedCASURL(u) {
		return nil
	}
	document, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil
	}
	marker := document.Find(passport.BrowserControls().OTPInput).FilterFunction(func(_ int, input *goquery.Selection) bool {
		return input.Closest(`[hidden], [aria-hidden="true"], input[type=hidden]`).Length() == 0
	})
	if !legacyMarker && marker.Length() == 0 {
		return nil
	}
	var rejectedAccount bool
	document.Find(`.ant-form-item-explain-error, .alert-error, .alert-danger, .login-error, .error, [role=alert]`).EachWithBreak(func(_ int, node *goquery.Selection) bool {
		message := strings.Join(strings.Fields(node.Text()), " ")
		lower := strings.ToLower(message)
		for _, rejected := range []string{"wrong password", "invalid password", "incorrect password", "invalid credentials", "密码错误", "密码不正确", "用户名或密码"} {
			if strings.Contains(lower, rejected) {
				rejectedAccount = true
				return false
			}
		}
		return true
	})
	if rejectedAccount {
		return &Failure{Service: serviceCAS, Operation: "sign-in", Kind: ErrPermissionDenied}
	}
	return ustc.ErrCASOTPRequired
}

func submitCASLogin(ctx context.Context, client *http.Client, page ustc.CASLoginPage, form url.Values) (*url.URL, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, page.URL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, nil, requestFailure(ctx, serviceCAS, "build login request", err)
	}
	loginURL := req.URL

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", loginURL.Scheme+"://"+loginURL.Host)
	req.Header.Set("Referer", page.URL)
	req.Header.Set("User-Agent", schoolUserAgent)

	loginClient := *client
	loginClient.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if client.CheckRedirect != nil {
			if err := client.CheckRedirect(next, via); err != nil {
				return err
			}
		} else if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		// A service callback may change origin after dropping the form body.
		if next.Body != nil && (!trustedCASURL(next.URL) ||
			!strings.EqualFold(next.URL.Hostname(), loginURL.Hostname())) {
			return http.ErrUseLastResponse
		}
		return nil
	}
	res, err := loginClient.Do(req)
	if err != nil {
		return nil, nil, requestFailure(ctx, serviceCAS, "submit login form", err)
	}
	defer func() { _ = res.Body.Close() }()

	if completeStatus(res.StatusCode) {
		if err := jwRefusal(res); err != nil {
			return nil, nil, err
		}
	}
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, nil, requestFailure(ctx, serviceCAS, "read login response", err)
	}
	if !completeStatus(res.StatusCode) {
		return nil, nil, statusFailure(serviceCAS, "submit login form", res.StatusCode)
	}
	return responseURL(res), body, nil
}

func loginResponseError(res *http.Response, service string, target LoginTarget) error {
	// Blackboard first signs in to its proxy, then to the application. The
	// proxy can finish on its callback or hand off to the application login.
	// Neither result establishes calendar access. That needs the second
	// sign-in and a successful authenticated read.
	if service == serviceBlackboard && res.StatusCode == http.StatusOK &&
		target.LoginURL == ustc.BlackboardNginxAuthLoginURL(ustc.BlackboardCalendarPageURL) {
		u := responseURL(res)
		if u != nil && u.User == nil && u.Host == "www.bb.ustc.edu.cn" &&
			(u.Path == "/nginx_auth/login.php" || strings.TrimSuffix(u.Path, "/") == "/webapps/login") {
			return nil
		}
	}
	return schoolResponseError(res, service)
}

func primeAuthenticatedSession(ctx context.Context, client *http.Client, target LoginTarget) error {
	for _, rawURL := range target.PostLoginURLs {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return requestFailure(ctx, serviceSchool, "build session check request", err)
		}
		req.Header.Set("User-Agent", schoolUserAgent)
		service := serviceName(req.URL)

		res, err := client.Do(req)
		if err != nil {
			return requestFailure(ctx, service, "check authenticated session", err)
		}
		if err := loginResponseError(res, service, target); err != nil {
			_ = res.Body.Close()
			return err
		}
		if _, readErr := io.Copy(io.Discard, res.Body); readErr != nil {
			_ = res.Body.Close()
			return requestFailure(ctx, service, "read session check response", readErr)
		}
		_ = res.Body.Close()
	}
	return nil
}

func authenticateTokenTarget(ctx context.Context, client *http.Client, target LoginTarget) error {
	entry, err := url.Parse(target.LoginURL)
	if err != nil {
		return portal.ErrTransport
	}
	if (entry.Host == "passport.ustc.edu.cn" || entry.Host == "id.ustc.edu.cn") && entry.Query().Get("service") != "" {
		entry, _ = url.Parse(ustc.CASServiceLoginURL(entry.Query().Get("service")))
	}
	allowed := func(u *url.URL) bool {
		return portal.AllowedNavigation(u.String()) || (u.User == nil && u.Port() == "" && u.Host == target.ExpectedHost && strings.HasSuffix(u.Host, ".ustc.edu.cn") && (u.Scheme == "https" || (u.Scheme == "http" && u.Host == "www.bb.ustc.edu.cn")))
	}
	if !allowed(entry) {
		return portal.ErrTransport
	}
	c := *client
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		// YJS1 sometimes redirects its HTTPS landing page back to HTTP on
		// the same host. Keep this hop on TLS and let the jar select cookies.
		const yjs = "yjs1.ustc.edu.cn"
		if target.ExpectedHost == yjs && req.URL.Scheme == "http" && req.URL.Host == yjs &&
			req.URL.User == nil && len(via) > 0 && via[len(via)-1].URL.Scheme == "https" && via[len(via)-1].URL.Host == yjs {
			req.URL.Scheme = "https"
			req.Host = ""
			req.Header.Del("Cookie")
			req.Header.Del("Referer")
		}
		if req.URL.Host == "passport.ustc.edu.cn" && req.URL.Path == "/login" {
			req.URL.Host = "id.ustc.edu.cn"
			req.URL.Path = "/cas/login"
			req.Host = ""
			req.Header.Del("Cookie")
			req.Header.Del("Referer")
		}
		if len(via) >= 20 || (!allowed(req.URL)) {
			return portal.ErrTransport
		}
		return nil
	}
	endpoints := append([]string{entry.String()}, target.PostLoginURLs...)
	service := serviceForHost(target.ExpectedHost)
	for _, endpoint := range endpoints {
		parsed, err := url.Parse(endpoint)
		if err != nil || !allowed(parsed) {
			return portal.ErrTransport
		}
		req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
		if err != nil {
			return portal.ErrTransport
		}
		req.Header.Set("User-Agent", portal.UserAgent)
		response, err := c.Do(req)
		if err != nil {
			return requestFailure(ctx, service, "establish portal session", err)
		}
		err = loginResponseError(response, service, target)
		_ = response.Body.Close()
		if err != nil {
			return err
		}
		final := responseURL(response)
		if final == nil || final.Host != target.ExpectedHost {
			return &Failure{Service: service, Operation: "establish portal session", Kind: ErrSessionExpired}
		}
		if target.ExpectedHost == "jw.ustc.edu.cn" && strings.Contains(parsed.Path, "/course-table") {
			if _, err := jwStudentID(response); err != nil {
				return err
			}
		}
		if target.ExpectedHost == "catalog.ustc.edu.cn" {
			found := false
			for _, cookie := range c.Jar.Cookies(final) {
				if cookie.Name == "ustc_cas_auth" && cookie.Value != "" {
					found = true
				}
			}
			if !found {
				return &Failure{Service: service, Operation: "establish portal session", Kind: ErrSessionExpired}
			}
		}
	}
	return nil
}
