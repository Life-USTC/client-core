package chromium

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Life-USTC/client-core/school"
)

func testExecutable(t *testing.T) string {
	t.Helper()
	if executable := os.Getenv("LIFE_USTC_TEST_CHROME"); executable != "" {
		return executable
	}
	for _, name := range []string{"google-chrome", "chromium", "chromium-browser"} {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	t.Skip("Chrome or Chromium unavailable; set LIFE_USTC_TEST_CHROME for the local browser fixture")
	return ""
}

func TestServiceLoginPathsDoNotCompleteSignIn(t *testing.T) {
	for _, test := range []struct {
		host, path string
		login      bool
	}{
		{"jw.ustc.edu.cn", "/login", true},
		{"jw.ustc.edu.cn", "/login/start", true},
		{"jw.ustc.edu.cn", "/ucas-sso/login", true},
		{"jw.ustc.edu.cn", "/ucas-sso/login/callback", true},
		{"jw.ustc.edu.cn", "/home", false},
		{"jw.ustc.edu.cn", "/login-history", false},
		{"catalog.ustc.edu.cn", "/ustc_cas_login", true},
		{"catalog.ustc.edu.cn", "/ustc_cas_login/continue", true},
		{"catalog.ustc.edu.cn", "/", false},
		{"www.bb.ustc.edu.cn", "/webapps/portal/frameset.jsp", false},
	} {
		if login := serviceLoginPath(test.host, test.path); login != test.login {
			t.Errorf("%s%s: login path = %t, want %t", test.host, test.path, login, test.login)
		}
	}
}

func TestAuthenticatorCompletesPasswordAndOTPAndTransfersSession(t *testing.T) {
	chrome := testExecutable(t)
	var passwordRequests, otpRequests atomic.Int32
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/finish":
			http.SetCookie(w, &http.Cookie{Name: "school_session", Value: "issued-locally", Path: "/private", HttpOnly: true})
			_, _ = io.WriteString(w, "<!doctype html><title>School service</title>")
		case "/private/data":
			cookie, err := r.Cookie("school_session")
			if err != nil || cookie.Value != "issued-locally" {
				http.Error(w, "missing school session", http.StatusUnauthorized)
				return
			}
			_, _ = io.WriteString(w, "authenticated school data")
		default:
			http.NotFound(w, r)
		}
	}))
	defer service.Close()

	cas := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch r.URL.Path {
		case "/login":
			_, _ = io.WriteString(w, `<!doctype html>
<form method="post" action="/password">
<input id="nameInput" name="username"><input type="password" name="password">
<button id="submitBtn" type="submit">Sign in</button></form>`)
		case "/password":
			passwordRequests.Add(1)
			if r.Method != http.MethodPost || r.FormValue("username") != "local-user" || r.FormValue("password") != "local-pass" {
				http.Error(w, "wrong local credentials", http.StatusForbidden)
				return
			}
			_, _ = io.WriteString(w, `<!doctype html>
<form method="post" action="/otp"><input class="opt_code_input" name="otp">
<button type="submit">Verify</button></form>`)
		case "/otp":
			otpRequests.Add(1)
			if r.Method != http.MethodPost || r.FormValue("otp") != "123456" {
				http.Error(w, "wrong local OTP", http.StatusForbidden)
				return
			}
			http.Redirect(w, r, service.URL+"/finish", http.StatusSeeOther)
		default:
			http.NotFound(w, r)
		}
	}))
	defer cas.Close()

	config := settings{executable: chrome, fixtureCAS: cas.URL, fixtureService: service.URL}
	client, err := config.authenticate(t.Context(), school.Credentials{
		Username: "local-user", Password: "local-pass", TOTP: "123456",
	}, []school.LoginTarget{{LoginURL: cas.URL + "/login", ExpectedHost: "127.0.0.1"}})
	if err != nil {
		t.Fatal(err)
	}
	if passwordRequests.Load() != 1 || otpRequests.Load() != 1 {
		t.Fatalf("unexpected sign-in request counts: password=%d OTP=%d", passwordRequests.Load(), otpRequests.Load())
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, service.URL+"/private/data", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != http.StatusOK || string(data) != "authenticated school data" {
		t.Fatalf("school session HTTP status=%d body=%q error=%v", resp.StatusCode, data, err)
	}
	foreign, _ := url.Parse("https://outside.invalid/private/data")
	if got := client.Jar.Cookies(foreign); len(got) != 0 {
		t.Fatal("school session leaked to an unrelated host")
	}
}

func TestAuthenticatorRejectsCrossOriginCredentialForm(t *testing.T) {
	chrome := testExecutable(t)
	var requests atomic.Int32
	foreign := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusForbidden)
	}))
	defer foreign.Close()
	cas := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprintf(w, `<!doctype html><form method="post" action="%s">
<input id="nameInput" name="username"><input type="password" name="password">
<button id="submitBtn" type="submit">Sign in</button></form>`, foreign.URL)
	}))
	defer cas.Close()

	config := settings{executable: chrome, fixtureCAS: cas.URL, fixtureService: foreign.URL}
	_, err := config.authenticate(t.Context(), school.Credentials{
		Username: "local-user", Password: "local-pass", TOTP: "123456",
	}, []school.LoginTarget{{LoginURL: cas.URL, ExpectedHost: "127.0.0.1"}})
	if err == nil || !strings.Contains(err.Error(), "trusted CAS origin") {
		t.Fatalf("wanted a rejected credential form, got %v", err)
	}
	if requests.Load() != 0 {
		t.Fatal("cross-origin form received a browser request")
	}
}
