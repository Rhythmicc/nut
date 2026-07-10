package serve

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestServerServesFilesAndStops(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "hello.txt"), []byte("hello nut"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	server, err := Start(ctx, "127.0.0.1:0", root)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.Get(server.URL() + "/hello.txt")
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "hello nut" {
		t.Fatalf("unexpected response %q", body)
	}
	cancel()
	stopContext, stopCancel := context.WithTimeout(context.Background(), time.Second)
	defer stopCancel()
	_ = server.Stop(stopContext)
}

func TestServerRejectsFileRoot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Start(context.Background(), "127.0.0.1:0", path); err == nil {
		t.Fatal("expected a file root to be rejected")
	}
}
