package portal

import (
	"context"
	"net/url"
	"strconv"
	"strings"
)

const (
	learningHost = "learn.ustc.edu.cn"
	learningPath = "/api/front/index/"
)

// LearningZone is a section of resources on the learning platform.
type LearningZone struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	SortNum     int    `json:"sortNum"`
	CourseCount int    `json:"courseCount"`
}

// LearningBanner describes a banner on the learning homepage. Image and target
// links are limited to HTTPS addresses with no query or fragment.
type LearningBanner struct {
	ID         int64  `json:"id"`
	ImageURL   string `json:"imageUrl,omitempty"`
	TargetURL  string `json:"targetUrl,omitempty"`
	TargetType int    `json:"targetType"`
	SortNum    int    `json:"sortNum"`
	Remark     string `json:"remark,omitempty"`
}

// LearningCategory is a node in the learning platform's course category tree.
// ParentID is the upstream parent reference.
type LearningCategory struct {
	ID          int64  `json:"id"`
	ParentID    int64  `json:"parentId"`
	Name        string `json:"name"`
	Level       int    `json:"level"`
	SortNum     int    `json:"sortNum"`
	CourseCount int    `json:"courseCount"`
}

type learningCategoryNode struct {
	LearningCategory
	Children []learningCategoryNode `json:"children"`
}

// LearningCourse is a course or video listing. CourseType is the upstream type
// code. Treat Description as untrusted display text.
type LearningCourse struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Description  string `json:"description,omitempty"`
	CoverImage   string `json:"coverImage,omitempty"`
	CourseType   int    `json:"courseType"`
	PlatformName string `json:"platformName,omitempty"`
	Lecturer     string `json:"lecturer,omitempty"`
	ViewCount    int64  `json:"viewCount"`
	CollectCount int64  `json:"collectCount"`
}

// LearningCoursePage is a page of courses or videos and the upstream total.
type LearningCoursePage struct {
	Total int64            `json:"total"`
	Rows  []LearningCourse `json:"rows"`
}

// LearningZoneQuery limits the number of zones and courses returned. Zero
// selects the app defaults of five zones and six courses per zone.
type LearningZoneQuery struct {
	ZoneNum   int `json:"zoneNum,omitempty"`
	CourseNum int `json:"courseNum,omitempty"`
}

// LearningZoneCourses groups courses alongside their section metadata.
type LearningZoneCourses struct {
	LearningZone
	Courses []LearningCourse `json:"courses"`
}

// LearningZones lists sections of the learning platform.
func (c *Client) LearningZones(ctx context.Context, _ Empty) ([]LearningZone, error) {
	return fetchLearningList[LearningZone](ctx, c, "selectUstcZoneList", nil)
}

// LearningBanners lists banners from the learning platform homepage.
func (c *Client) LearningBanners(ctx context.Context, _ Empty) ([]LearningBanner, error) {
	banners, err := fetchLearningList[LearningBanner](ctx, c, "bannerList", nil)
	if err != nil {
		return nil, err
	}
	for i := range banners {
		banners[i].ImageURL = learningDisplayURL(banners[i].ImageURL)
		banners[i].TargetURL = learningDisplayURL(banners[i].TargetURL)
	}
	return banners, nil
}

// LearningCategories returns the categories in depth-first order. Use ParentID
// to group children with their parent.
func (c *Client) LearningCategories(ctx context.Context, _ Empty) ([]LearningCategory, error) {
	nodes, err := fetchLearningList[learningCategoryNode](ctx, c, "selectCategoryTree", nil)
	if err != nil {
		return nil, err
	}
	return appendLearningCategories(make([]LearningCategory, 0, len(nodes)), nodes), nil
}

func appendLearningCategories(categories []LearningCategory, nodes []learningCategoryNode) []LearningCategory {
	for _, node := range nodes {
		categories = append(categories, node.LearningCategory)
		categories = appendLearningCategories(categories, node.Children)
	}
	return categories
}

// LearningCourses reads a page of the online course listing.
func (c *Client) LearningCourses(ctx context.Context, in Page) (LearningCoursePage, error) {
	return c.fetchLearningCoursePage(ctx, "selectCourseList", in)
}

// LearningRecommendations reads a page of homepage course recommendations.
func (c *Client) LearningRecommendations(ctx context.Context, in Page) (LearningCoursePage, error) {
	return c.fetchLearningCoursePage(ctx, "selectSuggestListCourse", in)
}

// LearningPopularVideos reads a page of the learning platform's top videos.
func (c *Client) LearningPopularVideos(ctx context.Context, in Page) (LearningCoursePage, error) {
	return c.fetchLearningCoursePage(ctx, "selectVideoTop", in)
}

// LearningCoursesByZone lists featured courses grouped by section.
func (c *Client) LearningCoursesByZone(ctx context.Context, in LearningZoneQuery) ([]LearningZoneCourses, error) {
	if in.ZoneNum == 0 {
		in.ZoneNum = 5
	}
	if in.CourseNum == 0 {
		in.CourseNum = 6
	}
	if in.ZoneNum < 0 {
		return nil, invalidInput("zoneNum")
	}
	if in.CourseNum < 0 {
		return nil, invalidInput("courseNum")
	}
	query := url.Values{
		"zoneNum":   {strconv.Itoa(in.ZoneNum)},
		"courseNum": {strconv.Itoa(in.CourseNum)},
	}
	zones, err := fetchLearningList[LearningZoneCourses](ctx, c, "selectZoneCourseList", query)
	if err != nil {
		return nil, err
	}
	for i := range zones {
		if zones[i].Courses == nil {
			zones[i].Courses = []LearningCourse{}
		}
		cleanLearningCourseLinks(zones[i].Courses)
	}
	return zones, nil
}

func fetchLearningList[T any](ctx context.Context, c *Client, route string, query url.Values) ([]T, error) {
	var result struct {
		Code int `json:"code"`
		Data []T `json:"data"`
	}
	if err := c.get(ctx, learningHost, learningPath+route, query, &result); err != nil {
		return nil, err
	}
	if result.Code != 200 || result.Data == nil {
		return nil, ErrResponse
	}
	return result.Data, nil
}

func (c *Client) fetchLearningCoursePage(ctx context.Context, route string, in Page) (LearningCoursePage, error) {
	query, err := in.values(6)
	if err != nil {
		return LearningCoursePage{}, err
	}
	query.Set("pageNum", query.Get("page"))
	query.Del("page")
	var result struct {
		Code  int              `json:"code"`
		Total *int64           `json:"total"`
		Rows  []LearningCourse `json:"rows"`
	}
	if err := c.get(ctx, learningHost, learningPath+route, query, &result); err != nil {
		return LearningCoursePage{}, err
	}
	if result.Code != 200 || result.Total == nil || *result.Total < 0 || result.Rows == nil {
		return LearningCoursePage{}, ErrResponse
	}
	cleanLearningCourseLinks(result.Rows)
	return LearningCoursePage{Total: *result.Total, Rows: result.Rows}, nil
}

func cleanLearningCourseLinks(courses []LearningCourse) {
	for i := range courses {
		courses[i].CoverImage = learningDisplayURL(courses[i].CoverImage)
	}
}

// Resolve local image paths while leaving session parameters and fragments
// from upstream links out of the result. This function makes no requests.
func learningDisplayURL(raw string) string {
	if raw == "" || strings.HasPrefix(raw, "//") {
		return ""
	}
	link, err := url.Parse(raw)
	if err != nil || link.User != nil || link.Opaque != "" || link.Path == "" {
		return ""
	}
	if link.IsAbs() && link.Scheme != "https" {
		return ""
	}
	base := url.URL{Scheme: "https", Host: learningHost, Path: "/"}
	link = base.ResolveReference(link)
	if link.Hostname() == "" || strings.ContainsAny(link.Path, ";\\") {
		return ""
	}
	for _, part := range strings.Split(strings.ToLower(link.Path), "/") {
		switch part {
		case "auth", "authorize", "cas", "login", "oauth", "oauth2", "openid", "session", "sso", "token":
			return ""
		}
	}
	link.RawQuery = ""
	link.ForceQuery = false
	link.Fragment = ""
	link.RawFragment = ""
	return link.String()
}

func learningOperations() []Operation {
	return []Operation{
		operation("learn.zones", "学习资源专区", (*Client).LearningZones),
		operation("learn.banners", "学习首页横幅", (*Client).LearningBanners),
		operation("learn.categories", "按树顺序排列的学习资源分类", (*Client).LearningCategories),
		operation("learn.courses", "在线课程列表", (*Client).LearningCourses),
		operation("learn.recommended", "平台推荐课程", (*Client).LearningRecommendations),
		operation("learn.popular", "热门视频", (*Client).LearningPopularVideos),
		operation("learn.zone-courses", "按专区查看推荐课程", (*Client).LearningCoursesByZone),
	}
}
