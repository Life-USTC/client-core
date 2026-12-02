package collector

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"time"
)

// YoungTreeRequest matches encry_http_v1 in the public Young frontend. The
// final 32 ASCII token bytes provide its IV and key; the body uses zero padding.
func YoungTreeRequest(token string, timestamp int64) (Request, error) {
	if len(token) < 32 {
		return Request{}, errors.New("Young token cannot encrypt directory request")
	}
	tail := []byte(token[len(token)-32:])
	for _, b := range tail {
		if b < 33 || b > 126 {
			return Request{}, errors.New("invalid Young token encoding")
		}
	}
	if timestamp == 0 {
		timestamp = time.Now().UnixMilli()
	}
	if timestamp < 0 {
		return Request{}, errors.New("invalid Young request timestamp")
	}
	plain, _ := json.Marshal(struct {
		Timestamp int64 `json:"_t"`
	}{timestamp})
	if extra := len(plain) % aes.BlockSize; extra != 0 {
		plain = append(plain, make([]byte, aes.BlockSize-extra)...)
	}
	block, err := aes.NewCipher(tail[16:])
	if err != nil {
		return Request{}, err
	}
	encrypted := make([]byte, len(plain))
	cipher.NewCBCEncrypter(block, tail[:16]).CryptBlocks(encrypted, plain)
	params := url.Values{"_t": {strconv.FormatInt(timestamp, 10)}, "requestParams": {base64.StdEncoding.EncodeToString(encrypted)}}
	return get(YoungAPIBase + YoungTreePath + "?" + params.Encode()), nil
}
