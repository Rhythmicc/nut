package download

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
)

type Downloader struct {
	Client           *http.Client
	Connections      int
	SegmentThreshold int64
}

type rangeSupport struct {
	supported bool
	total     int64
}

func (d Downloader) Download(ctx context.Context, task *Task) (err error) {
	task.start(StatusProbing)
	support, err := d.probeRange(ctx, task.snapshot.URL)
	if err != nil {
		task.finish(statusForError(err), err)
		return err
	}
	if support.total > 0 {
		task.setTotal(support.total)
	}

	temporary := task.snapshot.Destination + ".nut.part"
	defer func() {
		if err != nil {
			_ = os.Remove(temporary)
		}
	}()

	task.setStatus(StatusDownloading)
	if support.supported && support.total >= d.SegmentThreshold && d.Connections > 1 {
		err = d.segmented(ctx, task, temporary, support.total)
	} else {
		err = d.streaming(ctx, task, temporary)
	}
	if err != nil {
		task.finish(statusForError(err), err)
		return err
	}
	if err = os.Rename(temporary, task.snapshot.Destination); err != nil {
		err = fmt.Errorf("finalize file: %w", err)
		task.finish(StatusFailed, err)
		return err
	}
	task.finish(StatusComplete, nil)
	return nil
}

func (d Downloader) probeRange(ctx context.Context, rawURL string) (rangeSupport, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return rangeSupport{}, err
	}
	req.Header.Set("Range", "bytes=0-0")
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := d.Client.Do(req)
	if err != nil {
		return rangeSupport{}, fmt.Errorf("probe server: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusPartialContent {
		total, ok := parseContentRange(resp.Header.Get("Content-Range"), 0, 0)
		if ok {
			return rangeSupport{supported: true, total: total}, nil
		}
	}
	if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable && resp.Header.Get("Content-Range") == "bytes */0" {
		return rangeSupport{}, nil
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return rangeSupport{supported: false, total: resp.ContentLength}, nil
	}
	return rangeSupport{}, fmt.Errorf("server returned %s", resp.Status)
}

func (d Downloader) streaming(ctx context.Context, task *Task, temporary string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, task.snapshot.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := d.Client.Do(req)
	if err != nil {
		return fmt.Errorf("download: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("server returned %s", resp.Status)
	}
	if resp.ContentLength > 0 {
		task.setTotal(resp.ContentLength)
	}
	task.setConnections(1)

	file, err := os.Create(temporary)
	if err != nil {
		return fmt.Errorf("create temporary file: %w", err)
	}
	defer file.Close()
	_, err = io.Copy(file, &progressReader{reader: resp.Body, task: task})
	if err != nil {
		return fmt.Errorf("write file: %w", err)
	}
	return file.Sync()
}

func (d Downloader) segmented(ctx context.Context, task *Task, temporary string, total int64) error {
	connections := d.Connections
	if int64(connections) > total {
		connections = int(total)
	}
	task.setConnections(connections)
	file, err := os.OpenFile(temporary, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("create temporary file: %w", err)
	}
	defer file.Close()
	if err := file.Truncate(total); err != nil {
		return fmt.Errorf("allocate output file: %w", err)
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	chunk := (total + int64(connections) - 1) / int64(connections)
	var wg sync.WaitGroup
	var firstErr error
	var errOnce sync.Once
	for i := 0; i < connections; i++ {
		start := int64(i) * chunk
		end := start + chunk - 1
		if end >= total {
			end = total - 1
		}
		if start > end {
			continue
		}
		wg.Add(1)
		go func(start, end int64) {
			defer wg.Done()
			if err := d.downloadRange(ctx, task, file, start, end, total); err != nil {
				errOnce.Do(func() {
					firstErr = err
					cancel()
				})
			}
		}(start, end)
	}
	wg.Wait()
	if firstErr != nil {
		return firstErr
	}
	return file.Sync()
}

func (d Downloader) downloadRange(ctx context.Context, task *Task, file *os.File, start, end, total int64) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, task.snapshot.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := d.Client.Do(req)
	if err != nil {
		return fmt.Errorf("range %d-%d: %w", start, end, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent {
		return fmt.Errorf("range %d-%d: expected 206, got %s", start, end, resp.Status)
	}
	responseTotal, ok := parseContentRange(resp.Header.Get("Content-Range"), start, end)
	if !ok || responseTotal != total {
		return fmt.Errorf("range %d-%d: invalid Content-Range %q", start, end, resp.Header.Get("Content-Range"))
	}
	writer := io.NewOffsetWriter(file, start)
	written, err := io.CopyN(writer, &progressReader{reader: resp.Body, task: task}, end-start+1)
	if err != nil {
		return fmt.Errorf("range %d-%d: %w", start, end, err)
	}
	if written != end-start+1 {
		return fmt.Errorf("range %d-%d: short response", start, end)
	}
	return nil
}

func parseContentRange(header string, expectedStart, expectedEnd int64) (int64, bool) {
	if !strings.HasPrefix(header, "bytes ") {
		return 0, false
	}
	parts := strings.Split(strings.TrimPrefix(header, "bytes "), "/")
	if len(parts) != 2 {
		return 0, false
	}
	bounds := strings.Split(parts[0], "-")
	if len(bounds) != 2 {
		return 0, false
	}
	start, errStart := strconv.ParseInt(bounds[0], 10, 64)
	end, errEnd := strconv.ParseInt(bounds[1], 10, 64)
	total, errTotal := strconv.ParseInt(parts[1], 10, 64)
	if errStart != nil || errEnd != nil || errTotal != nil || total <= 0 {
		return 0, false
	}
	return total, start == expectedStart && end == expectedEnd && end < total
}

type progressReader struct {
	reader io.Reader
	task   *Task
}

func (r *progressReader) Read(buffer []byte) (int, error) {
	n, err := r.reader.Read(buffer)
	if n > 0 {
		r.task.addDownloaded(int64(n))
	}
	return n, err
}

func statusForError(err error) Status {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return StatusCancelled
	}
	return StatusFailed
}
