package dashboard

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/meluhhan/clauker/tracker/internal/rows"
)

// now is 2026-12-14 12:00 IST.
var now = time.Date(2026, 12, 14, 6, 30, 0, 0, time.UTC)

func writeRows(t *testing.T, dir, table, day string, lines ...any) {
	t.Helper()
	p := filepath.Join(dir, table)
	if err := os.MkdirAll(p, 0o700); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, l := range lines {
		if s, ok := l.(string); ok { // raw text, e.g. a torn line
			b.WriteString(s + "\n")
			continue
		}
		j, err := json.Marshal(l)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(j)
		b.WriteByte('\n')
	}
	if err := os.WriteFile(filepath.Join(p, day+".ndjson"), []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}

func req(key, session, model string, cost, out int64, at time.Time) rows.Event {
	return rows.Event{
		DedupeKey: key, Name: "api_request", Time: at, ReceivedAt: at,
		Identity:     rows.Identity{UserKey: "dev@example.com", SessionID: session},
		CostMicros:   cost,
		OutputTokens: out,
		Attributes:   map[string]string{"model": model, "terminal.type": "vscode"},
	}
}

func metric(key, name, temporality string, v float64, attrs map[string]string, at time.Time) rows.Metric {
	return rows.Metric{
		DedupeKey: key, Name: name, Value: v, Temporality: temporality, Time: at, ReceivedAt: at,
		Identity: rows.Identity{UserKey: "dev@example.com", SessionID: "s1"}, Attributes: attrs,
	}
}

func fixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	today := now.Add(-time.Hour)
	// 23:00 UTC on the 13th is 04:30 IST on the 14th: counts as today.
	lateUTC := time.Date(2026, 12, 13, 23, 0, 0, 0, time.UTC)
	yesterday := now.Add(-24 * time.Hour)
	r1 := req("a", "s1", "claude-opus-5-5", 2_000_000, 500, today)
	writeRows(t, dir, "events", "2026-12-13",
		req("b", "s2", "claude-sonnet-5-5", 1_000_000, 5000, lateUTC),
		req("y", "s3", "claude-haiku-5-5", 500_000, 100, yesterday),
	)
	writeRows(t, dir, "events", "2026-12-14",
		r1,
		r1, // exporter retry: must count once
		`{"torn line`,
		rows.Event{DedupeKey: "e", Name: "api_error", StatusCode: 429, Time: today, ReceivedAt: today,
			Identity: rows.Identity{UserKey: "dev@example.com"}},
	)
	writeRows(t, dir, "metrics", "2026-12-14",
		metric("m1", "claude_code.commit.count", "delta", 2, nil, today),
		metric("m2", "claude_code.lines_of_code.count", "delta", 40, map[string]string{"type": "added"}, today),
		metric("m3", "claude_code.code_edit_tool.decision", "delta", 3, map[string]string{"decision": "accept"}, today),
		metric("m4", "claude_code.code_edit_tool.decision", "delta", 1, map[string]string{"decision": "reject"}, today),
		// Cumulative 5 then 8: eight sessions in total, not thirteen.
		metric("c1", "claude_code.session.count", "cumulative", 5, nil, today.Add(-time.Minute)),
		metric("c2", "claude_code.session.count", "cumulative", 8, nil, today),
		metric("t1", "claude_code.active_time.total", "delta", 120, map[string]string{"type": "cli"}, today),
	)
	writeRows(t, dir, "alerts", "2026-12-14",
		rows.NewSecretBlocked("s1", "aws", "dev@example.com", today))
	return dir
}

func TestSummarize(t *testing.T) {
	in, err := readAll(fixture(t), dayOf(now).AddDate(0, 0, -(historyDays-1)))
	if err != nil {
		t.Fatal(err)
	}
	s := summarize(in, now, nil)
	if len(s.Days) != historyDays || s.Days[len(s.Days)-1].Date != "2026-12-14" {
		t.Fatalf("days = %d, last %q", len(s.Days), s.Days[len(s.Days)-1].Date)
	}
	d := s.Days[len(s.Days)-1]
	checks := []struct {
		name      string
		got, want float64
	}{
		{"requests", float64(d.Requests), 2},
		{"cost", d.CostUSD, 3},
		{"opus", d.OpusUSD, 2},
		{"sonnet", d.SonnetUSD, 1},
		{"commits", float64(d.Commits), 2},
		{"lines added", float64(d.LinesAdded), 40},
		{"edits accepted", float64(d.EditsAccepted), 3},
		{"edits rejected", float64(d.EditsRejected), 1},
		{"sessions (cumulative)", float64(d.Sessions), 8},
		{"claude minutes", d.ClaudeMinutes, 2},
		{"rate limited", float64(d.RateLimited), 1},
		{"keys blocked", float64(d.KeysBlocked), 1},
		{"yesterday haiku", s.Days[len(s.Days)-2].HaikuUSD, 0.5},
		{"last7 cost", s.Last7.CostUSD, 3.5},
		{"skipped lines", float64(s.Skipped), 1},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
	if s.Person != "dev@example.com" {
		t.Errorf("person = %q", s.Person)
	}
	if len(s.KeyKinds) != 1 || s.KeyKinds[0] != (Count{"aws", 1}) {
		t.Errorf("key kinds = %v", s.KeyKinds)
	}
	if len(s.Surfaces) != 1 || s.Surfaces[0].Label != "Terminal" || s.Surfaces[0].N != 3 {
		t.Errorf("surfaces = %v", s.Surfaces)
	}
	var light, limit bool
	for _, tip := range s.Tips {
		light = light || strings.Contains(tip, "used Opus")
		limit = limit || strings.Contains(tip, "usage limit")
	}
	if !light || !limit {
		t.Errorf("tips = %q, want the Opus and usage-limit tips", s.Tips)
	}
}

func TestBuildWritesPrivateFiles(t *testing.T) {
	out := filepath.Join(t.TempDir(), "Claude Usage")
	if err := Build(fixture(t), out, now, nil); err != nil {
		t.Fatal(err)
	}
	csvData, err := os.ReadFile(filepath.Join(out, csvName))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(csvData)), "\n")
	if len(lines) != 3 || !strings.HasPrefix(lines[0], "date_ist,") || !strings.HasPrefix(lines[1], "2026-12-14,8,2,3,") {
		t.Errorf("csv = %q", lines)
	}
	for _, name := range []string{csvName, htmlName} {
		info, err := os.Stat(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Errorf("%s mode = %04o, want 0600", name, perm)
		}
	}
	page, err := os.ReadFile(filepath.Join(out, htmlName))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page), `"person":"dev@example.com"`) {
		t.Error("page does not embed the summary")
	}
}

func TestPageEscapesData(t *testing.T) {
	s := Summary{Person: `</script><script>alert(1)</script>`, Days: []Day{{Date: "2026-12-14"}}}
	page, err := renderHTML(s)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Count(string(page), "</script>"), strings.Count(string(pageTemplate()), "</script>"); got != want {
		t.Errorf("</script> count = %d, want %d: data broke out of its script element", got, want)
	}
	if !strings.Contains(string(page), `\u003c/script\u003e`) {
		t.Error("data not escaped")
	}
}

func pageTemplate() []byte { return page }

func TestTeam(t *testing.T) {
	at := now.Add(-time.Hour)
	ev := func(who, seat string, n int) []rows.Event {
		var out []rows.Event
		for i := 0; i < n; i++ {
			e := rows.Event{Name: "api_request", Time: at, ReceivedAt: at, CostMicros: 1_000_000}
			e.UserKey, e.SeatType = who, seat
			e.Attributes = map[string]string{"model": "claude-opus-5-5"}
			out = append(out, e)
		}
		return out
	}
	in := input{events: append(append(ev("a@example.com", "premium", 1), ev("b@example.com", "standard", 3)...), ev("unknown", "", 2)...)}
	got := team(in, now)
	if len(got) != 2 || got[0].Person != "b@example.com" || got[0].Last30.Requests != 3 || got[0].Seat != "standard" {
		t.Fatalf("team = %+v", got)
	}
	if got[1].Fit != "Light use for a Premium seat" || got[1].ActiveDays != 1 || got[1].LastActive == "" {
		t.Errorf("light premium member = %+v", got[1])
	}
}

func TestBuildWithNoData(t *testing.T) {
	out := t.TempDir()
	if err := Build(filepath.Join(t.TempDir(), "missing"), out, now, nil); err != nil {
		t.Fatalf("Build on an empty data dir: %v", err)
	}
	csvData, _ := os.ReadFile(filepath.Join(out, csvName))
	if got := strings.Count(string(csvData), "\n"); got != 1 {
		t.Errorf("csv lines = %d, want only the header", got)
	}
}

func TestDue(t *testing.T) {
	last := now
	tests := []struct {
		name string
		at   time.Time
		want bool
	}{
		{"just built", last.Add(time.Minute), false},
		{"interval passed", last.Add(15 * time.Minute), true},
		{"woke after a long sleep", last.Add(3 * time.Hour), true},
		{"clock moved back", last.Add(-time.Hour), true},
	}
	for _, tt := range tests {
		if got := due(last, tt.at, 15*time.Minute); got != tt.want {
			t.Errorf("%s: due = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestMySeat(t *testing.T) {
	ev := func(who, plan, seat string, at time.Time) rows.Event {
		e := rows.Event{Name: "api_request", Time: at, ReceivedAt: at}
		e.UserKey, e.Plan, e.SeatType = who, plan, seat
		return e
	}
	in := input{events: []rows.Event{
		ev("me@example.com", "team", "premium", now.Add(-time.Hour)),
		ev("me@example.com", "team", "standard", now.Add(-2*time.Hour)), // older: loses
		ev("me@example.com", "", "", now),                               // reports no seat: ignored
		ev("other@example.com", "enterprise", "premium", now),           // someone else
	}}
	s := Summary{Person: "me@example.com", Team: []Member{{Person: "me@example.com", Fit: "Light use for a Premium seat"}}}
	mySeat(&s, in)
	if s.Seat != "premium" || s.Plan != "team" || s.Fit != "Light use for a Premium seat" {
		t.Errorf("seat, plan, fit = %q, %q, %q", s.Seat, s.Plan, s.Fit)
	}
	empty := Summary{Person: "me@example.com"}
	mySeat(&empty, input{})
	if empty.Seat != "" || empty.Plan != "" || empty.Fit != "" {
		t.Errorf("no rows should leave the seat empty: %+v", empty)
	}
}

// Cost comes from the cost metric when a day has it, so a request whose
// event was lost still counts; days without the metric use the events.
func TestCostPrefersMetric(t *testing.T) {
	today, yday := now.Add(-time.Hour), now.Add(-25*time.Hour)
	opus := map[string]string{"model": "claude-opus-5-5"}
	sonnet := map[string]string{"model": "claude-sonnet-5-5"}
	in := input{
		events: []rows.Event{
			req("a", "s1", "claude-opus-5-5", 1_000_000, 10, today), // its metric says 1.00
			// the Sonnet request's event was lost: only the metric has it
			req("b", "s2", "claude-opus-5-5", 2_000_000, 10, yday), // no metric that day
		},
		metrics: []rows.Metric{
			metric("m1", "claude_code.cost.usage", "delta", 1.0, opus, today),
			metric("m2", "claude_code.cost.usage", "delta", 0.25, sonnet, today),
			metric("m3", "claude_code.cost.usage", "delta", -5, opus, today), // bad reading: ignored
		},
	}
	s := summarize(in, now, nil)
	d := s.Days[len(s.Days)-1]
	if d.CostUSD != 1.25 || d.OpusUSD != 1 || d.SonnetUSD != 0.25 {
		t.Errorf("today cost, opus, sonnet = %v, %v, %v; want 1.25, 1, 0.25", d.CostUSD, d.OpusUSD, d.SonnetUSD)
	}
	if d.Requests != 1 {
		t.Errorf("requests still come from events: got %d", d.Requests)
	}
	y := s.Days[len(s.Days)-2]
	if y.CostUSD != 2 || y.OpusUSD != 2 {
		t.Errorf("a day without the metric should use events: cost %v, opus %v", y.CostUSD, y.OpusUSD)
	}
	if s.Last7.CostUSD != 3.25 {
		t.Errorf("last 7 days cost = %v, want 3.25", s.Last7.CostUSD)
	}
}
