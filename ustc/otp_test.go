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

func TestNextOTPReportsRemainingTime(t *testing.T) {
	const uri = "otpauth://totp/fixture?secret=GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ&digits=8"
	got, remaining, err := NextOTP(uri, time.Unix(59, 500_000_000))
	if err != nil || got != "94287082" || remaining != 500*time.Millisecond {
		t.Fatalf("code = %q and remaining = %s, %v", got, remaining, err)
	}
	got, remaining, err = NextOTP("123456", time.Unix(59, 500_000_000))
	if err != nil || got != "123456" || remaining != 0 {
		t.Fatalf("literal code = %q and remaining = %s, %v", got, remaining, err)
	}
}

func TestNextOTPDoesNotReturnEnrollmentURIInErrors(t *testing.T) {
	const secret = "MYPRIVATESEED"
	_, _, err := NextOTP("otpauth://totp/fixture?secret="+secret+"&digits=%XY", time.Unix(59, 0))
	if err == nil || strings.Contains(err.Error(), secret) {
		t.Fatalf("unexpected error for malformed enrollment parameters: %v", err)
	}
}
