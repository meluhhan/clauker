package dashboard

import (
	"bytes"
	_ "embed" // the built page
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strconv"
)

// page is the dashboard, built from ../../web (npm run build) into one
// self-contained file. The tracker only fills in the data.
//
//go:embed web/index.html
var page []byte

// dataSlot is where the page expects the data; the build keeps it as is.
var dataSlot = []byte(`<script id="claudetrack-data" type="application/json">null</script>`)

// csvHeader names the CSV columns, in order.
var csvHeader = []string{
	"date_ist", "sessions", "requests", "cost_usd", "opus_usd", "sonnet_usd", "haiku_usd", "other_usd",
	"input_tokens", "output_tokens", "cache_read_tokens", "cache_write_tokens",
	"commits", "pull_requests", "lines_added", "lines_removed", "edits_accepted", "edits_rejected",
	"you_active_min", "claude_active_min", "api_errors", "rate_limited", "tool_denials", "keys_blocked",
	"my_commits", "my_claude_commits", "my_lines_added", "my_lines_removed", "my_prs_opened", "my_prs_merged",
}

// renderCSV writes one row per day that had any activity, newest first.
func renderCSV(s Summary) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if err := w.Write(csvHeader); err != nil {
		return nil, err
	}
	i64 := func(v int64) string { return strconv.FormatInt(v, 10) }
	f := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	for i := len(s.Days) - 1; i >= 0; i-- {
		d := s.Days[i]
		if !active(d) {
			continue
		}
		rec := []string{
			d.Date, i64(d.Sessions), i64(d.Requests), f(d.CostUSD), f(d.OpusUSD), f(d.SonnetUSD), f(d.HaikuUSD), f(d.OtherUSD),
			i64(d.InputTokens), i64(d.OutputTokens), i64(d.CacheRead), i64(d.CacheWrite),
			i64(d.Commits), i64(d.PRs), i64(d.LinesAdded), i64(d.LinesRemoved), i64(d.EditsAccepted), i64(d.EditsRejected),
			f(d.YouMinutes), f(d.ClaudeMinutes), i64(d.Errors), i64(d.RateLimited), i64(d.ToolDenials), i64(d.KeysBlocked),
			i64(d.MyCommits), i64(d.MyClaudeCommits), i64(d.MyLinesAdded), i64(d.MyLinesRemoved), i64(d.MyPRsOpened), i64(d.MyPRsMerged),
		}
		if err := w.Write(rec); err != nil {
			return nil, err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, fmt.Errorf("dashboard csv: %w", err)
	}
	return buf.Bytes(), nil
}

// renderHTML puts the summary into the page's data slot. encoding/json
// escapes <, > and & as \u003c and so on, so no value can close the script.
func renderHTML(s Summary) ([]byte, error) {
	if bytes.Count(page, dataSlot) != 1 {
		return nil, fmt.Errorf("dashboard page: data slot missing; rebuild web/")
	}
	data, err := json.Marshal(s)
	if err != nil {
		return nil, fmt.Errorf("dashboard data: %w", err)
	}
	filled := []byte(`<script id="claudetrack-data" type="application/json">` + string(data) + `</script>`)
	return bytes.Replace(page, dataSlot, filled, 1), nil
}

func active(d Day) bool {
	return d.Requests > 0 || d.Sessions > 0 || d.Commits > 0 || d.KeysBlocked > 0 || d.Errors > 0 ||
		d.LinesAdded > 0 || d.YouMinutes > 0 || d.MyCommits > 0 || d.MyPRsOpened > 0 || d.MyPRsMerged > 0
}
