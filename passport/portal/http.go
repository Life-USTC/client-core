package portal

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Life-USTC/client-core/ustc"
)

const maxResponse = 4 << 20
const UserAgent = "Life-USTC/portal-http uni-app"

type session struct{ client *http.Client }

// Authenticate uses a caller-owned, initially empty cookie jar. It performs no
// password login, browser launch, token renewal, or fallback to another identity.
func Authenticate(ctx context.Context, client *http.Client, token, identity string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	category, err := Category(identity)
	if err != nil {
		return err
	}
	initial, err := startSession(ctx, client, token)
	if err != nil {
		return err
	}
	s, user := initial.session, initial.principal
	selected, err := Select(initial.identities, category)
	if err != nil {
		return at("identity selection", err)
	}
	if !Matches(user, selected) {
		if err = s.switchIdentity(ctx, selected); err != nil {
			return at("identity switch", err)
		}
	}
	user, err = s.user(ctx)
	if err != nil {
		return at("verify user", err)
	}
	if !s.hasTGC() || !Matches(user, selected) {
		return at("verify identity", ErrSwitch)
	}
	return nil
}

type initialSession struct {
	session    session
	principal  User
	identities json.RawMessage
}

// startSession reads the current principal and linked identities without
// selecting a different identity.
func startSession(ctx context.Context, client *http.Client, token string) (initialSession, error) {
	entry, err := EntryURL(token)
	if err != nil {
		return initialSession{}, err
	}
	if client == nil || client.Jar == nil {
		return initialSession{}, ErrTransport
	}
	c := *client
	jar := &loginJar{CookieJar: client.Jar}
	c.Jar = jar
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 20 || !AllowedNavigation(req.URL.String()) {
			return ErrTransport
		}
		// Never expose the token-bearing entry URL as a redirect referrer.
		req.Header.Del("Referer")
		// Protected request headers must stay on their original origin too.
		if via[0].Method == "POST" && req.URL.Host != via[0].URL.Host {
			return ErrTransport
		}
		return nil
	}
	s := session{&c}
	if _, _, err = s.request(ctx, "GET", entry, nil, nil); err != nil {
		return initialSession{}, at("bootstrap", err)
	}
	user, err := s.user(ctx)
	if err != nil {
		return initialSession{}, at("bootstrap user", err)
	}
	if !s.hasTGC() {
		return initialSession{}, at("bootstrap cookie", ErrSession)
	}
	body, _, err := s.request(ctx, "GET", Origin+"/cas/api/user/identity/find/"+url.PathEscape(user.ID), nil, nil)
	if err != nil {
		return initialSession{}, at("identity list", err)
	}
	return initialSession{session: s, principal: user, identities: body}, nil
}

func (s session) request(ctx context.Context, method, target string, body []byte, headers http.Header) ([]byte, *url.URL, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if !AllowedNavigation(target) {
		return nil, nil, ErrTransport
	}
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
	if err != nil {
		return nil, nil, ErrTransport
	}
	req.Header = headers.Clone()
	if req.Header == nil {
		req.Header = make(http.Header)
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	// Gate starts its OAuth session only for HTML navigation; a generic
	// Accept header receives a bare Bearer 401 even when CAS has issued a TGC.
	if req.Header.Get("Accept") == "" {
		req.Header.Set("Accept", "text/html,application/xhtml+xml,application/json;q=0.9,*/*;q=0.8")
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, nil, transportFailure(ctx, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil {
		return nil, nil, transportFailure(ctx, err)
	}
	if len(data) > maxResponse {
		return nil, nil, ErrResponse
	}
	if resp.StatusCode != http.StatusOK {
		kind := ErrUpstream
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			kind = ErrSession
		}
		return nil, nil, &Failure{Kind: kind, StatusCode: resp.StatusCode}
	}
	if resp.Request == nil || resp.Request.URL == nil {
		return nil, nil, ErrResponse
	}
	return data, resp.Request.URL, nil
}
func (s session) user(ctx context.Context) (User, error) {
	body, final, err := s.request(ctx, "GET", UserURL, nil, nil)
	var user User
	if err != nil {
		return user, err
	}
	if final == nil || final.String() != UserURL {
		return user, ErrSession
	}
	if json.Unmarshal(body, &user) != nil || user.ID == "" || user.Account == "" {
		return user, ErrResponse
	}
	return user, nil
}
func (s session) hasTGC() bool {
	jar, ok := s.client.Jar.(*loginJar)
	if !ok || !jar.validTGC {
		return false
	}
	u, _ := url.Parse(Origin + "/cas/login")
	for _, c := range s.client.Jar.Cookies(u) {
		if c.Name == "SOURCEID_TGC" && c.Value != "" {
			return true
		}
	}
	return false
}

func (s session) switchIdentity(ctx context.Context, id Identity) error {
	// The frontend always encrypts this configuration request, then encrypts
	// identity/change/save only when the returned URL policy includes it.
	config, err := s.protected(ctx, Origin+"/gate/linkid/protected/api/dictconfig/get", []string{"URL_CRYPTO_DATA"}, true)
	if err != nil {
		return at("encryption policy", err)
	}
	var policy map[string]json.RawMessage
	if json.Unmarshal(unwrap(config), &policy) != nil {
		return ErrSwitch
	}
	var groups map[string][]string
	if json.Unmarshal(policy["URL_CRYPTO_DATA"], &groups) != nil {
		return ErrSwitch
	}
	encrypted := false
	for _, paths := range groups {
		for _, path := range paths {
			if strings.TrimPrefix(path, "/cas") == "/api/protected/identity/change/save" {
				encrypted = true
			}
		}
	}
	result, err := s.protected(ctx, Origin+"/cas/api/protected/identity/change/save", map[string]string{"callbackUrl": Origin, "identityId": id.ID}, encrypted)
	if err != nil {
		return at("identity grant", err)
	}
	var grant struct {
		CT     string `json:"ct"`
		Domain string `json:"ssoDomain"`
	}
	if json.Unmarshal(unwrap(result), &grant) != nil || grant.CT == "" || strings.TrimRight(grant.Domain, "/") != Origin+"/cas" {
		return ErrSwitch
	}
	service := Origin + "/gate/"
	if _, _, err = s.request(ctx, "GET", Origin+"/cas/logout?"+url.Values{"service": {service}}.Encode(), nil, nil); err != nil {
		return at("switch logout", err)
	}
	// Gate keeps its own OAuth session, independent of the CAS TGC. Reusing
	// it after the switch would still report the previous identity.
	gate, _ := url.Parse(service)
	s.client.Jar.SetCookies(gate, []*http.Cookie{{Name: "SESSION", Path: "/gate/", MaxAge: -1}})
	body, final, err := s.request(ctx, "GET", Origin+"/cas/login?"+url.Values{"service": {service}, "autoLogin": {"true"}}.Encode(), nil, nil)
	if err != nil {
		return at("switch login page", err)
	}
	page, err := ustc.ParseCASLoginPage(body, final)
	if err != nil {
		return ErrSwitch
	}
	// The one-time grant authenticates the selected identity, but CAS also
	// retains the submitted username for downstream service tickets. Submitting
	// CT as both fields makes Gate report the right user while JW receives CT
	// as its principal and rejects the login.
	form, err := ustc.CASLoginForm(page, id.Account, grant.CT)
	if err != nil {
		return ErrSwitch
	}
	form.Set("autoLogin", "true")
	key, err := decodeKey(page.CryptoKey)
	if err != nil {
		return ErrSwitch
	}
	captcha, err := encrypt(key, []byte("{}"))
	if err != nil {
		return err
	}
	form.Set("captcha_payload", captcha)
	_, _, err = s.request(ctx, "POST", Origin+"/cas/login?autoLogin=true", []byte(form.Encode()), http.Header{
		"Content-Type": {"application/x-www-form-urlencoded"}, "Origin": {Origin}, "Referer": {final.String()},
	})
	return at("switch submit", err)
}
func unwrap(data []byte) []byte {
	var wrapped struct {
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal(data, &wrapped) == nil && len(wrapped.Data) > 0 && string(wrapped.Data) != "null" {
		return wrapped.Data
	}
	return data
}

// Preserve the original cookie jar while verifying that CAS itself issued a
// host-only TGC at its documented path, rather than a shared parent cookie.
type loginJar struct {
	http.CookieJar
	validTGC bool
}

func (j *loginJar) SetCookies(u *url.URL, cookies []*http.Cookie) {
	j.CookieJar.SetCookies(u, cookies)
	for _, cookie := range cookies {
		if cookie.Name == "SOURCEID_TGC" && u.Host == "id.ustc.edu.cn" && cookie.Domain == "" && cookie.Path == "/cas/" {
			j.validTGC = cookie.Value != "" && cookie.MaxAge >= 0 && (cookie.Expires.IsZero() || cookie.Expires.After(time.Now()))
		}
	}
}
