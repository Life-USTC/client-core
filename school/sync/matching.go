package schoolsync

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Life-USTC/client-core/school"
)

var schoolTimeLocation = time.FixedZone("Asia/Shanghai", 8*60*60)

func uniqueLessonCodes(items []school.CurriculumItem) []string {
	set := make(map[string]struct{}, len(items))
	var codes []string
	for _, item := range items {
		code := strings.TrimSpace(item.LessonCode)
		if code == "" {
			continue
		}
		if _, ok := set[code]; ok {
			continue
		}
		set[code] = struct{}{}
		codes = append(codes, code)
	}
	return codes
}

func anySlice(value any) []any {
	items, ok := value.([]any)
	if !ok {
		return nil
	}
	return items
}

func uniqueStrings(values []string) []string {
	set := make(map[string]struct{}, len(values))
	var out []string
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := set[value]; ok {
			continue
		}
		set[value] = struct{}{}
		out = append(out, value)
	}
	return out
}

func sortedIntsFromSet(set map[int]struct{}) []int {
	ids := make([]int, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

func sectionsByCode(raw any) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, section := range rowsFromAny(raw) {
		code := anyString(section["code"])
		if code != "" {
			out[code] = section
		}
	}
	return out
}

func sectionsByCourseName(curriculum []school.CurriculumItem, byCode map[string]map[string]any) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, item := range curriculum {
		section := byCode[item.LessonCode]
		if section == nil {
			continue
		}
		courseName := normalizeHomeworkKey(item.CourseName)
		if courseName != "" {
			out[courseName] = section
		}
	}
	return out
}

func resolveBlackboardLifeSemester(semesters []map[string]any, blackboardSemesterCode string) (string, bool) {
	year, term, ok := parseBlackboardSemesterCode(blackboardSemesterCode)
	if !ok {
		return "", false
	}
	for _, row := range semesters {
		id, ok := anyIntString(row["id"])
		if !ok {
			continue
		}
		name := anyString(row["nameCn"])
		if strings.Contains(name, year+"年") && strings.Contains(name, term) {
			return id, true
		}
	}
	return "", false
}

func parseBlackboardSemesterCode(code string) (string, string, bool) {
	code = strings.TrimSpace(code)
	if len(code) != 6 {
		return "", "", false
	}
	year := code[:4]
	for _, r := range year {
		if r < '0' || r > '9' {
			return "", "", false
		}
	}
	switch code[4:] {
	case "SP":
		return year, "春季", true
	case "SU":
		return year, "夏季", true
	case "FA":
		return year, "秋季", true
	default:
		return "", "", false
	}
}

func homeworkSectionKey(item school.HomeworkItem) string {
	code := strings.TrimSpace(item.LessonCode)
	semester := strings.TrimSpace(item.SemesterCode)
	if code == "" || semester == "" {
		return ""
	}
	return code + "|" + semester
}

func matchLifeHomework(existing []map[string]any, item school.HomeworkItem) map[string]any {
	title := normalizeHomeworkKey(item.Title)
	due := normalizedHomeworkTimeKey(item.EndAt)
	for _, row := range existing {
		if normalizeHomeworkKey(anyString(row["title"])) != title {
			continue
		}
		if normalizedHomeworkTimeKey(anyString(row["submissionDueAt"])) == due {
			return row
		}
	}
	return nil
}

func unwrapHomeworkMap(raw any) map[string]any {
	row := asMap(raw)
	if row == nil {
		return nil
	}
	if homework := asMap(row["homework"]); homework != nil {
		return homework
	}
	return row
}

func schoolHomeworkCompletion(item school.HomeworkItem) (bool, bool) {
	switch normalizeHomeworkKey(item.Status) {
	case "submitted", "graded":
		return true, true
	case "已提交", "已评分", "需要评分":
		return true, true
	case "pending", "overdue":
		return false, true
	case "尚未提交", "尚未评分":
		return false, true
	default:
		return false, false
	}
}

func normalizeHomeworkKey(value string) string {
	return strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(value)), " "))
}

func lifeHomeworkTime(value string) string {
	parsed, ok := parseHomeworkTime(value)
	if !ok {
		return ""
	}
	return parsed.Format(time.RFC3339)
}

func normalizedHomeworkTimeKey(value string) string {
	parsed, ok := parseHomeworkTime(value)
	if !ok {
		return ""
	}
	return parsed.UTC().Format(time.RFC3339)
}

func parseHomeworkTime(value string) (time.Time, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed, true
		}
	}
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02"} {
		if parsed, err := time.ParseInLocation(layout, value, schoolTimeLocation); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

func extractSectionIDs(raw any) []int {
	sections, ok := raw.([]any)
	if !ok {
		return nil
	}

	ids := make([]int, 0, len(sections))
	for _, section := range sections {
		row, ok := section.(map[string]any)
		if !ok {
			continue
		}
		switch value := row["id"].(type) {
		case float64:
			ids = append(ids, int(value))
		case string:
			id, err := strconv.Atoi(value)
			if err == nil {
				ids = append(ids, id)
			}
		}
	}
	return ids
}

// MatchSemester identifies the Server semester for a school academic term.
func MatchSemester(semesters []map[string]any, schoolSemester school.Semester) (string, map[string]any, bool) {
	if len(semesters) == 0 {
		return "", nil, false
	}

	schoolCode := strings.TrimSpace(schoolSemester.Code)
	schoolID := strconv.Itoa(schoolSemester.ID)
	schoolName := strings.TrimSpace(schoolSemester.Name())

	var fallbackID string
	var fallbackRow map[string]any
	for _, row := range semesters {
		id, ok := anyIntString(row["id"])
		if !ok {
			continue
		}
		if jwID, ok := anyInt(row["jwId"]); ok && jwID == schoolSemester.ID {
			return id, row, true
		}

		code := anyString(row["code"])
		name := anyString(row["nameCn"])
		if code == "" && name == "" {
			continue
		}
		if code == schoolID {
			return id, row, true
		}
		if fallbackID == "" && ((schoolCode != "" && code == schoolCode) || (schoolName != "" && name == schoolName)) {
			fallbackID = id
			fallbackRow = row
		}
	}
	if fallbackID != "" {
		return fallbackID, fallbackRow, true
	}
	return "", nil, false
}

func anyInt(value any) (int, bool) {
	switch typed := value.(type) {
	case int:
		return typed, true
	case int32:
		return int(typed), true
	case int64:
		return int(typed), true
	case float64:
		return int(typed), true
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(typed))
		if err == nil {
			return parsed, true
		}
	}
	return 0, false
}

func anyIntString(value any) (string, bool) {
	parsed, ok := anyInt(value)
	if !ok {
		return "", false
	}
	return strconv.Itoa(parsed), true
}

func anyString(value any) string {
	if value == nil {
		return ""
	}
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	default:
		return strings.TrimSpace(fmt.Sprint(value))
	}
}

func asMap(value any) map[string]any {
	row, _ := value.(map[string]any)
	return row
}

func rowsFromAny(value any) []map[string]any {
	entries, ok := value.([]any)
	if !ok {
		return nil
	}
	rows := make([]map[string]any, 0, len(entries))
	for _, item := range entries {
		if row := asMap(item); row != nil {
			rows = append(rows, row)
		}
	}
	return rows
}
