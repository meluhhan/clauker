#!/usr/bin/env bash
# Stops and removes the tracker service. Keeps the collected data and the
# token, so a reinstall picks up where it left off.
#
# Usage: deploy/macos/uninstall.sh
set -euo pipefail

readonly LABEL="com.wohlig.claudetrack"
readonly APP_DIR="${HOME}/Library/Application Support/claudetrack"
readonly PLIST="${HOME}/Library/LaunchAgents/${LABEL}.plist"
readonly USER_SETTINGS="${HOME}/.claude/settings.json"
readonly GUARD="${HOME}/.config/claudetrack/secret-guard.sh"
readonly SYSTEM_SETTINGS="/Library/Application Support/ClaudeCode/managed-settings.json"

launchctl bootout "gui/$(id -u)/${LABEL}" 2>/dev/null || true
rm -f "${PLIST}" "${APP_DIR}/bin/claudetrack"
echo "Service stopped and removed. Data kept in: ${APP_DIR}/data"
echo "The dashboard folder ~/Claude Usage is kept; delete it if you no longer want it."

# Stop Claude Code reporting: drop only the keys and the hook install.sh
# added; the user's own hooks stay.
if [[ -f "${USER_SETTINGS}" ]] && jq -e --arg guard "${GUARD}" \
    '(.otelHeadersHelper // "" | contains("claudetrack"))
     or ([.hooks.UserPromptSubmit[]?.hooks[]?.command] | index($guard))' "${USER_SETTINGS}" >/dev/null 2>&1; then
  tmp="$(mktemp "${USER_SETTINGS}.XXXXXX")"
  jq --arg guard "${GUARD}" 'del(.otelHeadersHelper)
      | if .hooks.UserPromptSubmit then
          .hooks.UserPromptSubmit |= [.[] | select([.hooks[]?.command] | index($guard) | not)]
          | if .hooks.UserPromptSubmit == [] then del(.hooks.UserPromptSubmit) else . end
          | if .hooks == {} then del(.hooks) else . end
        else . end
      | .env |= (del(.CLAUDE_CODE_ENABLE_TELEMETRY, .OTEL_METRICS_EXPORTER, .OTEL_LOGS_EXPORTER,
                     .OTEL_EXPORTER_OTLP_PROTOCOL, .OTEL_EXPORTER_OTLP_ENDPOINT,
                     .OTEL_METRIC_EXPORT_INTERVAL, .OTEL_LOGS_EXPORT_INTERVAL))
      | if (.env // {}) == {} then del(.env) else . end' "${USER_SETTINGS}" > "${tmp}"
  chmod 600 "${tmp}"
  mv -f "${tmp}" "${USER_SETTINGS}"
  echo "Removed telemetry keys and the key guard from ${USER_SETTINGS}"
fi
rm -f "${GUARD}"

if [[ -e "${SYSTEM_SETTINGS}" ]] && grep -q 'claudetrack' "${SYSTEM_SETTINGS}"; then
  echo
  echo "To stop Claude Code reporting, run:"
  echo "  sudo rm \"${SYSTEM_SETTINGS}\""
fi
