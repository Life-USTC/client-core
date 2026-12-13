package openapi

import (
	"errors"
	"maps"
	"testing"
)

func TestVisitOperationsIgnoresPathMetadata(t *testing.T) {
	const data = `{"paths":{"/item":{
		"parameters":[{"in":"path","name":"id"}],
		"summary":"One item", "x-extra":{"operationId":"skip"},
		"get":{"operationId":"read"}, "post":{},
		"head":{"operationId":"inspect"}, "trace":{"operationId":"trace"}
	}}}`
	got := make(map[string]string)
	err := visitOperations([]byte(data), func(id, method, path string) error {
		got[id] = method + " " + path
		return nil
	})
	want := map[string]string{"read": "GET /item", "inspect": "HEAD /item", "trace": "TRACE /item"}
	if err != nil || !maps.Equal(got, want) {
		t.Fatalf("got operations %v, error %v, want %v", got, err, want)
	}
}

func TestVisitOperationsUsesPrivateSourceAndStopsOnError(t *testing.T) {
	data, _, err := Source()
	if err != nil {
		t.Fatal(err)
	}
	data[0] = '!'
	stop := errors.New("stop")
	calls := 0
	err = VisitOperations(func(_, _, _ string) error {
		calls++
		return stop
	})
	if !errors.Is(err, stop) || calls != 1 {
		t.Fatalf("visitor called %d times, error %v", calls, err)
	}
}
