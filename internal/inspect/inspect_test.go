package inspect

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRunInspectsHTTPServer(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Server", "nut-test")
		writer.Header().Set("Content-Type", "text/plain")
		writer.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	result, err := Run(context.Background(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if result.HTTP.Status != "204 No Content" || result.HTTP.Server != "nut-test" {
		t.Fatalf("unexpected result: %+v", result)
	}
	if len(result.Addresses) == 0 {
		t.Fatal("expected at least one resolved address")
	}
}

func TestRunRejectsInvalidTarget(t *testing.T) {
	if _, err := Run(context.Background(), "http://"); err == nil {
		t.Fatal("expected invalid target error")
	}
	if _, err := Run(context.Background(), fmt.Sprintf("http://%c", 0)); err == nil {
		t.Fatal("expected invalid target error")
	}
}
