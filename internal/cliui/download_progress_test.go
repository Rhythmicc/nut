package cliui

import (
	"testing"
	"time"

	"github.com/Rhythmicc/nut/internal/download"
)

func TestAggregateTracksFinishedAndKnownTotals(t *testing.T) {
	snapshots := []download.Snapshot{
		{Status: download.StatusComplete, Downloaded: 100, Total: 100, Speed: 20},
		{Status: download.StatusDownloading, Downloaded: 50, Total: 100, Speed: 10, StartedAt: time.Now()},
	}
	percent, downloaded, total, speed, done, count := aggregate(snapshots)
	if percent != 0.75 || downloaded != 150 || total != 200 || speed != 30 || done != 1 || count != 2 {
		t.Fatalf("unexpected aggregate: %.2f %d %d %.2f %d %d", percent, downloaded, total, speed, done, count)
	}
}
