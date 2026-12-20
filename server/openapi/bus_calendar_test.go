package openapi_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Life-USTC/client-core/server/openapi"
)

func TestBusServiceDate(t *testing.T) {
	const host = "https://example.test"
	for _, bad := range []string{"2026-02-29", "2026-9-1", "2026-09-20T16:00:00Z"} {
		if _, err := openapi.BusServiceDate(bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	for _, want := range []string{"", "2026-12-21", "2028-02-29"} {
		date, err := openapi.BusServiceDate(want)
		if err != nil {
			t.Fatal(err)
		}
		version := "hefei-fall"
		get, err := openapi.NewCatalogBusTimetableGetRequest(host, &openapi.CatalogBusTimetableGetParams{ServiceDate: date, VersionKey: &version})
		if err != nil {
			t.Fatal(err)
		}
		routes, err := openapi.NewCatalogBusRouteSearchRequest(host, &openapi.CatalogBusRouteSearchParams{ServiceDate: date, VersionKey: &version})
		if err != nil {
			t.Fatal(err)
		}
		for _, req := range []*http.Request{get, routes} {
			q := req.URL.Query()
			if q.Has("serviceDate") != (want != "") || q.Get("serviceDate") != want || q.Get("versionKey") != version {
				t.Fatalf("wrong calendar query for %q: %s", want, req.URL)
			}
		}
	}
}

func TestBusOperatingCalendar(t *testing.T) {
	if !openapi.AsiaShanghai.Valid() || openapi.BusOperatingServiceSchemaKind("<nil>").Valid() ||
		openapi.BusOperatingServiceSchemaSeason("<nil>").Valid() {
		t.Fatal("unexpected service enum")
	}
	response := func(body string) *http.Response {
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}
	}
	const reply = `{"service":{"date":"2026-10-01","dayType":"weekday","kind":"holiday","season":"term","status":"scheduled","tables":[{"routeIds":[16,17],"pattern":"off","title":"Finance Institute","from":"2026-09-18","until":"2027-01-15"}]},"trips":[{"serviceInfo":{"added":true,"via":"North Gate"},"stopTimes":[{"estimated":true}]}]}`
	got, err := openapi.ParseCatalogBusCalendarGetResponse(response(reply))
	if err != nil {
		t.Fatal(err)
	}
	s := got.JSON200.Service
	if s == nil || s.Date.Format(time.DateOnly) != "2026-10-01" || s.Kind == nil || *s.Kind != "holiday" || s.Season == nil || *s.Season != "term" || len(s.Tables) != 1 || s.Tables[0].Pattern != "off" || s.Tables[0].RouteIds[0] != 16 {
		t.Fatalf("service metadata: %+v", s)
	}
	trip := got.JSON200.Trips[0]
	if info := trip.ServiceInfo; info == nil || !info.Added || info.Via == nil || *info.Via != "North Gate" || trip.StopTimes[0].Estimated == nil || !*trip.StopTimes[0].Estimated {
		t.Fatalf("trip metadata: %+v", trip)
	}
	legacy, err := openapi.ParseCatalogBusCalendarGetResponse(response(`{"trips":[{"stopTimes":[{"time":"09:40"}]}]}`))
	if err != nil || legacy.JSON200.Service != nil || legacy.JSON200.Trips[0].ServiceInfo != nil || legacy.JSON200.Trips[0].StopTimes[0].Estimated != nil {
		t.Fatalf("recurring response: %+v, %v", legacy, err)
	}
	next, err := openapi.ParseCatalogBusCalendarNextResponse(response(`{
        "service":{"date":"2026-12-20","status":"suspended"},
        "nextService":{"date":"2026-12-21","status":"scheduled"},
        "nextDeparture":{"serviceDate":"2026-12-21","departureTime":"07:10","serviceInfo":{"extra":true,"boarding":"South Gate"}}
    }`))
	if err != nil {
		t.Fatal(err)
	}
	data := next.JSON200
	if data.Service == nil || data.Service.Status != "suspended" || data.NextService == nil || data.NextDeparture == nil || data.NextService.Date.Format(time.DateOnly) != "2026-12-21" || !data.NextService.Date.Equal(data.NextDeparture.ServiceDate.Time) {
		t.Fatalf("cross-date response: %+v", data)
	}
	if info := data.NextDeparture.ServiceInfo; info == nil || !info.Extra || info.Boarding == nil || *info.Boarding != "South Gate" {
		t.Fatalf("boarding metadata: %+v", info)
	}
}

func TestShuttleReaders(t *testing.T) {
	for _, status := range []int{200, 404, 503} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var paths []string
			at := "2026-12-20T23:30:00+08:00"
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				paths = append(paths, r.URL.Path)
				q := r.URL.Query()
				if strings.HasSuffix(r.URL.Path, "/next") {
					if q.Get("atTime") != at || q.Get("limit") != "1" || q.Get("originCampusId") != "7" || q.Get("destinationCampusId") != "1" {
						t.Errorf("next query: %s", r.URL)
					}
				} else if strings.HasSuffix(r.URL.Path, "/calendar") {
					if q.Get("serviceDate") != "2026-12-21" {
						t.Errorf("calendar query: %s", r.URL)
					}
				} else if q.Has("serviceDate") {
					t.Errorf("unknown parameter on legacy request: %s", r.URL)
				}
				if strings.Contains(r.URL.Path, "/calendar") {
					w.WriteHeader(status)
				}
			}))
			defer server.Close()
			c, err := openapi.NewClient(server.URL)
			if err != nil {
				t.Fatal(err)
			}
			got, err := c.ShuttleTimetable(t.Context(), "2026-12-21")
			if err != nil {
				t.Fatal(err)
			}
			_ = got.Body.Close()
			next, err := c.NextShuttle(t.Context(), 7, 1, &at)
			if err != nil {
				t.Fatal(err)
			}
			_ = next.Body.Close()
			want := []string{"/api/catalog/bus/calendar", "/api/catalog/bus/calendar/next"}
			wantStatus := status
			if status == 404 {
				want = []string{want[0], "/api/catalog/bus", want[1], "/api/catalog/bus/next"}
				wantStatus = 200
			}
			if !slices.Equal(paths, want) || got.StatusCode != wantStatus || next.StatusCode != wantStatus {
				t.Fatalf("requests %v, status %d/%d", paths, got.StatusCode, next.StatusCode)
			}
		})
	}
}
