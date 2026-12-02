package collector

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"path"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

const (
	blackboardHost             = "www.bb.ustc.edu.cn"
	blackboardGatewayPath      = "/nginx_auth"
	blackboardGatewayLoginPath = blackboardGatewayPath + "/login.php"
	BlackboardOrigin           = "https://" + blackboardHost
	BlackboardLauncherPath     = "/webapps/blackboard/execute/launcher"
	BlackboardContentPath      = "/webapps/blackboard/content/listContent.jsp"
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

func isBlackboardHTTPS(endpoint *url.URL) bool {
	return endpoint.Scheme == "https" && strings.EqualFold(endpoint.Host, blackboardHost) && endpoint.User == nil
}

func isBlackboardGatewayPath(value string) bool {
	clean := path.Clean(value)
	return clean == blackboardGatewayPath || strings.HasPrefix(clean, blackboardGatewayPath+"/")
}

func blackboardGatewayLogin(rawURL, source string) (string, error) {
	gate, err := url.Parse(rawURL)
	if err != nil || !isBlackboardHTTPS(gate) || !isBlackboardGatewayPath(gate.Path) {
		return "", errors.New("unexpected Blackboard gateway page")
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(source))
	if err != nil {
		return "", errors.New("invalid Blackboard gateway document")
	}
	links := doc.Find("a").FilterFunction(func(_ int, anchor *goquery.Selection) bool {
		return blackboardText(anchor, "") == "登录"
	})
	if links.Length() != 1 {
		return "", errors.New("Blackboard gateway requires exactly one login link")
	}
	link := strings.TrimSpace(links.AttrOr("href", ""))
	if link == "" {
		return "", errors.New("missing Blackboard gateway login target")
	}
	if href, ok := doc.Find("base[href]").First().Attr("href"); ok {
		gate, err = gate.Parse(strings.TrimSpace(href))
		if err != nil || !isBlackboardHTTPS(gate) {
			return "", errors.New("unexpected Blackboard gateway document base")
		}
	}
	login, err := gate.Parse(link)
	if err != nil || !isBlackboardHTTPS(login) || login.EscapedPath() != blackboardGatewayLoginPath || login.Fragment != "" {
		return "", errors.New("unexpected Blackboard gateway login link")
	}
	return login.String(), nil
}

func blackboardGatewayComplete(rawURL string, status int) bool {
	endpoint, err := url.Parse(rawURL)
	return err == nil && status == http.StatusOK && isBlackboardHTTPS(endpoint) && !isBlackboardGatewayPath(endpoint.Path)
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
