// Package passport implements the USTC browser sign-in workflow. The caller
// supplies browser operations and enters its own username and password.
package passport

import (
	"context"
	"errors"
	"time"

	"github.com/Life-USTC/client-core/ustc"
)

type Step string

const (
	Complete    Step = "complete"
	Password    Step = "password"
	TOTP        Step = "totp"
	PasswordTab Step = "password_tab"
	TOTPTab     Step = "totp_tab"
)

type Action struct {
	Step                Step
	Code                string
	MinimumCallbackTime time.Duration
}

// Browser waits for either successful navigation or one of the requested
// forms or tabs. Its actions operate within the browser session of the caller.
type Browser interface {
	Wait(context.Context, ...Step) (Step, error)
	Act(context.Context, Action) error
}

// Login advances one browser authentication attempt after initial navigation.
// The OTP source is supplied only for this call. The caller owns the deadline
// and extends it for the bounded callback window when requested by the flow.
func Login(ctx context.Context, browser Browser, otp string, timeout time.Duration) error {
	return login(ctx, browser, otp, timeout, time.Now, sleep)
}

func login(ctx context.Context, browser Browser, otp string, timeout time.Duration, now func() time.Time, wait func(context.Context, time.Duration) error) error {
	if timeout <= 0 {
		return errors.New("sign-in timeout must be positive")
	}
	step, err := browser.Wait(ctx, Password, TOTP, PasswordTab, TOTPTab)
	if err != nil {
		return err
	}
	if step == PasswordTab {
		if err := browser.Act(ctx, Action{Step: PasswordTab}); err != nil {
			return err
		}
		step, err = browser.Wait(ctx, Password, TOTP)
		if err != nil {
			return err
		}
	}
	if step == Password {
		if err := browser.Act(ctx, Action{Step: Password}); err != nil {
			return err
		}
		step, err = browser.Wait(ctx, TOTP, TOTPTab)
		if err != nil {
			return err
		}
	}
	if step == TOTPTab {
		if err := browser.Act(ctx, Action{Step: TOTPTab}); err != nil {
			return err
		}
		step, err = browser.Wait(ctx, TOTP)
		if err != nil {
			return err
		}
	}
	switch step {
	case Complete:
		return nil
	case TOTP:
		if err := browser.Act(ctx, Action{Step: TOTP, MinimumCallbackTime: min(timeout, 30*time.Second)}); err != nil {
			return err
		}
		code, err := freshCode(ctx, otp, now, wait)
		if err != nil {
			return err
		}
		if err := browser.Act(ctx, Action{Step: TOTP, Code: code}); err != nil {
			return err
		}
		step, err = browser.Wait(ctx, Password)
		if err != nil {
			return err
		}
		if step == Password {
			return errors.New("school login returned to the password form after OTP")
		}
		if step == Complete {
			return nil
		}
	}
	return errors.New("school browser returned an unexpected sign-in step")
}

func freshCode(ctx context.Context, otp string, now func() time.Time, wait func(context.Context, time.Duration) error) (string, error) {
	if otp == "" {
		return "", errors.New("school login requires a TOTP source")
	}
	code, err := ustc.OTPAt(otp, now())
	if err != nil {
		return "", errors.New("invalid school TOTP source")
	}
	if code.Remaining > 0 && code.Remaining < min(2*time.Second, code.Period/2) {
		if err := wait(ctx, code.Remaining); err != nil {
			return "", err
		}
		code, err = ustc.OTPAt(otp, now())
		if err != nil {
			return "", errors.New("invalid school TOTP source")
		}
	}
	return code.Value, nil
}

func sleep(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
