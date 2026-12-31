// Command ustc-passport drives an existing browser session over local pipes.
// It reads OTP material via stdin and emits actions via stdout. The collector
// subcommand describes school requests and validates responses over the same
// process boundary using the caller's existing browser and HTTP transports.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"time"

	"github.com/Life-USTC/client-core/passport"
)

type message struct {
	Operation string          `json:"operation"`
	Steps     []passport.Step `json:"steps,omitempty"`
	Step      passport.Step   `json:"step,omitempty"`
	Code      string          `json:"code,omitempty"`
	TimeoutMS int64           `json:"timeout_ms,omitempty"`
	Error     string          `json:"error,omitempty"`
}

type browser struct {
	decoder *json.Decoder
	encoder *json.Encoder
}

func (b browser) exchange(request message) (message, error) {
	if err := b.encoder.Encode(request); err != nil {
		return message{}, err
	}
	var reply message
	if err := b.decoder.Decode(&reply); err != nil {
		return message{}, errors.New("school browser connection closed")
	}
	if reply.Operation != "result" {
		return message{}, errors.New("invalid school browser reply")
	}
	return reply, nil
}

func (b browser) Wait(_ context.Context, steps ...passport.Step) (passport.Step, error) {
	result, err := b.exchange(message{Operation: "wait", Steps: steps})
	if err != nil || result.Step == passport.Complete {
		return result.Step, err
	}
	for _, step := range steps {
		if step == result.Step {
			return step, nil
		}
	}
	return "", errors.New("invalid school browser step")
}

func (b browser) Act(_ context.Context, action passport.Action) error {
	_, err := b.exchange(message{
		Operation: "act",
		Step:      action.Step,
		Code:      action.Code,
		TimeoutMS: action.MinimumCallbackTime.Milliseconds(),
	})
	return err
}

func run(input io.Reader, output io.Writer) error {
	b := browser{json.NewDecoder(input), json.NewEncoder(output)}
	var config struct {
		TOTP            string `json:"totp"`
		TimeoutMS       int64  `json:"timeout_ms"`
		IncludeControls bool   `json:"include_controls"`
	}
	if err := b.decoder.Decode(&config); err != nil {
		return errors.New("invalid school browser configuration")
	}
	if config.TimeoutMS <= 0 || config.TimeoutMS > int64((24*time.Hour).Milliseconds()) {
		return errors.New("invalid school browser timeout")
	}
	if config.IncludeControls {
		if err := b.encoder.Encode(passport.BrowserControls()); err != nil {
			return err
		}
	}
	result := message{Operation: "done"}
	if err := passport.Login(context.Background(), b, config.TOTP, time.Duration(config.TimeoutMS)*time.Millisecond); err != nil {
		result.Error = err.Error()
	}
	return b.encoder.Encode(result)
}

func main() {
	command := run
	if len(os.Args) == 2 {
		switch os.Args[1] {
		case "collector":
			command = runCollector
		case "portal":
			command = runPortal
		case "native":
			command = runNative
		default:
			os.Exit(1)
		}
	} else if len(os.Args) != 1 {
		os.Exit(1)
	}
	if err := command(os.Stdin, os.Stdout); err != nil {
		os.Exit(1)
	}
}
