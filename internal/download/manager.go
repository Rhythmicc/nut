package download

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Config struct {
	Directory        string
	FileConcurrency  int
	Connections      int
	SegmentThreshold int64
	Client           *http.Client
}

type Manager struct {
	config Config
	tasks  []*Task
}

func NewManager(rawURLs []string, config Config) (*Manager, error) {
	if len(rawURLs) == 0 {
		return nil, errors.New("at least one URL is required")
	}
	if config.Directory == "" {
		config.Directory = "."
	}
	if config.FileConcurrency <= 0 {
		config.FileConcurrency = 3
	}
	if config.Connections <= 0 {
		config.Connections = 4
	}
	if config.SegmentThreshold <= 0 {
		config.SegmentThreshold = 4 << 20
	}
	if config.Client == nil {
		config.Client = defaultHTTPClient()
	}

	reserved := make(map[string]struct{})
	tasks := make([]*Task, 0, len(rawURLs))
	for i, rawURL := range rawURLs {
		parsed, err := url.ParseRequestURI(rawURL)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			return nil, fmt.Errorf("invalid HTTP URL %q", rawURL)
		}
		name := filenameFromURL(parsed)
		destination, err := uniqueDestination(config.Directory, name, reserved)
		if err != nil {
			return nil, err
		}
		reserved[destination] = struct{}{}
		tasks = append(tasks, newTask(i+1, rawURL, destination))
	}
	return &Manager{config: config, tasks: tasks}, nil
}

func NewEmptyManager(config Config) *Manager {
	return &Manager{config: config}
}

func (m *Manager) Tasks() []*Task {
	return append([]*Task(nil), m.tasks...)
}

func (m *Manager) Snapshots() []Snapshot {
	snapshots := make([]Snapshot, len(m.tasks))
	for i, task := range m.tasks {
		snapshots[i] = task.Snapshot()
	}
	return snapshots
}

func (m *Manager) Run(ctx context.Context) error {
	if len(m.tasks) == 0 {
		return nil
	}
	if err := os.MkdirAll(m.config.Directory, 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}

	downloader := Downloader{
		Client:           m.config.Client,
		Connections:      m.config.Connections,
		SegmentThreshold: m.config.SegmentThreshold,
	}
	sem := make(chan struct{}, m.config.FileConcurrency)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var errs []error

	for _, task := range m.tasks {
		task := task
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				task.finish(StatusCancelled, ctx.Err())
				return
			}

			err := downloader.Download(ctx, task)
			if err == nil {
				return
			}
			mu.Lock()
			errs = append(errs, fmt.Errorf("%s: %w", task.snapshot.URL, err))
			mu.Unlock()
		}()
	}
	wg.Wait()
	return errors.Join(errs...)
}

func defaultHTTPClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 30 * time.Second
	transport.TLSHandshakeTimeout = 15 * time.Second
	return &http.Client{Transport: transport}
}

func filenameFromURL(parsed *url.URL) string {
	name := filepath.Base(parsed.Path)
	if decoded, err := url.PathUnescape(name); err == nil {
		name = decoded
	}
	name = strings.TrimSpace(name)
	name = strings.Map(func(r rune) rune {
		switch r {
		case '/', '\\', ':', 0:
			return '_'
		default:
			return r
		}
	}, name)
	if name == "" || name == "." || name == "/" {
		return "download"
	}
	return name
}

func uniqueDestination(directory, name string, reserved map[string]struct{}) (string, error) {
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 1; ; i++ {
		candidateName := name
		if i > 1 {
			candidateName = fmt.Sprintf("%s (%d)%s", stem, i, ext)
		}
		candidate := filepath.Join(directory, candidateName)
		_, inUse := reserved[candidate]
		_, statErr := os.Stat(candidate)
		if !inUse && errors.Is(statErr, os.ErrNotExist) {
			return candidate, nil
		}
		if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
			return "", fmt.Errorf("check destination %q: %w", candidate, statErr)
		}
	}
}
