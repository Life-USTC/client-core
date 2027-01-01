package portal

import (
	"errors"
	"net/http"
	"testing"
)

func TestApplicationCount(t *testing.T) {
	for _, tc := range []struct {
		name, payload string
		count         int
		err           error
	}{
		{"mobile", `[{},{}]`, 2, nil},
		{"paginated", `{"total":7,"data":[{}]}`, 7, nil},
		{"empty", `{"total":0,"data":[]}`, 0, nil},
		{"missing total", `{"data":[]}`, 0, ErrResponse},
		{"inconsistent", `{"total":0,"data":[{}]}`, 0, ErrResponse},
		{"null", `null`, 0, ErrResponse},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := NewClient(&http.Client{Transport: authSessionTransport(func(r *http.Request) (*http.Response, error) {
				return authSessionResponse(r, http.StatusOK, nil, `{"e":0,"d":`+tc.payload+"}")
			})}, "")
			result, err := c.Applications(t.Context(), Empty{})
			if !errors.Is(err, tc.err) || result.Count != tc.count {
				t.Fatalf("got count %d, error %v", result.Count, err)
			}
		})
	}
}

func TestHelpFormats(t *testing.T) {
	for _, mode := range []string{"web", "mobile"} {
		t.Run(mode, func(t *testing.T) {
			fixture := &authSessionFixture{t: t}
			hc := &http.Client{Transport: authSessionTransport(func(r *http.Request) (*http.Response, error) {
				var body string
				switch r.URL.Path {
				case helpIndexPath:
					body = `{"e":0,"d":{"list":[{"id":"1","name":"应用","children":[{"id":"2","name":"收藏"}]}],"keyword":[["大厅"]]}}`
					if mode == "web" {
						body = `<input id="keyword"><a onclick="category(this,0,0,1)">全部</a>
      <a onclick="category(this,1,0,1)">应用</a><a onclick="category(this,2,1,1)">收藏</a>
      <ul><li><a onclick="hot(this)">大厅</a></li></ul>`
					}
				case helpSearchPath:
					const list = `[{"id":"3","cat":"2","title":"示例","content":"<p>正文</p>"}]`
					if mode == "web" {
						if r.Method != "GET" || r.FormValue("cat") != "2" || r.FormValue("is_ajax") != "true" {
							t.Fatal("expected web search query")
						}
						body = list
					} else {
						if r.Method != "POST" || r.PostFormValue("id") != "2" {
							t.Fatal("expected mobile search form")
						}
						body = `{"e":0,"d":{"list":` + list + "}}"
					}
					if r.FormValue("keyword") != "大厅" || r.FormValue("gid") != "4" {
						t.Fatal("missing search parameters")
					}
				default:
					return fixture.RoundTrip(r)
				}
				return authSessionResponse(r, http.StatusOK, nil, body)
			})}
			c := NewClient(hc, "")
			if mode == "web" {
				var err error
				c, err = NewAuthenticatedClient(hc, authSessionToken, "graduate")
				if err != nil {
					t.Fatal(err)
				}
			}
			index, err := c.HelpCategories(t.Context(), Empty{})
			if err != nil || len(index.Categories) != 2 || index.Categories[1].ParentID != "1" || len(index.Keywords) != 1 || index.Keywords[0][0] != "大厅" {
				t.Fatalf("unexpected categories %v (%v)", index, err)
			}
			articles, err := c.SearchHelp(t.Context(), HelpSearch{CategoryID: 2, Keyword: "大厅"})
			if err != nil || len(articles) != 1 || articles[0].Content != "正文" {
				t.Fatalf("unexpected results %v (%v)", articles, err)
			}
		})
	}
	if _, err := parseHelpPage([]byte("<form>登录</form>")); !errors.Is(err, ErrSession) {
		t.Fatal("login page parsed as guide")
	}
}
