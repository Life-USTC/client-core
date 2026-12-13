package school

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/Life-USTC/client-core/ustc"
)

const (
	defaultStaticURL  = "https://static.life-ustc.tiankaima.dev"
	defaultCatalogURL = "https://catalog.ustc.edu.cn"
)

// NativeClient reads school data through an app-owned session, such as one
// established by an interactive CAS browser. It owns the service request
// sequences and can return payloads for the existing platform parser bindings.
type NativeClient struct {
	http *http.Client
}

func NewNativeClient(client *http.Client) *NativeClient {
	if client == nil {
		client = http.DefaultClient
	}
	return &NativeClient{http: client}
}

func (c *NativeClient) EstablishAASSession(ctx context.Context) (bool, error) {
	for _, endpoint := range []string{ustc.NativeAASSsoURL, ustc.NativeAASCASLoginURL} {
		if _, _, err := c.request(ctx, http.MethodGet, endpoint, nil); err != nil {
			return false, err
		}
	}
	res, _, err := c.request(ctx, http.MethodGet, ustc.NativeAASRootURL, nil)
	return err == nil && finalURL(res) == ustc.NativeAASHomeURL, err
}

func (c *NativeClient) FetchStudentID(ctx context.Context) (string, error) {
	res, _, err := c.request(ctx, http.MethodGet, ustc.CourseTablePageURL, nil)
	if err != nil {
		return "", err
	}
	return ustc.StudentIDFromCourseTableURL(finalURL(res))
}

func (c *NativeClient) FetchCourseTable(ctx context.Context, semesterID int, studentID string) ([]byte, error) {
	return c.get(ctx, ustc.CourseTableDataURL(semesterID, studentID))
}

func (c *NativeClient) FetchExamTable(ctx context.Context) ([]byte, error) {
	return c.get(ctx, ustc.ExamArrangementURL)
}

func (c *NativeClient) FetchScoreList(ctx context.Context, trainTypeID int) ([]byte, error) {
	return c.get(ctx, ustc.ScalarScoreListURL(trainTypeID))
}

func (c *NativeClient) FetchScheduleTable(ctx context.Context, semesterID, studentID string) ([]byte, error) {
	form := url.Values{"bizTypeId": {"2"}, "semesterId": {semesterID}, "dataId": {studentID}}
	_, data, err := c.request(ctx, http.MethodPost, ustc.ScheduleTableURL, form)
	return data, err
}

func (c *NativeClient) EstablishBlackboardSession(ctx context.Context) (bool, error) {
	res, body, err := c.request(ctx, http.MethodGet, ustc.NativeBlackboardCASLoginURL, nil)
	if err != nil {
		return false, err
	}
	link, err := ustc.ParseNativeBlackboardLoginLink(body)
	if err != nil {
		return false, err
	}
	if link != nil && link.Target != "" {
		nextBody, err := c.get(ctx, link.Target)
		if err != nil {
			return false, err
		}
		finalLink, err := ustc.ParseNativeBlackboardFinalLink(nextBody)
		if err != nil {
			return false, err
		}
		if finalLink != nil && finalLink.Target != "" {
			// Native clients skipped anchors that could not become a URL.
			// Errors from a usable link still terminate the session setup.
			if _, err := url.Parse(finalLink.Target); err == nil {
				if _, err := c.get(ctx, finalLink.Target); err != nil {
					return false, err
				}
			}
		}
	}
	// Keep the original navigation response as the signal of login success.
	return finalURL(res) == ustc.NativeBlackboardHomeURL, nil
}

func (c *NativeClient) FetchBlackboardEvents(ctx context.Context) ([]byte, error) {
	return c.get(ctx, ustc.BlackboardSelectedCalendarEventsURL)
}

func (c *NativeClient) EstablishGraduateAppSession(ctx context.Context) error {
	for _, endpoint := range []string{ustc.NativeGraduateAppSessionURL, ustc.NativeGraduateAppCASLoginURL} {
		if _, err := c.get(ctx, endpoint); err != nil {
			return err
		}
	}
	return nil
}

func (c *NativeClient) FetchStaticSemesters(ctx context.Context, baseURL string) ([]byte, error) {
	return c.getPath(ctx, baseURL, defaultStaticURL, ustc.StaticSemestersPath)
}

func (c *NativeClient) FetchStaticBus(ctx context.Context, baseURL string) ([]byte, error) {
	return c.getPath(ctx, baseURL, defaultStaticURL, "bus_data_v3.json")
}

func (c *NativeClient) FetchStaticCourseList(ctx context.Context, baseURL, semesterID string) ([]byte, error) {
	return c.getPath(ctx, baseURL, defaultStaticURL, ustc.StaticCourseListPath(semesterID))
}

func (c *NativeClient) FetchStaticCourse(ctx context.Context, baseURL, semesterID string, courseID int) ([]byte, error) {
	return c.getPath(ctx, baseURL, defaultStaticURL, ustc.StaticCoursePath(semesterID, courseID))
}

// FetchGraduateAppCourses reads the private selection through the app-owned
// session. Parse it locally with ustc.ParseGraduateAppCourseCodes and keep it
// separate from public catalog requests.
func (c *NativeClient) FetchGraduateAppCourses(ctx context.Context) ([]byte, error) {
	data, err := c.get(ctx, ustc.GraduateAppCoursesURL)
	if err != nil {
		return nil, err
	}
	return data, nil
}

func (c *NativeClient) FetchGraduateCourseIDs(ctx context.Context, baseURL, semesterID string) ([]int, error) {
	data, err := c.FetchGraduateAppCourses(ctx)
	if err != nil {
		return nil, err
	}
	codes, err := ustc.ParseGraduateAppCourseCodes(data)
	if err != nil {
		return nil, err
	}
	rawCourses, err := c.FetchStaticCourseList(ctx, baseURL, semesterID)
	if err != nil {
		return nil, err
	}
	courses, err := ustc.ParseStaticCourseList(rawCourses)
	if err != nil {
		return nil, err
	}
	return ustc.MatchStaticCourses(courses, codes), nil
}

func (c *NativeClient) FetchCatalogSemesters(ctx context.Context, baseURL string) ([]byte, error) {
	return c.getPath(ctx, baseURL, defaultCatalogURL, "api/teach/semester/list")
}

func (c *NativeClient) FetchCatalogLessons(ctx context.Context, baseURL string, semesterID int) ([]byte, error) {
	return c.getPath(ctx, baseURL, defaultCatalogURL, "api/teach/lesson/list-for-teach/"+strconv.Itoa(semesterID))
}

func (c *NativeClient) FetchCatalogExams(ctx context.Context, baseURL string, semesterID int) ([]byte, error) {
	return c.getPath(ctx, baseURL, defaultCatalogURL, "api/teach/exam/list/"+strconv.Itoa(semesterID))
}

func (c *NativeClient) getPath(ctx context.Context, baseURL, defaultURL, path string) ([]byte, error) {
	if baseURL == "" {
		baseURL = defaultURL
	}
	endpoint, err := url.JoinPath(baseURL, path)
	if err != nil {
		return nil, err
	}
	return c.get(ctx, endpoint)
}

func (c *NativeClient) get(ctx context.Context, endpoint string) ([]byte, error) {
	_, data, err := c.request(ctx, http.MethodGet, endpoint, nil)
	return data, err
}

func (c *NativeClient) request(ctx context.Context, method, endpoint string, form url.Values) (*http.Response, []byte, error) {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, nil, err
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer res.Body.Close()
	// These requests never set Range. A partial document can still parse as a complete report.
	if res.StatusCode < http.StatusOK || res.StatusCode == http.StatusPartialContent || res.StatusCode >= http.StatusMultipleChoices {
		return res, nil, fmt.Errorf("%s %s returned HTTP %d", method, req.URL.Path, res.StatusCode)
	}
	data, err := io.ReadAll(res.Body)
	return res, data, err
}

func finalURL(res *http.Response) string {
	if res == nil || res.Request == nil || res.Request.URL == nil {
		return ""
	}
	return res.Request.URL.String()
}
