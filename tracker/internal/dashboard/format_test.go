package dashboard

import (
	"slices"
	"testing"
)

// Other programs read usage-daily.csv by column name. New columns go at the
// end; renaming, removing or moving one breaks them.
func TestCSVColumnsAreStable(t *testing.T) {
	want := []string{
		"date_ist", "sessions", "requests", "cost_usd", "opus_usd", "sonnet_usd", "haiku_usd", "other_usd",
		"input_tokens", "output_tokens", "cache_read_tokens", "cache_write_tokens",
		"commits", "pull_requests", "lines_added", "lines_removed", "edits_accepted", "edits_rejected",
		"you_active_min", "claude_active_min", "api_errors", "rate_limited", "tool_denials", "keys_blocked",
		"my_commits", "my_claude_commits", "my_lines_added", "my_lines_removed", "my_prs_opened", "my_prs_merged",
	}
	if len(csvHeader) < len(want) || !slices.Equal(csvHeader[:len(want)], want) {
		t.Errorf("csvHeader = %v, want it to start with %v", csvHeader, want)
	}
}
