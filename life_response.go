package life

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/Life-USTC/client-core/server"
)

// ErrInvalidResponse identifies a successful HTTP response with unusable data.
var ErrInvalidResponse = errors.New("invalid Life@USTC response")

// ResponseError reports a non-2xx API status. It omits the URL and response
// body, which can contain account or session information.
type ResponseError struct{ StatusCode int }

func (e *ResponseError) Error() string {
	return fmt.Sprintf("Life@USTC returned HTTP %d %s", e.StatusCode, http.StatusText(e.StatusCode))
}

func readModel[T any](resp *http.Response, err error) (*T, error) {
	if e, ok := errors.AsType[*url.Error](err); ok {
		// net/http adds the full request URL, including filters and record IDs.
		err = e.Err
	}
	if err != nil {
		return nil, err
	}
	if resp == nil || resp.Body == nil {
		return nil, ErrInvalidResponse
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		// Drain a small response so the transport can reuse its connection.
		_, _ = io.CopyN(io.Discard, resp.Body, 4<<10)
		_ = resp.Body.Close()
		return nil, &ResponseError{StatusCode: resp.StatusCode}
	}
	model, err := server.ReadJSONResponse[T](resp, nil)
	switch {
	case errors.Is(err, context.Canceled):
		return nil, context.Canceled
	case errors.Is(err, context.DeadlineExceeded):
		return nil, context.DeadlineExceeded
	case err != nil:
		return nil, ErrInvalidResponse
	default:
		return model, nil
	}
}
