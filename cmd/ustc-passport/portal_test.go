package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestPortalProtocolRejectsMalformedOrFailedReplies(t *testing.T) {
	for _, reply := range []string{`{"error":true}`, `broken`, ``} {
		var out bytes.Buffer
		err := runPortal(strings.NewReader(`{"token":"synthetic","identity":"graduate","timeout_ms":1000}`+"\n"+reply), &out)
		if err != nil {
			t.Fatal(err)
		}
		dec := json.NewDecoder(&out)
		var request struct{ Operation, Method, URL string }
		if err := dec.Decode(&request); err != nil {
			t.Fatal(err)
		}
		if request.Operation != "request" || request.Method != "GET" || !strings.HasPrefix(request.URL, "https://i.ustc.edu.cn/") {
			t.Fatal("invalid HTTP request")
		}
		var done message
		if err := dec.Decode(&done); err != nil {
			t.Fatal(err)
		}
		if done.Operation != "done" || done.Error == "" || strings.Contains(done.Error, "synthetic") {
			t.Fatalf("got %#v", done)
		}
	}
}
