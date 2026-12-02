package ustc

import (
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"hash"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// CurrentOTP resolves a six-digit code, a base32 secret or a TOTP enrollment URI.
func CurrentOTP(raw string, now time.Time) (string, error) {
	code, _, err := NextOTP(raw, now)
	return code, err
}

// NextOTP returns the code valid at now and the remaining time in its period.
// A caller-supplied six-digit code has no known validity period.
func NextOTP(raw string, now time.Time) (string, time.Duration, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", 0, fmt.Errorf("empty totp value")
	}
	if len(value) == 6 && isDigits(value) {
		return value, 0, nil
	}

	secret, algorithm, digits, period, err := parseOTPValue(value)
	if err != nil {
		return "", 0, err
	}

	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		return "", 0, fmt.Errorf("decode totp secret: %w", err)
	}

	seconds := now.Unix()
	if seconds < 0 {
		return "", 0, fmt.Errorf("totp clock is before the Unix epoch")
	}
	counter, elapsed := seconds/int64(period), seconds%int64(period)
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], uint64(counter))

	mac := hmac.New(hashForAlgorithm(algorithm), key)
	_, _ = mac.Write(buf[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	code := uint64(binary.BigEndian.Uint32(sum[offset:]) & 0x7fffffff)
	modulus := uint64(1)
	for range digits {
		modulus *= 10
	}
	remaining := time.Duration(int64(period)-elapsed)*time.Second - time.Duration(now.Nanosecond())
	return fmt.Sprintf("%0*d", digits, code%modulus), remaining, nil
}

func parseOTPValue(raw string) (secret, algorithm string, digits, period int, err error) {
	algorithm = "SHA1"
	digits = 6
	period = 30

	if strings.HasPrefix(raw, "otpauth://") {
		parsed, parseErr := url.Parse(raw)
		if parseErr != nil || !strings.EqualFold(parsed.Host, "totp") {
			return "", "", 0, 0, fmt.Errorf("invalid TOTP enrollment URI")
		}
		query, parseErr := url.ParseQuery(parsed.RawQuery)
		if parseErr != nil {
			return "", "", 0, 0, fmt.Errorf("invalid TOTP enrollment parameters")
		}
		secret = strings.ToUpper(strings.TrimSpace(query.Get("secret")))
		if value := strings.TrimSpace(query.Get("algorithm")); value != "" {
			algorithm = strings.ToUpper(value)
		}
		if value := strings.TrimSpace(query.Get("digits")); value != "" {
			digits, err = strconv.Atoi(value)
			if err != nil {
				return "", "", 0, 0, fmt.Errorf("invalid TOTP digit count")
			}
		}
		if value := strings.TrimSpace(query.Get("period")); value != "" {
			period, err = strconv.Atoi(value)
			if err != nil {
				return "", "", 0, 0, fmt.Errorf("invalid TOTP period")
			}
		}
	} else {
		secret = strings.ToUpper(strings.TrimSpace(raw))
	}

	secret = strings.TrimRight(strings.NewReplacer(" ", "", "-", "").Replace(secret), "=")
	if secret == "" {
		return "", "", 0, 0, fmt.Errorf("missing totp secret")
	}
	if digits <= 0 || digits > 10 {
		return "", "", 0, 0, fmt.Errorf("invalid otp digits: %d", digits)
	}
	if period <= 0 || int64(period) > int64((1<<63-1)/time.Second) {
		return "", "", 0, 0, fmt.Errorf("invalid otp period: %d", period)
	}
	if algorithm != "SHA1" && algorithm != "SHA256" && algorithm != "SHA512" {
		return "", "", 0, 0, fmt.Errorf("unsupported TOTP algorithm")
	}

	return secret, algorithm, digits, period, nil
}

func hashForAlgorithm(name string) func() hash.Hash {
	switch strings.ToUpper(name) {
	case "SHA256":
		return sha256.New
	case "SHA512":
		return sha512.New
	default:
		return sha1.New
	}
}

func isDigits(value string) bool {
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
