// Package portal implements token-only school authentication using caller-owned
// HTTP operations. Tokens and identity data are never included in errors.
package portal

import (
	"encoding/json"
	"errors"
	"net/url"
	"strings"
)

const Origin = "https://id.ustc.edu.cn"
const UserURL = Origin + "/gate/getUser"

var (
	ErrToken     = errors.New("portal token is invalid or expired; replace USTC_PORTAL_TOKEN")
	ErrIdentity  = errors.New("requested school identity is missing or ambiguous")
	ErrSwitch    = errors.New("school identity switch did not establish the requested account")
	ErrTransport = errors.New("portal authentication transport failed")
)

type Identity struct {
	ID       string `json:"identityId"`
	Category string `json:"identityCategoryCode"`
	Account  string `json:"value"`
}
type User struct {
	ID      string `json:"objectId"`
	Account string `json:"username"`
}

// EntryURL contains a credential. Callers must neither log it nor persist it.
func EntryURL(token string) (string, error) {
	if strings.TrimSpace(token) == "" || len(token) > 16384 || strings.ContainsAny(token, "\r\n") {
		return "", ErrToken
	}
	target := Origin + "/cas/clientredirect?" + url.Values{"client_name": {"ssoOauth"}, "service": {Origin + "/gate/cas-success"}}.Encode()
	// The app encodes the target twice before sending it to direct-third-url.
	return "https://i.ustc.edu.cn/common/direct-third-url?" + url.Values{"token": {token}, "url": {url.QueryEscape(target)}}.Encode(), nil
}
func Category(value string) (string, error) {
	switch value {
	case "undergraduate":
		return "02", nil
	case "graduate":
		return "03", nil
	}
	return "", errors.New("USTC_IDENTITY must be undergraduate or graduate")
}
func Select(payload json.RawMessage, category string) (Identity, error) {
	ids, err := parseIdentities(payload)
	if err != nil {
		return Identity{}, err
	}
	return selectIdentity(ids, category)
}

func parseIdentities(payload json.RawMessage) ([]Identity, error) {
	var response struct {
		Code int `json:"code"`
		Data struct {
			Identities []Identity `json:"identities"`
		} `json:"data"`
	}
	if json.Unmarshal(payload, &response) != nil || response.Code != 200 || response.Data.Identities == nil {
		return nil, ErrIdentity
	}
	return response.Data.Identities, nil
}

func selectIdentity(ids []Identity, category string) (Identity, error) {
	var matches []Identity
	for _, id := range ids {
		if id.Category == category && id.ID != "" && id.Account != "" {
			matches = append(matches, id)
		}
	}
	if len(matches) != 1 {
		return Identity{}, ErrIdentity
	}
	return matches[0], nil
}

func Matches(user User, id Identity) bool {
	return user.ID == id.ID && strings.EqualFold(user.Account, id.Account)
}

// AllowedNavigation constrains credential-bearing HTTP navigation to the
// authentication origins. Service sessions are established only after Authenticate.
func AllowedNavigation(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	switch strings.ToLower(u.Host) {
	case "i.ustc.edu.cn", "portal.ustc.edu.cn", "id.ustc.edu.cn", "passport.ustc.edu.cn":
		return true
	}
	return false
}
