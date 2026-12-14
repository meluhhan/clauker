package logfile

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func write(t *testing.T, w *Writer, s string) {
	t.Helper()
	if _, err := w.Write([]byte(s)); err != nil {
		t.Fatal(err)
	}
}

func TestRotatesWhenLimitWouldBeExceeded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "logs", "tracker.log")
	w, err := Open(path, 10)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	write(t, w, "aaaa\n") // 5 bytes
	write(t, w, "bbbb\n") // 10 bytes: exactly at the limit, no rotation
	write(t, w, "cccc\n") // would be 15: rotate first
	write(t, w, "dddd\n")
	write(t, w, "eeee\n") // rotate again; the first backup is replaced

	if got, want := readFile(t, path), "eeee\n"; got != want {
		t.Errorf("current file = %q, want %q", got, want)
	}
	if got, want := readFile(t, path+".1"), "cccc\ndddd\n"; got != want {
		t.Errorf("backup = %q, want %q", got, want)
	}
	if _, err := os.Stat(path + ".2"); !os.IsNotExist(err) {
		t.Errorf("unexpected second backup: %v", err)
	}
}

func TestOversizedLineIsWrittenWhole(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tracker.log")
	w, err := Open(path, 4)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	write(t, w, "a line longer than the limit\n")
	if got := readFile(t, path); got != "a line longer than the limit\n" {
		t.Errorf("file = %q", got)
	}
}

func TestExistingSizeCountsAfterRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tracker.log")
	if err := os.WriteFile(path, []byte("12345678\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	w, err := Open(path, 10)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	write(t, w, "new\n")
	if got := readFile(t, path+".1"); got != "12345678\n" {
		t.Errorf("backup = %q, want the pre-existing content", got)
	}
	if got := readFile(t, path); got != "new\n" {
		t.Errorf("current = %q, want %q", got, "new\n")
	}
}

func TestFileIsOwnerOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tracker.log")
	if err := os.WriteFile(path, nil, 0o644); err != nil { // as launchd would leave it
		t.Fatal(err)
	}
	w, err := Open(path, 100)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("mode = %04o, want 0600", perm)
	}
}

func TestRejectsNonPositiveLimit(t *testing.T) {
	if _, err := Open(filepath.Join(t.TempDir(), "x.log"), 0); err == nil {
		t.Error("Open with limit 0 succeeded")
	}
}

func TestConcurrentWritesKeepLinesWhole(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tracker.log")
	w, err := Open(path, 1<<10)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Go(func() {
			for i := range 200 {
				fmt.Fprintf(w, "writer-%d line-%03d\n", g, i)
			}
		})
	}
	wg.Wait()
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{path, path + ".1"} {
		for _, line := range strings.Split(strings.TrimSuffix(readFile(t, p), "\n"), "\n") {
			if !strings.HasPrefix(line, "writer-") || !strings.Contains(line, " line-") {
				t.Fatalf("%s has a broken line %q", filepath.Base(p), line)
			}
		}
	}
}
