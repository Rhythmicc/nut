package download

import (
	"sync"
	"time"
)

type Status string

const (
	StatusQueued      Status = "queued"
	StatusProbing     Status = "probing"
	StatusDownloading Status = "downloading"
	StatusComplete    Status = "complete"
	StatusFailed      Status = "failed"
	StatusCancelled   Status = "cancelled"
)

type Snapshot struct {
	ID          int       `json:"id"`
	URL         string    `json:"url"`
	Destination string    `json:"destination"`
	Status      Status    `json:"status"`
	Downloaded  int64     `json:"downloaded_bytes"`
	Total       int64     `json:"total_bytes,omitempty"`
	Speed       float64   `json:"bytes_per_second"`
	Connections int       `json:"connections"`
	Error       string    `json:"error,omitempty"`
	StartedAt   time.Time `json:"started_at,omitempty"`
	FinishedAt  time.Time `json:"finished_at,omitempty"`
}

type Task struct {
	mu       sync.RWMutex
	snapshot Snapshot
}

func newTask(id int, rawURL, destination string) *Task {
	return &Task{snapshot: Snapshot{
		ID:          id,
		URL:         rawURL,
		Destination: destination,
		Status:      StatusQueued,
	}}
}

func (t *Task) Snapshot() Snapshot {
	t.mu.RLock()
	defer t.mu.RUnlock()
	s := t.snapshot
	if !s.StartedAt.IsZero() {
		end := time.Now()
		if !s.FinishedAt.IsZero() {
			end = s.FinishedAt
		}
		seconds := end.Sub(s.StartedAt).Seconds()
		if seconds > 0 {
			s.Speed = float64(s.Downloaded) / seconds
		}
	}
	return s
}

func (t *Task) start(status Status) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.snapshot.Status = status
	if t.snapshot.StartedAt.IsZero() {
		t.snapshot.StartedAt = time.Now()
	}
}

func (t *Task) setStatus(status Status) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.snapshot.Status = status
}

func (t *Task) setTotal(total int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.snapshot.Total = total
}

func (t *Task) setConnections(connections int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.snapshot.Connections = connections
}

func (t *Task) addDownloaded(n int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.snapshot.Downloaded += n
}

func (t *Task) finish(status Status, err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.snapshot.Status = status
	t.snapshot.FinishedAt = time.Now()
	if err != nil {
		t.snapshot.Error = err.Error()
	}
}
