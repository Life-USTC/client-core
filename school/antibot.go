package school

import (
	"context"
	"net/http"
	"time"

	"github.com/Life-USTC/client-core/ustc"
)

type antiBotChallenge struct {
	ChallengeID   string           `json:"challengeId"`
	Type          string           `json:"type"`
	ChallengeMode string           `json:"challengeMode"`
	DisplayMode   string           `json:"displayMode"`
	Params        antiBotPowParams `json:"params"`
}

func antiBotDefense(ctx context.Context, client *http.Client, page ustc.CASLoginPage) {
	if page.RiskSystemSwitch != "USTC" {
		return
	}
	var gate struct {
		Data struct {
			Collect           bool   `json:"collect"`
			Policy            string `json:"policy"`
			Reason            string `json:"reason"`
			ChallengeEligible bool   `json:"challengeEligible"`
		} `json:"data"`
	}
	if err := schoolJSONRequest(ctx, client, http.MethodGet, analyticsBaseURL+"/bot/collect/config", page.URL, nil, &gate); err != nil || !gate.Data.Collect {
		return
	}
	payload := antiBotCollectionPayload(page.URL)
	var collected struct {
		Data struct {
			Received   bool   `json:"received"`
			BotTraceID string `json:"botTraceId"`
		} `json:"data"`
	}
	if err := schoolJSONRequest(ctx, client, http.MethodPost, analyticsBaseURL+"/bot/collect", page.URL, map[string]any{
		"scene": "login_page", "antiBotPayload": payload,
	}, &collected); err != nil || !collected.Data.Received || !gate.Data.ChallengeEligible {
		return
	}
	var evaluated struct {
		Data struct {
			Action     string            `json:"action"`
			BotTraceID string            `json:"botTraceId"`
			Challenge  *antiBotChallenge `json:"challenge"`
		} `json:"data"`
	}
	if err := schoolJSONRequest(ctx, client, http.MethodPost, analyticsBaseURL+"/bot/auto/evaluate", page.URL, map[string]any{
		"scene": "login_page", "antiBotPayload": payload, "collectionBotTraceId": collected.Data.BotTraceID,
	}, &evaluated); err != nil || evaluated.Data.Action != "challenge" || evaluated.Data.Challenge == nil {
		return
	}
	challenge := evaluated.Data.Challenge
	if challenge.Type != "pow" || challenge.ChallengeMode != "pow-auto" || challenge.DisplayMode != "invisible" {
		return
	}
	proof, err := solveAntiBotPow(ctx, challenge.Params)
	if err != nil {
		return
	}
	traceID := evaluated.Data.BotTraceID
	if traceID == "" {
		traceID = collected.Data.BotTraceID
	}
	var verified struct {
		Data struct {
			Verified bool `json:"verified"`
		} `json:"data"`
	}
	_ = schoolJSONRequest(ctx, client, http.MethodPost, analyticsBaseURL+"/bot/auto/challenge/verify", page.URL, map[string]any{
		"botTraceId":  traceID,
		"challengeId": challenge.ChallengeID,
		"challengeResult": map[string]any{
			"botTraceId": traceID, "challengeId": challenge.ChallengeID, "type": challenge.Type,
			"result": "success", "proof": proof, "clientTime": time.Now().UnixMilli(), "errorCode": nil,
		},
	}, &verified)
}

func antiBotCollectionPayload(pageURL string) map[string]any {
	keys := []string{
		"collectionNonce", "pageUrl", "android", "browser", "browserEngine", "browserFeatures",
		"browserExtensions", "userAgent", "appVersion", "productSub", "platform", "documentFocus",
		"languages", "internationalization", "highEntropyValues", "rtt", "screenResolution", "cpuCount",
		"memory", "mediaQueries", "multimediaDevices", "keyboard", "plugins", "mimeTypesConsistent",
		"notificationPermissions", "documentElementKeys", "windowExternal", "evalLength", "functionBind",
		"errorTrace", "maths", "toSourceError", "webGL", "webGPU", "canvas", "mediaCodecs",
		"webdriverWritable", "seleniumProperties", "cdp", "playwright", "process", "distinctiveProperties",
		"navigatorPropertyDescriptors", "iframeContext", "workerContext", "ai",
	}
	device := make(map[string]any, len(keys))
	for _, key := range keys {
		device[key] = nil
	}
	device["pageUrl"] = pageURL
	device["userAgent"] = schoolUserAgent
	return map[string]any{
		"sdkVersion": "1.1.1", "scene": "login_page", "clientTime": time.Now().UnixMilli(),
		"collectionStatus": "error", "collectionDurationMs": 0, "device": device,
		"privacy": map[string]bool{
			"rawKeyContentCollected": false, "rawMousePathCollected": false, "passwordContentCollected": false,
		},
	}
}
