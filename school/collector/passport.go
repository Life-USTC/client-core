package collector

import (
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strings"
)

const (
	jwHost    = "jw.ustc.edu.cn"
	jwUserURL = `^https://jw\.ustc\.edu\.cn/for-std/course-select/(?:[^/?#]+/)*\d+(?:[/?#]|$)`
)

var jwUserPage = regexp.MustCompile(jwUserURL)

// ServiceRedirectAllowed keeps an authenticated callback on its school service
// and the two authorized Passport origins.
func ServiceRedirectAllowed(service, target string) bool {
	if service != catalogHost && service != jwHost && service != youngHost && service != blackboardHost {
		return false
	}
	parsed, err := url.Parse(target)
	if err != nil || parsed.Scheme != "https" || parsed.User != nil {
		return false
	}
	switch strings.ToLower(parsed.Host) {
	case service, "id.ustc.edu.cn", "passport.ustc.edu.cn":
		return true
	default:
		return false
	}
}

func passportDecision(operation string, args json.RawMessage) (any, error) {
	switch operation {
	case "passport.browser":
		return map[string]string{
			"entry":            "https://id.ustc.edu.cn",
			"catalog_host":     catalogHost,
			"catalog_success":  `^https://catalog\.ustc\.edu\.cn/(?!ustc_cas_login)`,
			"catalog_cookie":   "ustc_cas_auth",
			"catalog_domains":  catalogHost + ",ustc.edu.cn",
			"catalog_callback": "/ustc_cas_login",
			"jw_host":          jwHost,
			"jw_success":       `^https://jw\.ustc\.edu\.cn/(?!login(?:[/?#]|$)|ucas-sso/login)`,
			"jw_user":          jwUserURL,
			"jw_login_path":    jwHost + "/login",
			"jw_login_label":   "统一身份认证登录",
		}, nil
	case "passport.redirect":
		var input struct {
			Service string `json:"service"`
			Target  string `json:"target"`
		}
		if err := decodeArgs(args, &input); err != nil {
			return nil, err
		}
		return ServiceRedirectAllowed(input.Service, input.Target), nil
	case "passport.catalog_callback":
		var input struct {
			FinalStatus  int    `json:"status"`
			FinalURL     string `json:"url"`
			IssuedCookie bool   `json:"issued"`
			HasCookie    bool   `json:"retained"`
		}
		if err := decodeArgs(args, &input); err != nil {
			return nil, err
		}
		final, err := url.Parse(input.FinalURL)
		return err == nil && final.Scheme == "https" && final.Host == catalogHost &&
			final.Path == "/" && input.FinalStatus == 200 && input.IssuedCookie && input.HasCookie, nil
	case "passport.jw_callback":
		var input struct {
			Status int    `json:"status"`
			URL    string `json:"url"`
		}
		if err := decodeArgs(args, &input); err != nil {
			return nil, err
		}
		final, err := url.Parse(input.URL)
		if err != nil || final.Scheme != "https" || final.Host != jwHost || input.Status != 200 {
			return "incomplete", nil
		}
		switch strings.TrimRight(final.Path, "/") {
		case "/login", "/ucas-sso/login":
			return "incomplete", nil
		}
		if jwUserPage.MatchString(input.URL) {
			return "complete", nil
		}
		return "course_select", nil
	default:
		return nil, errors.New("unknown Passport decision")
	}
}
