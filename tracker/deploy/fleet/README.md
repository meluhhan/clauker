# Rolling out with Fleet (macOS)

Installs the tracker and the API-key guard on chosen Macs, with nothing
done by hand on the laptop. Each Mac keeps its own data until the shared
(GKE) tracker is live.

```
build-pkg.sh ──► claudetrack-X.Y.Z.pkg ──► Fleet: Software → install (root)
                                              drops files in /Library/Application Support/claudetrack-installer/
             setup.sh ──► Fleet: Scripts → run (root) → installs for the logged-in user
             status.sh ─► Fleet: Scripts → run → health, counts only
             remove.sh ─► Fleet: Scripts → run → undo (data and token kept)
```

Two steps because the package has no idea who is logged in, and the
tracker must run in that person's session with files they own.

## Before you start

- Fleet scripts must be enabled on the hosts. They are by default on Macs
  with MDM turned on; otherwise the Fleet agent needs `--enable-scripts`.
- macOS 15 or newer (uses the built-in `/usr/bin/jq`).
- Tell the users first: usage counts and cost are collected, never prompts
  or code; prompts containing API keys are blocked.

## Steps

1. **Build** (on a Mac with Go): `deploy/fleet/build-pkg.sh 0.1.0`
   writes `dist/claudetrack-0.1.0.pkg` and prints its SHA-256.
2. **Upload**
   - Software → Add software → Custom package → the `.pkg`. No install or
     post-install script needed.
   - Scripts → Add → `setup.sh`, `status.sh`, `remove.sh`.
3. **Install, one Mac at a time**
   1. Host → Software → claudetrack → Install. Wait for "Installed".
   2. Host → Scripts → `setup.sh` → Run. Output ends with
      `ask <user> to restart Claude Code`.
   3. The user restarts Claude Code.
   4. Host → Scripts → `status.sh` → `RESULT: OK`. Run it again a few
      minutes later: the row counts go up.
   5. Tell the user: their own dashboard is `~/Claude Usage/index.html`
      (double-click; updates every 15 minutes).

## Upgrade and remove

- **Upgrade:** build a higher version, upload, install, run `setup.sh`
  again. It upgrades in place and keeps data and token.
- **Remove:** run `remove.sh`, then uninstall the package if wanted.
  Claude Code keeps working; only our settings and the hook are removed.

## When a script fails

| Message | Fix |
|---|---|
| `no one is logged in` | Run again while the user is at their Mac |
| `package not installed` | Install the package first (step 3.1) |
| `settings.json is not valid JSON` | The user fixes the file, then run again |
| `port 4318 is already in use by: X` | Find out what X is; nothing was changed |
| `missing command: jq` | macOS older than 15: not supported |
| `status.sh` shows `hook: MISSING` | Run `setup.sh` again |

## Test locally before Fleet

```bash
deploy/fleet/build-pkg.sh 0.1.0
sudo installer -pkg dist/claudetrack-0.1.0.pkg -target /
sudo deploy/fleet/setup.sh
deploy/fleet/status.sh        # RESULT: OK; files in your home are owned by you
```
