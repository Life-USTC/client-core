// Package schoolsync synchronizes USTC school records into Life@USTC.
package schoolsync

import (
	"context"
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Life-USTC/client-core/pagination"
	"github.com/Life-USTC/client-core/school"
	"github.com/Life-USTC/client-core/server"
	"github.com/Life-USTC/client-core/server/openapi"
)

// Reader supplies school records from an app-owned school client.
type Reader interface {
	FetchSemesters(context.Context) ([]school.Semester, error)
	FetchCurriculum(context.Context, int) (school.Semester, []school.CurriculumItem, error)
	FetchHomework(context.Context) ([]school.HomeworkItem, error)
}

// Source identifies the caller's account and academic program.
type Source struct {
	Program school.Program
	Client  Reader
}

type Synchronizer struct {
	server *openapi.Client
	log    func(string, ...any)
}

// New uses the caller's authorized Server client and optional progress logger.
func New(server *openapi.Client, logger func(string, ...any)) *Synchronizer {
	return &Synchronizer{server: server, log: logger}
}

func (s *Synchronizer) debug(format string, args ...any) {
	if s.log != nil {
		s.log(format, args...)
	}
}

func (s *Synchronizer) step(name string) func() {
	if s.log == nil {
		return func() {}
	}
	started := time.Now()
	s.debug("start %s", name)
	return func() {
		s.debug("done %s (%s)", name, time.Since(started).Round(time.Millisecond))
	}
}

func (s *Synchronizer) withStep(name string, run func() error) error {
	defer s.step(name)()
	return run()
}

// ListSemesters returns the complete catalog, including past semesters that
// can match historical school records.
func (s *Synchronizer) ListSemesters(ctx context.Context) ([]map[string]any, error) {
	return collectPages("/api/catalog/semesters", 100, func(page, pageSize int64) (map[string]any, error) {
		return readMap[openapi.PaginatedSemesterResponseSchema](s.server.ListSemesters(ctx, &openapi.ListSemestersParams{
			Page: &page, PageSize: &pageSize,
		}))
	})
}

func (s *Synchronizer) fetchLifeHomeworksForSection(ctx context.Context, sectionID string) ([]map[string]any, error) {
	id, err := strconv.ParseInt(sectionID, 10, 64)
	if err != nil {
		return nil, err
	}
	includeDeleted := openapi.CommunitySectionHomeworkListParamsIncludeDeletedFalse
	return collectPages("/api/community/section-homeworks", 50, func(page, pageSize int64) (map[string]any, error) {
		return readMap[openapi.HomeworksListResponseSchema](s.server.CommunitySectionHomeworkList(ctx, &openapi.CommunitySectionHomeworkListParams{
			SectionId: &id, IncludeDeleted: &includeDeleted, Page: &page, PageSize: &pageSize,
		}))
	})
}

// collectPages refuses partial results before synchronizers make writes.
func collectPages(path string, pageSize int, fetch func(page, pageSize int64) (map[string]any, error)) ([]map[string]any, error) {
	progress := pagination.NewProgress(1)
	var rows []map[string]any
	seen := map[string]struct{}{}
	var total, totalPages int
	for page := progress.NextPage(); page != 0; page = progress.NextPage() {
		response, err := fetch(int64(page), int64(pageSize))
		if err != nil {
			return nil, err
		}
		pageInfo := asMap(response["pagination"])
		pageTotal, ok := anyInt(pageInfo["total"])
		if !ok || pageTotal < 0 {
			return nil, fmt.Errorf("%s has an invalid pagination total", path)
		}
		pageCount, ok := anyInt(pageInfo["totalPages"])
		if !ok || pageCount < 0 || pageCount > 10000 || (pageTotal > 0 && pageCount == 0) {
			return nil, fmt.Errorf("%s returned an invalid page count", path)
		}
		if page == 1 {
			total, totalPages = pageTotal, pageCount
		} else if pageTotal != total || pageCount != totalPages {
			return nil, fmt.Errorf("%s changed pagination between pages", path)
		}
		batch := rowsFromAny(response["data"])
		if len(batch) > pageSize {
			return nil, fmt.Errorf("%s returned an oversized page", path)
		}
		if total == 0 && (len(batch) != 0 || totalPages > 1) {
			return nil, fmt.Errorf("%s returned inconsistent empty pagination", path)
		}
		for _, row := range batch {
			id := anyString(row["id"])
			if id == "" {
				return nil, fmt.Errorf("%s returned a row without id", path)
			}
			if _, present := seen[id]; present {
				return nil, fmt.Errorf("%s returned duplicate id %q", path, id)
			}
			seen[id] = struct{}{}
		}
		rows = append(rows, batch...)
		progress = progress.AfterPage(len(batch), page < totalPages)
	}
	if progress.ReceivedCount() != total {
		return nil, fmt.Errorf("%s returned %d of %d results", path, progress.ReceivedCount(), total)
	}
	return rows, nil
}

func readMap[T any](res *http.Response, err error) (map[string]any, error) {
	data, err := server.ReadResponseBody(res, err)
	if err != nil {
		return nil, err
	}
	contentType := res.Header.Get("Content-Type")
	mediaType, _, mediaErr := mime.ParseMediaType(contentType)
	if mediaErr != nil {
		mediaType, _, _ = strings.Cut(contentType, ";")
	}
	mediaType = strings.ToLower(strings.TrimSpace(mediaType))
	if mediaType != "application/json" && !strings.HasSuffix(mediaType, "+json") {
		return nil, fmt.Errorf("expected a JSON API response, got %q", contentType)
	}
	model, err := server.DecodeModel[T](data)
	if err != nil {
		return nil, err
	}
	projected, err := json.Marshal(model)
	if err != nil {
		return nil, err
	}
	var result map[string]any
	if err := json.Unmarshal(projected, &result); err != nil {
		return nil, err
	}
	return result, nil
}
