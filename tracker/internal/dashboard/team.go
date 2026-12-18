package dashboard

import (
	"sort"
	"time"

	"github.com/meluhhan/clauker/tracker/internal/rows"
)

// Member is one person's last 30 days, for the team view. On a laptop the
// team is just its owner.
type Member struct {
	Person     string `json:"person"`
	Seat       string `json:"seat,omitempty"` // Claude seat type, e.g. "standard", "premium"
	LastActive string `json:"last_active,omitempty"`
	ActiveDays int    `json:"active_days"` // days with requests, last 30
	Last30     Day    `json:"last30"`
	// Fit is a plain suggestion about the seat ("" when there is none).
	Fit string `json:"fit,omitempty"`
}

// Seat-fit thresholds over the last 30 days. Deliberately simple: they
// flag people to talk to, never decide on their own.
const (
	fitLimitHits     = 3   // a Standard seat that hit the limit this often
	fitPremiumLight  = 4   // a Premium seat active on fewer days than this
	fitPremiumMinReq = 200 // ... and with fewer requests than this
)

// team splits the rows by person and summarizes each, busiest first.
// Rows without a known person are left out.
func team(in input, now time.Time) []Member {
	parts, seats := split(in)
	out := make([]Member, 0, len(parts))
	for person, p := range parts {
		out = append(out, member(person, seats[person], summarize(*p, now, nil)))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Last30.CostUSD != out[j].Last30.CostUSD {
			return out[i].Last30.CostUSD > out[j].Last30.CostUSD
		}
		return out[i].Person < out[j].Person
	})
	return out
}

// split groups the rows by person and notes each person's seat type.
// Rows without a known person are left out.
func split(in input) (map[string]*input, map[string]string) {
	parts := map[string]*input{}
	seats := map[string]string{}
	part := func(key string) *input {
		if key == "" || key == "unknown" {
			return nil
		}
		if parts[key] == nil {
			parts[key] = &input{}
		}
		return parts[key]
	}
	for _, e := range in.events {
		if p := part(e.UserKey); p != nil {
			p.events = append(p.events, e)
			noteSeat(seats, e.Identity)
		}
	}
	for _, m := range in.metrics {
		if p := part(m.UserKey); p != nil {
			p.metrics = append(p.metrics, m)
			noteSeat(seats, m.Identity)
		}
	}
	for _, a := range in.alerts {
		if p := part(a.UserKey); p != nil {
			p.alerts = append(p.alerts, a)
		}
	}
	return parts, seats
}

// member is one person's team row, from their own summary.
func member(person, seat string, s Summary) Member {
	m := Member{Person: person, Seat: seat, Last30: s.Last30}
	for _, d := range s.Days[len(s.Days)-30:] {
		if d.Requests > 0 {
			m.ActiveDays++
		}
	}
	for i := len(s.Days) - 1; i >= 0; i-- {
		if s.Days[i].Requests > 0 || s.Days[i].Sessions > 0 {
			m.LastActive = s.Days[i].Date
			break
		}
	}
	m.Fit = seatFit(m)
	return m
}

// noteSeat keeps the seat type a person's rows report, if any.
func noteSeat(seats map[string]string, id rows.Identity) {
	if id.SeatType != "" {
		seats[id.UserKey] = id.SeatType
	}
}

func seatFit(m Member) string {
	d := m.Last30
	switch {
	case d.Requests == 0:
		return "No Claude Code use in 30 days"
	case m.Seat == "standard" && d.RateLimited >= fitLimitHits:
		return "Hits the usage limit often: consider Premium"
	case m.Seat == "premium" && m.ActiveDays < fitPremiumLight && d.Requests < fitPremiumMinReq:
		return "Light use for a Premium seat"
	}
	return ""
}

// mySeat puts the person's own seat, plan and seat-fit note on the page, so
// "My usage" shows them. The newest row that reports a seat wins.
func mySeat(s *Summary, in input) {
	var newest time.Time
	note := func(id rows.Identity, at time.Time) {
		if id.UserKey == s.Person && id.SeatType != "" && !at.Before(newest) {
			s.Seat, s.Plan, newest = id.SeatType, id.Plan, at
		}
	}
	for _, e := range in.events {
		note(e.Identity, e.Time)
	}
	for _, m := range in.metrics {
		note(m.Identity, m.Time)
	}
	for _, m := range s.Team {
		if m.Person == s.Person {
			s.Fit = m.Fit
		}
	}
}
