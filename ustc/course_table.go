// Package ustc shares USTC request construction and response parsing between clients.
package ustc

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
)

// CourseTablePageURL redirects an authenticated student to their course table.
const CourseTablePageURL = "https://jw.ustc.edu.cn/for-std/course-table"

// ScheduleTableURL serves authenticated student tables and lesson schedules.
const ScheduleTableURL = "https://jw.ustc.edu.cn/ws/schedule-table/datum"

var studentIDPattern = regexp.MustCompile(`/course-table/(?:info/)?([0-9]+)/?$`)

// CourseTableDataURL identifies the undergraduate table for the selected semester.
// StudentID is the numeric identifier returned by StudentIDFromCourseTableURL.
func CourseTableDataURL(semesterID int, studentID string) string {
	return fmt.Sprintf("%s/get-data?bizTypeId=2&semesterId=%d&dataId=%s", CourseTablePageURL, semesterID, studentID)
}

// StudentIDFromCourseTableURL reads the student identifier from the final
// course-table redirect, rather than from an unrelated number in the URL.
func StudentIDFromCourseTableURL(rawURL string) (string, error) {
	if target, err := url.Parse(rawURL); err == nil {
		if match := studentIDPattern.FindStringSubmatch(target.EscapedPath()); len(match) == 2 {
			return match[1], nil
		}
	}
	return "", errors.New("could not extract jw student id from course table redirect")
}

// CourseTable contains the selected lesson identifiers and any embedded details.
// Clients choose how to handle an empty table and how to obtain missing details.
type CourseTable struct {
	LessonIDs []int
	Lessons   []Lesson
}

// ParseCourseTable reads studentTableVm first, then top-level fields, then
// details indexed by lesson ID.
// Identifiers are sorted and deduplicated; embedded details retain their order.
func ParseCourseTable(data []byte) (CourseTable, error) {
	return parseCourseTable(data, false)
}

// ParseCourseTableResponse recognizes an empty semester only when a complete
// JSON response contains an explicit lessonIds array. Nonempty tables use the
// same decoding rules as ParseCourseTable.
func ParseCourseTableResponse(data []byte) (CourseTable, error) {
	return parseCourseTable(data, true)
}

func parseCourseTable(data []byte, requireExplicitEmpty bool) (CourseTable, error) {
	var payload struct {
		StudentTableVM struct {
			LessonIDs []int    `json:"lessonIds"`
			Lessons   []Lesson `json:"lessons"`
		} `json:"studentTableVm"`
		LessonIDs       []int             `json:"lessonIds"`
		Lessons         []Lesson          `json:"lessons"`
		LessonID2Lesson map[string]Lesson `json:"lessonId2Lesson"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&payload); err != nil {
		return CourseTable{}, fmt.Errorf("decode course table data: %w", err)
	}

	lessonIDs := payload.StudentTableVM.LessonIDs
	if len(lessonIDs) == 0 {
		lessonIDs = payload.LessonIDs
	}
	if len(lessonIDs) == 0 {
		if requireExplicitEmpty {
			if payload.StudentTableVM.LessonIDs == nil && payload.LessonIDs == nil {
				return CourseTable{}, errors.New("missing JW lesson IDs array")
			}
			if len(bytes.Trim(data[decoder.InputOffset():], " \t\r\n")) != 0 {
				return CourseTable{}, errors.New("unexpected data after empty JW course table")
			}
		}
		return CourseTable{LessonIDs: []int{}, Lessons: []Lesson{}}, nil
	}

	slices.Sort(lessonIDs)
	lessons := payload.StudentTableVM.Lessons
	if len(lessons) == 0 {
		lessons = payload.Lessons
	}
	if len(lessons) == 0 && len(payload.LessonID2Lesson) > 0 {
		for _, lessonID := range lessonIDs {
			if lesson, ok := payload.LessonID2Lesson[strconv.Itoa(lessonID)]; ok {
				lessons = append(lessons, lesson)
			}
		}
	}
	return CourseTable{LessonIDs: slices.Compact(lessonIDs), Lessons: lessons}, nil
}
