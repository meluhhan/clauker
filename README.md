# claude-track

Tracks how a team uses **Claude Code**: who uses it, how much, which models, what it costs, and what it produces (commits, PRs, lines changed, accepted edits). It also flags usage that wastes money.

It also stops API keys from being pasted into Claude Code: a hook blocks the prompt on the laptop and alerts the tracker, without the key ever leaving the machine.

It works from Claude Code's built-in OpenTelemetry. Nobody launches Claude differently, and no GitHub or repo access is needed: commits and PRs come from Claude Code's own counters. Only metadata is stored, never prompts, responses or code.

```
Claude Code (terminal, VS Code / Antigravity / Cursor extension, Desktop Code tab)
   │  OTLP/HTTP, bearer token
   ▼
tracker (Go)  ──▶  allowlist + strip content  ──▶  append-only NDJSON (fsync)  ──▶  DuckDB SQL report
```

**Status:** the local, single-machine version is built, tested and running (below); it's verified on the terminal, an IDE extension and Claude Desktop's Code tab. For a team, Fleet installs the same tracker on each Mac ([steps](tracker/deploy/fleet/README.md)); a pilot on a handful of Macs is running, with the uploader sending to a company server. The tracker itself sends no usage off the laptop; a separate uploader, not in this repo, can read its files ([format](tracker/README.md#stored-files)) and send them to a company server.

## Quick start (macOS)

Requirements: Go, `jq`, and `duckdb` (for the report).

```sh
cd tracker
deploy/macos/install.sh      # background service + Claude Code settings, no sudo
# restart any open Claude Code sessions, then just work
./report.sh "$HOME/Library/Application Support/claudetrack/data" 7
```

What `install.sh` does:
1. builds the tracker;
2. runs it as a launchd service that starts at login, restarts on crash and listens on `127.0.0.1:4318`;
3. creates a private token;
4. installs the key-guard hook;
5. adds the telemetry keys and the hook to `~/.claude/settings.json`, backing it up first. Your own hooks are kept.

`deploy/macos/uninstall.sh` reverses all of this and keeps your data.

## What the report shows

| Section | Examples |
|---|---|
| Per person | sessions, requests, cost, % Opus, commits, PRs, lines added, edit accept %, cost per commit and per PR, active minutes |
| Usage quality | cache-hit %, starting context size, Opus used for light sessions, error % and rate limits, blocked tool calls |
| By surface | sessions, requests and cost per surface: terminal, IDE/SDK, Desktop |
| Secrets blocked | who tried to paste which kind of key, and how often (never the key itself) |
| Tips | "Opus used for 3 light sessions costing $0.75: use Sonnet or Haiku" · "Sessions start with ~49k tokens: disable unused MCP servers" |
| Data checks | event cost vs metric cost (they should match), suspect timestamps, unknown users |

## Design choices

- **Metadata only.** Events and attributes are allowlisted. Prompt, response and tool-input fields are dropped even if someone turns content logging on. Unknown fields are counted, never stored.
- **Never breaks Claude Code.** If the tracker is down, Claude runs normally (tested); only that period's data is lost.
- **Durable:**
  - rows are fsync'd before the tracker replies 200, and it replies 503 with `Retry-After` when storage fails;
  - a torn last line is repaired on start;
  - writes are refused when free disk space runs low.
- **Correct counts:**
  - each row has a SHA-256 dedupe key, so retries are never double-counted;
  - metrics use delta temporality, and cumulative is converted if it shows up;
  - days are counted in IST, and clock skew is flagged.
- **Key guard:**
  - a `UserPromptSubmit` hook blocks prompts holding API keys or private keys, matching exact key shapes only;
  - only the session id and key type are sent, to a strict 1 KB endpoint;
  - it fails open, so a broken hook never blocks work;
  - optional instant chat-webhook alert.
- **Secure by default:**
  - a bearer token is checked in constant time;
  - the token lives in a 0600 file. It's not in argv, the plist or the settings; Claude Code gets it from a headers helper;
  - the tracker refuses to listen off loopback without a token;
  - body size and decompressed size are capped, and the server has timeouts.

Note: if your organization pushes **server-managed settings** from the Claude admin console, Claude Code ignores `/Library/Application Support/ClaudeCode/managed-settings.json`, because only one managed source is used. That's why the installer writes user settings. For a team rollout, put the same `env` block in the admin console's managed settings instead.

## Layout

| Path | What |
|---|---|
| `tracker/main.go` | Flags, token loading, HTTP server, clean shutdown |
| `tracker/internal/receiver` | OTLP/HTTP handler: auth, limits, protobuf and JSON, gzip |
| `tracker/internal/rows` | Flattens OTLP into privacy-safe rows, allowlists, dedupe keys |
| `tracker/internal/store` | Append-only daily NDJSON with fsync, torn-line repair and a low-disk guard |
| `tracker/internal/pipeline` | Wires receiver → rows → store |
| `tracker/internal/logfile` | Size-capped log file that rotates itself (10 MiB + one old copy) |
| `tracker/internal/notify` | Optional chat-webhook alerts for blocked keys |
| `tracker/deploy/hooks/` | Key-guard hook script and the tests that run it |
| `tracker/sql/` | DuckDB load, insights and report |
| `tracker/deploy/macos/` | LaunchAgent, headers helper, install and uninstall |
| `tracker/deploy/fleet/` | Fleet rollout to chosen Macs (scripts only, Fleet Free) |

More detail: [tracker/README.md](tracker/README.md).

## Develop

```sh
cd tracker
gofmt -l . && go vet ./... && staticcheck ./... && go test -race -cover ./...
```

The tests run on sanitized real Claude Code exports (`internal/rows/testdata`). Real captures (`fixtures/`) and usage data (`data/`) hold work emails and are git-ignored.
