package download

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestManagerUsesSegmentedDownloadWhenRangeIsValid(t *testing.T) {
	data := bytes.Repeat([]byte("nut-range-test-"), 4096)
	var rangeRequests atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Range") != "" {
			rangeRequests.Add(1)
		}
		http.ServeContent(writer, request, "payload.bin", time.Unix(0, 0), bytes.NewReader(data))
	}))
	defer server.Close()

	directory := t.TempDir()
	manager, err := NewManager([]string{server.URL + "/payload.bin"}, Config{
		Directory:        directory,
		Connections:      4,
		FileConcurrency:  1,
		SegmentThreshold: 1,
		Client:           server.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.Run(context.Background()); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(filepath.Join(directory, "payload.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, data) {
		t.Fatal("downloaded file differs from server content")
	}
	snapshot := manager.Snapshots()[0]
	if snapshot.Status != StatusComplete || snapshot.Connections != 4 {
		t.Fatalf("unexpected snapshot: %+v", snapshot)
	}
	if rangeRequests.Load() < 5 { // one probe plus four segments
		t.Fatalf("expected segmented range requests, got %d", rangeRequests.Load())
	}
}

func TestManagerFallsBackWhenServerIgnoresRange(t *testing.T) {
	data := bytes.Repeat([]byte("stream-only-"), 1024)
	var requests atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests.Add(1)
		writer.Header().Set("Content-Length", "12288")
		_, _ = writer.Write(data)
	}))
	defer server.Close()

	directory := t.TempDir()
	manager, err := NewManager([]string{server.URL + "/stream.bin"}, Config{
		Directory:        directory,
		Connections:      8,
		SegmentThreshold: 1,
		Client:           server.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.Run(context.Background()); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(filepath.Join(directory, "stream.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, data) {
		t.Fatal("streaming fallback produced incorrect content")
	}
	snapshot := manager.Snapshots()[0]
	if snapshot.Connections != 1 {
		t.Fatalf("expected one streaming connection, got %d", snapshot.Connections)
	}
	if requests.Load() != 2 {
		t.Fatalf("expected one probe and one download, got %d requests", requests.Load())
	}
}

func TestManagerDownloadsMultipleFiles(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, _ = io.WriteString(writer, request.URL.Path)
	}))
	defer server.Close()

	directory := t.TempDir()
	manager, err := NewManager([]string{
		server.URL + "/one.txt",
		server.URL + "/two.txt",
		server.URL + "/three.txt",
	}, Config{Directory: directory, FileConcurrency: 2, Client: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one.txt", "two.txt", "three.txt"} {
		content, err := os.ReadFile(filepath.Join(directory, name))
		if err != nil {
			t.Fatal(err)
		}
		if string(content) != "/"+name {
			t.Fatalf("unexpected %s content: %q", name, content)
		}
	}
}

func TestNewManagerRejectsNonHTTPURL(t *testing.T) {
	_, err := NewManager([]string{"file:///tmp/example"}, Config{})
	if err == nil {
		t.Fatal("expected non-HTTP URL to be rejected")
	}
}

func TestNewManagerRejectsOutputDirectoryThatIsAFile(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(directory, []byte("file"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := NewManager([]string{"https://example.com/file.bin"}, Config{Directory: directory})
	if err == nil {
		t.Fatal("expected an invalid output directory to be rejected")
	}
}
