package collector

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestYoungSessionRequests(t *testing.T) {
	const service = "https://young.ustc.edu.cn/login/sc-wisdom-group-learning/"
	sso, err := Build("young.sso", nil)
	if err != nil {
		t.Fatal(err)
	}
	ssoURL, err := url.Parse(sso.URL)
	if err != nil || sso.Method != http.MethodGet || ssoURL.Scheme != "https" ||
		ssoURL.Host != "passport.ustc.edu.cn" || ssoURL.Path != "/login" || ssoURL.Query().Get("service") != service {
		t.Fatalf("unexpected Young SSO request: %#v", sso)
	}

	args := json.RawMessage(`{"callback_url":"` + service + `?ticket=ST-mock%2Btest%26suffix&service=ignored"}`)
	exchange, err := Build("young.session_exchange", args)
	if err != nil {
		t.Fatal(err)
	}
	exchangeURL, err := url.Parse(exchange.URL)
	if err != nil || exchange.Method != http.MethodGet || exchangeURL.Scheme != "https" ||
		exchangeURL.Host != "young.ustc.edu.cn" || exchangeURL.Path != "/login/wisdom-group-learning-bg/cas/client/checkSsoLogin" ||
		exchangeURL.Query().Get("ticket") != "ST-mock+test&suffix" || exchangeURL.Query().Get("service") != service ||
		len(exchangeURL.Query()) != 2 || exchange.Headers["Accept"] != "application/json" || exchange.Headers["Referer"] != service {
		t.Fatalf("unexpected Young ticket exchange request: %#v", exchange)
	}
}

func TestYoungSessionExchangeRejectsInvalidCallbacks(t *testing.T) {
	const callback = "https://young.ustc.edu.cn/login/sc-wisdom-group-learning/"
	for _, test := range []struct {
		name string
		url  string
	}{
		{"missing ticket", callback},
		{"empty ticket", callback + "?ticket=%20"},
		{"duplicate ticket", callback + "?ticket=ST-mock&ticket=ST-other"},
		{"invalid escaping", callback + "?ticket=ST-mock%xx"},
		{"other service path", callback + "elsewhere?ticket=ST-mock"},
		{"other host", "https://young.ustc.edu.cn.invalid/login/sc-wisdom-group-learning/?ticket=ST-mock"},
		{"plain HTTP", "http://young.ustc.edu.cn/login/sc-wisdom-group-learning/?ticket=ST-mock"},
		{"nondefault port", "https://young.ustc.edu.cn:8443/login/sc-wisdom-group-learning/?ticket=ST-mock"},
		{"URL credentials", "https://user@young.ustc.edu.cn/login/sc-wisdom-group-learning/?ticket=ST-mock"},
		{"fragment", callback + "?ticket=ST-mock#unexpected"},
	} {
		t.Run(test.name, func(t *testing.T) {
			args, err := json.Marshal(map[string]string{"callback_url": test.url})
			if err != nil {
				t.Fatal(err)
			}
			request, err := Build("young.session_exchange", args)
			if err == nil || request.URL != "" {
				t.Fatal("invalid callback produced an exchange request")
			}
			if strings.Contains(err.Error(), "ST-mock") || strings.Contains(err.Error(), test.url) {
				t.Fatalf("callback error disclosed its input: %v", err)
			}
		})
	}
}

func TestYoungSessionToken(t *testing.T) {
	valid := json.RawMessage(`{"payload":{"success":true,"result":{"token":"mock-token","ignored":"field"}}}`)
	if token, err := Decide("young.session_token", valid); err != nil || token != "mock-token" {
		t.Fatalf("unexpected Young session token result: %v, %v", token, err)
	}

	for _, test := range []struct {
		name string
		body string
	}{
		{"not successful", `{"success":false,"result":{"token":"mock-token"}}`},
		{"missing success", `{"result":{"token":"mock-token"}}`},
		{"wrong result shape", `{"success":true,"result":"mock-token"}`},
		{"missing token", `{"success":true,"result":{}}`},
		{"wrong token type", `{"success":true,"result":{"token":123}}`},
		{"blank token", `{"success":true,"result":{"token":" "}}`},
		{"token with line break", `{"success":true,"result":{"token":"mock-token\nvalue"}}`},
		{"token with control byte", `{"success":true,"result":{"token":"mock-token\u0000value"}}`},
		{"token with internal space", `{"success":true,"result":{"token":"mock-token value"}}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			value, err := Decide("young.session_token", json.RawMessage(`{"payload":`+test.body+`}`))
			if err == nil || value != nil {
				t.Fatal("invalid session response produced a token")
			}
			if strings.Contains(err.Error(), "mock-token") {
				t.Fatalf("session error disclosed its input: %v", err)
			}
		})
	}
}

func TestYoungServiceRedirectOrigins(t *testing.T) {
	for _, test := range []struct {
		target string
		want   bool
	}{
		{"https://young.ustc.edu.cn/login/sc-wisdom-group-learning/", true},
		{"https://id.ustc.edu.cn/cas/login", true},
		{"https://passport.ustc.edu.cn/login", true},
		{"https://catalog.ustc.edu.cn/", false},
		{"https://young.ustc.edu.cn.invalid/", false},
		{"https://ignored@young.ustc.edu.cn/", false},
		{"https://young.ustc.edu.cn:8443/", false},
		{"http://young.ustc.edu.cn/", false},
	} {
		t.Run(test.target, func(t *testing.T) {
			if got := ServiceRedirectAllowed(youngHost, test.target); got != test.want {
				t.Errorf("allowed = %t, want %t", got, test.want)
			}
		})
	}
}
