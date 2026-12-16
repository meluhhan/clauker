package receiver

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeWorkSink is a Sink that also accepts work reports.
type fakeWorkSink struct {
	fakeSink
	reports []WorkReport
}

func (s *fakeWorkSink) AcceptWork(_ context.Context, r WorkReport) error {
	if s.err != nil {
		return s.err
	}
	s.reports = append(s.reports, r)
	return nil
}

const goodWork = `{"person":" Dev@Example.com ","work":{"commits":{"2026-12-14":{"commits":3,"prs_opened":1}},"repos":4,"prs_known":true}}`

func postWork(h http.Handler, body, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, WorkPath, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestWorkAccepted(t *testing.T) {
	sink := &fakeWorkSink{}
	rec := postWork(newTestHandlerWithToken(sink, 0, testToken), goodWork, testToken)
	if rec.Code != http.StatusNoContent || len(sink.reports) != 1 {
		t.Fatalf("status %d, reports %d", rec.Code, len(sink.reports))
	}
	r := sink.reports[0]
	if r.Person != "dev@example.com" || !r.ReceivedAt.Equal(testTime) || !strings.Contains(string(r.Work), `"repos":4`) {
		t.Errorf("report = %+v", r)
	}
}

func TestWorkRejected(t *testing.T) {
	tests := []struct {
		name, body, token string
		want              int
	}{
		{"no token", goodWork, "", http.StatusUnauthorized},
		{"wrong token", goodWork, "nope", http.StatusUnauthorized},
		{"not json", "hello", testToken, http.StatusBadRequest},
		{"no person", `{"work":{}}`, testToken, http.StatusBadRequest},
		{"person not an email", `{"person":"dev","work":{}}`, testToken, http.StatusBadRequest},
		{"work not an object", `{"person":"a@b.c","work":[1]}`, testToken, http.StatusBadRequest},
		{"bad date", `{"person":"a@b.c","work":{"commits":{"../x":{"commits":1}}}}`, testToken, http.StatusBadRequest},
		{"negative count", `{"person":"a@b.c","work":{"commits":{"2026-12-14":{"commits":-1}}}}`, testToken, http.StatusBadRequest},
		{"too large", `{"person":"a@b.c","work":{"git_note":"` + strings.Repeat("x", MaxWorkBytes) + `"}}`, testToken, http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sink := &fakeWorkSink{}
			rec := postWork(newTestHandlerWithToken(sink, 0, testToken), tt.body, tt.token)
			if rec.Code != tt.want || len(sink.reports) != 0 {
				t.Errorf("status %d, want %d; reports %d", rec.Code, tt.want, len(sink.reports))
			}
		})
	}
}

func TestWorkStoreFailureAsksForRetry(t *testing.T) {
	sink := &fakeWorkSink{fakeSink: fakeSink{err: errors.New("disk full")}}
	rec := postWork(newTestHandlerWithToken(sink, 0, testToken), goodWork, testToken)
	if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") == "" {
		t.Errorf("status %d, Retry-After %q", rec.Code, rec.Header().Get("Retry-After"))
	}
}

func TestWorkOffWithoutWorkSink(t *testing.T) {
	rec := postWork(newTestHandlerWithToken(&fakeSink{}, 0, testToken), goodWork, testToken)
	if rec.Code != http.StatusNotFound {
		t.Errorf("status %d, want 404 when the sink takes no work", rec.Code)
	}
}
