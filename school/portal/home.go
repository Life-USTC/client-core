package portal

import (
	"context"
	"net/url"
	"strconv"
	"strings"
)

const homeHost = "i.ustc.edu.cn"

// HomeSection is one section of the mobile portal home page.
type HomeSection struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Visible bool   `json:"visible"`
}

// HomeSections reads the provider's current layout.
func (c *Client) HomeSections(ctx context.Context, _ Empty) ([]HomeSection, error) {
	type section struct {
		ID    string `json:"id"`
		Title string `json:"title"`
		Show  bool   `json:"show"`
	}
	rows, err := getHomeData[[]section](ctx, c, "/site/v2/app-index", nil)
	if err != nil {
		return nil, err
	}
	out := make([]HomeSection, 0, len(rows))
	for _, row := range rows {
		out = append(out, HomeSection{ID: row.ID, Title: row.Title, Visible: row.Show})
	}
	return out, nil
}

// HomeNavigationItem describes an entry in the mobile navigation menu.
type HomeNavigationItem struct {
	Kind  int    `json:"kind"`
	Title string `json:"title"`
	IsAI  bool   `json:"isAI"`
}

// HomeNavigation reads the provider's current mobile navigation menu.
func (c *Client) HomeNavigation(ctx context.Context, _ Empty) ([]HomeNavigationItem, error) {
	type item struct {
		Kind  int    `json:"type"`
		Title string `json:"title"`
		IsAI  bool   `json:"is_ai"`
	}
	rows, err := getHomeData[[]item](ctx, c, "/site/v2/app-index-nav-menu", nil)
	if err != nil {
		return nil, err
	}
	out := make([]HomeNavigationItem, 0, len(rows))
	for _, row := range rows {
		out = append(out, HomeNavigationItem(row))
	}
	return out, nil
}

// HomeService is a service displayed in a recommendation, topic, or favorites list.
type HomeService struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	CategoryID  int64  `json:"categoryId"`
	Description string `json:"description,omitempty"`
	Sort        int    `json:"sort"`
}

type homeServiceRow struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	CategoryID int64  `json:"cate_id"`
	Remark     string `json:"remark"`
	Sort       int    `json:"sort"`
}

func listHomeServices(ctx context.Context, c *Client, path string, q url.Values) ([]HomeService, error) {
	rows, err := getHomeData[[]homeServiceRow](ctx, c, path, q)
	if err != nil {
		return nil, err
	}
	return mapHomeServices(rows)
}

func mapHomeServices(rows []homeServiceRow) ([]HomeService, error) {
	out := make([]HomeService, 0, len(rows))
	for _, row := range rows {
		if row.ID <= 0 || strings.TrimSpace(row.Name) == "" {
			return nil, ErrResponse
		}
		out = append(out, HomeService{
			ID: row.ID, Name: row.Name, CategoryID: row.CategoryID,
			Description: plainText(row.Remark), Sort: row.Sort,
		})
	}
	return out, nil
}

// HomeFavorites reads service shortcuts for the authenticated caller.
func (c *Client) HomeFavorites(ctx context.Context, _ Empty) ([]HomeService, error) {
	return listHomeServices(ctx, c, "/site/app_collect_list", url.Values{"terminal": {"5"}})
}

// HomeRecommendations reads the featured service shortcuts.
func (c *Client) HomeRecommendations(ctx context.Context, _ Empty) ([]HomeService, error) {
	return listHomeServices(ctx, c, "/site/v2/recommend-service", url.Values{"terminal": {"5"}})
}

// HomeServiceDirectoryQuery optionally filters the grouped service directory.
type HomeServiceDirectoryQuery struct {
	Keyword string `json:"keyword,omitempty"`
}

// HomeServiceGroup is one category in the mobile service directory.
type HomeServiceGroup struct {
	ID         int64         `json:"id"`
	CategoryID int64         `json:"categoryId"`
	Name       string        `json:"name"`
	Services   []HomeService `json:"services"`
}

// HomeServices reads the service directory available to the current session.
func (c *Client) HomeServices(ctx context.Context, in HomeServiceDirectoryQuery) ([]HomeServiceGroup, error) {
	type group struct {
		ID         int64            `json:"id"`
		CategoryID int64            `json:"cate_id"`
		Name       string           `json:"cate_name"`
		Rows       []homeServiceRow `json:"list"`
	}
	q := url.Values{"terminal": {"5"}, "keyword": {strings.TrimSpace(in.Keyword)}}
	rows, err := getHomeData[[]group](ctx, c, "/site/app_lists", q)
	if err != nil {
		return nil, err
	}
	out := make([]HomeServiceGroup, 0, len(rows))
	for _, row := range rows {
		services, err := mapHomeServices(row.Rows)
		if err != nil {
			return nil, err
		}
		out = append(out, HomeServiceGroup{
			ID: row.ID, CategoryID: row.CategoryID, Name: row.Name, Services: services,
		})
	}
	return out, nil
}

// HomeSearchQuery selects services that match a search term.
type HomeSearchQuery struct {
	Keyword string `json:"keyword"`
}

// HomeSearchResult contains the matching services and the provider total.
type HomeSearchResult struct {
	Total int           `json:"total"`
	Items []HomeService `json:"items"`
}

// HomeSearch searches the mobile service directory.
func (c *Client) HomeSearch(ctx context.Context, in HomeSearchQuery) (HomeSearchResult, error) {
	keyword := strings.TrimSpace(in.Keyword)
	if keyword == "" {
		return HomeSearchResult{}, invalidInput("keyword")
	}
	q := url.Values{"keyword": {keyword}, "terminal": {"5"}}
	data, err := getHomeData[struct {
		Total *int             `json:"total"`
		Rows  []homeServiceRow `json:"data"`
	}](ctx, c, "/site/app_search", q)
	if err != nil {
		return HomeSearchResult{}, err
	}
	if data.Total == nil || *data.Total < len(data.Rows) {
		return HomeSearchResult{}, ErrResponse
	}
	items, err := mapHomeServices(data.Rows)
	if err != nil {
		return HomeSearchResult{}, err
	}
	return HomeSearchResult{Total: *data.Total, Items: items}, nil
}

// HomeBanner describes a banner listed on the mobile home page.
type HomeBanner struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	Sort  int    `json:"sort"`
}

// HomeBannerList contains the ordered banners and provider total.
type HomeBannerList struct {
	Total int          `json:"total"`
	Items []HomeBanner `json:"items"`
}

// HomeBanners reads the mobile home-page banner metadata.
func (c *Client) HomeBanners(ctx context.Context, _ Empty) (HomeBannerList, error) {
	result, err := getHomeData[struct {
		Total *int         `json:"total"`
		Data  []HomeBanner `json:"data"`
	}](ctx, c, "/site/get_banner", url.Values{"terminal": {"2"}})
	if err != nil {
		return HomeBannerList{}, err
	}
	if result.Total == nil || *result.Total < len(result.Data) {
		return HomeBannerList{}, ErrResponse
	}
	return HomeBannerList{Total: *result.Total, Items: append([]HomeBanner{}, result.Data...)}, nil
}

// HomeTopic is a themed service group or one-stop guide.
type HomeTopic struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Sort        int    `json:"sort"`
	Kind        int    `json:"kind"`
}

type homeTopicRow struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"desc"`
	Sort        int    `json:"sort"`
	Kind        int    `json:"type"`
}

func (r homeTopicRow) topic() (HomeTopic, error) {
	if r.ID <= 0 || strings.TrimSpace(r.Name) == "" {
		return HomeTopic{}, ErrResponse
	}
	return HomeTopic{ID: r.ID, Name: r.Name, Description: plainText(r.Description), Sort: r.Sort, Kind: r.Kind}, nil
}

func listHomeTopics(ctx context.Context, c *Client, path, showType string) ([]HomeTopic, error) {
	rows, err := getHomeData[[]homeTopicRow](ctx, c, path, url.Values{"show_type": {showType}})
	if err != nil {
		return nil, err
	}
	out := make([]HomeTopic, 0, len(rows))
	for _, row := range rows {
		topic, err := row.topic()
		if err != nil {
			return nil, err
		}
		out = append(out, topic)
	}
	return out, nil
}

// HomeTopics reads the mobile catalog of themed services.
func (c *Client) HomeTopics(ctx context.Context, _ Empty) ([]HomeTopic, error) {
	return listHomeTopics(ctx, c, "/site/theme-servers", "1")
}

// HomeShortcuts reads the mobile portal's featured shortcut cards.
func (c *Client) HomeShortcuts(ctx context.Context, _ Empty) ([]HomeTopic, error) {
	return listHomeTopics(ctx, c, "/site/specialList", "3")
}

// HomeGuide identifies a one-stop guide or a related category.
type HomeGuide struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

// HomeRecommendedGuides reads recommended one-stop guides.
func (c *Client) HomeRecommendedGuides(ctx context.Context, _ Empty) ([]HomeGuide, error) {
	rows, err := getHomeData[[]HomeGuide](ctx, c, "/site/new-one-thing-zones-app-recommend", url.Values{"show_type": {"1"}})
	if err != nil {
		return nil, err
	}
	return append([]HomeGuide{}, rows...), nil
}

// HomeProcess describes one procedure listed in a guide.
type HomeProcess struct {
	ID          int64       `json:"id"`
	Title       string      `json:"title"`
	Description string      `json:"description,omitempty"`
	Tags        []HomeGuide `json:"tags,omitempty"`
}

// HomeProcessTag groups procedures within a guide.
type HomeProcessTag struct {
	ID         int64   `json:"id"`
	Title      string  `json:"title"`
	ProcessIDs []int64 `json:"processIds,omitempty"`
}

// HomeGuideProcesses contains the procedures and categories for a one-stop guide.
type HomeGuideProcesses struct {
	ID        int64            `json:"id"`
	Title     string           `json:"title"`
	Tags      []HomeProcessTag `json:"tags,omitempty"`
	Processes []HomeProcess    `json:"processes"`
}

// HomeProcesses reads the public procedure descriptions in the one-stop guides.
func (c *Client) HomeProcesses(ctx context.Context, _ Empty) ([]HomeGuideProcesses, error) {
	type tag struct {
		ID         int64   `json:"id"`
		Title      string  `json:"title"`
		ProcessIDs []int64 `json:"process_ids"`
	}
	type guide struct {
		ID        int64         `json:"id"`
		Title     string        `json:"title"`
		Tags      []tag         `json:"tags"`
		Processes []HomeProcess `json:"process"`
	}
	rows, err := getHomeData[[]guide](ctx, c, "/site/new-one-thing-zones", nil)
	if err != nil {
		return nil, err
	}
	out := make([]HomeGuideProcesses, 0, len(rows))
	for _, row := range rows {
		result := HomeGuideProcesses{
			ID: row.ID, Title: row.Title, Tags: make([]HomeProcessTag, 0, len(row.Tags)),
			Processes: make([]HomeProcess, 0, len(row.Processes)),
		}
		for _, tag := range row.Tags {
			result.Tags = append(result.Tags, HomeProcessTag(tag))
		}
		for _, process := range row.Processes {
			process.Description = plainText(process.Description)
			result.Processes = append(result.Processes, process)
		}
		out = append(out, result)
	}
	return out, nil
}

// HomeTopicQuery identifies a themed service group.
type HomeTopicQuery struct {
	ID int64 `json:"id"`
}

// HomeTopicDetail reads the label and summary of a themed service group.
func (c *Client) HomeTopicDetail(ctx context.Context, in HomeTopicQuery) (HomeTopic, error) {
	if in.ID <= 0 {
		return HomeTopic{}, invalidInput("id")
	}
	q := url.Values{"id": {strconv.FormatInt(in.ID, 10)}}
	row, err := getHomeData[homeTopicRow](ctx, c, "/site/theme-servers-details", q)
	if err != nil {
		return HomeTopic{}, err
	}
	if row.ID != in.ID {
		return HomeTopic{}, ErrResponse
	}
	return row.topic()
}

// HomeTopicServices reads the service shortcuts in a themed service group.
func (c *Client) HomeTopicServices(ctx context.Context, in HomeTopicQuery) ([]HomeService, error) {
	if in.ID <= 0 {
		return nil, invalidInput("id")
	}
	q := url.Values{"cate_id": {strconv.FormatInt(in.ID, 10)}}
	return listHomeServices(ctx, c, "/site/theme-server-apps", q)
}

// AssistantTag is a category used to filter the AI center directory.
type AssistantTag struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Sort int    `json:"sort"`
}

// AssistantTags reads active AI center categories.
func (c *Client) AssistantTags(ctx context.Context, _ Empty) ([]AssistantTag, error) {
	rows, err := getHomeData[[]AssistantTag](ctx, c, "/site/ai-center-app-tag", url.Values{"status": {"1"}})
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row.ID <= 0 || strings.TrimSpace(row.Name) == "" {
			return nil, ErrResponse
		}
	}
	return append([]AssistantTag{}, rows...), nil
}

// AssistantDirectoryQuery chooses a page, optionally filtered by category or keyword.
type AssistantDirectoryQuery struct {
	Page     int    `json:"page,omitempty"`
	PageSize int    `json:"pageSize,omitempty"`
	TagID    int64  `json:"tagId,omitempty"`
	Keyword  string `json:"keyword,omitempty"`
}

// AssistantListing is a public directory entry in the AI center.
type AssistantListing struct {
	ID          int64    `json:"id"`
	Title       string   `json:"title"`
	Description string   `json:"description,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	Sort        int      `json:"sort"`
}

// AssistantDirectoryPage contains a page of AI center listings.
type AssistantDirectoryPage struct {
	Total int                `json:"total"`
	Items []AssistantListing `json:"items"`
}

// AssistantDirectory reads assistant names, descriptions, and categories.
func (c *Client) AssistantDirectory(ctx context.Context, in AssistantDirectoryQuery) (AssistantDirectoryPage, error) {
	if in.TagID < 0 {
		return AssistantDirectoryPage{}, invalidInput("tagId")
	}
	q, err := (Page{Page: in.Page, PageSize: in.PageSize}).values(9)
	if err != nil {
		return AssistantDirectoryPage{}, err
	}
	tagID := ""
	if in.TagID > 0 {
		tagID = strconv.FormatInt(in.TagID, 10)
	}
	q.Set("tag_id", tagID)
	q.Set("status", "1")
	q.Set("keyword", in.Keyword)
	q.Set("terminal", "5")
	type listing struct {
		ID     int64    `json:"id"`
		Title  string   `json:"title"`
		Remark string   `json:"remark"`
		Tags   []string `json:"tag_names"`
		Sort   int      `json:"sort"`
	}
	data, err := getHomeData[struct {
		Total *int      `json:"total"`
		Rows  []listing `json:"data"`
	}](ctx, c, "/site/ai-center-apps", q)
	if err != nil {
		return AssistantDirectoryPage{}, err
	}
	if data.Total == nil || *data.Total < len(data.Rows) {
		return AssistantDirectoryPage{}, ErrResponse
	}
	out := make([]AssistantListing, 0, len(data.Rows))
	for _, row := range data.Rows {
		if row.ID <= 0 || strings.TrimSpace(row.Title) == "" {
			return AssistantDirectoryPage{}, ErrResponse
		}
		out = append(out, AssistantListing{
			ID: row.ID, Title: row.Title, Description: plainText(row.Remark), Tags: row.Tags, Sort: row.Sort,
		})
	}
	return AssistantDirectoryPage{Total: *data.Total, Items: out}, nil
}

// The upstream parameter uses this spelling.
func getHomeData[T any](ctx context.Context, c *Client, path string, q url.Values) (T, error) {
	if q == nil {
		q = make(url.Values)
	}
	q.Set("clenttype", "android")
	return getData[T](ctx, c, homeHost, path, q)
}

func homeOperations() []Operation {
	return []Operation{
		operation("home.sections", "首页栏目", (*Client).HomeSections),
		operation("home.navigation", "底部导航入口", (*Client).HomeNavigation),
		operation("home.favorites", "当前会话收藏的服务", (*Client).HomeFavorites),
		operation("home.recommendations", "首页推荐服务", (*Client).HomeRecommendations),
		operation("home.services", "服务大厅分类目录", (*Client).HomeServices),
		operation("home.search", "按关键词搜索服务", (*Client).HomeSearch),
		operation("home.banners", "首页横幅信息", (*Client).HomeBanners),
		operation("home.topics", "首页专题服务目录", (*Client).HomeTopics),
		operation("home.shortcuts", "首页快捷服务卡片", (*Client).HomeShortcuts),
		operation("home.recommended-guides", "推荐的一件事办事指南", (*Client).HomeRecommendedGuides),
		operation("home.processes", "一件事的流程分类及说明", (*Client).HomeProcesses),
		operation("home.topic-detail", "专题服务简介", (*Client).HomeTopicDetail),
		operation("home.topic-services", "专题内的服务入口", (*Client).HomeTopicServices),
		operation("ai.tags", "AI 中心的助手分类", (*Client).AssistantTags),
		operation("ai.directory", "浏览 AI 中心的助手目录", (*Client).AssistantDirectory),
	}
}
