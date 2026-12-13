package openapi_test

import (
	"net/http"
	"testing"

	"github.com/Life-USTC/client-core/server"
	"github.com/Life-USTC/client-core/server/openapi"
)

func TestPublicSemesterSectionIndex(t *testing.T) {
	// Both the generated client and the mobile adapter need only the term ID.
	const host = "https://example.test"
	req, err := openapi.NewGetSemesterSectionIndexRequest(host, 461)
	if err != nil {
		t.Fatal(err)
	}
	method, target, err := server.OperationTarget(host, "getSemesterSectionIndex", map[string]string{"jwId": "461"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if method != http.MethodGet || target != host+"/api/catalog/semesters/461/section-index" ||
		req.Method != method || req.URL.String() != target || req.Body != nil {
		t.Fatal("expected a public GET scoped only by semester")
	}

	index, err := server.DecodeModel[openapi.SemesterSectionIndexSchema]([]byte(`{
		"semesterJwId":461,
		"sections":[
			{"jwId":51,"code":"M.01","course":{"code":"M","nameCn":"代数"},"teachers":[{"nameCn":"甲"}]},
			{"jwId":52,"code":"M.01","course":{"code":"M","nameCn":"代数"},"teachers":[]}
		]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if index.SemesterJwId != 461 || len(index.Sections) != 2 {
		t.Fatal("missing term or sections")
	}
	a, b := index.Sections[0], index.Sections[1]
	if a.JwId != 51 || b.JwId != 52 || a.Code != "M.01" || b.Code != a.Code || a.Course.Code != "M" ||
		a.Course.NameCn != "代数" || len(a.Teachers) != 1 || a.Teachers[0].NameCn != "甲" ||
		b.Teachers == nil || len(b.Teachers) != 0 {
		t.Fatal("lost section identities, lesson codes or display names")
	}
}
