package openapi

import (
	"context"
	"net/http"

	"github.com/Life-USTC/client-core/calendar"
	"github.com/oapi-codegen/runtime/types"
)

// AsiaShanghai retains the existing name now that two operations share this timezone.
const AsiaShanghai = BusNextDeparturesResponseSchemaTimeZoneAsiaShanghai

// BusServiceDate builds the optional date used by timetable and route
// requests. An empty date asks the server for recurring patterns.
func BusServiceDate(value string) (*types.Date, error) {
	if value == "" {
		return nil, nil
	}
	day, err := calendar.ParseDate(value)
	if err != nil {
		return nil, err
	}
	return &types.Date{Time: day}, nil
}

// ShuttleTimetable reads annotated service on a Shanghai date, or all recurring
// patterns when the date is empty. Older servers have no calendar endpoint.
// Their unannotated response decodes into BusCalendarResponseSchema with nil
// Service, so callers can identify a recurring preview.
func (c *Client) ShuttleTimetable(ctx context.Context, serviceDate string) (*http.Response, error) {
	date, err := BusServiceDate(serviceDate)
	if err != nil {
		return nil, err
	}
	response, err := c.CatalogBusCalendarGet(ctx, &CatalogBusCalendarGetParams{ServiceDate: date})
	if err != nil || response.StatusCode != http.StatusNotFound {
		return response, err
	}
	_ = response.Body.Close()
	return c.CatalogBusTimetableGet(ctx, &CatalogBusTimetableGetParams{})
}

// NextShuttle uses the same reference instant and stops on either server
// generation. A missing annotated endpoint is the only reason to retry.
func (c *Client) NextShuttle(ctx context.Context, origin, destination int64, at *string) (*http.Response, error) {
	limit := int64(1)
	response, err := c.CatalogBusCalendarNext(ctx, &CatalogBusCalendarNextParams{OriginCampusId: origin, DestinationCampusId: destination, AtTime: at, Limit: &limit})
	if err != nil || response.StatusCode != http.StatusNotFound {
		return response, err
	}
	_ = response.Body.Close()
	return c.CatalogBusDepartureNext(ctx, &CatalogBusDepartureNextParams{OriginCampusId: origin, DestinationCampusId: destination, AtTime: at, Limit: &limit})
}
