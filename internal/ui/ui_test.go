package ui

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSplitURLsAcceptsPastedWhitespace(t *testing.T) {
	got := splitURLs("https://example.com/a\n  https://example.com/b\thttps://example.com/c")
	want := []string{
		"https://example.com/a",
		"https://example.com/b",
		"https://example.com/c",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("splitURLs() = %#v, want %#v", got, want)
	}
}

func TestExpandDirectoryExpandsHome(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	got, err := expandDirectory("~/Downloads")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, "Downloads"); got != want {
		t.Fatalf("expandDirectory() = %q, want %q", got, want)
	}
}

func TestDefaultDirectory(t *testing.T) {
	if got := defaultDirectory("  "); got != "." {
		t.Fatalf("defaultDirectory() = %q, want .", got)
	}
}

func TestListenAddress(t *testing.T) {
	address, err := listenAddress("127.0.0.1", "8000")
	if err != nil {
		t.Fatal(err)
	}
	if address != "127.0.0.1:8000" {
		t.Fatalf("listenAddress() = %q", address)
	}
	address, err = listenAddress("[::1]", "9000")
	if err != nil {
		t.Fatal(err)
	}
	if address != "[::1]:9000" {
		t.Fatalf("listenAddress() = %q", address)
	}
	if _, err := listenAddress("localhost", "70000"); err == nil {
		t.Fatal("expected invalid port error")
	}
}
