#!/bin/bash
# Fleet script: removes the tracker for the logged-in user. Claude Code keeps
# working; only our telemetry keys and the key guard are taken out. The
# collected data and the token stay, so a reinstall continues where it left
# off. Uninstall the package from Fleet afterwards if wanted.
set -euo pipefail

readonly PAYLOAD="/Library/Application Support/claudetrack-installer"

die() { echo "claude-tracker-remove: $*" >&2; exit 1; }

[[ "$(id -u)" -eq 0 ]] || die "run by Fleet as root"
[[ -x "${PAYLOAD}/deploy/macos/uninstall.sh" ]] || die "package files missing: ${PAYLOAD}; run claude-tracker-install.sh, then this again"
user="$(stat -f %Su /dev/console)"
case "${user}" in
  ''|root|loginwindow|_mbsetupuser) die "no one is logged in; run again when the user is at their Mac" ;;
esac
uid="$(id -u "${user}")"
cd /
launchctl asuser "${uid}" sudo -u "${user}" -H /bin/bash "${PAYLOAD}/deploy/macos/uninstall.sh"
echo "claude-tracker-remove: done for ${user}; ask them to restart Claude Code"
