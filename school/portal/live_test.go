package portal

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Life-USTC/client-core/school"
)

type liveQuery struct {
	name  string
	input any
	// nonEmpty names a collection that should have at least one result.
	// "$" denotes an array result. Empty allows a legitimate empty result.
	nonEmpty string
}

type liveInputs map[string]any
type liveInput func(liveInputs) any

// TestPortalLive runs each host with an empty session. Authenticated hosts share
// their new session among their own queries. No service response is logged.
func TestPortalLive(t *testing.T) {
	if os.Getenv("USTC_PORTAL_LIVE") != "1" {
		t.Skip("set USTC_PORTAL_LIVE=1 to query the school services")
	}

	page := Page{Page: 1, PageSize: 5}
	day := time.Now().In(time.FixedZone("CST", 8*60*60)).Format(time.DateOnly)
	roomDate := os.Getenv("USTC_PORTAL_ROOM_DATE")
	if roomDate == "" {
		roomDate = day
	}

	hosts := []struct {
		name          string
		authenticated bool
		queries       []liveQuery
	}{
		{homeHost, true, []liveQuery{
			{"home.sections", nil, "$"},
			{"home.navigation", nil, "$"},
			{"home.favorites", nil, ""},
			{"home.recommendations", nil, ""},
			{"home.services", nil, "$"},
			{"home.search", HomeSearchQuery{Keyword: "班车"}, "items"},
			{"home.banners", nil, ""},
			{"home.topics", nil, "$"},
			{"home.topic-detail", liveInput(liveTopic), ""},
			{"home.topic-services", liveInput(liveTopic), ""},
			{"home.shortcuts", nil, ""},
			{"home.recommended-guides", nil, ""},
			{"home.processes", nil, ""},
			{"home.weather", nil, ""},
			{"ai.tags", nil, ""},
			{"ai.directory", AssistantDirectoryQuery{Page: 1, PageSize: 5}, ""},
			{"news.hot", page, ""},
			{"news.detail", liveInput(liveArticle), ""},
			{"news.notices", NewsQuery{Page: 1, PageSize: 5}, ""},
			{"news.reports", NewsQuery{Page: 1, PageSize: 5}, ""},
			{"news.congress-types", page, ""},
			{"portal.releases", nil, ""},
			{"portal.versions", page, ""},
			{"my.messages", nil, ""},
			{"my.calendar", PersonalCalendarQuery{Date: day}, ""},
			{"my.applications", nil, ""},
			{"my.todos", nil, ""},
			{"my.card", nil, ""},
			{"my.library", nil, ""},
			{"my.reservations", nil, ""},
		}},
		{servicesHost, true, []liveQuery{
			{"teaching.directory", nil, "classify"},
			{"graduate.guide", nil, "classify"},
			{"graduate.departure", nil, ""},
			{"help.categories", nil, "categories"},
			{"help.search", liveInput(liveHelpCategory), "$"},
		}},
		{busScheduleHost, true, []liveQuery{
			{"bus.schedule", nil, "directions"},
			{"bus.gaoxin", nil, "periods"},
			{"bus.taihu", nil, "periods"},
			{"bus.gjy", nil, "routes"},
			{"teaching.calendar", nil, ""},
			{"office.meetings", nil, "tables"},
			{"library.services", nil, "$"},
		}},
		{youngHost, true, []liveQuery{
			{"young.active", page, ""},
			{"young.ended", page, "items"},
		}},
		{teachingHost, true, []liveQuery{
			{"teaching.semesters", nil, "$"},
			{"teaching.departments", nil, "$"},
			{"teaching.rooms", ClassroomQuery{Date: roomDate}, ""},
			{"teaching.lessons", liveInput(liveSemester), "$"},
		}},
		{"lib.ustc.edu.cn", false, []liveQuery{
			{"library.hours", nil, "tables"},
			{"library.collections", nil, "tables"},
		}},
		{journalHost, false, []liveQuery{
			{"journal.recommended", page, "records"},
			{"journal.cited", page, "records"},
			{"journal.topics", page, "records"},
		}},
		{learningHost, false, []liveQuery{
			{"learn.zones", nil, "$"},
			{"learn.banners", nil, ""},
			{"learn.categories", nil, "$"},
			{"learn.courses", page, "rows"},
			{"learn.recommended", page, "rows"},
			{"learn.popular", page, "rows"},
			{"learn.zone-courses", LearningZoneQuery{ZoneNum: 2, CourseNum: 3}, "$"},
		}},
		{facultyHost, false, []liveQuery{
			{"faculty.search", FacultyQuery{Page: 1, PageSize: 5}, "items"},
		}},
	}
	token, identity := os.Getenv("USTC_PORTAL_TOKEN"), os.Getenv("USTC_IDENTITY")
	seen := make(map[string]bool)
	for _, host := range hosts {
		for _, query := range host.queries {
			if seen[query.name] {
				t.Fatalf("duplicate live query %s", query.name)
			}
			seen[query.name] = true
		}
		t.Run(host.name, func(t *testing.T) {
			trace := &liveTrace{target: host.name, authenticated: host.authenticated}
			hc := &http.Client{Transport: trace}
			client := NewClient(hc, "")
			wantStarts := 0
			if host.authenticated {
				wantStarts = 1
				if token == "" || identity == "" {
					t.Fatal("set USTC_PORTAL_TOKEN and USTC_IDENTITY for authenticated queries")
				}
				var err error
				client, err = NewAuthenticatedClient(hc, token, identity)
				if err != nil {
					t.Fatalf("create authenticated client: %s", liveError(err))
				}
			}
			t.Logf("queries: %d", len(host.queries))
			results := make(liveInputs)
			for _, query := range host.queries {
				signedOut := false
				t.Run(query.name, func(t *testing.T) {
					// Space out calls to the same production service, especially the
					// portal which fans out personal summaries to other systems.
					if len(results) > 0 {
						time.Sleep(500 * time.Millisecond)
					}
					ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
					defer cancel()
					input := query.input
					if fromResult, ok := input.(liveInput); ok {
						input = fromResult(results)
						if input == nil {
							t.Fatal("no usable parameter from the preceding list")
						}
					}
					trace.stage = "input"
					result, err := client.Call(ctx, query.name, livePayload(t, input))
					if err != nil {
						signedOut = errors.Is(err, ErrSession)
						t.Fatalf("%s failed: %s", trace.stage, liveError(err))
					}
					if trace.stage != "query" || trace.coldStarts != wantStarts {
						t.Fatal("unexpected service host or session initialization")
					}
					checkLiveResult(t, query, result)
					results[query.name] = result
				})
				if signedOut && host.authenticated {
					t.Fatal("aborting further requests for this session")
				}
			}
			t.Logf("CAS starts from empty jar: %d", trace.coldStarts)
		})
	}
	for _, operation := range Operations() {
		if !strings.HasPrefix(operation.Name, "academic.") && !seen[operation.Name] {
			t.Errorf("no live query defined for %s", operation.Name)
		}
	}
}

// Personal academic data uses different services for each program. Opt in
// separately from the nine portal sources, and never log the returned rows.
func TestPortalAcademicLive(t *testing.T) {
	if os.Getenv("USTC_PORTAL_ACADEMIC_LIVE") != "1" {
		t.Skip("set USTC_PORTAL_ACADEMIC_LIVE=1 to verify academic queries")
	}
	client, err := NewAuthenticatedClient(nil, os.Getenv("USTC_PORTAL_TOKEN"), os.Getenv("USTC_IDENTITY"))
	if err != nil {
		t.Fatal("set USTC_PORTAL_TOKEN and USTC_IDENTITY for academic queries")
	}
	var semesterID int
	for _, name := range []string{"academic.semesters", "academic.curriculum", "academic.exams", "academic.scores", "academic.homework"} {
		t.Run(name, func(t *testing.T) {
			query := liveQuery{name: name}
			if name == "academic.curriculum" {
				if semesterID <= 0 {
					t.Fatal("no semester available for the curriculum query")
				}
				query.input = LessonQuery{SemesterID: semesterID}
			}
			ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
			defer cancel()
			result, err := client.Call(ctx, name, livePayload(t, query.input))
			if err != nil {
				t.Fatalf("academic query failed: %s", liveError(err))
			}
			if terms, ok := result.([]school.Semester); ok {
				query.nonEmpty = "$"
				day := time.Now().In(time.FixedZone("CST", 8*60*60)).Format(time.DateOnly)
				for _, term := range terms {
					if term.ID <= 0 {
						continue
					}
					if semesterID == 0 || term.IsLast {
						semesterID = term.ID
					}
					if term.StartDate != "" && term.StartDate <= day && term.EndDate >= day {
						semesterID = term.ID
						break
					}
				}
			}
			checkLiveResult(t, query, result)
		})
	}
}

// Each host runs synchronously on its own transport. Retain only a stage and
// counter, never the URL, credentials or request body.
type liveTrace struct {
	target, stage string
	authenticated bool
	coldStarts    int
}

func (trace *liveTrace) RoundTrip(r *http.Request) (*http.Response, error) {
	host := r.URL.Host
	cookies := r.Header.Get("Cookie") != ""
	young := r.Header.Get("X-Access-Token") != ""
	switch {
	case !trace.authenticated:
		if host != trace.target || cookies || young || r.Header.Get("Token") != "" {
			return nil, ErrSession
		}
		trace.stage = "query"
	case host == homeHost && r.URL.Path == "/common/direct-third-url":
		trace.stage = "CAS bootstrap"
		if cookies || young {
			return nil, ErrSession
		}
		trace.coldStarts++
	case host != trace.target:
		trace.stage = "CAS navigation"
	case host == youngHost && !young:
		trace.stage = "Young callback"
		if strings.HasSuffix(r.URL.Path, "/checkSsoLogin") {
			trace.stage = "Young token exchange"
		}
	case !cookies && !young:
		trace.stage = "service sign-in"
	default:
		trace.stage = "query"
	}
	return http.DefaultTransport.RoundTrip(r)
}

func livePayload(t *testing.T, input any) json.RawMessage {
	t.Helper()
	var payload json.RawMessage
	if input != nil {
		var err error
		payload, err = json.Marshal(input)
		if err != nil {
			t.Fatal("could not encode input")
		}
	}
	return payload
}

func checkLiveResult(t *testing.T, query liveQuery, result any) {
	t.Helper()
	op, ok := Lookup(query.name)
	if !ok {
		t.Fatal("no operation contract")
	}
	contract, err := op.Schema()
	if err != nil {
		t.Fatal("could not generate output schema")
	}
	schema, err := contract.Output.Resolve(nil)
	if err != nil {
		t.Fatal("could not resolve output schema")
	}
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal("could not encode result")
	}
	var decoded any
	if json.Unmarshal(data, &decoded) != nil {
		t.Fatal("could not decode result")
	}
	if err := schema.Validate(decoded); err != nil {
		t.Error("result does not match output schema")
	}
	switch value := decoded.(type) {
	case []any:
		if query.nonEmpty == "$" && len(value) == 0 {
			t.Error("expected at least one record")
		}
		if strings.HasPrefix(query.name, "my.") || strings.HasPrefix(query.name, "academic.") || query.name == "home.favorites" {
			t.Log("array verified")
		} else {
			t.Logf("records: %d", len(value))
		}
	case map[string]any:
		if query.nonEmpty != "" {
			records, _ := value[query.nonEmpty].([]any)
			if len(records) == 0 {
				t.Error("expected at least one record")
			}
			t.Logf("records: %d", len(records))
		} else {
			t.Logf("object fields: %d", len(value))
		}
	default:
		t.Error("expected a business object or array")
	}
	switch v := result.(type) {
	case []HomeServiceGroup:
		count := 0
		for _, g := range v {
			count += len(g.Services)
		}
		if count == 0 {
			t.Error("empty service directory")
		}
		t.Logf("services: %d", count)
	case ClassroomDay:
		tt := v.Timetable
		count := len(tt.Lessons) + len(tt.TempLessons) + len(tt.Occupancy) + len(tt.Exams) + len(tt.MakeupExams) + len(tt.TempExams)
		t.Logf("room slots: %d", count)
	case YoungPage:
		if v.Page != 1 || v.Total < len(v.Items) {
			t.Error("inconsistent page metadata")
		}
		t.Logf("activities: %d", len(v.Items))
	}
}

func liveError(err error) string {
	for _, kind := range []error{
		ErrInput, ErrOperation, ErrSession, ErrTransport, ErrTooLarge, ErrResponse,
		context.Canceled, context.DeadlineExceeded,
	} {
		if errors.Is(err, kind) {
			return kind.Error()
		}
	}
	return "unclassified error"
}

func liveTopic(results liveInputs) any {
	topics, _ := results["home.topics"].([]HomeTopic)
	if len(topics) == 0 {
		return nil
	}
	return HomeTopicQuery{ID: topics[0].ID}
}

func liveArticle(results liveInputs) any {
	news, _ := results["news.hot"].(HotNewsPage)
	dates := slices.Sorted(maps.Keys(news.ByDate))
	for i := len(dates) - 1; i >= 0; i-- {
		if items := news.ByDate[dates[i]]; len(items) > 0 {
			return NewsDetailQuery{ID: items[0].ID}
		}
	}
	return nil
}

func liveHelpCategory(results liveInputs) any {
	help, _ := results["help.categories"].(HelpCategoryList)
	parents := make(map[string]bool)
	for _, category := range help.Categories {
		parents[category.ParentID] = true
	}
	for _, category := range help.Categories {
		if id, err := strconv.Atoi(category.ID); err == nil && id > 0 && !parents[category.ID] {
			return HelpSearch{CategoryID: id}
		}
	}
	return nil
}

func liveSemester(results liveInputs) any {
	semesters, _ := results["teaching.semesters"].([]Semester)
	if len(semesters) == 0 {
		return nil
	}
	// Today's term is preferable to a future term with no published lessons.
	day := time.Now().In(time.FixedZone("CST", 8*60*60)).Format(time.DateOnly)
	latest := ""
	semesterID := 0
	for _, semester := range semesters {
		start := strings.SplitN(semester.Start, "T", 2)[0]
		if start != "" && start <= day && start > latest {
			latest, semesterID = start, semester.ID
		}
	}
	if semesterID == 0 {
		semesterID = semesters[0].ID
	}
	return LessonQuery{SemesterID: semesterID}
}
