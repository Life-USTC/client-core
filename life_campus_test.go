package life_test

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	life "github.com/Life-USTC/client-core"
	"github.com/Life-USTC/client-core/school"
	"github.com/Life-USTC/client-core/school/portal"
)

func TestCampusServices(t *testing.T) {
	t.Parallel()
	var requests []string
	transport := localTransport(func(r *http.Request) (*http.Response, error) {
		requests = append(requests, r.URL.Path)
		if r.Header.Get("Token") != "" || r.Header.Get("Authorization") != "" {
			t.Fatal("public campus call attached credentials")
		}
		var body, mediaType string
		mediaType = "application/json"
		switch r.URL.Host {
		case "lib.ustc.edu.cn":
			mediaType = "text/html"
			body = `<div class="post-body"><p>Holiday hours vary</p><table><caption>West Campus Library</caption><tr><td>09:00</td></tr></table></div>`
		case "i.ustc.edu.cn":
			body = `{"e":0,"d":{"page":1,"pagesize":1,"count":1,"noReadCount":1,"data":[{"log_id":5,"title":"News","has_read":false}]}}`
		case "young.ustc.edu.cn":
			q := r.URL.Query()
			if !strings.HasSuffix(r.URL.Path, "/endList") || q.Get("pageNo") != "2" || q.Get("pageSize") != "5" {
				t.Error("Young call did not preserve filters")
			}
			body = `{"success":true,"result":{"total":6,"current":2,"size":5,"records":[{"id":"5","itemName":"Campus tour"}]}}`
		default:
			t.Fatalf("unexpected campus host %s", r.URL.Host)
		}
		return &http.Response{
			Request: r, StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)),
			Header: http.Header{"Content-Type": {mediaType}},
		}, nil
	})
	c, err := life.NewCampus(life.CampusOptions{HTTPClient: &http.Client{Transport: transport}})
	if err != nil {
		t.Fatal(err)
	}
	if len(requests) != 0 {
		t.Fatal("constructing Campus made a request")
	}
	hours, err := c.Portal.LibraryHours(t.Context(), portal.Empty{})
	if err != nil || len(hours.Tables) != 1 || hours.Tables[0].Caption != "West Campus Library" {
		t.Fatalf("library result %+v, %v", hours, err)
	}
	messages, err := c.Portal.Messages(t.Context())
	if err != nil || len(messages.Items) != 1 || messages.Items[0].Title != "News" {
		t.Fatalf("message result %+v, %v", messages, err)
	}
	events, err := c.Young.Events(t.Context(), life.YoungEventOptions{Page: 2, PageSize: 5, Ended: true})
	if err != nil || len(events.Items) != 1 || events.Items[0].ID != "5" || events.Page != 2 {
		t.Fatalf("Young result %+v, %v", events, err)
	}
	if _, err := c.Academic.Schedule(t.Context(), 302); !errors.Is(err, portal.ErrSession) {
		t.Fatalf("schedule without a school session returned %v", err)
	}
	if len(requests) != 3 {
		t.Fatalf("unexpected campus request count %d", len(requests))
	}

	if _, err := life.NewCampus(life.CampusOptions{
		PortalToken: "test-token", Identity: school.ProgramGraduate,
		School: school.NewClient(school.Credentials{}),
	}); err == nil {
		t.Fatal("accepted two academic authorization sources")
	}
}
