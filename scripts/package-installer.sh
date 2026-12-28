#!/usr/bin/env bash
# Build a single-file Linux installer from already built artifacts.
set -euo pipefail
arch=$1; version=$2; assets=$(cd "$3" && pwd); script=$4
[[ "$arch" =~ ^(386|amd64|arm64|armv[567]|s390x)$ && "$version" =~ ^[a-zA-Z0-9._+-]+$ ]] || exit 2
tmp=$(mktemp -d); trap 'rm -rf -- "$tmp"' EXIT
mkdir "$tmp/bundle"
cp "$script" "$tmp/bundle/install.sh"
cp "$assets/s-ui-linux-$arch.tar.xz" "$assets/s-ui-frontend.tar.gz" "$tmp/bundle/"
printf '%s\n' "$version" > "$tmp/bundle/VERSION"
sha(){ if command -v sha256sum >/dev/null; then sha256sum "$@"; else shasum -a 256 "$@"; fi; }
(cd "$tmp/bundle"; sha s-ui* > SHA256SUMS)
sh "$(dirname "$0")/package-tar.sh" -C "$tmp/bundle" -cf "$tmp/data" .
out="$assets/1s-ui-linux-$arch.run"
cat > "$out" <<'HEADER'
#!/usr/bin/env bash
set -euo pipefail
case "${1:-}" in
    -h|--help)
        echo "bash $0 --verify                     校验内嵌安装包"
        echo "bash $0 --check [安装参数]             只读检查 Linux 部署环境"
        echo "sudo bash $0 [--offline] [--manager | --client | --join-prompt | --join 'PAIR_URL'] [--no-start | --bbr | --tune adaptive|tcp|quic|balanced] [--tune-auto]"
        exit 0 ;;
esac
[[ -f "$0" ]] || { echo "Save this installer before running it." >&2; exit 1; }
sha() { if command -v sha256sum >/dev/null; then sha256sum; else shasum -a 256; fi; }
HEADER
printf 'arch=%s\nversion=%s\nbytes=%s\ndigest=%s\n' "$arch" "$version" "$(wc -c < "$tmp/data" | tr -d ' ')" "$(sha "$tmp/data" | cut -d' ' -f1)" >> "$out"
cat >> "$out" <<'HEADER'
actual=$(tail -c "$bytes" -- "$0" | sha | cut -d' ' -f1)
[[ "$actual" == "$digest" ]] || { echo "Incomplete or corrupt installer" >&2; exit 1; }
echo "1S-UI $version · Linux $arch · SHA-256 OK"
[[ "${1:-}" != --verify ]] || exit 0
[[ "$(uname -s)" == Linux ]] || { echo "Linux required" >&2; exit 1; }
case "$(uname -m)" in
    x86_64|x64|amd64) host=amd64 ;; i*86|x86) host=386 ;;
    armv8*|aarch64|arm64) host=arm64 ;; armv7*|arm) host=armv7 ;;
    armv6*) host=armv6 ;; armv5*) host=armv5 ;; s390x) host=s390x ;;
    *) host=unknown ;;
esac
[[ "$host" == "$arch" ]] || { echo "Wrong architecture, need $host" >&2; exit 1; }
base=/usr/local
for arg in "$@"; do
    case "$arg" in
        --bundle|--bundle=*) echo "The installer already includes a bundle" >&2; exit 1 ;;
        --check) base=/tmp ;;
    esac
done
[[ "$base" == /tmp || $EUID -eq 0 ]] || { echo "Install with sudo bash or use --check." >&2; exit 1; }
for cmd in tar xz; do command -v "$cmd" >/dev/null || { echo "Missing tool: $cmd" >&2; exit 1; }; done
umask 077
dir=$(mktemp -d "$base/.1s-bundle.XXXXXXXX")
trap 'rm -rf -- "$dir"' EXIT
tail -c "$bytes" -- "$0" | tar -xf - -C "$dir"
bash "$dir/install.sh" --bundle "$dir" "$@"
exit $?
HEADER
cat "$tmp/data" >> "$out"; chmod 755 "$out"
