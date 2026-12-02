package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"time"

	"github.com/Life-USTC/client-core/passport/portal"
	"golang.org/x/net/publicsuffix"
)

type portalTransport struct {
	decoder *json.Decoder
	encoder *json.Encoder
}

func (d portalTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	var body []byte
	if req.Body != nil {
		var err error
		body, err = io.ReadAll(req.Body)
		if err != nil {
			return nil, portal.ErrTransport
		}
	}
	if req.Body != nil {
		_ = req.Body.Close()
	}
	if err := d.encoder.Encode(struct {
		Operation string      `json:"operation"`
		Method    string      `json:"method"`
		URL       string      `json:"url"`
		Headers   http.Header `json:"headers"`
		Body      []byte      `json:"body"`
	}{"request", req.Method, req.URL.String(), req.Header, body}); err != nil {
		return nil, portal.ErrTransport
	}
	var result struct {
		Status    int         `json:"status"`
		Headers   http.Header `json:"headers"`
		Body      []byte      `json:"body"`
		Error     bool        `json:"error"`
		ErrorKind string      `json:"error_kind"`
	}
	if d.decoder.Decode(&result) != nil {
		return nil, portal.ErrTransport
	}
	if result.Error && result.ErrorKind == "timeout" {
		return nil, context.DeadlineExceeded
	}
	if result.Error || result.Status < 100 || result.Status > 599 {
		return nil, portal.ErrTransport
	}
	headers := make(http.Header)
	for name, values := range result.Headers {
		for _, value := range values {
			headers.Add(name, value)
		}
	}
	return &http.Response{StatusCode: result.Status, Header: headers, Body: io.NopCloser(strings.NewReader(string(result.Body))), Request: req}, nil
}
func runPortal(input io.Reader, output io.Writer) error {
	transport := portalTransport{json.NewDecoder(io.LimitReader(input, 32<<20)), json.NewEncoder(output)}
	var config struct {
		Token     string `json:"token"`
		Identity  string `json:"identity"`
		TimeoutMS int64  `json:"timeout_ms"`
	}
	if transport.decoder.Decode(&config) != nil || config.TimeoutMS <= 0 || config.TimeoutMS > 180000 {
		return errors.New("invalid portal configuration")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(config.TimeoutMS)*time.Millisecond)
	defer cancel()
	jar, _ := cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List})
	result := message{Operation: "done"}
	if err := portal.Authenticate(ctx, &http.Client{Transport: transport, Jar: jar}, config.Token, config.Identity); err != nil {
		result.Error = err.Error()
	}
	return transport.encoder.Encode(result)
}
