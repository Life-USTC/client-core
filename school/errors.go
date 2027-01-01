package school

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
)

var (
	ErrSessionExpired      = errors.New("school service session is required or expired")
	ErrPermissionDenied    = errors.New("school service rejected access")
	ErrAccountDisabled     = errors.New("school service reports that the account is disabled")
	ErrIdentityRequired    = errors.New("school service requires a selected teaching identity")
	ErrNoLessonData        = errors.New("jw returned no lesson ids")
	ErrSchemaChanged       = errors.New("unexpected school service response")
	ErrRateLimited         = errors.New("school service rate limited the request")
	ErrUpstreamUnavailable = errors.New("school service is unavailable")
	ErrTransport           = errors.New("school service request failed")
)

const (
	serviceSchool     = "USTC"
	serviceJW         = "JW"
	serviceCatalog    = "Catalog"
	serviceBlackboard = "Blackboard"
	serviceYJS1       = "YJS1"
	serviceCAS        = "CAS"
)

// Failure reports a school service, an operation and an optional HTTP status.
// Inspect the category with errors.Is. Provider responses and request URLs
// are excluded from the error text and unwrap chain.
type Failure struct {
	Service    string
	Operation  string
	StatusCode int
	Kind       error
	matchCause func(error) bool
}

func (f *Failure) Error() string {
	prefix := f.Service
	if f.Operation != "" {
		prefix += " " + f.Operation
	}
	message := fmt.Sprintf("%s: %v", prefix, f.Kind)
	if f.StatusCode != 0 {
		message += fmt.Sprintf(" (HTTP %d)", f.StatusCode)
	}
	return message
}

func (f *Failure) Unwrap() error { return f.Kind }

// Is retains errors.Is compatibility for callers supplying their own
// transports without exposing a URL error or its provider-supplied cause.
func (f *Failure) Is(target error) bool {
	return f.matchCause != nil && f.matchCause(target)
}

func failureWithCause(service, operation string, kind, cause error) *Failure {
	f := &Failure{Service: service, Operation: operation, Kind: kind}
	if cause != nil {
		f.matchCause = func(target error) bool { return errors.Is(cause, target) }
	}
	return f
}

func requestFailure(ctx context.Context, service, operation string, cause error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if errors.Is(cause, context.Canceled) {
		return context.Canceled
	}
	if isTimeout(cause) {
		return failureWithCause(service, operation, context.DeadlineExceeded, cause)
	}
	return failureWithCause(service, operation, ErrTransport, cause)
}

func isTimeout(err error) bool {
	var timeout net.Error
	return errors.Is(err, context.DeadlineExceeded) || errors.As(err, &timeout) && timeout.Timeout()
}

func schemaFailure(service, operation string, cause error) error {
	if errors.Is(cause, context.Canceled) {
		return context.Canceled
	}
	if isTimeout(cause) {
		return failureWithCause(service, operation, context.DeadlineExceeded, cause)
	}
	return failureWithCause(service, operation, ErrSchemaChanged, cause)
}

func serviceName(u *url.URL) string {
	if u == nil {
		return serviceSchool
	}
	return serviceForHost(u.Hostname())
}

func serviceForHost(host string) string {
	switch strings.ToLower(host) {
	case "jw.ustc.edu.cn":
		return serviceJW
	case "catalog.ustc.edu.cn":
		return serviceCatalog
	case "bb.ustc.edu.cn", "www.bb.ustc.edu.cn":
		return serviceBlackboard
	case "yjs1.ustc.edu.cn":
		return serviceYJS1
	case "id.ustc.edu.cn", "passport.ustc.edu.cn":
		return serviceCAS
	default:
		return serviceSchool
	}
}

func responseURL(res *http.Response) *url.URL {
	if res != nil && res.Request != nil {
		return res.Request.URL
	}
	return nil
}

func statusFailure(service, operation string, status int) *Failure {
	kind := ErrSchemaChanged
	switch {
	case status == http.StatusUnauthorized:
		kind = ErrSessionExpired
	case status == http.StatusForbidden:
		kind = ErrPermissionDenied
	case status == http.StatusTooManyRequests:
		kind = ErrRateLimited
	case status == http.StatusRequestTimeout || status == http.StatusGatewayTimeout:
		kind = context.DeadlineExceeded
	case status >= http.StatusInternalServerError:
		kind = ErrUpstreamUnavailable
	}
	return &Failure{Service: service, Operation: operation, StatusCode: status, Kind: kind}
}

func completeStatus(status int) bool {
	return status >= http.StatusOK && status < http.StatusMultipleChoices && status != http.StatusPartialContent
}

// schoolResponseError checks completed data requests without consuming their
// successful payloads. Only the known JW refusal page is read for its category.
func schoolResponseError(res *http.Response, service string) error {
	if res.StatusCode >= http.StatusBadRequest || res.StatusCode < http.StatusOK ||
		res.StatusCode == http.StatusPartialContent {
		return statusFailure(service, "", res.StatusCode)
	}
	if err := jwRefusal(res); err != nil {
		return err
	}
	if isSchoolLoginURL(responseURL(res)) {
		return &Failure{Service: service, StatusCode: res.StatusCode, Kind: ErrSessionExpired}
	}
	if res.StatusCode >= http.StatusMultipleChoices {
		if res.Request != nil {
			if next, err := res.Location(); err == nil && isSchoolLoginURL(next) {
				return &Failure{Service: service, StatusCode: res.StatusCode, Kind: ErrSessionExpired}
			}
		}
		return statusFailure(service, "", res.StatusCode)
	}
	return nil
}

func isSchoolLoginURL(u *url.URL) bool {
	if u == nil || u.User != nil {
		return false
	}
	p := strings.TrimSuffix(u.Path, "/")
	switch serviceName(u) {
	case serviceCAS:
		return p == "/login" || p == "/cas/login"
	case serviceJW, serviceYJS1:
		return p == "/login" || p == "/ucas-sso/login"
	case serviceCatalog:
		return p == "/login" || p == "/ustc_cas_login"
	case serviceBlackboard:
		return p == "/login" || p == "/webapps/login" || p == "/nginx_auth" ||
			strings.HasPrefix(p, "/nginx_auth/")
	default:
		return false
	}
}
