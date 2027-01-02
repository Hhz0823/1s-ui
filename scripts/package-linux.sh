#!/usr/bin/env bash
# Called from the repository root with prebuilt, matching Linux binaries.
set -euo pipefail
pack="$(dirname "$0")/package-tar.sh"
arch=$1; core=$2; agent=$3; out=$4; monitor=${5:-}
mkdir -p "$out"; out=$(cd "$out" && pwd)
tmp=$(mktemp -d); trap 'rm -rf -- "$tmp"' EXIT
mkdir "$tmp/s-ui"
cp "$agent" "$tmp/s-ui/sui-agent"; cp s-ui-agent.service "$tmp/s-ui/"
sh "$pack" -C "$tmp" -czf "$out/s-ui-agent-linux-$arch.tar.gz" s-ui
if [[ -n "$monitor" && -f "$monitor" ]]; then
  mkdir "$tmp/monitor"
  cp "$monitor" "$tmp/monitor/sui-agent-monitor"
  sh "$pack" -C "$tmp/monitor" -czf "$out/s-ui-agent-monitor-linux-$arch.tar.gz" sui-agent-monitor
fi
cp "$core" "$tmp/s-ui/sui"; cp s-ui.service s-ui.sh install-agent.sh "$tmp/s-ui/"
sh "$pack" -C "$tmp" -czf "$out/s-ui-linux-$arch.tar.gz" s-ui
printf '%s\n' '#!/bin/sh' 'exec "$(dirname "$0")/sui" agent "$@"' > "$tmp/s-ui/sui-agent"
chmod 755 "$tmp/s-ui/sui-agent"
XZ_OPT='-5 -T1' sh "$pack" -C "$tmp" -cJf "$out/s-ui-linux-$arch.tar.xz" s-ui
