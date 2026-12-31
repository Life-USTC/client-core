package school

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Life-USTC/client-core/ustc"
)

var schoolRSAPublicKey = `-----BEGIN PUBLIC KEY-----
MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEAjVr1zKwohU3xA0afprWL
SQvIymaSH/V27MedFc+CecXSnORIFMAp4uEIb4taDq/2X4eMeTI66Mu/rB5GKSFDb
ExF2Gu4NaO/CNDpf1gHMScUrIFCh4CDqzBnx17kclvezLkIK0T8FVa4cRsINvzjbn
A6jUSMaf6Fm1n9wTAtW6QYBjssGOEtCj+c38PTBdFMmJbXp3brt1tEBesz6lb3Fjp
76FGvDZ08xtYG8fxYPuiMwKU04eS+mcX/BunwgpU3zwekHYB+PWRIvq0lBry9Wms2
5sJE5T/RAv5fEuMLbBkfcZK3+7ivSZthTmPpr2Ap/ji70ZZ6u2jvR5VJq+LJHQIDA
QAB
-----END PUBLIC KEY-----`

func completeCASOTP(ctx context.Context, client *http.Client, page ustc.CASLoginPage, creds Credentials) (*url.URL, []byte, error) {
	if page.UserID == "" {
		return nil, nil, fmt.Errorf("school OTP page omitted the user id")
	}
	code, err := ustc.CurrentOTP(creds.TOTP, time.Now())
	if err != nil {
		return nil, nil, fmt.Errorf("invalid school TOTP source")
	}
	aesKey, headers, err := schoolEncryptedHeaders()
	if err != nil {
		return nil, nil, err
	}
	plaintext, _ := json.Marshal(map[string]string{"userId": page.UserID})
	ciphertext, err := ustc.EncryptCASValue(string(plaintext), aesKey)
	if err != nil {
		return nil, nil, err
	}
	base := casAPIBase(page.URL)
	body, err := schoolRawRequest(ctx, client, http.MethodPost, base+"/api/protected/otpAuthn/checkUser", page.URL, []byte(ciphertext), headers)
	if err != nil {
		return nil, nil, err
	}
	body, err = decryptSchoolJSON(body, aesKey)
	if err != nil {
		return nil, nil, err
	}
	var checked struct {
		Code int `json:"code"`
		Data struct {
			HasSecret    bool   `json:"hasSecret"`
			UserObjectID string `json:"userObjectId"`
			ErrorMessage string `json:"errorMessage"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &checked); err != nil {
		return nil, nil, fmt.Errorf("decode school OTP user response: %w", err)
	}
	if checked.Code != http.StatusOK || !checked.Data.HasSecret || checked.Data.UserObjectID == "" {
		return nil, nil, fmt.Errorf("school OTP user is not enrolled: %s", checked.Data.ErrorMessage)
	}
	csrf, err := schoolCSRFHeaders()
	if err != nil {
		return nil, nil, err
	}
	var verified struct {
		Code int `json:"code"`
		Data struct {
			Result       bool   `json:"result"`
			SessionCode  string `json:"sessionCode"`
			ErrorMessage string `json:"errorMessage"`
		} `json:"data"`
	}
	if err := schoolJSONRequestHeaders(ctx, client, http.MethodPost, base+"/api/protected/otpAuthn/verifyToken", page.URL, map[string]string{
		"userObjectId": checked.Data.UserObjectID, "token": code,
	}, &verified, csrf); err != nil {
		return nil, nil, err
	}
	if verified.Code != http.StatusOK || !verified.Data.Result || verified.Data.SessionCode == "" {
		return nil, nil, fmt.Errorf("school OTP was rejected: %s", verified.Data.ErrorMessage)
	}
	form := url.Values{}
	form.Set("type", "otpLogin")
	form.Set("_eventId", "submit")
	form.Set("geolocation", "")
	form.Set("execution", page.Execution)
	form.Set("captcha_code", "")
	form.Set("username", creds.Username)
	form.Set("password", code+","+verified.Data.SessionCode)
	form.Set("trustDevice", fmt.Sprintf("%t", creds.TrustDevice))
	return submitCASLogin(ctx, client, page, form)
}

func casAPIBase(rawURL string) string {
	parsed, _ := url.Parse(rawURL)
	return parsed.Scheme + "://" + parsed.Host + "/cas"
}

func schoolCSRFHeaders() (http.Header, error) {
	key, err := schoolRandomString(32)
	if err != nil {
		return nil, err
	}
	encoded := base64.StdEncoding.EncodeToString([]byte(key))
	half := len(encoded) / 2
	value := encoded[:half] + encoded + encoded[half:]
	digest := md5.Sum([]byte(value))
	return http.Header{
		"Csrf-Key":   []string{key},
		"Csrf-Value": []string{hex.EncodeToString(digest[:])},
	}, nil
}

func schoolEncryptedHeaders() (string, http.Header, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", nil, err
	}
	aesKey := base64.StdEncoding.EncodeToString(raw)
	block, _ := pem.Decode([]byte(schoolRSAPublicKey))
	if block == nil {
		return "", nil, fmt.Errorf("invalid school RSA public key")
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return "", nil, err
	}
	publicKey, ok := parsed.(*rsa.PublicKey)
	if !ok {
		return "", nil, fmt.Errorf("invalid school RSA public key type")
	}
	encrypted, err := rsa.EncryptPKCS1v15(rand.Reader, publicKey, []byte(aesKey))
	if err != nil {
		return "", nil, err
	}
	headers, err := schoolCSRFHeaders()
	if err != nil {
		return "", nil, err
	}
	headers.Set("hasCrypto", "true")
	headers.Set("privateKey", base64.StdEncoding.EncodeToString(encrypted))
	headers.Set("Accept", "application/json, text/plain, */*")
	return aesKey, headers, nil
}

func schoolRawRequest(ctx context.Context, client *http.Client, method, rawURL, referer string, body []byte, headers http.Header) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, rawURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", schoolUserAgent)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Referer", referer)
	if parsed, err := url.Parse(referer); err == nil {
		req.Header.Set("Origin", parsed.Scheme+"://"+parsed.Host)
	}
	for name, values := range headers {
		for _, value := range values {
			req.Header.Add(name, value)
		}
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode >= 300 {
		return nil, responseError(res)
	}
	return io.ReadAll(io.LimitReader(res.Body, 4<<20))
}

func decryptSchoolJSON(ciphertext []byte, key string) ([]byte, error) {
	value := strings.TrimSpace(string(ciphertext))
	for range 5 {
		if strings.HasPrefix(value, "{") || strings.HasPrefix(value, "[") {
			return []byte(value), nil
		}
		decrypted, err := ustc.DecryptCASValue(value, key)
		if err != nil {
			return nil, fmt.Errorf("decrypt school OTP response: %w", err)
		}
		value = strings.TrimSpace(decrypted)
	}
	if strings.HasPrefix(value, "{") || strings.HasPrefix(value, "[") {
		return []byte(value), nil
	}
	return nil, fmt.Errorf("school OTP response was not JSON")
}

func schoolRandomString(length int) (string, error) {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	raw := make([]byte, length)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	for index := range raw {
		raw[index] = alphabet[int(raw[index])%len(alphabet)]
	}
	return string(raw), nil
}
