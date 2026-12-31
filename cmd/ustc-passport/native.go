package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/Life-USTC/client-core/school"
)

type nativeConfig struct {
	Username       string            `json:"username"`
	Password       string            `json:"password"`
	TOTP           string            `json:"totp"`
	TrustDevice    bool              `json:"trust_device"`
	CaptchaCode    string            `json:"captcha_code"`
	CaptchaToken   string            `json:"captcha_token"`
	CaptchaPayload map[string]string `json:"captcha_payload"`
	Targets        []nativeTarget    `json:"targets"`
}

type nativeTarget struct {
	LoginURL      string   `json:"login_url"`
	ExpectedHost  string   `json:"expected_host"`
	PostLoginURLs []string `json:"post_login_urls"`
}

type nativeCookie struct {
	Name     string `json:"name"`
	Value    string `json:"value"`
	Domain   string `json:"domain"`
	Path     string `json:"path"`
	Expires  int64  `json:"expires,omitempty"`
	Secure   bool   `json:"secure"`
	HTTPOnly bool   `json:"http_only"`
	SameSite string `json:"same_site,omitempty"`
}

func runNative(input io.Reader, output io.Writer) error {
	if err := runNativeLogin(input, output); err != nil {
		return json.NewEncoder(output).Encode(map[string]string{"error": err.Error()})
	}
	return nil
}

func runNativeLogin(input io.Reader, output io.Writer) error {
	var config nativeConfig
	if err := json.NewDecoder(input).Decode(&config); err != nil {
		return errors.New("invalid native school login configuration")
	}
	if config.Username == "" || config.Password == "" || len(config.Targets) == 0 {
		return errors.New("native school login requires credentials and a target")
	}
	targets := make([]school.LoginTarget, len(config.Targets))
	for index, target := range config.Targets {
		targets[index] = school.LoginTarget{
			LoginURL: target.LoginURL, ExpectedHost: target.ExpectedHost, PostLoginURLs: target.PostLoginURLs,
		}
	}
	cookies, err := school.NativeLogin(context.Background(), school.Credentials{
		Username: config.Username, Password: config.Password, TOTP: config.TOTP, TrustDevice: config.TrustDevice,
		CaptchaCode: config.CaptchaCode, CaptchaToken: config.CaptchaToken, CaptchaPayload: config.CaptchaPayload,
	}, targets)
	if err != nil {
		return err
	}
	result := struct {
		Cookies []nativeCookie `json:"cookies"`
	}{Cookies: make([]nativeCookie, len(cookies))}
	for index, cookie := range cookies {
		result.Cookies[index] = nativeCookie{
			Name: cookie.Name, Value: cookie.Value, Domain: cookie.Domain, Path: cookie.Path,
			Secure: cookie.Secure, HTTPOnly: cookie.HttpOnly, SameSite: nativeSameSite(cookie),
		}
		if !cookie.Expires.IsZero() {
			result.Cookies[index].Expires = cookie.Expires.Unix()
		}
	}
	return json.NewEncoder(output).Encode(result)
}

func nativeSameSite(cookie *http.Cookie) string {
	switch cookie.SameSite {
	case http.SameSiteLaxMode:
		return "Lax"
	case http.SameSiteStrictMode:
		return "Strict"
	case http.SameSiteNoneMode:
		return "None"
	default:
		return ""
	}
}
