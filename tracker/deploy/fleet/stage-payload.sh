#!/usr/bin/env bash
# Stages the installer payload in DIR: tracker binaries for Apple silicon
# and Intel, the macOS install scripts, the key-guard hook and setup.sh. It
# holds no secrets; each Mac makes its own token during setup. Used by
# build-release.sh (tarball, Fleet Free) and build-pkg.sh (package, Premium).
#
# Usage: deploy/fleet/stage-payload.sh DIR VERSION
set -euo pipefail

die() { echo "stage-payload: $*" >&2; exit 1; }
[[ $# -eq 2 ]] || die "usage: stage-payload.sh DIR VERSION"
readonly root="$1" VERSION="$2"
[[ "${VERSION}" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "version must look like 1.2.3, got '${VERSION}'"
command -v go >/dev/null || die "missing command: go"

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
module_root="$(cd "${here}/../.." && pwd)"
mkdir -p "${root}/bin" "${root}/deploy/macos" "${root}/deploy/hooks"

echo "==> Building binaries ${VERSION}"
for arch in arm64 amd64; do
  (cd "${module_root}" && CGO_ENABLED=0 GOOS=darwin GOARCH="${arch}" \
    go build -trimpath -ldflags="-s -w" -o "${root}/bin/claudetrack-darwin-${arch}" .)
done

echo "==> Staging scripts"
cp "${module_root}/deploy/macos/install.sh" \
   "${module_root}/deploy/macos/uninstall.sh" \
   "${module_root}/deploy/macos/otel-headers.sh" \
   "${module_root}/deploy/macos/managed-settings.json.tmpl" \
   "${module_root}/deploy/macos/"*.plist.tmpl \
   "${root}/deploy/macos/"
cp "${module_root}/deploy/hooks/secret-guard.sh" "${root}/deploy/hooks/"
cp "${here}/setup.sh" "${root}/"
printf '%s\n' "${VERSION}" > "${root}/VERSION"
# Readable by everyone (setup runs install.sh as the user), writable by root.
find "${root}" -type d -exec chmod 755 {} +
find "${root}" -type f -exec chmod 644 {} +
chmod 755 "${root}"/bin/* "${root}"/deploy/macos/*.sh "${root}"/deploy/hooks/*.sh "${root}/setup.sh"
# Drop extended attributes, or archives carry "._" metadata files.
xattr -cr "${root}"
