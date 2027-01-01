package portal

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

// NewsSummary is an item from the hot news feed.
type NewsSummary struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	PublishedAt string `json:"publishedAt"`
	Summary     string `json:"summary,omitempty"`
	Views       int    `json:"views"`
}

type newsRow struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	PublishedAt string `json:"createdate"`
	Summary     string `json:"summary"`
	Views       int    `json:"clicknum"`
}

// HotNewsPage is a page of news grouped by the date keys returned by the portal.
type HotNewsPage struct {
	Total  int                      `json:"total"`
	ByDate map[string][]NewsSummary `json:"byDate"`
}

// HotNews reads the portal's hot news feed.
func (c *Client) HotNews(ctx context.Context, page Page) (HotNewsPage, error) {
	data, err := readNewsPage[map[string][]newsRow](ctx, c, "/site/news-center-rediannews2", page, 10, nil)
	if err != nil {
		return HotNewsPage{}, err
	}
	byDate := make(map[string][]NewsSummary, len(data.Data))
	for date, rows := range data.Data {
		items := make([]NewsSummary, 0, len(rows))
		for _, row := range rows {
			if row.ID <= 0 || strings.TrimSpace(row.Title) == "" {
				return HotNewsPage{}, ErrResponse
			}
			items = append(items, NewsSummary{
				ID: row.ID, Title: row.Title, PublishedAt: row.PublishedAt,
				Views: row.Views, Summary: plainText(row.Summary),
			})
		}
		byDate[date] = items
	}
	return HotNewsPage{Total: data.Total, ByDate: byDate}, nil
}

// NewsDetailQuery selects an article by its content ID.
type NewsDetailQuery struct {
	ID int64 `json:"id"`
}

// NewsArticle contains the text and metadata of a news article.
type NewsArticle struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	Subtitle    string `json:"subtitle,omitempty"`
	PublishedAt string `json:"publishedAt"`
	Summary     string `json:"summary,omitempty"`
	Text        string `json:"text,omitempty"`
	Views       int    `json:"views"`
}

// NewsDetail reads one news article. Text is plain text extracted from the article body.
func (c *Client) NewsDetail(ctx context.Context, in NewsDetailQuery) (NewsArticle, error) {
	if in.ID <= 0 {
		return NewsArticle{}, invalidInput("id")
	}
	values := url.Values{"id": {strconv.FormatInt(in.ID, 10)}, "clenttype": {"android"}}
	data, err := getData[struct {
		Info struct {
			newsRow
			Subtitle string `json:"subtitle"`
			Content  string `json:"content"`
		} `json:"info"`
	}](ctx, c, homeHost, "/site/news-center-detail", values)
	if err != nil {
		return NewsArticle{}, err
	}
	info := data.Info
	if info.ID != in.ID || strings.TrimSpace(info.Title) == "" {
		return NewsArticle{}, ErrResponse
	}
	return NewsArticle{
		ID:          info.ID,
		Title:       info.Title,
		Subtitle:    info.Subtitle,
		PublishedAt: info.PublishedAt,
		Summary:     plainText(info.Summary),
		Text:        plainText(info.Content),
		Views:       info.Views,
	}, nil
}

// NewsQuery selects a news category page with an optional search keyword.
type NewsQuery struct {
	Page     int    `json:"page,omitempty"`
	PageSize int    `json:"pageSize,omitempty"`
	Keyword  string `json:"keyword,omitempty"`
}

// NewsListing contains the common fields of notices and academic reports.
type NewsListing struct {
	ID          int64    `json:"id"`
	Title       string   `json:"title"`
	PublishedAt string   `json:"publishedAt"`
	Source      string   `json:"source,omitempty"`
	ScheduledAt string   `json:"scheduledAt,omitempty"`
	Views       int      `json:"views"`
	Tags        []string `json:"tags,omitempty"`
}

// NewsPage contains one category page and the upstream result count.
type NewsPage struct {
	Total int           `json:"total"`
	Items []NewsListing `json:"items"`
}

// AcademicReports reads the academic reports category from the mobile news center.
func (c *Client) AcademicReports(ctx context.Context, in NewsQuery) (NewsPage, error) {
	return c.categoryNews(ctx, in, "3")
}

// Notices reads the notification and announcement category.
func (c *Client) Notices(ctx context.Context, in NewsQuery) (NewsPage, error) {
	return c.categoryNews(ctx, in, "2")
}

func (c *Client) categoryNews(ctx context.Context, in NewsQuery, category string) (NewsPage, error) {
	type report struct {
		newsRow
		Time   string   `json:"time"`
		Source string   `json:"media_name"`
		Tags   []string `json:"tags"`
	}
	data, err := readNewsPage[[]report](ctx, c, "/site/news-center-newslist",
		Page{Page: in.Page, PageSize: in.PageSize}, 10, func(q url.Values) {
			q.Set("type", category)
			q.Set("keyword", in.Keyword)
		})
	if err != nil {
		return NewsPage{}, err
	}
	items := make([]NewsListing, 0, len(data.Data))
	for _, item := range data.Data {
		if item.ID <= 0 || strings.TrimSpace(item.Title) == "" {
			return NewsPage{}, ErrResponse
		}
		items = append(items, NewsListing{
			ID: item.ID, Title: item.Title, PublishedAt: item.PublishedAt,
			Source: item.Source, ScheduledAt: item.Time, Views: item.Views, Tags: item.Tags,
		})
	}
	return NewsPage{Total: data.Total, Items: items}, nil
}

// CongressType is a faculty and staff congress category in the news center.
type CongressType struct {
	ID     int64  `json:"id"`
	Number int    `json:"number"`
	Name   string `json:"name"`
}

// CongressTypePage contains a page of faculty and staff congress categories.
type CongressTypePage struct {
	Total int            `json:"total"`
	Items []CongressType `json:"items"`
}

// CongressTypes reads the faculty and staff congress category list.
func (c *Client) CongressTypes(ctx context.Context, page Page) (CongressTypePage, error) {
	type category struct {
		ID     int64  `json:"id"`
		Number int    `json:"bh"`
		Name   string `json:"jdhmc"`
	}
	data, err := readNewsPage[[]category](ctx, c, "/site/jiaodaihui-type", page, 10, func(q url.Values) {
		q.Set("perpage", q.Get("pageSize"))
		q.Del("pageSize")
	})
	if err != nil {
		return CongressTypePage{}, err
	}
	items := make([]CongressType, 0, len(data.Data))
	for _, item := range data.Data {
		if item.ID <= 0 || strings.TrimSpace(item.Name) == "" {
			return CongressTypePage{}, ErrResponse
		}
		items = append(items, CongressType(item))
	}
	return CongressTypePage{Total: data.Total, Items: items}, nil
}

// VersionEntry records either a client release or a service change.
type VersionEntry struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	PublishedAt string `json:"publishedAt"`
	Summary     string `json:"summary,omitempty"`
	Text        string `json:"text,omitempty"`
}

// VersionPage contains Android release and service history entries.
type VersionPage struct {
	Total int            `json:"total"`
	Items []VersionEntry `json:"items"`
}

// Versions reads the Android app version history.
func (c *Client) Versions(ctx context.Context, page Page) (VersionPage, error) {
	type entry struct {
		ID      int64  `json:"id"`
		Title   string `json:"title"`
		Date    string `json:"date"`
		Remark  string `json:"remark"`
		Content string `json:"content"`
	}
	data, err := readNewsPage[[]entry](ctx, c, "/site/app-version-log", page, 20, func(q url.Values) {
		q.Set("terminal", "android")
	})
	if err != nil {
		return VersionPage{}, err
	}
	items := make([]VersionEntry, 0, len(data.Data))
	for _, item := range data.Data {
		if item.ID <= 0 || strings.TrimSpace(item.Title) == "" {
			return VersionPage{}, ErrResponse
		}
		items = append(items, VersionEntry{
			ID: item.ID, Title: item.Title, PublishedAt: item.Date,
			Summary: plainText(item.Remark), Text: plainText(item.Content),
		})
	}
	return VersionPage{Total: data.Total, Items: items}, nil
}

type newsPageData[T any] struct {
	Total int
	Data  T
}

func readNewsPage[T any](ctx context.Context, c *Client, path string, page Page, size int, customize func(url.Values)) (newsPageData[T], error) {
	values, err := page.values(size)
	if err != nil {
		return newsPageData[T]{}, err
	}
	// The service expects the spelling clenttype used by the Android client.
	values.Set("clenttype", "android")
	if customize != nil {
		customize(values)
	}
	data, err := getData[struct {
		Total *int `json:"total"`
		Data  *T   `json:"data"`
	}](ctx, c, homeHost, path, values)
	if err != nil {
		return newsPageData[T]{}, err
	}
	if data.Total == nil || *data.Total < 0 || data.Data == nil {
		return newsPageData[T]{}, ErrResponse
	}
	return newsPageData[T]{Total: *data.Total, Data: *data.Data}, nil
}

func plainText(content string) string {
	if !strings.ContainsAny(content, "<&") {
		return strings.TrimSpace(content)
	}
	document, err := html.Parse(strings.NewReader(content))
	if err != nil {
		return ""
	}
	var out strings.Builder
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.TextNode {
			out.WriteString(node.Data)
			return
		}
		if node.Type == html.ElementNode {
			switch node.Data {
			case "head", "script", "style", "iframe", "template":
				return
			case "br", "div", "h1", "h2", "h3", "h4", "h5", "h6", "li", "p", "tr":
				defer out.WriteByte('\n')
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(document)
	lines := strings.Split(out.String(), "\n")
	var text []string
	for _, line := range lines {
		if line := strings.Join(strings.Fields(line), " "); line != "" {
			text = append(text, line)
		}
	}
	return strings.Join(text, "\n")
}

func newsOperations() []Operation {
	return []Operation{
		operation("news.hot", "查询资讯中心热点新闻", (*Client).HotNews),
		operation("news.detail", "按资讯内容 ID 读取新闻正文", (*Client).NewsDetail),
		operation("news.notices", "查询资讯中心通知公告", (*Client).Notices),
		operation("news.reports", "查询资讯中心学术报告", (*Client).AcademicReports),
		operation("news.congress-types", "查询教代会分类", (*Client).CongressTypes),
		operation("portal.versions", "查询 Android 客户端和服务版本记录", (*Client).Versions),
	}
}
