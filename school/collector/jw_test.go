package collector

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestJWCollectorRequest(t *testing.T) {
	cases := []struct {
		operation, args, url string
		method               string
		headers              map[string]string
		body                 any
	}{
		{operation: "jw.sso", url: "https://jw.ustc.edu.cn/ucas-sso/login", method: http.MethodGet},
		{operation: "jw.course_select", url: "https://jw.ustc.edu.cn/for-std/course-select", method: http.MethodGet},
		{
			operation: "jw.lesson_index", args: `{"user_id":"00123"}`,
			url: "https://jw.ustc.edu.cn/for-std/lesson-search/index/00123", method: http.MethodGet,
		},
		{
			operation: "jw.lesson_page", args: `{"semester_id":"461","user_id":"00123","page":2}`,
			url: "https://jw.ustc.edu.cn/for-std/lesson-search/semester/461/search/00123?queryPage__=2%2C200", method: http.MethodGet,
			headers: map[string]string{
				"accept": "application/json", "x-requested-with": "XMLHttpRequest",
				"referer": "https://jw.ustc.edu.cn/for-std/lesson-search/index/00123",
			},
		},
		{
			operation: "jw.lesson_source", args: `{"semester_id":"461","user_id":"00123"}`,
			url: "https://jw.ustc.edu.cn/for-std/lesson-search/semester/461", method: http.MethodGet,
		},
		{
			operation: "jw.schedule", args: `{"lesson_ids":[42,521]}`,
			url: "https://jw.ustc.edu.cn/ws/schedule-table/datum", method: http.MethodPost,
			body: map[string][]string{"lessonIds": {"42", "521"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.operation, func(t *testing.T) {
			got, err := jwRequest(tc.operation, json.RawMessage(tc.args))
			if err != nil {
				t.Fatal(err)
			}
			want := Request{Method: tc.method, URL: tc.url, Headers: tc.headers, JSON: tc.body}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("request = %#v, want %#v", got, want)
			}
		})
	}
	for _, args := range []string{
		`{"semester_id":"../../461","user_id":"123","page":1}`,
		`{"semester_id":"461","user_id":"123/path","page":1}`,
		`{"semester_id":"461","user_id":"123","page":0}`,
	} {
		if _, err := jwRequest("jw.lesson_page", json.RawMessage(args)); err == nil {
			t.Errorf("accepted invalid pagination arguments %s", args)
		}
	}
}

func TestJWCollectorDecision(t *testing.T) {
	cases := []struct {
		name, operation, args string
		result                any
		message               string
	}{
		{
			name: "course select account redirect", operation: "jw.user_id",
			args: `{"url":"https://jw.ustc.edu.cn/for-std/course-select/info/00123/?a=b"}`, result: "00123",
		},
		{
			name: "foreign account redirect", operation: "jw.user_id",
			args: `{"url":"https://passport.ustc.edu.cn/for-std/course-select/123"}`, message: "not authenticated",
		},
		{
			name: "number on unrelated JW route", operation: "jw.user_id",
			args: `{"url":"https://jw.ustc.edu.cn/login/123"}`, message: "not authenticated",
		},
		{
			name: "semester options", operation: "jw.semesters",
			args:   `{"html":"<select id='no'><option value='8'>Ignore</option></select><select id='semester'><option value='461'> 2026年秋季学期 </option><optgroup><option value='401'>A &amp; B</option></optgroup></select>"}`,
			result: [][2]string{{"461", "2026年秋季学期"}, {"401", "A & B"}},
		},
		{
			name: "duplicate semester options", operation: "jw.semesters",
			args:    `{"html":"<select id='semester'><option value='461'>Autumn</option><option value='461'>Winter</option></select>"}`,
			message: "duplicate semester IDs",
		},
		{
			name: "last roster page", operation: "jw.validate_lesson_page",
			args: `{"page":2,"rows":1,"info":{"currentPage":2,"rowsInPage":1,"rowsPerPage":200,"totalRows":201,"totalPages":2}}`,
		},
		{
			name: "empty roster with missing total pages", operation: "jw.validate_lesson_page",
			args: `{"page":1,"rows":0,"info":{"currentPage":1,"rowsInPage":0,"rowsPerPage":200,"totalRows":0}}`, message: "Invalid JW lesson-search pagination",
		},
		{
			name: "numeric string in strict page metadata", operation: "jw.validate_lesson_page",
			args: `{"page":1,"rows":1,"info":{"currentPage":1,"rowsInPage":1,"rowsPerPage":200,"totalRows":"1","totalPages":1}}`, message: "Invalid JW lesson-search pagination",
		},
		{
			name: "extra field in strict page metadata", operation: "jw.validate_lesson_page",
			args: `{"page":1,"rows":1,"info":{"currentPage":1,"rowsInPage":1,"rowsPerPage":200,"totalRows":1,"totalPages":1,"unknown":null}}`, message: "Invalid JW lesson-search pagination",
		},
		{
			name: "noncanonical key in strict page metadata", operation: "jw.validate_lesson_page",
			args: `{"page":1,"rows":1,"info":{"currentPage":1,"rowsInPage":1,"rowsPerPage":200,"TOTALROWS":1,"totalPages":1}}`, message: "Invalid JW lesson-search pagination",
		},
		{
			name: "changed totals", operation: "jw.validate_lesson_pages",
			args: `{"totals":[2,3],"lesson_ids":[1,2]}`, message: "changed during pagination",
		},
		{
			name: "duplicate lessons", operation: "jw.validate_lesson_pages",
			args: `{"totals":[2],"lesson_ids":[1,1]}`, message: "changed during pagination",
		},
		{
			name: "complete schedule", operation: "jw.validate_schedule",
			args: `{"semester_id":"461","chunk":0,"requested":[1,2],"lessons":[2,1],"schedules":[1,1],"groups":[]}`,
		},
		{
			name: "schedule missing lessons", operation: "jw.validate_schedule",
			args: `{"semester_id":"461","chunk":0,"requested":[1,2],"lessons":[2],"schedules":[1],"groups":[]}`, message: "unexpected lesson IDs",
		},
		{
			name: "schedule missing groups", operation: "jw.validate_schedule",
			args: `{"semester_id":"461","chunk":0,"requested":[1,2],"lessons":[2,1],"schedules":[1]}`, message: "schedule/group list is incomplete",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := jwDecision(tc.operation, json.RawMessage(tc.args))
			if tc.message != "" {
				if err == nil || !strings.Contains(err.Error(), tc.message) {
					t.Fatalf("error = %v, want %q", err, tc.message)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(result, tc.result) {
				t.Fatalf("decision = %#v, %v, want %#v", result, err, tc.result)
			}
		})
	}
}
