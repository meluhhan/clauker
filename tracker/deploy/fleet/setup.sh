#!/bin/bash
# Fleet script: installs the Claude Code usage tracker for the person logged
# in on this Mac. claude-tracker-install.sh runs it as root once the payload is in
# place (or Fleet does, after the Premium package). It switches to that
# user, so every file and the background service belong to them. Safe to re-run: it upgrades in place and keeps the
# data and the token.
set -euo pipefail

readonly PAYLOAD="/Library/Application Support/claudetrack-installer"

die() { echo "setup: $*" >&2; exit 1; }

[[ "$(id -u)" -eq 0 ]] || die "run by Fleet as root"
[[ -x "${PAYLOAD}/deploy/macos/install.sh" ]] || die "payload missing: ${PAYLOAD}; run claude-tracker-install.sh instead"

user="$(stat -f %Su /dev/console)"
case "${user}" in
  ''|root|loginwindow|_mbsetupuser) die "no one is logged in; run again when the user is at their Mac" ;;
esac
uid="$(id -u "${user}")"
home="$(dscl . -read "/Users/${user}" NFSHomeDirectory | awk '{print $2}')"
[[ -d "${home}" ]] || die "home folder not found for ${user}"

# Stop before changing anything if the settings file is broken.
settings="${home}/.claude/settings.json"
if [[ -s "${settings}" ]] && ! /usr/bin/jq -e 'type == "object"' "${settings}" >/dev/null 2>&1; then
  die "${settings} is not valid JSON; ask ${user} to fix it, then re-run"
fi

echo "setup: package $(cat "${PAYLOAD}/VERSION" 2>/dev/null || echo unknown), user ${user}"
cd /
# asuser: run inside the user's login session, so launchctl starts the
# service there. sudo -H: HOME and file ownership are the user's.
launchctl asuser "${uid}" sudo -u "${user}" -H /bin/bash \
  "${PAYLOAD}/deploy/macos/install.sh" --prebuilt "${PAYLOAD}/bin"
echo "setup: ask ${user} to restart Claude Code"
