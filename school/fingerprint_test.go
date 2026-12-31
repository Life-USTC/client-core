package school

import (
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestFingerprintTokenUsesDeviceProfileAndCookies(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/fp" || r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{
			"fonts", "deviceMemory", "hardwareConcurrency", "timezone", "cpuClass",
			"platform", "language", "screenResolution", "fingerprint", "cookieValue",
			"rememberToken", "canvasFingerprint", "webglFingerprint", "userAgent",
		} {
			if _, ok := payload[key]; !ok {
				t.Errorf("fingerprint omitted %s", key)
			}
		}
		if payload["canvasFingerprint"] != "error" || payload["webglFingerprint"] != "webgl_unavailable" {
			t.Errorf("unexpected non-browser fallback values: %#v", payload)
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"responsetoken": "fp-token"})
	}))
	defer server.Close()
	target, _ := url.Parse(server.URL)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Transport: courseTableTransport(func(r *http.Request) (*http.Response, error) {
		clone := r.Clone(r.Context())
		clone.URL.Scheme = target.Scheme
		clone.URL.Host = target.Host
		return http.DefaultTransport.RoundTrip(clone)
	})}
	token, _, err := fetchFingerprintToken(t.Context(), client, "https://id.ustc.edu.cn/cas/login")
	if err != nil || token != "fp-token" {
		t.Fatalf("fingerprint token = %q, %v", token, err)
	}
	if schoolCookie(client, "https://id.ustc.edu.cn/", "device") == "" || schoolCookie(client, "https://id.ustc.edu.cn/", "rememberToken") == "" {
		t.Fatal("device cookies were not retained")
	}
}
