package portal

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"net/http"
)

// Public request-wrapping key shipped by the USTC identity frontend.
const requestPublicKey = `-----BEGIN PUBLIC KEY-----
MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEAjVr1zKwohU3xA0afprWLSQvIymaSH/V27MedFc+CecXSnORIFMAp4uEIb4taDq/2X4eMeTI66Mu/rB5GKSFDbExF2Gu4NaO/CNDpf1gHMScUrIFCh4CDqzBnx17kclvezLkIK0T8FVa4cRsINvzjbnA6jUSMaf6Fm1n9wTAtW6QYBjssGOEtCj+c38PTBdFMmJbXp3brt1tEBesz6lb3Fjp76FGvDZ08xtYG8fxYPuiMwKU04eS+mcX/BunwgpU3zwekHYB+PWRIvq0lBry9Wms25sJE5T/RAv5fEuMLbBkfcZK3+7ivSZthTmPpr2Ap/ji70ZZ6u2jvR5VJq+LJHQIDAQAB
-----END PUBLIC KEY-----`

func csrfHeaders() (http.Header, error) {
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return nil, ErrTransport
	}
	nonce := hex.EncodeToString(random)
	encoded := base64.StdEncoding.EncodeToString([]byte(nonce))
	half := len(encoded) / 2
	digest := md5.Sum([]byte(encoded[:half] + encoded + encoded[half:]))
	return http.Header{"Csrf-Key": {nonce}, "Csrf-Value": {hex.EncodeToString(digest[:])}, "Content-Type": {"application/json"}, "Accept": {"application/json"}, "Origin": {Origin}, "Referer": {Origin + "/gate/cas-success"}}, nil
}
func decodeKey(raw string) ([]byte, error) {
	key, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return nil, ErrTransport
	}
	return key, nil
}
func encrypt(key, plain []byte) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", ErrTransport
	}
	pad := aes.BlockSize - len(plain)%aes.BlockSize
	data := append(append([]byte(nil), plain...), bytes.Repeat([]byte{byte(pad)}, pad)...)
	for offset := 0; offset < len(data); offset += aes.BlockSize {
		block.Encrypt(data[offset:offset+aes.BlockSize], data[offset:offset+aes.BlockSize])
	}
	return base64.StdEncoding.EncodeToString(data), nil
}
func decrypt(key []byte, encoded string) ([]byte, error) {
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(data) == 0 || len(data)%aes.BlockSize != 0 {
		return nil, ErrTransport
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, ErrTransport
	}
	for offset := 0; offset < len(data); offset += aes.BlockSize {
		block.Decrypt(data[offset:offset+aes.BlockSize], data[offset:offset+aes.BlockSize])
	}
	pad := int(data[len(data)-1])
	if pad == 0 || pad > aes.BlockSize || !bytes.Equal(data[len(data)-pad:], bytes.Repeat([]byte{byte(pad)}, pad)) {
		return nil, ErrTransport
	}
	return data[:len(data)-pad], nil
}
func (s session) protected(ctx context.Context, target string, payload any, encrypted bool) ([]byte, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, ErrTransport
	}
	headers, err := csrfHeaders()
	if err != nil {
		return nil, err
	}
	var key []byte
	if encrypted {
		key = make([]byte, 16)
		if _, err = rand.Read(key); err != nil {
			return nil, ErrTransport
		}
		body, err := encrypt(key, data)
		if err != nil {
			return nil, err
		}
		data = []byte(body)
		block, _ := pem.Decode([]byte(requestPublicKey))
		public, err := x509.ParsePKIXPublicKey(block.Bytes)
		if err != nil {
			return nil, ErrTransport
		}
		wrapped, err := rsa.EncryptPKCS1v15(rand.Reader, public.(*rsa.PublicKey), []byte(base64.StdEncoding.EncodeToString(key)))
		if err != nil {
			return nil, ErrTransport
		}
		headers.Set("hasCrypto", "true")
		headers.Set("privateKey", base64.StdEncoding.EncodeToString(wrapped))
	}
	response, _, err := s.request(ctx, "POST", target, data, headers)
	if err != nil {
		return nil, err
	}
	// Frontend deployments can return a JSON object or nested AES envelopes.
	for depth := 0; depth < 3; depth++ {
		if json.Valid(response) {
			var code struct {
				Code int `json:"code"`
			}
			if json.Unmarshal(response, &code) == nil {
				if code.Code != 0 && code.Code != 200 {
					return nil, ErrSwitch
				}
				return response, nil
			}
			var quoted string
			if json.Unmarshal(response, &quoted) == nil {
				response = []byte(quoted)
			}
		}
		if len(key) == 0 {
			return nil, ErrSwitch
		}
		response, err = decrypt(key, string(response))
		if err != nil {
			return nil, err
		}
	}
	return nil, ErrSwitch
}
