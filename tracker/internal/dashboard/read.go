package dashboard

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/meluhhan/clauker/tracker/internal/rows"
)

// input is every stored row the dashboard needs, deduplicated.
type input struct {
	events  []rows.Event
	metrics []rows.Metric
	alerts  []rows.SecretBlocked
	// skipped counts lines that could not be read, such as a torn last line.
	skipped int
}

// readAll loads the events, metrics and alerts files dated since or later.
// A missing table directory is fine: it just has no rows yet.
func readAll(dataDir string, since time.Time) (input, error) {
	var in input
	// Files are named by UTC day; reading one extra day covers the IST
	// offset at the window's start.
	from := since.AddDate(0, 0, -1).Format(time.DateOnly)

	seen := map[string]bool{}
	keep := func(key string) bool {
		if key == "" || seen[key] {
			return false
		}
		seen[key] = true
		return true
	}

	err := eachLine(dataDir, "events", from, &in.skipped, func(line []byte) error {
		var e rows.Event
		if err := json.Unmarshal(line, &e); err != nil {
			return err
		}
		if keep(e.DedupeKey) {
			in.events = append(in.events, e)
		}
		return nil
	})
	if err != nil {
		return in, err
	}
	err = eachLine(dataDir, "metrics", from, &in.skipped, func(line []byte) error {
		var m rows.Metric
		if err := json.Unmarshal(line, &m); err != nil {
			return err
		}
		if keep(m.DedupeKey) {
			in.metrics = append(in.metrics, m)
		}
		return nil
	})
	if err != nil {
		return in, err
	}
	err = eachLine(dataDir, "alerts", from, &in.skipped, func(line []byte) error {
		var a rows.SecretBlocked
		if err := json.Unmarshal(line, &a); err != nil {
			return err
		}
		if keep(a.DedupeKey) {
			in.alerts = append(in.alerts, a)
		}
		return nil
	})
	return in, err
}

// maxLine caps one stored row; anything longer is skipped, not loaded.
const maxLine = 4 << 20

// eachLine calls fn for every line of the table's daily files named from
// or later, oldest first. Lines fn rejects are counted in skipped.
func eachLine(dataDir, table, from string, skipped *int, fn func([]byte) error) error {
	names, err := filepath.Glob(filepath.Join(dataDir, table, "*.ndjson"))
	if err != nil {
		return fmt.Errorf("dashboard: %w", err)
	}
	sort.Strings(names)
	for _, name := range names {
		day := strings.TrimSuffix(filepath.Base(name), ".ndjson")
		if day < from {
			continue
		}
		if err := readFile(name, skipped, fn); err != nil {
			return err
		}
	}
	return nil
}

func readFile(name string, skipped *int, fn func([]byte) error) error {
	f, err := os.Open(name)
	if err != nil {
		return fmt.Errorf("dashboard: %w", err)
	}
	defer f.Close()
	r := bufio.NewReader(f)
	for {
		line, err := readLine(r)
		if len(line) > 0 {
			if fnErr := fn(line); fnErr != nil {
				*skipped++
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if errors.Is(err, errLongLine) {
			*skipped++
			continue
		}
		if err != nil {
			return fmt.Errorf("dashboard: read %s: %w", name, err)
		}
	}
}

var errLongLine = errors.New("line too long")

// readLine returns the next line without its newline. A line longer than
// maxLine is consumed and reported as errLongLine.
func readLine(r *bufio.Reader) ([]byte, error) {
	var buf []byte
	for {
		chunk, err := r.ReadSlice('\n')
		if len(buf)+len(chunk) > maxLine {
			for errors.Is(err, bufio.ErrBufferFull) {
				_, err = r.ReadSlice('\n')
			}
			if err != nil && !errors.Is(err, io.EOF) {
				return nil, err
			}
			return nil, errLongLine
		}
		buf = append(buf, chunk...)
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		return bytes.TrimSpace(buf), err
	}
}
