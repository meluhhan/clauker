# Rolling out with Fleet (macOS)

Installs the tracker and the API-key guard on chosen Macs, with nothing
done by hand on the laptop. Each Mac keeps its own data; Fleet only installs
the tracker and doesn't read what it collects. Sending the data to a company
server is the job of a separate uploader, not in this repo. Works on
**Fleet Free**: scripts only.

```
build-release.sh ──► claudetrack-X.Y.Z.tar.gz ──► GitHub release (public, no secrets)
                 └─► claude-tracker-install.sh (URL + SHA-256 baked in)
Fleet: Scripts → claude-tracker-install.sh (root) → download → verify SHA-256 → unpack to
       /Library/Application Support/claudetrack-installer/ → setup.sh as the logged-in user
       claude-tracker-status.sh → health, counts only
       claude-tracker-remove.sh → undo (data and token kept)
```

`setup.sh` ships inside the tarball: the tracker must run in the logged-in
person's session, with files they own, and only a script on the Mac can
find out who that is.

## Before you start

- Fleet scripts must be enabled on the hosts. They are by default on Macs
  with MDM turned on; otherwise the Fleet agent needs `--enable-scripts`.
- macOS 15 or newer (uses the built-in `/usr/bin/jq`).
- The Macs can reach `github.com` over HTTPS.
- Tell the users first: usage counts and cost are collected, never prompts
  or code; prompts containing API keys are blocked. If an uploader will also
  run, say what it sends, who sees it and how long it's kept.

## Steps

1. **Build** (on a Mac with Go): `deploy/fleet/build-release.sh 0.1.7`
   writes `dist/claudetrack-0.1.7.tar.gz` and `dist/claude-tracker-install.sh`.
2. **Publish** the tarball with the command the build prints:
   `gh release create v0.1.7 dist/claudetrack-0.1.7.tar.gz --repo wohlig/claude_tracker`.
   Rebuilding changes the SHA-256, so publish the tarball from the same
   build as the `claude-tracker-install.sh` you hand over.
3. **Upload** to Fleet: Controls → Scripts → Add → `claude-tracker-install.sh`,
   `claude-tracker-status.sh`, `claude-tracker-remove.sh`.
4. **Install, one Mac at a time**
   1. Host → Scripts → `claude-tracker-install.sh` → Run. Output ends with
      `ask <user> to restart Claude Code`.
   2. The user **fully quits** Claude Code and opens it again: Cmd+Q in every
      terminal, VS Code / Cursor / Antigravity window and the Desktop app.
      A session that was already open keeps sending without the token, so the
      tracker refuses it (`status=401` in its log) and nothing is stored.
   3. Host → Scripts → `claude-tracker-status.sh` → `RESULT: OK`. Run it again a few
      minutes later: the row counts go up.
   4. Tell the user: their own dashboard opens with `open ~/"Claude Usage/index.html"`
      (double-click; updates every 15 minutes).
   5. If an uploader is also rolled out, run its install script only after
      `claude-tracker-status.sh` says `RESULT: OK`: it sends what the tracker has stored.

## Check a Mac by hand

Ask the person to run these in Terminal, as themselves (not with sudo):

```sh
# Is it recording? Today's files should exist and their times move while Claude Code is used.
ls -lT ~/"Library/Application Support/claudetrack/data"/{events,metrics}/$(TZ=Asia/Kolkata date +%F).ndjson ~/"Claude Usage/index.html"

# No files today? Check the token helper (the cut hides the token) and the tracker's last lines.
~/.config/claudetrack/otel-headers.sh | cut -c1-24 ; tail -3 ~/Library/Logs/claudetrack/tracker.log
```

| What you see | Meaning | Fix |
|---|---|---|
| Today's files exist, times are recent | Working | Nothing |
| Dashboard exists, no files today, log ends at `listening` | Claude Code not used (or not restarted) since the install | Quit it fully, reopen, send one prompt |
| Log shows `rejected request … status=401` | Claude Code was open during the install and has no token | Quit it fully and reopen; the next lines say `accepted request` |
| Helper prints `{}` | The token file is missing | Run `claude-tracker-install.sh` again |

Only Claude Code is tracked (terminal, IDE extension, Desktop's Code tab), not
claude.ai chat or the Desktop chat.

## Upgrade and remove

- **Upgrade:** build and publish a higher version, replace
  `claude-tracker-install.sh` in Fleet, run it on each Mac. Data and token are kept.
- **Remove:** run `claude-tracker-remove.sh`. Claude Code keeps working; only our
  settings and the hook are removed. An uploader has its own removal.

## When a script fails

| Message | Fix |
|---|---|
| `no one is logged in` | Run again while the user is at their Mac |
| `download failed` | The Mac is offline, or the release isn't published |
| `checksum mismatch` | Nothing was changed. The release and the script are from different builds: rebuild, republish |
| `settings.json is not valid JSON` | The user fixes the file, then run again |
| `port 4318 is already in use by: X` | Find out what X is; nothing was changed |
| `missing command: jq` | macOS older than 15: not supported |
| `claude-tracker-status.sh` shows `hook: MISSING` | Run `claude-tracker-install.sh` again |

## Test locally before Fleet

```bash
deploy/fleet/build-release.sh 0.1.7    # then publish as in step 2
sudo bash dist/claude-tracker-install.sh
deploy/fleet/claude-tracker-status.sh                 # RESULT: OK; files in your home are owned by you
```

## Fleet Premium

Premium can install custom packages instead: `deploy/fleet/build-pkg.sh
0.1.7` builds a `.pkg` with the same payload. Upload it under Software,
install it on the host, then run `setup.sh` from Scripts.
