#!/usr/bin/env bash
# From a macOS build host with Xcode command line tools and Go. For Windows
# also install MinGW-w64 (amd64). CI may build its native target separately.
set -euo pipefail
cd "$(dirname "$0")/.."
os=${1:-$(go env GOOS)}
case "$os" in
 darwin) arch=${2:-arm64} ;;
 windows) arch=${2:-amd64} ;;
 *) arch= ;;
esac
case "$os/$arch" in
 darwin/arm64|windows/amd64) ;;
 *) echo "usage: $0 darwin arm64 | windows amd64" >&2; exit 2 ;;
esac
out="$PWD/desktop/build/$os-$arch"
tmp=$(mktemp -d)
resource="$PWD/desktop/icon_windows_amd64.syso"
test ! -e "$resource" || { echo "A desktop build is already running" >&2; exit 1; }
cleanup() {
 if [[ -f "$tmp/installed" && -e "$resource" ]]; then unlink "$resource"; fi
 python3 -c 'from pathlib import Path;import sys,shutil;d=Path(sys.argv[1]);assert d.name.startswith("tmp.");shutil.rmtree(d)' "$tmp"
}
trap cleanup EXIT
mkdir -p "$out"
if [[ ${DESKTOP_WEB_READY:-0} != 1 ]]; then
 (cd frontend; if [[ ! -d node_modules ]]; then npm ci; fi; npm run typecheck; ./node_modules/.bin/vite build --mode desktop --emptyOutDir)
 touch desktop/web/.keep
fi
test -f desktop/web/index.html
version=$(tr -d '[:space:]' < backend/config/version)
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+(Q[1-9][0-9]?|-preview\.[1-9][0-9]?)?$ ]] || { echo "Invalid desktop version" >&2; exit 1; }
[[ "$(node -p "require('./frontend/package.json').version")" == "$version" ]] || { echo "Panel and desktop versions differ" >&2; exit 1; }
base_version="${version%%[-Q]*}"
if [[ "$version" =~ ^([0-9]+)\.([0-9]+)\.([0-9]+)(Q([1-9][0-9]?))?$ ]]; then
 win_build_num=$(( 10#${BASH_REMATCH[5]:-0} ))
 bundle_version=$(( (10#${BASH_REMATCH[1]} * 10000 + 10#${BASH_REMATCH[2]} * 100 + 10#${BASH_REMATCH[3]}) * 100 + win_build_num ))
elif [[ "$version" =~ ^([0-9]+)\.([0-9]+)\.([0-9]+)-preview\.([1-9][0-9]?)$ ]]; then
 win_build_num=$(( 10#${BASH_REMATCH[4]} ))
 bundle_version=$(( (10#${BASH_REMATCH[1]} * 10000 + 10#${BASH_REMATCH[2]} * 100 + 10#${BASH_REMATCH[3]}) * 100 + win_build_num ))
else
 echo "Unsupported desktop bundle version: $version" >&2; exit 1
fi
bundle=com.onesui.desktop
if [[ "$version" == *-preview.* ]]; then bundle+=.preview; fi
iconset="$tmp/1S-UI.iconset"
mkdir -p "$iconset"
for n in 16 32 128 256 512;do
 for scale in 1 2;do
  suffix=""; if [[ "$scale" == 2 ]];then suffix="@2x";fi
  width=$((n*scale))
  sips -s format png -z "$width" "$width" frontend/src/assets/atlas-mark.svg --out "$iconset/icon_${n}x${n}$suffix.png" >/dev/null
 done
done
if [[ "$os" == darwin ]]; then
 app="$out/1S-UI.app/Contents"
 mkdir -p "$app/MacOS" "$app/Resources"
 file="$app/MacOS/1S-UI"
 iconutil -c icns "$iconset" -o "$app/Resources/1S-UI.icns"
 cat >"$app/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>$bundle</string>
<key>CFBundleName</key><string>1S-UI</string>
<key>CFBundleDisplayName</key><string>1S-UI</string>
<key>CFBundleExecutable</key><string>1S-UI</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleShortVersionString</key><string>$base_version</string>
<key>CFBundleVersion</key><string>$bundle_version</string>
<key>CFBundleIconFile</key><string>1S-UI.icns</string>
<key>LSMinimumSystemVersion</key><string>13.0</string>
<key>NSHighResolutionCapable</key><true/>
<key>NSPrincipalClass</key><string>NSApplication</string>
</dict></plist>
EOF
 plutil -lint "$app/Info.plist"
 export MACOSX_DEPLOYMENT_TARGET=13.0 CC=clang CXX=clang++
 export CGO_CFLAGS="-O2 -g -arch arm64 -mmacosx-version-min=13.0"
 export CGO_CXXFLAGS="-O2 -g -arch arm64 -mmacosx-version-min=13.0"
 export CGO_LDFLAGS="-O2 -g -arch arm64 -mmacosx-version-min=13.0"
 ldopts="-w -s -checklinkname=0"
 resources="$app/Resources"
else
 resources="$out/Resources"
 file="$out/1S-UI.exe"
 export CC=x86_64-w64-mingw32-gcc CXX=x86_64-w64-mingw32-g++
 python3 - "$iconset" <<'PY'
import struct,sys
from pathlib import Path
icons=[(n,(Path(sys.argv[1])/name).read_bytes()) for n,name in [(16,'icon_16x16.png'),(32,'icon_32x32.png'),(64,'icon_32x32@2x.png'),(128,'icon_128x128.png'),(256,'icon_256x256.png')]]
offset=6+16*len(icons)
with open('desktop/web/icon.ico','wb') as out:
 out.write(struct.pack('<HHH',0,1,len(icons)))
 for n,b in icons:
  out.write(struct.pack('<BBBBHHII',n%256,n%256,0,0,1,32,len(b),offset))
  offset+=len(b)
 for n,b in icons:out.write(b)
PY
 cat >"$tmp/icon.rc" <<EOF
1 ICON "desktop/web/icon.ico"
1 24 "desktop/1S-UI.exe.manifest"
1 VERSIONINFO
FILEVERSION ${base_version//./,},$win_build_num
PRODUCTVERSION ${base_version//./,},$win_build_num
FILETYPE 1
BEGIN
 BLOCK "StringFileInfo"
 BEGIN
  BLOCK "040904b0"
  BEGIN
   VALUE "FileDescription", "1S-UI Desktop"
   VALUE "FileVersion", "$version"
   VALUE "ProductName", "1S-UI"
   VALUE "ProductVersion", "$version"
   VALUE "OriginalFilename", "1S-UI.exe"
  END
 END
 BLOCK "VarFileInfo"
 BEGIN
  VALUE "Translation", 0x409, 1200
 END
END
EOF
 touch "$tmp/installed"
 x86_64-w64-mingw32-windres -O coff "$tmp/icon.rc" "$resource"
 ldopts="-w -s -checklinkname=0 -H windowsgui -extldflags=-static"
fi
# Pin the exact release artifacts. Both desktop platforms carry the two
# common installers and can download the other pinned architectures.
pins=""
for cpu in amd64 arm64 386 armv5 armv6 armv7 s390x; do
 name="1s-ui-linux-$cpu.run"
 if [[ -z "${SUI_VPS_BUNDLE_DIR:-}" ]]; then
  rm -f -- "$resources/$name"
  continue
 fi
 src="$SUI_VPS_BUNDLE_DIR/$name"
 if [[ ! -f "$src" && "$cpu" != amd64 && "$cpu" != arm64 ]]; then continue; fi
 header=$(head -n 15 "$src")
 bytes=$(sed -n 's/^bytes=//p' <<<"$header")
 digest=$(sed -n 's/^digest=//p' <<<"$header")
 grep -Fxq "arch=$cpu" <<<"$header" && grep -Fxq "version=v$version" <<<"$header" &&
  [[ "$bytes" =~ ^[1-9][0-9]{0,7}$ && "$digest" =~ ^[a-f0-9]{64}$ && $(wc -c <"$src") -le 50331648 ]] &&
  [[ "$(tail -c "$bytes" "$src" | shasum -a 256 | cut -d' ' -f1)" == "$digest" ]] ||
  { echo "Unexpected or damaged installer: $name" >&2; exit 1; }
 hash=$(shasum -a 256 < "$src" | cut -d' ' -f1)
 if [[ -f "$SUI_VPS_BUNDLE_DIR/SHA256SUMS" ]]; then
  grep -Fxq "$hash  $name" "$SUI_VPS_BUNDLE_DIR/SHA256SUMS" || { echo "Release checksum mismatch: $name" >&2; exit 1; }
 fi
 if [[ "$cpu" == amd64 || "$cpu" == arm64 ]]; then
  mkdir -p "$resources"
  install -m 644 "$src" "$resources/$name"
  ldopts+=" -X main.paired$(echo "$cpu" | tr a-z A-Z)=$hash"
 else
  pins+="$cpu=$hash,"
 fi
done
if [[ -n "$pins" ]]; then ldopts+=" -X main.releasePins=${pins%,}"; fi
export GOOS="$os" CGO_ENABLED=1 GOWORK=off
export GOMAXPROCS="${GOMAXPROCS:-3}"
tags="production,with_onecore,with_quic,with_grpc,with_utls,with_gvisor,with_wireguard,badlinkname,tfogo_checklinkname0,with_openvpn,with_openconnect,with_tailscale,with_cloudflared"
build_desktop_binary() {
 (cd desktop; GOARCH="$1" go build -p "$GOMAXPROCS" -mod=readonly -trimpath -buildvcs=false -tags "$tags" -ldflags "$ldopts" -o "$2" .)
}
if [[ "$os" == darwin ]]; then
 build_desktop_binary arm64 "$file"
 built_archs=$(lipo -archs "$file" 2>/dev/null || true)
 built_info=$(lipo -info "$file" 2>/dev/null || true)
 if [[ "$built_archs" != "arm64" || "$built_info" != Non-fat\ file:* ]]; then
  echo "Expected non-fat arm64-only macOS binary, got: ${built_archs:-unknown}" >&2
  exit 1
 fi
 codesign --force -s - "$out/1S-UI.app"
 codesign --verify --deep --strict "$out/1S-UI.app"
else
 build_desktop_binary "$arch" "$file"
 printf '%s\r\n' '@echo off' 'start "" "%~dp01S-UI.exe" --edge-window' >"$out/1S-UI-Edge.cmd"
fi
file "$file"
