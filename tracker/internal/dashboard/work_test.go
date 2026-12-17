package dashboard

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseLog(t *testing.T) {
	out := "@aaa\t1765700000\tClaude Opus 5.5 <noreply@anthropic.com>\n\n" +
		" 2 files changed, 10 insertions(+), 3 deletions(-)\n" +
		"@bbb\t1765700100\t\n\n 1 file changed, 1 insertion(+)\n" +
		"@ccc\t1765700200\tRavi <ravi@example.com>\n" // no stat line: empty commit
	got := parseLog([]byte(out))
	if len(got) != 3 {
		t.Fatalf("commits = %d, want 3", len(got))
	}
	if !got[0].claude || got[0].added != 10 || got[0].removed != 3 {
		t.Errorf("first = %+v", got[0])
	}
	if got[1].claude || got[1].added != 1 || got[1].removed != 0 {
		t.Errorf("second = %+v", got[1])
	}
	if got[2].claude {
		t.Error("a human co-author is not Claude")
	}
}

// gitRepo makes a repo with commits: two by me (one co-authored by
// Claude), one by someone else, and a merge.
func gitRepo(t *testing.T, dir string) {
	seed := filepath.Base(dir) // distinct content per repo, so hashes differ
	t.Helper()
	git := func(env []string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), append([]string{"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null"}, env...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	me := []string{"GIT_AUTHOR_NAME=Me", "GIT_AUTHOR_EMAIL=Me@Example.com", "GIT_COMMITTER_NAME=Me", "GIT_COMMITTER_EMAIL=me@example.com"}
	other := []string{"GIT_AUTHOR_NAME=Ravi", "GIT_AUTHOR_EMAIL=ravi@example.com", "GIT_COMMITTER_NAME=Ravi", "GIT_COMMITTER_EMAIL=ravi@example.com"}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	git(me, "init", "-q", "-b", "main")
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a.txt", seed+"\n2\n3\n")
	git(me, "add", ".")
	git(me, "commit", "-q", "-m", "mine")
	write("a.txt", seed+"\n")
	git(me, "commit", "-q", "-am", "mine with claude\n\nCo-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>")
	git(me, "checkout", "-q", "-b", "side")
	write("b.txt", seed+"\n")
	git(other, "add", ".")
	git(other, "commit", "-q", "-m", "theirs")
	git(me, "checkout", "-q", "main")
	git(me, "merge", "-q", "--no-ff", "-m", "merge", "side")
}

func TestCollectWorkCountsOnlyMyCommits(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	home := t.TempDir()
	gitRepo(t, filepath.Join(home, "code", "app"))
	// A repo in a protected folder is found only when opened in Claude Code.
	gitRepo(t, filepath.Join(home, "Desktop", "secret"))
	gitRepo(t, filepath.Join(home, "Desktop", "work"))
	claudeJSON := `{"projects": {"` + filepath.Join(home, "Desktop", "work") + `": {}}}`
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte(claudeJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	git, _ := exec.LookPath("git")
	c := collector{home: home, git: git, emails: []string{"me@example.com"}, run: runCmd}
	repos := c.findRepos()
	if len(repos) != 2 || strings.Contains(strings.Join(repos, " "), "secret") {
		t.Fatalf("repos = %v, want code/app and Desktop/work only", repos)
	}

	w := c.collectWork(context.Background(), time.Now().AddDate(0, 0, -1))
	var total WorkDay
	for _, d := range w.Commits {
		total.Commits += d.Commits
		total.ClaudeCommits += d.ClaudeCommits
		total.LinesAdded += d.LinesAdded
		total.LinesRemoved += d.LinesRemoved
	}
	// 2 repos x (2 of mine, 1 with Claude, +3 then -2 lines).
	if total.Commits != 4 || total.ClaudeCommits != 2 || total.LinesAdded != 6 || total.LinesRemoved != 4 {
		t.Errorf("total = %+v", total)
	}
	if w.Repos != 2 || w.GitNote != "" || w.BulkCommits != 0 {
		t.Errorf("repos = %d, note %q", w.Repos, w.GitNote)
	}
	if w.PRsKnown || !strings.Contains(w.PRNote, "gh") {
		t.Errorf("without gh: known=%v note=%q", w.PRsKnown, w.PRNote)
	}
}

func TestPRsFromGh(t *testing.T) {
	var calls []string
	c := collector{gh: "gh", run: func(_ context.Context, _ string, args ...string) ([]byte, error) {
		calls = append(calls, strings.Join(args, " "))
		if strings.Contains(strings.Join(args, " "), "--merged") {
			return []byte(`[{"closedAt":"2026-12-14T05:00:00Z"}]`), nil
		}
		return []byte(`[{"createdAt":"2026-12-13T20:00:00Z"},{"createdAt":"2026-12-14T05:00:00Z"}]`), nil
	}}
	w := c.collectWork(context.Background(), now.AddDate(0, 0, -7))
	if !w.PRsKnown {
		t.Fatalf("PRs unknown: %q", w.PRNote)
	}
	// 20:00 UTC on the 13th is 01:30 IST on the 14th.
	d := w.Commits["2026-12-14"]
	if d == nil || d.PRsOpened != 2 || d.PRsMerged != 1 {
		t.Errorf("2026-12-14 = %+v", d)
	}
	for _, call := range calls {
		if strings.Contains(call, "title") || strings.Contains(call, "url") || strings.Contains(call, "repository") {
			t.Errorf("gh asked for more than dates: %s", call)
		}
	}
}

func TestPRsGhFailure(t *testing.T) {
	c := collector{gh: "gh", run: func(context.Context, string, ...string) ([]byte, error) {
		return nil, errors.New("not logged in")
	}}
	w := c.collectWork(context.Background(), now)
	if w.PRsKnown || !strings.Contains(w.PRNote, "gh auth status") {
		t.Errorf("known=%v note=%q", w.PRsKnown, w.PRNote)
	}
}

func TestWorkEmails(t *testing.T) {
	got := workEmails("Dev@Example.com", "dev@example.com")
	if len(got) != 1 || got[0] != "dev@example.com" {
		t.Errorf("emails = %v", got)
	}
	if got := workEmails("unknown", ""); len(got) != 0 {
		t.Errorf("emails = %v, want none", got)
	}
}

func TestBulkCommitsLeftOutOfLines(t *testing.T) {
	log := "@a\t1797236000\t\n\n 9 files changed, 900000 insertions(+)\n@b\t1797236000\t\n\n 1 file changed, 4 insertions(+), 1 deletion(-)\n"
	c := collector{git: "git", emails: []string{"me@example.com"}, home: t.TempDir(),
		run: func(context.Context, string, ...string) ([]byte, error) { return []byte(log), nil }}
	repo := filepath.Join(c.home, "r")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	w := c.collectWork(context.Background(), now.AddDate(0, 0, -7))
	d := w.Commits["2026-12-14"]
	if d == nil || d.Commits != 2 || d.LinesAdded != 4 || d.LinesRemoved != 1 || w.BulkCommits != 1 {
		t.Errorf("day = %+v, bulk = %d", d, w.BulkCommits)
	}
}

func TestSlowRepoIsReportedNotHidden(t *testing.T) {
	home := t.TempDir()
	for _, name := range []string{"fast", "slow"} {
		if err := os.MkdirAll(filepath.Join(home, name, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	run := func(ctx context.Context, _ string, args ...string) ([]byte, error) {
		if strings.HasSuffix(args[1], "slow") {
			<-ctx.Done() // git is killed when its time is up
			return nil, errors.New("signal: killed")
		}
		return []byte("@aaa\t1765700000\t\n\n 1 file changed, 1 insertion(+)\n"), nil
	}
	c := collector{home: home, git: "git", emails: []string{"me@example.com"}, run: run, repoTimeout: 50 * time.Millisecond}

	w := c.collectWork(context.Background(), time.Unix(1765600000, 0))
	var commits int64
	for _, d := range w.Commits {
		commits += d.Commits
	}
	if commits != 1 {
		t.Errorf("commits = %d, want the fast repo's 1", commits)
	}
	if !strings.Contains(w.GitNote, "1 git folder(s) took too long") {
		t.Errorf("note = %q, want it to say a folder was skipped", w.GitNote)
	}
	if strings.Contains(w.GitNote, "slow") {
		t.Errorf("note = %q names the repo", w.GitNote)
	}
}
