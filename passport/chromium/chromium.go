// Package chromium adapts the shared USTC Passport flow to a disposable Chrome session.
package chromium

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/Life-USTC/client-core/passport"
	"github.com/Life-USTC/client-core/school"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/storage"
	"github.com/chromedp/chromedp"
	"golang.org/x/net/publicsuffix"
)

const loginTimeout = 60 * time.Second

var casOrigins = []string{"https://id.ustc.edu.cn", "https://passport.ustc.edu.cn"}

type settings struct {
	executable string
	// The fixture uses explicit loopback origins. Production has no overrides.
	fixtureCAS     string
	fixtureService string
}

// Authenticator starts an isolated Chromium process only when it is called.
// Leave executable empty to use chromedp's platform browser discovery.
func Authenticator(executable string) school.Authenticator {
	config := settings{executable: strings.TrimSpace(executable)}
	return config.authenticate
}

func (s settings) authenticate(ctx context.Context, creds school.Credentials, targets []school.LoginTarget) (*http.Client, error) {
	if len(targets) == 0 {
		return nil, errors.New("no school sign-in target")
	}
	if s.fixtureCAS != "" && (!loopbackOrigin(s.fixtureCAS) || !loopbackOrigin(s.fixtureService)) {
		return nil, errors.New("school browser fixture origins must be loopback")
	}
	for _, target := range targets {
		if !s.allowedStart(target) {
			return nil, errors.New("invalid school browser sign-in target")
		}
	}

	options := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
	options = append(options, chromedp.NoInheritEnv, chromedp.Env(browserEnvironment()...), chromedp.Flag("lang", "zh-CN"))
	if s.executable != "" {
		options = append(options, chromedp.ExecPath(s.executable))
	}
	if s.fixtureCAS != "" {
		options = append(options, chromedp.Flag("host-resolver-rules", "MAP * ~NOTFOUND, EXCLUDE localhost, EXCLUDE 127.0.0.1, EXCLUDE [::1]"))
	}
	allocator, stopAllocator := chromedp.NewExecAllocator(ctx, options...)
	defer stopAllocator()
	tab, closeTab := chromedp.NewContext(allocator)
	defer closeTab()
	if err := chromedp.Do(tab); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("could not start Chrome for school sign-in; install Chrome or Chromium, or set LIFE_USTC_CHROME to its executable: %w", err)
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(tab, 5*time.Second)
		defer cancel()
		_ = chromedp.Cancel(closeCtx)
	}()
	if _, err := chromedp.Call(tab, network.SetExtraHTTPHeaders, network.SetExtraHTTPHeadersParams{
		Headers: network.Headers{"Accept-Language": "zh-CN,zh;q=0.9,en;q=0.8"},
	}); err != nil {
		return nil, fmt.Errorf("could not configure school browser language: %w", err)
	}

	for _, target := range targets {
		b := browser{
			settings: s, target: target, username: creds.Username,
			password: creds.Password, deadline: time.Now().Add(loginTimeout),
		}
		reqCtx, cancel := context.WithDeadline(tab, b.deadline)
		err := chromedp.Do(reqCtx, chromedp.Navigate(target.LoginURL))
		cancel()
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, fmt.Errorf("could not open school sign-in for %s: %w", target.ExpectedHost, err)
		}
		if err := passport.Login(tab, &b, creds.TOTP, loginTimeout); err != nil {
			return nil, err
		}
	}

	cookieCtx, cancel := context.WithTimeout(tab, 10*time.Second)
	defer cancel()
	cookies, err := chromedp.CallBrowser(cookieCtx, storage.GetCookies, storage.GetCookiesParams{})
	if err != nil {
		return nil, fmt.Errorf("could not read the school browser session: %w", err)
	}
	jar, err := s.cookieJar(targets, cookies.Cookies)
	if err != nil {
		return nil, err
	}
	return &http.Client{Jar: jar, Timeout: loginTimeout}, nil
}

func browserEnvironment() []string {
	keys := []string{
		"HOME", "LANG", "LC_ALL", "PATH", "SystemRoot", "TEMP", "TMP", "TMPDIR",
		"USERPROFILE", "WAYLAND_DISPLAY", "XDG_RUNTIME_DIR",
	}
	var env []string
	for _, key := range keys {
		// On Linux the browser creates a SingletonSocket under its temporary
		// root. Keep the platform's short path while chromedp continues to
		// honor the caller's temporary directory for the disposable profile.
		if key == "TMPDIR" && runtime.GOOS == "linux" {
			continue
		}
		if value, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+value)
		}
	}
	return env
}

func origin(u *url.URL) string {
	if u == nil || u.User != nil || u.Hostname() == "" {
		return ""
	}
	host := strings.ToLower(u.Host)
	if u.Scheme == "https" && u.Port() == "443" {
		host = strings.ToLower(u.Hostname())
	}
	return u.Scheme + "://" + host
}

func loopbackOrigin(value string) bool {
	u, err := url.Parse(value)
	if err != nil || value != origin(u) || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	return net.ParseIP(u.Hostname()).IsLoopback()
}

func (s settings) signInOrigins() []string {
	if s.fixtureCAS != "" {
		return []string{s.fixtureCAS}
	}
	return casOrigins
}

func (s settings) allowedStart(target school.LoginTarget) bool {
	u, err := url.Parse(target.LoginURL)
	if err != nil {
		return false
	}
	host := strings.ToLower(target.ExpectedHost)
	if s.fixtureCAS != "" {
		return origin(u) == s.fixtureCAS
	}
	return strings.HasSuffix(host, ".ustc.edu.cn") && (s.isCAS(u) || s.isService(u, host))
}

func (s settings) isCAS(u *url.URL) bool {
	for _, allowed := range s.signInOrigins() {
		if origin(u) == allowed {
			return true
		}
	}
	return false
}

func (s settings) isService(u *url.URL, expectedHost string) bool {
	if s.fixtureService != "" {
		return origin(u) == s.fixtureService
	}
	host := strings.ToLower(expectedHost)
	callback := origin(u)
	// The legacy Blackboard CAS registration uses an HTTP callback.
	return callback == "https://"+host ||
		(host == "www.bb.ustc.edu.cn" && callback == "http://www.bb.ustc.edu.cn")
}

// JW and Catalog may still be handing the browser back to CAS after reaching
// the service origin. Use the login paths observed by the static collector.
func serviceLoginPath(host, path string) bool {
	switch strings.ToLower(host) {
	case "jw.ustc.edu.cn":
		return path == "/login" || strings.HasPrefix(path, "/login/") || strings.HasPrefix(path, "/ucas-sso/login")
	case "catalog.ustc.edu.cn":
		return strings.HasPrefix(path, "/ustc_cas_login")
	default:
		return false
	}
}

func (s settings) cookieJar(targets []school.LoginTarget, cookies []*network.Cookie) (http.CookieJar, error) {
	jar, err := cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List})
	if err != nil {
		return nil, err
	}
	var destinations []*url.URL
	for _, target := range targets {
		destinations = append(destinations, &url.URL{Scheme: "https", Host: target.ExpectedHost})
	}
	for _, raw := range s.signInOrigins() {
		target, err := url.Parse(raw)
		if err != nil {
			return nil, err
		}
		destinations = append(destinations, target)
	}
	if s.fixtureService != "" {
		target, err := url.Parse(s.fixtureService)
		if err != nil {
			return nil, err
		}
		destinations = append(destinations, target)
	}

	for _, source := range cookies {
		if source.PartitionKey != nil || source.PartitionKeyOpaque {
			continue
		}
		domain := strings.ToLower(strings.TrimPrefix(source.Domain, "."))
		domainCookie := strings.HasPrefix(source.Domain, ".")
		for _, destination := range destinations {
			host := strings.ToLower(destination.Hostname())
			if domain != host && !(domainCookie && strings.HasSuffix(host, "."+domain)) {
				continue
			}
			cookie := &http.Cookie{
				Name: source.Name, Value: source.Value, Path: source.Path,
				Secure: source.Secure, HttpOnly: source.HTTPOnly,
			}
			if domainCookie {
				cookie.Domain = domain
			}
			if !source.Session && source.Expires > 0 {
				cookie.Expires = time.Unix(int64(source.Expires), 0)
			}
			jar.SetCookies(destination, []*http.Cookie{cookie})
		}
	}
	return jar, nil
}
