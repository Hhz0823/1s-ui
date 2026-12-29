#!/usr/bin/env bash

set -euo pipefail

repo="Hhz0823/1s-ui"
panel_url=""
token=""
version=""
insecure="false"
check_only=0
bundle=""
prompt=0
connect_url=""
# Download line: auto (GitHub, or mainland China mirrors when GitHub is
# unreachable or slow), github, cn (mirrors first) or a mirror prefix URL.
download_line="${SUI_MIRROR:-auto}"
builtin_mirrors=("https://ghfast.top/" "https://gh-proxy.com/" "https://ghproxy.net/")
enroll_key=""
node_name=""

usage() {
    echo "Use --check for a local preflight without pairing."
    echo "Local package: bash install-agent.sh --bundle DIR [--check | --join-prompt]"
    echo "Usage: install-agent.sh --connect CONTROLLER_API [--version VERSION] [--insecure] [--mirror auto|github|cn|URL]"
    echo "   or: install-agent.sh --panel URL --key ENROLLMENT_KEY [--name NAME] [--version VERSION] [--insecure] [--mirror auto|github|cn|URL]"
    echo "   or: install-agent.sh --panel URL --token TOKEN [--version VERSION] [--insecure] [--mirror auto|github|cn|URL]"
    echo
    echo "--panel URL --key KEY binds this server to the controller panel at URL using the"
    echo "reusable enrollment key shown in the panel. Works on fnOS (Feiniu NAS) and other"
    echo "Linux systems with systemd; run it with sudo from a normal admin login."
}

while [[ $# -gt 0 ]]; do
    case "$1" in
        # Base64url credentials may start with a hyphen, unlike other arguments.
        --token|--key)
            [[ "${2:-}" =~ ^[A-Za-z0-9_-]{32,128}$ ]] || { echo "Missing or invalid value for $1" >&2; exit 2; } ;;
        --panel|--name|--connect|--version|--mirror|--bundle)
            [[ -n "${2:-}" && "$2" != -* ]] || { echo "Missing value for $1" >&2; exit 2; } ;;
    esac
    case "$1" in
        --check) check_only=1; shift ;;
        --bundle) bundle=$(cd -- "$2" && pwd -P); shift 2 ;;
        --join-prompt) prompt=1; shift ;;
        --panel)
            panel_url="${2:-}"
            shift 2
            ;;
        --token)
            token="${2:-}"
            shift 2
            ;;
        --key)
            enroll_key="${2:-}"
            shift 2
            ;;
        --name)
            node_name="${2:-}"
            shift 2
            ;;
        --connect)
            connect_url="${2:-}"
            shift 2
            ;;
        --version)
            version="${2:-}"
            shift 2
            ;;
        --insecure)
            insecure="true"
            shift
            ;;
        --mirror)
            download_line="${2:-}"
            shift 2
            ;;
        -h|--help)
            usage
            exit 0
            ;;
        *)
            echo "Unknown option: $1" >&2
            usage >&2
            exit 2
            ;;
    esac
done

if [[ $check_only == 0 && ${EUID} -ne 0 ]]; then
    echo "Run this installer as root (for example: sudo bash install-agent.sh ...)." >&2
    exit 1
fi
if [[ "$(uname -s)" != "Linux" ]] || ! command -v systemctl >/dev/null 2>&1; then
    echo "The 1S-UI Agent installer requires Linux with systemd." >&2
    exit 1
fi
if [[ "$prompt" == 1 ]]; then
    [[ -z "$panel_url$token$connect_url$enroll_key" && "$check_only" == 0 ]] || { echo "Use --join-prompt alone for pairing." >&2; exit 2; }
    IFS= read -r -s -p "Paste the controller pairing URL: " connect_url </dev/tty
    echo
fi
if [[ -n "$bundle" && -n "$version" ]]; then
    echo "Use either --bundle or --version." >&2
    exit 2
fi
if [[ -n "$enroll_key" ]]; then
    if [[ -n "$connect_url" || -n "$token" ]]; then
        echo "--key cannot be combined with --connect or --token." >&2
        exit 2
    fi
    if [[ ! "$panel_url" =~ ^https?://[^[:space:]\'\"\\#]+$ ]]; then
        echo "--key needs the controller panel address in --panel, for example https://panel.example.com:2095/app/" >&2
        exit 1
    fi
    if [[ ! "$enroll_key" =~ ^[A-Za-z0-9_-]{32,128}$ ]]; then
        echo "Invalid enrollment key. Copy it again from the controller panel." >&2
        exit 1
    fi
    connect_url="${panel_url%/}/agent/v1/enroll#${enroll_key}"
fi
if [[ -n "$connect_url" ]]; then
    if [[ "$connect_url" != http://* && "$connect_url" != https://* ]] || [[ "$connect_url" != *"#"* ]]; then
        echo "Invalid controller connection API or one-time address." >&2
        exit 1
    fi
elif [[ "$check_only" == 0 || -n "$panel_url$token" ]]; then
    if [[ ! "$panel_url" =~ ^https?://[^[:space:]\'\"\\]+$ ]]; then
        echo "Invalid panel URL." >&2
        exit 1
    fi
    if [[ ! "$token" =~ ^[A-Za-z0-9_-]{32,128}$ ]]; then
        echo "Invalid enrollment token." >&2
        exit 1
    fi
fi

resolve_connection() {
    [[ -n "$connect_url" ]] || return 0
    local endpoint code response
    endpoint="${connect_url%%#*}"
    code="${connect_url#*#}"
    if [[ ! "$endpoint" =~ ^https?://[^[:space:]\'\"\\]+/agent/v1/(pair|enroll)$ ]] || [[ ! "$code" =~ ^[A-Za-z0-9_-]{32,128}$ ]]; then
        echo "Invalid controller connection API or one-time address." >&2
        return 1
    fi
    [[ -n "$node_name" ]] || node_name=$(hostname 2>/dev/null)
    node_name=$(printf '%s' "$node_name" | tr -d '\r\n' | sed 's/["\\]//g' | cut -c1-80)
    [[ -n "$node_name" ]] || node_name="managed-server"
    local curl_args=(--fail --silent --show-error --max-time 20)
    [[ "$insecure" == "true" ]] && curl_args+=(--insecure)
    echo "Connecting to the 1S-UI controller..."
    response=$(printf '{"code":"%s","name":"%s"}' "$code" "$node_name" | curl "${curl_args[@]}" -H 'Content-Type: application/json' --data-binary @- "$endpoint") || {
        echo "The controller rejected or could not process the connection API." >&2
        [[ -n "$enroll_key" ]] && echo "Check the panel address and that the enrollment key was not regenerated or revoked." >&2
        return 1
    }
    panel_url=$(printf '%s' "$response" | sed -nE 's/.*"panel_url"[[:space:]]*:[[:space:]]*"([^\"]+)".*/\1/p' | head -n1)
    token=$(printf '%s' "$response" | sed -nE 's/.*"token"[[:space:]]*:[[:space:]]*"([^\"]+)".*/\1/p' | head -n1)
    if [[ ! "$panel_url" =~ ^https?://[^[:space:]\'\"\\]+$ ]] || [[ ! "$token" =~ ^[A-Za-z0-9_-]{32,128}$ ]]; then
        echo "The controller returned an invalid pairing response." >&2
        return 1
    fi
}

case "$(uname -m)" in
    x86_64|amd64) arch="amd64" ;;
    i386|i486|i586|i686) arch="386" ;;
    aarch64|arm64) arch="arm64" ;;
    armv7*|armhf) arch="armv7" ;;
    armv6*) arch="armv6" ;;
    armv5*) arch="armv5" ;;
    s390x) arch="s390x" ;;
    *)
        echo "Unsupported architecture: $(uname -m)" >&2
        exit 1
        ;;
esac

if [[ -n "$connect_url" ]]; then
    endpoint="${connect_url%%#*}"
    code="${connect_url#*#}"
    if [[ ! "$endpoint" =~ ^https?://[^[:space:]\'\"\\]+/agent/v1/(pair|enroll)$ ]] || [[ ! "$code" =~ ^[A-Za-z0-9_-]{32,128}$ ]]; then
        echo "Invalid connection address or code." >&2; exit 1
    fi
fi
for cmd in tar curl sha256sum; do command -v "$cmd" >/dev/null || { echo "Missing $cmd" >&2; exit 1; }; done
curl --version >/dev/null 2>&1 || { echo "curl is not usable" >&2; exit 1; }
verify_agent() {
    local expected actual
    expected=$(awk -v n="$asset" '$2 == n || $2 == "*" n {print $1}' "$sums")
    actual=$(sha256sum "$archive" | awk '{print $1}')
    if [[ ! "$expected" =~ ^[[:xdigit:]]{64}$ || "$actual" != "$(printf '%s' "$expected" | tr A-F a-f)" ]]; then
        echo "Missing or mismatched SHA-256 checksum for $asset." >&2
        return 1
    fi
    echo "Agent SHA-256 verified."
}
small="s-ui-agent-linux-${arch}.tar.gz"
if [[ "$check_only" == 1 ]]; then
    if [[ -n "$bundle" ]]; then
        archive="$bundle/$small"; asset="$small"; sums="$bundle/SHA256SUMS"
        verify_agent
    fi
    echo "Linux/$arch · Agent preflight OK. No requests or changes were made."
    exit 0
fi
if command -v flock >/dev/null; then
    exec 9>>/run/1s-ui-install.lock
    flock -n 9 || { echo "Another 1S-UI installation is running." >&2; exit 1; }
fi
tmp_dir=$(mktemp -d /tmp/1s-ui-agent.XXXXXX)
trap 'rm -rf "$tmp_dir"' EXIT
archive="$tmp_dir/s-ui.tar.gz"
asset="s-ui-linux-${arch}.tar.gz"
sums="$tmp_dir/SHA256SUMS"
if [[ -n "$bundle" ]]; then
    asset="$small"
    cp -- "$bundle/$small" "$archive"
    cp -- "$bundle/SHA256SUMS" "$sums"
    verify_agent
else
    sources=()
    case "$download_line" in
        github) sources=("") ;;
        cn) sources=("${builtin_mirrors[@]}" "") ;;
        http://*|https://*)
            [[ "$download_line" == */ ]] || download_line="${download_line}/"
            sources=("$download_line" "" "${builtin_mirrors[@]}")
            ;;
        *)
            if curl -sI -o /dev/null --connect-timeout 5 --max-time 8 "https://github.com/${repo}/releases/latest"; then
                sources=("" "${builtin_mirrors[@]}")
            else
                echo "GitHub is unreachable; using the mainland China mirrors."
                sources=("${builtin_mirrors[@]}" "")
            fi
            ;;
    esac

    if [[ -z "$version" ]]; then
        version=$(curl -fsSL --connect-timeout 10 --max-time 20 "https://api.github.com/repos/${repo}/releases/latest" 2>/dev/null | sed -nE 's/.*"tag_name":[[:space:]]*"([^"]+)".*/\1/p' | head -n1 || true)
        if [[ -z "$version" ]]; then
            for source in "${sources[@]}"; do
                version=$(curl -sL -D - --connect-timeout 10 --max-time 20 "${source}https://github.com/${repo}/releases/latest" 2>/dev/null | tr -d '\r' | grep -oE "/${repo}/releases/tag/[^/?#\"'<> ]+" | head -n1 | sed -E 's#.*/releases/tag/##' || true)
                [[ -n "$version" ]] && break
            done
        fi
    fi
    [[ "$version" == v* ]] || version="v${version}"
    if [[ ! "$version" =~ ^v[0-9A-Za-z._-]+$ ]]; then
        echo "Invalid release version." >&2
        exit 1
    fi

    manifest_ok=false
    for source in "${sources[@]}"; do
        if curl -fsSL --connect-timeout 10 --max-time 20 -o "$sums" "${source}https://github.com/${repo}/releases/download/${version}/SHA256SUMS"; then manifest_ok=true; break; fi
    done
    [[ "$manifest_ok" == true ]] || { echo "Missing release SHA256SUMS" >&2; exit 1; }
    if awk -v n="$small" '$2==n || $2=="*"n {found=1} END{exit !found}' "$sums"; then asset="$small"; fi
    url="https://github.com/${repo}/releases/download/${version}/${asset}"

    # Keep moving downloads on slow links. Bound stalls on every source.
    echo "Downloading 1S-UI Agent ${version} for ${arch}..."
    downloaded="false"
    index=0
    for source in "${sources[@]}"; do
        index=$((index + 1))
        curl_args=(--fail --location --connect-timeout 15 --max-time 3600 --max-filesize "$((256 << 20))"
                   --speed-limit 1024 --speed-time 20 --output "$archive")
        if [[ $index -eq ${#sources[@]} ]]; then curl_args+=(--retry 1 --retry-delay 2); fi
        echo "Source: ${source:-https://github.com/}"
        if curl "${curl_args[@]}" "${source}${url}" && verify_agent; then
            downloaded="true"
            break
        fi
    done
    if [[ "$downloaded" != "true" ]]; then
        echo "Download failed from GitHub and every mirror. Retry with --mirror URL." >&2
        exit 1
    fi

fi
tar -xzf "$archive" -C "$tmp_dir" s-ui/sui-agent s-ui/s-ui-agent.service

for item in sui-agent s-ui-agent.service; do
    [[ -s "$tmp_dir/s-ui/$item" && -f "$tmp_dir/s-ui/$item" && ! -L "$tmp_dir/s-ui/$item" ]] || { echo "Invalid Agent package." >&2; exit 1; }
done

# Validate the candidate before replacing a working installation.
bin=/usr/local/s-ui/sui-agent
unit=/etc/systemd/system/s-ui-agent.service
env_file=/etc/default/1s-ui-agent
install -d -m 0755 /usr/local/s-ui /etc/default /etc/systemd/system
stage=$(mktemp -d /usr/local/s-ui/.agent-install.XXXXXXXX)
trap 'rm -rf -- "$tmp_dir" "$stage"' EXIT
install -m 0755 "$tmp_dir/s-ui/sui-agent" "$stage/agent"
"$stage/agent" --version >/dev/null
resolve_connection
echo "Validating the panel connection..."
SUI_AGENT_PANEL="$panel_url" SUI_AGENT_TOKEN="$token" SUI_AGENT_INSECURE="$insecure" \
    "$stage/agent" --interval 15s --local-socket /run/s-ui/control.sock --once

active=0; enabled=0
if systemctl is-active --quiet s-ui-agent; then active=1; fi
if systemctl is-enabled --quiet s-ui-agent; then enabled=1; fi
for f in "$bin" "$unit" "$env_file"; do
    if [[ -e "$f" || -L "$f" ]]; then cp -a -- "$f" "$stage/${f##*/}"; fi
done
rollback_agent() {
    local rc=$? f
    trap - EXIT
    set +e
    echo "Agent update failed. Restoring the previous installation." >&2
    systemctl stop s-ui-agent 2>/dev/null
    systemctl disable s-ui-agent 2>/dev/null
    for f in "$bin" "$unit" "$env_file"; do
        rm -f -- "$f"
        if [[ -e "$stage/${f##*/}" || -L "$stage/${f##*/}" ]]; then
            cp -a -- "$stage/${f##*/}" "$f" || { echo "Backup retained in $stage" >&2; exit 1; }
        fi
    done
    local failed=0
    systemctl daemon-reload || failed=1
    if [[ "$enabled" == 1 ]]; then systemctl enable s-ui-agent || failed=1; fi
    if [[ "$active" == 1 ]]; then
        systemctl start s-ui-agent && systemctl is-active --quiet s-ui-agent || failed=1
    fi
    if [[ "$failed" != 0 ]]; then echo "Agent recovery incomplete. Backup retained in $stage" >&2; exit 1; fi
    rm -rf -- "$tmp_dir" "$stage"
    exit "$rc"
}
umask 077
{
    printf 'SUI_AGENT_PANEL=%s\n' "$panel_url"
    printf 'SUI_AGENT_TOKEN=%s\n' "$token"
    printf 'SUI_AGENT_INTERVAL=15s\n'
    printf 'SUI_AGENT_INSECURE=%s\n' "$insecure"
    printf 'SUI_AGENT_LOCAL_SOCKET=/run/s-ui/control.sock\n'
} > "$stage/credentials"
trap rollback_agent EXIT
mv -f -- "$stage/agent" "$bin"
install -m 0644 "$tmp_dir/s-ui/s-ui-agent.service" "$unit"
install -m 0600 "$stage/credentials" "$env_file"
systemctl daemon-reload
systemctl enable s-ui-agent
systemctl restart s-ui-agent
systemctl is-active --quiet s-ui-agent
trap - EXIT
rm -rf -- "$tmp_dir" "$stage"
echo "1S-UI Agent is connected and running."
