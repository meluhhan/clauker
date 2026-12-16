// Package pipeline connects the receiver to storage: it flattens each
// decoded request into rows and stores them durably.
package pipeline

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	collogs "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	colmetrics "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/meluhhan/clauker/tracker/internal/fixture"
	"github.com/meluhhan/clauker/tracker/internal/receiver"
	"github.com/meluhhan/clauker/tracker/internal/rows"
	"github.com/meluhhan/clauker/tracker/internal/store"
)

// Table names in the store.
const (
	MetricsTable = "metrics"
	EventsTable  = "events"
	AlertsTable  = "alerts"
	WorkTable    = "work"
)

// maxSessions bounds the session-to-person map. When full it starts over;
// the report can still match older sessions from stored events.
const maxSessions = 10_000

// Notifier delivers an alert message, for example to a chat webhook.
type Notifier interface {
	Notify(ctx context.Context, text string) error
}

// Tracker is a receiver.Sink and receiver.AlertSink that flattens requests
// and stores the rows.
type Tracker struct {
	store  *store.Store
	logger *slog.Logger
	// capture, if set, also keeps each raw request as a fixture. Failure
	// to capture is logged but never fails the request.
	capture *fixture.Store
	// Notifier, if set, is told about every blocked secret. Delivery runs
	// in the background and never fails the request.
	Notifier Notifier

	mu       sync.Mutex
	sessions map[string]string // session id -> user key, from telemetry
	notifies sync.WaitGroup
}

var (
	_ receiver.Sink      = (*Tracker)(nil)
	_ receiver.AlertSink = (*Tracker)(nil)
	_ receiver.WorkSink  = (*Tracker)(nil)
)

// NewTracker returns a Tracker writing to s. capture may be nil.
func NewTracker(s *store.Store, capture *fixture.Store, logger *slog.Logger) *Tracker {
	if logger == nil {
		logger = slog.Default()
	}
	return &Tracker{store: s, capture: capture, logger: logger, sessions: map[string]string{}}
}

// Accept flattens req and stores its rows. It returns an error only when
// the rows are not safely stored, so the client knows to retry.
func (t *Tracker) Accept(_ context.Context, req receiver.Request) error {
	var stats rows.Stats
	var err error
	switch msg := req.Message.(type) {
	case *colmetrics.ExportMetricsServiceRequest:
		var out []rows.Metric
		out, stats = rows.FlattenMetrics(msg, req.ReceivedAt)
		err = store.Append(t.store, MetricsTable, req.ReceivedAt, out)
		for i := range out {
			t.rememberSession(out[i].Identity)
		}
	case *collogs.ExportLogsServiceRequest:
		var out []rows.Event
		out, stats = rows.FlattenLogs(msg, req.ReceivedAt)
		err = store.Append(t.store, EventsTable, req.ReceivedAt, out)
		for i := range out {
			t.rememberSession(out[i].Identity)
		}
	default:
		return fmt.Errorf("unsupported message type %T", req.Message)
	}
	if err != nil {
		return fmt.Errorf("store %s rows: %w", req.Signal, err)
	}

	t.report(req.Signal, stats)
	t.keepFixture(req)
	return nil
}

// AcceptAlert stores a blocked-secret alert, logs it and, if a Notifier is
// set, sends it on. It returns an error only when the alert is not stored.
func (t *Tracker) AcceptAlert(_ context.Context, alert receiver.SecretAlert) error {
	user := t.sessionUser(alert.SessionID)
	row := rows.NewSecretBlocked(alert.SessionID, alert.Kind, user, alert.ReceivedAt)
	if err := store.Append(t.store, AlertsTable, alert.ReceivedAt, []rows.SecretBlocked{row}); err != nil {
		return fmt.Errorf("store alert: %w", err)
	}
	t.logger.Warn("secret blocked", "kind", row.Kind, "user", row.UserKey, "session", row.SessionID)

	if t.Notifier != nil {
		text := fmt.Sprintf("Claude Code blocked a prompt containing a %s key. User: %s, session %s. "+
			"The key was not sent to Claude; ask them to rotate it.", row.Kind, row.UserKey, shortID(row.SessionID))
		t.notifies.Go(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if err := t.Notifier.Notify(ctx, text); err != nil {
				t.logger.Warn("alert notification failed", "err", err)
			}
		})
	}
	return nil
}

// AcceptWork stores a laptop's report of its person's own git activity.
func (t *Tracker) AcceptWork(_ context.Context, r receiver.WorkReport) error {
	row := rows.WorkReport{SchemaVersion: rows.SchemaVersion, ReceivedAt: r.ReceivedAt, UserKey: r.Person, Work: r.Work}
	if err := store.Append(t.store, WorkTable, r.ReceivedAt, []rows.WorkReport{row}); err != nil {
		return fmt.Errorf("store work: %w", err)
	}
	return nil
}

// Wait blocks until background alert notifications have finished.
func (t *Tracker) Wait() { t.notifies.Wait() }

// rememberSession records which person a session belongs to, so a later
// alert from that session can name them.
func (t *Tracker) rememberSession(id rows.Identity) {
	if id.SessionID == "" || id.UserKey == "" || id.UserKey == "unknown" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, ok := t.sessions[id.SessionID]; !ok && len(t.sessions) >= maxSessions {
		clear(t.sessions)
	}
	t.sessions[id.SessionID] = id.UserKey
}

// sessionUser returns the person a session belongs to, or "" if unknown.
func (t *Tracker) sessionUser(sessionID string) string {
	if sessionID == "" {
		return ""
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.sessions[sessionID]
}

// shortID shortens a session id for display.
func shortID(id string) string {
	if id == "" {
		return "unknown"
	}
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

// report logs flattening results. Anything unknown or rejected is a warning:
// it means Claude Code changed or sent bad data, and needs a look.
func (t *Tracker) report(signal string, stats rows.Stats) {
	log := t.logger.With("signal", signal, "kept", stats.Kept)
	if len(stats.Unknown) > 0 || len(stats.UnknownAttributes) > 0 || stats.Rejected > 0 || stats.Oversized > 0 {
		log.Warn("flattened with surprises",
			"unknown", stats.Unknown,
			"unknown_attributes", stats.UnknownAttributes,
			"rejected", stats.Rejected,
			"oversized", stats.Oversized)
		return
	}
	log.Debug("flattened", "ignored", stats.Ignored)
}

func (t *Tracker) keepFixture(req receiver.Request) {
	if t.capture == nil {
		return
	}
	decoded, err := protojson.MarshalOptions{Multiline: true, Indent: "  "}.Marshal(req.Message)
	if err == nil {
		_, err = t.capture.Save(fixture.Record{
			Signal:     req.Signal,
			Format:     req.Format,
			Raw:        req.Raw,
			Decoded:    decoded,
			ReceivedAt: req.ReceivedAt,
		})
	}
	if err != nil {
		t.logger.Warn("capture fixture", "signal", req.Signal, "err", err)
	}
}
