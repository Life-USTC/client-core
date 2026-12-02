package collector

import (
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
)

func TestBlackboardGuestCourseHTML(t *testing.T) {
	const courseID = "_45_1"
	const source = `
		<title>Course  – 课程安排 &amp; 讲义</title>
		<nav>
			<a href="/webapps/blackboard/content/listContent.jsp?course_id=_45_1&amp;content_id=_10_1">课程<strong>讲义</strong></a>
			<a href="/webapps/blackboard/content/listContent.jsp?content_id=_10_1">Duplicate</a>
			<a href="/webapps/blackboard/content/listContent.jsp?course_id=_46_1&amp;content_id=_13_1">Elsewhere</a>
			<a href="/webapps/blackboard/content/listContent.jsp?content_id=_11_1">Exercises</a>
		</nav>
		<ul id="content_listContainer">
			<li id="content:_10_1">
				<h3><span class="reorder">Drag</span><a href="/webapps/blackboard/content/listContent.jsp?course_id=_45_1&amp;content_id=_12_1">Group 1</a></h3>
				<div class="details"><div class="vtbegenerated">Lecture <b>summary</b></div></div>
				<ul><li>Nested layout item</li></ul>
			</li>
			<li>
				<h3>Notes</h3>
				<a href="/bbcswebdav/id/file.pdf">PDF</a>
				<a href="/bbcswebdav/id/file.pdf">Duplicate</a>
			</li>
		</ul>`
	input := blackboardTestArgs(t, map[string]any{"html": source, "course_id": courseID})
	areas, err := blackboardDecision("blackboard.course_menu", input)
	if err != nil {
		t.Fatal(err)
	}
	wantAreas := []blackboardContentArea{{"_10_1", "课程讲义"}, {"_11_1", "Exercises"}, {"_12_1", "Group 1"}}
	if !reflect.DeepEqual(areas, wantAreas) {
		t.Errorf("content areas = %#v, want %#v", areas, wantAreas)
	}
	title, err := blackboardDecision("blackboard.course_title", input)
	if err != nil || !reflect.DeepEqual(title, blackboardOptionalText("课程安排 & 讲义")) {
		t.Errorf("course title = %v, %v", title, err)
	}
	items, err := blackboardDecision("blackboard.content_items", input)
	if err != nil {
		t.Fatal(err)
	}
	wantItems := []blackboardContentItem{
		{
			ItemID: blackboardOptionalText("_10_1"), Title: "Group 1", Kind: "folder", Description: "Lecture summary",
			FolderContentID: blackboardOptionalText("_12_1"), Resources: []blackboardResourceLink{},
		},
		{Title: "Notes", Kind: "file", Resources: []blackboardResourceLink{{"/bbcswebdav/id/file.pdf", "PDF"}}},
	}
	if !reflect.DeepEqual(items, wantItems) {
		t.Errorf("content items = %#v, want %#v", items, wantItems)
	}
}

func TestBlackboardGuestPageDecision(t *testing.T) {
	tests := []struct {
		name, endpoint, body, kind string
		status, items              int
	}{
		{"restricted", "/content", "<main>404</main>", "login", http.StatusForbidden, 0},
		{"login URL", "/nginx_auth/index", "", "login", http.StatusOK, 0},
		{"login form", "/content", `<form><input name="encoded_pw"></form>`, "login", http.StatusOK, 0},
		{"potentially restricted placeholder", "/content", `<h1>找不到<span>资源</span></h1><p>Resource <em>not found</em>.</p>`, "not_found", http.StatusOK, 0},
		{"localisation bundle", "/content", `<script>var password = "resource not found";</script>`, "content", http.StatusOK, 1},
		{"empty", "/content", "", "navigation", http.StatusOK, 0},
		{"error", "/content", "", "error", http.StatusBadGateway, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := blackboardDecision("blackboard.classify_page", blackboardTestArgs(t, map[string]any{
				"url": tc.endpoint, "html": tc.body, "status": tc.status, "item_count": tc.items,
			}))
			if err != nil || got != tc.kind {
				t.Fatalf("page classification = %v, %v, want %q", got, err, tc.kind)
			}
		})
	}
}

func TestBlackboardGuestResourceURL(t *testing.T) {
	got, err := blackboardDecision("blackboard.filename", blackboardTestArgs(t, map[string]any{
		"url": "https://www.bb.ustc.edu.cn/bbcswebdav/folder/%E8%AE%B2%E4%B9%89%20%2F%20slides+.pdf?ticket=ignored",
	}))
	if err != nil || !reflect.DeepEqual(got, blackboardOptionalText("讲义 / slides+.pdf")) {
		t.Fatalf("filename = %v, %v", got, err)
	}
}

func blackboardTestArgs(t *testing.T, args map[string]any) json.RawMessage {
	t.Helper()
	data, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
