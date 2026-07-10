// Package cliui renders lightweight, non-interactive terminal status for
// explicit commands. It deliberately does not enter the alternate screen.
package cliui

import (
	"context"
	"fmt"
	"io"
	"time"

	"charm.land/bubbles/v2/progress"
	"charm.land/lipgloss/v2"

	"github.com/Rhythmicc/nut/internal/download"
)

var summaryStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#A8A8A8"))

// RunDownloads starts a manager and redraws one compact status line until all
// tasks finish. It uses Bubbles' progress renderer without starting Bubble Tea
// or switching to an alternate terminal screen.
func RunDownloads(ctx context.Context, manager *download.Manager, writer io.Writer) error {
	bar := progress.New(progress.WithDefaultBlend())
	bar.SetWidth(36)
	completed := make(chan error, 1)
	go func() { completed <- manager.Run(ctx) }()

	ticker := time.NewTicker(120 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case err := <-completed:
			snapshots := manager.Snapshots()
			percent, downloaded, total, speed, done, count := aggregate(snapshots)
			_ = percent
			_ = speed
			status := fmt.Sprintf("%d/%d complete · %s", done, count, formatBytes(downloaded))
			if total > 0 {
				status += " / " + formatBytes(total)
			}
			fmt.Fprintf(writer, "\r\033[2K%s\n", summaryStyle.Render(status))
			return err
		case <-ticker.C:
			snapshots := manager.Snapshots()
			percent, downloaded, total, speed, done, count := aggregate(snapshots)
			status := fmt.Sprintf("%d/%d · %s/s", done, count, formatBytes(int64(speed)))
			if total > 0 {
				status += " · " + formatBytes(downloaded) + " / " + formatBytes(total)
			} else {
				status += " · " + formatBytes(downloaded)
			}
			fmt.Fprintf(writer, "\r\033[2K%s  %s", bar.ViewAs(percent), summaryStyle.Render(status))
		}
	}
}

func aggregate(snapshots []download.Snapshot) (percent float64, downloaded, total int64, speed float64, done, count int) {
	count = len(snapshots)
	for _, snapshot := range snapshots {
		downloaded += snapshot.Downloaded
		total += snapshot.Total
		speed += snapshot.Speed
		if snapshot.Status == download.StatusComplete || snapshot.Status == download.StatusFailed || snapshot.Status == download.StatusCancelled {
			done++
		}
	}
	if total > 0 {
		percent = float64(downloaded) / float64(total)
	}
	if percent > 1 {
		percent = 1
	}
	return percent, downloaded, total, speed, done, count
}

func formatBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	divisor, exponent := int64(unit), 0
	for n := bytes / unit; n >= unit && exponent < 4; n /= unit {
		divisor *= unit
		exponent++
	}
	return fmt.Sprintf("%.1f %ciB", float64(bytes)/float64(divisor), "KMGTPE"[exponent])
}
