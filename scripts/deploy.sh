#!/usr/bin/env bash
# Deploy the locally verified release to one SSH alias. No server credentials here.
set -euo pipefail
usage() {
    echo "bash deploy.sh SSH_ALIAS [--check | --apply] [--manager | --client] [--offline] [--skip-core] [--bbr | --tune adaptive|balanced|tcp|quic] [--tune-auto]"
    echo "默认只上传并预检。--apply 通过预检后才安装，非 root 账号需具备 sudo -n 权限。"
    echo "与 SHA256SUMS 和 1s-ui-linux-*.run 放在同一目录。"
}
case "${1:-}" in --help|-h) usage; exit 0 ;; '') usage; exit 2 ;; esac
host="$1"; shift
[[ "$host" =~ ^[a-zA-Z0-9_][a-zA-Z0-9_.@-]*$ ]] || { echo "请使用 SSH 配置别名或 user@host" >&2; exit 2; }
mode=check; role=; profile=; auto=; offline=; skip=
while (($#)); do
    case "$1" in
        --apply) mode=apply ;;
        --check) mode=check ;;
        --client|--manager) role="$1" ;;
        --offline) offline=--offline ;;
        --skip-core) skip=--skip-core ;;
        --bbr) profile=bbr ;;
        --tune) shift; profile="${1:-}"; case "$profile" in bbr|adaptive|balanced|tcp|quic) ;; *) usage; exit 2;; esac ;;
        --tune-auto) auto=--tune-auto ;;
        *) usage; exit 2 ;;
    esac
    shift
done
[[ -z "$auto" || -n "$profile" ]] || { usage; exit 2; }
remote() { ssh -T -o BatchMode=yes -o StrictHostKeyChecking=yes -o ConnectTimeout=12 "$host" "$@"; }
case "$(remote 'uname -sm' </dev/null)" in
    "Linux x86_64"|"Linux amd64"|"Linux x64") arch=amd64 ;;
    "Linux i"[3-6]86|"Linux x86") arch=386 ;;
    "Linux aarch64"|"Linux arm64"|"Linux armv8"*) arch=arm64 ;;
    "Linux armv7"*|"Linux arm") arch=armv7 ;;
    "Linux armv6"*) arch=armv6 ;;
    "Linux armv5"*) arch=armv5 ;;
    "Linux s390x") arch=s390x ;;
    *) echo "系统或架构不受支持，请核对 Linux 安装包" >&2; exit 1 ;;
esac
flags="$role${offline:+ $offline}${skip:+ $skip}${profile:+ --tune $profile}${auto:+ $auto}"
cd "$(dirname "$0")"
file=1s-ui-linux-$arch.run
expected=$(awk -v name="$file" '$2==name || $2=="*"name {print $1}' SHA256SUMS)
if command -v sha256sum >/dev/null; then sum=$(sha256sum "$file"); else sum=$(shasum -a 256 "$file"); fi
[[ "$expected" =~ ^[a-f0-9]{64}$ && "$expected" == "${sum%% *}" ]] || { echo "本地安装包校验失败" >&2; exit 1; }
# Only literal flags from the allowlist and the checked digest enter the remote shell.
remote "set -eu
umask 077
dir=\$(mktemp -d /tmp/1s-deploy.XXXXXXXX)
trap 'rm -rf -- \"\$dir\"' EXIT
cd \"\$dir\"
cat >panel.run
echo '$expected  panel.run' | sha256sum -c -
bash panel.run --check $flags
if [ '$mode' = apply ]; then
    if [ \"\$(id -u)\" != 0 ]; then set -- sudo -n; else set --; fi
    \"\$@\" bash panel.run --yes $flags
fi" <"$file"
