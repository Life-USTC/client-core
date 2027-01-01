package portal

import (
	"context"
	"net/url"
	"strings"
)

const facultyHost = "faculty.ustc.edu.cn"

// FacultyQuery selects a page of the university's public faculty directory.
type FacultyQuery struct {
	Page     int    `json:"page,omitempty"`
	PageSize int    `json:"pageSize,omitempty"`
	Name     string `json:"name,omitempty"`
	Research string `json:"research,omitempty"`
}

// FacultyProfile contains only the fields needed to identify a public homepage.
type FacultyProfile struct {
	Name     string `json:"name"`
	College  string `json:"college,omitempty"`
	Unit     string `json:"unit,omitempty"`
	Rank     string `json:"rank,omitempty"`
	Homepage string `json:"homepage,omitempty"`
}

type FacultyPage struct {
	Page       int              `json:"page"`
	Total      int              `json:"total"`
	TotalPages int              `json:"totalPages"`
	Items      []FacultyProfile `json:"items"`
}

// Faculty searches the public directory by name and research area.
func (c *Client) Faculty(ctx context.Context, in FacultyQuery) (FacultyPage, error) {
	paging, err := (Page{Page: in.Page, PageSize: in.PageSize}).values(12)
	if err != nil {
		return FacultyPage{}, err
	}
	// The site and view IDs identify the published Chinese search page.
	query := url.Values{
		"teacherName": {strings.TrimSpace(in.Name)}, "searchDirection": {strings.TrimSpace(in.Research)},
		"pageindex": {paging.Get("page")}, "pagesize": {paging.Get("pageSize")},
		"viewid": {"1066250"}, "viewUniqueId": {"1066250"}, "siteOwner": {"2006639312"},
		"showlang": {"zh_CN"}, "viewmode": {"8"}, "ispreview": {"false"},
		"collegeid": {""}, "disciplineid": {"0"}, "enrollid": {"0"}, "degreeid": {"0"},
		"rankid": {""}, "honorid": {""}, "pinyin": {""}, "profilelen": {"100"},
		"basenum": {"0"}, "ellipsis": {"..."}, "alignright": {"false"}, "productType": {"0"}, "tutorType": {""},
	}
	var response struct {
		Page       *int `json:"pageindex"`
		Total      *int `json:"totalnum"`
		TotalPages int  `json:"totalpage"`
		Items      []struct {
			Name     string `json:"teacherName"`
			College  string `json:"collegeName"`
			Unit     string `json:"unit"`
			Rank     string `json:"prorank"`
			Homepage string `json:"url"`
		} `json:"teacherData"`
	}
	if err := c.get(ctx, facultyHost, "/system/resource/tsites/advancesearch.jsp", query, &response); err != nil {
		return FacultyPage{}, err
	}
	if response.Total == nil || *response.Total < len(response.Items) || response.Page == nil || *response.Page < 0 || response.TotalPages < 0 || (*response.Total > 0 && response.Items == nil) {
		return FacultyPage{}, ErrResponse
	}
	result := FacultyPage{Page: *response.Page + 1, Total: *response.Total, TotalPages: response.TotalPages, Items: make([]FacultyProfile, 0, len(response.Items))}
	for _, item := range response.Items {
		profile := FacultyProfile{Name: plainText(item.Name), College: plainText(item.College), Unit: plainText(item.Unit), Rank: plainText(item.Rank)}
		if profile.Name == "" {
			return FacultyPage{}, ErrResponse
		}
		link, err := url.Parse(item.Homepage)
		if err == nil && link.User == nil && strings.EqualFold(link.Host, facultyHost) && (link.Scheme == "https" || link.Scheme == "http") {
			profile.Homepage = (&url.URL{Scheme: "https", Host: facultyHost, Path: link.Path}).String()
		}
		result.Items = append(result.Items, profile)
	}
	return result, nil
}
