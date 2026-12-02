package collector

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestCatalogCollectorRequests(t *testing.T) {
	const origin = "https://catalog.ustc.edu.cn"
	const api = origin + "/api/teach"
	for _, tt := range []struct {
		name, argument, method, url, body string
		revalidate                        bool
	}{
		{"sso", "", http.MethodGet, "https://passport.ustc.edu.cn/login?service=" + origin + "/ustc_cas_login?next=" + origin + "/", "null", false},
		{"semesters", "", http.MethodGet, api + "/semester/list", "null", false},
		{"departments", "", http.MethodGet, api + "/department/college-tree", "null", false},
		{"lessonSourcePrefix", "", http.MethodGet, api + "/lesson/list-for-teach", "null", false},
		{"lessons", `{"semester":"301"}`, http.MethodGet, api + "/lesson/list-for-teach/301", "null", false},
		{"exams", `{"semester":"301"}`, http.MethodGet, api + "/exam/list/301", "null", false},
		{"substitutions", "", http.MethodGet, api + "/course-substitute-pool/list", "null", false},
		{"programTree", "", http.MethodGet, api + "/program/tree", "null", false},
		{"programInfo", `{"id":42}`, http.MethodGet, api + "/program/info/42", "null", false},
		{"moduleInfo", `{"id":42}`, http.MethodGet, api + "/course-module/info/42", "null", false},
		{"searchCourses", "", http.MethodGet, api + "/course/search?keyword=", "null", false},
		{"searchCourses", `{"keyword":"A + 课"}`, http.MethodGet, api + "/course/search?keyword=A+%2B+%E8%AF%BE", "null", false},
		{"courseProfiles", `{"codes":["001357","MATH1006"]}`, http.MethodPost, api + "/course/infos", `{"codes":["001357","MATH1006"]}`, false},
		{"lessonProfiles", `{"codes":["A","B"],"semester":301}`, http.MethodPost, api + "/lesson/infos", `{"codes":["A","B"],"semester":301}`, false},
		{"registryPage", "", http.MethodGet, origin + "/catalog", "null", false},
		{"registryScript", `{"base":"https://catalog.ustc.edu.cn/catalog/","source":"../assets/index.js?v=1","revalidate":true}`, http.MethodGet, origin + "/assets/index.js?v=1", "null", true},
		{"courseGroup", `{"kind":"department","id":"29"}`, http.MethodGet, api + "/course/department/29", "null", false},
		{"courseGroup", `{"kind":"quality","id":""}`, http.MethodGet, api + "/course/quality", "null", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req, err := Build("catalog."+tt.name, json.RawMessage(tt.argument))
			if err != nil {
				t.Fatal(err)
			}
			if req.Method != tt.method || req.URL != tt.url {
				t.Fatalf("got %s %s, want %s %s", req.Method, req.URL, tt.method, tt.url)
			}
			gotBody, err := json.Marshal(req.JSON)
			if err != nil || string(gotBody) != tt.body {
				t.Fatalf("got body %s (%v), want %s", gotBody, err, tt.body)
			}
			var headers map[string]string
			if tt.revalidate {
				headers = map[string]string{"Cache-Control": "no-cache"}
			}
			if !reflect.DeepEqual(req.Headers, headers) {
				t.Fatalf("got headers %v, want %v", req.Headers, headers)
			}
		})
	}
}

func TestCatalogCollectorRejectsInvalidRequestArguments(t *testing.T) {
	for _, tt := range []struct{ name, argument string }{
		{"lessons", `{"semester":"301/../exams"}`},
		{"exams", `{"semester":301}`},
		{"programInfo", `{"id":-1}`},
		{"courseProfiles", `{"codes":"A"}`},
		{"lessonProfiles", `{"codes":["A"]}`},
		{"courseGroup", `{"kind":"quality","id":"1"}`},
		{"courseGroup", `{"kind":"public","id":"1?x=2"}`},
		{"registryScript", `{"base":"https://catalog.ustc.edu.cn/catalog","source":"//other.ustc.edu.cn/foo.js"}`},
		{"registryScript", `{"base":"https://other.ustc.edu.cn/catalog","source":"/foo.js"}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if req, err := Build("catalog."+tt.name, json.RawMessage(tt.argument)); err == nil {
				t.Fatalf("unexpected request %+v", req)
			}
		})
	}
}

func TestCatalogCollectorResponsePolicy(t *testing.T) {
	const origin = "https://catalog.ustc.edu.cn"
	const semesters = origin + "/api/teach/semester/list"
	for _, tt := range []struct {
		name, method, resource, redirect  string
		status                            int
		hasJSON, redirectOK, authenticate bool
	}{
		{"anonymous", http.MethodGet, semesters, "", 200, false, false, false},
		{"same origin", http.MethodGet, semesters, origin + "/data", 307, false, true, false},
		{"different origin", http.MethodGet, semesters, "https://example.org/", 307, false, false, false},
		{"insecure origin", http.MethodGet, semesters, "http://catalog.ustc.edu.cn/data", 307, false, false, false},
		{"cross port", http.MethodGet, semesters, origin + ":444/data", 307, false, false, false},
		{"userinfo", http.MethodGet, semesters, "https://user@catalog.ustc.edu.cn/data", 307, false, false, false},
		{"catalog login", http.MethodGet, semesters, origin + "/ustc_cas_login/?next=/", 302, false, false, true},
		{"passport login", http.MethodGet, semesters, "https://passport.ustc.edu.cn/login", 302, false, false, true},
		{"SSO login", http.MethodGet, semesters, "https://id.ustc.edu.cn/cas/login", 302, false, false, true},
		{"unauthorized", http.MethodGet, semesters, "", 401, false, false, true},
		{"course profiles", http.MethodPost, origin + "/api/teach/course/infos", "", 403, true, false, true},
		{"lesson profiles", http.MethodPost, origin + "/api/teach/lesson/infos", "", 403, true, false, true},
		{"not JSON", http.MethodPost, origin + "/api/teach/lesson/infos", "", 403, false, false, false},
		{"unknown POST", http.MethodPost, origin + "/other", "", 403, true, false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			input, err := json.Marshal(map[string]any{
				"resource": tt.resource, "url": tt.resource, "redirect": tt.redirect,
				"status": tt.status, "method": tt.method, "hasJson": tt.hasJSON,
			})
			if err != nil {
				t.Fatal(err)
			}
			result, err := Decide("catalog.response", input)
			if err != nil {
				t.Fatal(err)
			}
			got, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			var flags map[string]bool
			if err := json.Unmarshal(got, &flags); err != nil {
				t.Fatal(err)
			}
			want := map[string]bool{"followRedirect": tt.redirectOK, "authenticate": tt.authenticate}
			if !reflect.DeepEqual(flags, want) {
				t.Fatalf("got %v, want %v", flags, want)
			}
		})
	}
}

func TestCatalogCollectorParsesStaticBrowserRegistry(t *testing.T) {
	doc := `<html><script src="/legacy.js"></script><script type="module" src="/assets/catalog.js"></script></html>`
	source, err := catalogRegistryModule(doc)
	if err != nil || source != "/assets/catalog.js" {
		t.Fatalf("got module %q (%v)", source, err)
	}
	if _, err := catalogRegistryModule(doc + doc); err == nil {
		t.Fatal("accepted an ambiguous browser module")
	}

	const literal = `[{code:"major-1",type:"school",id:"66+43",name:{cn:"课程",en:"Major \"id:42\""}},{code:"quality",type:"quality",id:"quality",name:{cn:"素质",en:"Quality"}}]`
	const dispatch = `
	switch (kind) {
		case 'school': e='department'; break;
		case 'generic': e='public'; break;
		case 'quality': e='quality'; break;
	}
	const generic = r.find(x=>x.code===route).id.split("+");
	const school = r.find((x)=>x.code===route).id.split("+");
	` + "const paths = [`/api/teach/course/${e}/${id}`,`/api/teach/course/department/${id}`,`/api/teach/course/${e}`];"
	bundle := "const r = " + literal + ";" + dispatch
	entries, err := catalogRegistryEntries(bundle)
	want := []catalogRegistryEntry{
		{RouteKey: "major-1", SourceKind: "department", SourceIDs: []string{"66", "43"}, NameCN: "课程", NameEN: "Major \"id:42\""},
		{RouteKey: "quality", SourceKind: "quality", SourceIDs: []string{""}, NameCN: "素质", NameEN: "Quality"},
	}
	if err != nil || !reflect.DeepEqual(entries, want) {
		t.Fatalf("got %+v (%v), want %+v", entries, err, want)
	}

	for name, script := range map[string]string{
		"head changed":       strings.Replace(bundle, "'public'", "'department'", 1),
		"endpoint changed":   strings.Replace(bundle, "/department/", "/other/", 1),
		"lookup changed":     strings.Replace(bundle, "x=>x.code", "x=>y.code", 1),
		"duplicate source":   strings.Replace(bundle, "66+43", "66+66", 1),
		"ambiguous table":    bundle + "r = [];",
		"mutated table":      bundle + "r.push(other);",
		"computed table":     "const r = " + literal + ".concat(another);" + dispatch,
		"duplicate dispatch": bundle + dispatch,
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := catalogRegistryEntries(script); err == nil {
				t.Fatalf("accepted browser registry %+v", got)
			}
		})
	}
}
