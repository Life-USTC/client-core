package portal_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"reflect"
	"strings"
	"testing"

	"github.com/Life-USTC/client-core/school/portal"
)

type publicResponseTransport func(*http.Request) (*http.Response, error)

func (f publicResponseTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestPublicQueryDecoding(t *testing.T) {
	t.Parallel()
	const openHours = `<div class="post-body"><p>节假日另行通知</p>
	<table><caption>西区图书馆</caption><tr><th colspan="2">开放时间</th></tr>
	<tr><td>阅览区</td><td>08:00—22:00</td></tr></table></div>`
	const collections = `<div class="post-body"><table><caption>东区图书馆</caption>
	<tr><th>楼层</th><th>文献类别</th></tr>
	<tr><td>三楼</td><td>自然科学</td></tr></table></div>`
	const faculty = `{"pageindex":1,"totalnum":3,"totalpage":2,"teacherData":[
	{"teacherName":"<b>示例教师</b>","collegeName":"示例学院","unit":"物理系","prorank":"教授",
	 "url":"http://faculty.ustc.edu.cn/example/zh_CN/?tracking=1#profile"}]}`
	const article = `{"id":"article-1","doi":" 10.0000/example ","titleEn":"<b>Measurement</b>",
	"keywords":[{"keywordCn":"测量","keywordEn":"measurement"}]}`
	const articlePage = `{"result":"success","data":{"pagerFilter":{"currentpage":2,"maxresult":1,
	"totalrecord":2,"totalpage":2,"records":[`
	const recommended = articlePage + `{"data":` + article + `}]}}}`
	const cited = articlePage + article + `]}}}`
	const topics = articlePage + `{"id":"topic-1","virtualTopicNameCn":"<b>材料</b>",
	"virtualTopicIntroductionEn":"<p>New materials</p>","count":7}]}}}`
	const courses = `{"code":200,"total":8,"rows":[{"id":12,"name":"材料导论","coverImage":"/images/cover.jpg?tracking=1#cover",
	"lecturer":"示例教师","viewCount":9}]}`
	const bus = `{"code":0,"data":{"cate":{"id":3,"title":"校园班车"},
	"isHoliday":true,"serverTime":"2026-12-27 07:00:00","points":["东区","西区"],
	"directions":[{"from":"东区","to":"西区",
	"workdayTrips":[{"time":"07:30","is_bus":0,"remarks":""}],
	"holidayTrips":[{"time":"08:15","is_bus":1,"remarks":"示例班次"}]}]}}`
	const pagedInput = `{"page":2,"pageSize":1}`
	articleResult := portal.JournalArticle{
		ID: "article-1", DOI: "10.0000/example", TitleEn: "Measurement",
		Keywords: []portal.JournalKeyword{{Zh: "测量", En: "measurement"}},
	}
	tests := []struct {
		name, host, path, method, body, input string
		params                                map[string]string
		want                                  any
	}{
		{
			name: "library.hours", host: "lib.ustc.edu.cn", path: "/本馆概况/日常开放时间/",
			method: http.MethodGet, body: openHours, input: "{}",
			want: portal.LibraryInfo{
				Notes: "节假日另行通知",
				Tables: []portal.PublishedTable{{
					Caption: "西区图书馆",
					Rows: [][]portal.PublishedTableCell{
						{{Text: "开放时间", Header: true, ColSpan: 2, RowSpan: 1}},
						{{Text: "阅览区", ColSpan: 1, RowSpan: 1}, {Text: "08:00—22:00", ColSpan: 1, RowSpan: 1}},
					},
				}},
			},
		},
		{
			name: "library.collections", host: "lib.ustc.edu.cn", path: "/本馆概况/馆藏分布/",
			method: http.MethodGet, body: collections, input: "{}",
			want: portal.LibraryInfo{Tables: []portal.PublishedTable{{
				Caption: "东区图书馆",
				Rows: [][]portal.PublishedTableCell{
					{{Text: "楼层", Header: true, ColSpan: 1, RowSpan: 1}, {Text: "文献类别", Header: true, ColSpan: 1, RowSpan: 1}},
					{{Text: "三楼", ColSpan: 1, RowSpan: 1}, {Text: "自然科学", ColSpan: 1, RowSpan: 1}},
				},
			}}},
		},
		{
			name: "faculty.search", host: "faculty.ustc.edu.cn", path: "/system/resource/tsites/advancesearch.jsp",
			method: http.MethodGet, body: faculty, input: `{"page":2,"pageSize":2,"name":" 示例 ","research":" 物理 "}`,
			params: map[string]string{"pageindex": "2", "pagesize": "2", "teacherName": "示例", "searchDirection": "物理"},
			want: portal.FacultyPage{Page: 2, Total: 3, TotalPages: 2, Items: []portal.FacultyProfile{{
				Name: "示例教师", College: "示例学院", Unit: "物理系", Rank: "教授",
				Homepage: "https://faculty.ustc.edu.cn/example/zh_CN/",
			}}},
		},
		{
			name: "journal.recommended", host: "just.ustc.edu.cn", path: "/data/article/recommend",
			method: http.MethodPost, body: recommended, input: pagedInput,
			params: map[string]string{"currentpage": "2", "maxresult": "1", "recommendId": "3"},
			want:   portal.JournalPage[portal.JournalArticle]{Page: 2, PageSize: 1, Total: 2, TotalPages: 2, Records: []portal.JournalArticle{articleResult}},
		},
		{
			name: "journal.cited", host: "just.ustc.edu.cn", path: "/data/article/topArticles",
			method: http.MethodPost, body: cited, input: pagedInput,
			params: map[string]string{"currentpage": "2", "max": "1", "type": "top_cited"},
			want:   portal.JournalPage[portal.JournalArticle]{Page: 2, PageSize: 1, Total: 2, TotalPages: 2, Records: []portal.JournalArticle{articleResult}},
		},
		{
			name: "journal.topics", host: "just.ustc.edu.cn", path: "/data/topic/topicList",
			method: http.MethodPost, body: topics, input: pagedInput,
			params: map[string]string{"currentpage": "2", "max": "1", "language": "en", "virtualTopicType": "0"},
			want: portal.JournalPage[portal.JournalTopic]{Page: 2, PageSize: 1, Total: 2, TotalPages: 2, Records: []portal.JournalTopic{{
				ID: "topic-1", ArticleCount: 7, TitleZh: "材料", IntroductionEn: "New materials",
			}}},
		},
		{
			name: "learn.courses", host: "learn.ustc.edu.cn", path: "/api/front/index/selectCourseList",
			method: http.MethodGet, body: courses, input: pagedInput,
			params: map[string]string{"pageNum": "2", "pageSize": "1"},
			want: portal.LearningCoursePage{Total: 8, Rows: []portal.LearningCourse{{
				ID: 12, Name: "材料导论", CoverImage: "https://learn.ustc.edu.cn/images/cover.jpg", Lecturer: "示例教师", ViewCount: 9,
			}}},
		},
		{
			name: "bus.schedule", host: "weixine.ustc.edu.cn", path: "/ustcqy2/web/busTimetable/schedule",
			method: http.MethodGet, body: bus, input: "{}",
			want: portal.CampusBusSchedule{
				Category: portal.BusScheduleCategory{ID: 3, Title: "校园班车"}, IsHoliday: true,
				ServerTime: "2026-12-27 07:00:00", Points: []string{"东区", "西区"},
				Directions: []portal.BusScheduleDirection{{
					From: "东区", To: "西区",
					WorkdayTrips: []portal.BusDeparture{{Time: "07:30", IsBus: 0}},
					HolidayTrips: []portal.BusDeparture{{Time: "08:15", IsBus: 1, Remarks: "示例班次"}},
				}},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			const loginPage = `<!doctype html><title>统一身份认证</title><form><input name="username"><input type="password"></form>`
			contentType := "application/json"
			loginPageError := portal.ErrSession
			if strings.HasPrefix(tt.name, "library.") {
				contentType = "text/html; charset=utf-8"
				loginPageError = portal.ErrResponse
			}
			responses := []struct {
				name, body, contentType string
				status                  int
				wantErr                 error
			}{
				{"service data", tt.body, contentType, http.StatusOK, nil},
				{"login HTML", loginPage, "text/html; charset=utf-8", http.StatusOK, loginPageError},
				{"login redirect", "", "text/html", http.StatusFound, portal.ErrSession},
			}
			for _, resp := range responses {
				t.Run(resp.name, func(t *testing.T) {
					jar, err := cookiejar.New(nil)
					if err != nil {
						t.Fatal(err)
					}
					calls := 0
					transport := publicResponseTransport(func(req *http.Request) (*http.Response, error) {
						calls++
						if req.Method != tt.method || req.URL.Scheme != "https" || req.URL.Host != tt.host || req.URL.Path != tt.path {
							t.Fatalf("unexpected request %s %s", req.Method, req.URL)
						}
						for _, header := range []string{"Cookie", "Token", "X-Access-Token", "Authorization"} {
							if req.Header.Get(header) != "" {
								t.Fatalf("empty session unexpectedly sent %s", header)
							}
						}
						if err := req.ParseForm(); err != nil {
							t.Fatal(err)
						}
						for key, value := range tt.params {
							if got := req.Form.Get(key); got != value {
								t.Errorf("parameter %s = %q, want %q", key, got, value)
							}
						}
						headers := http.Header{"Content-Type": {resp.contentType}}
						if resp.status == http.StatusFound {
							headers.Set("Location", "https://id.ustc.edu.cn/cas/login")
						}
						return &http.Response{
							StatusCode: resp.status, Header: headers,
							Body: io.NopCloser(strings.NewReader(resp.body)), Request: req,
						}, nil
					})
					client := portal.NewClient(&http.Client{Jar: jar, Transport: transport}, "")
					got, err := client.Call(t.Context(), tt.name, json.RawMessage(tt.input))
					if !errors.Is(err, resp.wantErr) {
						t.Fatalf("Call() error = %v, want %v", err, resp.wantErr)
					}
					if calls != 1 {
						t.Fatalf("transport calls = %d, want 1", calls)
					}
					if resp.wantErr == nil && !reflect.DeepEqual(got, tt.want) {
						t.Errorf("Call() = %#v, want %#v", got, tt.want)
					}
				})
			}
		})
	}
}
