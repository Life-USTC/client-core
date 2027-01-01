package portal

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// PersonalMessage is the display text and read state of a portal notification.
type PersonalMessage struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	Summary     string `json:"summary,omitempty"`
	PublishedAt string `json:"publishedAt"`
	Category    string `json:"category,omitempty"`
	Read        bool   `json:"read"`
}

// PersonalMessages is the portal's home notification page for the current session.
type PersonalMessages struct {
	Page     int               `json:"page"`
	PageSize int               `json:"pageSize"`
	Total    int               `json:"total"`
	Unread   int               `json:"unread"`
	Items    []PersonalMessage `json:"items"`
}

// Messages reads the notification page displayed on the portal home screen.
func (c *Client) Messages(ctx context.Context, _ Empty) (PersonalMessages, error) {
	data, err := getData[struct {
		Page     *int `json:"page"`
		PageSize *int `json:"pagesize"`
		Count    *int `json:"count"`
		Unread   *int `json:"noReadCount"`
		Rows     []struct {
			ID      int64  `json:"log_id"`
			Title   string `json:"title"`
			Content string `json:"content"`
			Time    string `json:"time"`
			Type    string `json:"ucs_type_name"`
			Read    *bool  `json:"has_read"`
		} `json:"data"`
	}](ctx, c, homeHost, "/site/get_msg_list", url.Values{
		"position": {"appindex"}, "status": {"2"}, "clenttype": {"android"},
	})
	if err != nil {
		return PersonalMessages{}, err
	}
	if data.Page == nil || *data.Page < 0 ||
		data.PageSize == nil || *data.PageSize < 0 ||
		data.Count == nil || *data.Count < 0 ||
		data.Unread == nil || *data.Unread < 0 || data.Rows == nil {
		return PersonalMessages{}, ErrResponse
	}
	result := PersonalMessages{
		Page: *data.Page, PageSize: *data.PageSize, Total: *data.Count, Unread: *data.Unread,
		Items: make([]PersonalMessage, 0, len(data.Rows)),
	}
	for _, row := range data.Rows {
		if row.ID <= 0 || row.Read == nil {
			return PersonalMessages{}, ErrResponse
		}
		result.Items = append(result.Items, PersonalMessage{
			ID: row.ID, Title: notificationText(row.Title), Summary: notificationText(row.Content),
			PublishedAt: notificationText(row.Time), Category: notificationText(row.Type), Read: *row.Read,
		})
	}
	return result, nil
}

// Omit link and credential-like strings printed directly in notification text.
// plainText already strips HTML attributes, including link destinations.
var notificationPrivateText = regexp.MustCompile(
	`(?i)(?:[a-z][a-z0-9+.-]*://|www\.|[^\s@]+@[^\s@]+\.|\b(?:bearer\s+|(?:access[_-]?token|refresh[_-]?token|token|ticket|signature|password|authorization|cookie)\s*[=:]\s*))[^\s<>()"']+`,
)

var notificationCodeText = regexp.MustCompile(`(?i)(?:验证码|校验码|动态口令|一次性密码|verification code|one.time password|\bOTP\b)`)

func notificationText(raw string) string {
	text := plainText(raw)
	if notificationCodeText.MatchString(text) {
		return ""
	}
	return strings.TrimSpace(notificationPrivateText.ReplaceAllString(text, ""))
}

// PersonalCalendarQuery selects a local calendar date in YYYY-MM-DD format.
type PersonalCalendarQuery struct {
	Date string `json:"date"`
}

// PersonalCalendarDay contains the current account's event count for a date.
type PersonalCalendarDay struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
}

// Calendar reads the current account's calendar count for the selected date.
func (c *Client) Calendar(ctx context.Context, in PersonalCalendarQuery) (PersonalCalendarDay, error) {
	date, err := time.Parse(time.DateOnly, in.Date)
	if err != nil || date.Year() < 1 || date.Format(time.DateOnly) != in.Date {
		return PersonalCalendarDay{}, invalidInput("date")
	}
	rows, err := postData[[]json.RawMessage](ctx, c, homeHost, "/site/sel_schedule", url.Values{
		"date": {in.Date}, "clenttype": {"android"},
	})
	if err != nil {
		return PersonalCalendarDay{}, err
	}
	if rows == nil {
		return PersonalCalendarDay{}, ErrResponse
	}
	return PersonalCalendarDay{Date: in.Date, Count: len(rows)}, nil
}

// PersonalCount is the number of records for the current session.
type PersonalCount struct {
	Count int `json:"count"`
}

// Applications returns the full count, including records beyond the first page.
func (c *Client) Applications(ctx context.Context, _ Empty) (PersonalCount, error) {
	raw, err := getData[json.RawMessage](ctx, c, homeHost, "/site/get_officeflow_inst", url.Values{
		"status": {"0"}, "clenttype": {"android"},
	})
	if err != nil {
		return PersonalCount{}, err
	}
	// Mobile sessions return a list. Web CAS sessions return a paginated object.
	if len(raw) > 0 && raw[0] == '[' {
		var rows []json.RawMessage
		if json.Unmarshal(raw, &rows) != nil {
			return PersonalCount{}, ErrResponse
		}
		return PersonalCount{Count: len(rows)}, nil
	}
	var page struct {
		Total *int              `json:"total"`
		Rows  []json.RawMessage `json:"data"`
	}
	if json.Unmarshal(raw, &page) != nil || page.Total == nil || page.Rows == nil || *page.Total < len(page.Rows) {
		return PersonalCount{}, ErrResponse
	}
	return PersonalCount{Count: *page.Total}, nil
}

// Todos reads the upstream total for the current account's pending task list.
func (c *Client) Todos(ctx context.Context, _ Empty) (PersonalCount, error) {
	data, err := getData[struct {
		Total *int `json:"total"`
	}](ctx, c, homeHost, "/site/get_my_daiban_list", url.Values{
		"status": {"0"}, "clenttype": {"android"},
	})
	if err != nil {
		return PersonalCount{}, err
	}
	if data.Total == nil || *data.Total < 0 {
		return PersonalCount{}, ErrResponse
	}
	return PersonalCount{Count: *data.Total}, nil
}

// CampusCardSummary contains the amounts shown in the campus card section.
// Amounts retain the upstream string format.
type CampusCardSummary struct {
	Balance               string `json:"balance"`
	PreviousMonthExpenses string `json:"previousMonthExpenses"`
	PendingTopUps         string `json:"pendingTopUps"`
}

// CardSummary reads the current account's campus card amounts.
func (c *Client) CardSummary(ctx context.Context, _ Empty) (CampusCardSummary, error) {
	data, err := getData[struct {
		Balance  *string `json:"card_balance"`
		Expenses *string `json:"prev_month_expenses"`
		Pending  *string `json:"pending_encircle_total"`
	}](ctx, c, homeHost, "/site/getUstcYkt", url.Values{"clenttype": {"android"}})
	if err != nil {
		return CampusCardSummary{}, err
	}
	if data.Balance == nil || data.Expenses == nil || data.Pending == nil {
		return CampusCardSummary{}, ErrResponse
	}
	return CampusCardSummary{
		Balance: *data.Balance, PreviousMonthExpenses: *data.Expenses, PendingTopUps: *data.Pending,
	}, nil
}

// LibraryLoansSummary contains the current loan and return reminder counts.
type LibraryLoansSummary struct {
	Loans     int `json:"loans"`
	Reminders int `json:"reminders"`
}

// LibrarySummary reads the current account's library summary.
func (c *Client) LibrarySummary(ctx context.Context, _ Empty) (LibraryLoansSummary, error) {
	data, err := getData[struct {
		Count     *int `json:"count"`
		Reminders *int `json:"tixing_count"`
	}](ctx, c, homeHost, "/site/getUstcTushuJy", url.Values{"clenttype": {"android"}})
	if err != nil {
		return LibraryLoansSummary{}, err
	}
	if data.Count == nil || *data.Count < 0 || data.Reminders == nil || *data.Reminders < 0 {
		return LibraryLoansSummary{}, ErrResponse
	}
	return LibraryLoansSummary{Loans: *data.Count, Reminders: *data.Reminders}, nil
}

// CampusReservationSummary contains the previous month's reservation count
// and the number of currently pending reservations.
type CampusReservationSummary struct {
	PreviousMonth int `json:"previousMonth"`
	Pending       int `json:"pending"`
}

// ReservationSummary reads the current account's reservation summary.
func (c *Client) ReservationSummary(ctx context.Context, _ Empty) (CampusReservationSummary, error) {
	data, err := getData[struct {
		PreviousMonth *int `json:"prev_month_reservation_count"`
		Pending       *int `json:"pending_reservation_count"`
	}](ctx, c, homeHost, "/site/getYuYueZt", url.Values{"clenttype": {"android"}})
	if err != nil {
		return CampusReservationSummary{}, err
	}
	if data.PreviousMonth == nil || *data.PreviousMonth < 0 || data.Pending == nil || *data.Pending < 0 {
		return CampusReservationSummary{}, ErrResponse
	}
	return CampusReservationSummary{PreviousMonth: *data.PreviousMonth, Pending: *data.Pending}, nil
}

func summaryOperations() []Operation {
	return []Operation{
		operation("my.messages", "查看当前身份的门户首页通知", (*Client).Messages),
		operation("my.calendar", "按日期查询当前身份的日程数量", (*Client).Calendar),
		operation("my.applications", "查看当前身份的首页申请数量", (*Client).Applications),
		operation("my.todos", "查看当前身份的待办数量", (*Client).Todos),
		operation("my.card", "查看当前身份的校园卡金额摘要", (*Client).CardSummary),
		operation("my.library", "查看当前身份的图书借阅与归还提醒数量", (*Client).LibrarySummary),
		operation("my.reservations", "查看当前身份的预约数量摘要", (*Client).ReservationSummary),
	}
}
