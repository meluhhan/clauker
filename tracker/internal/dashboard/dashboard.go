// Package dashboard writes a personal usage dashboard for the person using
// this Mac: a CSV of daily numbers and a self-contained index.html that
// opens in any browser without a network connection.
//
// It is a pilot aid, kept separate so it can be removed cleanly: delete this
// package, the -dashboard-dir flag and its wiring in main.go, and the
// matching lines in deploy/macos (plist template and install.sh). Nothing
// else depends on it. It only reads the stored rows; it never changes them.
package dashboard

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"
)

// Output file names inside the dashboard directory.
const (
	csvName  = "usage-daily.csv"
	htmlName = "index.html"
)

// historyDays is how far back the dashboard reads, in IST days.
const historyDays = 90

// ist is India Standard Time, the day boundary used everywhere in reports.
var ist = time.FixedZone("IST", 5*3600+30*60)

// Build reads the rows under dataDir and writes the CSV and the HTML page
// into outDir, replacing earlier copies atomically.
func Build(dataDir, outDir string, now time.Time) error {
	since := dayOf(now).AddDate(0, 0, -(historyDays - 1))
	in, err := readAll(dataDir, since)
	if err != nil {
		return err
	}
	sum := summarize(in, now)
	if err := os.MkdirAll(outDir, 0o700); err != nil {
		return fmt.Errorf("dashboard dir: %w", err)
	}
	csvData, err := renderCSV(sum)
	if err != nil {
		return err
	}
	htmlData, err := renderHTML(sum)
	if err != nil {
		return err
	}
	if err := writeAtomic(filepath.Join(outDir, csvName), csvData); err != nil {
		return err
	}
	return writeAtomic(filepath.Join(outDir, htmlName), htmlData)
}

// Run builds the dashboard now and then every interval until ctx is done.
// Failures are logged, never fatal: the tracker keeps receiving data.
func Run(ctx context.Context, logger *slog.Logger, dataDir, outDir string, every time.Duration) {
	build := func() {
		if err := Build(dataDir, outDir, time.Now()); err != nil {
			logger.Warn("dashboard not updated", "err", err)
			return
		}
		logger.Debug("dashboard updated", "dir", outDir)
	}
	build()
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			build()
		}
	}
}

// writeAtomic replaces path with data so a browser never sees a half file.
// The files hold the user's email, so only the user may read them.
func writeAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return fmt.Errorf("dashboard: %w", err)
	}
	defer os.Remove(tmp.Name()) // no-op once renamed
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("dashboard: write %s: %w", path, err)
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("dashboard: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("dashboard: %w", err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("dashboard: %w", err)
	}
	return nil
}

// dayOf returns the start of t's IST day.
func dayOf(t time.Time) time.Time {
	y, m, d := t.In(ist).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, ist)
}
