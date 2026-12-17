package dashboard

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Work is the person's own git activity: every commit and pull request they
// authored, whether or not Claude helped. It is read from local repos and
// the person's own `gh` login. Only dates and counts: no commit messages,
// code, repo names or paths. It goes into the dashboard files.
type Work struct {
	Commits map[string]*WorkDay `json:"commits"` // by IST date
	// Repos is how many local repos were scanned.
	Repos int `json:"repos"`
	// GitNote and PRNote explain missing numbers, e.g. "gh not installed".
	GitNote string `json:"git_note,omitempty"`
	PRNote  string `json:"pr_note,omitempty"`
	// BulkCommits counts commits too big to be hand-written (imports, data,
	// generated files): they count as commits but not toward line totals.
	BulkCommits int `json:"bulk_commits"`
	// PRsKnown is false when PR counts could not be fetched.
	PRsKnown bool      `json:"prs_known"`
	At       time.Time `json:"-"`
}

// WorkDay is one IST day of the person's own git activity.
type WorkDay struct {
	Commits       int64 `json:"commits"`        // non-merge commits authored
	ClaudeCommits int64 `json:"claude_commits"` // of those, with Claude as co-author
	LinesAdded    int64 `json:"lines_added"`
	LinesRemoved  int64 `json:"lines_removed"`
	PRsOpened     int64 `json:"prs_opened"`
	PRsMerged     int64 `json:"prs_merged"`
}

// CollectOwnWork reads the person's own commits and pull requests of the
// last historyDays days, matched by person (their Claude account email) and
// the email in their git config.
func CollectOwnWork(ctx context.Context, person string, now time.Time) Work {
	home, _ := os.UserHomeDir()
	c := newCollector(home, nil)
	c.emails = workEmails(person, c.gitEmail(ctx))
	w := c.collectWork(ctx, dayOf(now).AddDate(0, 0, -(historyDays-1)))
	w.At = now
	return w
}

// Limits keep a scan harmless on any laptop. The time limits are generous:
// launchd runs the tracker at background priority, where git takes about
// three times as long on a large repo. Receiving data never waits for a scan.
const (
	maxRepos    = 300
	bulkLines   = 5000 // lines changed in one commit beyond which it is bulk
	walkDepth   = 3
	gitTimeout  = 4 * time.Minute
	scanTimeout = 10 * time.Minute
	ghTimeout   = 30 * time.Second
)

// skipDirs are never walked into: large, irrelevant or not source code.
var skipDirs = map[string]bool{
	"node_modules": true, "vendor": true, ".Trash": true, "Library": true,
	"Applications": true, "Pictures": true, "Movies": true, "Music": true,
	"Public": true, ".cache": true, ".npm": true, ".cargo": true, "go": true,
}

// protectedDirs (relative to home) make macOS ask the user for permission.
// A walk never enters them on its own; repos there are found only through
// the folders the person opened in Claude Code.
var protectedDirs = []string{"Desktop", "Documents", "Downloads"}

// collector gathers Work. Its fields are swapped out in tests.
type collector struct {
	home   string
	git    string // path to git, empty if unavailable
	gh     string // path to gh, empty if unavailable
	emails []string
	run    func(ctx context.Context, name string, args ...string) ([]byte, error)
	// repoTimeout caps git in one repo; zero means gitTimeout.
	repoTimeout time.Duration
}

func newCollector(home string, emails []string) collector {
	return collector{home: home, git: findGit(), gh: findTool("gh"), emails: emails, run: runCmd}
}

// collectWork scans repos and fetches PR counts for days since since.
func (c collector) collectWork(ctx context.Context, since time.Time) Work {
	ctx, cancel := context.WithTimeout(ctx, scanTimeout)
	defer cancel()
	w := Work{Commits: map[string]*WorkDay{}, At: time.Now()}
	day := func(t time.Time) *WorkDay {
		k := istDate(t)
		if w.Commits[k] == nil {
			w.Commits[k] = &WorkDay{}
		}
		return w.Commits[k]
	}

	switch {
	case c.git == "":
		w.GitNote = "git is not installed"
	case len(c.emails) == 0:
		w.GitNote = "no email known to match your commits"
	default:
		repos := c.findRepos()
		w.Repos = len(repos)
		seen := map[string]bool{}
		slow := 0
		for _, repo := range repos {
			if ctx.Err() != nil {
				w.GitNote = "scan stopped early (too many repos); counts may be low"
				break
			}
			commits, timedOut := c.repoCommits(ctx, repo, since)
			if timedOut {
				slow++
			}
			for _, cm := range commits {
				if seen[cm.hash] { // the same commit in a clone or worktree
					continue
				}
				seen[cm.hash] = true
				d := day(cm.at)
				d.Commits++
				if cm.added+cm.removed > bulkLines {
					w.BulkCommits++
				} else {
					d.LinesAdded += cm.added
					d.LinesRemoved += cm.removed
				}
				if cm.claude {
					d.ClaudeCommits++
				}
			}
		}
		if slow > 0 && w.GitNote == "" {
			w.GitNote = fmt.Sprintf("%d git folder(s) took too long to read and were skipped; counts may be low", slow)
		}
	}

	switch {
	case c.gh == "":
		w.PRNote = "install the GitHub CLI (gh) and run `gh auth login` to count your PRs"
	default:
		opened, merged, err := c.prs(ctx, since)
		if err != nil {
			w.PRNote = "could not read PRs from GitHub (" + err.Error() + "); run `gh auth status`"
			break
		}
		w.PRsKnown = true
		for _, t := range opened {
			day(t).PRsOpened++
		}
		for _, t := range merged {
			day(t).PRsMerged++
		}
	}
	return w
}

// findRepos returns git repos in the folders the person opened in Claude
// Code and in their home folder, at most walkDepth levels down.
func (c collector) findRepos() []string {
	roots := append(claudeProjects(c.home), c.home)
	found := map[string]bool{}
	var out []string
	for _, root := range roots {
		c.walk(root, 0, func(repo string) bool {
			if !found[repo] {
				found[repo] = true
				out = append(out, repo)
			}
			return len(out) < maxRepos
		})
		if len(out) >= maxRepos {
			break
		}
	}
	sort.Strings(out)
	return out
}

// walk calls add for each repo under dir. It does not look inside repos
// (submodules count with their parent) and stops when add returns false.
func (c collector) walk(dir string, depth int, add func(string) bool) bool {
	if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
		return add(dir)
	}
	if depth >= walkDepth {
		return true
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return true // unreadable: skip quietly
	}
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || skipDirs[name] || (strings.HasPrefix(name, ".") && name != ".config") {
			continue
		}
		child := filepath.Join(dir, name)
		if c.isProtected(child) {
			continue
		}
		if !c.walk(child, depth+1, add) {
			return false
		}
	}
	return true
}

func (c collector) isProtected(dir string) bool {
	for _, p := range protectedDirs {
		if dir == filepath.Join(c.home, p) {
			return true
		}
	}
	return false
}

// claudeProjects lists the folders the person has opened in Claude Code,
// from ~/.claude.json. Only the folder paths are read.
func claudeProjects(home string) []string {
	raw, err := os.ReadFile(filepath.Join(home, ".claude.json"))
	if err != nil {
		return nil
	}
	var cfg struct {
		Projects map[string]json.RawMessage `json:"projects"`
	}
	if json.Unmarshal(raw, &cfg) != nil {
		return nil
	}
	var out []string
	for p := range cfg.Projects {
		if filepath.IsAbs(p) && p != home {
			out = append(out, filepath.Clean(p))
		}
	}
	sort.Strings(out)
	return out
}

type commit struct {
	hash           string
	at             time.Time
	added, removed int64
	claude         bool
}

// repoCommits lists the person's non-merge commits in repo since since.
// Only hashes, times, line counts and co-author names are read; never
// commit messages, file names or code. timedOut is true when git was
// stopped for taking too long, so the repo's commits are missing.
func (c collector) repoCommits(ctx context.Context, repo string, since time.Time) (commits []commit, timedOut bool) {
	limit := c.repoTimeout
	if limit == 0 {
		limit = gitTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	args := []string{"-C", repo, "log", "--all", "--no-merges", "--regexp-ignore-case",
		"--since=" + since.Format(time.RFC3339),
		"--format=@%H%x09%at%x09%(trailers:key=Co-authored-by,valueonly,separator=%x2C)",
		"--shortstat"}
	for _, e := range c.emails {
		args = append(args, "--author="+regexp.QuoteMeta(e))
	}
	out, err := c.run(ctx, c.git, args...)
	if err != nil {
		// Without a timeout: not a usable repo, or git refused. Skip it.
		return nil, errors.Is(ctx.Err(), context.DeadlineExceeded)
	}
	return parseLog(out), false
}

var statRE = regexp.MustCompile(`(\d+) (insertion|deletion)`)

// parseLog reads `git log --format=@hash<TAB>unix<TAB>coauthors --shortstat`.
func parseLog(out []byte) []commit {
	var list []commit
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "@") {
			f := strings.SplitN(line[1:], "\t", 3)
			if len(f) < 2 {
				continue
			}
			sec, err := strconv.ParseInt(f[1], 10, 64)
			if err != nil {
				continue
			}
			cm := commit{hash: f[0], at: time.Unix(sec, 0)}
			if len(f) == 3 {
				co := strings.ToLower(f[2])
				cm.claude = strings.Contains(co, "claude") || strings.Contains(co, "noreply@anthropic.com")
			}
			list = append(list, cm)
			continue
		}
		if len(list) == 0 || !strings.Contains(line, "changed") {
			continue
		}
		for _, m := range statRE.FindAllStringSubmatch(line, -1) {
			n, _ := strconv.ParseInt(m[1], 10, 64)
			if m[2] == "insertion" {
				list[len(list)-1].added += n
			} else {
				list[len(list)-1].removed += n
			}
		}
	}
	return list
}

// prs returns when the person's PRs were opened and merged, using their own
// gh login. Only dates are requested: no titles, repos or links.
func (c collector) prs(ctx context.Context, since time.Time) (opened, merged []time.Time, err error) {
	ctx, cancel := context.WithTimeout(ctx, ghTimeout)
	defer cancel()
	from := since.Format(time.DateOnly)
	opened, err = c.ghDates(ctx, "createdAt", "--author=@me", "--created=>="+from)
	if err != nil {
		return nil, nil, err
	}
	merged, err = c.ghDates(ctx, "closedAt", "--author=@me", "--merged", "--merged-at=>="+from)
	return opened, merged, err
}

func (c collector) ghDates(ctx context.Context, field string, filters ...string) ([]time.Time, error) {
	args := append([]string{"search", "prs", "--limit", "1000", "--json", field}, filters...)
	out, err := c.run(ctx, c.gh, args...)
	if err != nil {
		return nil, errors.New("gh search failed")
	}
	var items []map[string]time.Time
	if err := json.Unmarshal(out, &items); err != nil {
		return nil, fmt.Errorf("unexpected gh output")
	}
	ts := make([]time.Time, 0, len(items))
	for _, it := range items {
		if t := it[field]; !t.IsZero() {
			ts = append(ts, t)
		}
	}
	return ts, nil
}

// runCmd runs a tool without a terminal, so it can never stop to ask for a
// password, and without taking git's index lock.
func runCmd(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C",
		"GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1", "NO_COLOR=1")
	cmd.Stdin = nil
	return cmd.Output()
}

// findGit returns a git that will not pop up an "install developer tools"
// dialog: Homebrew's, or Apple's only when the tools are installed.
func findGit() string {
	if p := findTool("git"); p != "" {
		return p
	}
	if _, err := os.Stat("/Library/Developer/CommandLineTools/usr/bin/git"); err == nil {
		return "/usr/bin/git"
	}
	if out, err := exec.Command("/usr/bin/xcode-select", "-p").Output(); err == nil && len(bytes.TrimSpace(out)) > 0 {
		return "/usr/bin/git"
	}
	return ""
}

// findTool looks in the usual install folders; a background service does
// not get the user's shell PATH.
func findTool(name string) string {
	for _, dir := range []string{"/opt/homebrew/bin", "/usr/local/bin"} {
		p := filepath.Join(dir, name)
		if info, err := os.Stat(p); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return p
		}
	}
	return ""
}

// gitEmail is the person's global git email, if set.
func (c collector) gitEmail(ctx context.Context) string {
	if c.git == "" {
		return ""
	}
	out, err := c.run(ctx, c.git, "config", "--global", "user.email")
	if err != nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(string(out)))
}
