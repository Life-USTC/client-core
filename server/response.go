package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
)

// HTTPError describes a rejected Server request without including its query.
type HTTPError struct {
	Method     string
	Path       string
	StatusCode int
	Body       string
}

func (e HTTPError) Error() string {
	if e.Body == "" {
		return fmt.Sprintf("%s %s returned %d", e.Method, e.Path, e.StatusCode)
	}
	return fmt.Sprintf("%s %s returned %d: %s", e.Method, e.Path, e.StatusCode, e.Body)
}

// ResponseExcerpt bounds the amount of an error response retained for clients.
func ResponseExcerpt(body []byte) string {
	text := strings.TrimSpace(string(body))
	runes := []rune(text)
	if len(runes) > 200 {
		return string(runes[:200])
	}
	return text
}

// ReadResponseExcerpt returns an error response's text or its body read error.
// The caller owns closing the response body.
func ReadResponseExcerpt(resp *http.Response) string {
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "read response body: " + err.Error()
	}
	return ResponseExcerpt(body)
}

// ReadResponseBody reads and closes a base Server REST response.
func ReadResponseBody(resp *http.Response, err error) ([]byte, error) {
	if err != nil {
		return nil, err
	}
	if resp == nil || resp.Body == nil {
		return nil, nil
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if resp.StatusCode < http.StatusBadRequest {
		return body, err
	}
	responseError := HTTPError{StatusCode: resp.StatusCode, Body: ResponseExcerpt(body)}
	if request := resp.Request; request != nil {
		responseError.Method = request.Method
		if request.URL != nil {
			responseError.Path = request.URL.Path
		}
	}
	if err != nil {
		responseError.Body = "read response body: " + err.Error()
	}
	return nil, responseError
}

// DecodeModel decodes one JSON value using the generated Server model.
func DecodeModel[T any](data []byte) (*T, error) {
	var model *T
	if err := json.Unmarshal(data, &model); err != nil {
		return nil, err
	}
	if model == nil {
		return nil, fmt.Errorf("expected a JSON value")
	}
	return model, nil
}

// RequireBusPreferenceFields checks the wire values that the generated model
// would otherwise default to nil or false. Both campuses may explicitly be
// null. Use it alongside the generated decoder before applying partial edits.
func RequireBusPreferenceFields(data []byte) error {
	var fields struct {
		Preference struct {
			Origin       json.RawMessage `json:"preferredOriginCampusId"`
			Destination  json.RawMessage `json:"preferredDestinationCampusId"`
			ShowDeparted *bool           `json:"showDepartedTrips"`
		} `json:"preference"`
	}
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	p := fields.Preference
	if p.Origin == nil || p.Destination == nil || p.ShowDeparted == nil {
		return errors.New("incomplete bus preference response")
	}
	return nil
}

// ReadAPIResponse reads and closes a REST response, preserving the media type
// and the API's message or error field for callers that display a failure.
func ReadAPIResponse(resp *http.Response, err error) ([]byte, string, error) {
	if err != nil {
		return nil, "", err
	}
	if resp == nil || resp.Body == nil {
		return nil, "", errors.New("Server returned no response body")
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", err
	}
	if resp.StatusCode < http.StatusBadRequest {
		return body, resp.Header.Get("Content-Type"), nil
	}
	method, path := "", ""
	if req := resp.Request; req != nil {
		method = req.Method
		if req.URL != nil {
			path = req.URL.Path
		}
	}
	var fields map[string]any
	var message string
	if json.Unmarshal(body, &fields) == nil {
		var ok bool
		if message, ok = fields["message"].(string); !ok {
			message, _ = fields["error"].(string)
		}
	}
	if message == "" && len(body) > 0 {
		message = string(body[:min(200, len(body))])
	}
	op := strings.TrimSpace(method + " " + path)
	if message == "" {
		return nil, "", fmt.Errorf("%s → %d", op, resp.StatusCode)
	}
	return nil, "", fmt.Errorf("%s → %d: %s", op, resp.StatusCode, message)
}

// IsJSONContentType also accepts structured JSON media types such as
// application/problem+json.
func IsJSONContentType(contentType string) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		mediaType, _, _ = strings.Cut(contentType, ";")
		mediaType = strings.TrimSpace(mediaType)
	}
	mediaType = strings.ToLower(mediaType)
	return mediaType == "application/json" || strings.HasSuffix(mediaType, "+json")
}

// ReadJSONResponse decodes a non-null REST response with a JSON media type.
func ReadJSONResponse[T any](resp *http.Response, err error) (*T, error) {
	body, contentType, err := ReadAPIResponse(resp, err)
	if err != nil {
		return nil, err
	}
	if !IsJSONContentType(contentType) {
		return nil, fmt.Errorf("expected a JSON API response, got %q", contentType)
	}
	var model *T
	if err := json.Unmarshal(body, &model); err != nil {
		return nil, err
	}
	if model == nil {
		return nil, fmt.Errorf("expected a JSON API value")
	}
	return model, nil
}
