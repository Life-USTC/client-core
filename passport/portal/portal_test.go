package portal

import (
	"encoding/json"
	"net/url"
	"testing"
)

func TestEntryAndNavigation(t *testing.T) {
	entry, err := EntryURL("a+b/&?")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(entry)
	if u.Query().Get("token") != "a+b/&?" {
		t.Fatal("token encoding")
	}
	target, err := url.QueryUnescape(u.Query().Get("url"))
	if err != nil {
		t.Fatal(err)
	}
	v, _ := url.Parse(target)
	if v.Query().Get("client_name") != "ssoOauth" || v.Query().Get("service") != Origin+"/gate/cas-success" {
		t.Fatal("incorrect target")
	}
	for _, u := range []string{"http://id.ustc.edu.cn/", "https://id.ustc.edu.cn.evil.test/", "https://x@id.ustc.edu.cn/", "https://id.ustc.edu.cn:8443/", "javascript:alert(1)"} {
		if AllowedNavigation(u) {
			t.Fatalf("allowed %s", u)
		}
	}
	if !AllowedNavigation(UserURL) {
		t.Fatal("rejected user endpoint")
	}
}
func TestSelectDoesNotConflateLifecycleWithIdentity(t *testing.T) {
	// Departed undergraduate identities remain explicit selectable identities.
	raw := json.RawMessage(`{"code":200,"data":{"identities":[{"identityId":"ug","identityCategoryCode":"02","value":"PB123","identityStatusStr":"离校"},{"identityId":"grad","identityCategoryCode":"03","value":"SA123"}]}}`)
	id, err := Select(raw, "02")
	if err != nil || id.ID != "ug" {
		t.Fatal(id, err)
	}
}
