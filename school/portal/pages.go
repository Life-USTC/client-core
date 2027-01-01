package portal

import (
	"context"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

const (
	calendarPagePath = "/ustcqy2/web/public-info/infor"
	meetingsPagePath = "/ustcqy2/web/hy"
	gaoxinPagePath   = "/ustcqy2/web/busTimetable/xyy"
	taihuPagePath    = "/ustcqy2/web/busTimetable/thl"
	financeBusPath   = "/ustcqy2/web/busTimetable/gjySchedule"
)

// PublishedTable preserves the order and spanning cells of a service table.
type PublishedTable struct {
	Caption string                 `json:"caption,omitempty"`
	Rows    [][]PublishedTableCell `json:"rows"`
}

// PublishedTableCell contains the displayed text and the original cell span.
// RowSpan 0 means the cell extends to the end of its row group.
type PublishedTableCell struct {
	Text    string `json:"text"`
	Header  bool   `json:"header,omitempty"`
	ColSpan int    `json:"colSpan"`
	RowSpan int    `json:"rowSpan"`
}

// AcademicCalendar contains the term calendar, period table and calendar notes.
type AcademicCalendar struct {
	Title    string         `json:"title"`
	Calendar PublishedTable `json:"calendar"`
	Periods  PublishedTable `json:"periods"`
	Notes    []string       `json:"notes"`
}

// AcademicCalendar reads the published teaching calendar.
func (c *Client) AcademicCalendar(ctx context.Context, _ Empty) (AcademicCalendar, error) {
	doc, err := c.document(ctx, busScheduleHost, calendarPagePath)
	if err != nil {
		return AcademicCalendar{}, err
	}
	result := AcademicCalendar{
		Title:    publishedText(doc.Find("div.calendar-table-title").First()),
		Calendar: publishedTable(doc.Find("table#calendar_table").First()),
		Periods:  publishedTable(doc.Find("table#time_table").First()),
		Notes:    make([]string, 0),
	}
	if result.Title == "" || len(result.Calendar.Rows) == 0 || len(result.Periods.Rows) == 0 {
		return AcademicCalendar{}, ErrResponse
	}
	doc.Find("li").Each(func(_ int, item *goquery.Selection) {
		if item.Closest("nav, header, footer, table").Length() != 0 {
			return
		}
		if note := publishedText(item); note != "" {
			result.Notes = append(result.Notes, note)
		}
	})
	return result, nil
}

// WeeklyMeetings contains the published meeting tables.
type WeeklyMeetings struct {
	Tables []PublishedTable `json:"tables"`
}

// WeeklyMeetings reads the current meeting information page.
func (c *Client) WeeklyMeetings(ctx context.Context, _ Empty) (WeeklyMeetings, error) {
	doc, err := c.document(ctx, busScheduleHost, meetingsPagePath)
	if err != nil {
		return WeeklyMeetings{}, err
	}
	tables := doc.Find(".hy-meeting .v_news_content table")
	if tables.Length() == 0 {
		tables = doc.Find(".v_news_content table")
	}
	result := WeeklyMeetings{Tables: make([]PublishedTable, 0, tables.Length())}
	tables.Each(func(_ int, selection *goquery.Selection) {
		if table := publishedTable(selection); len(table.Rows) > 0 {
			result.Tables = append(result.Tables, table)
		}
	})
	if len(result.Tables) == 0 {
		return WeeklyMeetings{}, ErrResponse
	}
	return result, nil
}

func publishedTable(table *goquery.Selection) PublishedTable {
	result := PublishedTable{
		Caption: publishedText(table.ChildrenFiltered("caption").First()),
		Rows:    make([][]PublishedTableCell, 0),
	}
	table.Find("tr").Each(func(_ int, row *goquery.Selection) {
		if row.Closest("table").Get(0) != table.Get(0) {
			return
		}
		cells := row.ChildrenFiltered("th, td")
		if cells.Length() == 0 {
			return
		}
		content := make([]PublishedTableCell, 0, cells.Length())
		cells.Each(func(_ int, cell *goquery.Selection) {
			content = append(content, PublishedTableCell{
				Text:    publishedText(cell),
				Header:  cell.Is("th") || row.HasClass("firstRow"),
				ColSpan: publishedSpan(cell, "colspan"),
				RowSpan: publishedSpan(cell, "rowspan"),
			})
		})
		result.Rows = append(result.Rows, content)
	})
	return result
}

func publishedSpan(cell *goquery.Selection, attr string) int {
	raw, ok := cell.Attr(attr)
	if !ok {
		return 1
	}
	span, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || span < 0 || (span == 0 && attr == "colspan") {
		return 1
	}
	return span
}

func publishedText(selection *goquery.Selection) string {
	text := selection.Clone()
	text.Find("script, style, table, template").Remove()
	text.Find("br").ReplaceWithHtml(" ")
	return strings.Join(strings.Fields(text.Text()), " ")
}

// ShuttleTimetable groups routes by the published day types.
type ShuttleTimetable struct {
	Periods []ShuttlePeriod `json:"periods"`
}

// ShuttlePeriod is a day type and its available routes.
type ShuttlePeriod struct {
	DayType string         `json:"dayType"`
	Routes  []ShuttleRoute `json:"routes"`
}

// ShuttleRoute contains the displayed route and timetable rows.
type ShuttleRoute struct {
	Direction string           `json:"direction"`
	Title     string           `json:"title"`
	Stops     []ShuttleStop    `json:"stops,omitempty"`
	Trips     []ShuttleTripRow `json:"trips"`
}

// ShuttleStop identifies a stop or a waypoint on the route.
type ShuttleStop struct {
	Name    string `json:"name"`
	PassVia bool   `json:"passVia,omitempty"`
}

// ShuttleTripRow retains the columns and remarks in one published timetable row.
type ShuttleTripRow struct {
	Columns []ShuttleTime `json:"columns"`
	Remarks string        `json:"remarks,omitempty"`
}

// ShuttleTime contains a published time cell, column label and star marker.
type ShuttleTime struct {
	Label   string `json:"label,omitempty"`
	Time    string `json:"time"`
	Starred bool   `json:"starred,omitempty"`
}

type shuttlePageLayout struct {
	periodSelector string
	routeSelector  string
	starSelector   string
	hasRouteStops  bool
}

// GaoxinBusSchedule reads the high-tech campus shuttle page.
func (c *Client) GaoxinBusSchedule(ctx context.Context, _ Empty) (ShuttleTimetable, error) {
	return c.shuttlePage(ctx, gaoxinPagePath, shuttlePageLayout{
		periodSelector: "div.yjy-period-panel",
		routeSelector:  "article.bus-tt-card.yjy-route-card",
		starSelector:   "i.yjy-star",
		hasRouteStops:  true,
	})
}

// TaihuBusSchedule reads the Taihu Road campus shuttle page.
func (c *Client) TaihuBusSchedule(ctx context.Context, _ Empty) (ShuttleTimetable, error) {
	return c.shuttlePage(ctx, taihuPagePath, shuttlePageLayout{
		periodSelector: "div.thl-period-panel",
		routeSelector:  "article.bus-tt-card.thl-route-card",
		starSelector:   "i.thl-star",
	})
}

func (c *Client) shuttlePage(ctx context.Context, path string, layout shuttlePageLayout) (ShuttleTimetable, error) {
	doc, err := c.document(ctx, busScheduleHost, path)
	if err != nil {
		return ShuttleTimetable{}, err
	}
	var timetable ShuttleTimetable
	for _, panel := range doc.Find(layout.periodSelector).EachIter() {
		dayType := panel.AttrOr("data-period", "")
		if dayType == "" {
			return ShuttleTimetable{}, ErrResponse
		}
		period := ShuttlePeriod{DayType: dayType}
		for _, card := range panel.Find(layout.routeSelector).EachIter() {
			route, err := shuttleRoute(card, layout)
			if err != nil {
				return ShuttleTimetable{}, err
			}
			period.Routes = append(period.Routes, route)
		}
		if len(period.Routes) == 0 {
			return ShuttleTimetable{}, ErrResponse
		}
		timetable.Periods = append(timetable.Periods, period)
	}
	if len(timetable.Periods) == 0 {
		return ShuttleTimetable{}, ErrResponse
	}
	return timetable, nil
}

func shuttleRoute(card *goquery.Selection, layout shuttlePageLayout) (ShuttleRoute, error) {
	title := card.Find("h3").First()
	route := ShuttleRoute{
		Direction: card.AttrOr("data-route", ""),
		Title:     publishedText(title),
	}
	if route.Direction == "" || route.Title == "" {
		return ShuttleRoute{}, ErrResponse
	}
	if layout.hasRouteStops {
		for _, stop := range title.Find("span").EachIter() {
			name := publishedText(stop)
			if name == "" {
				return ShuttleRoute{}, ErrResponse
			}
			route.Stops = append(route.Stops, ShuttleStop{Name: name, PassVia: stop.HasClass("is-pass")})
		}
		if len(route.Stops) == 0 {
			return ShuttleRoute{}, ErrResponse
		}
	}
	for _, row := range card.Find("div.bus-tt-row").EachIter() {
		trip := ShuttleTripRow{Remarks: publishedText(row.Find("em").First())}
		for _, pair := range row.Find("div.bus-tt-pair").EachIter() {
			timeCell := pair.Find("b")
			if timeCell.Length() != 1 {
				return ShuttleRoute{}, ErrResponse
			}
			starred := publishedText(timeCell.Find(layout.starSelector)) != ""
			timeText := timeCell.Clone()
			timeText.Find(layout.starSelector).Remove()
			trip.Columns = append(trip.Columns, ShuttleTime{
				Label:   publishedText(pair.ChildrenFiltered("span").First()),
				Time:    publishedText(timeText),
				Starred: starred,
			})
		}
		if len(trip.Columns) == 0 {
			return ShuttleRoute{}, ErrResponse
		}
		route.Trips = append(route.Trips, trip)
	}
	if len(route.Trips) == 0 {
		return ShuttleRoute{}, ErrResponse
	}
	return route, nil
}

// FinanceShuttleSchedule contains the International Institute of Finance routes.
type FinanceShuttleSchedule struct {
	Group        FinanceShuttleGroup   `json:"group"`
	Remarks      string                `json:"remarks"`
	Routes       []FinanceShuttleRoute `json:"routes"`
	DefaultRoute string                `json:"defaultRoute"`
}

// FinanceShuttleGroup describes the active timetable.
type FinanceShuttleGroup struct {
	BusScheduleCategory
	Subtitle string `json:"subtitle"`
}

// FinanceShuttleRoute retains the published stop and timetable columns.
type FinanceShuttleRoute struct {
	Key   string     `json:"key"`
	From  string     `json:"from"`
	To    string     `json:"to"`
	Via   string     `json:"via"`
	Trips [][]string `json:"trips"`
}

// FinanceBusSchedule reads the International Institute of Finance timetable.
func (c *Client) FinanceBusSchedule(ctx context.Context, _ Empty) (FinanceShuttleSchedule, error) {
	var response struct {
		Code *int                    `json:"code"`
		Data *FinanceShuttleSchedule `json:"data"`
	}
	if err := c.get(ctx, busScheduleHost, financeBusPath, nil, &response); err != nil {
		return FinanceShuttleSchedule{}, err
	}
	if response.Code == nil || *response.Code != 0 || response.Data == nil {
		return FinanceShuttleSchedule{}, ErrResponse
	}
	schedule := *response.Data
	if schedule.Group.Title == "" || schedule.Routes == nil {
		return FinanceShuttleSchedule{}, ErrResponse
	}
	schedule.Remarks = plainText(schedule.Remarks)
	schedule.Group.Remarks = plainText(schedule.Group.Remarks)
	for _, route := range schedule.Routes {
		if route.Key == "" || route.From == "" || route.To == "" || route.Trips == nil {
			return FinanceShuttleSchedule{}, ErrResponse
		}
	}
	return schedule, nil
}

func pageOperations() []Operation {
	return []Operation{
		operation("teaching.calendar", "查看学校教学日历及上课时间表", (*Client).AcademicCalendar),
		operation("office.meetings", "查看学校一周会议安排", (*Client).WeeklyMeetings),
		operation("bus.gaoxin", "查看高新园区班车发车时刻", (*Client).GaoxinBusSchedule),
		operation("bus.taihu", "查看太湖路园区班车发车时刻", (*Client).TaihuBusSchedule),
		operation("bus.gjy", "查看国金院班车发车时刻", (*Client).FinanceBusSchedule),
	}
}
