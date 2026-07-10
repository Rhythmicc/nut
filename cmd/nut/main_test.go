package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestGetJSONOutput(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, _ = writer.Write([]byte("hello nut"))
	}))
	defer server.Close()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	directory := t.TempDir()
	err := run([]string{"get", "--json", "--dir", directory, server.URL + "/hello.txt"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("run returned %v; stderr: %s", err, stderr.String())
	}
	var result struct {
		OK    bool `json:"ok"`
		Tasks []struct {
			Destination string `json:"destination"`
			Status      string `json:"status"`
		} `json:"tasks"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("invalid JSON %q: %v", stdout.String(), err)
	}
	if !result.OK || len(result.Tasks) != 1 || result.Tasks[0].Status != "complete" {
		t.Fatalf("unexpected result: %+v", result)
	}
	if result.Tasks[0].Destination != filepath.Join(directory, "hello.txt") {
		t.Fatalf("unexpected destination %q", result.Tasks[0].Destination)
	}
}

func TestGlobalJSONFlag(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, _ = writer.Write([]byte("ok"))
	}))
	defer server.Close()

	var stdout bytes.Buffer
	err := run([]string{"--json", "get", "--dir", t.TempDir(), server.URL + "/file"}, &stdout, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(stdout.Bytes(), []byte(`"ok":true`)) {
		t.Fatalf("unexpected JSON: %s", stdout.String())
	}
}

func TestInspectJSONOutput(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Server", "nut-main-test")
		writer.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	var stdout bytes.Buffer
	if err := run([]string{"inspect", "--json", server.URL}, &stdout, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	var result struct {
		Host string `json:"host"`
		HTTP struct {
			Status string `json:"status"`
		} `json:"http"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Host == "" || result.HTTP.Status != "204 No Content" {
		t.Fatalf("unexpected inspect result: %+v", result)
	}
}
