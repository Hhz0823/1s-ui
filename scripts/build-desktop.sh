#!/usr/bin/env bash
# From a macOS build host with Xcode command line tools and Go. For Windows
# also install MinGW-w64 (amd64). CI may build its native target separately.
set -euo pipefail
cd "$(dirname "$0")/.."
os=${1:-$(go env GOOS)}
arch=${2:-$(go env GOARCH)}
case "$os/$arch" in darwin/arm64|darwin/amd64|darwin/universal|windows/amd64) ;; *) echo "usage: $0 darwin universal | darwin arm64 | darwin amd64 | windows amd64" >&2; exit 2;; esac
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
if [[ "$arch" == universal ]]; then
 for cpu in arm64 amd64; do
   DESKTOP_WEB_READY=1 scripts/build-desktop.sh darwin "$cpu"
 done
 app="$out/1S-UI.app"
 ditto desktop/build/darwin-arm64/1S-UI.app "$app"
 lipo -create desktop/build/darwin-{arm64,amd64}/1S-UI.app/Contents/MacOS/1S-UI -output "$app/Contents/MacOS/1S-UI"
 codesign --force -s - "$app"
 codesign --verify --deep --strict "$app"
 for cpu in arm64 x86_64;do lipo -verify_arch "$cpu" "$app/Contents/MacOS/1S-UI";done
 file "$app/Contents/MacOS/1S-UI"
 exit 0
fi
version=$(tr -d '[:space:]' < backend/config/version)
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-preview\.[1-9][0-9]*)?$ ]] || { echo "Invalid desktop version" >&2; exit 1; }
base_version="${version%%-*}"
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
<key>CFBundleVersion</key><string>6</string>
<key>CFBundleIconFile</key><string>1S-UI.icns</string>
<key>LSMinimumSystemVersion</key><string>13.0</string>
<key>NSHighResolutionCapable</key><true/>
<key>NSPrincipalClass</key><string>NSApplication</string>
</dict></plist>
EOF
 plutil -lint "$app/Info.plist"
 export MACOSX_DEPLOYMENT_TARGET=13.0 CC=clang CXX=clang++
 export CGO_CFLAGS="-O2 -g -mmacosx-version-min=13.0" CGO_CXXFLAGS="-O2 -g -mmacosx-version-min=13.0"
 export CGO_LDFLAGS="-O2 -g -mmacosx-version-min=13.0"
 ldopts="-w -s -checklinkname=0"
else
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
FILEVERSION ${base_version//./,},0
PRODUCTVERSION ${base_version//./,},0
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
export GOOS="$os" GOARCH="$arch" CGO_ENABLED=1 GOWORK=off
export GOMAXPROCS="${GOMAXPROCS:-3}"
tags="production,with_onecore,with_quic,with_grpc,with_utls,with_gvisor,with_wireguard,badlinkname,tfogo_checklinkname0,with_openvpn,with_openconnect,with_tailscale,with_cloudflared"
(cd desktop;go build -p "$GOMAXPROCS" -mod=readonly -trimpath -buildvcs=false -tags "$tags" -ldflags "$ldopts" -o "$file" .)
if [[ "$os" == darwin ]]; then
 codesign --force -s - "$out/1S-UI.app"
 codesign --verify --deep --strict "$out/1S-UI.app"
else
 printf '%s\r\n' '@echo off' 'start "" "%~dp01S-UI.exe" --edge-window' >"$out/1S-UI-Edge.cmd"
fi
file "$file"
