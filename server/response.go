package server

import (
	"encoding/json"
	"fmt"
	"io"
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
