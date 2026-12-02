package passport

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Life-USTC/client-core/ustc"
)

type browserFixture struct {
	waitFor [][]Step
	steps   []Step
	actions []Action
}

func (b *browserFixture) Wait(_ context.Context, candidates ...Step) (Step, error) {
	b.waitFor = append(b.waitFor, candidates)
	step := b.steps[0]
	b.steps = b.steps[1:]
	return step, nil
}

func (b *browserFixture) Act(_ context.Context, action Action) error {
	b.actions = append(b.actions, action)
	return nil
}

func TestLoginAdvancesPasswordAndOTPForms(t *testing.T) {
	browser := &browserFixture{steps: []Step{PasswordTab, Password, TOTPTab, TOTP, Complete}}
	now := time.Unix(29, 0)
	const enrollment = "otpauth://totp/fixture?secret=JBSWY3DPEHPK3PXP&period=30"
	err := login(t.Context(), browser, enrollment, time.Minute, func() time.Time { return now }, func(_ context.Context, delay time.Duration) error {
		if delay != time.Second {
			t.Fatalf("waited %v, want 1s", delay)
		}
		now = now.Add(delay)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	newCode, err := ustc.CurrentOTP(enrollment, time.Unix(30, 0))
	if err != nil {
		t.Fatal(err)
	}
	actions := []Action{
		{Step: PasswordTab}, {Step: Password}, {Step: TOTPTab},
		{Step: TOTP, MinimumCallbackTime: 30 * time.Second}, {Step: TOTP, Code: newCode},
	}
	if !reflect.DeepEqual(browser.actions, actions) {
		t.Fatal("school browser did not switch tabs and submit a fresh OTP")
	}
	waits := [][]Step{{Password, TOTP, PasswordTab, TOTPTab}, {Password, TOTP}, {TOTP, TOTPTab}, {TOTP}, {Password}}
	if !reflect.DeepEqual(browser.waitFor, waits) {
		t.Fatalf("browser wait candidates = %v, want %v", browser.waitFor, waits)
	}
}

func TestLoginAcceptsAnExistingSchoolSession(t *testing.T) {
	browser := &browserFixture{steps: []Step{Complete}}
	if err := Login(t.Context(), browser, "", time.Minute); err != nil {
		t.Fatal(err)
	}
	if len(browser.actions) != 0 {
		t.Errorf("already-authenticated session received actions: %v", browser.actions)
	}
}

func TestLoginReportsRejectedOTP(t *testing.T) {
	browser := &browserFixture{steps: []Step{TOTP, Password}}
	err := Login(t.Context(), browser, "123456", 20*time.Second)
	if err == nil || !strings.Contains(err.Error(), "returned to the password form") {
		t.Fatalf("expected denied login, got %v", err)
	}
	if got := browser.actions[0].MinimumCallbackTime; got != 20*time.Second {
		t.Errorf("callback duration = %v, want 20s", got)
	}
}

func TestFreshCodeRetainsShortPeriodValidityMargin(t *testing.T) {
	now := func() time.Time { return time.Unix(59, 100_000_000) }
	const enrollment = "otpauth://totp/fixture?secret=JBSWY3DPEHPK3PXP&period=1"
	_, err := freshCode(t.Context(), enrollment, now, func(context.Context, time.Duration) error {
		t.Fatal("the code still has more than half of its period remaining")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
