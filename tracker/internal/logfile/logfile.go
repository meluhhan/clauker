// Package logfile provides a size-capped log file for a long-running
// process: when the file would grow past its limit it is renamed to
// <path>.1 (replacing any older one) and a fresh file is started, so disk
// use never exceeds about twice the limit.
package logfile

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Writer appends to a log file and rotates it by size. It is safe for
// concurrent use.
type Writer struct {
	mu       sync.Mutex
	path     string
	maxBytes int64
	f        *os.File
	size     int64
}

// Open opens (or creates) path for appending, readable only by the owner.
// maxBytes must be positive.
func Open(path string, maxBytes int64) (*Writer, error) {
	if maxBytes <= 0 {
		return nil, fmt.Errorf("logfile: maxBytes must be positive, got %d", maxBytes)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("logfile: %w", err)
	}
	w := &Writer{path: path, maxBytes: maxBytes}
	if err := w.open(); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *Writer) open() error {
	f, err := os.OpenFile(w.path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return fmt.Errorf("logfile: %w", err)
	}
	// A file created earlier by someone else (e.g. launchd) may be wider.
	if err := f.Chmod(0o600); err != nil {
		f.Close()
		return fmt.Errorf("logfile: %w", err)
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return fmt.Errorf("logfile: %w", err)
	}
	w.f, w.size = f, info.Size()
	return nil
}

// Write appends p, rotating first if p would take the file past its limit.
// A failed rotation never loses log lines: writing carries on in the
// current file and rotation is tried again on the next write.
func (w *Writer) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.size > 0 && w.size+int64(len(p)) > w.maxBytes {
		w.rotate()
	}
	n, err := w.f.Write(p)
	w.size += int64(n)
	return n, err
}

// rotate moves the current file to <path>.1 and starts a new one. If the
// rename fails, open reloads the old file and its size, so rotation is
// simply retried on the next write. If the path cannot be reopened at all,
// lines go to stderr until a later rotation succeeds.
func (w *Writer) rotate() {
	if w.f != os.Stderr {
		w.f.Close() // the descriptor is released even when Close reports an error
	}
	_ = os.Rename(w.path, w.path+".1")
	if err := w.open(); err != nil {
		w.f, w.size = os.Stderr, w.maxBytes // keeps retrying on each write
	}
}

// Close closes the underlying file.
func (w *Writer) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f == os.Stderr {
		return nil
	}
	return w.f.Close()
}
