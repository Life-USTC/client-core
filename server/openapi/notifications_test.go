package openapi_test

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Life-USTC/client-core/server"
	"github.com/Life-USTC/client-core/server/openapi"
)

func TestWorkspaceNotifications(t *testing.T) {
	const host = "https://example.test"
	page, size := int64(1), int64(100)
	delivery := openapi.GetApiWorkspaceNotificationsParamsDeliveryTrue
	req, err := openapi.NewGetApiWorkspaceNotificationsRequest(host, &openapi.GetApiWorkspaceNotificationsParams{
		Delivery: &delivery, Page: &page, PageSize: &size,
	})
	if err != nil {
		t.Fatal(err)
	}
	method, target, err := server.OperationTarget(host, "get-api-workspace-notifications", nil, url.Values{
		"delivery": {"true"}, "page": {"1"}, "pageSize": {"100"},
	})
	if err != nil {
		t.Fatal(err)
	}
	// The generator preserves declaration order, while mobile sorts query keys.
	req.URL.RawQuery = req.URL.Query().Encode()
	if method != http.MethodGet || target != host+"/api/workspace/notifications?delivery=true&page=1&pageSize=100" ||
		req.Method != method || req.URL.String() != target || req.Body != nil {
		t.Fatalf("delivery read diverged: %s %s, %s %s", req.Method, req.URL, method, target)
	}
	reply := func(status int, body string) *http.Response {
		return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}
	}
	result, err := openapi.ParseGetApiWorkspaceNotificationsResponse(reply(http.StatusOK, `{
		"data":[
			{"id":"campus:change","kind":"exam_changed","title":"数学分析","body":"考场更新","bodyEn":"Room updated","sourceId":"001234567890123","createdAt":"2026-12-20T10:05:00+08:00","readAt":null},
			{"id":"campus:reminder","kind":"exam_start","title":"数学分析","body":"即将考试","startsAt":"2026-12-20T12:00:00+08:00","createdAt":"2026-12-20T09:00:00+08:00","coveredAt":"2026-12-20T02:05:00Z"},
			{"id":"old-event","kind":"event_changed","title":"讲座","body":"地点更新","youngId":"event","createdAt":"2026-12-20T08:00:00+08:00"}
		],
		"pagination":{"page":1,"pageSize":100,"total":3,"totalPages":1}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	items := result.JSON200
	if items == nil || len(items.Data) != 3 || items.Pagination.Total != 3 {
		t.Fatal("expected one page of campus and activity notifications")
	}
	change, countdown, activity := items.Data[0], items.Data[1], items.Data[2]
	if change.Id != "campus:change" || change.SourceId == nil || *change.SourceId != "001234567890123" ||
		change.ReadAt != nil || change.BodyEn == nil || *change.BodyEn != "Room updated" ||
		countdown.CoveredAt == nil || !countdown.CoveredAt.Equal(change.CreatedAt) ||
		countdown.StartsAt == nil || countdown.StartsAt.Sub(change.CreatedAt) != 115*time.Minute ||
		activity.Id != "old-event" || activity.YoungId == nil || *activity.YoungId != "event" || activity.CoveredAt != nil {
		t.Fatal("the typed feed lost the source ID, receipt, time or activity identity")
	}

	for _, id := range []string{change.Id, activity.Id} {
		read, err := openapi.NewPostApiWorkspaceNotificationsIdReadRequest(host, id)
		if err != nil {
			t.Fatal(err)
		}
		method, target, err = server.OperationTarget(host, "post-api-workspace-notifications-id-read", map[string]string{"id": id}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if method != http.MethodPost || read.Method != method || read.URL.String() != target || read.URL.Path != "/api/workspace/notifications/"+id+"/read" || read.Body != nil {
			t.Fatalf("receipt diverged: %s %s, %s %s", read.Method, read.URL, method, target)
		}
	}
	receipt, err := openapi.ParsePostApiWorkspaceNotificationsIdReadResponse(reply(http.StatusOK, `{"success":true,"id":"campus:change"}`))
	if err != nil || receipt.JSON200 == nil || !receipt.JSON200.Success || receipt.JSON200.Id != change.Id {
		t.Fatalf("expected the original receipt ID: %v", err)
	}
	missing, err := openapi.ParsePostApiWorkspaceNotificationsIdReadResponse(reply(http.StatusNotFound, `{"error":"Unavailable"}`))
	if err != nil || missing.JSON200 != nil || missing.JSON404 == nil || missing.JSON404.Error != "Unavailable" {
		t.Fatalf("expected a typed rejection without a receipt: %v", err)
	}
}
