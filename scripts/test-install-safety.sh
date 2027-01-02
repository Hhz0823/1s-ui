#!/usr/bin/env bash

set -euo pipefail

repo_root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
installer="$repo_root/install.sh"
tmp_dir=$(mktemp -d "${TMPDIR:-/tmp}/s-ui-install-safety.XXXXXX")
trap 'rm -rf "$tmp_dir"' EXIT

fail() {
    echo "FAIL: $*" >&2
    exit 1
}

assert_eq() {
    local want="$1" got="$2" label="$3"
    [[ "$got" == "$want" ]] || fail "$label: want=$want got=$got"
}

mkdir -p "$tmp_dir/bin" "$tmp_dir/state" "$tmp_dir/swap"
export TEST_COMMAND_LOG="$tmp_dir/commands.log"
export TEST_DF_FREE_MB=2048

cat >"$tmp_dir/bin/df" <<'EOF'
#!/bin/sh
printf 'Filesystem 1048576-blocks Used Available Capacity Mounted on\n'
printf 'testfs 4096 1024 %s 25%% /\n' "${TEST_DF_FREE_MB:?}"
EOF

cat >"$tmp_dir/bin/fallocate" <<'EOF'
#!/bin/sh
printf 'fallocate %s %s %s\n' "$1" "$2" "$3" >>"$TEST_COMMAND_LOG"
: >"$3"
EOF

cat >"$tmp_dir/bin/mkswap" <<'EOF'
#!/bin/sh
printf 'mkswap %s\n' "$1" >>"$TEST_COMMAND_LOG"
exit 0
EOF

cat >"$tmp_dir/bin/swapon" <<'EOF'
#!/bin/sh
printf 'swapon %s\n' "$*" >>"$TEST_COMMAND_LOG"
exit 0
EOF

cat >"$tmp_dir/bin/swapoff" <<'EOF'
#!/bin/sh
printf 'UNSAFE swapoff %s\n' "$*" >>"$TEST_COMMAND_LOG"
exit 99
EOF

cat >"$tmp_dir/bin/chattr" <<'EOF'
#!/bin/sh
exit 0
EOF

cat >"$tmp_dir/bin/systemctl" <<'EOF'
#!/bin/sh
last=""
for arg in "$@"; do
    last="$arg"
done
case "$1:$last" in
is-active:s-ui-agent)
    [ "${TEST_AGENT_ACTIVE:-0}" = 1 ]
    ;;
is-enabled:s-ui-agent)
    [ "${TEST_AGENT_ENABLED:-0}" = 1 ]
    ;;
is-active:* | is-enabled:* | list-unit-files:*)
    exit 1
    ;;
*)
    printf 'systemctl %s\n' "$*" >>"$TEST_COMMAND_LOG"
    exit 0
    ;;
esac
EOF

chmod +x "$tmp_dir/bin/"*
export PATH="$tmp_dir/bin:$PATH"

export SUI_INSTALL_SOURCE_ONLY=1
# shellcheck source=/dev/null
source "$installer"
unset SUI_INSTALL_SOURCE_ONLY

(
    cd "$tmp_dir"
    if ! command -v sha256sum >/dev/null; then sha256sum() { shasum -a 256 "$@"; }; fi
    name=s-ui-frontend.tar.gz
    digest=$(printf 'abcdef' | sha256sum | awk '{print $1}')
    printf '%s *%s\n' "$digest" "$name" >SHA256SUMS
    mkdir -m 755 unsafe-cache
    if use_release_cache "$PWD/unsafe-cache"; then fail 'public download cache'; fi
    use_release_cache "$PWD/cache"
    part="$RELEASE_CACHE/$name.$digest.part"
    GH_SOURCES=("first/" "second/")
    curl() {
        local out="" resume=0 src="${!#}"
        [[ " $* " == *" --speed-limit 1024 --speed-time 20 "* && " $* " == *" --max-time 3600 "* ]] || return 99
        while [[ $# -gt 0 ]]; do
            case "$1" in -o) out=$2;; --continue-at) resume=1;; esac
            shift
        done
        echo "${src%%/*}:$resume" >>requests
        if [[ "$src" == first/* ]]; then printf abc >"$out"; return 18; fi
        if [[ "$src" == reject/* && $resume == 1 ]]; then echo 416; return 22; fi
        if [[ "$src" == bad/* ]]; then printf 'invalid' >"$out"; return 0; fi
        if [[ $resume == 1 ]]; then printf def >>"$out"; else printf abcdef >"$out"; fi
    }
    ln -s "$PWD/SHA256SUMS" "$part"
    if get_release_file v1 "$name" "$PWD"; then fail 'cache symlink'; fi
    unlink "$part"
    get_release_file v1 "$name" "$PWD" || fail 'mirror resume'
    get_release_file v1 "$name" "$PWD" || fail 'reuse verified file'
    assert_eq $'first:0\nsecond:1' "$(cat requests)" 'only missing bytes transferred'
    printf abc >"$part"
    : >requests
    GH_SOURCES=("reject/")
    get_release_file v1 "$name" "$PWD" || fail 'range rejection'
    assert_eq $'reject:1\nreject:0' "$(cat requests)" 'one clean retry after 416'
    printf xyz >"$part"
    GH_SOURCES=("bad/")
    if get_release_file v1 "$name" "$PWD" || [[ -e "$part" ]]; then fail 'corrupt partial retained'; fi
)

(
    release=ubuntu
    MEM_TOTAL_MB=3915
    INSTALL_XRAY=1
    command() {
        [[ "$*" != "-v unzip" ]] && builtin command "$@"
    }
    apt_calls=""
    fail_install=0
    apt-get() {
        case " $* " in
            *" install "*) apt_calls+=" install"; [[ "$*" == *"unzip ca-certificates" && "$fail_install" -eq 0 ]] ;;
            *" update "*) apt_calls+=" update"; return 0 ;;
            *) fail "unexpected APT operation" ;;
        esac
    }
    timeout() {
        [[ "$1 $2" == "90s apt-get" ]] || fail "only the index refresh may be timed out"
        shift
        "$@"
    }
    install_base >"$tmp_dir/apt-output"
    assert_eq " install" "$apt_calls" "use existing package index first"
    grep -q unzip "$tmp_dir/apt-output" || fail "missing dependency was not displayed"
    apt_calls=""
    fail_install=1
    if install_base >/dev/null; then fail "persistent APT failure was ignored"; fi
    assert_eq " install update install" "$apt_calls" "refresh and retry only once"
    apt_calls=""
    MEM_TOTAL_MB=512
    if install_base >/dev/null; then fail "missing dependency on low memory was ignored"; fi
    assert_eq " install" "$apt_calls" "avoid index refresh on low memory"
)

MEMINFO_FILE="$tmp_dir/meminfo"
PROC_SWAPS_FILE="$tmp_dir/swaps"
FSTAB_FILE="$tmp_dir/fstab"
MANAGED_SWAP_FILE="$tmp_dir/swap/swapfile"
CGROUP_V2_MEMORY_MAX_FILE="$tmp_dir/cgroup-memory.max"
CGROUP_V2_MEMORY_CURRENT_FILE="$tmp_dir/cgroup-memory.current"
CGROUP_V2_SWAP_MAX_FILE="$tmp_dir/cgroup-swap.max"
CGROUP_V2_SWAP_CURRENT_FILE="$tmp_dir/cgroup-swap.current"
CGROUP_V1_MEMORY_MAX_FILE="$tmp_dir/missing-v1-max"
CGROUP_V1_MEMORY_CURRENT_FILE="$tmp_dir/missing-v1-current"

cat >"$MEMINFO_FILE" <<'EOF'
MemTotal:        1048576 kB
MemAvailable:      98304 kB
SwapTotal:        262144 kB
SwapFree:         131072 kB
EOF
legacy_swap="$tmp_dir/legacy-swap"
printf 'must-not-change\n' >"$legacy_swap"
legacy_checksum=$(cksum "$legacy_swap")
{
    echo "Filename Type Size Used Priority"
    echo "$legacy_swap file 262140 131068 -2"
} >"$PROC_SWAPS_FILE"
: >"$FSTAB_FILE"
: >"$TEST_COMMAND_LOG"

MEM_TOTAL_MB=1024
MEM_AVAIL_MB=512
SWAP_MB=256
SWAP_PREPARED=0
CGROUP_SWAP_BLOCKED=0
ensure_swap_if_needed

[[ -f "$MANAGED_SWAP_FILE" ]] || fail "supplemental swap file was not created"
grep -q "fallocate -l 768M $MANAGED_SWAP_FILE.partial" "$TEST_COMMAND_LOG" \
    || fail "expected a 768MB supplemental swap"
grep -q "swapon $MANAGED_SWAP_FILE" "$TEST_COMMAND_LOG" \
    || fail "supplemental swap was not enabled"
if grep -q "UNSAFE swapoff" "$TEST_COMMAND_LOG"; then
    fail "installer attempted to disable existing swap"
fi
assert_eq "$legacy_checksum" "$(cksum "$legacy_swap")" "existing swap preservation"
grep -q "^$MANAGED_SWAP_FILE none swap sw 0 0$" "$FSTAB_FILE" \
    || fail "supplemental swap was not persisted"
assert_eq 1024 "$SWAP_MB" "total swap accounting"

rm -f "$MANAGED_SWAP_FILE"
: >"$FSTAB_FILE"
: >"$TEST_COMMAND_LOG"
export TEST_DF_FREE_MB=700
MEM_TOTAL_MB=512
SWAP_MB=0
SWAP_PREPARED=0
if ensure_swap_if_needed; then
    fail "low-disk swap creation should have been rejected"
fi
[[ ! -e "$MANAGED_SWAP_FILE" ]] || fail "low-disk path created a swap file"
if grep -q '^swapon ' "$TEST_COMMAND_LOG"; then
    fail "low-disk path attempted to enable swap"
fi

cat >"$MEMINFO_FILE" <<'EOF'
MemTotal:        8388608 kB
MemAvailable:    7340032 kB
SwapTotal:       2097152 kB
SwapFree:        2097152 kB
EOF
printf '536870912\n' >"$CGROUP_V2_MEMORY_MAX_FILE"
printf '134217728\n' >"$CGROUP_V2_MEMORY_CURRENT_FILE"
printf '0\n' >"$CGROUP_V2_SWAP_MAX_FILE"
export TEST_DF_FREE_MB=4096
CGROUP_MEMORY_LIMIT_MB=0
CGROUP_SWAP_BLOCKED=0
detect_resources
assert_eq 512 "$MEM_TOTAL_MB" "cgroup memory limit"
assert_eq 384 "$MEM_AVAIL_MB" "cgroup available memory"
assert_eq 0 "$SWAP_MB" "cgroup-disabled swap"
assert_eq 1 "$CGROUP_SWAP_BLOCKED" "cgroup swap guard"
FORCE_INSTALL=1
if require_mem_budget 400; then
    fail "--force must not bypass the OOM startup guard"
fi
FORCE_INSTALL=0
SWAP_PREPARED=0
ensure_swap_if_needed || fail "512 MiB with ample headroom must not require swap"
assert_eq 256 "$(core_start_budget_mb)" "small-host startup budget"
printf '419430400\n' >"$CGROUP_V2_MEMORY_CURRENT_FILE"
SWAP_PREPARED=0
if ensure_swap_if_needed; then fail "insufficient cgroup headroom without swap should stop safely"; fi
printf 'inactive_file 209715200\nfile_dirty 10485760\nfile_writeback 10485760\n' >"$tmp_dir/memory.stat"
assert_eq 292 "$(mem_budget_mb)" "reclaim clean inactive cache after extraction"
rm "$tmp_dir/memory.stat"

INSTALL_KIND="full"
CONFIGURE_AGENT=0
CONNECT_URL=""
CONTROLLER_URL=""
AGENT_TOKEN=""
MEM_TOTAL_MB=512
MEM_AVAIL_MB=384
SWAP_MB=1024
CPU_CORES=1
PROFILE="low"
INSTALL_MODE="fresh"
PORT80_FREE=1
AUTO_YES=1
FORCE_INSTALL=1
FORCE_XRAY=""
FORCE_PROXY=""
FORCE_SKIP_CORE=0
FORCE_START_CORE=0
apply_kind_defaults >/dev/null || fail "1c512 full controller rejected"
assert_eq full "$INSTALL_KIND" "1c512 controller role"
assert_eq 0 "$DISABLE_XRAY" "full controller permits Xray"
assert_eq 1 "$INSTALL_XRAY" "full controller installs Xray"
assert_eq 0 "$SKIP_CORE" "full controller starts core"
assert_eq 0 "$XRAY_ON_DEMAND" "both cores start together"

INSTALL_KIND="full"
MEM_TOTAL_MB=1024
FORCE_XRAY=1
apply_kind_defaults >/dev/null || fail "small controller with --with-xray should still install"
assert_eq 0 "$DISABLE_XRAY" "--with-xray enables Xray on a small controller"
assert_eq 1 "$INSTALL_XRAY" "--with-xray installs Xray on a small controller"

INSTALL_KIND="full"
MEM_TOTAL_MB=256
CPU_CORES=1
FORCE_XRAY=""
if apply_kind_defaults >/dev/null; then
    fail "--force bypassed the controller minimum (1 core / 400MB)"
fi

INSTALL_KIND="client"
MEM_TOTAL_MB=4096
CPU_CORES=4
PROFILE="high"
FORCE_INSTALL=0
SINGBOX_ONLY=1
FORCE_XRAY=0
apply_kind_defaults >/dev/null
assert_eq 1 "$DISABLE_XRAY" "--singbox-only disables Xray"
assert_eq 0 "$INSTALL_XRAY" "--singbox-only skips Xray download"
SINGBOX_ONLY=0
PROFILE="standard"

INSTALL_KIND="full"
MEM_TOTAL_MB=2048
MEM_AVAIL_MB=1536
CPU_CORES=2
FORCE_INSTALL=0
FORCE_XRAY=0
FORCE_PROXY=0
FORCE_SKIP_CORE=0
FORCE_START_CORE=0
apply_kind_defaults >/dev/null
assert_eq 1 "$INSTALL_AGENT" "2c2G full mode Agent enablement"
assert_eq 0 "$SKIP_CORE" "2c2G full mode core startup"

INSTALL_KIND=""
MEM_TOTAL_MB=1967
MEM_AVAIL_MB=1400
CPU_CORES=1
PROFILE="low"
FORCE_XRAY=0
FORCE_PROXY=0
FORCE_SKIP_CORE=0
FORCE_START_CORE=0
resolve_install_profile
apply_kind_defaults >/dev/null
assert_eq "client" "$INSTALL_KIND" "default fresh VPS server node profile"
assert_eq 1 "$INSTALL_AGENT" "default client ships dormant Agent"
assert_eq 0 "$CONFIGURE_AGENT" "default client does not bind Agent"
assert_eq 0 "$SKIP_CORE" "single-core client starts sing-box with sufficient memory"
assert_eq 1 "$DISABLE_XRAY" "explicit --no-xray is honored"
FORCE_XRAY=""
apply_kind_defaults >/dev/null
assert_eq 1 "$INSTALL_XRAY" "one CPU server installs Xray by default"
assert_eq 0 "$DISABLE_XRAY" "one CPU server enables Xray by default"
assert_eq 0 "$XRAY_ON_DEMAND" "one CPU server starts both cores by default"

INSTALL_KIND="client"
MEM_TOTAL_MB=1967
MEM_AVAIL_MB=1400
CPU_CORES=1
PROFILE="low"
FORCE_XRAY=1
FORCE_PROXY=0
FORCE_SKIP_CORE=0
FORCE_START_CORE=0
apply_kind_defaults >/dev/null
assert_eq 1 "$INSTALL_XRAY" "low profile honors --with-xray"
assert_eq 0 "$DISABLE_XRAY" "low profile enables optional Xray"
assert_eq 0 "$XRAY_ON_DEMAND" "low profile starts both cores"
assert_eq 768 "$(core_start_budget_mb)" "reserve memory for both cores"

INSTALL_KIND="minimal"
MEM_TOTAL_MB=1024
MEM_AVAIL_MB=700
CPU_CORES=1
PROFILE="low"
FORCE_XRAY=0
FORCE_PROXY=0
FORCE_SKIP_CORE=0
FORCE_START_CORE=0
resolve_install_profile
apply_kind_defaults >/dev/null
assert_eq "client" "$INSTALL_KIND" "legacy minimal alias"
assert_eq 1 "$INSTALL_AGENT" "legacy minimal alias includes dormant Agent"
assert_eq 0 "$SKIP_CORE" "1c1G client starts sing-box"
assert_eq 1 "$DISABLE_XRAY" "1c1G client keeps Xray disabled"
assert_eq 256 "$(core_start_budget_mb)" "1c1G sing-box startup budget"

FORCE_SKIP_CORE=1
apply_kind_defaults >/dev/null
assert_eq 1 "$SKIP_CORE" "explicit --skip-core remains panel-only"
assert_eq 256 "$(core_start_budget_mb)" "panel-only startup budget"
FORCE_SKIP_CORE=0

INSTALL_KIND="client"
CONFIGURE_AGENT=1
MEM_TOTAL_MB=512
MEM_AVAIL_MB=320
CPU_CORES=1
PROFILE="low"
CONTROLLER_URL="https://panel.example.com/app/"
AGENT_TOKEN="abcdefghijklmnopqrstuvwxyzABCDEFGH12345678"
FORCE_XRAY=0
FORCE_PROXY=0
FORCE_SKIP_CORE=0
FORCE_START_CORE=0
apply_kind_defaults >/dev/null
assert_eq 1 "$INSTALL_AGENT" "1c512 connected client Agent package"
assert_eq 0 "$SKIP_CORE" "1c512 connected client starts sing-box"
assert_eq 1 "$DISABLE_XRAY" "1c512 connected client Xray runtime guard"
assert_eq 256 "$(core_start_budget_mb)" "1c512 connected client startup budget"

INSTALL_KIND="client"
CONFIGURE_AGENT=1
CONTROLLER_URL=""
AGENT_TOKEN=""
if apply_kind_defaults >/dev/null; then
    fail "automatic Agent binding accepted missing controller credentials"
fi

INSTALL_KIND=""
CONFIGURE_AGENT=0
CONNECT_URL=""
CONTROLLER_URL=""
AGENT_TOKEN=""
parse_args --managed-client --connect 'https://panel.example.com/app/agent/v1/enroll#abcdefghijklmnopqrstuvwxyzABCDEFGH12345678'
assert_eq "client" "$INSTALL_KIND" "legacy managed-client alias"
assert_eq 1 "$CONFIGURE_AGENT" "legacy managed-client enables automatic binding"

CONNECT_URL="https://panel.example.com/app/agent/v1/enroll#short"
if validate_agent_connection >/dev/null; then
    fail "automatic Agent binding accepted a malformed connection API"
fi
CONNECT_URL=""

# --panel URL --key KEY binds a full client (fnOS, home Linux) like install-agent.sh.
dash_code='-0123456789abcdefghijklmnopqrstuvwxyz_01234'
(parse_args --panel https://panel.example.com --key "$dash_code" && validate_agent_connection &&
    [[ "$CONNECT_URL" == *"#$dash_code" ]]) || fail 'leading hyphen in enrollment key'
(parse_args --controller https://panel.example.com --agent-token "$dash_code" && validate_agent_connection &&
    [[ "$AGENT_TOKEN" == "$dash_code" ]]) || fail 'leading hyphen in agent token'
if (parse_args --key --check); then fail 'flag instead of enrollment key'; fi
INSTALL_KIND=""
CONFIGURE_AGENT=0
parse_args --panel 'https://panel.example.com:2095/app/' --key 'abcdefghijklmnopqrstuvwxyzABCDEFGH12345678' --name 'fnOS NAS'
assert_eq 1 "$CONFIGURE_AGENT" "--key enables automatic binding"
assert_eq "fnOS NAS" "$NODE_NAME" "--name sets the node name"
validate_agent_connection >/dev/null || fail "a valid --panel/--key was rejected"
assert_eq "https://panel.example.com:2095/app/agent/v1/enroll#abcdefghijklmnopqrstuvwxyzABCDEFGH12345678" "$CONNECT_URL" "--panel/--key connection API"
CONNECT_URL=""
PANEL_URL="panel.example.com"
if validate_agent_connection >/dev/null; then
    fail "--key accepted a panel address without a scheme"
fi
PANEL_URL="https://panel.example.com/app/"
ENROLL_KEY="short"
if validate_agent_connection >/dev/null; then
    fail "--key accepted a malformed key"
fi
PANEL_URL=""
ENROLL_KEY=""
NODE_NAME=""
CONNECT_URL=""
CONFIGURE_AGENT=0

AGENT_ENV_FILE="$tmp_dir/state/1s-ui-agent"
AGENT_BINARY="$tmp_dir/state/sui-agent"
AGENT_UNIT_FILE="$tmp_dir/state/s-ui-agent.service"
printf '#!/bin/sh\nexit 0\n' >"$AGENT_BINARY"
chmod +x "$AGENT_BINARY"
: >"$AGENT_UNIT_FILE"
: >"$AGENT_ENV_FILE"
: >"$TEST_COMMAND_LOG"
export TEST_AGENT_ACTIVE=1
export TEST_AGENT_ENABLED=1
capture_agent_service_state
assert_eq 1 "$AGENT_WAS_ACTIVE" "active Agent state capture"
assert_eq 1 "$AGENT_WAS_ENABLED" "enabled Agent state capture"
CONFIGURE_AGENT=0
START_SERVICE=1
restore_agent_service_state
assert_eq "restored" "$AGENT_STATE" "Agent state after upgrade restore"
grep -q '^systemctl enable s-ui-agent$' "$TEST_COMMAND_LOG" \
    || fail "upgrade did not restore Agent enablement"
grep -q '^systemctl start s-ui-agent$' "$TEST_COMMAND_LOG" \
    || fail "upgrade did not restart an active Agent"

rm -f "$AGENT_ENV_FILE"
AGENT_WAS_ACTIVE=0
AGENT_WAS_ENABLED=0
AGENT_STATE="configured"
restore_agent_service_state
assert_eq "installed" "$AGENT_STATE" "fresh Agent remains dormant"

if grep -Eq '请选择 \[1/2/3\]|确认按此方案安装|是否继续修改设置' "$installer"; then
    fail "default installer still contains SSH setup prompts"
fi
if grep -q 'config_after_install' "$installer"; then
    fail "default installer still calls the legacy SSH configuration flow"
fi
if grep -q '默认登录：admin / admin' "$installer"; then
    fail "installer still advertises a default Web password"
fi
grep -q '首次打开面板.*Web 向导创建管理员.*SSH 免密登录' "$installer" \
    || fail "installer does not direct fresh installs to first-run Web setup"
grep -q 'capture_agent_service_state' "$installer" \
    || fail "installer does not preserve the Agent service state before upgrade"
grep -q 'restore_agent_service_state' "$installer" \
    || fail "installer does not restore or configure Agent after upgrade"
grep -q '/usr/local/s-ui/db/.controller_mode' "$installer" \
    || fail "legacy full installs do not preserve controller mode"
grep -q '99-xray-runtime.conf' "$installer" \
    || fail "installer does not respect the Web-managed Xray runtime override"

if grep -Eq '^[[:space:]]*swapoff([[:space:]]|$)' "$installer"; then
    fail "installer contains an executable swapoff command"
fi
if grep -q '/proc/sys/vm/drop_caches' "$installer"; then
    fail "installer still forces global page-cache drops"
fi
if grep -q 'bs=64M' "$installer"; then
    fail "installer still uses a 64MB dd buffer"
fi
if grep -q 'read -r -p "反代域名' "$installer"; then
    fail "interactive installer still asks for reverse proxy domain instead of using the server panel"
fi
grep -q '^Environment=SUI_SKIP_CORE=false$' "$repo_root/s-ui.service" \
    || fail "release service unit does not start sing-box by default"
grep -q '^Environment=SUI_FRONTEND_DIR=/usr/local/s-ui/frontend$' "$repo_root/s-ui.service" \
    || fail "the service unit does not enable the built-in frontend"
if grep -Eq '^[[:space:]]*Environment=SUI_API_(LISTEN|PORT)=' "$repo_root/s-ui.service" ||
   grep -Eq 'install_package nginx|systemctl (start|enable|restart) nginx' "$installer"; then
    fail "the Linux installer still pins an internal API listener or requires nginx"
fi
grep -q 's-ui-frontend.tar.gz' "$installer" \
    || fail "installer does not download the independent frontend artifact"

FRONTEND_LISTEN="127.0.0.1"
FRONTEND_PORT=3095
FRONTEND_PATH="/panel/"
FRONTEND_DOMAIN="panel.example.com"
validate_frontend_entry || fail "valid persisted frontend entry was rejected"
FRONTEND_PATH="/"
validate_frontend_entry || fail "root panel path was rejected"
FRONTEND_PATH='/bad path/'
if validate_frontend_entry; then
    fail "unsafe persisted frontend path was accepted"
fi

(
    fixture=$(mktemp -d)
    trap 'rm -rf "$fixture"' EXIT
    PANEL_UNIT="$fixture/s-ui.service"
    PANEL_FRONTEND_CONF="$fixture/frontend.conf"
    FRONTEND_ROOT="$fixture/frontend"
    cp "$repo_root/s-ui.service" "$PANEL_UNIT"
    write_panel_frontend_override || fail "could not configure the panel frontend"
    grep -Fxq "Environment=SUI_FRONTEND_DIR=$FRONTEND_ROOT" "$PANEL_FRONTEND_CONF" \
        || fail "built-in frontend is not enabled"
    if grep -q '^Environment=SUI_API_' "$PANEL_FRONTEND_CONF"; then
        fail "native panel unit does not use the database listener"
    fi
    : >"$PANEL_UNIT"
    write_panel_frontend_override || fail "could not configure an older unit"
    grep -Fxq "Environment=SUI_API_LISTEN=127.0.0.1" "$PANEL_FRONTEND_CONF" \
        || fail "older unit lost its persisted listen address"
    grep -Fxq "Environment=SUI_API_PORT=3095" "$PANEL_FRONTEND_CONF" \
        || fail "older unit lost its persisted port"

    LEGACY_FRONTEND_LINK="$fixture/sites-enabled/s-ui-frontend.conf"
    mkdir -p "$(dirname "$LEGACY_FRONTEND_LINK")" "$fixture/previous"
    systemctl() {
        printf '%s\n' "$*" >>"$fixture/calls"
        return 0
    }
    nginx() {
        printf '%s\n' "nginx $*" >>"$fixture/calls"
        return 0
    }
    port_in_use() { return 1; }
    retire_legacy_frontend_gateway "$fixture/previous" || fail "new install requires nginx"
    [[ ! -e "$fixture/calls" ]] || fail "new install touches nginx"
    printf 'custom frontend\n' >"$fixture/custom.conf"
    ln -s "$fixture/custom.conf" "$LEGACY_FRONTEND_LINK"
    retire_legacy_frontend_gateway "$fixture/previous" || fail "custom nginx site was rejected"
    [[ -L "$LEGACY_FRONTEND_LINK" && ! -e "$fixture/calls" ]] || fail "installer modified a custom nginx site"
    printf '# BEGIN 1S-UI MANAGED FRONTEND GATEWAY\n# END 1S-UI MANAGED FRONTEND GATEWAY\n' >"$fixture/managed.conf"
    ln -sfn "$fixture/managed.conf" "$LEGACY_FRONTEND_LINK"
    retire_legacy_frontend_gateway "$fixture/previous" || fail "managed frontend could not be retired"
    [[ ! -L "$LEGACY_FRONTEND_LINK" && -L "$fixture/previous/legacy-frontend" ]] \
        || fail "managed frontend did not move to the rollback directory"
    grep -Fxq 'reload nginx' "$fixture/calls" || fail "legacy port was not released"
    AGENT_WAS_ACTIVE=0
    PANEL_DB="$fixture/db"
    printf 'before' >"$PANEL_DB"
    printf 'old transactions' >"$PANEL_DB-wal"
    snapshot_panel_database "$fixture/previous" || fail "could not back up SQLite"
    printf 'migration' >"$PANEL_DB"
    printf 'stale' >"$PANEL_DB-shm"
    printf 'later transactions' >"$PANEL_DB-wal"
    rollback_panel_install "$fixture/previous" 0
    assert_eq before "$(cat "$PANEL_DB")" "restored SQLite"
    assert_eq 'old transactions' "$(cat "$PANEL_DB-wal")" "restored SQLite WAL"
    [[ ! -e "$PANEL_DB-shm" ]] || fail "stale SQLite SHM retained"
    [[ -L "$LEGACY_FRONTEND_LINK" ]] || fail "legacy frontend link was not restored"
)

FRONTEND_PATH="/app/"
FRONTEND_LISTEN=""
FRONTEND_PORT=2095
FRONTEND_DOMAIN=""
FRONTEND_URI=""
SUBSCRIPTION_PORT=2096

INSTALL_PROXY=0
PROXY_READY=0
PROXY_ENGINE=""
PROXY_DOMAIN=""
PUBLIC_IP="203.0.113.42"
PUBLIC_IP_SOURCE="test"
assert_eq "http://203.0.113.42:2095/app/" "$(panel_access_url)" "direct panel URL"
assert_eq "否" "$(proxy_summary_label)" "disabled proxy summary"

INSTALL_PROXY=1
PROXY_READY=1
PROXY_ENGINE="caddy"
PROXY_DOMAIN=""
assert_eq "http://203.0.113.42/app/" "$(panel_access_url)" "Caddy IP URL"
assert_eq "是(caddy，已启动)" "$(proxy_summary_label)" "active Caddy summary"

PROXY_DOMAIN="panel.example.com"
assert_eq "https://panel.example.com/app/" "$(panel_access_url)" "Caddy domain URL"

PROXY_READY=0
assert_eq "http://203.0.113.42:2095/app/" "$(panel_access_url)" "failed proxy fallback URL"
assert_eq "否（未启动）" "$(proxy_summary_label)" "failed proxy summary"

PUBLIC_IP=""
assert_eq "http://<服务器公网IP>:2095/app/" "$(panel_access_url)" "unknown public IP placeholder"
valid_ipv4 "198.51.100.8" || fail "valid public IPv4 was rejected"
if valid_ipv4 "999.51.100.8"; then
    fail "invalid IPv4 was accepted"
fi

export SUI_PUBLIC_IP="198.51.100.9"
detect_public_ip
assert_eq "198.51.100.9" "$PUBLIC_IP" "explicit public IP override"
assert_eq "override" "$PUBLIC_IP_SOURCE" "explicit public IP source"
unset SUI_PUBLIC_IP

fetch_public_ipv4() { printf '192.0.2.25'; }
find_local_ipv4() { printf '10.0.0.25'; }
detect_public_ip
assert_eq "192.0.2.25" "$PUBLIC_IP" "external public IP detection"
assert_eq "external" "$PUBLIC_IP_SOURCE" "external public IP source"

fetch_public_ipv4() { return 1; }
detect_public_ip
assert_eq "10.0.0.25" "$PUBLIC_IP" "local IPv4 fallback"
assert_eq "local" "$PUBLIC_IP_SOURCE" "local IPv4 source"

(
    fixture="$tmp_dir/extract-test"
    mkdir -p "$fixture/package"
    printf 'panel' >"$fixture/package/sui"
    printf '[Service]\n' >"$fixture/package/s-ui.service"
    tar -czf "$fixture/old.tar.gz" -C "$fixture/package" .
    extract_panel_release "$fixture/old.tar.gz" "$fixture/old" || fail "legacy release layout rejected"
    ln -s sui "$fixture/package/bad-link"
    tar -czf "$fixture/links.tar.gz" -C "$fixture/package" .
    if extract_panel_release "$fixture/links.tar.gz" "$fixture/links"; then fail "symlink in legacy package"; fi
    : >"$fixture/package/s-ui.service"
    unlink "$fixture/package/bad-link"
    tar -czf "$fixture/empty.tar.gz" -C "$fixture/package" .
    if extract_panel_release "$fixture/empty.tar.gz" "$fixture/empty"; then fail "empty systemd unit accepted"; fi
    # A full filesystem can leave plausible files even when tar returns failure.
    tar() { if [[ $1 == tvf ]]; then command tar "$@"; return; fi; mkdir -p "$4/s-ui"; printf 'partial' >"$4/s-ui/sui"; printf 'partial' >"$4/s-ui/s-ui.service"; return 2; }
    if extract_panel_release "$fixture/old.tar.gz" "$fixture/partial"; then fail "failed extraction accepted"; fi
)
(
    START_SERVICE=1; TUNE_PROFILE=off; TUNE_MODE=once; CHECK_ONLY=0
    CONFIGURE_AGENT=0; CONNECT_URL=""; CONTROLLER_URL=""; AGENT_TOKEN=""; ENROLL_KEY=""; PANEL_URL=""
    FORCE_PROXY=0; FORCE_XRAY=""; BUNDLE_DIR=""; PROXY_DOMAIN=""
    if (parse_args --offline); then fail 'offline without package'; fi
    if (parse_args --bundle "$tmp_dir" --offline --join-prompt); then fail 'offline pairing'; fi
    (parse_args --bundle "$tmp_dir" --offline --check && [[ "$SKIP_HY2" == 1 && "$FORCE_PROXY" == 0 ]]) || fail 'offline check'
    (parse_args --join-prompt && [[ "$PROMPT_JOIN" == 1 && "$CONFIGURE_AGENT" == 1 ]]) || fail 'hidden pairing'
    parse_args --check --manager || fail 'check rejected'
    assert_eq 1 "$CHECK_ONLY" 'preflight enabled'
    apply_install_tuning /does/not/exist || fail 'unexpected default tuning'
    if parse_args --tune; then fail 'missing profile'; fi
    if parse_args --panel --manager; then fail 'missing panel URL'; fi
    if (parse_args --tune-auto); then fail 'automatic without profile'; fi
    if (parse_args --bbr --no-start); then fail 'tuning without control socket'; fi
    if (parse_args --tune unsafe); then fail 'wrong tuning name'; fi
    panel() { assert_eq 'tune once bbr --yes' "$*" 'installer BBR request'; }
    parse_args --bbr && apply_install_tuning panel || fail 'BBR dispatch'
    if apply_install_tuning false; then fail 'tuning failure ignored'; fi
)
(
    cd "$tmp_dir"
    BUNDLE_DIR="$tmp_dir"
    if bundle_archive arm64 >/dev/null 2>&1; then fail "accepted a missing archive"; fi
    touch s-ui-linux-arm64.tar.gz
    assert_eq s-ui-linux-arm64.tar.gz "$(bundle_archive arm64)" 'gzip-only local bundle'
    echo example >s-ui-linux-arm64.tar.xz
    assert_eq s-ui-linux-arm64.tar.xz "$(bundle_archive arm64)" 'prefer compact when present'
    assert_eq s-ui-linux-arm64.tar.gz "$(PATH=/nonexistent bundle_archive arm64)" 'gzip without xz'
    echo frontend >s-ui-frontend.tar.gz
    echo 'echo "$*" >> "$TEST_COMMAND_LOG"' >install.sh
    bash "$repo_root/scripts/package-installer.sh" arm64 v1.8.9 . install.sh
    file=1s-ui-linux-arm64.run
    bash "$file" --verify || fail 'valid package'
    cp "$repo_root/scripts/deploy.sh" .
    if ! command -v sha256sum >/dev/null; then
        printf '%s\n' '#!/bin/sh' 'exec shasum -a 256 "$@"' >bin/sha256sum
    fi
    cat >bin/ssh <<'SSH'
#!/usr/bin/env bash
set -eu
case "${!#}" in
    'uname -sm') echo "Linux ${TEST_MACHINE:-aarch64}" ;;
    *) bash -c "${!#}" ;;
esac
SSH
    printf '%s\n' '#!/bin/sh' 'if [ "$1" = -m ]; then echo "${TEST_MACHINE:-aarch64}"; else echo Linux; fi' >bin/uname
    printf '%s\n' '#!/bin/sh' 'echo 0' >bin/id
    chmod +x bin/*
    sha256sum "$file" >SHA256SUMS
    printf '%s\n' '#!/bin/sh' 'exit 0' >bin/systemctl
    chmod +x bin/systemctl
    printf 'local test fixture' >s-ui-agent-linux-arm64.tar.gz
    sha256sum s-ui-agent-linux-arm64.tar.gz >>SHA256SUMS
    bash "$repo_root/install-agent.sh" --bundle . --check
    for option in --key --token; do
        bash "$repo_root/install-agent.sh" --bundle . --check --panel https://panel.example.com "$option" "$dash_code" ||
            fail "$option rejected a URL-safe value starting with a hyphen"
        if bash "$repo_root/install-agent.sh" --check "$option" --help; then fail "flag instead of $option"; fi
    done
    printf 'corrupted' >>s-ui-agent-linux-arm64.tar.gz
    if bash "$repo_root/install-agent.sh" --bundle . --check; then fail "bad agent checksum"; fi
    if bash "$repo_root/install-agent.sh" --check --token; then fail "missing agent token"; fi
    printf 'v1.8.9\n' >VERSION
    printf '%s\n' '#!/bin/sh' 'echo mipsel_74kc' >bin/apk
    chmod +x bin/apk
    mkdir s-ui-lite
    echo 1.8.9 >s-ui-lite/VERSION
    touch s-ui-lite/sui s-ui-lite/s-ui-lite.init
    tar -czf s-ui-openwrt-mipsel_74kc.tar.gz s-ui-lite
    sha256sum s-ui-openwrt-mipsel_74kc.tar.gz >>SHA256SUMS
    check_router() { sh "$repo_root/install-openwrt.sh" --bundle . --check --no-web "$@"; }
    check_router || fail 'valid local OpenWrt package'
    if check_router --uninstall; then fail 'uninstall during preflight'; fi
    echo 'corrupt' >>s-ui-openwrt-mipsel_74kc.tar.gz
    if check_router; then fail 'bad OpenWrt checksum'; fi
    : >"$TEST_COMMAND_LOG"
    bash deploy.sh test --manager --bbr
    assert_eq 1 "$(grep -c -- '--check --manager --tune bbr' "$TEST_COMMAND_LOG")" 'default preflight'
    if grep -q -- --yes "$TEST_COMMAND_LOG"; then fail 'unrequested install'; fi
    if bash deploy.sh '-Fconfig' --apply; then fail 'SSH argument injection'; fi
    # --apply only reaches the echo fixture, never a real installer.
    if [[ "$EUID" == 0 ]]; then
        bash deploy.sh test --apply --client
        grep -q -- '--yes --client' "$TEST_COMMAND_LOG" || fail 'explicit deploy'
    fi
    for pair in x86_64:amd64 aarch64:arm64 i686:386 armv7l:armv7 armv6l:armv6 armv5tel:armv5 s390x:s390x; do
        target=${pair#*:}
        if [[ "$target" != arm64 ]]; then
            cp s-ui-linux-arm64.tar.xz "s-ui-linux-$target.tar.xz"
            bash "$repo_root/scripts/package-installer.sh" "$target" v1.8.9 . install.sh
            sha256sum "1s-ui-linux-$target.run" >>SHA256SUMS
        fi
        TEST_MACHINE="${pair%:*}" bash deploy.sh test --check --manager || fail "$target preflight"
    done
    if TEST_MACHINE=mips bash deploy.sh test --check; then fail 'unknown architecture'; fi
    printf 'X' >>"$file"
    if bash "$file" --verify; then fail 'corrupt archive'; fi
    if bash deploy.sh test --apply; then fail 'bad checksum'; fi
)
echo "PASS: installer, preflight, deployment and archive safety"
