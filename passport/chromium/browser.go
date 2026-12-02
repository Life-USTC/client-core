package chromium

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/Life-USTC/client-core/passport"
	"github.com/Life-USTC/client-core/school"
	"github.com/chromedp/chromedp"
)

type browser struct {
	settings settings
	target   school.LoginTarget
	username string
	password string
	deadline time.Time
}

type pageResult struct {
	URL      string          `json:"url"`
	Steps    []passport.Step `json:"steps"`
	Accepted bool            `json:"accepted"`
}

type pageInput struct {
	Origins  []string          `json:"origins"`
	Controls map[string]string `json:"controls"`
	Step     passport.Step     `json:"step,omitempty"`
	Username string            `json:"username,omitempty"`
	Password string            `json:"password,omitempty"`
	Code     string            `json:"code,omitempty"`
}

func (b *browser) Wait(ctx context.Context, wanted ...passport.Step) (passport.Step, error) {
	waitCtx, cancel := context.WithDeadline(ctx, b.deadline)
	defer cancel()
	timer := time.NewTicker(100 * time.Millisecond)
	defer timer.Stop()
	for {
		state, err := b.evaluate(waitCtx, pageInput{})
		if err == nil {
			u, parseErr := url.Parse(state.URL)
			if parseErr != nil {
				return "", errors.New("school browser returned an invalid page")
			}
			if b.settings.isCAS(u) {
				for _, step := range wanted {
					if slices.Contains(state.Steps, step) {
						return step, nil
					}
				}
			} else if b.settings.isService(u, b.target.ExpectedHost) {
				if !serviceLoginPath(b.target.ExpectedHost, u.Path) {
					return passport.Complete, nil
				}
			} else if state.URL != "about:blank" {
				return "", errors.New("school sign-in left the trusted CAS and service origins")
			}
		} else if waitCtx.Err() == nil && !navigationInProgress(err) {
			return "", errors.New("could not inspect the school sign-in page")
		}
		select {
		case <-waitCtx.Done():
			return "", fmt.Errorf("school sign-in for %s: %w", b.target.ExpectedHost, waitCtx.Err())
		case <-timer.C:
		}
	}
}

func (b *browser) Act(ctx context.Context, action passport.Action) error {
	if action.MinimumCallbackTime > 0 {
		candidate := time.Now().Add(action.MinimumCallbackTime)
		if candidate.After(b.deadline) {
			b.deadline = candidate
		}
		return nil
	}
	actionCtx, cancel := context.WithDeadline(ctx, b.deadline)
	defer cancel()
	input := pageInput{Step: action.Step, Code: action.Code}
	if action.Step == passport.Password {
		input.Username, input.Password = b.username, b.password
	}
	result, err := b.evaluate(actionCtx, input)
	if err != nil || !result.Accepted {
		if actionCtx.Err() != nil {
			return actionCtx.Err()
		}
		// Evaluation failures can contain runtime details. Do not report them
		// alongside evaluated expressions holding credentials.
		return errors.New("school sign-in form changed or was outside a trusted CAS origin")
	}
	return nil
}

func (b *browser) evaluate(ctx context.Context, input pageInput) (pageResult, error) {
	controls := passport.BrowserControls()
	input.Origins = b.settings.signInOrigins()
	input.Controls = map[string]string{
		"username": controls.Username, "password": controls.Password,
		"passwordSubmit": controls.PasswordSubmit, "otp": controls.OTPInput,
		"otpSubmit": controls.OTPSubmit, "passwordTab": controls.PasswordTab,
		"otpTab": controls.OTPTab,
	}
	payload, err := json.Marshal(input)
	if err != nil {
		return pageResult{}, err
	}
	expression := "(" + pageScript + ")(" + string(payload) + ")"
	return chromedp.Run(ctx, chromedp.Evaluate[pageResult](expression))
}

func navigationInProgress(err error) bool {
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "execution context was destroyed") ||
		strings.Contains(message, "cannot find context")
}

const pageScript = `function(input) {
	const result = {url: window.location.href, steps: [], accepted: false};
	if (!input.origins.includes(window.location.origin)) return result;

	const controls = input.controls;
	const visible = (element) => element.getClientRects().length > 0 &&
		window.getComputedStyle(element).visibility !== "hidden";
	const first = (selector, container = document) =>
		Array.from(container.querySelectorAll(selector)).find(visible);
	const tab = (label) => Array.from(document.querySelectorAll("[role=tab]"))
		.find(element => visible(element) && element.textContent.trim() === label);
	const username = first(controls.username);
	const password = first(controls.password);
	const submitPassword = first(controls.passwordSubmit);
	const otp = first(controls.otp);
	const submitOTP = otp && first(controls.otpSubmit, otp.form || document);
	const passwordTab = tab(controls.passwordTab);
	const otpTab = !username && !password && tab(controls.otpTab);
	if (username && password && submitPassword) result.steps.push("password");
	if (otp && submitOTP) result.steps.push("totp");
	if (passwordTab) result.steps.push("password_tab");
	if (otpTab) result.steps.push("totp_tab");

	const trustedForm = (element) => {
		if (!element.form) return true;
		const action = element.hasAttribute("formaction")
			? element.formAction : element.form.action;
		return input.origins.includes(new URL(action, document.baseURI).origin);
	};
	const fill = (element, value) => {
		Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set.call(element, value);
		element.dispatchEvent(new Event("input", {bubbles: true}));
		element.dispatchEvent(new Event("change", {bubbles: true}));
	};

	if (input.step === "password" && username && password && submitPassword &&
		trustedForm(username) && trustedForm(password) && trustedForm(submitPassword)) {
		fill(username, input.username);
		fill(password, input.password);
		submitPassword.click();
		result.accepted = true;
	} else if (input.step === "totp" && otp && submitOTP &&
		trustedForm(otp) && trustedForm(submitOTP)) {
		fill(otp, input.code);
		submitOTP.click();
		result.accepted = true;
	} else if (input.step === "password_tab" && passwordTab) {
		passwordTab.click();
		result.accepted = true;
	} else if (input.step === "totp_tab" && otpTab) {
		otpTab.click();
		result.accepted = true;
	}
	return result;
}`
