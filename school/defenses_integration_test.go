package school

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/Life-USTC/client-core/ustc"
)

func TestModernCASLoginRunsDefensesInOrder(t *testing.T) {
	const pageHTML = `<div id="login-croypto">MDEyMzQ1Njc4OWFiY2RlZg==</div><div id="login-page-flowkey">flow-1</div><div id="riskSystemSwitch">USTC</div><div id="targetSystem">sso</div><div id="siteId">sourceId</div>`
	var calls []string
	client := &http.Client{Transport: courseTableTransport(func(r *http.Request) (*http.Response, error) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		switch r.URL.Host {
		case "analytics.ustc.edu.cn":
			if r.URL.Path == "/bot/collect/config" {
				return importParserResponse(r, http.StatusOK, `{"data":{"collect":false,"reason":"domestic_ip"}}`), nil
			}
			if r.URL.Path == "/fp" {
				return importParserResponse(r, http.StatusOK, `{"responsetoken":"fp-token"}`), nil
			}
		case "id.ustc.edu.cn":
			if r.Method == http.MethodGet {
				return importParserResponse(r, http.StatusOK, pageHTML), nil
			}
			body, _ := io.ReadAll(r.Body)
			values, err := url.ParseQuery(string(body))
			if err != nil {
				t.Fatal(err)
			}
			if values.Get("risk_payload") == "" || values.Get("captcha_payload") == "" || values.Get("targetSystem") != "sso" || values.Get("siteId") != "sourceId" || values.Get("riskEngine") != "true" {
				t.Fatalf("modern CAS form omitted risk fields: %v", values)
			}
			return importParserResponse(r, http.StatusOK, "authenticated"), nil
		}
		t.Fatalf("unexpected request: %s %s", r.Method, r.URL)
		return nil, nil
	})}
	err := authenticateClient(t.Context(), client, Credentials{Username: "test-user", Password: "test-password"}, LoginTarget{
		LoginURL: casTestPageURL, ExpectedHost: "id.ustc.edu.cn",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "GET /cas/login,GET /bot/collect/config,POST /fp,POST /cas/login"
	if strings.Join(calls, ",") != want {
		t.Fatalf("request order = %s, want %s", strings.Join(calls, ","), want)
	}
}

func TestFingerprintFailureUsesOfficialErrorPayload(t *testing.T) {
	client := &http.Client{Transport: courseTableTransport(func(r *http.Request) (*http.Response, error) {
		return importParserResponse(r, http.StatusServiceUnavailable, "unavailable"), nil
	})}
	risk := fingerprintRisk(t.Context(), client, ustc.CASLoginPage{RiskSystemSwitch: "USTC"})
	if risk.Token != "" {
		t.Fatalf("failed fingerprint returned token %q", risk.Token)
	}
	page := ustc.CASLoginPage{CryptoKey: "MDEyMzQ1Njc4OWFiY2RlZg==", RiskSystemSwitch: "USTC"}
	form, err := ustc.CASLoginFormWithRisk(page, "user", "password", risk)
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	encoded, err := ustc.DecryptCASValue(form.Get("risk_payload"), page.CryptoKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(encoded), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["error"] != true {
		t.Fatalf("risk fallback = %#v", payload)
	}
}
