#!/bin/sh
# Claude Code UserPromptSubmit hook: blocks a prompt that contains an API key
# or private key, then tells the tracker which kind of key it was.
#
# What leaves the laptop: the session id and the key kind. Never the key,
# never the prompt.
#
# Safety rules:
#   - Fails open: if anything here breaks, the prompt goes through (exit 0).
#   - Prints nothing to stdout: Claude Code adds a hook's stdout to the
#     prompt as context.
#   - Exit 2 blocks the prompt; Claude Code shows stderr to the user.
#
# The tracker endpoint is $OTEL_EXPORTER_OTLP_ENDPOINT (the same one the
# telemetry uses), else the local tracker. The token comes from
# ~/.config/claudetrack/token, else from $OTEL_EXPORTER_OTLP_HEADERS.

input=$(cat) || exit 0

# has PATTERN: true if the hook input matches the extended regex PATTERN.
has() { printf '%s' "$input" | grep -Eq -e "$1"; }

# Shapes are deliberately exact, so ordinary text is never blocked.
kind=""
if has 'sk-ant-(api|admin)[0-9]{2}-[A-Za-z0-9_-]{20,}'; then
  kind=anthropic
elif has 'sk-(proj|svcacct|admin)-[A-Za-z0-9_-]{20,}|sk-[A-Za-z0-9]{20}T3BlbkFJ[A-Za-z0-9]{20}'; then
  kind=openai
elif printf '%s' "$input" | grep -Eo '(AKIA|ASIA)[0-9A-Z]{16}' | grep -vq 'EXAMPLE$'; then
  kind=aws # AWS's documented sample key ends in EXAMPLE and is allowed
elif has 'gh[pousr]_[A-Za-z0-9]{36}|github_pat_[A-Za-z0-9_]{22,}'; then
  kind=github
elif has 'xox[abprs]-[A-Za-z0-9-]{10,}'; then
  kind=slack
elif has 'AIza[0-9A-Za-z_-]{35}'; then
  kind=google
elif has '-----BEGIN ([A-Z]+ )*PRIVATE KEY-----'; then
  kind=private_key
fi
[ -n "$kind" ] || exit 0

case "$kind" in
  anthropic)   label="an Anthropic API key" ;;
  openai)      label="an OpenAI API key" ;;
  aws)         label="an AWS access key" ;;
  github)      label="a GitHub token" ;;
  slack)       label="a Slack token" ;;
  google)      label="a Google API key" ;;
  private_key) label="a private key" ;;
esac

# Tell the tracker. Best effort: a failure here must not unblock the prompt
# or delay it for long.
session=$(printf '%s' "$input" |
  sed -n 's/.*"session_id"[[:space:]]*:[[:space:]]*"\([A-Za-z0-9-]\{1,128\}\)".*/\1/p' | head -n 1)
token=$(tr -d '[:space:]' < "${HOME}/.config/claudetrack/token" 2>/dev/null)
if [ -z "$token" ]; then
  token=$(printf '%s' "${OTEL_EXPORTER_OTLP_HEADERS:-}" | sed 's/%20/ /g' |
    sed -n 's/.*Authorization=Bearer  *\([A-Za-z0-9_-]*\).*/\1/p')
fi
case "$token" in *[!A-Za-z0-9_-]*) token="" ;; esac
endpoint="${OTEL_EXPORTER_OTLP_ENDPOINT:-http://127.0.0.1:4318}"
url="${endpoint%/}/v1/alerts/secret"
body=$(printf '{"session_id":"%s","kind":"%s"}' "$session" "$kind")

if command -v curl >/dev/null 2>&1; then
  # The token goes to curl on stdin (-K -), so it never shows in the
  # process list.
  printf 'header = "Authorization: Bearer %s"\n' "$token" |
    curl -s -o /dev/null --max-time 2 -K - -X POST \
      -H 'Content-Type: application/json' --data-raw "$body" "$url" >/dev/null 2>&1
fi

printf 'Blocked: this prompt looks like it contains %s. Remove it and send again. If the key is real, rotate it now.\n' "$label" >&2
exit 2
