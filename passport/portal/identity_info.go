package portal

import (
	"context"
	"net/http"
	"net/http/cookiejar"
	"time"

	"golang.org/x/net/publicsuffix"
)

// IdentityInfo omits identifiers, account names and credentials. Current is
// empty when the principal does not match a unique supported academic role.
type IdentityInfo struct {
	Current   string   `json:"current,omitempty"`
	Available []string `json:"available"`
}

// InspectIdentity uses a disposable HTTP session to discover the academic roles
// of an existing portal grant. It does not switch accounts or persist cookies.
func InspectIdentity(ctx context.Context, transport http.RoundTripper, token string) (IdentityInfo, error) {
	if err := ctx.Err(); err != nil {
		return IdentityInfo{}, err
	}
	jar, err := cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List})
	if err != nil {
		return IdentityInfo{}, ErrTransport
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	initial, err := startSession(ctx, &http.Client{Transport: transport, Jar: jar}, token)
	if err != nil {
		return IdentityInfo{}, err
	}
	ids, err := parseIdentities(initial.identities)
	if err != nil {
		return IdentityInfo{}, at("identity list", err)
	}
	info := IdentityInfo{Available: []string{}}
	var matches int
	for _, role := range []string{"undergraduate", "graduate"} {
		category, _ := Category(role)
		selected, err := selectIdentity(ids, category)
		if err != nil {
			continue
		}
		info.Available = append(info.Available, role)
		if Matches(initial.principal, selected) {
			info.Current = role
			matches++
		}
	}
	if matches > 1 {
		info.Current = ""
	}
	return info, nil
}
