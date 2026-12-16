#!/usr/bin/env bash
# Installs the Claude Code usage tracker as a per-user background service
# (launchd LaunchAgent) and adds the telemetry keys and the key-guard hook to
# the user's Claude Code settings (~/.claude/settings.json), so every Claude
# Code on this Mac reports to it and refuses prompts holding API keys. Safe
# to re-run: it upgrades in place.
#
# Why user settings and not /Library/.../managed-settings.json: when the org
# has server-managed settings in the Claude admin console, Claude Code uses
# only that managed source ("first-wins") and ignores the local file. User
# settings still apply underneath it.
#
# Usage: deploy/macos/install.sh [--prebuilt DIR] [--remote https://HOST]
#   --prebuilt DIR  use ready binaries (DIR/claudetrack-darwin-arm64 or
#                   -amd64) instead of building with Go; used by the Fleet
#                   package, so the Mac needs no Go toolchain.
#   --remote URL    shared tracker mode: Claude Code reports to the shared
#                   tracker at URL instead of one on this Mac, and an hourly
#                   job sends the person's own git activity (counts only)
#                   there. Needs the shared token: $CLAUDETRACK_TOKEN, or
#                   typed in when asked. No local server or dashboard.
set -euo pipefail

readonly LABEL="com.wohlig.claudetrack"
readonly ADDR="127.0.0.1:4318"
readonly APP_DIR="${HOME}/Library/Application Support/claudetrack"
readonly BIN="${APP_DIR}/bin/claudetrack"
readonly DATA_DIR="${APP_DIR}/data"
readonly SETTINGS_OUT="${APP_DIR}/managed-settings.json"
readonly CONF_DIR="${HOME}/.config/claudetrack"
readonly TOKEN_FILE="${CONF_DIR}/token"
readonly HELPER="${CONF_DIR}/otel-headers.sh"
readonly GUARD="${CONF_DIR}/secret-guard.sh"
readonly LOG_DIR="${HOME}/Library/Logs/claudetrack"
# Pilot aid: the personal dashboard (CSV + index.html) the tracker keeps fresh.
readonly DASH_DIR="${HOME}/Claude Usage"
readonly PLIST="${HOME}/Library/LaunchAgents/${LABEL}.plist"
readonly USER_SETTINGS="${HOME}/.claude/settings.json"

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
readonly here
readonly module_root="${here}/../.."
readonly domain="gui/$(id -u)"

die() { echo "install: $*" >&2; exit 1; }
step() { echo "==> $*"; }

# render TEMPLATE OUT KEY=VALUE...: replaces @KEY@ with VALUE. Values must
# not contain characters that would break sed, XML or JSON.
render() {
  local template="$1" out="$2" expr=() pair key value
  shift 2
  for pair in "$@"; do
    key="${pair%%=*}" value="${pair#*=}"
    [[ "${value}" != *[\|\&\<\>\"\\]* ]] || die "unsafe character in ${key}: ${value}"
    expr+=(-e "s|@${key}@|${value}|g")
  done
  sed "${expr[@]}" "${template}" > "${out}"
  ! grep -q '@[A-Z_]*@' "${out}" || die "unrendered placeholder in ${out}"
}

prebuilt="" remote=""
while (($#)); do
  case "$1" in
    --prebuilt) [[ $# -ge 2 ]] || die "--prebuilt needs a directory"; prebuilt="$2"; shift 2 ;;
    --remote) [[ $# -ge 2 ]] || die "--remote needs an address"; remote="${2%/}"; shift 2 ;;
    *) die "unknown argument: $1 (usage: install.sh [--prebuilt DIR] [--remote https://HOST])" ;;
  esac
done
# The token travels with every request: never in clear text.
[[ -z "${remote}" || "${remote}" =~ ^https://[A-Za-z0-9.-]+(:[0-9]+)?$ ]] || die "--remote must be https://HOST, got: ${remote}"

[[ "$(uname -s)" == "Darwin" ]] || die "macOS only"
# Everything here belongs to the user; run as root it would create
# root-owned files in their home and a service in the wrong session.
[[ "$(id -u)" -ne 0 ]] || die "run as the user, not root (Fleet: use deploy/fleet/setup.sh)"
needed=(launchctl plutil curl openssl lsof jq)
[[ -n "${prebuilt}" ]] || needed+=(go)
for cmd in "${needed[@]}"; do
  command -v "${cmd}" >/dev/null || die "missing command: ${cmd}"
done
if [[ -n "${prebuilt}" ]]; then
  case "$(uname -m)" in
    arm64) arch=arm64 ;;
    x86_64) arch=amd64 ;;
    *) die "unsupported CPU: $(uname -m)" ;;
  esac
  prebuilt_bin="${prebuilt}/claudetrack-darwin-${arch}"
  [[ -f "${prebuilt_bin}" && -r "${prebuilt_bin}" ]] || die "no prebuilt binary at ${prebuilt_bin}"
fi
[[ "${HELPER}" != *" "* ]] || die "home directory path contains a space: ${HOME}"

step "Installing tracker binary"
mkdir -p "${APP_DIR}/bin" "${DATA_DIR}" "${LOG_DIR}" "$(dirname "${PLIST}")"
chmod 700 "${APP_DIR}" "${DATA_DIR}" "${LOG_DIR}"
tmp_bin="$(mktemp "${APP_DIR}/bin/.claudetrack.XXXXXX")"
trap 'rm -f "${tmp_bin}"' EXIT
if [[ -n "${prebuilt}" ]]; then
  cp "${prebuilt_bin}" "${tmp_bin}"
else
  (cd "${module_root}" && go build -trimpath -o "${tmp_bin}" .)
fi
chmod 755 "${tmp_bin}"
# A broken or wrong-CPU binary fails here, before anything is replaced.
"${tmp_bin}" -h >/dev/null 2>&1 || die "tracker binary does not run: ${tmp_bin}"

step "Token and headers helper"
mkdir -p "${CONF_DIR}" && chmod 700 "${CONF_DIR}"
if [[ -n "${remote}" ]]; then
  # The shared tracker's token, the same for everyone; never on the command line.
  token="${CLAUDETRACK_TOKEN:-}"
  if [[ -z "${token}" && -t 0 ]]; then
    read -rsp "    Shared tracker token: " token && echo
  fi
  [[ ${#token} -ge 16 && ${#token} -le 512 && "${token}" != *[!A-Za-z0-9_-]* ]] || die "the shared token is missing or malformed (set CLAUDETRACK_TOKEN or type it when asked)"
  (umask 077 && printf '%s\n' "${token}" > "${TOKEN_FILE}")
  unset token
  echo "    saved the shared token in ${TOKEN_FILE}"
elif [[ ! -s "${TOKEN_FILE}" ]]; then
  (umask 077 && openssl rand -hex 32 > "${TOKEN_FILE}")
  echo "    created ${TOKEN_FILE}"
fi
chmod 600 "${TOKEN_FILE}"
install -m 700 "${here}/otel-headers.sh" "${HELPER}"
[[ "$("${HELPER}")" == '{"Authorization":"Bearer '* ]] || die "headers helper did not produce a token header"

step "Key guard hook"
install -m 700 "${here}/../hooks/secret-guard.sh" "${GUARD}"
# A clean prompt must pass silently, or every prompt would be blocked.
guard_out="$(printf '{"session_id":"x","prompt":"hello"}' | "${GUARD}" 2>&1)" || die "key guard blocked a clean prompt"
[[ -z "${guard_out}" ]] || die "key guard printed output for a clean prompt: ${guard_out}"

step "Stopping old service (if any)"
launchctl bootout "${domain}/${LABEL}" 2>/dev/null || true
for _ in 1 2 3 4 5 6 7 8 9 10; do
  launchctl print "${domain}/${LABEL}" >/dev/null 2>&1 || break
  sleep 0.5
done
if [[ -z "${remote}" ]] && lsof -nP -iTCP:"${ADDR##*:}" -sTCP:LISTEN >/dev/null 2>&1; then
  die "port ${ADDR##*:} is already in use by: $(lsof -nP -iTCP:"${ADDR##*:}" -sTCP:LISTEN | awk 'NR==2{print $1" (pid "$2")"}')"
fi
mv -f "${tmp_bin}" "${BIN}"

if [[ -n "${remote}" ]]; then
  step "Hourly git activity job ${LABEL}"
  render "${here}/${LABEL}.push.plist.tmpl" "${PLIST}" \
    "BIN=${BIN}" "REMOTE=${remote}" "TOKEN_FILE=${TOKEN_FILE}" "LOG_DIR=${LOG_DIR}"
  plutil -lint -s "${PLIST}" || die "invalid plist ${PLIST}"
  launchctl bootstrap "${domain}" "${PLIST}"

  step "Shared tracker check"
  if [[ "$(curl -s --max-time 10 "${remote}/healthz" || true)" == "ok" ]]; then
    echo "    ${remote} is up"
  else
    echo "    warning: ${remote} did not answer; usage is sent once it does" >&2
  fi
  endpoint="${remote}"
else
  step "Starting service ${LABEL}"
  render "${here}/${LABEL}.plist.tmpl" "${PLIST}" \
    "BIN=${BIN}" "ADDR=${ADDR}" "DATA_DIR=${DATA_DIR}" \
    "TOKEN_FILE=${TOKEN_FILE}" "LOG_DIR=${LOG_DIR}" "DASH_DIR=${DASH_DIR}"
  plutil -lint -s "${PLIST}" || die "invalid plist ${PLIST}"
  launchctl bootstrap "${domain}" "${PLIST}"

  step "Health check"
  status=""
  for _ in $(seq 1 20); do
    status="$(curl -s -o /dev/null -w '%{http_code}' -X POST "http://${ADDR}/v1/logs" || true)"
    [[ "${status}" == "401" ]] && break
    sleep 0.5
  done
  [[ "${status}" == "401" ]] || die "tracker not answering (got '${status}'); see ${LOG_DIR}/tracker.log and launchd.log"
  echo "    tracker is up and refuses unauthenticated requests"
  endpoint="http://${ADDR}"
fi

step "Claude Code settings"
render "${here}/managed-settings.json.tmpl" "${SETTINGS_OUT}" \
  "ENDPOINT=${endpoint}" "HEADERS_HELPER=${HELPER}" "GUARD=${GUARD}"
plutil -convert xml1 -o /dev/null "${SETTINGS_OUT}" || die "invalid JSON ${SETTINGS_OUT}"

mkdir -p "$(dirname "${USER_SETTINGS}")"
[[ -s "${USER_SETTINGS}" ]] || echo '{}' > "${USER_SETTINGS}"
jq -e 'type == "object"' "${USER_SETTINGS}" >/dev/null || die "${USER_SETTINGS} is not a JSON object; fix it first"
# Replace any earlier copy of our hook and keep the user's own hooks.
merged="$(jq --slurpfile m "${SETTINGS_OUT}" --arg guard "${GUARD}" '
  .env = ((.env // {}) + $m[0].env)
  | .otelHeadersHelper = $m[0].otelHeadersHelper
  | .hooks.UserPromptSubmit = (
      [(.hooks.UserPromptSubmit // [])[] | select([.hooks[]?.command] | index($guard) | not)]
      + $m[0].hooks.UserPromptSubmit)' "${USER_SETTINGS}")"
if [[ "${merged}" == "$(jq . "${USER_SETTINGS}")" ]]; then
  echo "    ${USER_SETTINGS} already set"
else
  cp -p "${USER_SETTINGS}" "${USER_SETTINGS}.bak-claudetrack"
  tmp_settings="$(mktemp "${USER_SETTINGS}.XXXXXX")"
  printf '%s\n' "${merged}" > "${tmp_settings}"
  chmod 600 "${tmp_settings}"
  mv -f "${tmp_settings}" "${USER_SETTINGS}"
  echo "    updated ${USER_SETTINGS} (backup: ${USER_SETTINGS}.bak-claudetrack)"
fi

echo
echo "Done. Restart any open Claude Code sessions; new ones report automatically."
if [[ -n "${remote}" ]]; then
  echo "Your usage appears in Wohlig One (My work > Claude usage) within about 15 minutes."
else
  echo "Your usage dashboard: open \"${DASH_DIR}/index.html\" (updates every 15 minutes)."
fi
