package collector

import (
	"net/url"
	"testing"
)

func TestYoungTreeEnvelope(t *testing.T) {
	r, err := YoungTreeRequest("0123456789abcdef0123456789abcdef", 1700000000123)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(r.URL)
	// Independent OpenSSL AES-128-CBC fixture, zero padded JSON timestamp.
	if u.Query().Get("requestParams") != "dFiWC9kUeU+hK86eRh5CKvacpoWzAWd6oNWWB26TMrc=" || u.Query().Get("_t") != "1700000000123" {
		t.Fatal("incorrect frontend envelope")
	}
	for _, token := range []string{"", "short", "0123456789abcdef0123456789abcde\n"} {
		if _, err := YoungTreeRequest(token, 1); err == nil {
			t.Fatal("accepted invalid token")
		}
	}
}
