package ustc

import (
	"strings"
	"testing"
	"time"
)

func TestCurrentOTPFromOtpauthURL(t *testing.T) {
	code, err := CurrentOTP("otpauth://totp/LifeUSTC:test?secret=GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ&algorithm=SHA1&digits=8&period=30", time.Unix(59, 0))
	if err != nil {
		t.Fatal(err)
	}
	if code != "94287082" {
		t.Fatalf("CurrentOTP() = %q, want %q", code, "94287082")
	}
}

func TestOTPAtReportsRemainingTime(t *testing.T) {
	const uri = "otpauth://totp/fixture?secret=GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ&digits=8"
	got, err := OTPAt(uri, time.Unix(59, 500_000_000))
	if err != nil || got.Value != "94287082" || got.Remaining != 500*time.Millisecond || got.Period != 30*time.Second {
		t.Fatalf("code or validity did not match the fixture: %v", err)
	}
	got, err = OTPAt("123456", time.Unix(59, 500_000_000))
	if err != nil || got != (OTPCode{Value: "123456"}) {
		t.Fatalf("literal code did not match the fixture: %v", err)
	}
}

func TestOTPAtDoesNotReturnEnrollmentURIInErrors(t *testing.T) {
	const secret = "MYPRIVATESEED"
	_, err := OTPAt("otpauth://totp/fixture?secret="+secret+"&digits=%XY", time.Unix(59, 0))
	if err == nil || strings.Contains(err.Error(), secret) {
		t.Fatalf("unexpected error for malformed enrollment parameters: %v", err)
	}
}
