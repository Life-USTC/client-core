package portal

import (
	"context"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// Release is a published application version. Download addresses are omitted.
type Release struct {
	Version  string `json:"current_version"`
	Previous string `json:"oldversion"`
	Next     string `json:"newversion"`
	Size     string `json:"packagesize"`
	Notes    string `json:"content"`
	Type     int    `json:"type"`
	Enforce  int    `json:"enforce"`
}

// Releases reads version metadata without initiating an update.
func (c *Client) Releases(ctx context.Context, _ Empty) ([]Release, error) {
	rows, err := getData[[]Release](ctx, c, homeHost, "/common/app_version", nil)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].Notes = plainText(rows[i].Notes)
	}
	return rows, nil
}

// LibraryServices lists links by their displayed label, without forwarding
// embedded service URLs or any session parameters to callers.
func (c *Client) LibraryServices(ctx context.Context, _ Empty) ([]string, error) {
	doc, err := c.document(ctx, busScheduleHost, "/ustcqy2/web/library/serve")
	if err != nil {
		return nil, err
	}
	var labels []string
	doc.Find("li.mui-table-view-cell .mui-media-body").Each(func(_ int, cell *goquery.Selection) {
		if name := strings.TrimSpace(cell.Text()); name != "" {
			labels = append(labels, name)
		}
	})
	if len(labels) == 0 {
		return nil, ErrResponse
	}
	return labels, nil
}

// LibraryInfo preserves the published tables and text outside the tables.
type LibraryInfo struct {
	Notes  string           `json:"notes,omitempty"`
	Tables []PublishedTable `json:"tables"`
}

// LibraryHours reads the regular opening hours, including exceptions in the notes.
func (c *Client) LibraryHours(ctx context.Context, _ Empty) (LibraryInfo, error) {
	return c.libraryInfo(ctx, "/本馆概况/日常开放时间/")
}

// LibraryCollections reads the distribution of collections across reading rooms.
func (c *Client) LibraryCollections(ctx context.Context, _ Empty) (LibraryInfo, error) {
	return c.libraryInfo(ctx, "/本馆概况/馆藏分布/")
}

func (c *Client) libraryInfo(ctx context.Context, path string) (LibraryInfo, error) {
	doc, err := c.document(ctx, "lib.ustc.edu.cn", path)
	if err != nil {
		return LibraryInfo{}, err
	}
	body := doc.Find(".post-body").First()
	info := LibraryInfo{Notes: publishedText(body)}
	for _, element := range body.Find("table").EachIter() {
		if table := publishedTable(element); len(table.Rows) > 0 {
			info.Tables = append(info.Tables, table)
		}
	}
	if len(info.Tables) == 0 {
		return LibraryInfo{}, ErrResponse
	}
	return info, nil
}

func directoryOperations() []Operation {
	return []Operation{
		operation("portal.releases", "获取移动门户发布信息", (*Client).Releases),
		operation("faculty.search", "按姓名和研究方向查找教师主页", (*Client).Faculty),
		operation("library.hours", "图书馆日常开放时间", (*Client).LibraryHours),
		operation("library.collections", "图书馆馆藏分布", (*Client).LibraryCollections),
		operation("library.services", "图书馆服务菜单", (*Client).LibraryServices),
	}
}
