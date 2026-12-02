package collector

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/Life-USTC/client-core/ustc"
	"golang.org/x/net/html"
)

const (
	jwCourseSelectPath = "/for-std/course-select"
	jwLessonIndexURL   = ustc.NativeAASRootURL + "for-std/lesson-search/index/"
	jwLessonSourceURL  = ustc.NativeAASRootURL + "for-std/lesson-search/semester/"
	jwLessonPageSize   = 200
)

func jwRequest(operation string, data json.RawMessage) (Request, error) {
	switch operation {
	case "jw.sso":
		return get(ustc.NativeAASSsoURL), nil
	case "jw.course_select":
		return get(strings.TrimRight(ustc.NativeAASRootURL, "/") + jwCourseSelectPath), nil
	case "jw.lesson_index", "jw.lesson_page", "jw.lesson_source":
		var args struct {
			UserID     string `json:"user_id"`
			SemesterID string `json:"semester_id"`
			Page       int    `json:"page"`
		}
		if err := decodeArgs(data, &args); err != nil {
			return Request{}, err
		}
		if operation != "jw.lesson_index" && !jwDecimalID(args.SemesterID) {
			return Request{}, errors.New("invalid JW semester ID")
		}
		source := jwLessonSourceURL + args.SemesterID
		if operation == "jw.lesson_source" {
			return get(source), nil
		}
		if !jwDecimalID(args.UserID) {
			return Request{}, errors.New("invalid JW user ID")
		}
		index := jwLessonIndexURL + args.UserID
		if operation == "jw.lesson_index" {
			return get(index), nil
		}
		if args.Page <= 0 {
			return Request{}, errors.New("invalid JW lesson-search page number")
		}
		query := url.Values{"queryPage__": {fmt.Sprintf("%d,%d", args.Page, jwLessonPageSize)}}
		request := get(source + "/search/" + args.UserID + "?" + query.Encode())
		request.Headers = map[string]string{
			"accept": "application/json", "x-requested-with": "XMLHttpRequest", "referer": index,
		}
		return request, nil
	case "jw.schedule":
		var args struct {
			LessonIDs []int `json:"lesson_ids"`
		}
		if err := decodeArgs(data, &args); err != nil {
			return Request{}, err
		}
		ids := make([]string, len(args.LessonIDs))
		for index, id := range args.LessonIDs {
			if id <= 0 {
				return Request{}, errors.New("invalid JW lesson ID")
			}
			ids[index] = strconv.Itoa(id)
		}
		return postJSON(ustc.ScheduleTableURL, map[string][]string{"lessonIds": ids}), nil
	default:
		return Request{}, errors.New("unknown JW collector operation")
	}
}

func jwDecision(operation string, data json.RawMessage) (any, error) {
	switch operation {
	case "jw.user_id":
		var args struct {
			URL string `json:"url"`
		}
		if err := decodeArgs(data, &args); err != nil {
			return nil, err
		}
		endpoint, err := url.Parse(args.URL)
		if err != nil || endpoint.Scheme != "https" || !strings.EqualFold(endpoint.Hostname(), "jw.ustc.edu.cn") ||
			(endpoint.Port() != "" && endpoint.Port() != "443") || endpoint.User != nil ||
			!strings.HasPrefix(endpoint.Path, jwCourseSelectPath+"/") {
			return nil, errors.New("JW session is not authenticated")
		}
		path := strings.TrimRight(endpoint.Path, "/")
		userID := path[strings.LastIndexByte(path, '/')+1:]
		if !jwDecimalID(userID) {
			return nil, errors.New("JW session is not authenticated")
		}
		return userID, nil
	case "jw.semesters":
		var args struct {
			HTML string `json:"html"`
		}
		if err := decodeArgs(data, &args); err != nil {
			return nil, err
		}
		return jwSemesters(args.HTML)
	case "jw.validate_lesson_page":
		var args struct {
			Page int             `json:"page"`
			Rows int             `json:"rows"`
			Info map[string]*int `json:"info"`
		}
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.DisallowUnknownFields()
		// Static's FieldPage used strict integer types and rejected unknown fields.
		if err := decoder.Decode(&args); err != nil || args.Page <= 0 || args.Rows < 0 || len(args.Info) != 5 {
			return nil, errors.New("Invalid JW lesson-search pagination")
		}
		info := args.Info
		page, rows, size := info["currentPage"], info["rowsInPage"], info["rowsPerPage"]
		totalRows, totalPages := info["totalRows"], info["totalPages"]
		if page == nil || *page != args.Page || rows == nil || *rows != args.Rows ||
			size == nil || *size != jwLessonPageSize || totalRows == nil || *totalRows < 0 ||
			totalPages == nil || *totalPages != jwPageCount(*totalRows) {
			return nil, errors.New("Invalid JW lesson-search pagination")
		}
		return nil, nil
	case "jw.validate_lesson_pages":
		var args struct {
			Totals    []int `json:"totals"`
			LessonIDs []int `json:"lesson_ids"`
		}
		if err := decodeArgs(data, &args); err != nil {
			return nil, err
		}
		if len(args.Totals) == 0 || !jwCompletePages(args.Totals, args.LessonIDs) {
			return nil, errors.New("JW lesson-search changed during pagination")
		}
		return nil, nil
	case "jw.validate_schedule":
		var args struct {
			SemesterID string `json:"semester_id"`
			Chunk      int    `json:"chunk"`
			Requested  []int  `json:"requested"`
			Lessons    []int  `json:"lessons"`
			Schedules  []int  `json:"schedules"`
			Groups     []int  `json:"groups"`
		}
		if err := decodeArgs(data, &args); err != nil {
			return nil, err
		}
		return nil, validateJWSchedule(args.SemesterID, args.Chunk, args.Requested, args.Lessons, args.Schedules, args.Groups)
	default:
		return nil, errors.New("unknown JW collector decision")
	}
}

func jwDecimalID(value string) bool {
	if value == "" {
		return false
	}
	for _, c := range value {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func jwSemesters(body string) ([][2]string, error) {
	root, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	var terms [][2]string
	ids := make(map[string]bool)
	for node := range root.Descendants() {
		if node.Type != html.ElementNode || node.Data != "select" || jwAttribute(node, "id") != "semester" {
			continue
		}
		for option := range node.Descendants() {
			if option.Type != html.ElementNode || option.Data != "option" {
				continue
			}
			id := jwAttribute(option, "value")
			var name strings.Builder
			for text := range option.Descendants() {
				if text.Type == html.TextNode {
					name.WriteString(strings.TrimSpace(text.Data))
				}
			}
			if !jwDecimalID(id) || name.Len() == 0 {
				return nil, errors.New("JW returned no valid semester list")
			}
			if ids[id] {
				return nil, errors.New("JW returned duplicate semester IDs")
			}
			ids[id] = true
			terms = append(terms, [2]string{id, name.String()})
		}
	}
	if len(terms) == 0 {
		return nil, errors.New("JW returned no valid semester list")
	}
	return terms, nil
}

func jwAttribute(node *html.Node, key string) string {
	for _, attr := range node.Attr {
		if attr.Key == key {
			return attr.Val
		}
	}
	return ""
}

func jwPageCount(rows int) int {
	if rows == 0 {
		return 0
	}
	return 1 + (rows-1)/jwLessonPageSize
}

func jwCompletePages(totals, lessonIDs []int) bool {
	total := totals[0]
	if len(lessonIDs) != total {
		return false
	}
	for _, count := range totals {
		if count != total {
			return false
		}
	}
	return len(jwLessonSet(lessonIDs)) == total
}

func validateJWSchedule(semesterID string, chunk int, requested, lessons, schedules, groups []int) error {
	if lessons == nil {
		return fmt.Errorf("JW response has no lesson list for %s", semesterID)
	}
	ids := jwLessonSet(requested)
	if len(lessons) != len(ids) || len(jwLessonSet(lessons)) != len(ids) || !jwReferencesRequested(ids, lessons) {
		return fmt.Errorf("JW returned unexpected lesson IDs for %s chunk %d", semesterID, chunk)
	}
	if !jwReferencesRequested(ids, schedules) || !jwReferencesRequested(ids, groups) {
		return fmt.Errorf("JW schedule/group list is incomplete for %s", semesterID)
	}
	return nil
}

func jwLessonSet(lessonIDs []int) map[int]bool {
	ids := make(map[int]bool, len(lessonIDs))
	for _, id := range lessonIDs {
		ids[id] = true
	}
	return ids
}

func jwReferencesRequested(ids map[int]bool, references []int) bool {
	if references == nil {
		return false
	}
	for _, id := range references {
		if !ids[id] {
			return false
		}
	}
	return true
}
