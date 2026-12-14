package receiver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"time"
)

// secretAlertPath is where the key-guard hook reports a blocked prompt.
const secretAlertPath = "/v1/alerts/secret"

// maxAlertBytes caps an alert body. A valid one is under 200 bytes.
const maxAlertBytes = 1 << 10

// SecretKinds are the key kinds the key-guard hook reports.
var SecretKinds = map[string]bool{
	"anthropic":   true,
	"openai":      true,
	"aws":         true,
	"github":      true,
	"slack":       true,
	"google":      true,
	"private_key": true,
}

// sessionIDPattern matches a Claude Code session id (a UUID). Empty is
// allowed: the alert is still worth keeping without one.
var sessionIDPattern = regexp.MustCompile(`^[A-Za-z0-9-]{0,128}$`)

// SecretAlert says the key-guard hook blocked a prompt. It never holds the
// key or the prompt, only which kind of key it was.
type SecretAlert struct {
	SessionID  string
	Kind       string
	ReceivedAt time.Time
}

// AlertSink receives secret alerts. As with Sink, AcceptAlert must only
// succeed once the alert is safely stored.
type AlertSink interface {
	AcceptAlert(ctx context.Context, alert SecretAlert) error
}

// alertHandler serves POST /v1/alerts/secret.
type alertHandler struct {
	sink AlertSink
	cfg  Config
	auth bearerAuth
}

func (h *alertHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	log := h.cfg.Logger.With("signal", "alert")

	if !h.auth.allows(r) {
		log.Warn("rejected request", "status", http.StatusUnauthorized, "remote", r.RemoteAddr)
		http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
		return
	}

	alert, err := h.decode(w, r)
	if err != nil {
		status := statusFor(err)
		log.Warn("rejected request", "status", status, "err", err)
		http.Error(w, http.StatusText(status), status)
		return
	}

	if err := h.sink.AcceptAlert(r.Context(), alert); err != nil {
		log.Error("store alert", "err", err)
		w.Header().Set("Retry-After", retryAfterSeconds)
		http.Error(w, http.StatusText(http.StatusServiceUnavailable), http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// decode reads one alert. The body must be a small JSON object with exactly
// the known fields, so nothing else can be smuggled into storage.
func (h *alertHandler) decode(w http.ResponseWriter, r *http.Request) (SecretAlert, error) {
	f, err := parseFormat(r.Header.Get("Content-Type"))
	if err != nil || f.extension() != "json" {
		return SecretAlert{}, &requestError{status: http.StatusUnsupportedMediaType, err: errors.New("alert must be application/json")}
	}
	if enc := r.Header.Get("Content-Encoding"); enc != "" && enc != "identity" {
		return SecretAlert{}, &requestError{status: http.StatusUnsupportedMediaType, err: fmt.Errorf("unsupported content encoding %q", enc)}
	}

	var body struct {
		SessionID string `json:"session_id"`
		Kind      string `json:"kind"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxAlertBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		return SecretAlert{}, bodyError(err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return SecretAlert{}, &requestError{status: http.StatusBadRequest, err: errors.New("trailing data after alert")}
	}
	if !SecretKinds[body.Kind] {
		return SecretAlert{}, &requestError{status: http.StatusBadRequest, err: fmt.Errorf("unknown kind %q", body.Kind)}
	}
	if !sessionIDPattern.MatchString(body.SessionID) {
		return SecretAlert{}, &requestError{status: http.StatusBadRequest, err: errors.New("invalid session_id")}
	}
	return SecretAlert{SessionID: body.SessionID, Kind: body.Kind, ReceivedAt: h.cfg.Now().UTC()}, nil
}
