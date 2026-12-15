#!/usr/bin/env bash
# Builds a macOS package of the payload, for Fleet Premium (custom
# packages). On Fleet Free use build-release.sh instead.
#
# The package only drops files in PAYLOAD. Fleet's setup.sh script then
# installs the tracker for the logged-in user.
#
# Usage: deploy/fleet/build-pkg.sh [VERSION] [OUT_DIR]
set -euo pipefail

readonly VERSION="${1:-0.1.0}"
readonly IDENTIFIER="dev.claudetrack.installer"
readonly PAYLOAD="Library/Application Support/claudetrack-installer"

die() { echo "build-pkg: $*" >&2; exit 1; }
[[ "${VERSION}" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "version must look like 1.2.3, got '${VERSION}'"
for cmd in pkgbuild productbuild shasum; do
  command -v "${cmd}" >/dev/null || die "missing command: ${cmd}"
done

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
module_root="$(cd "${here}/../.." && pwd)"
out_dir="$(mkdir -p "${2:-${module_root}/dist}" && cd "${2:-${module_root}/dist}" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT

"${here}/stage-payload.sh" "${work}/root/${PAYLOAD}" "${VERSION}"
find "${work}/root" -type d -exec chmod 755 {} +
xattr -cr "${work}/root"

echo "==> Packaging"
export COPYFILE_DISABLE=1
pkgbuild --root "${work}/root" --install-location / --ownership recommended \
  --identifier "${IDENTIFIER}" --version "${VERSION}" "${work}/component.pkg" >/dev/null
# A product archive carries the identifier and version where Fleet reads them.
pkg="${out_dir}/claudetrack-${VERSION}.pkg"
productbuild --package "${work}/component.pkg" --identifier "${IDENTIFIER}" \
  --version "${VERSION}" "${pkg}" >/dev/null

echo "==> ${pkg}"
echo "    sha256 $(shasum -a 256 "${pkg}" | cut -d' ' -f1)"
