package collector

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
)

const (
	blackboardLoginPath    = "/webapps/login"
	blackboardResourcePath = "/bbcswebdav/"
)

type blackboardContentArea struct {
	ContentID string `json:"content_id"`
	Title     string `json:"title"`
}

type blackboardResourceLink struct {
	URL   string `json:"url"`
	Title string `json:"title"`
}

type blackboardContentItem struct {
	ItemID          *string                  `json:"item_id"`
	Title           string                   `json:"title"`
	Kind            string                   `json:"kind"`
	Description     string                   `json:"description"`
	FolderContentID *string                  `json:"folder_content_id"`
	Resources       []blackboardResourceLink `json:"resources"`
}

func blackboardDecision(operation string, data json.RawMessage) (any, error) {
	var args struct {
		URL       string `json:"url"`
		HTML      string `json:"html"`
		CourseID  string `json:"course_id"`
		Status    int    `json:"status"`
		ItemCount int    `json:"item_count"`
	}
	if err := decodeArgs(data, &args); err != nil {
		return nil, err
	}
	switch operation {
	case "blackboard.gateway_login":
		return blackboardGatewayLogin(args.URL, args.HTML)
	case "blackboard.gateway_complete":
		return blackboardGatewayComplete(args.URL, args.Status), nil
	case "blackboard.content_id":
		return blackboardOptionalText(blackboardQueryValue(args.URL, "content_id")), nil
	case "blackboard.course_id":
		return blackboardOptionalText(blackboardQueryValue(args.URL, "course_id")), nil
	case "blackboard.is_login_url":
		return blackboardIsLoginURL(args.URL), nil
	case "blackboard.filename":
		return blackboardOptionalText(blackboardFilename(args.URL)), nil
	case "blackboard.classify_page":
		if args.Status == http.StatusUnauthorized || args.Status == http.StatusForbidden || blackboardIsLoginURL(args.URL) {
			return "login", nil
		}
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(args.HTML))
	if err != nil {
		return nil, err
	}
	switch operation {
	case "blackboard.is_login_document":
		return blackboardIsLoginDocument(doc), nil
	case "blackboard.is_not_found_document":
		return blackboardIsNotFoundDocument(doc), nil
	case "blackboard.course_title":
		title := blackboardText(doc.Find("title").First(), "")
		for _, separator := range []string{"–", "—", " - "} {
			if index := strings.LastIndex(title, separator); index >= 0 {
				title = strings.TrimSpace(title[index+len(separator):])
				break
			}
		}
		return blackboardOptionalText(title), nil
	case "blackboard.page_title":
		return blackboardOptionalText(blackboardText(doc.Find("title").First(), "")), nil
	case "blackboard.course_menu":
		return blackboardCourseMenu(doc, args.CourseID), nil
	case "blackboard.content_items":
		return blackboardContentItems(doc, args.CourseID), nil
	case "blackboard.classify_page":
		return classifyBlackboardPage(doc, args.Status, args.ItemCount), nil
	default:
		return nil, errors.New("unknown Blackboard decision")
	}
}

func blackboardOptionalText(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func blackboardQueryValue(rawURL, key string) string {
	endpoint, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	for _, value := range endpoint.Query()[key] {
		if value != "" {
			return value
		}
	}
	return ""
}

func blackboardIsLoginURL(rawURL string) bool {
	endpoint, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	path := endpoint.EscapedPath()
	return strings.HasPrefix(path, blackboardLoginPath) || strings.HasPrefix(path, "/nginx_auth")
}

func blackboardFilename(rawURL string) string {
	endpoint, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	path := endpoint.EscapedPath()
	name, _ := url.PathUnescape(path[strings.LastIndexByte(path, '/')+1:])
	return name
}

func blackboardIsLoginDocument(doc *goquery.Document) bool {
	for _, form := range doc.Find("form").EachIter() {
		if strings.Contains(form.AttrOr("action", ""), blackboardLoginPath) {
			return true
		}
		for _, input := range form.Find("input").EachIter() {
			if strings.EqualFold(input.AttrOr("type", ""), "password") {
				return true
			}
			switch strings.ToLower(input.AttrOr("name", "")) {
			case "password", "encoded_pw", "encoded_pw_unicode", "user_id":
				return true
			}
		}
	}
	return false
}

func blackboardIsNotFoundDocument(doc *goquery.Document) bool {
	text := strings.ToLower(blackboardText(doc.Selection, " "))
	for _, marker := range []string{"找不到资源", "resource not found", "the requested resource could not be found"} {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}

func classifyBlackboardPage(doc *goquery.Document, status, itemCount int) string {
	switch {
	case blackboardIsLoginDocument(doc):
		return "login"
	case blackboardIsNotFoundDocument(doc):
		return "not_found"
	case status >= http.StatusBadRequest || status == 0:
		return "error"
	case itemCount > 0:
		return "content"
	default:
		return "navigation"
	}
}

func blackboardText(selection *goquery.Selection, separator string) string {
	var pieces []string
	for _, node := range selection.Nodes {
		collectBlackboardText(node, &pieces)
	}
	return strings.Join(strings.Fields(strings.Join(pieces, separator)), " ")
}

func collectBlackboardText(node *html.Node, pieces *[]string) {
	if node.Type == html.TextNode {
		*pieces = append(*pieces, node.Data)
		return
	}
	if node.Type == html.ElementNode {
		switch node.Data {
		case "script", "style", "template":
			return
		}
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		collectBlackboardText(child, pieces)
	}
}

func blackboardCourseContentLink(href, courseID string) bool {
	if !strings.Contains(href, BlackboardContentPath) {
		return false
	}
	linkCourse := blackboardQueryValue(href, "course_id")
	return linkCourse == "" || linkCourse == courseID
}

func blackboardCourseMenu(doc *goquery.Document, courseID string) []blackboardContentArea {
	areas := make([]blackboardContentArea, 0)
	seen := make(map[string]bool)
	for _, anchor := range doc.Find("a[href]").EachIter() {
		href, _ := anchor.Attr("href")
		if !blackboardCourseContentLink(href, courseID) {
			continue
		}
		id := blackboardQueryValue(href, "content_id")
		if id != "" && !seen[id] {
			seen[id] = true
			areas = append(areas, blackboardContentArea{ContentID: id, Title: blackboardText(anchor, "")})
		}
	}
	return areas
}

func blackboardContentItems(doc *goquery.Document, courseID string) []blackboardContentItem {
	items := make([]blackboardContentItem, 0)
	for _, item := range doc.Find("ul#content_listContainer").First().ChildrenFiltered("li").EachIter() {
		_, id, _ := strings.Cut(item.AttrOr("id", ""), ":")
		heading := item.Find("h3").First()
		folder := blackboardItemFolder(heading, courseID)
		resources := blackboardItemResources(item)
		kind := "item"
		switch {
		case folder != "":
			kind = "folder"
		case len(resources) > 0:
			kind = "file"
		}
		heading.Find("span.reorder").Remove()
		title := blackboardText(heading, "")
		if title == "" {
			runes := []rune(blackboardText(item, ""))
			title = string(runes[:min(200, len(runes))])
		}
		details := item.Find("div.details").First().Find("div.vtbegenerated").First()
		items = append(items, blackboardContentItem{
			ItemID: blackboardOptionalText(id), Title: title, Kind: kind,
			Description: blackboardText(details, " "), FolderContentID: blackboardOptionalText(folder), Resources: resources,
		})
	}
	return items
}

func blackboardItemFolder(heading *goquery.Selection, courseID string) string {
	for _, anchor := range heading.Find("a[href]").EachIter() {
		href, _ := anchor.Attr("href")
		if blackboardCourseContentLink(href, courseID) {
			return blackboardQueryValue(href, "content_id")
		}
	}
	return ""
}

func blackboardItemResources(item *goquery.Selection) []blackboardResourceLink {
	resources := make([]blackboardResourceLink, 0)
	seen := make(map[string]bool)
	for _, anchor := range item.Find("a[href]").EachIter() {
		href, _ := anchor.Attr("href")
		if strings.HasPrefix(href, blackboardResourcePath) && !seen[href] {
			seen[href] = true
			resources = append(resources, blackboardResourceLink{URL: href, Title: blackboardText(anchor, "")})
		}
	}
	return resources
}
