#!/usr/bin/env bash
# Builds a release for Fleet Free: the payload as a tarball to publish on
# GitHub, and claude-tracker-install.sh, the one script Fleet runs to fetch, verify
# and install it. The tarball holds no secrets.
#
# Usage: deploy/fleet/build-release.sh VERSION [OUT_DIR]
# Then publish: gh release create vVERSION OUT_DIR/claudetrack-VERSION.tar.gz
set -euo pipefail

readonly REPO="wohlig/claude_tracker"

die() { echo "build-release: $*" >&2; exit 1; }
[[ $# -ge 1 ]] || die "usage: build-release.sh VERSION [OUT_DIR]"
readonly VERSION="$1"
[[ "${VERSION}" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "version must look like 1.2.3, got '${VERSION}'"

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
module_root="$(cd "${here}/../.." && pwd)"
out_dir="$(mkdir -p "${2:-${module_root}/dist}" && cd "${2:-${module_root}/dist}" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT

"${here}/stage-payload.sh" "${work}/payload" "${VERSION}"

echo "==> Archiving"
tarball="${out_dir}/claudetrack-${VERSION}.tar.gz"
COPYFILE_DISABLE=1 tar -czf "${tarball}" -C "${work}/payload" --uid 0 --gid 0 .
sha="$(shasum -a 256 "${tarball}" | cut -d' ' -f1)"
url="https://github.com/${REPO}/releases/download/v${VERSION}/claudetrack-${VERSION}.tar.gz"

script="${out_dir}/claude-tracker-install.sh"
sed -e "s|@VERSION@|${VERSION}|g" -e "s|@URL@|${url}|g" -e "s|@SHA256@|${sha}|g" \
  "${here}/claude-tracker-install.sh.tmpl" > "${script}"
chmod 755 "${script}"
! grep -q '@[A-Z0-9]*@' "${script}" || die "unfilled placeholder in ${script}"

echo "==> ${tarball}"
echo "    sha256 ${sha}"
echo "==> ${script}"
echo "Publish: gh release create v${VERSION} '${tarball}' --repo ${REPO} --title 'claudetrack ${VERSION}'"
