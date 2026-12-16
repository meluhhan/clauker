package dashboard

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/meluhhan/clauker/tracker/internal/rows"
)

// workFresh is how far back People looks for a laptop's work report. A
// laptop reports hourly; an older report means the laptop is off or gone,
// and its numbers are still the best there are, so two days are read.
const workFresh = 2

// Person is one person's numbers as the shared tracker exports them: their
// active days of the window and their last-30-day notes. Nothing in it is
// text anyone typed: only counts, costs, seat type and fixed sentences.
type Person struct {
	Email      string
	Seat       string
	Fit        string
	ActiveDays int
	LastActive string
	Days       []Day     // only days with any activity, oldest first
	Work       *WorkInfo // nil when their laptop sends no git activity
	Surfaces   []Count
	KeyKinds   []Count
	Tips       []string
}

// People reads the rows under dataDir for the window ending at now and
// returns everyone known by email, in no set order. Rows keyed by an
// account id instead of an email are left out: they cannot be matched to
// anyone in Wohlig One.
func People(dataDir string, now time.Time) ([]Person, error) {
	in, err := readAll(dataDir, dayOf(now).AddDate(0, 0, -(historyDays-1)))
	if err != nil {
		return nil, err
	}
	works, err := readWork(dataDir, dayOf(now).AddDate(0, 0, -workFresh))
	if err != nil {
		return nil, err
	}
	parts, seats := split(in)
	out := make([]Person, 0, len(parts))
	for key, p := range parts {
		if !strings.Contains(key, "@") {
			continue
		}
		email := strings.ToLower(key)
		s := summarize(*p, now, works[email])
		m := member(key, seats[key], s)
		person := Person{
			Email: email, Seat: m.Seat, Fit: m.Fit, ActiveDays: m.ActiveDays, LastActive: m.LastActive,
			Surfaces: s.Surfaces, KeyKinds: s.KeyKinds, Tips: s.Tips, Work: s.Work,
		}
		for _, d := range s.Days {
			if active(d) {
				person.Days = append(person.Days, d)
			}
		}
		out = append(out, person)
	}
	return out, nil
}

// readWork returns each person's latest work report from the files dated
// since or later. A report that does not decode is skipped.
func readWork(dataDir string, since time.Time) (map[string]*Work, error) {
	out := map[string]*Work{}
	at := map[string]time.Time{}
	var skipped int
	err := eachLine(dataDir, "work", since.Format(time.DateOnly), &skipped, func(line []byte) error {
		var r rows.WorkReport
		if err := json.Unmarshal(line, &r); err != nil {
			return err
		}
		var w Work
		if err := json.Unmarshal(r.Work, &w); err != nil {
			return err
		}
		if r.UserKey == "" || r.ReceivedAt.Before(at[r.UserKey]) {
			return nil
		}
		w.At = r.ReceivedAt
		out[r.UserKey], at[r.UserKey] = &w, r.ReceivedAt
		return nil
	})
	return out, err
}
