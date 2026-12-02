package collector

import (
	"encoding/json"
	"net/url"
	"reflect"
	"testing"
)

func TestServiceRedirectOrigins(t *testing.T) {
	for _, test := range []struct {
		target string
		want   bool
	}{
		{"https://catalog.ustc.edu.cn/ustc_cas_login?ticket=mock", true},
		{"https://id.ustc.edu.cn/cas/login", true},
		{"https://passport.ustc.edu.cn/login", true},
		{"https://jw.ustc.edu.cn/for-std/course-select", false},
		{"https://catalog.ustc.edu.cn.invalid/", false},
		{"https://ignored@catalog.ustc.edu.cn/", false},
		{"https://catalog.ustc.edu.cn:8443/", false},
		{"http://catalog.ustc.edu.cn/", false},
	} {
		t.Run(test.target, func(t *testing.T) {
			if got := ServiceRedirectAllowed(catalogHost, test.target); got != test.want {
				t.Errorf("allowed = %t, want %t", got, test.want)
			}
		})
	}
}

func TestYoungProtocolRetainsIDsAndRejectsPageDrift(t *testing.T) {
	page, err := InspectYoungEventPage([]byte(`{"success":true,"result":{"total":3,"records":[{"id":123},{"id":" a,b "}]}}`), "active")
	if err != nil || page.Total != 3 || !reflect.DeepEqual(page.IDs, []string{"123", "a,b"}) {
		t.Fatalf("first page = %#v, %v", page, err)
	}
	if done, err := validateYoungPageSequence(page, "active", 2, nil, nil); done || err != nil {
		t.Fatalf("partial first page = %t, %v", done, err)
	}
	if _, err := validateYoungPageSequence(YoungEventPage{Total: 4, IDs: []string{"other"}}, "active", 2, &page.Total, page.IDs); err == nil {
		t.Fatal("accepted a changed total")
	}
	if _, err := validateYoungPageSequence(YoungEventPage{Total: 3, IDs: []string{"123"}}, "active", 2, &page.Total, page.IDs); err == nil {
		t.Fatal("accepted a repeated event ID")
	}
	if done, err := validateYoungPageSequence(YoungEventPage{Total: 3, IDs: []string{"other"}}, "active", 2, &page.Total, page.IDs); !done || err != nil {
		t.Fatalf("last page = %t, %v", done, err)
	}
}

func TestStaticServiceRequestProfiles(t *testing.T) {
	events, err := Build("young.events", json.RawMessage(`{"list":"active","pageNo":2,"pageSize":3000}`))
	if err != nil || events.Method != "GET" || events.URL != YoungAPIBase+YoungActivePath+"?pageNo=2&pageSize=3000" {
		t.Fatalf("young.events = %#v, %v", events, err)
	}
	if _, err := YoungEventsURL("//other.invalid", 1, 1); err == nil {
		t.Fatal("Young accepted an unknown event list")
	}
	guest, err := url.Parse(BlackboardGuestURL("https://example.invalid/", "_123_1"))
	if err != nil || guest.Path != "/webapps/login" || guest.Query().Get("action") != "guest_login" ||
		guest.Query().Get("new_loc") != BlackboardLauncherPath+"?type=Course&id=_123_1" {
		t.Fatalf("blackboard guest URL = %v, %v", guest, err)
	}
}
