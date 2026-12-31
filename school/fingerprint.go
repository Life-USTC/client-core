package school

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/Life-USTC/client-core/ustc"
)

const analyticsBaseURL = "https://analytics.ustc.edu.cn"

func fingerprintRisk(ctx context.Context, client *http.Client, page ustc.CASLoginPage) ustc.CASRisk {
	if page.RiskSystemSwitch != "USTC" {
		return ustc.CASRisk{}
	}
	token, groupID, err := fetchFingerprintToken(ctx, client, page.URL)
	if err != nil {
		return ustc.CASRisk{}
	}
	return ustc.CASRisk{Token: token, GroupID: groupID}
}

func fetchFingerprintToken(ctx context.Context, client *http.Client, pageURL string) (string, string, error) {
	now := time.Now()
	device := schoolCookie(client, pageURL, "device")
	if device == "" {
		device = sha256Hex(strconv.FormatInt(now.UnixMilli(), 10))
		setSchoolCookie(client, pageURL, &http.Cookie{
			Name: "device", Value: device, Path: "/", Secure: true, SameSite: http.SameSiteLaxMode,
			Expires: now.AddDate(1, 0, 0),
		})
	}
	remember := schoolCookie(client, pageURL, "rememberToken")
	if remember == "" {
		var raw [32]byte
		if _, err := rand.Read(raw[:]); err != nil {
			return "", "", fmt.Errorf("generate school device token: %w", err)
		}
		remember = hex.EncodeToString(raw[:])
	}
	setSchoolCookie(client, pageURL, &http.Cookie{
		Name: "rememberToken", Value: remember, Path: "/", Secure: true, SameSite: http.SameSiteLaxMode,
		Expires: now.AddDate(0, 0, 14),
	})
	groupID := schoolCookie(client, pageURL, "riskSystemGroupId")
	noticeAck := "0"
	if schoolCookie(client, pageURL, "rbaDeviceNoticeAck") != "" {
		noticeAck = "1"
	}

	fonts, _ := json.Marshal([]string{"Arial", "Courier New", "Times New Roman"})
	memory, _ := json.Marshal(8)
	cores, _ := json.Marshal(runtime.NumCPU())
	timezone, _ := json.Marshal(now.Location().String())
	cpuClass, _ := json.Marshal("unknown")
	platform, _ := json.Marshal("Linux x86_64")
	language, _ := json.Marshal("zh-CN")
	resolution, _ := json.Marshal([]int{720, 1280})
	parts := [][]byte{fonts, memory, cores, timezone, cpuClass, platform, language, resolution}
	fingerprintInput := bytes.Join(parts, nil)
	payload := map[string]any{
		"fonts":                 sha256HexBytes(fonts),
		"deviceMemory":          sha256HexBytes(memory),
		"hardwareConcurrency":   sha256HexBytes(cores),
		"localgroupId":          groupID,
		"timezone":              json.RawMessage(timezone),
		"cpuClass":              sha256HexBytes(cpuClass),
		"platform":              json.RawMessage(platform),
		"language":              json.RawMessage(language),
		"screenResolution":      json.RawMessage(resolution),
		"fingerprint":           sha256HexBytes(fingerprintInput),
		"cookieValue":           device,
		"rememberToken":         remember,
		"noticeAck":             noticeAck,
		"canvasFingerprint":     "error",
		"webglFingerprint":      "webgl_unavailable",
		"maxTouchPoints":        "0",
		"colorDepth":            "24",
		"pixelRatio":            "1",
		"userAgent":             schoolUserAgent,
		"platformAuthenticator": "nonsupport",
	}
	var response struct {
		ResponseToken string `json:"responsetoken"`
	}
	if err := schoolJSONRequest(ctx, client, http.MethodPost, analyticsBaseURL+"/fp", pageURL, payload, &response); err != nil {
		return "", "", err
	}
	if strings.TrimSpace(response.ResponseToken) == "" {
		return "", "", fmt.Errorf("school fingerprint response omitted its token")
	}
	return response.ResponseToken, groupID, nil
}

func schoolCookie(client *http.Client, rawURL, name string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil || client.Jar == nil {
		return ""
	}
	for _, cookie := range client.Jar.Cookies(parsed) {
		if cookie.Name == name {
			return cookie.Value
		}
	}
	return ""
}

func setSchoolCookie(client *http.Client, rawURL string, cookie *http.Cookie) {
	parsed, err := url.Parse(rawURL)
	if err != nil || client.Jar == nil {
		return
	}
	client.Jar.SetCookies(parsed, []*http.Cookie{cookie})
}

func sha256Hex(value string) string {
	return sha256HexBytes([]byte(value))
}

func sha256HexBytes(value []byte) string {
	digest := sha256.Sum256(value)
	return hex.EncodeToString(digest[:])
}
