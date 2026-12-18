#!/bin/bash
# Fleet script: health of the tracker for the logged-in user. Prints counts
# and timestamps only, never emails or row contents.
set -uo pipefail

readonly LABEL="com.wohlig.claudetrack"

user="$(stat -f %Su /dev/console)"
case "${user}" in
  ''|root|loginwindow|_mbsetupuser) echo "claude-tracker-status: no one is logged in"; exit 1 ;;
esac
uid="$(id -u "${user}")"
home="$(dscl . -read "/Users/${user}" NFSHomeDirectory | awk '{print $2}')"
app="${home}/Library/Application Support/claudetrack"
ok=1

echo "user:     ${user}"
echo "package:  $(cat "/Library/Application Support/claudetrack-installer/VERSION" 2>/dev/null || echo 'not installed')"

state="$(launchctl print "gui/${uid}/${LABEL}" 2>/dev/null | awk -F'= ' '/^\tstate/{print $2; exit}')"
echo "service:  ${state:-not loaded}"
[[ "${state}" == "running" ]] || ok=0

code="$(curl -s -o /dev/null -m 3 -w '%{http_code}' -X POST http://127.0.0.1:4318/v1/logs)"
echo "port:     ${code} (401 = up and locked)"
[[ "${code}" == "401" ]] || ok=0

settings="${home}/.claude/settings.json"
if /usr/bin/jq -e '[.hooks.UserPromptSubmit[]?.hooks[]?.command] | any(contains("claudetrack/secret-guard.sh"))' "${settings}" >/dev/null 2>&1; then
  echo "hook:     present"
else
  echo "hook:     MISSING"; ok=0
fi
endpoint="$(/usr/bin/jq -r '.env.OTEL_EXPORTER_OTLP_ENDPOINT // "unset"' "${settings}" 2>/dev/null)"
echo "endpoint: ${endpoint}"

for table in metrics events alerts; do
  dir="${app}/data/${table}"
  last="$(ls -1 "${dir}"/*.ndjson 2>/dev/null | tail -1)"
  if [[ -n "${last}" ]]; then
    echo "${table}: $(ls -1 "${dir}"/*.ndjson | wc -l | tr -d ' ') days, latest $(basename "${last}" .ndjson) with $(wc -l < "${last}" | tr -d ' ') rows, updated $(stat -f '%Sm' -t '%Y-%m-%d %H:%M' "${last}")"
  else
    echo "${table}: no rows yet"
  fi
done

log="${home}/Library/Logs/claudetrack/tracker.log"
[[ -f "${log}" ]] && echo "errors:   $(grep -c 'level=ERROR' "${log}") in current log"

if ((ok)); then echo "RESULT: OK"; else echo "RESULT: PROBLEM"; exit 1; fi
