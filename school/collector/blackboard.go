package collector

import (
	"encoding/json"
	"errors"
	"net/url"
	"strings"
)

const (
	BlackboardOrigin       = "https://www.bb.ustc.edu.cn"
	BlackboardLauncherPath = "/webapps/blackboard/execute/launcher"
	BlackboardContentPath  = "/webapps/blackboard/content/listContent.jsp"
)

func BlackboardLauncherURL(base, courseID string) string {
	return strings.TrimRight(base, "/") + BlackboardLauncherPath + "?type=Course&id=" + url.QueryEscape(courseID)
}

func BlackboardGuestURL(base, courseID string) string {
	launcher := BlackboardLauncherURL("", courseID)
	return strings.TrimRight(base, "/") + "/webapps/login?action=guest_login&new_loc=" + url.QueryEscape(launcher)
}

func BlackboardContentURL(base, courseID, contentID string) string {
	query := url.Values{"content_id": {contentID}, "course_id": {courseID}, "mode": {"reset"}}
	return strings.TrimRight(base, "/") + BlackboardContentPath + "?" + query.Encode()
}

func blackboardRequest(operation string, args json.RawMessage) (Request, error) {
	var input struct {
		BaseURL   string `json:"base_url"`
		CourseID  string `json:"course_id"`
		ContentID string `json:"content_id"`
	}
	if err := decodeArgs(args, &input); err != nil {
		return Request{}, err
	}
	base := input.BaseURL
	if base == "" {
		base = BlackboardOrigin
	}
	switch operation {
	case "blackboard.entry":
		return get(base), nil
	case "blackboard.guest":
		return get(BlackboardGuestURL(base, input.CourseID)), nil
	case "blackboard.launcher":
		return get(BlackboardLauncherURL(base, input.CourseID)), nil
	case "blackboard.content":
		return get(BlackboardContentURL(base, input.CourseID, input.ContentID)), nil
	default:
		return Request{}, errors.New("unknown Blackboard operation")
	}
}
