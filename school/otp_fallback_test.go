package school

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/Life-USTC/client-core/ustc"
)

func TestCASOTPMarkerUsesBrowserOnlyWithSuppliedOTP(t *testing.T) {
	const form = `<input class="opt_code_input" name="code">`
	target := LoginTarget{LoginURL: casTestPageURL, ExpectedHost: "jw.ustc.edu.cn"}
	for _, tc := range []struct {
		name    string
		otp     string
		request []casRequestFixture
	}{
		{"direct marker", "123456", []casRequestFixture{{url: casTestPageURL, body: form}}},
		{"marker after password", "123456", []casRequestFixture{
			{url: casTestPageURL, body: casTestLoginHTML},
			{method: http.MethodPost, url: casTestPageURL, wantBody: casTestASCIIForm, body: form},
		}},
		{"no OTP", "", []casRequestFixture{{url: casTestPageURL, body: form}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			browserSession := &http.Client{}
			client := NewClientWithOptions(Credentials{Username: "test-user", Password: "test-password", TOTP: tc.otp}, ProgramUndergraduate, Options{
				Transport: casFixtureTransport(t, tc.request),
				OTPAuthenticator: func(_ context.Context, creds Credentials, targets []LoginTarget) (*http.Client, error) {
					calls++
					if creds.TOTP != tc.otp || len(targets) != 1 || targets[0].LoginURL != target.LoginURL {
						t.Fatal("browser adapter received incorrect session inputs")
					}
					return browserSession, nil
				},
			})
			got, err := client.newAuthenticatedClient(t.Context(), target)
			if tc.otp == "" {
				if !errors.Is(err, ustc.ErrCASOTPRequired) || calls != 0 {
					t.Fatalf("without an OTP: error=%v browser calls=%d", err, calls)
				}
			} else if err != nil || got != browserSession || calls != 1 {
				t.Fatalf("with an OTP: error=%v browser calls=%d", err, calls)
			}
		})
	}
}

func TestCASCredentialRejectionIsNotOTPChallenge(t *testing.T) {
	transport := casFixtureTransport(t, []casRequestFixture{
		{url: casTestPageURL, body: casTestLoginHTML},
		{method: http.MethodPost, url: casTestPageURL, wantBody: casTestASCIIForm,
			body: `<div class="login-error">Wrong password</div><input class="opt_code_input">DYNAMIC PASSWORD`},
	})
	client := &http.Client{Transport: transport}
	err := authenticateClient(t.Context(), client, Credentials{Username: "test-user", Password: "test-password"},
		LoginTarget{LoginURL: casTestPageURL, ExpectedHost: "jw.ustc.edu.cn"})
	if err == nil || err.Error() != "school login failed: Wrong password" || errors.Is(err, ustc.ErrCASOTPRequired) {
		t.Fatalf("explicit rejection = %v", err)
	}
}
