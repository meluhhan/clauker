package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

// dayFile matches a data file's name: its UTC day.
var dayFile = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})\.ndjson$`)

// Prune deletes data files whose UTC day is more than keepDays before
// now's UTC day, and returns how many it deleted. Only files named
// YYYY-MM-DD.ndjson directly inside a table directory are touched; any
// other file is left alone. keepDays of 0 or less keeps everything.
func (s *Store) Prune(now time.Time, keepDays int) (int, error) {
	if keepDays <= 0 {
		return 0, nil
	}
	cutoff := now.UTC().Truncate(24*time.Hour).AddDate(0, 0, -keepDays)

	s.mu.Lock() // never delete while a batch is being written
	defer s.mu.Unlock()

	tables, err := os.ReadDir(s.dir)
	if err != nil {
		return 0, fmt.Errorf("read data directory: %w", err)
	}
	deleted := 0
	var errs []error
	for _, t := range tables {
		if !t.IsDir() || !tableName.MatchString(t.Name()) {
			continue
		}
		dir := filepath.Join(s.dir, t.Name())
		files, err := os.ReadDir(dir)
		if err != nil {
			errs = append(errs, fmt.Errorf("read %s: %w", t.Name(), err))
			continue
		}
		removed := false
		for _, f := range files {
			m := dayFile.FindStringSubmatch(f.Name())
			if m == nil || !f.Type().IsRegular() {
				continue
			}
			day, err := time.Parse(time.DateOnly, m[1])
			if err != nil || !day.Before(cutoff) {
				continue
			}
			if err := os.Remove(filepath.Join(dir, f.Name())); err != nil && !errors.Is(err, fs.ErrNotExist) {
				errs = append(errs, fmt.Errorf("delete %s/%s: %w", t.Name(), f.Name(), err))
				continue
			}
			deleted++
			removed = true
		}
		if removed {
			errs = append(errs, syncDir(dir))
		}
	}
	return deleted, errors.Join(errs...)
}
