package portal

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/PuerkitoBio/goquery"
)

const (
	busScheduleHost = "weixine.ustc.edu.cn"
	busSchedulePath = "/ustcqy2/web/busTimetable/schedule"
	servicesHost    = "app.ustc.edu.cn"
	directoryPath   = "/appsquare/wap/default/index"
	helpIndexPath   = "/guide/wap/default/index"
	helpSearchPath  = "/guide/wap/default/search"
)

// CampusBusSchedule is the timetable selected by the campus shuttle service.
// ServerTime and the date and time strings retain the service's local formats.
type CampusBusSchedule struct {
	Category   BusScheduleCategory    `json:"cate"`
	IsHoliday  bool                   `json:"isHoliday"`
	ServerTime string                 `json:"serverTime"`
	Points     []string               `json:"points"`
	Directions []BusScheduleDirection `json:"directions"`
}

// BusScheduleCategory identifies the active timetable and its published dates.
type BusScheduleCategory struct {
	ID        int    `json:"id"`
	Title     string `json:"title"`
	Remarks   string `json:"remarks"`
	StartDate string `json:"startdate"`
	EndDate   string `json:"enddate"`
}

// BusScheduleDirection groups departure times for a single direction.
type BusScheduleDirection struct {
	From         string         `json:"from"`
	Via          string         `json:"via"`
	To           string         `json:"to"`
	WorkdayTrips []BusDeparture `json:"workdayTrips"`
	HolidayTrips []BusDeparture `json:"holidayTrips"`
}

// BusDeparture is a scheduled departure. IsBus retains the provider's 0/1
// marker for departures serviced by public transit.
type BusDeparture struct {
	Time    string `json:"time"`
	IsBus   int    `json:"is_bus"`
	Remarks string `json:"remarks"`
}

// BusSchedule reads the main campus shuttle timetable.
func (c *Client) BusSchedule(ctx context.Context, _ Empty) (CampusBusSchedule, error) {
	var response struct {
		Code *int `json:"code"`
		Data *struct {
			CampusBusSchedule
			Holiday *bool `json:"isHoliday"`
		} `json:"data"`
	}
	if err := c.get(ctx, busScheduleHost, busSchedulePath, nil, &response); err != nil {
		return CampusBusSchedule{}, err
	}
	if response.Code == nil || *response.Code != 0 || response.Data == nil || response.Data.Holiday == nil {
		return CampusBusSchedule{}, ErrResponse
	}
	schedule := response.Data.CampusBusSchedule
	if schedule.Category.Title == "" || schedule.ServerTime == "" || schedule.Directions == nil || schedule.Points == nil {
		return CampusBusSchedule{}, ErrResponse
	}
	schedule.IsHoliday = *response.Data.Holiday
	for _, direction := range schedule.Directions {
		if direction.From == "" || direction.To == "" ||
			!validBusDepartures(direction.WorkdayTrips) || !validBusDepartures(direction.HolidayTrips) {
			return CampusBusSchedule{}, ErrResponse
		}
	}
	return schedule, nil
}

func validBusDepartures(departures []BusDeparture) bool {
	for _, trip := range departures {
		if trip.Time == "" || (trip.IsBus != 0 && trip.IsBus != 1) {
			return false
		}
	}
	return true
}

// ServiceDirectory contains the categories of a campus service menu.
type ServiceDirectory struct {
	Name   string         `json:"name"`
	Groups []ServiceGroup `json:"classify"`
}

// ServiceGroup holds the entries for one category in the directory.
type ServiceGroup struct {
	ID      string         `json:"id"`
	Name    string         `json:"name"`
	Entries []ServiceEntry `json:"apps"`
}

// ServiceEntry describes one entry in the directory.
type ServiceEntry struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"desc"`
}

// TeachingDirectory reads the 教务信息 service menu.
func (c *Client) TeachingDirectory(ctx context.Context, _ Empty) (ServiceDirectory, error) {
	return c.serviceDirectory(ctx, "10")
}

// GraduateGuide reads the graduate student service guide.
func (c *Client) GraduateGuide(ctx context.Context, _ Empty) (ServiceDirectory, error) {
	return c.serviceDirectory(ctx, "4")
}

// GraduateDeparture reads the graduation checklist without starting a workflow.
func (c *Client) GraduateDeparture(ctx context.Context, _ Empty) (ServiceDirectory, error) {
	return c.serviceDirectory(ctx, "9")
}

func (c *Client) serviceDirectory(ctx context.Context, sid string) (ServiceDirectory, error) {
	directory, err := getData[ServiceDirectory](ctx, c, servicesHost, directoryPath, url.Values{"sid": {sid}})
	if err != nil {
		return ServiceDirectory{}, err
	}
	if directory.Name == "" || directory.Groups == nil {
		return ServiceDirectory{}, ErrResponse
	}
	for i := range directory.Groups {
		group := &directory.Groups[i]
		if group.ID == "" || group.Name == "" {
			return ServiceDirectory{}, ErrResponse
		}
		for j := range group.Entries {
			entry := &group.Entries[j]
			if entry.ID == "" || entry.Name == "" {
				return ServiceDirectory{}, ErrResponse
			}
			entry.Description = plainText(entry.Description)
		}
	}
	return directory, nil
}

// HelpCategoryList contains the help categories in display order and the
// keyword groups supplied by the portal.
type HelpCategoryList struct {
	Categories []HelpCategory `json:"categories"`
	Keywords   [][]string     `json:"keywords"`
}

// HelpCategory is an item in the help category hierarchy. An empty ParentID
// identifies a top-level category.
type HelpCategory struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	ParentID string `json:"parentId,omitempty"`
}

type helpCategoryNode struct {
	ID       string             `json:"id"`
	Name     string             `json:"name"`
	Children []helpCategoryNode `json:"children"`
}

// HelpCategories reads the category hierarchy for the 常见问题 guide.
func (c *Client) HelpCategories(ctx context.Context, _ Empty) (HelpCategoryList, error) {
	type helpIndex struct {
		List     []helpCategoryNode `json:"list"`
		Keywords [][]string         `json:"keyword"`
	}
	body, err := c.fetch(ctx, http.MethodGet, servicesHost, helpIndexPath, url.Values{"gid": {"4"}}, "application/json, text/html")
	if err != nil {
		return HelpCategoryList{}, err
	}
	if bytes.HasPrefix(body, []byte("<")) {
		return parseHelpPage(body)
	}
	var result envelope[helpIndex]
	if json.Unmarshal(body, &result) != nil || result.Code == nil || *result.Code != 0 || result.Data == nil || result.Data.List == nil {
		return HelpCategoryList{}, ErrResponse
	}
	index := result.Data
	categories, err := appendHelpCategories(make([]HelpCategory, 0, len(index.List)), index.List, "")
	if err != nil {
		return HelpCategoryList{}, err
	}
	return HelpCategoryList{Categories: categories, Keywords: index.Keywords}, nil
}

// The CAS web guide renders its category IDs and parents as link arguments.
// Only read the numeric fields, never execute page scripts.
var helpCategoryLink = regexp.MustCompile(`^category\(this,\s*([1-9][0-9]*),\s*([0-9]+),\s*1\)$`)

func parseHelpPage(body []byte) (HelpCategoryList, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return HelpCategoryList{}, ErrResponse
	}
	if doc.Find("input#keyword").Length() == 0 {
		return HelpCategoryList{}, ErrSession
	}
	result := HelpCategoryList{Keywords: [][]string{}}
	doc.Find("a[onclick]").Each(func(_ int, link *goquery.Selection) {
		args := helpCategoryLink.FindStringSubmatch(strings.TrimSpace(link.AttrOr("onclick", "")))
		if args == nil {
			return
		}
		category := HelpCategory{ID: args[1], Name: publishedText(link)}
		if args[2] != "0" {
			category.ParentID = args[2]
		}
		result.Categories = append(result.Categories, category)
	})
	if len(result.Categories) == 0 {
		return HelpCategoryList{}, ErrResponse
	}
	doc.Find("ul").Each(func(_ int, list *goquery.Selection) {
		var group []string
		list.ChildrenFiltered("li").Find("a[onclick='hot(this)']").Each(func(_ int, link *goquery.Selection) {
			if text := publishedText(link); text != "" {
				group = append(group, text)
			}
		})
		if len(group) > 0 {
			result.Keywords = append(result.Keywords, group)
		}
	})
	return result, nil
}

func appendHelpCategories(dst []HelpCategory, nodes []helpCategoryNode, parentID string) ([]HelpCategory, error) {
	for _, node := range nodes {
		if node.ID == "" || node.Name == "" {
			return nil, ErrResponse
		}
		dst = append(dst, HelpCategory{ID: node.ID, Name: node.Name, ParentID: parentID})
		var err error
		dst, err = appendHelpCategories(dst, node.Children, node.ID)
		if err != nil {
			return nil, err
		}
	}
	return dst, nil
}

// HelpSearch describes a search within a 常见问题 category.
type HelpSearch struct {
	CategoryID int    `json:"categoryId"`
	Keyword    string `json:"keyword,omitempty"`
}

// HelpArticle is a guide entry with its readable text and publication time.
type HelpArticle struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	CategoryID  string `json:"cat"`
	Content     string `json:"content"`
	Description string `json:"des"`
	CreatedAt   string `json:"create_time"`
}

// SearchHelp returns the first batch of matching guide entries.
func (c *Client) SearchHelp(ctx context.Context, in HelpSearch) ([]HelpArticle, error) {
	if in.CategoryID <= 0 {
		return nil, invalidInput("categoryId")
	}
	keyword := strings.TrimSpace(in.Keyword)
	if utf8.RuneCountInString(keyword) > 200 || strings.IndexFunc(keyword, unicode.IsControl) >= 0 {
		return nil, invalidInput("keyword")
	}
	params := url.Values{"gid": {"4"}, "keyword": {keyword}, "num": {"1"}}
	var articles []HelpArticle
	if c != nil && c.sessions != nil {
		// The web guide's read endpoint is a GET and returns a plain array.
		params.Set("cat", strconv.Itoa(in.CategoryID))
		params.Set("is_ajax", "true")
		if err := c.get(ctx, servicesHost, helpSearchPath, params, &articles); err != nil {
			return nil, err
		}
	} else {
		params.Set("id", strconv.Itoa(in.CategoryID))
		result, err := postData[struct {
			List []HelpArticle `json:"list"`
		}](ctx, c, servicesHost, helpSearchPath, params)
		if err != nil {
			return nil, err
		}
		articles = result.List
	}
	if articles == nil {
		return nil, ErrResponse
	}
	for i := range articles {
		article := &articles[i]
		if article.ID == "" || article.Title == "" {
			return nil, ErrResponse
		}
		article.Content = plainText(article.Content)
		article.Description = plainText(article.Description)
	}
	return articles, nil
}

func serviceOperations() []Operation {
	return []Operation{
		operation("bus.schedule", "查看校园班车发车时刻", (*Client).BusSchedule),
		operation("teaching.directory", "查看教务信息服务目录", (*Client).TeachingDirectory),
		operation("graduate.guide", "研究生事务指南目录", (*Client).GraduateGuide),
		operation("graduate.departure", "研究生离校手续目录", (*Client).GraduateDeparture),
		operation("help.categories", "查看常见问题分类", (*Client).HelpCategories),
		operation("help.search", "按分类和关键词搜索常见问题", (*Client).SearchHelp),
	}
}
