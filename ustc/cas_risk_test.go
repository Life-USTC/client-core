package ustc

import (
	"crypto/aes"
	"encoding/base64"
	"encoding/json"
	"testing"
)

func TestCASLoginFormWithRiskMatchesModernFields(t *testing.T) {
	page := CASLoginPage{
		CryptoKey: "MDEyMzQ1Njc4OWFiY2RlZg==", Execution: "flow",
		RiskSystemSwitch: "USTC", TargetSystem: "sso", SiteID: "sourceId",
	}
	form, err := CASLoginFormWithRisk(page, "user", "password", CASRisk{Token: "fp-token", GroupID: "group"})
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		"targetSystem": "sso", "siteId": "sourceId", "riskEngine": "true", "captcha_code": "",
	} {
		if got := form.Get(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	var risk map[string]any
	decryptCASJSONForTest(t, page.CryptoKey, form.Get("risk_payload"), &risk)
	if risk["token"] != "fp-token" || risk["groupId"] != "group" {
		t.Fatalf("risk payload = %#v", risk)
	}
	var captcha map[string]any
	decryptCASJSONForTest(t, page.CryptoKey, form.Get("captcha_payload"), &captcha)
	if captcha["error"] != true {
		t.Fatalf("captcha payload = %#v", captcha)
	}
	page.RiskSystemSwitch = ""
	legacy, err := CASLoginForm(page, "user", "password")
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"captcha_payload", "risk_payload", "targetSystem", "siteId", "riskEngine"} {
		if legacy.Has(key) {
			t.Errorf("legacy form unexpectedly contains %s", key)
		}
	}
}

func TestCASLoginFormAcceptsCallerCaptchaPayload(t *testing.T) {
	page := CASLoginPage{CryptoKey: "MDEyMzQ1Njc4OWFiY2RlZg==", RiskSystemSwitch: "USTC"}
	form, err := CASLoginFormWithRisk(page, "user", "password", CASRisk{
		CaptchaCode: "1234", CaptchaPayload: map[string]string{"lot_number": "lot", "pass_token": "token"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if form.Get("captcha_code") != "1234" {
		t.Fatalf("captcha_code = %q", form.Get("captcha_code"))
	}
	var payload map[string]string
	decryptCASJSONForTest(t, page.CryptoKey, form.Get("captcha_payload"), &payload)
	if payload["lot_number"] != "lot" || payload["pass_token"] != "token" {
		t.Fatalf("captcha payload = %#v", payload)
	}
}

func decryptCASJSONForTest(t *testing.T, keyBase64, encoded string, output any) {
	t.Helper()
	key, err := base64.StdEncoding.DecodeString(keyBase64)
	if err != nil {
		t.Fatal(err)
	}
	ciphertext, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	plaintext := make([]byte, len(ciphertext))
	for offset := 0; offset < len(ciphertext); offset += block.BlockSize() {
		block.Decrypt(plaintext[offset:offset+block.BlockSize()], ciphertext[offset:offset+block.BlockSize()])
	}
	padding := int(plaintext[len(plaintext)-1])
	if err := json.Unmarshal(plaintext[:len(plaintext)-padding], output); err != nil {
		t.Fatal(err)
	}
}
