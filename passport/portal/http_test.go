package portal

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestHTTPIdentityFlow(t *testing.T) {
	for _, mode := range []string{"switch", "selected", "wrong", "expired", "ambiguous", "external", "bad_csrf"} {
		t.Run(mode, func(t *testing.T) {
			selected := mode == "selected"
			posts := 0
			requests := 0
			jar, _ := cookiejar.New(nil)
			client := &http.Client{Jar: jar, Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
				requests++
				status := 200
				headers := make(http.Header)
				body := ""
				switch r.URL.Path {
				case "/common/direct-third-url":
					status = 302
					headers.Set("Location", Origin+"/gate/cas-success")
					if mode == "external" {
						headers.Set("Location", "https://outside.invalid/")
					}
				case "/gate/cas-success":
					if !strings.Contains(r.Header.Get("Accept"), "text/html") {
						status = http.StatusUnauthorized
						break
					}
					headers.Add("Set-Cookie", "SOURCEID_TGC=fixture; Path=/cas/; Secure; HttpOnly")
					if _, err := r.Cookie("SESSION"); err != nil {
						identity := "gid"
						if selected {
							identity = "graduate"
						}
						headers.Add("Set-Cookie", "SESSION="+identity+"; Path=/gate/; Secure; HttpOnly")
					}
				case "/gate/getUser":
					body = `{"objectId":"person","username":"gid"}`
					cookie, err := r.Cookie("SESSION")
					if err == nil && cookie.Value == "graduate" {
						body = `{"objectId":"graduate","username":"SA123"}`
					}
					if mode == "expired" {
						status = 401
					}
				case "/cas/api/user/identity/find/person", "/cas/api/user/identity/find/graduate":
					ids := []Identity{{ID: "graduate", Category: "03", Account: "SA123"}}
					if mode == "ambiguous" {
						ids = append(ids, ids[0])
					}
					raw, _ := json.Marshal(map[string]any{"code": 200, "data": map[string]any{"identities": ids}})
					body = string(raw)
				case "/gate/linkid/protected/api/dictconfig/get":
					if r.Method != "POST" || r.Header.Get("hasCrypto") != "true" || r.Header.Get("privateKey") == "" || r.Header.Get("Csrf-Key") == "" {
						t.Fatal("missing crypto envelope")
					}
					raw, _ := io.ReadAll(r.Body)
					if json.Valid(raw) {
						t.Fatal("config request was not encrypted")
					}
					body = `{"code":200,"data":{"URL_CRYPTO_DATA":{"SID":["/api/protected/identity/change/save"]}}}`
				case "/cas/api/protected/identity/change/save":
					posts++
					if r.Header.Get("hasCrypto") != "true" || r.Header.Get("Csrf-Value") == "" {
						t.Fatal("unprotected switch")
					}
					body = `{"code":200,"data":{"ct":"one-time-grant","ssoDomain":"https://id.ustc.edu.cn/cas"}}`
					if mode == "bad_csrf" {
						status = 401
					}
				case "/cas/logout":
					body = "logged out"
				case "/cas/login":
					if r.Method == "GET" {
						body = `<div id="login-croypto">MDEyMzQ1Njc4OWFiY2RlZg==</div><div id="login-page-flowkey">flow-fixture</div>`
					} else {
						raw, _ := io.ReadAll(r.Body)
						form, _ := url.ParseQuery(string(raw))
						key, _ := base64.StdEncoding.DecodeString("MDEyMzQ1Njc4OWFiY2RlZg==")
						plain, err := decrypt(key, form.Get("password"))
						if err != nil || string(plain) != "one-time-grant" || form.Get("username") != "one-time-grant" || form.Get("autoLogin") != "true" || form.Get("execution") != "flow-fixture" {
							t.Fatal("invalid temporary grant form")
						}
						selected = mode != "wrong"
						status = 302
						headers.Set("Location", Origin+"/gate/cas-success")
					}
				default:
					t.Fatalf("unexpected request %s", r.URL.Redacted())
				}
				return &http.Response{StatusCode: status, Header: headers, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
			})}
			err := Authenticate(t.Context(), client, "synthetic", "graduate")
			if mode == "switch" || mode == "selected" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil {
				t.Fatal("accepted rejected flow")
			}
			if mode == "selected" && posts != 0 {
				t.Fatal("unnecessary identity switch")
			}
			if mode == "external" && requests != 1 {
				t.Fatal("followed external redirect")
			}
		})
	}
}
func TestInvalidConfigurationMakesNoRequests(t *testing.T) {
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar, Transport: roundTrip(func(*http.Request) (*http.Response, error) {
		t.Fatal("unexpected request")
		return nil, errors.New("unexpected")
	})}
	for _, args := range [][2]string{{"", "graduate"}, {"synthetic", ""}, {"synthetic", "03"}, {"bad\ntoken", "graduate"}} {
		if Authenticate(context.Background(), c, args[0], args[1]) == nil {
			t.Fatal("accepted invalid credentials")
		}
	}
}
func TestAESRejectsInvalidCiphertext(t *testing.T) {
	key := []byte("0123456789abcdef")
	for _, plain := range []string{"", `{"result":true}`, strings.Repeat("x", 32)} {
		encrypted, err := encrypt(key, []byte(plain))
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := decrypt(key, encrypted)
		if err != nil || string(decoded) != plain {
			t.Fatal("envelope roundtrip")
		}
	}
	for _, value := range []string{"!", base64.StdEncoding.EncodeToString(make([]byte, 16))} {
		if _, err := decrypt(key, value); err == nil {
			t.Fatal("accepted malformed ciphertext")
		}
	}
}
