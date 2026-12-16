package cloudsql

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/meluhhan/clauker/tracker/internal/dashboard"
	"github.com/meluhhan/clauker/tracker/internal/rows"
)

// now is 2026-12-14 12:00 IST.
var now = time.Date(2026, 12, 14, 6, 30, 0, 0, time.UTC)

// dataDir holds a@ (premium, 1 request), B@ (standard, 3 requests, mixed
// case) and a row keyed by an account id, which is left out.
func dataDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	at := now.Add(-time.Hour)
	var b strings.Builder
	n := 0
	add := func(who, seat string, count int) {
		for i := 0; i < count; i++ {
			n++
			e := rows.Event{DedupeKey: who + string(rune('a'+n)), Name: "api_request", Time: at, ReceivedAt: at, CostMicros: 1_000_000}
			e.UserKey, e.SeatType = who, seat
			e.Attributes = map[string]string{"model": "claude-opus-5-5"}
			j, _ := json.Marshal(e)
			b.Write(append(j, '\n'))
		}
	}
	add("a@example.com", "premium", 1)
	add("B@example.com", "standard", 3)
	add("account:1234", "", 2)
	p := filepath.Join(dir, "events")
	if err := os.MkdirAll(p, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p, "2026-12-14.ndjson"), []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	// b@'s laptop reported its own commits twice; the later report wins.
	report := func(at time.Time, commits int) string {
		j, _ := json.Marshal(rows.WorkReport{ReceivedAt: at, UserKey: "b@example.com",
			Work: json.RawMessage(fmt.Sprintf(`{"commits":{"2026-12-14":{"commits":%d,"prs_opened":1}},"repos":2,"prs_known":true}`, commits))})
		return string(j) + "\n"
	}
	w := filepath.Join(dir, "work")
	if err := os.MkdirAll(w, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w, "2026-12-14.ndjson"), []byte(report(at.Add(time.Minute), 7)+report(at, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestRowsFor(t *testing.T) {
	people, err := dashboard.People(dataDir(t), now)
	if err != nil {
		t.Fatal(err)
	}
	r, err := RowsFor(people)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.People) != 2 || len(r.Days) != 2 {
		t.Fatalf("people %v, days %v: want 2 people with one day each, account ids left out", r.People, r.Days)
	}
	got := map[string]int64{}
	for i, e := range r.Emails {
		if e == "b@example.com" && !strings.Contains(r.Totals[i], `"my_commits":7`) {
			t.Errorf("b@ totals should carry the latest report's 7 commits: %s", r.Totals[i])
		}
		got[e] = r.Requests[i]
		if r.Days[i] != "2026-12-14" {
			t.Errorf("%s day = %s", e, r.Days[i])
		}
		var d dashboard.Day
		if err := json.Unmarshal([]byte(r.Totals[i]), &d); err != nil || d.Requests != r.Requests[i] || d.CostUSD != r.CostUSD[i] {
			t.Errorf("%s totals = %s (err %v)", e, r.Totals[i], err)
		}
	}
	if got["a@example.com"] != 1 || got["b@example.com"] != 3 {
		t.Errorf("requests by email = %v; want lower-case emails", got)
	}
	for i, p := range r.People {
		if r.Surfaces[i] == "null" || r.KeyKinds[i] == "null" || r.Tips[i] == "null" {
			t.Errorf("%s: an empty list must be [] not null", p)
		}
		if (r.Works[i] != nil) != (p == "b@example.com") || (r.Works[i] != nil && !strings.Contains(*r.Works[i], `"repos":2`)) {
			t.Errorf("%s work = %v; only b@'s laptop reported", p, r.Works[i])
		}
		if p == "a@example.com" && (r.Seats[i] != "premium" || r.Fits[i] != "Light use for a Premium seat" || r.LastActive[i] == nil) {
			t.Errorf("a@: seat %q fit %q last %v", r.Seats[i], r.Fits[i], r.LastActive[i])
		}
	}
}

// TestWrite runs against a real Postgres when CLAUDETRACK_TEST_DATABASE_URL
// names a scratch database. It creates the tables in a schema of its own.
func TestWrite(t *testing.T) {
	dsn := os.Getenv("CLAUDETRACK_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set CLAUDETRACK_TEST_DATABASE_URL to a scratch Postgres to run this")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	schema := "cloudsql_test"
	if _, err := admin.Exec(ctx, "DROP SCHEMA IF EXISTS "+schema+" CASCADE; CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = admin.Exec(context.Background(), "DROP SCHEMA IF EXISTS "+schema+" CASCADE") })
	ddl, err := os.ReadFile("testdata/schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "SET search_path TO "+schema+";\n"+string(ddl)); err != nil {
		t.Fatal(err)
	}
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	scoped := dsn + sep + "search_path=" + schema

	dir := dataDir(t)
	// Twice: a repeat replaces, never doubles.
	for i := 0; i < 2; i++ {
		people, days, err := Export(ctx, dir, scoped, now)
		if err != nil || people != 2 || days != 2 {
			t.Fatalf("Export = %d people, %d days, %v", people, days, err)
		}
	}
	c, err := pgx.Connect(ctx, scoped)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(ctx)
	q := func(sql string) string {
		t.Helper()
		var s string
		if err := c.QueryRow(ctx, sql).Scan(&s); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return s
	}
	if got := q("SELECT count(*)::text || ',' || sum(requests)::text FROM claude_usage_daily"); got != "2,4" {
		t.Errorf("daily rows,requests = %s, want 2,4", got)
	}
	if got := q("SELECT (totals->>'requests') || ',' || cost_usd::text FROM claude_usage_daily WHERE work_email = 'b@example.com'"); got != "3,3.0000" {
		t.Errorf("b@ totals = %s", got)
	}
	if got := q("SELECT (work->>'prs_known') || ',' || (work IS NULL)::text FROM claude_usage_people WHERE work_email = 'b@example.com'"); got != "true,false" {
		t.Errorf("b@ work = %s", got)
	}
	if got := q("SELECT seat || ',' || fit || ',' || last_active::text || ',' || jsonb_typeof(tips) FROM claude_usage_people WHERE work_email = 'a@example.com'"); got != "premium,Light use for a Premium seat,2026-12-14,array" {
		t.Errorf("a@ person = %s", got)
	}

	// Later, with no rows left in the window: the people go quiet, their days stay.
	if _, _, err := Export(ctx, t.TempDir(), scoped, now); err != nil {
		t.Fatal(err)
	}
	if got := q("SELECT fit || ',' || active_days::text || ',' || seat FROM claude_usage_people WHERE work_email = 'b@example.com'"); got != "No Claude Code use in 30 days,0,standard" {
		t.Errorf("quiet b@ = %s", got)
	}
	if got := q("SELECT count(*)::text FROM claude_usage_daily"); got != "2" {
		t.Errorf("daily rows after a quiet run = %s, want the 2 kept", got)
	}
}
