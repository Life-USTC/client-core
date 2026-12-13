package server

import (
	"testing"

	"github.com/Life-USTC/client-core/server/openapi"
)

func TestRequireBusPreferenceFields(t *testing.T) {
	for _, body := range []string{
		`{"preference":{"preferredOriginCampusId":null,"preferredDestinationCampusId":null,"showDepartedTrips":false}}`,
		`{"preference":{"preferredOriginCampusId":null,"preferredDestinationCampusId":2,"showDepartedTrips":true}}`,
		`{"preference":{"preferredOriginCampusId":1,"preferredDestinationCampusId":null,"showDepartedTrips":false}}`,
		`{"preference":{"preferredOriginCampusId":1,"preferredDestinationCampusId":2,"showDepartedTrips":true,"extra":true}}`,
	} {
		if err := RequireBusPreferenceFields([]byte(body)); err != nil {
			t.Errorf("complete preferences %s: %v", body, err)
		}
	}

	for _, body := range []string{
		`{}`,
		`{"preference":null}`,
		`{"preference":{}}`,
		`{"preference":{"preferredDestinationCampusId":2,"showDepartedTrips":false}}`,
		`{"preference":{"preferredOriginCampusId":1,"showDepartedTrips":true}}`,
		`{"preference":{"preferredOriginCampusId":1,"preferredDestinationCampusId":2}}`,
		`{"preference":{"preferredOriginCampusId":null,"preferredDestinationCampusId":null,"showDepartedTrips":null}}`,
	} {
		// Existing consumers can still decode these responses. Only clients
		// requesting complete preferences reject them.
		if _, err := DecodeModel[openapi.BusPreferenceResponseSchema]([]byte(body)); err != nil {
			t.Errorf("unexpected decoder change for %s: %v", body, err)
		}
		if err := RequireBusPreferenceFields([]byte(body)); err == nil || err.Error() != "incomplete bus preference response" {
			t.Errorf("incomplete preferences %s: %v", body, err)
		}
	}

	for _, body := range []string{
		`{"preference":`,
		`{"preference":{"preferredOriginCampusId":1,"preferredDestinationCampusId":2,"showDepartedTrips":"false"}}`,
	} {
		if err := RequireBusPreferenceFields([]byte(body)); err == nil {
			t.Errorf("accepted malformed preferences %s", body)
		}
	}
}
