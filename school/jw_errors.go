package school

import (
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/Life-USTC/client-core/ustc"
	"github.com/PuerkitoBio/goquery"
)

func jwRefusal(res *http.Response) error {
	u := responseURL(res)
	if u == nil || u.Scheme != "https" || u.User != nil ||
		(u.Port() != "" && u.Port() != "443") || serviceName(u) != serviceJW ||
		strings.TrimSuffix(u.Path, "/") != "/ucas-sso/error" {
		return nil
	}
	kind := ErrPermissionDenied
	if jwReportsDisabledAccount(u, res.Body) {
		kind = ErrAccountDisabled
	}
	return &Failure{Service: serviceJW, Operation: "sign-in", StatusCode: res.StatusCode, Kind: kind}
}

func jwReportsDisabledAccount(u *url.URL, body io.Reader) bool {
	for _, values := range u.Query() {
		for _, value := range values {
			if disabledAccountMessage(value) {
				return true
			}
		}
	}
	if body == nil {
		return false
	}
	document, err := goquery.NewDocumentFromReader(io.LimitReader(body, 64<<10))
	if err != nil {
		return false
	}
	if disabledAccountMessage(document.Find("body").Text()) {
		return true
	}
	return document.Find("[role=alert], .error, .message, .alert-danger").FilterFunction(func(_ int, node *goquery.Selection) bool {
		return disabledAccountMessage(node.Text())
	}).Length() > 0
}

func disabledAccountMessage(message string) bool {
	message = strings.Trim(strings.ToLower(strings.Join(strings.Fields(message), " ")), " .。!！")
	message = strings.TrimSuffix(message, "，请联系管理员")
	message = strings.TrimSuffix(message, ", please contact your administrator")
	switch message {
	case "账号禁用", "账号已禁用", "账号已被禁用", "账号被禁用",
		"账户禁用", "账户已禁用", "账户已被禁用", "账户被禁用",
		"该账号已禁用", "该账号已被禁用", "您的账号已禁用", "您的账号已被禁用",
		"用户已禁用", "用户已被禁用", "用户被禁用", "当前用户已被禁用",
		"account disabled", "account is disabled", "account has been disabled", "your account has been disabled", "user is disabled":
		return true
	default:
		return false
	}
}

func jwStudentID(res *http.Response) (string, error) {
	u := responseURL(res)
	if u == nil || u.Scheme != "https" || u.User != nil ||
		(u.Port() != "" && u.Port() != "443") || serviceName(u) != serviceJW {
		return "", schemaFailure(serviceJW, "course table redirect", nil)
	}
	id, err := ustc.StudentIDFromCourseTableURL(u.String())
	if err != nil {
		return "", schemaFailure(serviceJW, "course table redirect", err)
	}
	return id, nil
}
