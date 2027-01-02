#!/usr/bin/env bash
# Assemble the exact installers used by the desktop build. Never rebuild them here.
set -euo pipefail
export LC_ALL=C
if [[ $# != 1 && ( $# != 2 || ${2:-} != --defer-android ) ]]; then
  echo "Usage: package-offline.sh ASSET_DIRECTORY [--defer-android]" >&2
  exit 1
fi
assets=$(cd "$1" && pwd)
cd "$(dirname "$0")/.."
version=$(tr -d '[:space:]' < backend/config/version)
name="1s-ui-$version"
archive="$name-full.zip"
if [[ ${2:-} == --defer-android ]]; then
  [[ "$version" == 1.9.1 ]] || { echo "Android deferral is only for v1.9.1" >&2; exit 1; }
  name="$name-offline-no-android"
  archive="$name.zip"
fi
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
stage="$tmp/$name"
mkdir -p "$stage"/{Linux,Desktop,OpenWrt,Agent}

sha256() {
  if command -v sha256sum >/dev/null 2>&1; then
    LC_ALL=C sha256sum "$@"
  else
    LC_ALL=C shasum -a 256 "$@"
  fi
}

for arch in amd64 arm64 386 armv5 armv6 armv7 s390x; do
  cp "$assets/1s-ui-linux-$arch.run" "$stage/Linux/"
  cp "$assets/s-ui-agent-linux-$arch.tar.gz" "$assets/s-ui-agent-monitor-linux-$arch.tar.gz" "$stage/Agent/"
done
cp scripts/deploy.sh "$stage/Linux/"
cp install-agent.sh "$stage/Agent/"
cp "$assets/1s-ui-desktop-$version-"{macos-arm64,windows-x64}.zip "$stage/Desktop/"
macos_zip="$stage/Desktop/1s-ui-desktop-$version-macos-arm64.zip"
windows_zip="$stage/Desktop/1s-ui-desktop-$version-windows-x64.zip"
python3 - "$macos_zip" <<'PY'
import struct, sys, zipfile

# Only a thin, little-endian 64-bit ARM Mach-O can match both fields.
member = "1S-UI.app/Contents/MacOS/1S-UI"
with zipfile.ZipFile(sys.argv[1]) as zf, zf.open(member) as stream:
    header = stream.read(32)
if len(header) < 32 or struct.unpack_from("<II", header) != (0xFEEDFACF, 0x0100000C):
    sys.exit("Expected an arm64-only macOS executable in " + sys.argv[1])
PY
for arch in amd64 arm64; do
  run="1s-ui-linux-$arch.run"
  unzip -p "$macos_zip" "1S-UI.app/Contents/Resources/$run" | cmp - "$stage/Linux/$run"
  unzip -p "$windows_zip" "Resources/$run" | cmp - "$stage/Linux/$run"
done
if [[ ${2:-} == --defer-android ]]; then
  cp docs/openwrt-lite.md "$stage/"
else
  mkdir "$stage/Android"
  apk=1s-ui-monitor-android.apk
  if [[ "$version" == *-preview.* ]]; then apk=1s-ui-monitor-android-preview.apk; fi
  cp "$assets/$apk" "$stage/Android/"
fi
cp install-openwrt.sh "$assets/s-ui-frontend.tar.gz" "$stage/OpenWrt/"
for target in \
  x86_64 \
  aarch64_generic \
  aarch64_cortex-a53 \
  aarch64_cortex-a72 \
  arm_cortex-a7_neon-vfpv4 \
  arm_cortex-a9 \
  arm_cortex-a15_neon-vfpv4 \
  mips_24kc \
  mipsel_24kc \
  mipsel_74kc \
  riscv64_generic; do
  cp "$assets/s-ui-openwrt-$target.tar.gz" "$assets/s-ui-lite_${version}-1_${target}.ipk" "$stage/OpenWrt/"
done
printf 'v%s\n' "$version" > "$stage/OpenWrt/VERSION"
cp LICENSE docs/deployment.md docs/desktop.md "$stage/"
notes="docs/release-${version%%[-Q]*}.md"
if [[ -f "$notes" ]]; then cp "$notes" "$stage/README.md"; fi

for dir in Linux Agent OpenWrt; do
  (cd "$stage/$dir" && sha256 * > SHA256SUMS)
done
(cd "$stage" && sha256 LICENSE *.md */* > SHA256SUMS)
(cd "$tmp" && zip -q -0 -X -r "$archive" "$name")
mv "$tmp/$archive" "$assets/"
