package receiver

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const testSession = "2a7c1e0f-5b9d-4c3e-8f61-0d2b9e4a7c15"

// fakeAlertSink is a Sink that also accepts alerts.
type fakeAlertSink struct {
	fakeSink
	alerts []SecretAlert
}

func (s *fakeAlertSink) AcceptAlert(_ context.Context, a SecretAlert) error {
	if s.err != nil {
		return s.err
	}
	s.alerts = append(s.alerts, a)
	return nil
}

func postAlert(h http.Handler, body string, mutate func(*http.Request)) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, secretAlertPath, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+testToken)
	if mutate != nil {
		mutate(req)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestAlertAccepted(t *testing.T) {
	sink := &fakeAlertSink{}
	h := newTestHandlerWithToken(sink, 0, testToken)

	rec := postAlert(h, `{"session_id":"`+testSession+`","kind":"aws"}`, nil)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204; body %q", rec.Code, rec.Body.String())
	}
	want := SecretAlert{SessionID: testSession, Kind: "aws", ReceivedAt: testTime}
	if len(sink.alerts) != 1 || sink.alerts[0] != want {
		t.Fatalf("alerts = %+v, want [%+v]", sink.alerts, want)
	}
}

func TestAlertWithoutSessionIsAccepted(t *testing.T) {
	sink := &fakeAlertSink{}
	h := newTestHandlerWithToken(sink, 0, testToken)
	if rec := postAlert(h, `{"session_id":"","kind":"private_key"}`, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", rec.Code)
	}
}

func TestAlertRejectsInvalidRequests(t *testing.T) {
	valid := `{"session_id":"` + testSession + `","kind":"github"}`
	tests := []struct {
		name   string
		body   string
		mutate func(*http.Request)
		want   int
	}{
		{"no token", valid, func(r *http.Request) { r.Header.Del("Authorization") }, http.StatusUnauthorized},
		{"wrong token", valid, func(r *http.Request) { r.Header.Set("Authorization", "Bearer nope") }, http.StatusUnauthorized},
		{"not json", valid, func(r *http.Request) { r.Header.Set("Content-Type", "application/x-protobuf") }, http.StatusUnsupportedMediaType},
		{"gzip", valid, func(r *http.Request) { r.Header.Set("Content-Encoding", "gzip") }, http.StatusUnsupportedMediaType},
		{"unknown field", `{"session_id":"x","kind":"aws","prompt":"secret text"}`, nil, http.StatusBadRequest},
		{"unknown kind", `{"session_id":"x","kind":"password"}`, nil, http.StatusBadRequest},
		{"missing kind", `{"session_id":"x"}`, nil, http.StatusBadRequest},
		{"bad session id", `{"session_id":"x y\"","kind":"aws"}`, nil, http.StatusBadRequest},
		{"trailing data", valid + `{"kind":"aws"}`, nil, http.StatusBadRequest},
		{"broken json", `{"kind":`, nil, http.StatusBadRequest},
		{"too big", `{"session_id":"` + strings.Repeat("a", 2000) + `","kind":"aws"}`, nil, http.StatusRequestEntityTooLarge},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sink := &fakeAlertSink{}
			h := newTestHandlerWithToken(sink, 0, testToken)
			if rec := postAlert(h, tc.body, tc.mutate); rec.Code != tc.want {
				t.Errorf("status = %d, want %d", rec.Code, tc.want)
			}
			if len(sink.alerts) != 0 {
				t.Errorf("stored %d alerts from an invalid request", len(sink.alerts))
			}
		})
	}
}

func TestAlertAsksForRetryWhenSinkFails(t *testing.T) {
	sink := &fakeAlertSink{fakeSink: fakeSink{err: errors.New("disk full")}}
	h := newTestHandlerWithToken(sink, 0, testToken)

	rec := postAlert(h, `{"session_id":"`+testSession+`","kind":"slack"}`, nil)

	if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("status = %d, Retry-After = %q; want 503 with Retry-After", rec.Code, rec.Header().Get("Retry-After"))
	}
}

func TestAlertRouteNeedsAnAlertSink(t *testing.T) {
	h := newTestHandlerWithToken(&fakeSink{}, 0, testToken)
	if rec := postAlert(h, `{"session_id":"","kind":"aws"}`, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 when the sink cannot take alerts", rec.Code)
	}
}
