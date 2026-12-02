package school

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"

	"github.com/Life-USTC/client-core/ustc"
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

func (c *Client) newCatalogClient(ctx context.Context) (*http.Client, error) {
	return c.newAuthenticatedClient(ctx, LoginTarget{
		LoginURL:      ustc.CASCatalogLoginURL,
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
	if c.options.Authenticator != nil {
		client, err := c.options.Authenticator(ctx, c.creds, targets)
		if err != nil {
			return nil, err
		}
		if client == nil {
			return nil, fmt.Errorf("school authenticator returned no HTTP client")
		}
		return client, nil
	}
	for attempt := 1; attempt <= authAttempts; attempt++ {
		client, err := c.openAuthenticatedClientForTargets(ctx, targets)
		if err == nil {
			return client, nil
		}
		if attempt == authAttempts || errors.Is(err, ustc.ErrCASOTPRequired) {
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
			return primeAuthenticatedSession(ctx, client, target.PostLoginURLs)
		}
		return err
	}

	formURL, err := url.Parse(loginPage.URL)
	if err != nil || formURL.Scheme != "https" || formURL.User != nil ||
		(!strings.EqualFold(formURL.Host, "id.ustc.edu.cn") && !strings.EqualFold(formURL.Host, "passport.ustc.edu.cn")) {
		return fmt.Errorf("school login returned a form outside USTC CAS")
	}
	form, err := ustc.CASLoginForm(loginPage, creds.Username, creds.Password)
	if err != nil {
		return err
	}

	finalURL, body, err := submitCASLogin(ctx, client, loginPage, form)
	if err != nil {
		return err
	}
	if err := ustc.CheckCASLoginResult(finalURL, body, target.ExpectedHost); err != nil {
		return err
	}
	if err := primeAuthenticatedSession(ctx, client, target.PostLoginURLs); err != nil {
		return err
	}
	return nil
}

func (c *Client) newSchoolHTTPClient() (*http.Client, error) {
	jar, err := cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List})
	if err != nil {
		return nil, fmt.Errorf("create cookie jar: %w", err)
	}
	return &http.Client{
		Jar:       jar,
		Timeout:   60 * time.Second,
		Transport: c.options.Transport,
	}, nil
}

func fetchCASLoginPage(ctx context.Context, client *http.Client, loginURL string) (ustc.CASLoginPage, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, loginURL, nil)
	if err != nil {
		return ustc.CASLoginPage{}, err
	}
	req.Header.Set("User-Agent", schoolUserAgent)

	res, err := client.Do(req)
	if err != nil {
		return ustc.CASLoginPage{}, fmt.Errorf("open login page: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode >= 300 {
		return ustc.CASLoginPage{}, responseError(res)
	}

	body, err := io.ReadAll(res.Body)
	if err != nil {
		return ustc.CASLoginPage{}, fmt.Errorf("read login page: %w", err)
	}

	return ustc.ParseCASLoginPage(body, res.Request.URL)
}

func submitCASLogin(ctx context.Context, client *http.Client, page ustc.CASLoginPage, form url.Values) (*url.URL, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, page.URL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, nil, err
	}
	loginURL, err := url.Parse(page.URL)
	if err != nil {
		return nil, nil, fmt.Errorf("parse login url: %w", err)
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", loginURL.Scheme+"://"+loginURL.Host)
	req.Header.Set("Referer", page.URL)
	req.Header.Set("User-Agent", schoolUserAgent)

	res, err := client.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("submit login form: %w", err)
	}
	defer func() { _ = res.Body.Close() }()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, nil, fmt.Errorf("read login response: %w", err)
	}
	if res.StatusCode >= 300 {
		return nil, nil, fmt.Errorf("submit login form returned %s", res.Status)
	}
	return res.Request.URL, body, nil
}

func primeAuthenticatedSession(ctx context.Context, client *http.Client, urls []string) error {
	for _, rawURL := range urls {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", schoolUserAgent)

		res, err := client.Do(req)
		if err != nil {
			return fmt.Errorf("prime authenticated session with %s: %w", rawURL, err)
		}
		if res.StatusCode >= 300 {
			err = responseError(res)
			_ = res.Body.Close()
			return err
		}
		if _, readErr := io.Copy(io.Discard, res.Body); readErr != nil {
			_ = res.Body.Close()
			return fmt.Errorf("read %s: %w", rawURL, readErr)
		}
		_ = res.Body.Close()
	}
	return nil
}
