package school

import (
	"context"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"sort"
	"sync"
	"time"

	"golang.org/x/net/publicsuffix"
)

type schoolCookieJar struct {
	*cookiejar.Jar
	mu     sync.Mutex
	values map[string]*http.Cookie
}

func newSchoolCookieJar() (*schoolCookieJar, error) {
	jar, err := cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List})
	if err != nil {
		return nil, err
	}
	return &schoolCookieJar{Jar: jar, values: map[string]*http.Cookie{}}, nil
}

func (j *schoolCookieJar) SetCookies(u *url.URL, cookies []*http.Cookie) {
	j.Jar.SetCookies(u, cookies)
	j.mu.Lock()
	defer j.mu.Unlock()
	for _, cookie := range cookies {
		copy := *cookie
		if copy.Domain == "" {
			copy.Domain = u.Hostname()
		}
		if copy.Path == "" {
			copy.Path = "/"
		}
		key := copy.Domain + "\x00" + copy.Path + "\x00" + copy.Name
		if copy.MaxAge < 0 || (!copy.Expires.IsZero() && copy.Expires.Before(time.Now())) {
			delete(j.values, key)
			continue
		}
		j.values[key] = &copy
	}
}

func (j *schoolCookieJar) allCookies() []*http.Cookie {
	j.mu.Lock()
	defer j.mu.Unlock()
	keys := make([]string, 0, len(j.values))
	for key := range j.values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	cookies := make([]*http.Cookie, 0, len(keys))
	for _, key := range keys {
		cookie := *j.values[key]
		cookies = append(cookies, &cookie)
	}
	return cookies
}

func NativeLogin(ctx context.Context, creds Credentials, targets []LoginTarget) ([]*http.Cookie, error) {
	client := NewClient(creds)
	authenticated, err := client.newAuthenticatedClientForTargets(ctx, targets)
	if err != nil {
		return nil, err
	}
	jar, ok := authenticated.Jar.(*schoolCookieJar)
	if !ok {
		return nil, &nativeCookieError{}
	}
	return jar.allCookies(), nil
}

type nativeCookieError struct{}

func (*nativeCookieError) Error() string {
	return "school native login returned an incompatible cookie jar"
}
