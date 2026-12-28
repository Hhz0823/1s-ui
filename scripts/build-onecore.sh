#!/usr/bin/env bash
set -euo pipefail
# Standalone full engine or small paired endpoint. No database or C toolchain.
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
export GOOS=${1:-$(go env GOOS)}
export GOARCH=${2:-$(go env GOARCH)}
export CGO_ENABLED=0
variant=${3:-full}
dest=${OUT_DIR:-$root/dist/onecore}/$GOOS-$GOARCH
mkdir -p "$dest"
dest=$(cd "$dest" && pwd)
tags=netgo,osusergo
case "$variant" in
  full) name=1s-core; tags+=,with_onecore,with_quic,with_grpc,with_utls,with_gvisor,with_wireguard,badlinkname,tfogo_checklinkname0,with_openvpn,with_openconnect,with_tailscale,with_cloudflared ;;
  link) name=1s-link ;;
  *) echo 'usage: build-onecore.sh [GOOS] [GOARCH] [full|link]' >&2; exit 2 ;;
esac
if [[ "$GOOS" == windows ]]; then name+=.exe; fi
cd "$root/backend"
go build -trimpath -buildvcs=false -tags "$tags" -ldflags='-s -w -checklinkname=0' -o "$dest/$name" ./cmd/onecore
echo "$dest/$name"
