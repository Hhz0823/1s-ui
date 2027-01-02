#!/bin/sh
# 1S-UI for OpenWrt: the panel with sing-box, the PassWall-style proxy
# client, node checks and speed tests, optionally bound to a controller.
#
#   sh install-openwrt.sh [--panel URL --key KEY] [--name NAME]
#                         [--version VERSION] [--mirror auto|github|cn|URL]
#                         [--port 2095] [--no-web] [--insecure]
#   sh install-openwrt.sh --bundle DIR [--check] [--no-web]
#   sh install-openwrt.sh --uninstall [--purge]
#
# Runs on OpenWrt 21.02 and later (opkg or apk) with BusyBox ash.

set -e

REPO="Hhz0823/1s-ui"
BUILTIN_MIRRORS="https://ghfast.top/ https://gh-proxy.com/ https://ghproxy.net/"
SERVICE=/etc/init.d/s-ui-lite
DATA_DIR=/etc/s-ui
WEB_DIR=/usr/share/s-ui/web
LUCI_MENU=/usr/share/luci/menu.d/luci-app-onesui.json
LUCI_RES=/www/luci-static/resources

panel=""
key=""
name=""
version=""
local_dir=""
check=0
line="${SUI_MIRROR:-auto}"
port=""
web=1
insecure=false
uninstall=0
purge=0

say() { printf '%s\n' "$*"; }
die() { printf 'Error: %s\n' "$*" >&2; exit 1; }

usage() {
	cat <<'EOF'
Usage: sh install-openwrt.sh [--panel URL --key KEY] [--name NAME] [--version VERSION]
                             [--mirror auto|github|cn|URL] [--port PORT] [--no-web] [--insecure]
       sh install-openwrt.sh --bundle DIR [--check] [--no-web]
       sh install-openwrt.sh --uninstall [--purge]

--bundle DIR          use VERSION, SHA256SUMS and local packages without fetching a release
--check               check a local bundle for this architecture without installing it
--panel URL --key KEY  bind this router to the 1S-UI controller at URL with the
                       enrollment key shown on the controller's server page
--name NAME            the name the router gets on the controller (default: hostname)
--port PORT            web and API port on the LAN (default 2095)
--no-web               skip the web UI (manage the router from the controller only)
--mirror               download line: auto (GitHub, mirrors when it is slow),
                       github, cn (mainland China mirrors first) or a mirror prefix
EOF
}

while [ $# -gt 0 ]; do
	case "$1" in
		--panel) panel="${2:-}"; shift 2 ;;
		--key) key="${2:-}"; shift 2 ;;
		--name) name="${2:-}"; shift 2 ;;
		--check) check=1; shift ;;
		--bundle) [ -d "${2:-}" ] || die "--bundle requires a directory"
			local_dir=$(CDPATH= cd -- "$2" && pwd -P) || exit 1; shift 2 ;;
		--version) version="${2:-}"; shift 2 ;;
		--mirror) line="${2:-}"; shift 2 ;;
		--mirror=*) line="${1#--mirror=}"; shift ;;
		--port) port="${2:-}"; [ -n "$port" ] || die "missing --port"; shift 2 ;;
		--no-web) web=0; shift ;;
		--insecure) insecure=true; shift ;;
		--uninstall) uninstall=1; shift ;;
		--purge) purge=1; shift ;;
		-h|--help) usage; exit 0 ;;
		*) usage >&2; die "unknown option $1" ;;
	esac
done

if [ "$check" = 1 ]; then
	[ -n "$local_dir" ] || die "--check requires --bundle DIR"
else
	[ "$(id -u)" = 0 ] || die "run this installer as root"
	[ -f /etc/openwrt_release ] || die "this installer is for OpenWrt; on Debian, Ubuntu or fnOS use install.sh"
fi
if [ -n "$local_dir" ]; then
	[ "$uninstall" = 0 ] || die "--bundle cannot be used with --uninstall"
	[ -z "$version" ] || die "--bundle reads VERSION from the directory"
	[ -s "$local_dir/VERSION" ] || die "missing VERSION"
	version=$(cat "$local_dir/VERSION")
	[ -n "$version" ] || die "empty VERSION"
	line=github
fi

if [ "$uninstall" = 1 ]; then
	[ -x "$SERVICE" ] && { "$SERVICE" stop >/dev/null 2>&1 || true; "$SERVICE" disable >/dev/null 2>&1 || true; }
	if command -v opkg >/dev/null 2>&1 && opkg list-installed 2>/dev/null | grep -q '^s-ui-lite '; then
		opkg remove s-ui-lite >/dev/null 2>&1 || true
	fi
	rm -f /usr/bin/sui "$SERVICE"
	rm -f "$LUCI_MENU" "$LUCI_RES/view/onesui.js" "$LUCI_RES/onesui-port.json" "$DATA_DIR/.no-web"
	rm -rf "$WEB_DIR"
	rm -f /var/run/s-ui/control.sock /var/run/s-ui/api-port /var/run/s-ui/api-listen
	rmdir /usr/lib/s-ui /var/run/s-ui 2>/dev/null || true
	[ "$purge" = 1 ] && rm -rf "$DATA_DIR"
	say "1S-UI removed.$( [ "$purge" = 1 ] || printf ' Settings are kept in %s (use --purge to delete them).' "$DATA_DIR")"
	exit 0
fi

if [ -n "$panel$key" ]; then
	echo "$panel" | grep -Eq "^https?://[^[:space:]'\"\\\\#]+$" ||
		die "--key needs the controller address in --panel, for example https://panel.example.com:2095/app/"
	echo "$key" | grep -Eq '^[A-Za-z0-9_-]{32,128}$' || die "invalid enrollment key; copy it again from the controller"
fi
validate_port() {
	case "$1" in
		""|0*|*[!0-9]*|??????*) die "invalid port" ;;
	esac
	[ "$1" -le 65535 ] || die "invalid port"
}
[ -z "$port" ] || validate_port "$port"

# --- downloads ---------------------------------------------------------

have() { command -v "$1" >/dev/null 2>&1; }

# fetch URL FILE [SECONDS]
fetch() {
	if have curl; then
		curl -fsSL --connect-timeout 15 --max-time "${3:-300}" -o "$2" "$1"
	elif have uclient-fetch; then
		uclient-fetch -q -T "${3:-300}" -O "$2" "$1"
	else
		wget -q -T "${3:-300}" -O "$2" "$1"
	fi
}

# post URL BODY: prints the response
post() {
	skip=""
	if have curl; then
		[ "$insecure" = true ] && skip=--insecure
		curl -fsS --max-time 20 ${skip:+"$skip"} -H 'Content-Type: application/json' --data "$2" "$1"
	elif have uclient-fetch; then
		[ "$insecure" = true ] && skip=--no-check-certificate
		uclient-fetch -q -T 20 ${skip:+"$skip"} --post-data="$2" -O - "$1"
	else
		[ "$insecure" = true ] && skip=--no-check-certificate
		wget -q -T 20 ${skip:+"$skip"} --header='Content-Type: application/json' --post-data="$2" -O - "$1"
	fi
}

case "$line" in
	github) sources="-" ;;
	cn) sources="$BUILTIN_MIRRORS -" ;;
	http://*|https://*) case "$line" in */) ;; *) line="$line/" ;; esac; sources="$line - $BUILTIN_MIRRORS" ;;
	*)
		if fetch "https://github.com/$REPO/releases/latest" /dev/null 10 2>/dev/null; then
			sources="- $BUILTIN_MIRRORS"
		else
			say "GitHub is unreachable; using the mainland China mirrors."
			sources="$BUILTIN_MIRRORS -"
		fi
		;;
esac

# release_get NAME FILE: downloads a release asset, trying each source.
release_get() {
	if [ -n "$local_dir" ]; then
		[ -f "$local_dir/$1" ] && cp "$local_dir/$1" "$2"
		return $?
	fi
	for source in $sources; do
		[ "$source" = "-" ] && source=""
		if fetch "${source}https://github.com/$REPO/releases/download/$version/$1" "$2"; then
			return 0
		fi
	done
	return 1
}

tmp=$(mktemp -d /tmp/1s-ui.XXXXXX)
trap 'rm -rf "$tmp"' EXIT

if [ -z "$version" ]; then
	if fetch "https://api.github.com/repos/$REPO/releases/latest" "$tmp/latest.json" 20 2>/dev/null; then
		version=$(jsonfilter -i "$tmp/latest.json" -e '@.tag_name' 2>/dev/null || true)
	fi
	if [ -z "$version" ]; then
		for source in $sources; do
			[ "$source" = "-" ] && source=""
			if fetch "${source}https://github.com/$REPO/releases/latest" "$tmp/latest.html" 30 2>/dev/null; then
				version=$(grep -oE "/$REPO/releases/tag/[^\"'?#<> ]+" "$tmp/latest.html" | head -n1 | sed 's#.*/releases/tag/##')
				[ -n "$version" ] && break
			fi
		done
	fi
	[ -n "$version" ] || die "could not find the latest release; pass --version"
fi
case "$version" in v*) ;; *) version="v$version" ;; esac
echo "$version" | grep -Eq '^v[0-9A-Za-z._-]+$' || die "invalid version $version"

# --- architecture --------------------------------------------------------

arch=""
if have opkg; then
	arch=$(opkg print-architecture 2>/dev/null | awk '$1 == "arch" && $2 != "all" && $2 != "noarch" { a = $2 } END { print a }')
elif have apk; then
	arch=$(apk --print-arch 2>/dev/null || true)
fi
[ -n "$arch" ] || arch=$(uname -m)
case "$arch" in
	x86_64) target=x86_64 ;;
	aarch64_cortex-a53|aarch64_cortex-a72|aarch64_generic) target="$arch" ;;
	aarch64*|arm64) target=aarch64_generic ;;
	arm_cortex-a9*) target=arm_cortex-a9 ;;
	arm_cortex-a15*) target=arm_cortex-a15_neon-vfpv4 ;;
	arm_cortex-a*|armv7*) target=arm_cortex-a7_neon-vfpv4 ;;
	mips_*|mips) target=mips_24kc ;;
	mipsel_74kc) target=mipsel_74kc ;;
	mipsel_*|mipsel) target=mipsel_24kc ;;
	riscv64*) target=riscv64_generic ;;
	*) die "no 1S-UI build for architecture $arch" ;;
esac
if [ "$check" = 1 ]; then
	say "Checking 1S-UI $version for $arch ($target)…"
else
	say "Installing 1S-UI $version for $arch ($target)…"
	memory=$(awk '/^MemTotal:/ { print int($2 / 1024) }' /proc/meminfo)
	[ "${memory:-0}" -lt 200 ] && say "Note: this router has ${memory} MB of RAM; 256 MB or more is recommended."
fi

# --- install -------------------------------------------------------------

have sha256sum || die "sha256sum is required"
[ "$check" = 1 ] || have jsonfilter || die "jsonfilter is required to validate the panel response"
sums="$tmp/SHA256SUMS"
release_get SHA256SUMS "$sums" || die "could not read SHA256SUMS"
verify() {
	expected=$(awk -v n="$1" '$2 == n || $2 == "*" n { print tolower($1); exit }' "$sums")
	[ -n "$expected" ] || die "checksum missing for $1"
	actual=$(sha256sum "$2" | awk '{ print $1 }')
	[ "$actual" = "$expected" ] || die "checksum mismatch for $1"
}

web_ready=0
if [ "$web" = 1 ]; then
	if release_get s-ui-frontend.tar.gz "$tmp/web.tar.gz"; then
		verify s-ui-frontend.tar.gz "$tmp/web.tar.gz"
		mkdir "$tmp/web"
		tar -xzf "$tmp/web.tar.gz" -C "$tmp/web"
		[ -f "$tmp/web/index.html" ] || die "web package is missing index.html"
		web_ready=1
	else
		[ -z "$local_dir" ] || die "missing s-ui-frontend.tar.gz; use --no-web for a controller-only installation"
		say "Could not download the web UI; the router can still be managed from the controller."
	fi
fi

# Inspect members without installing anything or running package scripts.
check_ipk() {
	[ "$(dd if="$1" bs=2 count=1 2>/dev/null)" = "$(printf '\037\213')" ] ||
		die "invalid IPK: expected OpenWrt gzip tar"
	members=$(tar -tzf "$1") || die "unreadable IPK"
	[ "$members" = "$(printf '%s\n' ./debian-binary ./control.tar.gz ./data.tar.gz)" ] ||
		die "unexpected IPK members"
	[ "$(tar -xzOf "$1" ./debian-binary)" = 2.0 ] || die "invalid IPK format version"
	for part in control data; do
		tar -xzOf "$1" "./$part.tar.gz" > "$tmp/$part.tar.gz" || die "invalid IPK $part"
		tar -tzf "$tmp/$part.tar.gz" > "$tmp/$part.list" || die "invalid IPK $part archive"
	done
	[ "$(grep -v '/$' "$tmp/control.list" | LC_ALL=C sort)" = "$(printf '%s\n' ./control ./postinst ./prerm)" ] ||
		die "unexpected IPK control files"
	[ "$(grep -v '/$' "$tmp/data.list" | LC_ALL=C sort)" = "$(printf '%s\n' ./etc/init.d/s-ui-lite ./usr/bin/sui \
		./usr/share/luci/menu.d/luci-app-onesui.json ./www/luci-static/resources/view/onesui.js)" ] ||
		die "unexpected IPK data files"
	size=$(gunzip -c < "$tmp/data.tar.gz" | wc -c | tr -d '[:space:]')
	[ "$size" -gt 0 ] || die "empty IPK data"
	tar -xzOf "$tmp/control.tar.gz" ./control > "$tmp/control" || die "missing IPK control"
	awk -v ver="${version#v}-1" -v cpu="$arch" -v bytes="$size" '
		/^Package:/ { p++; if ($0 != "Package: s-ui-lite") bad=1 }
		/^Version:/ { v++; if ($0 != "Version: " ver) bad=1 }
		/^Architecture:/ { a++; if ($0 != "Architecture: " cpu) bad=1 }
		/^Installed-Size:/ { n++; if ($0 != "Installed-Size: " bytes) bad=1 }
		END { exit (bad || p!=1 || v!=1 || a!=1 || n!=1) }
	' "$tmp/control" || die "wrong IPK package, version, architecture or installed size"
}

checked() {
	if [ "$check" = 1 ]; then
		say "Verified $version for $target. No changes made."
		exit 0
	fi
}
ipk="s-ui-lite_${version#v}-1_${arch}.ipk"
if have opkg && [ "$target" = "$arch" ] && release_get "$ipk" "$tmp/$ipk" 2>/dev/null; then
	verify "$ipk" "$tmp/$ipk"
	check_ipk "$tmp/$ipk"
	checked
	[ -x "$SERVICE" ] && "$SERVICE" stop >/dev/null 2>&1 || true
	opkg install --force-reinstall --force-downgrade "$tmp/$ipk" >/dev/null || die "opkg could not install $ipk"
else
	bundle="s-ui-openwrt-${target}.tar.gz"
	release_get "$bundle" "$tmp/$bundle" || die "could not read $bundle"
	verify "$bundle" "$tmp/$bundle"
	tar -xzf "$tmp/$bundle" -C "$tmp"
	luci="$tmp/s-ui-lite/luci"
	if [ "$web_ready" = 1 ]; then
		[ -s "$luci$LUCI_MENU" ] && [ -s "$luci$LUCI_RES/view/onesui.js" ] || die "missing LuCI files"
	fi
	[ -f "$tmp/s-ui-lite/sui" ] && [ -f "$tmp/s-ui-lite/s-ui-lite.init" ] || die "incomplete package"
	if [ -n "$local_dir" ]; then
		[ "$(cat "$tmp/s-ui-lite/VERSION")" = "${version#v}" ] || die "package version mismatch"
	fi
	checked
	[ -x "$SERVICE" ] && "$SERVICE" stop >/dev/null 2>&1 || true
	mkdir -p /usr/bin /etc/init.d "$DATA_DIR/db" /usr/lib/s-ui
	cp "$tmp/s-ui-lite/sui" /usr/bin/sui.new && chmod 0755 /usr/bin/sui.new && mv -f /usr/bin/sui.new /usr/bin/sui
	cp "$tmp/s-ui-lite/s-ui-lite.init" "$SERVICE" && chmod 0755 "$SERVICE"
	if [ "$web_ready" = 1 ]; then
		mkdir -p "${LUCI_MENU%/*}" "$LUCI_RES/view"
		cp "$luci$LUCI_RES/view/onesui.js" "$LUCI_RES/view/onesui.js"
		cp "$luci$LUCI_MENU" "$LUCI_MENU"
	fi
fi

mkdir -p "$DATA_DIR"
if [ "$web_ready" = 1 ]; then
	rm -rf "$WEB_DIR.new" && mkdir -p "$WEB_DIR.new"
	cp -R "$tmp/web/." "$WEB_DIR.new/"
	rm -rf "$WEB_DIR" && mv "$WEB_DIR.new" "$WEB_DIR"
	rm -f "$DATA_DIR/.no-web"
else
	touch "$DATA_DIR/.no-web"
	rm -f "$LUCI_RES/onesui-port.json"
fi

# Kernel modules for the transparent proxy; the panel reports what is missing.
if [ -z "$local_dir" ] && { [ ! -e /dev/net/tun ] || [ ! -d /sys/module/nft_queue ]; }; then
	if have opkg; then
		opkg update >/dev/null 2>&1 || true
		opkg install kmod-tun kmod-nft-queue kmod-inet-diag kmod-netlink-diag >/dev/null 2>&1 || true
	elif have apk; then
		apk add kmod-tun kmod-nft-queue kmod-inet-diag kmod-netlink-diag >/dev/null 2>&1 || true
	fi
	[ -e /dev/net/tun ] || say "Note: kmod-tun is not installed; the transparent proxy needs it (opkg install kmod-tun)."
fi

if [ -n "$port" ]; then
	touch "$DATA_DIR/env"
	sed -i '/^SUI_API_PORT=/d' "$DATA_DIR/env"
	printf '\nSUI_API_PORT=%s\n' "$port" >> "$DATA_DIR/env"
fi

# --- controller ------------------------------------------------------------

if [ -n "$panel" ]; then
	[ -n "$name" ] || name=$(uci -q get system.@system[0].hostname 2>/dev/null || cat /proc/sys/kernel/hostname)
	name=$(printf '%s' "$name" | tr -d '\000-\037"\\' | cut -c1-80)
	[ -n "$name" ] || name=openwrt
	say "Connecting to the 1S-UI controller…"
	response=$(post "${panel%/}/agent/v1/enroll" "{\"code\":\"$key\",\"name\":\"$name\"}") ||
		die "the controller rejected the key; check the address and that the key was not regenerated"
	panel_url=$(printf '%s' "$response" | jsonfilter -e '@.obj.panel_url' 2>/dev/null || true)
	token=$(printf '%s' "$response" | jsonfilter -e '@.obj.token' 2>/dev/null || true)
	echo "$panel_url" | grep -Eq '^https?://[^[:space:]]+$' && echo "$token" | grep -Eq '^[A-Za-z0-9_-]{32,128}$' ||
		die "the controller returned an invalid answer"
	umask 077
	{
		echo "SUI_AGENT_PANEL=$panel_url"
		echo "SUI_AGENT_TOKEN=$token"
		echo "SUI_AGENT_INTERVAL=15s"
		echo "SUI_AGENT_INSECURE=$insecure"
	} > "$DATA_DIR/agent.env"
	umask 022
fi

"$SERVICE" enable >/dev/null 2>&1 || true
"$SERVICE" restart >/dev/null 2>&1 || "$SERVICE" start

api_port=$(cat /var/run/s-ui/api-port) || die "missing panel port"
validate_port "$api_port"
listen=$(cat /var/run/s-ui/api-listen) || die "missing panel address"
case "$listen" in
	0.0.0.0|::)
		probe=127.0.0.1
		[ "$listen" != :: ] || probe='[::1]'
		lan=$(uci -q get network.lan.ipaddr 2>/dev/null | cut -d/ -f1)
		[ -n "$lan" ] || lan=192.168.1.1 ;;
	*)
		# Never probe an arbitrary host from an override. Only use an assigned local IP.
		ip addr show | awk -v addr="$listen" '
			$1 == "inet" || $1 == "inet6" { split($2, a, "/"); if (a[1] == addr) found=1 }
			END { exit !found }' || die "SUI_API_LISTEN must be an assigned local IP"
		case "$listen" in *:*) probe="[$listen]" ;; *) probe="$listen" ;; esac
		lan="$probe" ;;
esac
# setup-status also returns HTTP 200 on application errors. Check the
# unauthenticated response for both a new panel and an existing installation.
panel_ready() {
	url="http://$probe:$api_port/api/setup-status"
	if have curl; then
		code=$(curl -q --noproxy '*' -sS --max-time 3 -o "$tmp/status" -w '%{http_code}' "$url") || return 1
		[ "$code" = 200 ] || return 1
	elif have uclient-fetch; then
		uclient-fetch -q -Y off -T 3 -O "$tmp/status" "$url" || return 1
	else
		wget -q -Y off -T 3 -O "$tmp/status" "$url" || return 1
	fi
	[ "$(jsonfilter -i "$tmp/status" -e '@.success')" = true ] || return 1
	[ "$(jsonfilter -i "$tmp/status" -e '@.obj.authenticated')" = false ] || return 1
	case "$(jsonfilter -i "$tmp/status" -e '@.obj.required')" in
		true|false) return 0 ;;
		*) return 1 ;;
	esac
}

i=0
until panel_ready 2>/dev/null; do
	i=$((i + 1))
	[ "$i" -lt 15 ] || die "1S-UI did not return a valid setup status on $probe:$api_port; see: logread -e sui"
	sleep 1
done

say ""
say "1S-UI $version is running."
[ "$web_ready" = 1 ] && say "  Web UI: http://$lan:$api_port/  (LuCI: 1S-UI)"
[ -n "$panel" ] && say "  Bound to the controller: the router appears under its servers as \"$name\"."
say "  Proxy client: open 客户端代理 (Proxy client) on the router or on the controller."
