package portal

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"time"

	login "github.com/Life-USTC/client-core/passport/portal"
	"github.com/Life-USTC/client-core/school"
	"golang.org/x/net/publicsuffix"
)

// NewSessionClient connects an already issued portal session to the typed
// operations using its current academic role. If discovery cannot identify
// that role, callers receive the choices and login.ErrIdentity. To choose a
// different role explicitly, use NewAuthenticatedClient.
func NewSessionClient(ctx context.Context, hc *http.Client, session login.Session) (*Client, login.IdentityInfo, error) {
	var transport http.RoundTripper
	if hc != nil {
		transport = hc.Transport
		if hc.Timeout > 0 {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, hc.Timeout)
			defer cancel()
		}
	}
	info, err := login.InspectIdentity(ctx, transport, session.PortalToken)
	if err != nil {
		return nil, login.IdentityInfo{}, err
	}
	if info.Current == "" {
		return nil, info, login.ErrIdentity
	}
	client, err := NewAuthenticatedClient(hc, session.PortalToken, info.Current)
	return client, info, err
}

// NewAuthenticatedClient starts with no cookies. It uses the supplied transport
// and timeout, but never imports or modifies the caller's jar. Each service
// signs in on first use. Public data sources do not trigger CAS.
func NewAuthenticatedClient(hc *http.Client, token, identity string) (*Client, error) {
	if _, err := login.EntryURL(token); err != nil {
		return nil, err
	}
	if _, err := login.Category(identity); err != nil {
		return nil, err
	}
	c := NewClient(hc, "")
	c.httpClient.Jar = nil
	creds := school.Credentials{PortalToken: token, Identity: identity}
	// Authentication follows multiple redirects. Match the school CAS timeout
	// unless the caller supplied a different timeout for its HTTP client.
	timeout := time.Minute
	if hc != nil && hc.Timeout != 0 {
		timeout = hc.Timeout
	}
	c.academic = school.NewClientWithOptions(creds, school.Program(identity), school.Options{
		Transport:   c.httpClient.Transport,
		HTTPTimeout: timeout,
	})
	c.sessions = &serviceSessions{token: token, identity: identity, timeout: timeout}
	return c, nil
}

type serviceSessions struct {
	token, identity string
	timeout         time.Duration
	hosts           sync.Map // host -> *serviceSession
}

type serviceSession struct {
	ready      chan struct{}
	jar        http.CookieJar
	youngToken string
	err        error
}

// Share a single login among concurrent readers of the same host. A failure
// never poisons later queries and a waiting caller can cancel independently.
func (c *Client) sessionFor(ctx context.Context, host string) (*serviceSession, error) {
	s := &serviceSession{ready: make(chan struct{})}
	if value, loaded := c.sessions.hosts.LoadOrStore(host, s); loaded {
		current := value.(*serviceSession)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-current.ready:
			return current, current.err
		}
	}
	s.err = c.signIn(ctx, host, s)
	if s.err != nil {
		c.sessions.hosts.CompareAndDelete(host, s)
	}
	close(s.ready)
	return s, s.err
}

func (c *Client) signIn(ctx context.Context, host string, s *serviceSession) error {
	if host == teachingHost {
		if c.academic == nil {
			return ErrSession
		}
		service, err := c.academic.CatalogSession(ctx)
		if err != nil {
			return sessionError(ctx, err)
		}
		if service == nil || service.Jar == nil {
			return ErrSession
		}
		s.jar = service.Jar
		return nil
	}
	hc := c.httpClient
	hc.Timeout = c.sessions.timeout
	jar, err := cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List})
	if err != nil {
		return ErrTransport
	}
	hc.Jar = jar
	if err = login.Authenticate(ctx, &hc, c.sessions.token, c.sessions.identity); err != nil {
		return sessionError(ctx, err)
	}
	s.jar = hc.Jar
	if host == youngHost {
		s.youngToken, err = youngSession(ctx, &hc)
		return err
	}
	return enterService(ctx, hc, host)
}

func sessionError(ctx context.Context, err error) error {
	if cause := requestError(ctx, err); cause != ErrTransport {
		return cause
	}
	if _, ok := errors.AsType[*school.Failure](err); ok {
		return academicError(ctx, err)
	}
	switch {
	case errors.Is(err, login.ErrIdentity):
		return fmt.Errorf("%w: %w", ErrSession, login.ErrIdentity)
	case errors.Is(err, login.ErrResponse):
		return fmt.Errorf("%w: %w", ErrResponse, login.ErrResponse)
	case errors.Is(err, login.ErrUpstream):
		if f, ok := errors.AsType[*login.Failure](err); ok {
			if cause := transientStatus(f.StatusCode); cause != nil {
				return fmt.Errorf("%w: %w", cause, login.ErrUpstream)
			}
		}
		return fmt.Errorf("%w: %w", ErrTransport, login.ErrUpstream)
	case errors.Is(err, login.ErrTransport):
		return ErrTransport
	default:
		return ErrSession
	}
}

func (c *Client) needsSession(host string) bool {
	if c.sessions == nil {
		return false
	}
	switch host {
	case teachingHost, homeHost, servicesHost, busScheduleHost:
		return true
	case youngHost:
		return c.youngToken == ""
	}
	return false
}

func serviceEntry(host string) string {
	switch host {
	case homeHost:
		return "https://" + homeHost + "/common/actionCasLogin?redirect_url=" + url.QueryEscape("https://"+homeHost+"/")
	case servicesHost:
		return "https://" + servicesHost + directoryPath + "?sid=10"
	case busScheduleHost:
		return "https://" + busScheduleHost + "/ustcqy2/web/casLogin/bus"
	}
	return ""
}

func enterService(ctx context.Context, hc http.Client, host string) error {
	entry := serviceEntry(host)
	if entry == "" {
		return ErrSession
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, entry, nil)
	if err != nil {
		return ErrTransport
	}
	req.Header.Set("User-Agent", login.UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/json;q=0.9,*/*;q=0.8")
	hc.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		u := next.URL
		if len(via) >= 15 || u.Scheme != "https" || u.User != nil ||
			(u.Host != host && u.Host != "id.ustc.edu.cn" && u.Host != "passport.ustc.edu.cn") {
			return http.ErrUseLastResponse
		}
		normalizeCASLogin(next)
		next.Header.Del("Referer")
		return nil
	}
	res, err := hc.Do(req)
	if err != nil {
		return requestError(ctx, err)
	}
	defer res.Body.Close()
	if err := transientStatus(res.StatusCode); err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK || res.Request == nil || res.Request.URL == nil || res.Request.URL.Host != host {
		return ErrSession
	}
	return nil
}

// Some services still return the previous CAS login URL.
func normalizeCASLogin(req *http.Request) {
	if strings.EqualFold(req.URL.Host, "passport.ustc.edu.cn") && req.URL.Path == "/login" {
		req.URL.Host = "id.ustc.edu.cn"
		req.URL.Path = "/cas/login"
		req.URL.RawPath = ""
		req.Host = ""
		req.Header.Del("Cookie")
	}
}
