package portal

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"

	"github.com/Life-USTC/client-core/school/collector"
)

const youngHost = "young.ustc.edu.cn"

// WithYoungToken returns a copy that uses a caller-provided Young service session.
func (c *Client) WithYoungToken(token string) *Client {
	copy := *c
	copy.youngToken = token
	return &copy
}

// YoungActivity describes a published second-classroom event, omitting
// contact, administrative, registration and attendance records.
type YoungActivity struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Module          string   `json:"module,omitempty"`
	Category        string   `json:"category,omitempty"`
	Level           string   `json:"level,omitempty"`
	Organizer       string   `json:"organizer,omitempty"`
	Sponsor         string   `json:"sponsor,omitempty"`
	Start           string   `json:"start,omitempty"`
	End             string   `json:"end,omitempty"`
	RegistrationEnd string   `json:"registrationEnd,omitempty"`
	Hours           *float64 `json:"hours,omitempty"`
}

type YoungPage struct {
	Page     int             `json:"page"`
	PageSize int             `json:"pageSize"`
	Total    int             `json:"total"`
	Items    []YoungActivity `json:"items"`
}

// YoungActive lists activities open for registration.
func (c *Client) YoungActive(ctx context.Context, page Page) (YoungPage, error) {
	return c.youngActivities(ctx, "active", page)
}

// YoungEnded lists activities whose registration window has closed.
func (c *Client) YoungEnded(ctx context.Context, page Page) (YoungPage, error) {
	return c.youngActivities(ctx, "ended", page)
}

func (c *Client) youngActivities(ctx context.Context, list string, page Page) (YoungPage, error) {
	if page.Page == 0 {
		page.Page = 1
	}
	if page.PageSize == 0 {
		page.PageSize = 10
	}
	target, err := collector.YoungEventsURL(list, page.Page, page.PageSize)
	if err != nil {
		return YoungPage{}, invalidInput("page or pageSize")
	}
	endpoint, err := url.Parse(target)
	if err != nil || endpoint.Host != youngHost || endpoint.Scheme != "https" {
		return YoungPage{}, ErrTransport
	}
	data, err := c.fetch(ctx, http.MethodGet, youngHost, endpoint.Path, endpoint.Query(), "application/json")
	if err != nil {
		return YoungPage{}, err
	}
	info, err := collector.InspectYoungEventPage(data, list)
	if err != nil {
		return YoungPage{}, ErrResponse
	}
	var response struct {
		Result struct {
			Current int `json:"current"`
			Size    int `json:"size"`
			Records []struct {
				Name            string   `json:"itemName"`
				Module          string   `json:"module"`
				Category        string   `json:"itemCategory"`
				Level           string   `json:"activityLevel"`
				Organizer       string   `json:"organizer_dictText"`
				Sponsor         string   `json:"sponsor_dictText"`
				Start           string   `json:"st"`
				End             string   `json:"et"`
				RegistrationEnd string   `json:"applyEt"`
				Hours           *float64 `json:"sumHours"`
			} `json:"records"`
		} `json:"result"`
	}
	if json.Unmarshal(data, &response) != nil || len(response.Result.Records) != len(info.IDs) {
		return YoungPage{}, ErrResponse
	}
	result := YoungPage{Page: response.Result.Current, PageSize: response.Result.Size, Total: info.Total, Items: make([]YoungActivity, 0, len(info.IDs))}
	for i, row := range response.Result.Records {
		if row.Name == "" {
			return YoungPage{}, ErrResponse
		}
		result.Items = append(result.Items, YoungActivity{
			ID: info.IDs[i], Name: plainText(row.Name), Module: row.Module, Category: row.Category,
			Level: row.Level, Organizer: plainText(row.Organizer), Sponsor: plainText(row.Sponsor),
			Start: row.Start, End: row.End, RegistrationEnd: row.RegistrationEnd, Hours: row.Hours,
		})
	}
	return result, nil
}

func youngOperations() []Operation {
	return []Operation{
		operation("young.active", "第二课堂报名中的活动", (*Client).YoungActive),
		operation("young.ended", "第二课堂已结束报名的活动", (*Client).YoungEnded),
	}
}
