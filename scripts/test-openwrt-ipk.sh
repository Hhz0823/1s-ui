#!/usr/bin/env bash
# Offline package regression: no cross compiler, root privileges or device.
set -euo pipefail
cd "$(dirname "$0")/.."
work=$(mktemp -d "${TMPDIR:-/tmp}/onesui-ipk.XXXXXX")
trap 'rm -rf "$work"' EXIT
export BUILD_DIR="$work/build" OUT_DIR="$work/bundle" TMPDIR="$work"
source scripts/build-openwrt-lite.sh
set_target_env aarch64_cortex-a53
mkdir -p "$BUILD_DIR/bin/$OPENWRT_ARCH" "$work/bin"
echo fixture > "$BUILD_DIR/bin/$OPENWRT_ARCH/sui"
make_ipk "$OPENWRT_ARCH"
name="s-ui-lite_${VERSION}-1_${OPENWRT_ARCH}.ipk"
file="$OUT_DIR/$name"
printf 'v%s\n' "$VERSION" > "$OUT_DIR/VERSION"
gzip -t "$file"
# GNU tar shows 0/0 and bsdtar shows separate numeric owner/group columns.
for member in ./control.tar.gz ./data.tar.gz; do
	tar -xzOf "$file" "$member" | tar --numeric-owner -tvzf - |
		awk '$2 != "0/0" && !($3 == "0" && $4 == "0") {exit 1}'
done
tar -tzf "$file" | cmp - <(printf '%s\n' ./debian-binary ./control.tar.gz ./data.tar.gz)
bytes=$(tar -xzOf "$file" ./data.tar.gz | gzip -dc | wc -c | tr -d '[:space:]')
tar -xzOf "$file" ./control.tar.gz | tar -xzOf - ./control | grep -Fx "Installed-Size: $bytes"

# Keep --check confined to the fixture even if opkg is installed on the host.
export REAL_MKTEMP="$(command -v mktemp)"
printf '%s\n' '#!/bin/sh' 'exec "$REAL_MKTEMP" -d "$TMPDIR/check.XXXXXX"' > "$work/bin/mktemp"
printf '%s\n' '#!/bin/sh' '[ "$1" = print-architecture ] || exit 99' 'echo "arch aarch64_cortex-a53 100"' > "$work/bin/opkg"
chmod +x "$work/bin/"*
export PATH="$work/bin:$PATH"
check() {
	(cd "$OUT_DIR"; sha256sum "$name" > SHA256SUMS)
	sh install-openwrt.sh --bundle "$OUT_DIR" --check --no-web
}
check
mv "$file" "$work/good"
printf '!<arch>\n' > "$file"
if check; then echo 'accepted ar container' >&2; exit 1; fi
name="s-ui-lite_0.0.1-1_${OPENWRT_ARCH}.ipk"
echo 'v0.0.1' > "$OUT_DIR/VERSION"
cp "$work/good" "$OUT_DIR/$name"
if check; then echo 'accepted mismatched version' >&2; exit 1; fi
echo 'PASS OpenWrt IPK packaging and installer preflight'
