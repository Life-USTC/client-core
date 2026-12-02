package schoolsync

import (
	"context"
	"fmt"
	"maps"
	"strings"
	"sync"

	"github.com/Life-USTC/client-core/school"
	"github.com/Life-USTC/client-core/server/openapi"
)

type HomeworkResult struct {
	Program           school.Program        `json:"program,omitempty"`
	Semester          school.Semester       `json:"semester"`
	LifeSemester      map[string]any        `json:"lifeSemester,omitempty"`
	SchoolHomework    []school.HomeworkItem `json:"schoolHomework"`
	Created           []HomeworkItemResult  `json:"created"`
	Matched           []HomeworkItemResult  `json:"matched"`
	CompletionUpdated []HomeworkItemResult  `json:"completionUpdated"`
	Skipped           []HomeworkItemResult  `json:"skipped"`
	Unmatched         []HomeworkItemResult  `json:"unmatched"`
	Results           []HomeworkResult      `json:"results,omitempty"`
	DryRun            bool                  `json:"dryRun"`
}

type HomeworkItemResult struct {
	SchoolHomework   school.HomeworkItem `json:"schoolHomework"`
	LifeHomework     map[string]any      `json:"lifeHomework,omitempty"`
	Section          map[string]any      `json:"section,omitempty"`
	Action           string              `json:"action"`
	Reason           string              `json:"reason,omitempty"`
	Completion       bool                `json:"completion"`
	CompletionKnown  bool                `json:"completionKnown"`
	CompletionAction string              `json:"completionAction,omitempty"`
}

// Homework reads school homework and applies matching, publication and
// completion changes to the caller's authorized Life@USTC account.
func (s *Synchronizer) Homework(ctx context.Context, sources []Source, semesterID int, dryRun bool) (HomeworkResult, error) {
	var semesters []map[string]any
	if err := s.withStep("Life@USTC list semesters", func() error {
		var err error
		semesters, err = s.ListSemesters(ctx)
		return err
	}); err != nil {
		return HomeworkResult{}, err
	}
	results := make([]HomeworkResult, 0, len(sources))
	for _, source := range sources {
		result, err := s.syncHomeworkForSource(ctx, source, semesters, semesterID, dryRun)
		if err != nil {
			return HomeworkResult{}, err
		}
		results = append(results, result)
	}
	return mergeHomeworkSyncResults(results, dryRun), nil
}
func newHomeworkSyncResult(program school.Program, semester school.Semester, lifeSemester map[string]any, homework []school.HomeworkItem, dryRun bool) HomeworkResult {
	return HomeworkResult{
		Program:        program,
		Semester:       semester,
		LifeSemester:   lifeSemester,
		SchoolHomework: homework,
		Created:        []HomeworkItemResult{},
		Matched:        []HomeworkItemResult{},
		Unmatched:      []HomeworkItemResult{},
		Skipped:        []HomeworkItemResult{},
		DryRun:         dryRun,
	}
}

func (s *Synchronizer) syncHomeworkForSource(ctx context.Context, source Source, serverSemesters []map[string]any, semesterID int, dryRun bool) (HomeworkResult, error) {
	defer s.step(fmt.Sprintf("%s homework sync source", source.Program))()
	var homework []school.HomeworkItem
	if err := s.withStep(fmt.Sprintf("%s fetch school homework", source.Program), func() error {
		var err error
		homework, err = source.Client.FetchHomework(ctx)
		return err
	}); err != nil {
		return HomeworkResult{}, err
	}
	s.debug("%s homework items=%d", source.Program, len(homework))

	var sectionsByHomeworkCode map[string]map[string]any
	if err := s.withStep(fmt.Sprintf("%s map sections by homework code", source.Program), func() error {
		var err error
		sectionsByHomeworkCode, err = s.homeworkSectionsByCode(ctx, serverSemesters, homework)
		return err
	}); err != nil {
		return HomeworkResult{}, err
	}
	s.debug("%s homework-code section mappings=%d", source.Program, len(sectionsByHomeworkCode))

	needsCourseMapping := false
	for _, item := range homework {
		if _, ok := sectionsByHomeworkCode[homeworkSectionKey(item)]; !ok {
			needsCourseMapping = true
			break
		}
	}

	var semester school.Semester
	var lifeSemester map[string]any
	sectionsByCourse := map[string]map[string]any{}
	if needsCourseMapping {
		if err := s.withStep(fmt.Sprintf("%s map sections by course", source.Program), func() error {
			var err error
			semester, lifeSemester, sectionsByCourse, err = s.homeworkSectionsByCourse(ctx, source, serverSemesters, semesterID)
			return err
		}); err != nil {
			return HomeworkResult{}, err
		}
		s.debug("%s course section mappings=%d", source.Program, len(sectionsByCourse))
	} else {
		s.debug("%s skipped course section mapping; homework codes covered all items", source.Program)
	}

	result := newHomeworkSyncResult(source.Program, semester, lifeSemester, homework, dryRun)
	bySection := map[string]*SectionHomework{}
	for _, item := range homework {
		section, ok := sectionsByHomeworkCode[homeworkSectionKey(item)]
		if !ok {
			section, ok = sectionsByCourse[normalizeHomeworkKey(item.CourseName)]
		}
		if !ok {
			result.Unmatched = append(result.Unmatched, HomeworkItemResult{
				SchoolHomework: item,
				Action:         "unmatched",
				Reason:         "no matched Life@USTC section for course",
			})
			continue
		}

		sectionID, ok := anyIntString(section["id"])
		if !ok || sectionID == "" {
			result.Unmatched = append(result.Unmatched, HomeworkItemResult{
				SchoolHomework: item,
				Section:        section,
				Action:         "unmatched",
				Reason:         "matched section has no id",
			})
			continue
		}

		assignments, ok := bySection[sectionID]
		if !ok {
			if err := s.withStep(fmt.Sprintf("Life@USTC list homework section=%s", sectionID), func() error {
				var err error
				assignments, err = s.OpenSectionHomework(ctx, section)
				return err
			}); err != nil {
				return HomeworkResult{}, err
			}
			bySection[sectionID] = assignments
		}

		row, err := assignments.Sync(ctx, item, dryRun)
		if err != nil {
			return HomeworkResult{}, err
		}
		if row.Action == "created" {
			result.Created = append(result.Created, row)
		} else {
			result.Matched = append(result.Matched, row)
		}
		if row.CompletionKnown {
			result.CompletionUpdated = append(result.CompletionUpdated, row)
		}
	}
	return result, nil
}

func (s *Synchronizer) homeworkSectionsByCode(ctx context.Context, serverSemesters []map[string]any, homework []school.HomeworkItem) (map[string]map[string]any, error) {
	codesByLifeSemester := map[string][]string{}
	blackboardSemesterByLifeCode := map[string]string{}
	for _, item := range homework {
		code := strings.TrimSpace(item.LessonCode)
		semesterCode := strings.TrimSpace(item.SemesterCode)
		if code == "" || semesterCode == "" {
			continue
		}
		lifeSemesterID, ok := resolveBlackboardLifeSemester(serverSemesters, semesterCode)
		if !ok {
			continue
		}
		codesByLifeSemester[lifeSemesterID] = append(codesByLifeSemester[lifeSemesterID], code)
		blackboardSemesterByLifeCode[lifeSemesterID+"|"+code] = semesterCode
	}

	out := map[string]map[string]any{}
	for lifeSemesterID, codes := range codesByLifeSemester {
		codes = uniqueStrings(codes)
		matchRaw, err := readMap[openapi.MatchSectionCodesResponseSchema](s.server.MatchSectionCodes(ctx, newMatchSectionCodesBody(codes, lifeSemesterID)))
		if err != nil {
			return nil, err
		}
		for code, section := range sectionsByCode(asMap(matchRaw)["sections"]) {
			semesterCode := blackboardSemesterByLifeCode[lifeSemesterID+"|"+code]
			out[code+"|"+semesterCode] = section
		}
	}
	return out, nil
}

func (s *Synchronizer) homeworkSectionsByCourse(ctx context.Context, source Source, serverSemesters []map[string]any, semesterID int) (school.Semester, map[string]any, map[string]map[string]any, error) {
	curricula, err := s.homeworkSyncCurricula(ctx, source, semesterID)
	if err != nil {
		return school.Semester{}, nil, nil, err
	}
	if len(curricula) == 0 {
		return school.Semester{}, nil, nil, fmt.Errorf("no school lesson codes found for %s", source.Program)
	}

	var firstSemester school.Semester
	var firstLifeSemester map[string]any
	sectionsByCourse := map[string]map[string]any{}
	for index, curriculum := range curricula {
		if index == 0 {
			firstSemester = curriculum.Semester
		}
		codes := uniqueLessonCodes(curriculum.Items)
		if len(codes) == 0 {
			continue
		}
		lifeSemesterID, lifeSemester, ok := MatchSemester(serverSemesters, curriculum.Semester)
		if !ok {
			continue
		}
		if firstLifeSemester == nil {
			firstLifeSemester = lifeSemester
		}
		matchRaw, err := readMap[openapi.MatchSectionCodesResponseSchema](s.server.MatchSectionCodes(ctx, newMatchSectionCodesBody(codes, lifeSemesterID)))
		if err != nil {
			return school.Semester{}, nil, nil, err
		}
		matchMap := asMap(matchRaw)
		for course, section := range sectionsByCourseName(curriculum.Items, sectionsByCode(matchMap["sections"])) {
			sectionsByCourse[course] = section
		}
	}
	if len(sectionsByCourse) == 0 {
		return school.Semester{}, nil, nil, fmt.Errorf("could not map any %s school semesters to Life@USTC sections", source.Program)
	}
	return firstSemester, firstLifeSemester, sectionsByCourse, nil
}

func (s *Synchronizer) homeworkSyncCurricula(ctx context.Context, source Source, semesterID int) ([]Curriculum, error) {
	if semesterID != 0 || source.Program.IsGraduate() {
		semester, curriculum, err := source.Client.FetchCurriculum(ctx, semesterID)
		if err != nil {
			return nil, err
		}
		if len(uniqueLessonCodes(curriculum)) == 0 {
			return nil, nil
		}
		return []Curriculum{{
			Program:  source.Program,
			Semester: semester,
			Items:    curriculum,
		}}, nil
	}

	curricula, _, err := s.fetchAllCurricula(ctx, source)
	return curricula, err
}

func mergeHomeworkSyncResults(results []HomeworkResult, dryRun bool) HomeworkResult {
	merged := HomeworkResult{
		Program:           "all",
		SchoolHomework:    []school.HomeworkItem{},
		Created:           []HomeworkItemResult{},
		Matched:           []HomeworkItemResult{},
		CompletionUpdated: []HomeworkItemResult{},
		Skipped:           []HomeworkItemResult{},
		Unmatched:         []HomeworkItemResult{},
		Results:           results,
		DryRun:            dryRun,
	}
	if len(results) == 1 {
		results[0].Results = nil
		return results[0]
	}
	for _, result := range results {
		merged.SchoolHomework = append(merged.SchoolHomework, result.SchoolHomework...)
		merged.Created = append(merged.Created, result.Created...)
		merged.Matched = append(merged.Matched, result.Matched...)
		merged.CompletionUpdated = append(merged.CompletionUpdated, result.CompletionUpdated...)
		merged.Skipped = append(merged.Skipped, result.Skipped...)
		merged.Unmatched = append(merged.Unmatched, result.Unmatched...)
	}
	return merged
}

func (s *Synchronizer) createLifeHomework(ctx context.Context, sectionID string, item school.HomeworkItem) (map[string]any, error) {
	sectionIdUnion := openapi.HomeworkCreateRequestSchema_0_SectionId{}
	_ = sectionIdUnion.FromHomeworkCreateRequestSchema0SectionId0(sectionID)
	schemaBody := openapi.HomeworkCreateRequestSchema0{
		SectionId: sectionIdUnion,
		Title:     item.Title,
	}
	if start := lifeHomeworkTime(item.StartAt); start != "" {
		startUnion := openapi.HomeworkCreateRequestSchema_0_SubmissionStartAt{}
		_ = startUnion.FromHomeworkCreateRequestSchema0SubmissionStartAt0(start)
		schemaBody.SubmissionStartAt = &startUnion
	}
	if due := lifeHomeworkTime(item.EndAt); due != "" {
		dueUnion := openapi.HomeworkCreateRequestSchema_0_SubmissionDueAt{}
		_ = dueUnion.FromHomeworkCreateRequestSchema0SubmissionDueAt0(due)
		schemaBody.SubmissionDueAt = &dueUnion
	}
	body := openapi.CommunitySectionHomeworkCreateJSONRequestBody{}
	_ = body.FromHomeworkCreateRequestSchema0(schemaBody)
	raw, err := readMap[openapi.HomeworkCreateResponseSchema](
		s.server.CommunitySectionHomeworkCreate(ctx, body),
	)
	if err != nil {
		return nil, err
	}
	return unwrapHomeworkMap(raw), nil
}

func (s *Synchronizer) setLifeHomeworkCompletion(ctx context.Context, homeworkID string, completed bool) error {
	_, err := readMap[openapi.HomeworkCompletionResponseSchema](s.server.SetHomeworkCompletion(ctx, homeworkID, openapi.SetHomeworkCompletionJSONRequestBody{
		Completed: completed,
	}))
	return err
}

// SectionHomework reuses a complete list of existing assignments throughout
// one synchronization run.
type SectionHomework struct {
	mu       sync.Mutex
	owner    *Synchronizer
	id       string
	section  map[string]any
	existing []map[string]any
}

// OpenSectionHomework loads all existing assignments for one matched section.
func (s *Synchronizer) OpenSectionHomework(ctx context.Context, section map[string]any) (*SectionHomework, error) {
	sectionID, ok := anyIntString(section["id"])
	if !ok {
		return nil, fmt.Errorf("matched section has no id")
	}
	existing, err := s.fetchLifeHomeworksForSection(ctx, sectionID)
	if err != nil {
		return nil, err
	}
	return &SectionHomework{owner: s, id: sectionID, section: maps.Clone(section), existing: existing}, nil
}

// Sync matches or creates an assignment, then applies a known completion state.
func (h *SectionHomework) Sync(ctx context.Context, item school.HomeworkItem, dryRun bool) (HomeworkItemResult, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return HomeworkItemResult{}, err
	}
	matched := matchLifeHomework(h.existing, item)
	homeworkID := anyString(matched["id"])
	action := "matched"
	if homeworkID == "" {
		action = "created"
		if !dryRun {
			created, err := h.owner.createLifeHomework(ctx, h.id, item)
			if err != nil {
				return HomeworkItemResult{}, err
			}
			matched = created
			homeworkID = anyString(created["id"])
			if homeworkID == "" {
				return HomeworkItemResult{}, fmt.Errorf("created homework for %q did not return an id", item.Title)
			}
			h.existing = append(h.existing, matched)
		}
	}

	completed, completionKnown := schoolHomeworkCompletion(item)
	completionAction := "unknown"
	if completionKnown {
		completionAction = "planned"
	}
	if completionKnown && !dryRun && homeworkID != "" {
		if err := h.owner.setLifeHomeworkCompletion(ctx, homeworkID, completed); err != nil {
			return HomeworkItemResult{}, err
		}
		completionAction = "updated"
	}

	return HomeworkItemResult{
		SchoolHomework:   item,
		LifeHomework:     maps.Clone(matched),
		Section:          maps.Clone(h.section),
		Action:           action,
		Completion:       completed,
		CompletionKnown:  completionKnown,
		CompletionAction: completionAction,
	}, nil
}
