package store

import (
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"
)

func TestPruneDeletesOnlyOldDayFiles(t *testing.T) {
	dir := t.TempDir()
	s := mustOpen(t, dir, 0)
	now := time.Date(2026, 12, 18, 23, 0, 0, 0, time.UTC)
	touch := func(rel string) {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("{}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, rel := range []string{
		"events/2026-09-18.ndjson",  // 91 days old: deleted
		"events/2026-09-19.ndjson",  // exactly 90 days: kept
		"events/2026-12-18.ndjson",  // today: kept
		"metrics/2025-01-01.ndjson", // very old: deleted
		"metrics/notes.txt",         // not a day file: kept
		"metrics/2025-01-01.json",   // wrong extension: kept
		"Weird/2025-01-01.ndjson",   // not a table directory: kept
	} {
		touch(rel)
	}

	n, err := s.Prune(now, 90)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Errorf("deleted %d files, want 2", n)
	}
	var left []string
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			left = append(left, rel)
		}
		return nil
	})
	sort.Strings(left)
	want := []string{"Weird/2025-01-01.ndjson", "events/2026-09-19.ndjson", "events/2026-12-18.ndjson", "metrics/2025-01-01.json", "metrics/notes.txt"}
	if len(left) != len(want) {
		t.Fatalf("left %v, want %v", left, want)
	}
	for i := range want {
		if left[i] != want[i] {
			t.Fatalf("left %v, want %v", left, want)
		}
	}

	// Appends still work after pruning.
	if err := Append(s, "events", now, []map[string]int{{"a": 1}}); err != nil {
		t.Fatal(err)
	}
}

func TestPruneZeroKeepsEverything(t *testing.T) {
	dir := t.TempDir()
	s := mustOpen(t, dir, 0)
	p := filepath.Join(dir, "events", "2000-01-01.ndjson")
	os.MkdirAll(filepath.Dir(p), 0o700)
	os.WriteFile(p, []byte("{}\n"), 0o600)
	if n, err := s.Prune(time.Now(), 0); err != nil || n != 0 {
		t.Fatalf("Prune(0) = %d, %v", n, err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatal("file was deleted with keepDays 0")
	}
}
