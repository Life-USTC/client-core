package portal

import (
	"context"
	"errors"
	"fmt"
	"net"
)

var (
	ErrSession  = errors.New("portal authentication session was not established or was rejected")
	ErrResponse = errors.New("portal authentication returned an unexpected response")
	ErrUpstream = errors.New("portal authentication upstream request failed")
)

// Failure reports a fixed protocol stage and an optional HTTP status. It never
// retains upstream URLs, response bodies, credentials or transport error text.
type Failure struct {
	Stage      string
	StatusCode int
	Kind       error
}

func (e *Failure) Error() string {
	message := fmt.Sprintf("portal authentication %s: %v", e.Stage, e.Kind)
	if e.StatusCode != 0 {
		message += fmt.Sprintf(" (HTTP %d)", e.StatusCode)
	}
	return message
}

func (e *Failure) Unwrap() error { return e.Kind }

func transportFailure(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, context.Canceled) {
		return context.Canceled
	}
	var timeout net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &timeout) && timeout.Timeout()) {
		return context.DeadlineExceeded
	}
	return ErrTransport
}

func at(stage string, err error) error {
	if err == nil {
		return nil
	}
	var failure *Failure
	if errors.As(err, &failure) {
		if failure.Stage != "" {
			return err
		}
		return &Failure{Stage: stage, StatusCode: failure.StatusCode, Kind: failure.Kind}
	}
	return &Failure{Stage: stage, Kind: err}
}
