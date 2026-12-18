package dashboard

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/meluhhan/clauker/tracker/internal/rows"
)

// The numbers follow sql/insights.sql so the dashboard and the report agree.

// Day is one IST day of usage.
type Day struct {
	Date          string  `json:"date"` // YYYY-MM-DD, IST
	Sessions      int64   `json:"sessions"`
	Requests      int64   `json:"requests"`
	CostUSD       float64 `json:"cost"`
	OpusUSD       float64 `json:"opus"`
	SonnetUSD     float64 `json:"sonnet"`
	HaikuUSD      float64 `json:"haiku"`
	OtherUSD      float64 `json:"other"`
	InputTokens   int64   `json:"input_tokens"`
	OutputTokens  int64   `json:"output_tokens"`
	CacheRead     int64   `json:"cache_read_tokens"`
	CacheWrite    int64   `json:"cache_write_tokens"`
	Commits       int64   `json:"commits"`
	PRs           int64   `json:"prs"`
	LinesAdded    int64   `json:"lines_added"`
	LinesRemoved  int64   `json:"lines_removed"`
	EditsAccepted int64   `json:"edits_accepted"`
	EditsRejected int64   `json:"edits_rejected"`
	YouMinutes    float64 `json:"you_minutes"`
	ClaudeMinutes float64 `json:"claude_minutes"`
	Errors        int64   `json:"errors"`
	RateLimited   int64   `json:"rate_limited"`
	ToolDenials   int64   `json:"tool_denials"`
	KeysBlocked   int64   `json:"keys_blocked"`
	// The person's own git work (all their commits, not only Claude's).
	MyCommits       int64 `json:"my_commits"`
	MyClaudeCommits int64 `json:"my_claude_commits"`
	MyLinesAdded    int64 `json:"my_lines_added"`
	MyLinesRemoved  int64 `json:"my_lines_removed"`
	MyPRsOpened     int64 `json:"my_prs_opened"`
	MyPRsMerged     int64 `json:"my_prs_merged"`
}

// Summary is everything the CSV and the page show.
type Summary struct {
	Person      string           `json:"person"`
	Seat        string           `json:"seat,omitempty"` // the person's Claude seat as Claude Code reports it, e.g. "standard"
	Plan        string           `json:"plan,omitempty"` // their Claude plan, e.g. "team"
	Fit         string           `json:"fit,omitempty"`  // a plain note when the seat may not fit their use
	GeneratedAt string           `json:"generated_at"`
	Days        []Day            `json:"days"` // oldest first, every day of the window
	Last7       Day              `json:"last7"`
	Last30      Day              `json:"last30"`
	Surfaces    []Count          `json:"surfaces"`  // sessions by surface, last 30 days
	KeyKinds    []Count          `json:"key_kinds"` // blocked prompts by key type, last 30 days
	Tips        []string         `json:"tips"`
	Skipped     int              `json:"skipped_lines"`
	Work        *WorkInfo        `json:"work"` // nil when not collected
	Team        []Member         `json:"team"` // busiest first; just the owner on a laptop
	byDate      map[string]*Day  // working index into Days
	sessions    map[string]*sess // last 30 days
}

// WorkInfo says where the own-work numbers came from and what is missing.
type WorkInfo struct {
	Repos    int    `json:"repos"`
	GitNote  string `json:"git_note,omitempty"`
	Bulk     int    `json:"bulk_commits"`
	PRNote   string `json:"pr_note,omitempty"`
	PRsKnown bool   `json:"prs_known"`
}

// Count is a labelled number.
type Count struct {
	Label string `json:"label"`
	N     int64  `json:"n"`
}

// sess is one session's api_request totals, for the model-fit tip.
type sess struct {
	requests  int64
	output    int64
	costByFam map[string]int64
	surface   string
}

// Thresholds, matching sql/insights.sql.
const (
	lightMaxOutput   = 1000
	lightMaxRequests = 3
)

func summarize(in input, now time.Time, work *Work) Summary {
	today := dayOf(now)
	s := Summary{
		GeneratedAt: now.In(ist).Format("2006-01-02 15:04 IST"),
		Skipped:     in.skipped,
		byDate:      map[string]*Day{},
		sessions:    map[string]*sess{},
	}
	for i := historyDays - 1; i >= 0; i-- {
		d := Day{Date: today.AddDate(0, 0, -i).Format(time.DateOnly)}
		s.Days = append(s.Days, d)
	}
	for i := range s.Days {
		s.byDate[s.Days[i].Date] = &s.Days[i]
	}
	last30 := today.AddDate(0, 0, -29).Format(time.DateOnly)

	people := map[string]int{}
	micros := map[string]map[string]int64{} // date -> family -> micros

	for _, e := range in.events {
		day := s.byDate[istDate(eventTime(e.Time, e.ReceivedAt, e.TimeSuspect))]
		if e.UserKey != "" && e.UserKey != "unknown" {
			people[e.UserKey]++
		}
		if day == nil {
			continue
		}
		switch e.Name {
		case "api_request":
			fam := family(e.Attributes["model"])
			day.Requests++
			if micros[day.Date] == nil {
				micros[day.Date] = map[string]int64{}
			}
			micros[day.Date][fam] += e.CostMicros
			day.InputTokens += e.InputTokens
			day.OutputTokens += e.OutputTokens
			day.CacheRead += e.CacheReadTokens
			day.CacheWrite += e.CacheCreationTokens
			if day.Date >= last30 && e.SessionID != "" {
				ss := s.sessions[e.SessionID]
				if ss == nil {
					ss = &sess{costByFam: map[string]int64{}, surface: surface(e)}
					s.sessions[e.SessionID] = ss
				}
				ss.requests++
				ss.output += e.OutputTokens
				ss.costByFam[fam] += e.CostMicros
			}
		case "api_error":
			day.Errors++
			if e.StatusCode == 429 {
				day.RateLimited++
			}
		case "tool_decision":
			if e.Attributes["decision"] == "reject" {
				day.ToolDenials++
			}
		}
	}
	// Cost comes from the claude_code.cost.usage metric when a day has it:
	// Claude Code keeps that total even when a request's event is lost (a
	// short desktop-app run can end before its last log batch is sent).
	// Days without the metric fall back to the api_request events.
	metricMicros := addMetrics(&s, in.metrics)
	for date, fams := range metricMicros {
		micros[date] = fams
	}
	for date, fams := range micros {
		d := s.byDate[date]
		d.OpusUSD = usd(fams["opus"])
		d.SonnetUSD = usd(fams["sonnet"])
		d.HaikuUSD = usd(fams["haiku"])
		d.OtherUSD = usd(fams["other"])
		d.CostUSD = usd(fams["opus"] + fams["sonnet"] + fams["haiku"] + fams["other"])
	}
	for _, m := range in.metrics {
		if m.UserKey != "" && m.UserKey != "unknown" {
			people[m.UserKey]++
		}
	}

	kinds := map[string]int64{}
	for _, a := range in.alerts {
		day := s.byDate[istDate(a.Time)]
		if day == nil {
			continue
		}
		day.KeysBlocked++
		if day.Date >= last30 {
			kinds[a.Kind]++
		}
	}
	s.KeyKinds = sortedCounts(kinds)

	s.Person = topKey(people)
	if work != nil {
		s.Work = &WorkInfo{Repos: work.Repos, GitNote: work.GitNote, Bulk: work.BulkCommits, PRNote: work.PRNote, PRsKnown: work.PRsKnown}
		for date, w := range work.Commits {
			d := s.byDate[date]
			if d == nil {
				continue
			}
			d.MyCommits, d.MyClaudeCommits = w.Commits, w.ClaudeCommits
			d.MyLinesAdded, d.MyLinesRemoved = w.LinesAdded, w.LinesRemoved
			d.MyPRsOpened, d.MyPRsMerged = w.PRsOpened, w.PRsMerged
		}
	}
	s.Last7 = total(s.Days[len(s.Days)-7:])
	s.Last30 = total(s.Days[len(s.Days)-30:])

	surfaces := map[string]int64{}
	for _, ss := range s.sessions {
		surfaces[ss.surface]++
	}
	s.Surfaces = sortedCounts(surfaces)
	s.Tips = tips(s)
	return s
}

// addMetrics adds the metric readings to their days and returns the
// cost metric in micro-dollars by day and model family (only days that
// have it). Claude Code sends deltas; a cumulative series is turned into
// deltas the way load.sql does.
func addMetrics(s *Summary, ms []rows.Metric) map[string]map[string]int64 {
	cost := map[string]map[string]int64{}
	sort.SliceStable(ms, func(i, j int) bool {
		return eventTime(ms[i].Time, ms[i].ReceivedAt, ms[i].TimeSuspect).
			Before(eventTime(ms[j].Time, ms[j].ReceivedAt, ms[j].TimeSuspect))
	})
	prev := map[string]float64{}
	for _, m := range ms {
		v := m.Value
		if m.Temporality == "cumulative" {
			key := seriesKey(m)
			p, ok := prev[key]
			prev[key] = m.Value
			if ok && m.Value >= p {
				v = m.Value - p
			}
		}
		day := s.byDate[istDate(eventTime(m.Time, m.ReceivedAt, m.TimeSuspect))]
		if day == nil {
			continue
		}
		n := int64(math.Round(v))
		typ := m.Attributes["type"]
		switch m.Name {
		case "claude_code.session.count":
			day.Sessions += n
		case "claude_code.commit.count":
			day.Commits += n
		case "claude_code.pull_request.count":
			day.PRs += n
		case "claude_code.lines_of_code.count":
			switch typ {
			case "added":
				day.LinesAdded += n
			case "removed":
				day.LinesRemoved += n
			}
		case "claude_code.code_edit_tool.decision":
			switch m.Attributes["decision"] {
			case "accept":
				day.EditsAccepted += n
			case "reject":
				day.EditsRejected += n
			}
		case "claude_code.active_time.total":
			switch typ {
			case "user":
				day.YouMinutes = round1(day.YouMinutes + v/60)
			case "cli":
				day.ClaudeMinutes = round1(day.ClaudeMinutes + v/60)
			}
		case "claude_code.cost.usage":
			if v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
				continue
			}
			if cost[day.Date] == nil {
				cost[day.Date] = map[string]int64{}
			}
			cost[day.Date][family(m.Attributes["model"])] += int64(math.Round(v * 1e6))
		}
	}
	return cost
}

func seriesKey(m rows.Metric) string {
	keys := make([]string, 0, len(m.Attributes))
	for k := range m.Attributes {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString(m.Name + "|" + m.UserKey + "|" + m.SessionID + "|" + m.StartTime.String())
	for _, k := range keys {
		b.WriteString("|" + k + "=" + m.Attributes[k])
	}
	return b.String()
}

// tips gives at most a few plain suggestions from the last 30 days.
func tips(s Summary) []string {
	var out []string
	var lightN, lightMicros int64
	for _, ss := range s.sessions {
		if mainFamily(ss.costByFam) == "opus" && ss.output <= lightMaxOutput && ss.requests <= lightMaxRequests {
			lightN++
			lightMicros += ss.costByFam["opus"]
		}
	}
	if lightN > 0 {
		out = append(out, fmt.Sprintf("%d short session(s) used Opus ($%.2f). Quick questions and small edits run fine on Sonnet or Haiku: try /model.", lightN, usd(lightMicros)))
	}
	d := s.Last30
	if in := d.CacheRead + d.CacheWrite + d.InputTokens; d.Requests >= 10 && in > 0 {
		if hit := 100 * float64(d.CacheRead) / float64(in); hit < 60 {
			out = append(out, fmt.Sprintf("Only %.0f%% of input came from cache. Keep one session per task instead of restarting often, so context is reused.", hit))
		}
	}
	if d.RateLimited > 0 {
		out = append(out, fmt.Sprintf("You hit the usage limit %d time(s). If this keeps happening, your seat may be too small for your work.", d.RateLimited))
	}
	if dec := d.EditsAccepted + d.EditsRejected; dec >= 5 {
		if acc := 100 * float64(d.EditsAccepted) / float64(dec); acc < 70 {
			out = append(out, fmt.Sprintf("You accepted %.0f%% of suggested edits. Smaller tasks or more precise instructions usually raise this.", acc))
		}
	}
	if d.ToolDenials > 0 {
		out = append(out, fmt.Sprintf("%d tool call(s) were blocked by permissions. Allowing safe, routine commands in settings keeps Claude from stalling.", d.ToolDenials))
	}
	return out
}

func total(days []Day) Day {
	var t Day
	t.Date = days[0].Date + " to " + days[len(days)-1].Date
	for _, d := range days {
		t.Sessions += d.Sessions
		t.Requests += d.Requests
		t.CostUSD += d.CostUSD
		t.OpusUSD += d.OpusUSD
		t.SonnetUSD += d.SonnetUSD
		t.HaikuUSD += d.HaikuUSD
		t.OtherUSD += d.OtherUSD
		t.InputTokens += d.InputTokens
		t.OutputTokens += d.OutputTokens
		t.CacheRead += d.CacheRead
		t.CacheWrite += d.CacheWrite
		t.Commits += d.Commits
		t.PRs += d.PRs
		t.LinesAdded += d.LinesAdded
		t.LinesRemoved += d.LinesRemoved
		t.EditsAccepted += d.EditsAccepted
		t.EditsRejected += d.EditsRejected
		t.YouMinutes += d.YouMinutes
		t.ClaudeMinutes += d.ClaudeMinutes
		t.Errors += d.Errors
		t.RateLimited += d.RateLimited
		t.ToolDenials += d.ToolDenials
		t.KeysBlocked += d.KeysBlocked
		t.MyCommits += d.MyCommits
		t.MyClaudeCommits += d.MyClaudeCommits
		t.MyLinesAdded += d.MyLinesAdded
		t.MyLinesRemoved += d.MyLinesRemoved
		t.MyPRsOpened += d.MyPRsOpened
		t.MyPRsMerged += d.MyPRsMerged
	}
	for _, p := range []*float64{&t.CostUSD, &t.OpusUSD, &t.SonnetUSD, &t.HaikuUSD, &t.OtherUSD} {
		*p = round4(*p)
	}
	t.YouMinutes, t.ClaudeMinutes = round1(t.YouMinutes), round1(t.ClaudeMinutes)
	return t
}

// eventTime is the reading's own time unless it was flagged untrustworthy.
func eventTime(t, received time.Time, suspect bool) time.Time {
	if suspect || t.IsZero() {
		return received
	}
	return t
}

func istDate(t time.Time) string { return t.In(ist).Format(time.DateOnly) }

func family(model string) string {
	m := strings.ToLower(model)
	switch {
	case strings.Contains(m, "opus"):
		return "opus"
	case strings.Contains(m, "sonnet"):
		return "sonnet"
	case strings.Contains(m, "haiku"):
		return "haiku"
	}
	return "other"
}

// surface says where a session ran, as in sql/load.sql.
func surface(e rows.Event) string {
	switch {
	case e.Resource["service.name"] == "claude-code-desktop" || e.Attributes["claude.deployment_mode"] != "":
		return "Desktop app"
	case e.Attributes["terminal.type"] == "non-interactive":
		return "IDE / scripts"
	case e.Attributes["terminal.type"] != "":
		return "Terminal"
	}
	return "Unknown"
}

func mainFamily(costByFam map[string]int64) string {
	best, bestCost := "", int64(-1)
	for _, f := range []string{"opus", "sonnet", "haiku", "other"} {
		if c := costByFam[f]; c > bestCost {
			best, bestCost = f, c
		}
	}
	return best
}

func topKey(counts map[string]int) string {
	best, bestN := "", 0
	for k, n := range counts {
		if n > bestN || (n == bestN && k < best) {
			best, bestN = k, n
		}
	}
	if best == "" {
		return "unknown"
	}
	return best
}

func sortedCounts(m map[string]int64) []Count {
	out := make([]Count, 0, len(m))
	for k, n := range m {
		out = append(out, Count{Label: k, N: n})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].N != out[j].N {
			return out[i].N > out[j].N
		}
		return out[i].Label < out[j].Label
	})
	return out
}

func usd(micros int64) float64 { return round4(float64(micros) / 1e6) }
func round4(v float64) float64 { return math.Round(v*1e4) / 1e4 }
func round1(v float64) float64 { return math.Round(v*10) / 10 }
