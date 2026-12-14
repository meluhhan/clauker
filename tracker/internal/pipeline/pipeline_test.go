package pipeline

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	collogs "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	colmetrics "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	commonv1 "go.opentelemetry.io/proto/otlp/common/v1"
	logsv1 "go.opentelemetry.io/proto/otlp/logs/v1"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/meluhhan/clauker/tracker/internal/fixture"
	"github.com/meluhhan/clauker/tracker/internal/receiver"
	"github.com/meluhhan/clauker/tracker/internal/store"
)

const token = "test-token"

var receivedAt = time.Date(2026, 12, 11, 10, 16, 30, 0, time.UTC)

// TestEndToEndRealExport sends the real (sanitized) Claude Code exports
// through HTTP, flattening and storage, twice, as a retry would.
func TestEndToEndRealExport(t *testing.T) {
	dataDir, captureDir := t.TempDir(), t.TempDir()
	handler := newHandler(t, dataDir, captureDir)

	metrics := &colmetrics.ExportMetricsServiceRequest{}
	logs := &collogs.ExportLogsServiceRequest{}
	loadJSON(t, "../rows/testdata/claude_code_metrics.json", metrics)
	loadJSON(t, "../rows/testdata/claude_code_logs.json", logs)

	for range 2 { // the second round simulates exporter retries
		post(t, handler, "/v1/metrics", metrics, http.StatusOK)
		post(t, handler, "/v1/logs", logs, http.StatusOK)
	}

	metricRows := readLines(t, filepath.Join(dataDir, MetricsTable, "2026-12-11.ndjson"))
	eventRows := readLines(t, filepath.Join(dataDir, EventsTable, "2026-12-11.ndjson"))

	// Retries are stored again but carry identical dedupe keys, so a
	// query that deduplicates counts each reading once.
	if got := distinct(metricRows, "dedupe_key"); got*2 != len(metricRows) {
		t.Errorf("metrics: %d rows, %d distinct keys; want every row exactly twice", len(metricRows), got)
	}
	if got := distinct(eventRows, "dedupe_key"); got*2 != len(eventRows) || got != 8 {
		t.Errorf("events: %d rows, %d distinct keys; want 8 distinct, each twice", len(eventRows), got)
	}

	var costMicros float64
	seen := map[string]bool{}
	for _, row := range eventRows {
		key := row["dedupe_key"].(string)
		if row["name"] == "api_request" && !seen[key] {
			costMicros += row["cost_micros"].(float64)
		}
		seen[key] = true
	}
	if costMicros <= 0 {
		t.Errorf("deduplicated api_request cost = %v micros, want > 0", costMicros)
	}

	raw, err := os.ReadFile(filepath.Join(dataDir, EventsTable, "2026-12-11.ndjson"))
	if err != nil {
		t.Fatal(err)
	}
	for _, banned := range []string{"REDACTED", `"prompt"`, `"response"`} {
		if bytes.Contains(raw, []byte(banned)) {
			t.Errorf("stored events contain %s", banned)
		}
	}

	captured, err := filepath.Glob(filepath.Join(captureDir, "*.raw.pb"))
	if err != nil || len(captured) != 4 {
		t.Errorf("captured %d raw fixtures (err %v), want 4", len(captured), err)
	}
}

func TestEndToEndRejectsMissingToken(t *testing.T) {
	dataDir := t.TempDir()
	handler := newHandler(t, dataDir, "")

	body, err := proto.Marshal(&colmetrics.ExportMetricsServiceRequest{})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/metrics", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/x-protobuf")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
	if entries, _ := os.ReadDir(dataDir); len(entries) != 0 {
		t.Errorf("data directory has %d entries, want none", len(entries))
	}
}

func TestEndToEndAsksForRetryWhenDiskIsLow(t *testing.T) {
	dataDir := t.TempDir()
	// Require more free space than any disk has, so every write is refused.
	s, err := store.Open(dataDir, 1<<62)
	if err != nil {
		t.Fatal(err)
	}
	handler := receiver.NewHandler(NewTracker(s, nil, quietLogger()), receiver.Config{
		Token:  token,
		Logger: quietLogger(),
		Now:    func() time.Time { return receivedAt },
	})
	logs := &collogs.ExportLogsServiceRequest{}
	loadJSON(t, "../rows/testdata/claude_code_logs.json", logs)

	post(t, handler, "/v1/logs", logs, http.StatusServiceUnavailable)
}

func newHandler(t *testing.T, dataDir, captureDir string) http.Handler {
	t.Helper()
	s, err := store.Open(dataDir, 0)
	if err != nil {
		t.Fatal(err)
	}
	var capture *fixture.Store
	if captureDir != "" {
		if capture, err = fixture.NewStore(captureDir); err != nil {
			t.Fatal(err)
		}
	}
	return receiver.NewHandler(NewTracker(s, capture, quietLogger()), receiver.Config{
		Token:  token,
		Logger: quietLogger(),
		Now:    func() time.Time { return receivedAt },
	})
}

func post(t *testing.T, h http.Handler, path string, m proto.Message, wantStatus int) {
	t.Helper()
	body, err := proto.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/x-protobuf")
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != wantStatus {
		t.Fatalf("POST %s status = %d, want %d; body %q", path, rec.Code, wantStatus, rec.Body)
	}
}

func loadJSON(t *testing.T, path string, m proto.Message) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := protojson.Unmarshal(data, m); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
}

func readLines(t *testing.T, path string) []map[string]any {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	var out []map[string]any
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for sc.Scan() {
		var row map[string]any
		if err := json.Unmarshal(sc.Bytes(), &row); err != nil {
			t.Fatalf("invalid line in %s: %v", path, err)
		}
		if row["schema_version"] != float64(1) {
			t.Errorf("row schema_version = %v, want 1", row["schema_version"])
		}
		out = append(out, row)
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func distinct(rows []map[string]any, field string) int {
	seen := map[string]bool{}
	for _, r := range rows {
		seen[strings.TrimSpace(r[field].(string))] = true
	}
	return len(seen)
}

func quietLogger() *slog.Logger { return slog.New(slog.DiscardHandler) }

// fakeNotifier records messages sent to it.
type fakeNotifier struct {
	mu   sync.Mutex
	msgs []string
}

func (n *fakeNotifier) Notify(_ context.Context, text string) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.msgs = append(n.msgs, text)
	return nil
}

// TestSecretAlertNamesTheSessionOwner checks that an alert from a session
// the tracker has seen telemetry for is stored and notified with the
// person's email, and that an unseen session is stored as unknown.
func TestSecretAlertNamesTheSessionOwner(t *testing.T) {
	dataDir := t.TempDir()
	s, err := store.Open(dataDir, 0)
	if err != nil {
		t.Fatal(err)
	}
	tracker := NewTracker(s, nil, quietLogger())
	notifier := &fakeNotifier{}
	tracker.Notifier = notifier
	handler := receiver.NewHandler(tracker, receiver.Config{
		Token:  token,
		Logger: quietLogger(),
		Now:    func() time.Time { return receivedAt },
	})

	const session = "11111111-2222-3333-4444-555555555555"
	post(t, handler, "/v1/logs", sessionEvent(session, "dev@example.com"), http.StatusOK)
	postJSON(t, handler, "/v1/alerts/secret", `{"session_id":"`+session+`","kind":"aws"}`, http.StatusNoContent)
	postJSON(t, handler, "/v1/alerts/secret", `{"session_id":"99999999-0000-0000-0000-000000000000","kind":"github"}`, http.StatusNoContent)
	tracker.Wait()

	alerts := readLines(t, filepath.Join(dataDir, AlertsTable, "2026-12-11.ndjson"))
	if len(alerts) != 2 {
		t.Fatalf("stored %d alerts, want 2", len(alerts))
	}
	if alerts[0]["user_key"] != "dev@example.com" || alerts[0]["kind"] != "aws" || alerts[0]["name"] != "secret_blocked" {
		t.Errorf("first alert = %v, want dev@example.com / aws / secret_blocked", alerts[0])
	}
	if alerts[1]["user_key"] != "unknown" || alerts[1]["kind"] != "github" {
		t.Errorf("second alert = %v, want unknown / github", alerts[1])
	}
	if len(notifier.msgs) != 2 || !strings.Contains(notifier.msgs[0], "dev@example.com") || !strings.Contains(notifier.msgs[0], "aws") {
		t.Errorf("notifications = %q, want 2 naming the user and kind", notifier.msgs)
	}
}

// sessionEvent returns a logs request with one api_request event from
// session for email.
func sessionEvent(session, email string) *collogs.ExportLogsServiceRequest {
	str := func(k, v string) *commonv1.KeyValue {
		return &commonv1.KeyValue{Key: k, Value: &commonv1.AnyValue{Value: &commonv1.AnyValue_StringValue{StringValue: v}}}
	}
	return &collogs.ExportLogsServiceRequest{ResourceLogs: []*logsv1.ResourceLogs{{
		ScopeLogs: []*logsv1.ScopeLogs{{LogRecords: []*logsv1.LogRecord{{
			TimeUnixNano: uint64(receivedAt.UnixNano()),
			Attributes: []*commonv1.KeyValue{
				str("event.name", "api_request"), str("session.id", session), str("user.email", email),
			},
		}}}},
	}}}
}

func postJSON(t *testing.T, h http.Handler, path, body string, wantStatus int) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != wantStatus {
		t.Fatalf("POST %s: status = %d, want %d; body %q", path, rec.Code, wantStatus, rec.Body.String())
	}
}
