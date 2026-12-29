package school

import (
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Life-USTC/client-core/ustc"
)

func TestCompleteCASOTPUsesEncryptedAPIsAndForm(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	publicDER, _ := x509.MarshalPKIXPublicKey(&privateKey.PublicKey)
	oldKey := schoolRSAPublicKey
	schoolRSAPublicKey = string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicDER}))
	t.Cleanup(func() { schoolRSAPublicKey = oldKey })
	var calls []string
	client := &http.Client{Transport: courseTableTransport(func(r *http.Request) (*http.Response, error) {
		calls = append(calls, r.URL.Path)
		switch r.URL.Path {
		case "/cas/api/protected/otpAuthn/checkUser":
			assertCSRF(t, r)
			ciphertext, err := base64.StdEncoding.DecodeString(r.Header.Get("privateKey"))
			if err != nil {
				t.Fatal(err)
			}
			aesKey, err := rsa.DecryptPKCS1v15(rand.Reader, privateKey, ciphertext)
			if err != nil {
				t.Fatal(err)
			}
			body, _ := io.ReadAll(r.Body)
			plaintext, err := ustc.DecryptCASValue(string(body), string(aesKey))
			if err != nil || plaintext != `{"userId":"school-user"}` {
				t.Fatalf("checkUser body = %q, %v", plaintext, err)
			}
			response, _ := ustc.EncryptCASValue(`{"code":200,"data":{"hasSecret":true,"userObjectId":"object-id"}}`, string(aesKey))
			return importParserResponse(r, http.StatusOK, response), nil
		case "/cas/api/protected/otpAuthn/verifyToken":
			assertCSRF(t, r)
			var input map[string]string
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
				t.Fatal(err)
			}
			if input["userObjectId"] != "object-id" || input["token"] != "123456" {
				t.Fatalf("verifyToken input = %#v", input)
			}
			return importParserResponse(r, http.StatusOK, `{"code":200,"data":{"result":true,"sessionCode":"654321"}}`), nil
		case "/cas/login":
			if err := r.ParseForm(); err != nil {
				t.Fatal(err)
			}
			for key, want := range map[string]string{
				"type": "otpLogin", "execution": "flow", "username": "user",
				"password": "123456,654321", "trustDevice": "true", "captcha_code": "",
			} {
				if got := r.Form.Get(key); got != want {
					t.Errorf("OTP form %s = %q, want %q", key, got, want)
				}
			}
			return importParserResponse(r, http.StatusOK, "done"), nil
		default:
			t.Fatalf("unexpected OTP request: %s", r.URL)
			return nil, nil
		}
	})}
	page := ustc.CASLoginPage{
		URL: "https://id.ustc.edu.cn/cas/login", CryptoKey: "MDEyMzQ1Njc4OWFiY2RlZg==",
		Execution: "flow", UserID: "school-user",
	}
	_, body, err := completeCASOTP(t.Context(), client, page, Credentials{Username: "user", TOTP: "123456", TrustDevice: true})
	if err != nil || string(body) != "done" {
		t.Fatalf("OTP result = %q, %v", body, err)
	}
	want := []string{"/cas/api/protected/otpAuthn/checkUser", "/cas/api/protected/otpAuthn/verifyToken", "/cas/login"}
	if strings.Join(calls, ",") != strings.Join(want, ",") {
		t.Fatalf("OTP calls = %v, want %v", calls, want)
	}
}

func TestCompleteCASOTPRejectsInvalidCode(t *testing.T) {
	client := &http.Client{Transport: courseTableTransport(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/cas/api/protected/otpAuthn/checkUser":
			return importParserResponse(r, http.StatusOK, `{"code":200,"data":{"hasSecret":true,"userObjectId":"object-id"}}`), nil
		case "/cas/api/protected/otpAuthn/verifyToken":
			return importParserResponse(r, http.StatusOK, `{"code":200,"data":{"result":false,"errorMessage":"wrong code"}}`), nil
		default:
			t.Fatalf("unexpected request after rejected OTP: %s", r.URL)
			return nil, nil
		}
	})}
	page := ustc.CASLoginPage{URL: "https://id.ustc.edu.cn/cas/login", Execution: "flow", UserID: "school-user"}
	_, _, err := completeCASOTP(t.Context(), client, page, Credentials{TOTP: "123456"})
	if err == nil || !strings.Contains(err.Error(), "wrong code") {
		t.Fatalf("rejected OTP error = %v", err)
	}
}

func assertCSRF(t *testing.T, r *http.Request) {
	t.Helper()
	key := r.Header.Get("Csrf-Key")
	encoded := base64.StdEncoding.EncodeToString([]byte(key))
	half := len(encoded) / 2
	digest := md5.Sum([]byte(encoded[:half] + encoded + encoded[half:]))
	if len(key) != 32 || r.Header.Get("Csrf-Value") != hex.EncodeToString(digest[:]) {
		t.Fatalf("invalid CSRF headers: %v", r.Header)
	}
}
