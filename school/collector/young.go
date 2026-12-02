package collector

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode"
)

const (
	youngHost            = "young.ustc.edu.cn"
	youngOrigin          = "https://" + youngHost
	youngCASCallbackPath = "/login/sc-wisdom-group-learning/"
	youngCASService      = youngOrigin + youngCASCallbackPath
	youngSessionURL      = YoungAPIBase + "/cas/client/checkSsoLogin"
	YoungAPIBase         = youngOrigin + "/login/wisdom-group-learning-bg"
	YoungSignUpURL       = youngCASService + "myproject/SignUp"
	YoungTokenStorageKey = "pro__Access-Token-zsxc-base"
	YoungTreePath        = "/sysdepart/sysDepart/queryTreeList"
	YoungActivePath      = "/mobile/item/enrolmentList"
	YoungEndedPath       = "/mobile/item/endList"
)

func YoungEventsURL(list string, page, size int) (string, error) {
	var endpoint string
	switch list {
	case "active":
		endpoint = YoungActivePath
	case "ended":
		endpoint = YoungEndedPath
	default:
		return "", errors.New("unknown Young event list")
	}
	if page < 1 || size < 1 {
		return "", errors.New("Young page and page size must be positive")
	}
	return fmt.Sprintf("%s%s?pageNo=%d&pageSize=%d", YoungAPIBase, endpoint, page, size), nil
}

func youngRequest(operation string, args json.RawMessage) (Request, error) {
	switch operation {
	case "young.signup":
		return get(YoungSignUpURL), nil
	case "young.sso":
		return get("https://passport.ustc.edu.cn/login?service=" + url.QueryEscape(youngCASService)), nil
	case "young.session_exchange":
		var input struct {
			CallbackURL string `json:"callback_url"`
		}
		if err := decodeArgs(args, &input); err != nil {
			return Request{}, err
		}
		callback, err := url.Parse(input.CallbackURL)
		if err != nil || callback.Scheme != "https" || !strings.EqualFold(callback.Host, youngHost) ||
			callback.User != nil || callback.EscapedPath() != youngCASCallbackPath || callback.Fragment != "" {
			return Request{}, errors.New("unexpected Young CAS callback")
		}
		query, err := url.ParseQuery(callback.RawQuery)
		tickets := query["ticket"]
		if err != nil || len(tickets) != 1 || strings.TrimSpace(tickets[0]) == "" {
			return Request{}, errors.New("Young CAS callback requires one ticket")
		}
		params := url.Values{"service": {youngCASService}, "ticket": tickets}
		request := get(youngSessionURL + "?" + params.Encode())
		request.Headers = map[string]string{"Accept": "application/json", "Referer": youngCASService}
		return request, nil
	case "young.tree":
		return get(YoungAPIBase + YoungTreePath), nil
	case "young.tree_request":
		var input struct {
			Token     string `json:"token"`
			Timestamp int64  `json:"timestamp_ms"`
		}
		if err := decodeArgs(args, &input); err != nil {
			return Request{}, err
		}
		return YoungTreeRequest(input.Token, input.Timestamp)
	case "young.events":
		var input struct {
			List string `json:"list"`
			Page int    `json:"pageNo"`
			Size int    `json:"pageSize"`
		}
		if err := decodeArgs(args, &input); err != nil {
			return Request{}, err
		}
		endpoint, err := YoungEventsURL(input.List, input.Page, input.Size)
		if err != nil {
			return Request{}, err
		}
		return get(endpoint), nil
	default:
		return Request{}, errors.New("unknown Young operation")
	}
}

func youngDecision(operation string, args json.RawMessage) (any, error) {
	switch operation {
	case "young.session_token":
		var input struct {
			Payload json.RawMessage `json:"payload"`
		}
		if err := decodeArgs(args, &input); err != nil {
			return nil, err
		}
		var response struct {
			Success bool `json:"success"`
			Result  struct {
				Token string `json:"token"`
			} `json:"result"`
		}
		if err := json.Unmarshal(input.Payload, &response); err != nil {
			return nil, errors.New("invalid Young session response")
		}
		token := response.Result.Token
		if !response.Success || token == "" || strings.ContainsFunc(token, func(r rune) bool {
			return unicode.IsSpace(r) || unicode.IsControl(r)
		}) {
			return nil, errors.New("Young session response has no valid token")
		}
		return token, nil
	case "young.browser":
		return map[string]any{
			"api_url":           YoungAPIBase + "/",
			"tree_path":         YoungTreePath,
			"tree_max_bytes":    YoungTreeMaxBytes,
			"token_storage_key": YoungTokenStorageKey,
			"auth_header":       "x-access-token",
		}, nil
	case "young.references":
		var input struct {
			Records []map[string]any `json:"records"`
		}
		if err := decodeArgs(args, &input); err != nil {
			return nil, err
		}
		ids, complete := YoungReferencedIDs(input.Records)
		return map[string]any{"ids": ids, "complete": complete}, nil
	case "young.tree_names":
		var input struct {
			Payload    json.RawMessage `json:"payload"`
			References []string        `json:"references"`
		}
		if err := decodeArgs(args, &input); err != nil {
			return nil, err
		}
		return YoungReferencedTreeNames(input.Payload, input.References)
	case "young.event_page":
		var input struct {
			Payload    json.RawMessage `json:"payload"`
			List       string          `json:"list"`
			PageSize   int             `json:"page_size"`
			PriorTotal *int            `json:"prior_total"`
			PriorIDs   []string        `json:"prior_ids"`
		}
		if err := decodeArgs(args, &input); err != nil {
			return nil, err
		}
		page, err := InspectYoungEventPage(input.Payload, input.List)
		if err != nil {
			return nil, err
		}
		if input.PageSize == 0 {
			return page, nil
		}
		done, err := validateYoungPageSequence(page, input.List, input.PageSize, input.PriorTotal, input.PriorIDs)
		return struct {
			YoungEventPage
			Done bool `json:"done"`
		}{page, done}, err
	default:
		return nil, errors.New("unknown Young browser operation")
	}
}
