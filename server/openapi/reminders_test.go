package openapi_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Life-USTC/client-core/server"
	"github.com/Life-USTC/client-core/server/openapi"
)

func TestQQDeliveries(t *testing.T) {
	const host = "https://example.test"
	since := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	req, err := openapi.NewGetQQNotificationDeliveriesRequest(host, &openapi.GetQQNotificationDeliveriesParams{LegacyChangesSince: &since})
	if err != nil {
		t.Fatal(err)
	}
	stamp := since.Format(time.RFC3339)
	method, target, err := server.OperationTarget(host, "getQQNotificationDeliveries", nil, url.Values{"legacyChangesSince": {stamp}})
	if err != nil || method != http.MethodGet || target != req.URL.String() || req.URL.Path != "/api/workspace/notifications/qq" || req.URL.Query().Get("legacyChangesSince") != stamp {
		t.Fatalf("delivery request: %s %s %s %v", method, target, req.URL, err)
	}
	const item = `"data":[{"id":"reminder:record","kind":"recurring","createdAt":"2026-12-20T01:15:00Z","expiresAt":"2026-12-20T01:20:00Z","title":"实验记录","sourceId":"7","body":"管理周期提醒"}],"pagination":{"page":1,"pageSize":100,"total":1,"totalPages":1}`
	result, err := openapi.ParseGetQQNotificationDeliveriesResponse(reminderReply(200, `{`+item+`,"nextReminderAt":"2026-12-21T01:15:00Z","preference":{"channel":"qq","categories":["recurring","changes"],"version":1,"changesSince":"2026-12-15T12:00:00Z"}}`))
	if err != nil || result.JSON200 == nil {
		t.Fatalf("missing QQ deliveries: %v", err)
	}
	page := result.JSON200
	if page.Preference == nil || page.Preference.Channel != openapi.Qq || page.Preference.Version != 1 ||
		page.Preference.ChangesSince == nil || !page.Preference.ChangesSince.Equal(since) || len(page.Preference.Categories) != 2 || page.Preference.Categories[0] != openapi.NotificationCategoryRecurring ||
		page.NextReminderAt == nil || len(page.Data) != 1 || page.Data[0].Id != "reminder:record" || page.Data[0].Title != "实验记录" || page.NextReminderAt.Sub(page.Data[0].CreatedAt) != 24*time.Hour {
		t.Fatal("missing delivery, consent, or next occurrence")
	}
	const exam = `{"data":[{"id":"campus:exam","kind":"exam_start","sourceId":"5863","examJwId":"901234567891234567","title":"数学分析","createdAt":"2026-12-20T01:14:00Z","expiresAt":"2026-12-21T01:00:00Z","location":"3A204"}],"pagination":{"page":1,"pageSize":100,"total":1,"totalPages":1},"nextReminderAt":null,"preference":null}`
	response, err := openapi.ParseGetQQNotificationDeliveriesResponse(reminderReply(200, exam))
	if err != nil || response.JSON200 == nil || len(response.JSON200.Data) != 1 || response.JSON200.Data[0].ExamJwId == nil || *response.JSON200.Data[0].ExamJwId != "901234567891234567" {
		t.Fatalf("school exam ID lost precision: %v", err)
	}
	legacy, err := openapi.ParseGetQQNotificationDeliveriesResponse(reminderReply(200, `{"data":[],"pagination":{"page":1,"pageSize":100,"total":0,"totalPages":1},"nextReminderAt":null,"preference":null}`))
	if err != nil || legacy.JSON200 == nil || legacy.JSON200.Preference != nil || legacy.JSON200.NextReminderAt != nil {
		t.Fatalf("legacy grant must not imply consent: %v", err)
	}
}

func TestWeatherReminderContract(t *testing.T) {
	const host = "https://example.test"
	settings := openapi.WeatherReminderSchema{
		DailyEnabled: true, DailyQQ: true, DailyTime: "07:30", DailyCampus: openapi.WeatherReminderSchemaDailyCampusBoth,
		RainEnabled: true, RainCampus: openapi.WeatherReminderSchemaRainCampusUstcGaoxin, Version: 3,
	}
	read, err := openapi.NewGetWeatherRemindersRequest(host)
	if err != nil || read.Method != http.MethodGet || read.URL.Path != "/api/workspace/weather-reminders" {
		t.Fatalf("read weather reminders: %v", err)
	}
	write, err := openapi.NewSetWeatherRemindersRequest(host, settings)
	if err != nil || write.Method != http.MethodPut || write.URL.String() != read.URL.String() {
		t.Fatalf("save weather reminders: %v", err)
	}
	defer write.Body.Close()
	var body map[string]any
	if err := json.NewDecoder(write.Body).Decode(&body); err != nil || body["rainQQ"] != false || body["dailyQQ"] != true || body["dailyCampus"] != "both" || body["version"] != float64(3) {
		t.Fatalf("lost rule fields: %v %v", body, err)
	}
	const value = `{"dailyEnabled":true,"dailyQQ":true,"dailyTime":"07:30","dailyCampus":"both","rainEnabled":true,"rainQQ":false,"rainCampus":"ustc-gaoxin","version":3}`
	got, err := openapi.ParseGetWeatherRemindersResponse(reminderReply(200, value))
	if err != nil || got.JSON200 == nil || *got.JSON200 != settings {
		t.Fatalf("weather preferences: %v", err)
	}
	const delivery = `{"data":[{"id":"campus:daily","kind":"weather_daily","sourceId":"both","weather":[{"location":{"key":"ustc-main","name":"本部"},"current":{"temperature":15}},{"location":{"key":"ustc-gaoxin","name":"高新校区"},"current":{"temperature":12}}]}],"pagination":{"total":1}}`
	reply := reminderReply(200, delivery)
	reply.Header.Set("Content-Type", "application/vnd.life-ustc.qq-notifications+json")
	page, err := openapi.ParseGetQQNotificationDeliveriesResponse(reply)
	if err != nil || page.GetApplicationvndLifeUstcQqNotificationsJSON200() == nil || len(page.GetApplicationvndLifeUstcQqNotificationsJSON200().Data) != 1 {
		t.Fatalf("weather delivery: %v", err)
	}
	snapshots := page.GetApplicationvndLifeUstcQqNotificationsJSON200().Data[0].Weather
	if snapshots == nil || len(*snapshots) != 2 || (*snapshots)[1].Location.Key != "ustc-gaoxin" || (*snapshots)[1].Current.Temperature == nil || *(*snapshots)[1].Current.Temperature != 12 {
		t.Fatal("daily weather lost its frozen campus snapshots")
	}
}

func TestReminderAndChannelWrites(t *testing.T) {
	const host = "https://example.test"
	req, err := openapi.NewSetNotificationPreferenceRequest(host, openapi.NotificationPreferenceInput{Channel: openapi.Qq, Categories: []openapi.NotificationCategory{}, Version: 3})
	if err != nil || req.Method != http.MethodPut || req.URL.Path != "/api/workspace/notification-preferences" {
		t.Fatalf("channel update: %v", err)
	}
	var input map[string]any
	if err := json.NewDecoder(req.Body).Decode(&input); err != nil {
		t.Fatal(err)
	}
	categories, ok := input["categories"].([]any)
	if !ok || len(categories) != 0 || input["channel"] != "qq" || input["version"] != float64(3) {
		t.Fatalf("muting must preserve [] and version: %v", input)
	}
	if _, ok := input["legacyChangesSince"]; ok {
		t.Fatal("a regular update included legacy consent")
	}

	const rule = `{"id":7,"text":"实验记录","frequency":"weekly","weekday":0,"timeOfDay":"20:30","timezone":"Asia/Shanghai","endDate":"2027-02-28","paused":false,"version":3,"nextAt":"2026-12-20T12:30:00Z"}`
	created, err := openapi.ParseCreateWorkspaceReminderResponse(reminderReply(200, rule))
	if err != nil || created.JSON200 == nil {
		t.Fatalf("reminder: %v", err)
	}
	r := created.JSON200
	if r.Id != 7 || r.Weekday == nil || *r.Weekday != 0 || r.Frequency != openapi.Weekly || r.NextAt == nil || r.EndDate == nil || r.EndDate.String() != "2027-02-28" {
		t.Fatal("lost local date or Sunday")
	}
	update, err := openapi.NewUpdateWorkspaceReminderRequest(host, r.Id, openapi.WorkspaceReminderUpdateInput{
		Version: r.Version, Text: r.Text, Frequency: openapi.Daily, TimeOfDay: r.TimeOfDay, Timezone: r.Timezone, Paused: true,
	})
	if err != nil || update.Method != "PUT" || update.URL.Path != "/api/workspace/reminders/7" {
		t.Fatalf("update: %v", err)
	}
	var data map[string]json.RawMessage
	if err := json.NewDecoder(update.Body).Decode(&data); err != nil {
		t.Fatal(err)
	}
	if string(data["weekday"]) != "null" || string(data["endDate"]) != "null" || string(data["version"]) != "3" || string(data["paused"]) != "true" {
		t.Fatal("a daily edit must clear a previous weekday and end date")
	}
	del, err := openapi.NewDeleteWorkspaceReminderRequest(host, 7, &openapi.DeleteWorkspaceReminderParams{Version: 3})
	if err != nil || del.Method != "DELETE" || del.URL.String() != host+"/api/workspace/reminders/7?version=3" {
		t.Fatalf("delete: %v", err)
	}
	stale, err := openapi.ParseDeleteWorkspaceReminderResponse(reminderReply(409, `{"error":"Reminder has changed"}`))
	if err != nil || stale.JSON200 != nil || stale.JSON409 == nil || stale.JSON409.Error != "Reminder has changed" {
		t.Fatalf("untyped version conflict: %v", err)
	}
}

func reminderReply(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}
}

func TestCronReminderRepresentation(t *testing.T) {
	const host = "https://example.test"
	const media = "application/vnd.life-ustc.reminders+json"
	expression := "30 8,17 * * MON-FRI"
	input := openapi.ScheduledReminderCreateInput{
		Frequency: openapi.ScheduledReminderFrequencyCron, CronExpression: &expression,
		Text: "实验记录", Timezone: "Asia/Shanghai",
	}
	req, err := openapi.NewCreateWorkspaceReminderRequestWithApplicationVndLifeUstcRemindersPlusJSONBody(host, input)
	if err != nil || req.Method != "POST" || req.URL.Path != "/api/workspace/reminders" {
		t.Fatalf("create cron: %v", err)
	}
	check := func(req *http.Request, paused bool) {
		t.Helper()
		defer req.Body.Close()
		var fields map[string]any
		if err := json.NewDecoder(req.Body).Decode(&fields); err != nil {
			t.Fatal(err)
		}
		_, clock := fields["timeOfDay"]
		day, exists := fields["weekday"]
		if req.Header.Get("Content-Type") != media || fields["frequency"] != "cron" || fields["cronExpression"] != expression || !exists || day != nil || clock || fields["paused"] != paused {
			t.Fatalf("invalid cron request: %v", fields)
		}
	}
	check(req, false)
	const rule = `{"id":7,"text":"实验记录","frequency":"cron","cronExpression":"30 8,17 * * MON-FRI","weekday":null,"timeOfDay":"08:30","timezone":"Asia/Shanghai","endDate":null,"paused":false,"version":3,"nextAt":"2026-12-21T00:30:00Z"}`
	reply := reminderReply(200, `{"data":[`+rule+`],"pagination":{"page":1,"pageSize":20,"total":1,"totalPages":1}}`)
	reply.Header.Set("Content-Type", media)
	result, err := openapi.ParseListWorkspaceRemindersResponse(reply)
	if err != nil || result.JSON200 != nil {
		t.Fatalf("cron must use the extended representation: %v", err)
	}
	page := result.GetApplicationvndLifeUstcRemindersJSON200()
	if page == nil || len(page.Data) != 1 {
		t.Fatal("missing cron rule")
	}
	r := page.Data[0]
	if r.Frequency != input.Frequency || !r.Frequency.Valid() || r.CronExpression == nil || *r.CronExpression != expression || r.NextAt == nil || r.Weekday != nil || r.TimeOfDay != "08:30" {
		t.Fatalf("incomplete cron rule: %+v", r)
	}
	pause, err := openapi.NewUpdateWorkspaceReminderRequestWithApplicationVndLifeUstcRemindersPlusJSONBody(host, r.Id, openapi.ScheduledReminderUpdateInput{
		Version: r.Version, Text: r.Text, Frequency: r.Frequency, CronExpression: r.CronExpression, Timezone: r.Timezone, Paused: true,
	})
	if err != nil || pause.Method != "PUT" || pause.URL.Path != "/api/workspace/reminders/7" {
		t.Fatalf("pause cron: %v", err)
	}
	check(pause, true)
}
