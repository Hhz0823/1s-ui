#!/usr/bin/env bash
# Build a single-file Linux installer from already built artifacts.
set -euo pipefail
arch=$1; version=$2; assets=$(cd "$3" && pwd); script=$4
tmp=$(mktemp -d); trap 'rm -rf -- "$tmp"' EXIT
mkdir "$tmp/bundle"
cp "$script" "$tmp/bundle/install.sh"
cp "$assets/s-ui-linux-$arch.tar.xz" "$assets/s-ui-frontend.tar.gz" "$tmp/bundle/"
printf '%s\n' "$version" > "$tmp/bundle/VERSION"
sha(){ if command -v sha256sum >/dev/null; then sha256sum "$@"; else shasum -a 256 "$@"; fi; }
(cd "$tmp/bundle"; sha s-ui* > SHA256SUMS)
COPYFILE_DISABLE=1 tar -C "$tmp/bundle" -cf "$tmp/data" .
out="$assets/1s-ui-linux-$arch.run"
cat > "$out" <<'HEADER'
#!/usr/bin/env bash
set -euo pipefail
case "${1:-}" in -h|--help) echo "sudo bash $0 [--join 'PAIR_URL' | --client | --manager] [--no-start]"; exit 0;; esac
[[ $EUID -eq 0 && -f "$0" ]] || { echo "Download this installer and run it with sudo bash." >&2; exit 1; }
for cmd in sha256sum tar xz; do command -v "$cmd" >/dev/null || { echo "Missing tool: $cmd" >&2; exit 1; }; done
umask 077
dir=$(mktemp -d /usr/local/.1s-bundle.XXXXXXXX)
trap 'rm -rf -- "$dir"' EXIT
HEADER
printf 'bytes=%s\ndigest=%s\n' "$(wc -c < "$tmp/data" | tr -d ' ')" "$(sha "$tmp/data" | cut -d' ' -f1)" >> "$out"
cat >> "$out" <<'HEADER'
actual=$(tail -c "$bytes" -- "$0" | sha256sum | cut -d' ' -f1)
[[ "$actual" == "$digest" ]] || { echo "Incomplete or corrupt installer" >&2; exit 1; }
tail -c "$bytes" -- "$0" | tar -xf - -C "$dir"
bash "$dir/install.sh" --bundle "$dir" "$@"
exit $?
HEADER
cat "$tmp/data" >> "$out"; chmod 755 "$out"
