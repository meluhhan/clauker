// Package cloudsql copies the shared tracker's numbers into Wohlig One's
// Postgres database (Cloud SQL), where Wohlig One reads them for its Claude
// usage pages. It writes two tables, which Wohlig One's schema creates:
//
//	claude_usage_daily   one row per person and IST day with any activity
//	claude_usage_people  one row per person: seat, seat fit, last-30-day notes,
//	                     and where their own commits came from (work)
//
// Only counts, costs, the seat type and fixed sentences are written: never
// anything a person typed. The stored rows stay the source of truth; every
// run rewrites the whole window, so a failed run is simply repaired by the
// next one.
package cloudsql

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/meluhhan/clauker/tracker/internal/dashboard"
)

// runTimeout bounds one export, connection included.
const runTimeout = 2 * time.Minute

// Rows is what one export writes, as parallel columns for unnest().
type Rows struct {
	// claude_usage_daily
	Emails   []string
	Days     []string // YYYY-MM-DD, IST
	Requests []int64
	CostUSD  []float64
	Totals   []string // the dashboard's Day as JSON
	// claude_usage_people
	People     []string
	Seats      []string
	Fits       []string
	ActiveDays []int64
	LastActive []*string // nil when never active in the window
	Surfaces   []string
	KeyKinds   []string
	Tips       []string
	Works      []*string // the person's WorkInfo as JSON; nil when their laptop sends none
}

// RowsFor turns the dashboard's people into table rows.
func RowsFor(people []dashboard.Person) (Rows, error) {
	var r Rows
	js := func(v any) (string, error) {
		b, err := json.Marshal(v)
		return string(b), err
	}
	for _, p := range people {
		for _, d := range p.Days {
			t, err := js(d)
			if err != nil {
				return Rows{}, err
			}
			r.Emails = append(r.Emails, p.Email)
			r.Days = append(r.Days, d.Date)
			r.Requests = append(r.Requests, d.Requests)
			r.CostUSD = append(r.CostUSD, d.CostUSD)
			r.Totals = append(r.Totals, t)
		}
		var last *string
		if p.LastActive != "" {
			last = &p.LastActive
		}
		surfaces, err := js(orEmpty(p.Surfaces))
		if err != nil {
			return Rows{}, err
		}
		kinds, err := js(orEmpty(p.KeyKinds))
		if err != nil {
			return Rows{}, err
		}
		tips, err := js(orEmpty(p.Tips))
		if err != nil {
			return Rows{}, err
		}
		r.People = append(r.People, p.Email)
		r.Seats = append(r.Seats, p.Seat)
		r.Fits = append(r.Fits, p.Fit)
		r.ActiveDays = append(r.ActiveDays, int64(p.ActiveDays))
		r.LastActive = append(r.LastActive, last)
		r.Surfaces = append(r.Surfaces, surfaces)
		r.KeyKinds = append(r.KeyKinds, kinds)
		r.Tips = append(r.Tips, tips)
		var work *string
		if p.Work != nil {
			w, err := js(p.Work)
			if err != nil {
				return Rows{}, err
			}
			work = &w
		}
		r.Works = append(r.Works, work)
	}
	return r, nil
}

// orEmpty keeps an empty list as [] in JSON, never null.
func orEmpty[T any](xs []T) []T {
	if xs == nil {
		return []T{}
	}
	return xs
}

// The writes. A repeat of a day or a person replaces what was stored.
const (
	upsertDaily = `
INSERT INTO claude_usage_daily (work_email, day, requests, cost_usd, totals, updated_at)
SELECT e, d, r, c, t, now()
  FROM unnest($1::text[], $2::date[], $3::bigint[], $4::float8[], $5::jsonb[]) AS x(e, d, r, c, t)
ON CONFLICT (work_email, day) DO UPDATE
  SET requests = EXCLUDED.requests, cost_usd = EXCLUDED.cost_usd, totals = EXCLUDED.totals, updated_at = now()`

	upsertPeople = `
INSERT INTO claude_usage_people (work_email, seat, fit, active_days, last_active, surfaces, key_kinds, tips, work, updated_at)
SELECT e, NULLIF(s, ''), NULLIF(f, ''), a, l, su, k, t, w, now()
  FROM unnest($1::text[], $2::text[], $3::text[], $4::int[], $5::date[], $6::jsonb[], $7::jsonb[], $8::jsonb[], $9::jsonb[])
       AS x(e, s, f, a, l, su, k, t, w)
ON CONFLICT (work_email) DO UPDATE
  SET seat = COALESCE(EXCLUDED.seat, claude_usage_people.seat), fit = EXCLUDED.fit, active_days = EXCLUDED.active_days,
      last_active = EXCLUDED.last_active, surfaces = EXCLUDED.surfaces, key_kinds = EXCLUDED.key_kinds,
      tips = EXCLUDED.tips, work = COALESCE(EXCLUDED.work, claude_usage_people.work), updated_at = now()`

	// Someone whose rows have all left the window: no use any more.
	quietPeople = `
UPDATE claude_usage_people
   SET fit = 'No Claude Code use in 30 days', active_days = 0, surfaces = '[]', key_kinds = '[]', tips = '[]', updated_at = now()
 WHERE work_email <> ALL(COALESCE($1::text[], '{}')) AND (active_days <> 0 OR fit IS DISTINCT FROM 'No Claude Code use in 30 days')`
)

// Write stores rows in one transaction: either all of them or none.
func Write(ctx context.Context, conn *pgx.Conn, r Rows) error {
	return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, upsertDaily, r.Emails, r.Days, r.Requests, r.CostUSD, r.Totals); err != nil {
			return fmt.Errorf("claude_usage_daily: %w", err)
		}
		if _, err := tx.Exec(ctx, upsertPeople, r.People, r.Seats, r.Fits, r.ActiveDays, r.LastActive, r.Surfaces, r.KeyKinds, r.Tips, r.Works); err != nil {
			return fmt.Errorf("claude_usage_people: %w", err)
		}
		if _, err := tx.Exec(ctx, quietPeople, r.People); err != nil {
			return fmt.Errorf("claude_usage_people (quiet): %w", err)
		}
		return nil
	})
}

// Export reads the stored rows and writes them to the database at dsn.
func Export(ctx context.Context, dataDir, dsn string, now time.Time) (people, days int, err error) {
	ps, err := dashboard.People(dataDir, now)
	if err != nil {
		return 0, 0, err
	}
	r, err := RowsFor(ps)
	if err != nil {
		return 0, 0, err
	}
	ctx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return 0, 0, fmt.Errorf("connect: %w", err)
	}
	defer conn.Close(context.Background())
	if err := Write(ctx, conn, r); err != nil {
		return 0, 0, err
	}
	return len(r.People), len(r.Days), nil
}

// Run exports now and then every interval until ctx is done. Failures are
// logged, never fatal: the tracker keeps receiving data, and the next run
// writes the whole window again.
func Run(ctx context.Context, logger *slog.Logger, dataDir, dsn string, every time.Duration) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		start := time.Now()
		people, days, err := Export(ctx, dataDir, dsn, start)
		if err != nil {
			// pgx errors never carry the password; the DSN itself is never logged.
			logger.Error("cloud sql export", "err", err)
		} else {
			logger.Info("cloud sql export", "people", people, "days", days, "took", time.Since(start).Round(time.Millisecond))
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
