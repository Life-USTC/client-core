package collector

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/Life-USTC/client-core/ustc"
	"github.com/PuerkitoBio/goquery"
)

const catalogHost = "catalog.ustc.edu.cn"
const catalogOrigin = "https://" + catalogHost
const catalogTeachAPI = catalogOrigin + "/api/teach"
const catalogLessonList = catalogTeachAPI + "/lesson/list-for-teach"
const catalogCourseProfiles = "/api/teach/course/infos"
const catalogLessonProfiles = "/api/teach/lesson/infos"

func catalogRequest(operation string, data json.RawMessage) (Request, error) {
	switch operation {
	case "catalog.sso":
		return get("https://passport.ustc.edu.cn/login?service=" + catalogOrigin + "/ustc_cas_login?next=" + catalogOrigin + "/"), nil
	case "catalog.semesters":
		return get(ustc.CatalogSemestersURL), nil
	case "catalog.departments":
		return get(catalogTeachAPI + "/department/college-tree"), nil
	case "catalog.substitutions":
		return get(catalogTeachAPI + "/course-substitute-pool/list"), nil
	case "catalog.programTree":
		return get(catalogTeachAPI + "/program/tree"), nil
	case "catalog.lessonSourcePrefix":
		return get(catalogLessonList), nil
	case "catalog.lessons", "catalog.exams":
		var args struct {
			Semester string `json:"semester"`
		}
		if err := decodeArgs(data, &args); err != nil {
			return Request{}, err
		}
		if !catalogDecimalID.MatchString(args.Semester) {
			return Request{}, errors.New("Catalog requires a decimal semester ID")
		}
		endpoint := catalogLessonList
		if operation == "catalog.exams" {
			endpoint = catalogTeachAPI + "/exam/list"
		}
		return get(endpoint + "/" + args.Semester), nil
	case "catalog.searchCourses":
		var args struct {
			Keyword string `json:"keyword"`
		}
		if err := decodeArgs(data, &args); err != nil {
			return Request{}, err
		}
		return get(catalogTeachAPI + "/course/search?keyword=" + url.QueryEscape(args.Keyword)), nil
	case "catalog.courseProfiles":
		var args struct {
			Codes []string `json:"codes"`
		}
		if err := decodeArgs(data, &args); err != nil {
			return Request{}, err
		}
		if args.Codes == nil {
			return Request{}, errors.New("Catalog course profiles require a codes array")
		}
		return postJSON(catalogOrigin+catalogCourseProfiles, args), nil
	case "catalog.lessonProfiles":
		var args struct {
			Codes    []string `json:"codes"`
			Semester int      `json:"semester"`
		}
		if err := decodeArgs(data, &args); err != nil {
			return Request{}, err
		}
		if args.Codes == nil || args.Semester <= 0 {
			return Request{}, errors.New("Catalog lesson profiles require a codes array and a positive semester ID")
		}
		return postJSON(catalogOrigin+catalogLessonProfiles, args), nil
	case "catalog.programInfo", "catalog.moduleInfo":
		var args struct {
			ID int `json:"id"`
		}
		if err := decodeArgs(data, &args); err != nil {
			return Request{}, err
		}
		if args.ID <= 0 {
			return Request{}, errors.New("Catalog requires a positive program or module ID")
		}
		path := "/program/info/"
		if operation == "catalog.moduleInfo" {
			path = "/course-module/info/"
		}
		return get(catalogTeachAPI + path + strconv.Itoa(args.ID)), nil
	case "catalog.registryPage", "catalog.registryScript":
		var args struct {
			Base       string `json:"base"`
			Source     string `json:"source"`
			Revalidate bool   `json:"revalidate"`
		}
		if err := decodeArgs(data, &args); err != nil {
			return Request{}, err
		}
		endpoint := catalogOrigin + "/catalog"
		if operation == "catalog.registryScript" {
			base, err := url.Parse(args.Base)
			if err != nil || !isCatalogURL(base) {
				return Request{}, errors.New("school catalog registry has an unexpected origin")
			}
			script, err := base.Parse(args.Source)
			if err != nil || !isCatalogURL(script) {
				return Request{}, errors.New("school catalog registry script has an unexpected origin")
			}
			endpoint = script.String()
		}
		req := get(endpoint)
		if args.Revalidate {
			req.Headers = map[string]string{"Cache-Control": "no-cache"}
		}
		return req, nil
	case "catalog.courseGroup":
		var args struct {
			Kind string `json:"kind"`
			ID   string `json:"id"`
		}
		if err := decodeArgs(data, &args); err != nil {
			return Request{}, err
		}
		endpoint := catalogTeachAPI + "/course/" + args.Kind
		switch args.Kind {
		case "quality":
			if args.ID == "" {
				return get(endpoint), nil
			}
		case "public", "department":
			if catalogDecimalID.MatchString(args.ID) {
				return get(endpoint + "/" + args.ID), nil
			}
		}
		return Request{}, errors.New("invalid Catalog course group")
	default:
		return Request{}, errors.New("unknown Catalog collector operation")
	}
}

func catalogDecision(operation string, data json.RawMessage) (any, error) {
	switch operation {
	case "catalog.origin":
		var args struct {
			URL string `json:"url"`
		}
		if err := decodeArgs(data, &args); err != nil {
			return nil, err
		}
		resource, err := url.Parse(args.URL)
		return err == nil && isCatalogURL(resource), nil
	case "catalog.response":
		var args struct {
			Resource string `json:"resource"`
			URL      string `json:"url"`
			Redirect string `json:"redirect"`
			Method   string `json:"method"`
			Status   int    `json:"status"`
			HasJSON  bool   `json:"hasJson"`
		}
		if err := decodeArgs(data, &args); err != nil {
			return nil, err
		}
		resource, err := url.Parse(args.Resource)
		if err != nil || !isCatalogURL(resource) {
			return nil, errors.New("Catalog requests must target the Catalog HTTPS origin")
		}
		response, _ := url.Parse(args.URL)
		redirect, _ := url.Parse(args.Redirect)
		read := args.Method == http.MethodGet || args.Method == http.MethodPost &&
			args.HasJSON && (resource.Path == catalogCourseProfiles || resource.Path == catalogLessonProfiles)
		login := isCatalogLogin(response) || isCatalogLogin(redirect) ||
			args.Status == http.StatusUnauthorized || args.Status == http.StatusForbidden
		return struct {
			FollowRedirect bool `json:"followRedirect"`
			Authenticate   bool `json:"authenticate"`
		}{isCatalogURL(redirect) && !isCatalogLogin(redirect), read && login}, nil
	case "catalog.registryModule", "catalog.registryEntries":
		var args struct {
			URL  string `json:"url"`
			Body string `json:"body"`
		}
		if err := decodeArgs(data, &args); err != nil {
			return nil, err
		}
		resource, err := url.Parse(args.URL)
		if err != nil || !isCatalogURL(resource) {
			return nil, errors.New("school catalog registry redirected outside its origin")
		}
		if operation == "catalog.registryModule" {
			return catalogRegistryModule(args.Body)
		}
		return catalogRegistryEntries(args.Body)
	default:
		return nil, errors.New("unknown Catalog collector decision")
	}
}

func isCatalogURL(resource *url.URL) bool {
	return resource != nil && resource.Scheme == "https" &&
		resource.Host == catalogHost && resource.User == nil
}

func isCatalogLogin(resource *url.URL) bool {
	if resource == nil || resource.Scheme != "https" || resource.User != nil {
		return false
	}
	path := strings.TrimRight(resource.Path, "/")
	switch resource.Host {
	case catalogHost:
		return path == "/ustc_cas_login"
	case "id.ustc.edu.cn", "passport.ustc.edu.cn":
		return path == "" || path == "/login" || path == "/cas/login"
	default:
		return false
	}
}

func catalogRegistryModule(html string) (string, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return "", err
	}
	scripts := doc.Find("script[type=module][src]")
	if scripts.Length() != 1 {
		return "", errors.New("cannot identify one module script on the school catalog page")
	}
	source, _ := scripts.Attr("src")
	return source, nil
}

type catalogRoute struct {
	Code string `json:"code"`
	Type string `json:"type"`
	ID   string `json:"id"`
	Name struct {
		CN string `json:"cn"`
		EN string `json:"en"`
	} `json:"name"`
}

type catalogRegistryEntry struct {
	RouteKey   string   `json:"route_key"`
	SourceKind string   `json:"source_kind"`
	SourceIDs  []string `json:"source_ids"`
	NameCN     string   `json:"name_cn"`
	NameEN     string   `json:"name_en"`
}

const catalogIdentifier = `[A-Za-z_$][\w$]*`
const catalogKindCase = `case\s*["'](generic|quality|school)["']\s*:\s*(` + catalogIdentifier + `)\s*=\s*["'](public|quality|department)["']\s*;\s*break\s*;?`

var (
	catalogDispatch    = regexp.MustCompile(`switch\s*\(\s*` + catalogIdentifier + `\s*\)\s*\{((?:\s*(?:` + catalogKindCase + `)){3})`)
	catalogCase        = regexp.MustCompile(catalogKindCase)
	catalogRouteLookup = regexp.MustCompile(`(` + catalogIdentifier + `)\.find\(\s*\(?\s*(` + catalogIdentifier + `)\s*\)?\s*=>\s*(` + catalogIdentifier + `)\.code\s*===\s*` + catalogIdentifier + `\s*\)\.id\.split\(["']\+["']\)`)
	catalogLiteralKey  = regexp.MustCompile(`"(?:[^"\\]|\\.)*"|(` + catalogIdentifier + `)(\s*:)`)
	catalogRouteCode   = regexp.MustCompile(`^[A-Za-z0-9]+(?:[+_-][A-Za-z0-9]+)*$`)
	catalogSourceIDs   = regexp.MustCompile(`^[0-9]+(?:\+[0-9]+)*$`)
	catalogDecimalID   = regexp.MustCompile(`^[0-9]+$`)
)

// The browser publishes the route table inside its script bundle. Only the
// static literal and its endpoint dispatch are read, without evaluating JS.
func catalogRegistryEntries(script string) ([]catalogRegistryEntry, error) {
	dispatches := catalogDispatch.FindAllStringSubmatchIndex(script, 2)
	if len(dispatches) != 1 {
		return nil, errors.New("cannot verify catalog browser endpoint dispatch")
	}
	dispatch := dispatches[0]
	sources := map[string]string{"generic": "public", "school": "department", "quality": "quality"}
	cases := catalogCase.FindAllStringSubmatch(script[dispatch[2]:dispatch[3]], -1)
	endpoint := cases[0][2]
	seenKinds := make(map[string]bool, len(sources))
	for _, match := range cases {
		kind, variable, source := match[1], match[2], match[3]
		if variable != endpoint || sources[kind] != source || seenKinds[kind] {
			return nil, errors.New("unexpected school catalog endpoint kind or duplicate case")
		}
		seenKinds[kind] = true
	}
	selection := catalogScriptWindow(script[dispatch[1]:], 2_500)
	var tables []string
	for _, match := range catalogRouteLookup.FindAllStringSubmatch(selection, -1) {
		if match[2] == match[3] {
			tables = append(tables, match[1])
		}
	}
	identifier := `/\$\{` + catalogIdentifier + `\}\x60`
	stem := `/api/teach/course/\$\{` + regexp.QuoteMeta(endpoint) + `\}`
	if len(tables) != 2 || tables[0] != tables[1] ||
		!regexp.MustCompile(stem+identifier).MatchString(selection) ||
		!strings.Contains(selection, "/api/teach/course/${"+endpoint+"}`") ||
		!regexp.MustCompile(`/api/teach/course/department`+identifier).MatchString(selection) {
		return nil, errors.New("cannot verify the school catalog browser's endpoint paths")
	}
	table := `(?:^|[^\w$])` + regexp.QuoteMeta(tables[0])
	assignment := regexp.MustCompile(table + `\s*=\s*`)
	mutation := regexp.MustCompile(table + `\s*\.\s*(?:push|pop|splice|shift|unshift|fill|reverse|sort|copyWithin)\s*\(`)
	var positions []int
	for _, match := range assignment.FindAllStringIndex(script, -1) {
		end := match[1]
		if end < len(script) && script[end] != '=' && script[end] != '>' {
			positions = append(positions, end)
		}
	}
	if len(positions) != 1 || mutation.MatchString(script) {
		return nil, errors.New("cannot identify one static school catalog route table")
	}
	routes, err := catalogLiteralRoutes(catalogScriptWindow(script[positions[0]:], 65_536))
	if err != nil {
		return nil, err
	}
	entries := make([]catalogRegistryEntry, 0, len(routes))
	seenRoutes := make(map[string]bool, len(routes))
	for _, route := range routes {
		kind := sources[route.Type]
		if kind == "" || !catalogRouteCode.MatchString(route.Code) ||
			route.Name.CN == "" || route.Name.EN == "" {
			return nil, errors.New("invalid school catalog route")
		}
		var ids []string
		switch {
		case kind == "quality" && route.Code == "quality" && route.ID == "quality":
			ids = []string{""}
		case kind != "quality" && catalogSourceIDs.MatchString(route.ID):
			ids = strings.Split(route.ID, "+")
		default:
			return nil, fmt.Errorf("invalid source IDs for school catalog route %q", route.Code)
		}
		seenIDs := make(map[string]bool, len(ids))
		for _, id := range ids {
			if seenRoutes[route.Code] || seenIDs[id] {
				return nil, fmt.Errorf("duplicate route or source ID for %q", route.Code)
			}
			seenIDs[id] = true
		}
		seenRoutes[route.Code] = true
		entries = append(entries, catalogRegistryEntry{
			RouteKey: route.Code, SourceKind: kind, SourceIDs: ids, NameCN: route.Name.CN, NameEN: route.Name.EN,
		})
	}
	return entries, nil
}

func catalogScriptWindow(source string, limit int) string {
	for index := range source {
		if limit == 0 {
			return source[:index]
		}
		limit--
	}
	return source
}

func catalogLiteralRoutes(source string) ([]catalogRoute, error) {
	// Vite may leave object keys unquoted. Preserve strings verbatim.
	var literal strings.Builder
	cursor := 0
	for _, match := range catalogLiteralKey.FindAllStringSubmatchIndex(source, -1) {
		if match[2] < 0 {
			continue
		}
		literal.WriteString(source[cursor:match[2]])
		literal.WriteByte('"')
		literal.WriteString(source[match[2]:match[3]])
		literal.WriteByte('"')
		cursor = match[3]
	}
	literal.WriteString(source[cursor:])
	quoted := literal.String()
	decoder := json.NewDecoder(strings.NewReader(quoted))
	var routes []catalogRoute
	if err := decoder.Decode(&routes); err != nil || routes == nil {
		return nil, errors.New("the school catalog route table is no longer a static literal")
	}
	tail := strings.TrimSpace(quoted[decoder.InputOffset():])
	if tail == "" || !strings.ContainsRune(",;}", rune(tail[0])) {
		return nil, errors.New("the school catalog route table is no longer a static literal")
	}
	if len(routes) == 0 {
		return nil, errors.New("the school catalog route table is empty")
	}
	return routes, nil
}
