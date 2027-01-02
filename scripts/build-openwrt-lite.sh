#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
VERSION="${VERSION:-$(tr -d '\r\n' < "$ROOT_DIR/backend/config/version")}"
PKG_RELEASE="${PKG_RELEASE:-1}"
OUT_DIR="${OUT_DIR:-$ROOT_DIR/dist/openwrt-lite}"
BUILD_DIR="${BUILD_DIR:-$ROOT_DIR/dist/build/openwrt-lite}"
STRIP="${STRIP:-strip}"
TAGS="${SUI_LITE_TAGS:-openwrt_lite,with_quic,with_utls,badlinkname,tfogo_checklinkname0}"
LDFLAGS="${SUI_LITE_LDFLAGS:-}"
if [[ -z "$LDFLAGS" ]]; then
	LDFLAGS="-w -s -checklinkname=0 -linkmode external -extldflags '-static'"
fi
DEFAULT_TARGETS=(
	x86_64
	aarch64_generic
	aarch64_cortex-a53
	aarch64_cortex-a72
	arm_cortex-a7_neon-vfpv4
	arm_cortex-a9
	arm_cortex-a15_neon-vfpv4
	mips_24kc
	mipsel_24kc
	mipsel_74kc
	riscv64_generic
)

usage() {
	cat <<'EOF'
Usage:
  scripts/build-openwrt-lite.sh [target ...]
  scripts/build-openwrt-lite.sh all

Targets:
  x86_64
  aarch64_generic, aarch64_cortex-a53, aarch64_cortex-a72
  arm_cortex-a7_neon-vfpv4, arm_cortex-a9, arm_cortex-a15_neon-vfpv4
  mips_24kc, mipsel_24kc, mipsel_74kc
  riscv64_generic

Notes:
  This build uses CGO because the panel currently uses go-sqlite3.
  For cross builds, set CC to a musl cross compiler before running.
EOF
}

set_target_env() {
	OPENWRT_ARCH="$1"
	GOOS=linux
	unset GOARM GOMIPS GO386

	case "$OPENWRT_ARCH" in
		x86_64|amd64)
			OPENWRT_ARCH=x86_64
			GOARCH=amd64
			;;
		i386|i386_pentium4)
			OPENWRT_ARCH=i386_pentium4
			GOARCH=386
			GO386=sse2
			;;
		aarch64|aarch64_generic|aarch64_cortex-a53|aarch64_cortex-a72)
			[[ "$OPENWRT_ARCH" == "aarch64" ]] && OPENWRT_ARCH=aarch64_generic
			GOARCH=arm64
			;;
		armv7|arm_cortex-a7|arm_cortex-a7_neon-vfpv4|arm_cortex-a9|arm_cortex-a15_neon-vfpv4)
			[[ "$OPENWRT_ARCH" == "armv7" ]] && OPENWRT_ARCH=arm_cortex-a7_neon-vfpv4
			GOARCH=arm
			GOARM=7
			;;
		mips_24kc)
			GOARCH=mips
			GOMIPS=softfloat
			;;
		mipsel_24kc|mipsel_74kc)
			GOARCH=mipsle
			GOMIPS=softfloat
			;;
		riscv64|riscv64_generic)
			[[ "$OPENWRT_ARCH" == "riscv64" ]] && OPENWRT_ARCH=riscv64_generic
			GOARCH=riscv64
			;;
		*)
			echo "unsupported OpenWrt target: $OPENWRT_ARCH" >&2
			exit 1
			;;
	esac

	export GOOS GOARCH CGO_ENABLED=1
	[[ -n "${GOARM:-}" ]] && export GOARM || true
	[[ -n "${GOMIPS:-}" ]] && export GOMIPS || true
	[[ -n "${GO386:-}" ]] && export GO386 || true
}

host_target() {
	echo "$(go env GOHOSTOS)/$(go env GOHOSTARCH)"
}

warn_missing_cross_cc() {
	local target="$GOOS/$GOARCH"
	if [[ "$target" != "$(host_target)" && -z "${CC:-}" ]]; then
		echo "warning: CC is not set for CGO cross build $target; CI sets a musl toolchain automatically" >&2
	fi
}

build_binary() {
	local target="$1"
	local bin_dir="$BUILD_DIR/bin/$target"
	local bin_path="$bin_dir/sui"
	mkdir -p "$bin_dir"

	set_target_env "$target"
	warn_missing_cross_cc

	echo "==> Building $OPENWRT_ARCH ($GOOS/$GOARCH${GOARM:+/arm$GOARM}${GOMIPS:+/$GOMIPS})"
	(
		cd "$ROOT_DIR/backend"
		go build -trimpath -buildvcs=false -tags "$TAGS" -ldflags "$LDFLAGS" -o "$bin_path" .
	)
	"$STRIP" "$bin_path" 2>/dev/null || true
}

gzip_tar_dir() {
	local src_dir="$1"
	local out="$2"
	local tar_path="${out%.gz}"
	rm -f "$tar_path" "$out"
	sh "$ROOT_DIR/scripts/package-tar.sh" -C "$src_dir" -cf "$tar_path" .
	if ! gzip -9n "$tar_path" 2>/dev/null; then
		gzip -9 "$tar_path"
	fi
}

write_control_files() {
	local control_dir="$1"
	local installed_size="$2"

	cat > "$control_dir/control" <<EOF
Package: s-ui-lite
Version: ${VERSION}-${PKG_RELEASE}
Architecture: ${OPENWRT_ARCH}
Maintainer: Hhz0823
Section: net
Priority: optional
Depends: ca-bundle
Installed-Size: ${installed_size}
Description: 1S-UI for OpenWrt: panel, proxy client (TUN transparent proxy,
 subscriptions, bypass China), node checks and speed tests, controlled from
 a 1S-UI controller. sing-box only; the agent and web UI run in-process.
EOF

	cat > "$control_dir/postinst" <<'EOF'
#!/bin/sh
[ -n "$IPKG_INSTROOT" ] && exit 0
# install-openwrt.sh starts procd after staging the web UI and overrides.
exit 0
EOF

	cat > "$control_dir/prerm" <<'EOF'
#!/bin/sh
[ -n "$IPKG_INSTROOT" ] && exit 0
/etc/init.d/s-ui-lite stop >/dev/null 2>&1 || true
/etc/init.d/s-ui-lite disable >/dev/null 2>&1 || true
rm -f /www/luci-static/resources/onesui-port.json
exit 0
EOF
	chmod 0755 "$control_dir/postinst" "$control_dir/prerm"
}

# Require exactly the expected files and compare their uncompressed bytes.
verify_tar() {
	local archive="$1" dir="$2" member
	shift 2
	tar -tzf "$archive" | grep -v '/$' | LC_ALL=C sort |
		cmp - <(printf '%s\n' "$@" | LC_ALL=C sort)
	for member in "$@"; do
		tar -xzOf "$archive" "$member" | cmp - "$dir/$member"
	done
}

make_ipk() {
	local target="$1"
	local bin_path="$BUILD_DIR/bin/$target/sui"
	local pkg_dir="$BUILD_DIR/pkg/$OPENWRT_ARCH"
	local rootfs="$pkg_dir/data"
	local control_dir="$pkg_dir/control"
	local archive_dir="$pkg_dir/archive"
	local ipk="$OUT_DIR/s-ui-lite_${VERSION}-${PKG_RELEASE}_${OPENWRT_ARCH}.ipk"

	rm -rf "$pkg_dir"
	mkdir -p "$rootfs/usr/bin" "$rootfs/etc/init.d" "$rootfs/etc/s-ui/db" "$rootfs/usr/lib/s-ui" "$control_dir" "$archive_dir" "$OUT_DIR"
	cp "$bin_path" "$rootfs/usr/bin/sui"
	cp "$ROOT_DIR/packaging/openwrt-lite/files/s-ui-lite.init" "$rootfs/etc/init.d/s-ui-lite"
	cp -R "$ROOT_DIR/packaging/openwrt-lite/files/luci/." "$rootfs/"
	chmod 0755 "$rootfs/usr/bin/sui" "$rootfs/etc/init.d/s-ui-lite"

	local installed_size
	gzip_tar_dir "$rootfs" "$archive_dir/data.tar.gz"
	installed_size="$(gzip -dc "$archive_dir/data.tar.gz" | wc -c | tr -d '[:space:]')"
	write_control_files "$control_dir" "$installed_size"
	gzip_tar_dir "$control_dir" "$archive_dir/control.tar.gz"
	printf '2.0\n' > "$archive_dir/debian-binary"

	verify_tar "$archive_dir/data.tar.gz" "$rootfs" ./usr/bin/sui ./etc/init.d/s-ui-lite \
		./usr/share/luci/menu.d/luci-app-onesui.json ./www/luci-static/resources/view/onesui.js
	verify_tar "$archive_dir/control.tar.gz" "$control_dir" ./control ./postinst ./prerm

	# OpenWrt ipkg-build uses a gzip-compressed tar with these three names.
	local members=(./debian-binary ./control.tar.gz ./data.tar.gz)
	sh "$ROOT_DIR/scripts/package-tar.sh" -C "$archive_dir" -czf "$ipk" "${members[@]}"
	verify_tar "$ipk" "$archive_dir" "${members[@]}"
	echo "==> Wrote $ipk"
}

# make_tarball writes the same files for systems without opkg (OpenWrt
# with apk, or installing by hand): install-openwrt.sh unpacks it.
make_tarball() {
	local target="$1"
	local bin_path="$BUILD_DIR/bin/$target/sui"
	local stage="$BUILD_DIR/tar/$OPENWRT_ARCH/s-ui-lite"
	local tarball="$OUT_DIR/s-ui-openwrt-${OPENWRT_ARCH}.tar.gz"
	rm -rf "$BUILD_DIR/tar/$OPENWRT_ARCH"
	mkdir -p "$stage" "$OUT_DIR"
	cp "$bin_path" "$stage/sui"
	cp "$ROOT_DIR/packaging/openwrt-lite/files/s-ui-lite.init" "$stage/s-ui-lite.init"
	cp -R "$ROOT_DIR/packaging/openwrt-lite/files/luci" "$stage/"
	chmod 0755 "$stage/sui" "$stage/s-ui-lite.init"
	printf '%s\n' "$VERSION" > "$stage/VERSION"
	rm -f "$tarball"
	sh "$ROOT_DIR/scripts/package-tar.sh" -C "$BUILD_DIR/tar/$OPENWRT_ARCH" -czf "$tarball" s-ui-lite
	echo "==> Wrote $tarball"
}

# Allow offline pack checks to reuse the real functions without compiling.
[[ "${BASH_SOURCE[0]}" == "$0" ]] || return 0

targets=()
while (($#)); do
	case "$1" in
		--skip-frontend)
			echo "warning: --skip-frontend is obsolete; the web UI ships separately as s-ui-frontend.tar.gz" >&2
			;;
		-h|--help)
			usage
			exit 0
			;;
		all)
			targets+=("${DEFAULT_TARGETS[@]}")
			;;
		*)
			targets+=("$1")
			;;
	esac
	shift
done

if ((${#targets[@]} == 0)); then
	targets=(x86_64)
fi

mkdir -p "$OUT_DIR" "$BUILD_DIR"

for target in "${targets[@]}"; do
	build_binary "$target"
	make_ipk "$target"
	make_tarball "$target"
done
