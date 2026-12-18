# claudetrack (local)

A Claude Code usage tracker for one Mac.
- It runs 24/7 as a background service.
- Every Claude Code on the machine reports to it automatically: terminal, VS Code/Antigravity extensions, and the Code tab in Claude Desktop.
- It stores metadata only: tokens, cost, model, commits, PRs, lines changed, and edit and tool decisions. Never prompts, responses or code.

For a team, Fleet installs this same tracker on each Mac (see `deploy/fleet/README.md`). It sends no usage anywhere itself. A separate uploader, not in this repo, can read the [stored files](#stored-files) and send them to a company server.

```
login → launchd starts tracker (restarts on crash)
Claude Code starts → reads ~/.claude/settings.json → telemetry on → otel-headers.sh adds token
  → POST 127.0.0.1:4318/v1/{metrics,logs} → flatten + strip content → fsync'd NDJSON → report.sh
```

## Install

```sh
deploy/macos/install.sh
```

The script:
1. builds the binary;
2. creates the token (`~/.config/claudetrack/token`, mode 0600) if it's missing;
3. installs the LaunchAgent `com.wohlig.claudetrack` and starts it;
4. checks that the tracker answers;
5. merges the telemetry keys into `~/.claude/settings.json`, backing it up first.

No sudo is needed. Restart open Claude Code sessions once.

Why user settings and not `/Library/Application Support/ClaudeCode/managed-settings.json`: if your org has server-managed settings in the Claude admin console, Claude Code uses only one managed source ("first-wins"), so it ignores that local file. User settings still apply.

`install.sh --prebuilt DIR` uses ready binaries instead of Go (the Fleet install does this). Re-run `install.sh` at any time to upgrade; it's safe to repeat. To remove the tracker, run `deploy/macos/uninstall.sh`. It removes only the keys it added, and keeps the data and the token.

| What | Where |
|------|-------|
| Binary | `~/Library/Application Support/claudetrack/bin/claudetrack` |
| Data | `~/Library/Application Support/claudetrack/data/{events,metrics,alerts}/YYYY-MM-DD.ndjson` (see [Stored files](#stored-files)) |
| Log | `~/Library/Logs/claudetrack/tracker.log` (rotates at 10 MiB, keeps one `.1`); `launchd.log` gets only startup errors and crashes |
| Token + headers helper | `~/.config/claudetrack/` |
| Service | `~/Library/LaunchAgents/com.wohlig.claudetrack.plist` |

Status: `launchctl print gui/$(id -u)/com.wohlig.claudetrack | grep state`

## Stored files

Other programs may read these files. They must only read them, never change them.

| File | Holds |
|------|-------|
| `data/metrics/YYYY-MM-DD.ndjson` | One row per metric reading: `name`, `value`, `time`, who and which session, labels in `attributes` |
| `data/events/YYYY-MM-DD.ndjson` | One row per event (`api_request`, `tool_result`, ...): tokens, cost in millionths of a dollar (`cost_micros`), durations, sizes |
| `data/alerts/YYYY-MM-DD.ndjson` | One row per prompt the key guard blocked: session and `kind` of key, never the key |
| `~/Claude Usage/usage-daily.csv` | One row per active day, last 90 days |

**Format promise:** every row has `schema_version`, now 1. New fields may be added under 1, so ignore names you don't know. Renaming or removing a field, or changing its meaning, makes it 2. Most fields are left out when zero or empty; a metric's `value` is always there. All fields are listed in `internal/rows/rows.go` and `secret.go`; tests fail if one changes.

**Reading the rows:**
- **Days:** files are named by the UTC day the row was received; the CSV uses IST days. Take the day from `time`, or from `received_at` when `time_suspect` is true.
- **New lines:** files only grow, except that a half-written last line is cut off after a crash. Read only lines that end in a newline. If a file is shorter than where you stopped, read it again from the start.
- **Duplicates:** the same reading can be stored twice. Count each `dedupe_key` once.
- **Adding up metrics:** when `temporality` is `delta` (what Claude Code sends), each `value` is the amount since the last reading, so add them up.
- **Cost and tokens are in both metrics and events.** Use one, never the sum. The CSV and dashboard take cost from the `claude_code.cost.usage` metric, because a request's event can be lost when a short desktop-app run ends before its last log batch is sent (about 0.2–0.5% of cost); days without the metric fall back to the `api_request` events. Request and token counts come from the events. `report.sh` still uses the events and shows the metric beside them as a check.
- **Keep time:** files older than 92 days (by their UTC day) are deleted, checked at start and every 6 hours, so the 90 IST days the CSV shows are always complete. An uploader must send a day before then. `-keep-days 0` keeps everything. Fixtures in `-capture-dir` are never deleted.

**Reading the CSV:**
- It's rewritten every 15 minutes and past days can change, so replace a day, don't add to it. Days older than 90 days drop out.
- Read columns by name: older builds have fewer, and new ones go at the end.
- It doesn't say whose numbers they are. If two Claude accounts are used on one Mac, they're added together; use the rows to tell them apart.
- `my_prs_opened` and `my_prs_merged` are 0 when the GitHub CLI isn't signed in, which means unknown, not none.

## Report

```sh
./report.sh "$HOME/Library/Application Support/claudetrack/data" 7   # last 7 days, IST
```

It shows:
- per person: cost, model mix, commits, PRs, cost per commit and per PR;
- usage quality: cache hits, starting context, Opus on light sessions, errors, denials;
- sessions by surface: `terminal` (interactive CLI), `ide/sdk` (IDE extension panels and `claude -p`, which have no TTY and can't be told apart), `desktop` (Claude Desktop's Code tab);
- secrets blocked by the key guard: person, key type, count;
- tips, a daily view, and data checks (event cost should equal metric cost).

Needs `duckdb`.

## Personal dashboard (pilot, temporary)

The tracker keeps a personal view of the data in `~/Claude Usage/`, rebuilt every 15 minutes:

- `index.html`: open it in any browser (`open ~/"Claude Usage/index.html"`). Your Claude seat and plan as Claude Code reports them (for example "Standard seat · Team plan", with a note when the seat may not fit your use), totals, cost per day by model, where you work, tips, blocked keys, and a daily table. Works offline; the page itself sends nothing.
- `usage-daily.csv`: the same daily numbers for Excel or Numbers.

**Your own commits and PRs** also appear, refreshed hourly, whether or not Claude helped:

- **Commits:** read with `git log` from the folders you opened in Claude Code, plus your home folder 3 levels deep. Desktop, Documents and Downloads are skipped unless opened in Claude Code.
- **Whose commits:** matched by your email, across all branches, with merges left out and clones counted once.
- **Bulk commits:** a commit over 5,000 lines still counts, but its lines don't.
- **PRs:** from `gh search prs --author=@me`, so you need the [GitHub CLI](https://cli.github.com) and `gh auth login`. Without it, the page says so.
- **What is read:** only dates, counts, line stats and the Co-authored-by trailer, which marks Claude-assisted commits. No commit messages, code or repo names.
- **Where it goes:** into these two files only, not the tracker rows. If an uploader is installed and sends `usage-daily.csv`, these counts go with it.

The page is built from `web/` (React, styled like Wohlig One; see `web/README.md`) and embedded in the binary, so it needs no network. It has two views: **My usage**, and **Team**, which on a laptop shows only you.

Both files are readable only by you. Turned on by the `-dashboard-dir` flag; code in `internal/dashboard`.

**To remove it:** delete `internal/dashboard/`, the `-dashboard-dir` flag and its two lines in `main.go`, the two `-dashboard-dir` lines in `deploy/macos/com.wohlig.claudetrack.plist.tmpl`, and the `DASH_DIR` lines in `deploy/macos/install.sh` and `uninstall.sh`. Then reinstall.

## Key guard

`install.sh` also adds a Claude Code `UserPromptSubmit` hook, `~/.config/claudetrack/secret-guard.sh`. It checks each prompt on the laptop before it's sent:
- **Blocks** prompts holding an Anthropic, OpenAI, AWS, GitHub, Slack or Google key, or a private-key block. Only exact key shapes count, so text about "sk-" or "AKIA" passes, and so does AWS's documented sample key.
- **Tells the tracker** at `POST /v1/alerts/secret` with the session id and key type only. The key and the prompt never leave the laptop. The tracker logs `secret blocked`, stores a row in `alerts/`, and names the person when it has already seen telemetry from that session. Otherwise the report matches the session up later.
- **Fails open:** if the script breaks, the prompt goes through. It never prints to stdout, because Claude Code would add that to the prompt.
- **Instant chat alert (optional):** set `CLAUDETRACK_ALERT_WEBHOOK` to an https Google Chat or Slack incoming-webhook URL. Like the token, it's never logged.
- Covers Claude Code only (terminal, IDE extension, Desktop Code tab). claude.ai chat and Cowork have no such hook.

## Try it on a colleague's Mac

Ask first. Then:
1. Copy this folder over.
2. Install Go and `jq` (`brew install go jq duckdb`).
3. Run `deploy/macos/install.sh` and restart their Claude Code.

The tracker keeps their data on their laptop; they run `report.sh` there. If you also install an uploader, tell them first what it sends and who sees it. macOS only for now.

## Safety

- **Tracker down:** Claude Code carries on unaffected (tested). That data is lost, never corrupted.
- **Crash:** launchd restarts the tracker within about 10s, and never in a tight loop.
- **Auth:**
  - a bearer token is checked in constant time;
  - the token lives only in a 0600 file. It's not in argv, the plist or the settings file; Claude Code gets it from `otel-headers.sh`;
  - the tracker refuses a token file that other users can read;
  - it refuses to listen off loopback without a token.
- **Durability:**
  - rows are fsync'd before the tracker replies 200, and it replies 503 if storage fails;
  - a torn last line is repaired on start;
  - writes are refused when free disk space drops below 512 MiB;
  - retries are deduped in SQL.
- **Privacy:** allowlisted events and attributes only. Prompt, response and tool-input fields are dropped even if content logging is turned on.

## Develop

```sh
gofmt -l . && go vet ./... && staticcheck ./... && go test -race -cover ./...
go build -o claudetrack . && CLAUDETRACK_TOKEN=dev ./claudetrack -addr 127.0.0.1:8080 -capture-dir fixtures
```

Flags: `-addr` (default `127.0.0.1:4318`), `-data-dir`, `-token-file`, `-log-file` and `-log-max-mb` (default 10), `-capture-dir` (keeps raw requests as fixtures), `-max-body-bytes`, `-min-free-mb`, `-keep-days` (default 92, 0 keeps everything), `-v`. Environment: `CLAUDETRACK_TOKEN`, `CLAUDETRACK_ALERT_WEBHOOK`.

`data/` and `fixtures/` hold real work emails. They're git-ignored: never commit or share them.

| Path | Role |
|------|------|
| `main.go` | Flags, token loading, HTTP server, clean shutdown |
| `internal/receiver` | HTTP handler: auth, size and type checks, OTLP decoding; the strict 1 KB alert route; `GET /healthz` |
| `internal/rows` | Flattens OTLP into privacy-safe rows; allowlists; dedupe keys |
| `internal/store` | Append-only daily NDJSON: fsync, torn-line repair, low-disk guard |
| `internal/pipeline` | receiver → rows → store wiring; keeps fixtures (optional) |
| `internal/logfile` | Size-capped, self-rotating log file |
| `internal/notify` | Optional chat-webhook alerts; the URL is never logged |
| `internal/fixture` | Raw request capture for tests |
| `sql/` | DuckDB load (dedupe, delta conversion), insights, report |
| `deploy/macos/` | LaunchAgent, headers helper, settings template, install and uninstall |
| `deploy/hooks/` | Key-guard hook and its tests (Go tests run the real script) |
| `web/` | The dashboard page (React, Wohlig One look): a portable `claudeusage` module plus a small host. Built into `internal/dashboard/web/index.html` |
| `internal/dashboard` | Pilot aid: personal CSV + offline HTML dashboard (removable) |
| `deploy/fleet/` | Fleet rollout (works on Fleet Free): release builder and the claude-tracker install, status and remove scripts. Steps in its README |
