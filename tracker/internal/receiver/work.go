package receiver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// WorkPath is where a laptop sends the person's own git activity
// (claudetrack -push-work).
const WorkPath = "/v1/work"

// MaxWorkBytes caps a work report. 90 days of counts is under 20 KiB.
const MaxWorkBytes = 256 << 10

// maxWorkDays is the most days one report may hold.
const maxWorkDays = 120

var datePattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// WorkReport is one laptop's report: whose it is and the counts, kept as
// sent (checked here, read by the dashboard package).
type WorkReport struct {
	Person     string
	Work       json.RawMessage
	ReceivedAt time.Time
}

// WorkSink receives work reports. AcceptWork must only succeed once the
// report is safely stored.
type WorkSink interface {
	AcceptWork(ctx context.Context, r WorkReport) error
}

// workHandler serves POST /v1/work.
type workHandler struct {
	sink WorkSink
	cfg  Config
	auth bearerAuth
}

func (h *workHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	log := h.cfg.Logger.With("signal", "work")
	if !h.auth.allows(r) {
		log.Warn("rejected request", "status", http.StatusUnauthorized, "remote", r.RemoteAddr)
		http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
		return
	}
	rep, err := readWork(r)
	if err != nil {
		log.Warn("rejected request", "status", http.StatusBadRequest, "err", err)
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}
	rep.ReceivedAt = h.cfg.Now().UTC()
	if err := h.sink.AcceptWork(r.Context(), rep); err != nil {
		log.Error("store work", "err", err)
		w.Header().Set("Retry-After", retryAfterSeconds)
		http.Error(w, http.StatusText(http.StatusServiceUnavailable), http.StatusServiceUnavailable)
		return
	}
	log.Info("accepted work")
	w.WriteHeader(http.StatusNoContent)
}

// readWork decodes and checks a report: a person's email and, by date, only
// whole non-negative counts.
func readWork(r *http.Request) (WorkReport, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, MaxWorkBytes+1))
	if err != nil {
		return WorkReport{}, err
	}
	if len(body) > MaxWorkBytes {
		return WorkReport{}, errors.New("report too large")
	}
	var in struct {
		Person string          `json:"person"`
		Work   json.RawMessage `json:"work"`
	}
	if err := json.Unmarshal(body, &in); err != nil {
		return WorkReport{}, fmt.Errorf("decode: %w", err)
	}
	person := strings.ToLower(strings.TrimSpace(in.Person))
	at := strings.IndexByte(person, '@')
	if len(person) > 254 || at <= 0 || at == len(person)-1 || strings.ContainsAny(person, " \t\r\n/") {
		return WorkReport{}, errors.New("person is not an email address")
	}
	var work struct {
		Commits map[string]map[string]int64 `json:"commits"`
		Repos   int64                       `json:"repos"`
		Bulk    int64                       `json:"bulk_commits"`
		GitNote string                      `json:"git_note"`
		PRNote  string                      `json:"pr_note"`
	}
	if err := json.Unmarshal(in.Work, &work); err != nil {
		return WorkReport{}, fmt.Errorf("work: %w", err)
	}
	if len(work.Commits) > maxWorkDays {
		return WorkReport{}, fmt.Errorf("work: %d days, at most %d", len(work.Commits), maxWorkDays)
	}
	for date, counts := range work.Commits {
		if !datePattern.MatchString(date) {
			return WorkReport{}, fmt.Errorf("work: bad date %q", date)
		}
		for _, n := range counts {
			if n < 0 {
				return WorkReport{}, errors.New("work: negative count")
			}
		}
	}
	if work.Repos < 0 || work.Bulk < 0 || len(work.GitNote) > 200 || len(work.PRNote) > 200 {
		return WorkReport{}, errors.New("work: bad totals or notes")
	}
	return WorkReport{Person: person, Work: in.Work}, nil
}
