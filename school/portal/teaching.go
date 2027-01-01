package portal

import (
	"context"
	"net/url"
	"strconv"
	"time"

	"github.com/Life-USTC/client-core/ustc"
)

const teachingHost = "catalog.ustc.edu.cn"
const teachingPath = "/api/teach"

// ClassroomQuery selects one day in the campus calendar.
type ClassroomQuery struct {
	Date string `json:"date"`
}

// ClassroomDay is the Catalog occupancy feed for the date requested.
type ClassroomDay struct {
	Date      string             `json:"date"`
	Timetable ClassroomTimetable `json:"timetable"`
}

// ClassroomTimetable preserves the categories used by the room query.
type ClassroomTimetable struct {
	Lessons     []RoomSlot `json:"lessons,omitempty"`
	TempLessons []RoomSlot `json:"tmpLessons,omitempty"`
	Occupancy   []RoomSlot `json:"roomOccupies,omitempty"`
	Exams       []RoomSlot `json:"exams,omitempty"`
	MakeupExams []RoomSlot `json:"makeupExams,omitempty"`
	TempExams   []RoomSlot `json:"tmpExams,omitempty"`
}

// RoomSlot describes a period of scheduled or reserved use. Start and end
// retain the local time format supplied by the source.
type RoomSlot struct {
	ID            int          `json:"id,omitempty"`
	CourseID      string       `json:"courseId,omitempty"`
	CourseType    string       `json:"courseType,omitempty"`
	Hours         float64      `json:"hours,omitempty"`
	Teachers      []string     `json:"teachers,omitempty"`
	BuildingCode  string       `json:"buildingCode,omitempty"`
	ClassroomName string       `json:"classroomName,omitempty"`
	CourseName    string       `json:"courseName,omitempty"`
	Start         string       `json:"start,omitempty"`
	End           string       `json:"end,omitempty"`
	Type          string       `json:"type,omitempty"`
	Lessons       []ExamLesson `json:"lessons,omitempty"`
}

// ExamLesson describes the academic entry associated with an exam period.
type ExamLesson struct {
	ID         int    `json:"id,omitempty"`
	Code       string `json:"code,omitempty"`
	NameZh     string `json:"nameZh,omitempty"`
	CourseType string `json:"courseType,omitempty"`
}

// Classrooms returns room occupancy for a campus date.
func (c *Client) Classrooms(ctx context.Context, in ClassroomQuery) (ClassroomDay, error) {
	day, err := time.Parse(time.DateOnly, in.Date)
	if err != nil || day.Year() == 0 || day.Format(time.DateOnly) != in.Date {
		return ClassroomDay{}, invalidInput("date")
	}
	var payload struct {
		Timetable *ClassroomTimetable `json:"timetable"`
	}
	err = c.get(ctx, teachingHost, teachingPath+"/timetable-public-all/"+day.Format(time.DateOnly), nil, &payload)
	if err != nil {
		return ClassroomDay{}, err
	}
	if payload.Timetable == nil {
		return ClassroomDay{}, ErrResponse
	}
	timetable := *payload.Timetable
	if timetable.Lessons == nil && timetable.TempLessons == nil && timetable.Occupancy == nil &&
		timetable.Exams == nil && timetable.MakeupExams == nil && timetable.TempExams == nil {
		return ClassroomDay{}, ErrResponse
	}
	return ClassroomDay{Date: in.Date, Timetable: timetable}, nil
}

// Semester describes an available Catalog teaching term.
type Semester struct {
	ID     int    `json:"id"`
	Code   string `json:"code,omitempty"`
	NameZh string `json:"nameZh,omitempty"`
	NameEn string `json:"nameEn,omitempty"`
	Start  string `json:"start,omitempty"`
	End    string `json:"end,omitempty"`
	IsLast bool   `json:"isLast"`
}

// Semesters returns the available Catalog terms.
func (c *Client) Semesters(ctx context.Context, _ Empty) ([]Semester, error) {
	endpoint, err := url.Parse(ustc.CatalogSemestersURL)
	if err != nil {
		return nil, err
	}
	var terms []struct {
		ustc.UndergraduateSemester
		NameZh string `json:"nameZh"`
		NameEn string `json:"nameEn"`
		Start  string `json:"start"`
		End    string `json:"end"`
	}
	if err := c.get(ctx, endpoint.Host, endpoint.Path, nil, &terms); err != nil {
		return nil, err
	}
	if terms == nil {
		return nil, ErrResponse
	}
	results := make([]Semester, 0, len(terms))
	for _, term := range terms {
		if term.ID <= 0 {
			return nil, ErrResponse
		}
		result := Semester{
			ID: term.ID, Code: term.Code, IsLast: term.IsLast,
			NameZh: term.NameZh, NameEn: term.NameEn, Start: term.Start, End: term.End,
		}
		if result.NameZh == "" {
			result.NameZh = term.SemesterCn
		}
		if result.NameEn == "" {
			result.NameEn = term.SemesterEn
		}
		if result.Start == "" {
			result.Start = term.StartDate
		}
		if result.End == "" {
			result.End = term.EndDate
		}
		results = append(results, result)
	}
	return results, nil
}

// Department describes a college and the departments in its Catalog branch.
type Department struct {
	ID       int              `json:"id"`
	Code     string           `json:"code,omitempty"`
	NameZh   string           `json:"nameZh,omitempty"`
	NameEn   string           `json:"nameEn,omitempty"`
	Children []DepartmentUnit `json:"children,omitempty"`
}

// DepartmentUnit describes a department under a college.
type DepartmentUnit struct {
	ID     int    `json:"id"`
	Code   string `json:"code,omitempty"`
	NameZh string `json:"nameZh,omitempty"`
	NameEn string `json:"nameEn,omitempty"`
}

// Departments returns the college tree used by the lesson filters.
func (c *Client) Departments(ctx context.Context, _ Empty) ([]Department, error) {
	var departments []Department
	if err := c.get(ctx, teachingHost, teachingPath+"/department/college-tree", nil, &departments); err != nil {
		return nil, err
	}
	if departments == nil {
		return nil, ErrResponse
	}
	for _, department := range departments {
		if department.ID <= 0 {
			return nil, ErrResponse
		}
		for _, child := range department.Children {
			if child.ID <= 0 {
				return nil, ErrResponse
			}
		}
	}
	return departments, nil
}

// LessonQuery selects a term by its Catalog ID.
type LessonQuery struct {
	SemesterID int `json:"semesterId"`
}

// CatalogLabel holds a localized label as returned by the Catalog.
type CatalogLabel struct {
	Chinese string `json:"cn,omitempty"`
	English string `json:"en,omitempty"`
}

// CatalogCourse holds the course metadata shared by multiple lesson sections.
type CatalogCourse struct {
	ID      int    `json:"id,omitempty"`
	Code    string `json:"code,omitempty"`
	Chinese string `json:"cn,omitempty"`
	English string `json:"en,omitempty"`
}

// CatalogDepartment is the teaching unit associated with a lesson.
type CatalogDepartment struct {
	Code    string `json:"code,omitempty"`
	Chinese string `json:"cn,omitempty"`
	English string `json:"en,omitempty"`
	College bool   `json:"college"`
}

// OfferedLesson describes one published section and its aggregate enrollment.
type OfferedLesson struct {
	Teachers                []CatalogLabel     `json:"teacherAssignmentList,omitempty"`
	Classes                 []CatalogLabel     `json:"adminClasses,omitempty"`
	Schedule                *CatalogLabel      `json:"dateTimePlacePersonText,omitempty"`
	ID                      int                `json:"id"`
	Code                    string             `json:"code,omitempty"`
	Course                  *CatalogCourse     `json:"course,omitempty"`
	Credits                 *float64           `json:"credits,omitempty"`
	Period                  *int               `json:"period,omitempty"`
	PeriodsPerWeek          *float64           `json:"periodsPerWeek,omitempty"`
	DateTimePlaceText       string             `json:"dateTimePlaceText,omitempty"`
	Enrollment              *int               `json:"stdCount,omitempty"`
	Capacity                *int               `json:"limitCount,omitempty"`
	GraduateAndPostgraduate *bool              `json:"graduateAndPostgraduate,omitempty"`
	CourseType              *CatalogLabel      `json:"courseType,omitempty"`
	CourseGradation         *CatalogLabel      `json:"courseGradation,omitempty"`
	CourseCategory          *CatalogLabel      `json:"courseCategory,omitempty"`
	CourseClassification    *CatalogLabel      `json:"courseClassify,omitempty"`
	OpenDepartment          *CatalogDepartment `json:"openDepartment,omitempty"`
	Campus                  *CatalogLabel      `json:"campus,omitempty"`
	ExamMode                *CatalogLabel      `json:"examMode,omitempty"`
	TeachingLanguage        *CatalogLabel      `json:"teachLang,omitempty"`
	Education               *CatalogLabel      `json:"education,omitempty"`
	ClassType               *CatalogLabel      `json:"classType,omitempty"`
}

// Lessons returns the semester-wide section list. Callers can filter the result.
func (c *Client) Lessons(ctx context.Context, in LessonQuery) ([]OfferedLesson, error) {
	if in.SemesterID <= 0 {
		return nil, invalidInput("semesterId")
	}
	var lessons []OfferedLesson
	if err := c.get(ctx, teachingHost, teachingPath+"/lesson/list-for-teach/"+strconv.Itoa(in.SemesterID), nil, &lessons); err != nil {
		return nil, err
	}
	if lessons == nil {
		return nil, ErrResponse
	}
	for _, lesson := range lessons {
		if lesson.ID <= 0 {
			return nil, ErrResponse
		}
	}
	return lessons, nil
}

func teachingOperations() []Operation {
	return []Operation{
		operation("teaching.rooms", "按日期查询教室占用", (*Client).Classrooms),
		operation("teaching.semesters", "查询可用学期", (*Client).Semesters),
		operation("teaching.departments", "查询学院和院系", (*Client).Departments),
		operation("teaching.lessons", "按学期查询全校开课", (*Client).Lessons),
	}
}
