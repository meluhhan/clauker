#!/usr/bin/env bash
# Builds the macOS package Fleet installs: tracker binaries for Apple
# silicon and Intel plus the install scripts. It holds no secrets; each Mac
# makes its own token during setup.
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
for cmd in go pkgbuild productbuild shasum; do
  command -v "${cmd}" >/dev/null || die "missing command: ${cmd}"
done

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
module_root="$(cd "${here}/../.." && pwd)"
out_dir="$(mkdir -p "${2:-${module_root}/dist}" && cd "${2:-${module_root}/dist}" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT

root="${work}/root/${PAYLOAD}"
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
printf '%s\n' "${VERSION}" > "${root}/VERSION"
# Readable by everyone (setup runs install.sh as the user), writable by root.
find "${work}/root" -type d -exec chmod 755 {} +
find "${work}/root" -type f -exec chmod 644 {} +
chmod 755 "${root}"/bin/* "${root}"/deploy/macos/*.sh "${root}"/deploy/hooks/*.sh

echo "==> Packaging"
# Drop extended attributes, or the package carries "._" metadata files.
xattr -cr "${work}/root"
export COPYFILE_DISABLE=1
pkgbuild --root "${work}/root" --install-location / --ownership recommended \
  --identifier "${IDENTIFIER}" --version "${VERSION}" "${work}/component.pkg" >/dev/null
# A product archive carries the identifier and version where Fleet reads them.
pkg="${out_dir}/claudetrack-${VERSION}.pkg"
productbuild --package "${work}/component.pkg" --identifier "${IDENTIFIER}" \
  --version "${VERSION}" "${pkg}" >/dev/null

echo "==> ${pkg}"
echo "    sha256 $(shasum -a 256 "${pkg}" | cut -d' ' -f1)"
