package schoolsync

import (
	"context"
	"fmt"
	"iter"
	"slices"

	"github.com/Life-USTC/client-core/school"
	"github.com/Life-USTC/client-core/server/openapi"
)

// CurriculumResult is the outcome of matching and optionally subscribing to
// the semesters and teaching sections read through the school client.
type CurriculumResult struct {
	Curricula       []Curriculum            `json:"curricula"`
	Curriculum      []school.CurriculumItem `json:"curriculum"`
	Codes           []string                `json:"codes"`
	MatchedCodes    []any                   `json:"matchedCodes"`
	UnmatchedCodes  []any                   `json:"unmatchedCodes"`
	Sections        []any                   `json:"sections"`
	SectionIDs      []int                   `json:"sectionIds"`
	SemesterResults []map[string]any        `json:"semesterResults"`
	Skipped         []map[string]any        `json:"skipped"`
	DryRun          bool                    `json:"dryRun"`
	Subscription    any                     `json:"subscription,omitempty"`
}

// Curriculum fetches each school's available semesters, maps course codes to
// Life@USTC and adds matching sections unless dryRun is set.
func (s *Synchronizer) Curriculum(ctx context.Context, sources []Source, dryRun bool) (CurriculumResult, error) {
	var curricula []Curriculum
	var skipped []map[string]any
	for _, source := range sources {
		sourceCurricula, sourceSkipped, err := s.fetchAllCurricula(ctx, source)
		if err != nil {
			return CurriculumResult{}, err
		}
		curricula = append(curricula, sourceCurricula...)
		skipped = append(skipped, sourceSkipped...)
	}
	if len(curricula) == 0 {
		return CurriculumResult{}, fmt.Errorf("no school semesters with lesson codes were found")
	}

	serverSemesters, err := s.ListSemesters(ctx)
	if err != nil {
		return CurriculumResult{}, err
	}

	allSectionIDs := map[int]struct{}{}
	sectionIDsBySemester := map[string]map[int]struct{}{}
	var allCurriculum []school.CurriculumItem
	var allCodes []string
	var matchedCodes []any
	var unmatchedCodes []any
	var sections []any
	var semesterResults []map[string]any
	for _, curriculum := range curricula {
		codes := uniqueLessonCodes(curriculum.Items)
		if len(codes) == 0 {
			continue
		}
		lifeSemesterID, lifeSemester, ok := MatchSemester(serverSemesters, curriculum.Semester)
		if !ok {
			skipped = append(skipped, map[string]any{
				"program":  curriculum.Program,
				"semester": curriculum.Semester,
				"reason":   "could not map to a Life@USTC semester",
			})
			continue
		}

		matchRaw, err := readMap[openapi.MatchSectionCodesResponseSchema](s.server.MatchSectionCodes(ctx, newMatchSectionCodesBody(codes, lifeSemesterID)))
		if err != nil {
			return CurriculumResult{}, err
		}
		matchMap := asMap(matchRaw)
		semesterSectionIDs := sectionIDsBySemester[lifeSemesterID]
		if semesterSectionIDs == nil {
			semesterSectionIDs = map[int]struct{}{}
			sectionIDsBySemester[lifeSemesterID] = semesterSectionIDs
		}
		for _, sectionID := range extractSectionIDs(matchMap["sections"]) {
			allSectionIDs[sectionID] = struct{}{}
			semesterSectionIDs[sectionID] = struct{}{}
		}
		allCurriculum = append(allCurriculum, curriculum.Items...)
		allCodes = append(allCodes, codes...)
		matchedCodes = append(matchedCodes, anySlice(matchMap["matchedCodes"])...)
		unmatchedCodes = append(unmatchedCodes, anySlice(matchMap["unmatchedCodes"])...)
		sections = append(sections, anySlice(matchMap["sections"])...)
		semesterResults = append(semesterResults, map[string]any{
			"program":        curriculum.Program,
			"semester":       curriculum.Semester,
			"lifeSemester":   lifeSemester,
			"codes":          codes,
			"matchedCodes":   matchMap["matchedCodes"],
			"unmatchedCodes": matchMap["unmatchedCodes"],
			"sections":       matchMap["sections"],
		})
	}

	sectionIDs := sortedIntsFromSet(allSectionIDs)
	result := CurriculumResult{
		Curricula: curricula, Curriculum: allCurriculum, Codes: allCodes,
		MatchedCodes: matchedCodes, UnmatchedCodes: unmatchedCodes, Sections: sections,
		SectionIDs: sectionIDs, SemesterResults: semesterResults, Skipped: skipped, DryRun: dryRun,
	}

	if !dryRun && len(sectionIDs) > 0 {
		semesterIDs := make([]string, 0, len(sectionIDsBySemester))
		for lifeSemesterID := range sectionIDsBySemester {
			semesterIDs = append(semesterIDs, lifeSemesterID)
		}
		slices.Sort(semesterIDs)
		for _, lifeSemesterID := range semesterIDs {
			semesterSectionIDs := sortedIntsFromSet(sectionIDsBySemester[lifeSemesterID])
			if len(semesterSectionIDs) == 0 {
				continue
			}
			subscribeRaw, err := readMap[openapi.CalendarSubscriptionBatchResponseSchema](s.server.BatchUpdateCalendarSubscription(ctx, newSemesterScopedSubscriptionAddBody(semesterSectionIDs, lifeSemesterID)))
			if err != nil {
				return CurriculumResult{}, err
			}
			result.Subscription = subscribeRaw
		}
	}
	return result, nil
}

type Curriculum struct {
	Program  school.Program          `json:"program"`
	Semester school.Semester         `json:"semester"`
	Items    []school.CurriculumItem `json:"items"`
}

func (s *Synchronizer) fetchAllCurricula(ctx context.Context, source Source) ([]Curriculum, []map[string]any, error) {
	defer s.step(fmt.Sprintf("%s fetch curricula", source.Program))()
	var curricula []Curriculum
	var skipped []map[string]any
	for result, err := range s.curricula(ctx, source) {
		selected, items := result.Semester, result.Items
		if err != nil {
			if school.IsNoLessonData(err) && selected.ID != 0 {
				skipped = append(skipped, map[string]any{
					"program":  source.Program,
					"semester": selected,
					"reason":   err.Error(),
				})
				continue
			}
			return nil, nil, err
		}
		s.debug("%s semester=%d lessonCodes=%d items=%d", source.Program, selected.ID, len(uniqueLessonCodes(items)), len(items))
		if len(uniqueLessonCodes(items)) == 0 {
			skipped = append(skipped, map[string]any{
				"program":  source.Program,
				"semester": selected,
				"reason":   "no lesson codes",
			})
			continue
		}
		curricula = append(curricula, Curriculum{
			Program:  source.Program,
			Semester: selected,
			Items:    items,
		})
	}
	return curricula, skipped, nil
}

// A caller may supply its own Reader. Use a batched iterator when available
// while keeping the existing one-semester contract for other Readers.
func (s *Synchronizer) curricula(ctx context.Context, source Source) iter.Seq2[school.Curriculum, error] {
	if reader, ok := source.Client.(interface {
		Curricula(context.Context) iter.Seq2[school.Curriculum, error]
	}); ok {
		return reader.Curricula(ctx)
	}
	return func(yield func(school.Curriculum, error) bool) {
		var semesters []school.Semester
		if err := s.withStep(fmt.Sprintf("%s fetch semesters", source.Program), func() error {
			var err error
			semesters, err = source.Client.FetchSemesters(ctx)
			return err
		}); err != nil {
			yield(school.Curriculum{}, err)
			return
		}
		s.debug("%s semesters=%d", source.Program, len(semesters))
		seen := make(map[int]struct{}, len(semesters))
		for _, semester := range semesters {
			if err := ctx.Err(); err != nil {
				yield(school.Curriculum{Semester: semester}, err)
				return
			}
			if _, exists := seen[semester.ID]; exists {
				continue
			}
			seen[semester.ID] = struct{}{}

			var result school.Curriculum
			err := s.withStep(fmt.Sprintf("%s fetch curriculum semester=%d", source.Program, semester.ID), func() error {
				var err error
				result.Semester, result.Items, err = source.Client.FetchCurriculum(ctx, semester.ID)
				return err
			})
			if err != nil {
				result.Semester = semester
			}
			if !yield(result, err) || (err != nil && !school.IsNoLessonData(err)) {
				return
			}
		}
	}
}

func newMatchSectionCodesBody(codes []string, semesterID string) openapi.MatchSectionCodesJSONRequestBody {
	semesterIDUnion := openapi.MatchSectionCodesRequestSchema_SemesterId{}
	_ = semesterIDUnion.FromMatchSectionCodesRequestSchemaSemesterId0(semesterID)
	return openapi.MatchSectionCodesJSONRequestBody{
		Codes:      codes,
		SemesterId: &semesterIDUnion,
	}
}

func newSemesterScopedSubscriptionAddBody(sectionIDs []int, semesterID string) openapi.BatchUpdateCalendarSubscriptionJSONRequestBody {
	semesterIDUnion := openapi.CalendarSubscriptionBatchRequestSchema_SemesterId{}
	_ = semesterIDUnion.FromCalendarSubscriptionBatchRequestSchemaSemesterId0(semesterID)
	return openapi.BatchUpdateCalendarSubscriptionJSONRequestBody{
		Action:     openapi.CalendarSubscriptionBatchRequestSchemaActionAdd,
		SectionIds: &sectionIDs,
		SemesterId: &semesterIDUnion,
	}
}
