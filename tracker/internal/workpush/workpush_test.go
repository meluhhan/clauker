package workpush

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/meluhhan/clauker/tracker/internal/dashboard"
	"github.com/meluhhan/clauker/tracker/internal/receiver"
)

func TestAccountEmail(t *testing.T) {
	home := t.TempDir()
	if _, err := AccountEmail(home); err == nil {
		t.Error("no ~/.claude.json: want an error")
	}
	write := func(s string) {
		if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"projects":{"/x":{}},"oauthAccount":{"emailAddress":" Dev@Example.com ","displayName":"Dev"}}`)
	if got, err := AccountEmail(home); err != nil || got != "dev@example.com" {
		t.Errorf("AccountEmail = %q, %v", got, err)
	}
	write(`{"oauthAccount":{}}`)
	if _, err := AccountEmail(home); err == nil {
		t.Error("signed out: want an error")
	}
}

func TestCheckURL(t *testing.T) {
	for raw, ok := range map[string]bool{
		"https://claude-otel.example.com/": true,
		"http://127.0.0.1:4318":            true,
		"http://localhost:4318":            true,
		"http://claude-otel.example.com":   false,
		"ftp://x":                          false,
		"claude-otel.example.com":          false,
	} {
		if _, err := CheckURL(raw); (err == nil) != ok {
			t.Errorf("CheckURL(%q) err = %v, want ok %v", raw, err, ok)
		}
	}
}

func TestCleanDropsErrorDetail(t *testing.T) {
	w := Clean(dashboard.Work{PRNote: "could not read PRs from GitHub (HTTP 401 for user someone); run `gh auth status`"})
	if w.PRNote != "could not read PRs from GitHub; run `gh auth status`" {
		t.Errorf("PRNote = %q", w.PRNote)
	}
}

// workSink keeps what the real receiver accepted.
type workSink struct{ got []receiver.WorkReport }

func (s *workSink) Accept(context.Context, receiver.Request) error { return nil }
func (s *workSink) AcceptWork(_ context.Context, r receiver.WorkReport) error {
	s.got = append(s.got, r)
	return nil
}

func TestPushThroughTheRealReceiver(t *testing.T) {
	sink := &workSink{}
	srv := httptest.NewServer(receiver.NewHandler(sink, receiver.Config{Token: "tok", Logger: slog.New(slog.DiscardHandler)}))
	defer srv.Close()
	base, err := CheckURL(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	w := dashboard.Work{Commits: map[string]*dashboard.WorkDay{"2026-12-14": {Commits: 3, ClaudeCommits: 1, PRsOpened: 1}}, Repos: 2, PRsKnown: true, At: time.Now()}
	if err := Push(context.Background(), base, "wrong", Report{Person: "dev@example.com", Work: w}); err == nil {
		t.Error("wrong token: want an error")
	}
	if err := Push(context.Background(), base, "tok", Report{Person: "dev@example.com", Work: w}); err != nil {
		t.Fatal(err)
	}
	if len(sink.got) != 1 || sink.got[0].Person != "dev@example.com" {
		t.Fatalf("received %+v", sink.got)
	}
	var back dashboard.Work
	if err := json.Unmarshal(sink.got[0].Work, &back); err != nil || back.Commits["2026-12-14"].Commits != 3 || back.Repos != 2 || !back.PRsKnown {
		t.Errorf("round trip = %+v, %v", back, err)
	}
}
