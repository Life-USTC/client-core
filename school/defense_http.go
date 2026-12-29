package school

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

func schoolJSONRequest(ctx context.Context, client *http.Client, method, rawURL, referer string, input, output any) error {
	return schoolJSONRequestHeaders(ctx, client, method, rawURL, referer, input, output, nil)
}

func schoolJSONRequestHeaders(ctx context.Context, client *http.Client, method, rawURL, referer string, input, output any, headers http.Header) error {
	var body io.Reader
	if input != nil {
		encoded, err := json.Marshal(input)
		if err != nil {
			return fmt.Errorf("encode school defense request: %w", err)
		}
		body = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", schoolUserAgent)
	if input != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if referer != "" {
		req.Header.Set("Referer", referer)
		if method == http.MethodPost {
			if parsed, err := url.Parse(referer); err == nil {
				req.Header.Set("Origin", parsed.Scheme+"://"+parsed.Host)
			}
		}
	}
	for name, values := range headers {
		for _, value := range values {
			req.Header.Add(name, value)
		}
	}
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("school defense request %s: %w", rawURL, err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode >= 300 {
		return responseError(res)
	}
	if output == nil {
		_, err = io.Copy(io.Discard, res.Body)
		return err
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(output); err != nil {
		return fmt.Errorf("decode school defense response %s: %w", rawURL, err)
	}
	return nil
}
