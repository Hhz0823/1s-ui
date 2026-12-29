#!/bin/bash

red='\033[0;31m'
green='\033[0;32m'
yellow='\033[0;33m'
blue='\033[0;34m'
plain='\033[0m'

cur_dir=$(pwd)

# Decision flags
INSTALL_KIND=""              # client | full (minimal/managed remain aliases)
INSTALL_PANEL=1
SKIP_HY2=0
INSTALL_XRAY=0
BUNDLED_XRAY=0
DISABLE_XRAY=0              # 1 = low-resource runtime cannot use Xray
XRAY_ON_DEMAND=0            # 1 = Xray is installed but never auto-started
INSTALL_PROXY=0
INSTALL_AGENT=1              # Agent files ship with every panel installation
CONFIGURE_AGENT=0            # bind/start Agent only when connection data is supplied
AGENT_WAS_ACTIVE=0
AGENT_WAS_ENABLED=0
AGENT_STATE="installed"
AGENT_ENV_FILE="/etc/default/1s-ui-agent"
AGENT_BINARY="/usr/local/s-ui/sui-agent"
AGENT_UNIT_FILE="/etc/systemd/system/s-ui-agent.service"
PROXY_ENGINE=""              # caddy | ""
PROXY_DOMAIN=""
PROXY_EMAIL=""
PROXY_READY=0                # 1 = reverse proxy was configured and is active
FRONTEND_ROOT="/usr/local/s-ui/frontend"
PANEL_UNIT="/etc/systemd/system/s-ui.service"
PANEL_DB="/usr/local/s-ui/db/s-ui.db"
PANEL_OPTIMIZE_CONF="/etc/systemd/system/s-ui.service.d/optimize.conf"
PANEL_FRONTEND_CONF="/etc/systemd/system/s-ui.service.d/frontend.conf"
LEGACY_FRONTEND_LINK="/etc/nginx/sites-enabled/s-ui-frontend.conf"
FRONTEND_LISTEN=""
FRONTEND_PORT=2095
FRONTEND_PATH="/app/"
FRONTEND_DOMAIN=""
FRONTEND_URI=""
SUBSCRIPTION_PORT=2096
FRONTEND_TARBALL=""
FRONTEND_INSTALL_PENDING=0
INSTALL_MODE="fresh"         # fresh | upgrade
PROFILE="standard"           # low | standard | high
MEM_TOTAL_MB=0
MEM_AVAIL_MB=0
SWAP_MB=0
CPU_CORES=1
DISK_FREE_MB=0
FORCE_INSTALL=0
AUTO_YES=0
FORCE_XRAY=""                # "" | 1 | 0
FORCE_PROXY=""               # "" | 1 | 0
SKIP_CORE=0                  # 1 = SUI_SKIP_CORE (panel web only)
START_SERVICE=1
CHECK_ONLY=0
OFFLINE=0
TUNE_PROFILE="off"
TUNE_MODE="once"
REQUESTED_VERSION=""
BUNDLE_DIR=""
CONTROLLER_URL=""
AGENT_TOKEN=""
CONNECT_URL=""
PROMPT_JOIN=0
AGENT_INSECURE=0
PANEL_URL=""                 # --panel URL --key KEY: bind to a controller with its enrollment key
ENROLL_KEY=""
NODE_NAME=""
PORT80_FREE=1
PORT443_FREE=1
PUBLIC_IP=""
PUBLIC_IP_SOURCE=""          # override | external | local | ""
# Nominal full controller minimum: 1 vCPU, 512 MiB. Linux MemTotal excludes
# reserved pages, so retain the existing usable-memory floor for small VPSes.
CONTROLLER_CPU_CORES=1
CONTROLLER_REPORTED_MEM_MB=400
SINGBOX_ONLY=0

# Runtime files are variables so the safety helpers can be tested without
# touching the host. Production execution keeps these Linux defaults.
MEMINFO_FILE="/proc/meminfo"
PROC_SWAPS_FILE="/proc/swaps"
CGROUP_V2_MEMORY_MAX_FILE="/sys/fs/cgroup/memory.max"
CGROUP_V2_MEMORY_CURRENT_FILE="/sys/fs/cgroup/memory.current"
CGROUP_V2_SWAP_MAX_FILE="/sys/fs/cgroup/memory.swap.max"
CGROUP_V2_SWAP_CURRENT_FILE="/sys/fs/cgroup/memory.swap.current"
CGROUP_V1_MEMORY_MAX_FILE="/sys/fs/cgroup/memory/memory.limit_in_bytes"
CGROUP_V1_MEMORY_CURRENT_FILE="/sys/fs/cgroup/memory/memory.usage_in_bytes"
FSTAB_FILE="/etc/fstab"
MANAGED_SWAP_FILE="/var/lib/s-ui/swapfile"
SWAP_DISK_RESERVE_MB=512
SWAP_PREPARED=0
CGROUP_MEMORY_LIMIT_MB=0
CGROUP_SWAP_BLOCKED=0
CGROUP_SWAP_LIMIT_MB=0

usage() {
    cat <<EOF
用法: install.sh [版本号] [选项]

唯一推荐安装指令:
  bash <(curl -fsSL https://raw.githubusercontent.com/Hhz0823/1s-ui/main/install.sh)

中国大陆服务器（GitHub 慢或连不上时）:
  bash <(curl -fsSL https://ghfast.top/https://raw.githubusercontent.com/Hhz0823/1s-ui/main/install.sh) --mirror cn

下载线路:
  --mirror auto         默认：GitHub 连不上或太慢时自动改用中国大陆加速线路
  --mirror cn           优先中国大陆加速线路（ghfast.top 等镜像），GitHub 兜底
  --mirror github       只用 GitHub 直连
  --mirror URL          自建加速前缀，例如 https://ghfast.top/
                        也可用环境变量 SUI_MIRROR 指定

安装结果:
  统一主控面板 + sing-box + Xray + 休眠 Agent。首次进入 Web 后，向导会设置
  管理员、运行角色与可选主服务器连接；Agent 绑定主服务器后才启动。

作为客户端绑定主控（飞牛 NAS、家里的 Linux 等，可做测速 / 监测中转和代理客户端）:
  bash <(curl -fsSL https://raw.githubusercontent.com/Hhz0823/1s-ui/main/install.sh) --panel 主控地址 --key 绑定密钥
  飞牛 NAS 用普通管理员 SSH 登录时：
  curl -fsSL https://raw.githubusercontent.com/Hhz0823/1s-ui/main/install.sh -o /tmp/1s-ui.sh && sudo bash /tmp/1s-ui.sh --panel 主控地址 --key 绑定密钥
  OpenWrt 软路由请用 install-openwrt.sh。

以下参数仅为旧版自动化兼容，新安装无需使用:
  --minimal, --simple, -m   等同 --client
  --managed-client          安装受管客户端，需提供 --connect 或旧式连接参数
  --full, --complete, --server
                            完整主控制端安装，支持 1 核 / 512 MiB 起，默认双内核

通用选项:
  -y, --yes             兼容旧命令；默认安装本身不再询问安装类型
  --client              安装独立客户端
  --manager             安装统一主控（原生 Web、SD-WAN、双内核）
  --join URL            安装子面板并绑定主控，URL 由主控生成
  --join-prompt         隐藏输入一次性绑定地址，避免进入命令历史或进程参数
  --bundle DIR          从本地发布包安装面板，使用随包 SHA256SUMS 校验
  --with-xray           启用 sing-box + Xray-core 双内核（默认）
  --no-xray             跳过并禁用 Xray-core
  --no-hy2              跳过安装官方 Hysteria 2
  --singbox-only        仅使用 sing-box 内核：不下载、不启动 Xray-core
  --with-proxy          用 Caddy 提供外部反代
  --no-proxy            不安装反代
  --domain DOMAIN       反代域名（HTTPS，多用于全面安装）
  --email EMAIL         ACME 邮箱（Caddy 可选）
  --controller URL      旧式中心面板 URL（需同时提供 --agent-token）
  --agent-token TOKEN   旧式 Agent 注册密钥（需同时提供 --controller）
  --connect URL         主面板生成的连接 API 或一次性连接地址（推荐）
  --panel URL --key KEY 用主控「服务器监控」里的绑定密钥连接主控（与 install-agent.sh 相同）
  --name NAME           在主控上显示的名称（默认主机名）
  --agent-insecure      Agent 连接中心时跳过 TLS 证书校验
  --start-core          安装后自动启动代理内核
  --skip-core           仅面板 Web，不自动启内核（更安全）
  --no-start            只装文件，不 systemctl start
  --offline             仅限本地包，安装时不联网下载或查询公网 IP，不新建绑定
  --check               只读预检系统、资源、部署方案和 TCP 状态，不安装或联网
  --tune PROFILE        健康检查通过后调优，可选 bbr、tcp、quic、balanced、adaptive
  --bbr                 等同 --tune bbr，仅调整 BBR 和受支持的默认队列
  --tune-auto           配合 --tune 或 --bbr 每 15 分钟维护，默认只应用一次
  还原参数              s-ui tune restore --yes
  --force               兼容旧命令；不能绕过主控制端 标配 1 核 / 512 MiB 的最低要求
  -h, --help            显示帮助

EOF
}

parse_args() {
    local args=()
    while [[ $# -gt 0 ]]; do
        case "$1" in
        # Base64url credentials may start with a hyphen, unlike other arguments.
        --agent-token|--key)
            [[ "${2:-}" =~ ^[A-Za-z0-9_-]{32,128}$ ]] || { echo "$1 缺少参数或格式无效" >&2; return 1; } ;;
        --bundle|--domain|--email|--controller|--connect|--join|--panel|--name|--mirror|--tune)
            if [[ -z "${2:-}" || "$2" == -* ]]; then
                echo "$1 缺少参数" >&2
                return 1
            fi ;;
        esac
        case "$1" in
        --check) CHECK_ONLY=1; shift ;;
        --offline) OFFLINE=1; shift ;;
        --tune) TUNE_PROFILE="$2"; shift 2 ;;
        --tune=*) TUNE_PROFILE="${1#--tune=}"; shift ;;
        --bbr) TUNE_PROFILE=bbr; shift ;;
        --tune-auto) TUNE_MODE=auto; shift ;;
        -y | --yes)
            AUTO_YES=1
            shift
            ;;
        --bundle)
            [[ -d "${2:-}" ]] || { echo "Missing bundle directory" >&2; return 1; }
            BUNDLE_DIR=$(cd -- "$2" && pwd -P) || return 1
            shift 2 ;;
        --manager)
            INSTALL_KIND="full"
            shift ;;
        --minimal | --simple | -m)
            INSTALL_KIND="client"
            shift
            ;;
        --full | --complete | --server)
            INSTALL_KIND="full"
            shift
            ;;
        --managed-client | --managed)
            INSTALL_KIND="client"
            CONFIGURE_AGENT=1
            shift
            ;;
        --client)
            INSTALL_KIND="client"
            shift
            ;;
        --with-xray)
            FORCE_XRAY=1
            shift
            ;;
        --no-hy2) SKIP_HY2=1; shift ;;
        --no-xray)
            FORCE_XRAY=0
            shift
            ;;
        --singbox-only | --sing-box-only)
            SINGBOX_ONLY=1
            FORCE_XRAY=0
            shift
            ;;
        --with-proxy)
            FORCE_PROXY=1
            shift
            ;;
        --no-proxy)
            FORCE_PROXY=0
            shift
            ;;
        --domain)
            PROXY_DOMAIN="${2:-}"
            shift 2
            ;;
        --email)
            PROXY_EMAIL="${2:-}"
            shift 2
            ;;
        --controller)
            CONTROLLER_URL="${2:-}"
            CONFIGURE_AGENT=1
            shift 2
            ;;
        --agent-token)
            AGENT_TOKEN="${2:-}"
            CONFIGURE_AGENT=1
            shift 2
            ;;
        --join-prompt) PROMPT_JOIN=1; CONFIGURE_AGENT=1; shift ;;
        --connect | --join)
            CONNECT_URL="${2:-}"
            CONFIGURE_AGENT=1
            shift 2
            ;;
        --panel)
            PANEL_URL="${2:-}"
            shift 2
            ;;
        --key)
            ENROLL_KEY="${2:-}"
            CONFIGURE_AGENT=1
            shift 2
            ;;
        --name)
            NODE_NAME="${2:-}"
            shift 2
            ;;
        --agent-insecure)
            AGENT_INSECURE=1
            shift
            ;;
        --mirror)
            DOWNLOAD_LINE="${2:-}"
            shift 2
            ;;
        --mirror=*)
            DOWNLOAD_LINE="${1#--mirror=}"
            shift
            ;;
        --start-core)
            SKIP_CORE=0
            FORCE_START_CORE=1
            FORCE_SKIP_CORE=0
            shift
            ;;
        --skip-core)
            SKIP_CORE=1
            FORCE_SKIP_CORE=1
            FORCE_START_CORE=0
            shift
            ;;
        --no-start)
            START_SERVICE=0
            shift
            ;;
        --force)
            FORCE_INSTALL=1
            shift
            ;;
        -h | --help)
            usage
            exit 0
            ;;
        -*)
            echo -e "${red}未知参数: $1${plain}"
            usage
            exit 1
            ;;
        *)
            args+=("$1")
            shift
            ;;
        esac
    done
    if [[ "$OFFLINE" == 1 ]]; then
        [[ -n "$BUNDLE_DIR" ]] || { echo "--offline 需要单文件安装器或 --bundle" >&2; return 1; }
        if [[ "$CONFIGURE_AGENT" == 1 || "$FORCE_XRAY" == 1 || "$FORCE_PROXY" == 1 || -n "$PROXY_DOMAIN" ]]; then
            echo "--offline 不支持新绑定或下载额外组件" >&2
            return 1
        fi
        SKIP_HY2=1
        FORCE_PROXY=0
    fi
    if [[ "$PROMPT_JOIN" == 1 && ( -n "$CONNECT_URL$PANEL_URL$CONTROLLER_URL$AGENT_TOKEN$ENROLL_KEY" || "$CHECK_ONLY" == 1 ) ]]; then
        echo "预检请用 --check --client。--join-prompt 不能与其他绑定选项同时使用。" >&2
        return 1
    fi
    case "$TUNE_PROFILE" in off|bbr|tcp|quic|balanced|adaptive) ;; *) echo "未知调优方案" >&2; return 1;; esac
    if [[ "$TUNE_MODE" == auto && "$TUNE_PROFILE" == off ]]; then echo "--tune-auto 需要指定 --tune 或 --bbr" >&2; return 1; fi
    if [[ "$TUNE_PROFILE" != off && "$START_SERVICE" != 1 ]]; then echo "--no-start 无法连接面板执行调优" >&2; return 1; fi
    if [[ "${#args[@]}" -gt 1 || ( "${#args[@]}" -eq 1 && ! "${args[0]}" =~ ^v?[0-9][0-9A-Za-z._-]*$ ) ]]; then
        echo "安装版本或参数无效" >&2; return 1
    fi
    if [[ ${#args[@]} -gt 0 ]]; then
        REQUESTED_VERSION="${args[0]}"
    fi
}

FORCE_SKIP_CORE=0
FORCE_START_CORE=0

release=""

detect_os() {
    if [[ -f /etc/os-release ]]; then
        # shellcheck source=/dev/null
        source /etc/os-release
        release=$ID
    elif [[ -f /usr/lib/os-release ]]; then
        # shellcheck source=/dev/null
        source /usr/lib/os-release
        release=$ID
    else
        echo "检测系统失败，请联系作者！" >&2
        exit 1
    fi
}

arch() {
    case "$(uname -m)" in
    x86_64 | x64 | amd64) echo 'amd64' ;;
    i*86 | x86) echo '386' ;;
    armv8* | armv8 | arm64 | aarch64) echo 'arm64' ;;
    armv7* | armv7 | arm) echo 'armv7' ;;
    armv6* | armv6) echo 'armv6' ;;
    armv5* | armv5) echo 'armv5' ;;
    s390x) echo 's390x' ;;
    *) echo -e "${red}不支持的 CPU 架构！${plain}" && exit 1 ;;
    esac
}

port_in_use() {
    local port="$1"
    if command -v ss >/dev/null 2>&1; then
        ss -lntu 2>/dev/null | awk '{print $5}' | grep -Eq "[:.]${port}$" && return 0
    elif command -v netstat >/dev/null 2>&1; then
        netstat -lntu 2>/dev/null | awk '{print $4}' | grep -Eq "[:.]${port}$" && return 0
    fi
    return 1
}

meminfo_kb() {
    local key="$1"
    awk -v key="${key}:" '$1 == key { print $2; exit }' "$MEMINFO_FILE" 2>/dev/null
}

cgroup_value_kb() {
    local file raw
    for file in "$@"; do
        [[ -r "$file" ]] || continue
        raw=$(tr -d '[:space:]' <"$file" 2>/dev/null || true)
        [[ "$raw" =~ ^[0-9]+$ ]] || continue
        awk -v bytes="$raw" 'BEGIN { printf "%.0f\n", bytes / 1024 }'
        return 0
    done
    echo 0
}

effective_available_kb() {
    local available_kb limit_kb current_kb cgroup_available_kb stat reclaimable_kb
    available_kb=$(meminfo_kb MemAvailable)
    available_kb=${available_kb:-0}
    limit_kb=$(cgroup_value_kb "$CGROUP_V2_MEMORY_MAX_FILE" "$CGROUP_V1_MEMORY_MAX_FILE")
    current_kb=$(cgroup_value_kb "$CGROUP_V2_MEMORY_CURRENT_FILE" "$CGROUP_V1_MEMORY_CURRENT_FILE")
    if [[ "$limit_kb" -gt 0 ]]; then
        # Clean inactive file cache from unpacking the release is reclaimable.
        stat="${CGROUP_V2_MEMORY_CURRENT_FILE%/*}/memory.stat"
        if [[ -r "$CGROUP_V2_MEMORY_CURRENT_FILE" && -r "$stat" ]]; then
            reclaimable_kb=$(awk '$1=="inactive_file"{f=$2} $1=="file_dirty" || $1=="file_writeback"{d+=$2} END{print int((f>d?f-d:0)/1024)}' "$stat")
            (( reclaimable_kb <= current_kb )) && current_kb=$((current_kb - reclaimable_kb))
        fi
        if [[ "$current_kb" -ge "$limit_kb" ]]; then
            cgroup_available_kb=0
        else
            cgroup_available_kb=$((limit_kb - current_kb))
        fi
        if [[ "$available_kb" -eq 0 || "$cgroup_available_kb" -lt "$available_kb" ]]; then
            available_kb="$cgroup_available_kb"
        fi
    fi
    echo "$available_kb"
}

# A systemd service may inherit a tighter v2 limit from an ancestor slice.
select_cgroup_v2_limits() {
    [[ "$CGROUP_V2_MEMORY_MAX_FILE" == /sys/fs/cgroup/memory.max && -r /proc/self/cgroup ]] || return 0
    local sub dir value best_mem="" best_swap=""
    sub=$(sed -n 's/^0::\///p' /proc/self/cgroup)
    [[ "/$sub/" != *"/../"* ]] || return 0
    dir="/sys/fs/cgroup${sub:+/$sub}"
    while :; do
        if read -r value 2>/dev/null <"$dir/memory.max" && [[ "$value" =~ ^[0-9]+$ ]] && [[ -z "$best_mem" || "$value" -lt "$best_mem" ]]; then
            best_mem=$value; CGROUP_V2_MEMORY_MAX_FILE="$dir/memory.max"; CGROUP_V2_MEMORY_CURRENT_FILE="$dir/memory.current"
        fi
        if read -r value 2>/dev/null <"$dir/memory.swap.max" && [[ "$value" =~ ^[0-9]+$ ]] && [[ -z "$best_swap" || "$value" -lt "$best_swap" ]]; then
            best_swap=$value; CGROUP_V2_SWAP_MAX_FILE="$dir/memory.swap.max"; CGROUP_V2_SWAP_CURRENT_FILE="$dir/memory.swap.current"
        fi
        [[ "$dir" != /sys/fs/cgroup ]] || break
        dir=${dir%/*}
    done
}

detect_resources() {
    select_cgroup_v2_limits
    local mem_kb avail_kb swap_kb cgroup_limit_kb swap_limit swap_limit_kb
    CGROUP_MEMORY_LIMIT_MB=0
    CGROUP_SWAP_BLOCKED=0
    CGROUP_SWAP_LIMIT_MB=0
    mem_kb=$(meminfo_kb MemTotal)
    avail_kb=$(effective_available_kb)
    swap_kb=$(meminfo_kb SwapTotal)
    mem_kb=${mem_kb:-0}
    avail_kb=${avail_kb:-0}
    swap_kb=${swap_kb:-0}

    # Containers may expose host /proc/meminfo while enforcing a much smaller
    # cgroup limit. Use the lower value or the installer can misclassify a
    # 512MB LXC container as a large server and trigger its OOM killer.
    cgroup_limit_kb=$(cgroup_value_kb "$CGROUP_V2_MEMORY_MAX_FILE" "$CGROUP_V1_MEMORY_MAX_FILE")
    if [[ "$cgroup_limit_kb" -gt 0 && ( "$mem_kb" -eq 0 || "$cgroup_limit_kb" -lt "$mem_kb" ) ]]; then
        mem_kb="$cgroup_limit_kb"
        CGROUP_MEMORY_LIMIT_MB=$((cgroup_limit_kb / 1024))
    fi

    swap_limit=""
    [[ -r "$CGROUP_V2_SWAP_MAX_FILE" ]] && swap_limit=$(tr -d '[:space:]' <"$CGROUP_V2_SWAP_MAX_FILE" 2>/dev/null || true)
    if [[ "$swap_limit" == "0" ]]; then
        CGROUP_SWAP_BLOCKED=1
        swap_kb=0
    elif [[ "$swap_limit" =~ ^[0-9]+$ ]]; then
        swap_limit_kb=$(awk -v bytes="$swap_limit" 'BEGIN { printf "%.0f\n", bytes / 1024 }')
        CGROUP_SWAP_LIMIT_MB=$((swap_limit_kb / 1024))
        if [[ "$swap_kb" -gt "$swap_limit_kb" ]]; then
            swap_kb="$swap_limit_kb"
        fi
    fi

    MEM_TOTAL_MB=$((mem_kb / 1024))
    MEM_AVAIL_MB=$((avail_kb / 1024))
    SWAP_MB=$((swap_kb / 1024))
    CPU_CORES=$(nproc 2>/dev/null || grep -c ^processor /proc/cpuinfo 2>/dev/null || echo 1)
    DISK_FREE_MB=$(df -Pm /usr/local 2>/dev/null | awk 'NR==2{print $4}')
    [[ -z "$DISK_FREE_MB" ]] && DISK_FREE_MB=$(df -Pm / 2>/dev/null | awk 'NR==2{print $4}')
    [[ -z "$DISK_FREE_MB" ]] && DISK_FREE_MB=0

    if [[ "$MEM_TOTAL_MB" -lt 900 || ( "$MEM_TOTAL_MB" -lt 1200 && "$SWAP_MB" -eq 0 ) || "$CPU_CORES" -lt 2 ]]; then
        PROFILE="low"
    elif [[ "$MEM_TOTAL_MB" -lt 2800 || "$CPU_CORES" -lt 4 ]]; then
        PROFILE="standard"
    else
        PROFILE="high"
    fi

    if [[ -x /usr/local/s-ui/sui ]] || systemctl list-unit-files 2>/dev/null | grep -q '^s-ui\.service'; then
        INSTALL_MODE="upgrade"
    else
        INSTALL_MODE="fresh"
    fi

    for p in 80 443; do
        if port_in_use "$p"; then
            [[ "$p" == "80" ]] && PORT80_FREE=0
            [[ "$p" == "443" ]] && PORT443_FREE=0
        else
            [[ "$p" == "80" ]] && PORT80_FREE=1
            [[ "$p" == "443" ]] && PORT443_FREE=1
        fi
    done
}

resolve_install_profile() {
    if [[ -z "$INSTALL_KIND" ]]; then
        if [[ "$CONFIGURE_AGENT" == 0 && "$INSTALL_MODE" == fresh && "$CPU_CORES" -ge "$CONTROLLER_CPU_CORES" && "$MEM_TOTAL_MB" -ge "$CONTROLLER_REPORTED_MEM_MB" ]]; then INSTALL_KIND=full; else INSTALL_KIND=client; fi
    fi
    case "$INSTALL_KIND" in
    minimal | managed)
        INSTALL_KIND="client"
        ;;
    client | full)
        ;;
    *)
        echo -e "${red}未知安装方案: ${INSTALL_KIND}${plain}"
        return 1
        ;;
    esac
}

validate_agent_connection() {
    [[ "$CONFIGURE_AGENT" -eq 1 ]] || return 0
    if [[ -n "$ENROLL_KEY" ]]; then
        if [[ -n "$CONNECT_URL" || -n "$AGENT_TOKEN" ]]; then
            echo -e "${red}--key 不能与 --connect 或 --agent-token 同时使用。${plain}"
            return 1
        fi
        if [[ ! "$PANEL_URL" =~ ^https?://[^[:space:]\'\"\\#]+$ ]]; then
            echo -e "${red}--key 需要用 --panel 指定主控面板地址，例如 https://panel.example.com:2095/app/${plain}"
            return 1
        fi
        if [[ ! "$ENROLL_KEY" =~ ^[A-Za-z0-9_-]{32,128}$ ]]; then
            echo -e "${red}绑定密钥格式无效，请从主控面板重新复制。${plain}"
            return 1
        fi
        CONNECT_URL="${PANEL_URL%/}/agent/v1/enroll#${ENROLL_KEY}"
    fi
    if [[ -n "$CONNECT_URL" ]]; then
        local endpoint code
        endpoint="${CONNECT_URL%%#*}"
        code="${CONNECT_URL#*#}"
        if [[ ! "$endpoint" =~ ^https?://[^[:space:]\'\"\\]+/agent/v1/(pair|enroll)$ ]] || [[ ! "$code" =~ ^[A-Za-z0-9_-]{32,128}$ ]]; then
            echo -e "${red}主服务器连接 API 或一次性地址格式无效。${plain}"
            return 1
        fi
        return 0
    fi
    if [[ ! "$CONTROLLER_URL" =~ ^https?://[^[:space:]\'\"\\]+$ ]]; then
        echo -e "${red}自动绑定需要 --connect，或有效的 --controller URL。${plain}"
        return 1
    fi
    if [[ ! "$AGENT_TOKEN" =~ ^[A-Za-z0-9_-]{32,128}$ ]]; then
        echo -e "${red}自动绑定需要 --connect，或有效的 --agent-token。${plain}"
        return 1
    fi
}

# Apply component defaults from INSTALL_KIND, then honor FORCE_* overrides.
apply_kind_defaults() {
    local xray_reason="" proxy_reason="" core_reason=""

    DISABLE_XRAY=0
    XRAY_ON_DEMAND=0

    INSTALL_AGENT=1
    validate_agent_connection || return 1

    if [[ "$INSTALL_KIND" == "full" ]]; then
        INSTALL_XRAY=1
        INSTALL_PROXY=0
        INSTALL_AGENT=1
        SKIP_CORE=0
        xray_reason="统一主控：安装 Xray-core"
        proxy_reason="面板原生提供 Web 服务"
        core_reason="全面服务端：自动启动代理内核"
        if [[ "$CPU_CORES" -lt "$CONTROLLER_CPU_CORES" || "$MEM_TOTAL_MB" -lt "$CONTROLLER_REPORTED_MEM_MB" ]]; then
            echo -e "${red}完整主控制端支持 1 核 / 标配 512 MiB 起；检测到 ${CPU_CORES} 核、可识别内存 ${MEM_TOTAL_MB} MiB。${plain}"
            return 1
        fi
    else
        INSTALL_KIND="client"
        INSTALL_XRAY=1
        INSTALL_PROXY=0
        SKIP_CORE=0
        core_reason="启动 Web 面板与双内核"
        xray_reason="默认同时运行 sing-box 与 Xray-core"
        proxy_reason="默认不安装反代，可稍后在面板设置中启用"
    fi

    # Explicit core flags win over kind defaults
    if [[ "$FORCE_SKIP_CORE" -eq 1 ]]; then
        SKIP_CORE=1
        core_reason="用户指定 --skip-core"
    elif [[ "$FORCE_START_CORE" -eq 1 ]]; then
        SKIP_CORE=0
        core_reason="用户指定 --start-core"
    elif [[ "$INSTALL_MODE" == upgrade ]] &&
         { [[ -e /usr/local/s-ui/db/.skip_core ]] || grep -Fqx 'Environment=SUI_SKIP_CORE=true' "$PANEL_OPTIMIZE_CONF" 2>/dev/null; }; then
        SKIP_CORE=1
        core_reason="保留升级前的仅启动面板设置"
    fi

    # Explicit component overrides
    if [[ "$FORCE_XRAY" == "0" || "$SINGBOX_ONLY" -eq 1 ]]; then
        DISABLE_XRAY=1
        INSTALL_XRAY=0
        xray_reason="已选择仅运行 sing-box"
    elif [[ -z "$FORCE_XRAY" && "$INSTALL_MODE" == upgrade ]] &&
         grep -Fqx 'Environment=SUI_DISABLE_XRAY=true' /etc/systemd/system/s-ui.service.d/99-xray-runtime.conf 2>/dev/null; then
        DISABLE_XRAY=1
        INSTALL_XRAY=0
        xray_reason="保留管理员在面板中禁用 Xray 的选择"
    elif [[ -z "$(xray_asset)" ]]; then
        DISABLE_XRAY=1
        INSTALL_XRAY=0
        xray_reason="当前架构无 Xray 发布包，仅运行 sing-box"
    fi

    if [[ "$FORCE_PROXY" == "1" || -n "$PROXY_DOMAIN" ]]; then
        if [[ "$FORCE_PROXY" == "0" ]]; then
            INSTALL_PROXY=0
            PROXY_ENGINE=""
            proxy_reason="用户指定 --no-proxy"
        else
            if ! systemctl is-active --quiet caddy 2>/dev/null &&
                { [[ "$PORT80_FREE" -ne 1 ]] || [[ -n "$PROXY_DOMAIN" && "$PORT443_FREE" -ne 1 ]]; }; then
                INSTALL_PROXY=0
                PROXY_ENGINE=""
                proxy_reason="公网反代端口已占用，使用面板直连入口"
            else
                INSTALL_PROXY=1
                PROXY_ENGINE="caddy"
                proxy_reason="启用 Caddy 反代"
            fi
        fi
    fi
    if [[ "$FORCE_PROXY" == "0" ]]; then
        INSTALL_PROXY=0
        PROXY_ENGINE=""
        proxy_reason="用户指定 --no-proxy"
    fi
    if [[ "$MEM_TOTAL_MB" -lt 1500 ]]; then
        if [[ "$INSTALL_PROXY" -eq 1 ]]; then
            INSTALL_PROXY=0
            PROXY_ENGINE=""
            proxy_reason="内存 <1.5G：安装期强制延后反代，避免与面板叠加"
        fi
    fi

    echo -e "${blue}========== 安装方案 ==========${plain}"
    echo -e "系统：${green}${PRETTY_NAME:-$release}${plain} | 架构：$(arch) | 内核：$(uname -r)"
    echo -e "资源：${CPU_CORES} 核 / 内存 ${MEM_TOTAL_MB}MB（可用 ${MEM_AVAIL_MB}MB）/ Swap ${SWAP_MB}MB / 磁盘约 ${DISK_FREE_MB}MB"
    if [[ "$CGROUP_MEMORY_LIMIT_MB" -gt 0 ]]; then
        echo -e "容器限制：内存上限 ${CGROUP_MEMORY_LIMIT_MB}MB$([ "$CGROUP_SWAP_BLOCKED" -eq 1 ] && echo ' / 禁止 Swap' || true)$([ "$CGROUP_SWAP_LIMIT_MB" -gt 0 ] && echo " / Swap 上限 ${CGROUP_SWAP_LIMIT_MB}MB" || true)"
    fi
    echo -e "档位：${PROFILE} | 面板：${INSTALL_MODE}"
    if [[ "$INSTALL_KIND" == "full" ]]; then
        echo -e "模式：${green}完整主控制端 (--manager)${plain}"
    else
        echo -e "模式：${green}统一客户端${plain}"
    fi
    echo -e "组件：Xray=$(xray_summary_label)  反代=$([ "$INSTALL_PROXY" -eq 1 ] && echo "是(${PROXY_ENGINE:-?})" || echo 否)  Agent=$([ "$CONFIGURE_AGENT" -eq 1 ] && echo 安装并绑定 || echo 安装但休眠)  自动启内核=$([ "$SKIP_CORE" -eq 1 ] && echo 否 || echo 是)"
    echo -e "  Xray：${xray_reason}"
    echo -e "  反代：${proxy_reason}"
    echo -e "  内核：${core_reason}"
    if [[ "$OFFLINE" == 1 ]]; then echo "  离线安装，跳过在线组件和公网 IP 查询"; fi
    if [[ "$TUNE_PROFILE" != off ]]; then
        echo "  网络调优：$TUNE_PROFILE / $TUNE_MODE（面板健康检查通过后执行）"
    fi
    echo -e "${blue}==============================${plain}"

    if [[ "$INSTALL_KIND" == "full" && -z "$PROXY_DOMAIN" && "$INSTALL_PROXY" -eq 1 ]]; then
        echo -e "${yellow}反代将先使用服务器 IP 的 HTTP:80。安装后请在「面板设置 → 服务端面板」配置域名。${plain}"
    fi
}

analyze_vps() {
    detect_resources
    resolve_install_profile || return 1
    apply_kind_defaults || return 1
}

# A full checksum list can accompany a single downloaded archive.
bundle_archive() {
    local prefix="s-ui-linux-$1.tar"
    if [[ -f "$BUNDLE_DIR/$prefix.xz" ]] && command -v xz >/dev/null; then
        echo "$prefix.xz"
    elif [[ -f "$BUNDLE_DIR/$prefix.gz" ]]; then
        echo "$prefix.gz"
    elif [[ -f "$BUNDLE_DIR/$prefix.xz" ]]; then
        echo "缺少 xz，请安装 xz-utils 或使用 .tar.gz 包" >&2
        return 1
    else
        echo "缺少 $prefix.xz 或 $prefix.gz" >&2
        return 1
    fi
}

# A preflight never loads modules, applies settings or redeems a pairing link.
check_install_plan() {
    local name expected current="未知" available="未知" queue="未知" base=/proc/sys/net
    require_install_disk_budget 384 || return 1
    command -v systemctl >/dev/null || { echo "缺少 systemctl，需要 Linux + systemd。" >&2; return 1; }
    if [[ "$OFFLINE" == 1 ]] && ! curl --version >/dev/null 2>&1; then
        echo "离线安装需要可运行的 curl 以检查本机服务" >&2
        return 1
    fi
    if [[ -n "$BUNDLE_DIR" ]]; then
        name=$(bundle_archive "$(arch)") || return 1
        [[ -s "$BUNDLE_DIR/VERSION" && -s "$BUNDLE_DIR/SHA256SUMS" ]] || { echo "本地安装包缺少版本或校验清单" >&2; return 1; }
        for name in "$name" s-ui-frontend.tar.gz; do
            [[ -s "$BUNDLE_DIR/$name" ]] || { echo "缺少 $name" >&2; return 1; }
            expected=$(release_digest "$name" "$BUNDLE_DIR/SHA256SUMS") || return 1
            matches_sha256 "$BUNDLE_DIR/$name" "$expected" || { echo "$name SHA-256 校验失败" >&2; return 1; }
            echo "$name SHA-256 校验通过"
        done
    fi
    if [[ -r "$base/ipv4/tcp_congestion_control" ]]; then read -r current < "$base/ipv4/tcp_congestion_control"; fi
    if [[ -r "$base/ipv4/tcp_available_congestion_control" ]]; then read -r available < "$base/ipv4/tcp_available_congestion_control"; fi
    if [[ -r "$base/core/default_qdisc" ]]; then read -r queue < "$base/core/default_qdisc"; fi
    printf 'TCP %s  ·  可用算法 %s  ·  默认队列 %s\n' "$current" "$available" "$queue"
    echo "预检完成。未下载、未绑定、未修改系统。面板启动后可用 s-ui tune status 检查调优能力。"
}

apply_install_tuning() {
    [[ "$TUNE_PROFILE" != off ]] || return 0
    local panel="${1:-/usr/local/s-ui/sui}"
    if "$panel" tune "$TUNE_MODE" "$TUNE_PROFILE" --yes; then
        echo "可用 s-ui tune status 查看，s-ui tune restore --yes 还原已保存参数。"
    else
        echo "面板已安装，网络调优未完成。请检查服务权限和现有快照，再运行 s-ui tune status。" >&2
        return 1
    fi
}

apply_systemd_optimize() {
    local unit="$PANEL_UNIT"
    [[ -f "$unit" ]] || return 0

    # Strip dangerous hard memory caps if present (from older installs).
    # Hard MemoryMax can thrash small VPS into a reboot-like freeze.
    sed -i '/^MemoryMax=/d;/^MemoryHigh=/d' "$unit" 2>/dev/null || true

    mkdir -p "$(dirname "$PANEL_OPTIMIZE_CONF")" || return 1
    local skip_line="Environment=SUI_SKIP_CORE=false"
    local xray_line="Environment=SUI_DISABLE_XRAY=false"
    local xray_mode_line="Environment=SUI_XRAY_ON_DEMAND=false"
    local go_mem_lines=""
    if [[ "$SKIP_CORE" -eq 1 ]]; then
        skip_line="Environment=SUI_SKIP_CORE=true"
        mkdir -p /usr/local/s-ui/db
        touch /usr/local/s-ui/db/.skip_core
        chmod 644 /usr/local/s-ui/db/.skip_core
    else
        rm -f /usr/local/s-ui/db/.skip_core
    fi
    if [[ "$DISABLE_XRAY" -eq 1 ]]; then
        xray_line="Environment=SUI_DISABLE_XRAY=true"
        mkdir -p /usr/local/s-ui/db
        touch /usr/local/s-ui/db/.disable_xray
        chmod 644 /usr/local/s-ui/db/.disable_xray
    else
        rm -f /usr/local/s-ui/db/.disable_xray
    fi
    if [[ "$XRAY_ON_DEMAND" -eq 1 ]]; then
        xray_mode_line="Environment=SUI_XRAY_ON_DEMAND=true"
        mkdir -p /usr/local/s-ui/db
        touch /usr/local/s-ui/db/.xray_on_demand
        chmod 644 /usr/local/s-ui/db/.xray_on_demand
    else
        rm -f /usr/local/s-ui/db/.xray_on_demand
    fi

    # Installer owns optimize.conf. The later 99-xray-runtime.conf is owned by
    # the Web component manager and intentionally takes precedence.
    if [[ "$INSTALL_MODE" == "fresh" || -n "$FORCE_XRAY" || "$SINGBOX_ONLY" -eq 1 ]]; then
        rm -f /etc/systemd/system/s-ui.service.d/99-xray-runtime.conf
        rm -f /usr/local/s-ui/db/.xray_enabled
    fi
    if [[ "$INSTALL_KIND" == "full" ]]; then
        mkdir -p /usr/local/s-ui/db
        touch /usr/local/s-ui/db/.controller_mode
        chmod 600 /usr/local/s-ui/db/.controller_mode
    elif [[ "$INSTALL_MODE" == "fresh" ]]; then
        rm -f /usr/local/s-ui/db/.controller_mode
    fi

    # Cap Go heap so panel web UI does not balloon toward total RAM.
    # Cores are separate processes (Xray) or started later (sing-box).
    if [[ "$MEM_TOTAL_MB" -lt 1200 ]]; then
        go_mem_lines=$'Environment=GOMEMLIMIT=180MiB\nEnvironment=GOGC=40'
    elif [[ "$MEM_TOTAL_MB" -lt 2048 ]]; then
        go_mem_lines=$'Environment=GOMEMLIMIT=280MiB\nEnvironment=GOGC=50'
    elif [[ "$MEM_TOTAL_MB" -lt 4096 ]]; then
        go_mem_lines=$'Environment=GOMEMLIMIT=512MiB\nEnvironment=GOGC=75'
    fi

    cat >"$PANEL_OPTIMIZE_CONF" <<EOF || return 1
[Service]
# Prefer killing the panel, not the whole VPS, under memory pressure.
OOMScoreAdjust=800
Nice=10
${skip_line}
${xray_line}
${xray_mode_line}
${go_mem_lines}
EOF
    chmod 0644 "$PANEL_OPTIMIZE_CONF" || return 1

    if [[ "$SKIP_CORE" -eq 1 ]]; then
        echo -e "${green}已启用安全模式：面板启动时不自动加载 sing-box/Xray（防 OOM 关机）${plain}"
        echo -e "${yellow}需要代理时在面板配置入站后点「重启内核」${plain}"
    else
        echo -e "${yellow}已配置为自动启动 sing-box 代理内核${plain}"
    fi
    if [[ "$DISABLE_XRAY" -eq 1 ]]; then
        echo -e "${green}低配档位仅启用 sing-box；Xray-core 不下载、不启动${plain}"
    elif [[ "$XRAY_ON_DEMAND" -eq 1 ]]; then
        echo -e "${yellow}低配双内核：默认使用 sing-box；Xray-core 仅在面板中手动启动${plain}"
    fi
    if [[ -n "$go_mem_lines" ]]; then
        echo -e "${green}已限制面板 Go 内存（GOMEMLIMIT），降低 OOM 风险${plain}"
    fi
    return 0
}

install_base() {
    # Only install missing tools. Never full upgrade. Skip apt update when possible
    # (apt update alone can OOM tiny VPS during install).
    local bin required=(curl tar) packages=()
    [[ "$INSTALL_XRAY" -eq 1 && "$OFFLINE" == 0 ]] && required+=(unzip)
    for bin in "${required[@]}"; do
        command -v "$bin" >/dev/null 2>&1 || packages+=("$bin")
    done
    if [[ "${#packages[@]}" -eq 0 ]]; then
        curl --version >/dev/null 2>&1 || { echo "curl 无法运行，请检查系统依赖" >&2; return 1; }
        echo -e "${green}基础工具已就绪，跳过包管理器安装（省内存）${plain}"
        return 0
    fi
    if [[ "$OFFLINE" == 1 ]]; then echo "离线安装缺少工具 ${packages[*]}" >&2; return 1; fi
    echo -e "${yellow}缺少基础工具：${packages[*]}。正在用系统包管理器安装…${plain}"
    packages+=(ca-certificates)
    case "${release}" in
    centos | almalinux | rocky | oracle)
        yum install -y -q "${packages[@]}"
        ;;
    fedora)
        dnf install -y -q "${packages[@]}"
        ;;
    arch | manjaro | parch)
        pacman -Sy --noconfirm "${packages[@]}"
        ;;
    opensuse-tumbleweed)
        zypper -q install -y "${packages[@]}"
        ;;
    *)
        local apt_options=(-o DPkg::Lock::Timeout=30 -o Acquire::http::Timeout=15 -o Acquire::https::Timeout=15 -o Acquire::Retries=0)
        local apt_install=(apt-get "${apt_options[@]}" install -y --no-install-recommends)
        if DEBIAN_FRONTEND=noninteractive "${apt_install[@]}" "${packages[@]}"; then
            return 0
        fi
        [[ "$MEM_TOTAL_MB" -ge 1500 ]] || return 1
        echo -e "${yellow}安装依赖失败，正在刷新 APT 软件源索引（最多 90 秒）…${plain}"
        timeout 90s apt-get "${apt_options[@]}" update || echo -e "${yellow}索引刷新未完成，将使用可用索引重试一次。${plain}" >&2
        DEBIAN_FRONTEND=noninteractive "${apt_install[@]}" "${packages[@]}"
        ;;
    esac
}

# Xray-core release installed when GitHub cannot say which one is the latest;
# the panel installs the same one in that case.
XRAY_FALLBACK_VERSION="v26.11.9"

# Download lines. A GitHub mirror serves a github.com or
# raw.githubusercontent.com URL put after its prefix. GH_SOURCES lists the
# sources in the order they are tried; "" is GitHub itself.
GH_BUILTIN_MIRRORS=("https://ghfast.top/" "https://gh-proxy.com/" "https://ghproxy.net/")
DOWNLOAD_LINE="${SUI_MIRROR:-auto}"   # auto | github | cn | mirror prefix URL
GH_SOURCES=()

# github_reachable succeeds when github.com answers within a few seconds.
github_reachable() {
    curl -sI -o /dev/null --connect-timeout 5 --max-time 8 "https://github.com/Hhz0823/1s-ui/releases/latest" 2>/dev/null
}

resolve_download_sources() {
    [[ ${#GH_SOURCES[@]} -gt 0 ]] && return 0
    local line="$DOWNLOAD_LINE" mirror
    case "$line" in
    github)
        GH_SOURCES=("")
        ;;
    cn)
        echo -e "${green}使用中国大陆加速线路下载${plain}" >&2
        GH_SOURCES=("${GH_BUILTIN_MIRRORS[@]}" "")
        ;;
    http://* | https://*)
        [[ "$line" == */ ]] || line="${line}/"
        echo -e "${green}使用加速线路 ${line} 下载${plain}" >&2
        GH_SOURCES=("$line" "")
        for mirror in "${GH_BUILTIN_MIRRORS[@]}"; do
            [[ "$mirror" != "$line" ]] && GH_SOURCES+=("$mirror")
        done
        ;;
    *)
        if [[ "$line" != "auto" && -n "$line" ]]; then
            echo -e "${yellow}未知下载线路 ${line}，按 auto 处理${plain}" >&2
        fi
        if github_reachable; then
            GH_SOURCES=("" "${GH_BUILTIN_MIRRORS[@]}")
        else
            echo -e "${yellow}无法直连 GitHub，自动改用中国大陆加速线路${plain}" >&2
            GH_SOURCES=("${GH_BUILTIN_MIRRORS[@]}" "")
        fi
        ;;
    esac
}

source_name() {
    if [[ -z "$1" ]]; then
        echo "GitHub"
    else
        echo "$1" | sed -E 's#^https?://([^/]+).*#\1#'
    fi
}

# Only the installer holding the installation lock may reuse partial archives.
# Keep downloads separate from the per-run backups and extracted executables.
RELEASE_CACHE=""
use_release_cache() {
    local dir="$1" mode
    RELEASE_CACHE=""
    if ! mkdir -m 700 "$dir" 2>/dev/null; then
        [[ -d "$dir" && ! -L "$dir" && -O "$dir" ]] || return 1
        mode=$(stat -c %a "$dir" 2>/dev/null || stat -f %Lp "$dir") || return 1
        [[ "$mode" == 700 ]] || return 1
    fi
    RELEASE_CACHE="$dir"
}

release_digest() {
    local expected
    command -v sha256sum >/dev/null || { echo "需要 sha256sum 才能验证发布包" >&2; return 1; }
    expected=$(awk -v n="$1" '$2 == n || $2 == "*" n {print tolower($1)}' "$2") || return 1
    [[ "$expected" =~ ^[0-9a-f]{64}$ ]] || { echo "$1 缺少唯一有效的 SHA-256 校验值" >&2; return 1; }
    printf '%s' "$expected"
}

matches_sha256() {
    local actual
    actual=$(sha256sum "$1") && [[ "${actual%% *}" == "$2" ]]
}

# Only archives pinned to the current release digest may resume across sources.
gh_download() {
    local url="$1" out="$2" expected="${3:-}" src index=0 total attempt resume rc http
    local limit=3600 max_bytes=$((256 << 20))
    local args
    case "$url" in
        */SHA256SUMS|*/hashes.txt|*.dgst) limit=45; max_bytes=$((1 << 20)) ;;
        */s-ui-frontend.tar.gz) max_bytes=$((64 << 20)) ;;
    esac
    if [[ -s "$out" && $(wc -c <"$out") -gt $max_bytes ]]; then rm -f -- "$out" || return 1; fi
    if [[ -n "$expected" && -s "$out" ]] && matches_sha256 "$out" "$expected"; then
        echo "已校验并复用下载文件 ${url##*/}"
        return 0
    fi
    resolve_download_sources
    total=${#GH_SOURCES[@]}
    for src in "${GH_SOURCES[@]}"; do
        index=$((index + 1))
        echo -e "下载（$(source_name "$src")）：${url}"
        for attempt in 1 2; do
            args=(-fL --connect-timeout 15 --max-time "$limit" --max-filesize "$max_bytes"
                  --speed-limit 1024 --speed-time 20 -o "$out")
            resume=0
            if [[ -n "$expected" && -s "$out" ]]; then
                echo "尝试断点续传 ${url##*/}，已下载 $(wc -c <"$out") 字节"
                args+=(--continue-at -)
                resume=1
            fi
            rc=0
            http=$(curl -q "${args[@]}" -w '%{http_code}' "${src}${url}") || rc=$?
            if [[ $rc == 63 || ( -s "$out" && $(wc -c <"$out") -gt $max_bytes ) ]]; then
                echo "${url##*/} 超过下载大小限制" >&2
                rm -f -- "$out" || return 1
                break
            fi
            if [[ $rc == 0 ]]; then
                if [[ -z "$expected" ]] || matches_sha256 "$out" "$expected"; then return 0; fi
                echo "${url##*/} SHA-256 校验失败，丢弃不完整或损坏的文件" >&2
                rm -f -- "$out" || return 1
                [[ $resume == 1 ]] || break
            elif [[ $resume == 1 && ( $rc == 33 || "$http" == 416 ) ]]; then
                echo "该线路无法续传，从头下载 ${url##*/}" >&2
                rm -f -- "$out" || return 1
            elif [[ $index -lt $total || $rc == 23 || ( $rc == 22 && "$http" != 5?? && "$http" != 429 && "$http" != 408 ) ]]; then
                break
            elif [[ $attempt == 1 ]]; then
                sleep 2
            fi
        done
        [[ $index -lt $total ]] && echo -e "${yellow}$(source_name "$src") 下载失败，换下一条线路${plain}"
    done
    if [[ -z "$expected" ]]; then rm -f -- "$out"
    elif [[ -n "$RELEASE_CACHE" && -s "$out" ]]; then
        echo "已保留下载进度。重新运行同版本安装命令即可尝试续传。" >&2
    fi
    return 1
}

# The manifest is fetched anew for every run. Only the validated digest and
# fixed asset name are used as the cache key, never the remote tag or URL.
get_release_file() {
    local version="$1" name="$2" dir="$3" expected old
    expected=$(release_digest "$name" "$dir/SHA256SUMS") || return 1
    RELEASE_FILE="$dir/$name"
    if [[ -n "$BUNDLE_DIR" ]]; then
        cp -- "$BUNDLE_DIR/$name" "$RELEASE_FILE" || return 1
        matches_sha256 "$RELEASE_FILE" "$expected" || { echo "$name SHA-256 校验失败" >&2; return 1; }
    else
        if [[ -n "$RELEASE_CACHE" ]]; then
            RELEASE_FILE="$RELEASE_CACHE/$name.$expected.part"
            [[ ! -L "$RELEASE_FILE" && ( ! -e "$RELEASE_FILE" || -f "$RELEASE_FILE" ) ]] || return 1
            for old in "$RELEASE_CACHE/$name".*.part; do
                if [[ -f "$old" && "$old" != "$RELEASE_FILE" ]]; then rm -f -- "$old" || return 1; fi
            done
        fi
        gh_download "https://github.com/Hhz0823/1s-ui/releases/download/$version/$name" "$RELEASE_FILE" "$expected" || return 1
    fi
    echo -e "${green}${name} SHA-256 校验通过${plain}"
}

# github_latest_tag prints the latest stable tag of a GitHub repository: from
# the API, else from the /releases/latest redirect on github.com or a mirror,
# which still answer where api.github.com is blocked or rate limited.
github_latest_tag() {
    local repo="$1" tag="" src
    tag=$(curl -fsSL --connect-timeout 10 --max-time 20 "https://api.github.com/repos/${repo}/releases/latest" 2>/dev/null | grep '"tag_name":' | head -1 | sed -E 's/.*"([^"]+)".*/\1/')
    if [[ ! "$tag" =~ ^v?[0-9]+\.[0-9]+\.[0-9]+ ]]; then
        resolve_download_sources
        for src in "${GH_SOURCES[@]}"; do
            # Mirrors pass the redirect on or follow it to the release page;
            # either names the tag.
            tag=$(curl -sL -D - --connect-timeout 10 --max-time 20 "${src}https://github.com/${repo}/releases/latest" 2>/dev/null | tr -d '\r' | grep -oE "/${repo}/releases/tag/[^/?#\"'<> ]+" | head -1 | sed -E 's#.*/releases/tag/##')
            [[ "$tag" =~ ^v?[0-9]+\.[0-9]+\.[0-9]+ ]] && break
        done
    fi
    [[ "$tag" =~ ^v?[0-9]+\.[0-9]+\.[0-9]+ ]] && echo "$tag"
}

xray_asset() {
    case "$(arch)" in
    amd64) echo 'Xray-linux-64.zip' ;;
    386) echo 'Xray-linux-32.zip' ;;
    arm64) echo 'Xray-linux-arm64-v8a.zip' ;;
    armv7) echo 'Xray-linux-arm32-v7a.zip' ;;
    armv6) echo 'Xray-linux-arm32-v6.zip' ;;
    armv5) echo 'Xray-linux-arm32-v5.zip' ;;
    s390x) echo 'Xray-linux-s390x.zip' ;;
    *) echo '' ;;
    esac
}

install_package() {
    local pkg="$1"
    case "${release}" in
    centos | almalinux | rocky | oracle)
        yum install -y -q "$pkg"
        ;;
    fedora)
        dnf install -y -q "$pkg"
        ;;
    arch | manjaro | parch)
        pacman -Sy --noconfirm "$pkg"
        ;;
    opensuse-tumbleweed)
        zypper -q install -y "$pkg"
        ;;
    *)
        DEBIAN_FRONTEND=noninteractive apt-get install -y -q "$pkg"
        ;;
    esac
}

install_caddy_pkg() {
    if command -v caddy >/dev/null 2>&1; then
        return 0
    fi
    case "${release}" in
    ubuntu | debian | armbian)
        apt-get update -qq
        # Official Caddy repo when available; fall back to distro package.
        if ! DEBIAN_FRONTEND=noninteractive apt-get install -y -q caddy 2>/dev/null; then
            apt-get install -y -q debian-keyring debian-archive-keyring apt-transport-https 2>/dev/null || true
            curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/gpg.key' 2>/dev/null | gpg --dearmor -o /usr/share/keyrings/caddy-stable-archive-keyring.gpg 2>/dev/null || true
            curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/debian.deb.txt' 2>/dev/null | tee /etc/apt/sources.list.d/caddy-stable.list >/dev/null 2>&1 || true
            apt-get update -qq 2>/dev/null || true
            DEBIAN_FRONTEND=noninteractive apt-get install -y -q caddy || return 1
        fi
        ;;
    *)
        install_package caddy || return 1
        ;;
    esac
    command -v caddy >/dev/null 2>&1
}

write_caddy_config() {
    local domain="$1"
    local email="$2"
    local panel_port="${3:-2095}"
    mkdir -p /etc/caddy
    local tmp
    tmp=$(mktemp "/etc/caddy/.Caddyfile.s-ui.XXXXXX") || return 1
    {
        echo "# BEGIN 1S-UI MANAGED REVERSE PROXY"
        if [[ -n "$domain" && -n "$email" ]]; then
            echo "{"
            echo "	email ${email}"
            echo "}"
        fi
        if [[ -n "$domain" ]]; then
            echo "${domain} {"
        else
            echo ":80 {"
        fi
        cat <<EOF
	encode gzip
	reverse_proxy 127.0.0.1:${panel_port} {
		header_up X-Real-IP {remote_host}
		header_up X-Forwarded-For {remote_host}
		header_up X-Forwarded-Proto {scheme}
	}
}
EOF
        echo "# END 1S-UI MANAGED REVERSE PROXY"
    } >"$tmp"
    chmod 0644 "$tmp"
    mv -f "$tmp" /etc/caddy/Caddyfile
}

# Releases with the native service unit read the listener from the database.
# Older releases that already serve static files use the legacy API overrides.
write_panel_frontend_override() {
    mkdir -p "$(dirname "$PANEL_FRONTEND_CONF")" || return 1
    {
        printf '[Service]\nEnvironment=SUI_FRONTEND_DIR=%s\n' "$FRONTEND_ROOT"
        if ! grep -q '^Environment=SUI_FRONTEND_DIR=' "$PANEL_UNIT"; then
            printf 'Environment=SUI_API_LISTEN=%s\nEnvironment=SUI_API_PORT=%s\n' "${FRONTEND_LISTEN:-0.0.0.0}" "$FRONTEND_PORT"
        fi
    } >"$PANEL_FRONTEND_CONF" && chmod 0644 "$PANEL_FRONTEND_CONF"
}

write_panel_proxy_settings() {
    local output
    output=$(GOMEMLIMIT=200MiB GOGC=40 /usr/local/s-ui/sui setting \
        -listen "${1:--}" -domain "${2:--}" -uri "${3:--}") || return 1
    if grep -qi 'failed:' <<<"$output"; then
        printf '%s\n' "$output" >&2
        return 1
    fi
}

valid_ipv4() {
    local ip="${1:-}"
    local IFS=.
    local octets=()
    read -r -a octets <<<"$ip"
    [[ "${#octets[@]}" -eq 4 ]] || return 1

    local octet
    for octet in "${octets[@]}"; do
        [[ "$octet" =~ ^[0-9]{1,3}$ ]] || return 1
        ((10#$octet <= 255)) || return 1
    done

    ((10#${octets[0]} < 224)) || return 1
    case "$ip" in
    0.* | 127.* | 169.254.*) return 1 ;;
    esac
    return 0
}

fetch_public_ipv4() {
    local endpoint raw candidate
    local endpoints=(
        "https://api.ipify.org"
        "https://api.ip.sb/ip"
    )
    for endpoint in "${endpoints[@]}"; do
        raw=""
        if command -v curl >/dev/null 2>&1; then
            raw=$(curl -4 -fsS --connect-timeout 2 --max-time 3 "$endpoint" 2>/dev/null || true)
        elif command -v wget >/dev/null 2>&1; then
            raw=$(wget -qO- --timeout=3 "$endpoint" 2>/dev/null || true)
        else
            return 1
        fi
        candidate=$(printf '%s' "$raw" | tr -d '[:space:]')
        if valid_ipv4 "$candidate"; then
            printf '%s' "$candidate"
            return 0
        fi
    done
    return 1
}

find_local_ipv4() {
    local candidate addresses
    candidate=""
    if command -v ip >/dev/null 2>&1; then
        candidate=$(ip -4 route get 1.1.1.1 2>/dev/null | awk '{ for (i = 1; i <= NF; i++) if ($i == "src") { print $(i + 1); exit } }' || true)
        if valid_ipv4 "$candidate"; then
            printf '%s' "$candidate"
            return 0
        fi
    fi

    addresses=""
    if command -v hostname >/dev/null 2>&1; then
        addresses=$(hostname -I 2>/dev/null || true)
    fi
    for candidate in $addresses; do
        if valid_ipv4 "$candidate"; then
            printf '%s' "$candidate"
            return 0
        fi
    done
    return 1
}

detect_public_ip() {
    PUBLIC_IP=""
    PUBLIC_IP_SOURCE=""

    local candidate="${SUI_PUBLIC_IP:-}"
    if valid_ipv4 "$candidate"; then
        PUBLIC_IP="$candidate"
        PUBLIC_IP_SOURCE="override"
        return 0
    fi

    candidate=""
    if [[ "$OFFLINE" != 1 ]]; then candidate=$(fetch_public_ipv4 || true); fi
    if valid_ipv4 "$candidate"; then
        PUBLIC_IP="$candidate"
        PUBLIC_IP_SOURCE="external"
        return 0
    fi

    candidate=$(find_local_ipv4 || true)
    if valid_ipv4 "$candidate"; then
        PUBLIC_IP="$candidate"
        PUBLIC_IP_SOURCE="local"
        return 0
    fi
    return 1
}

panel_access_host() {
    if [[ -n "$PUBLIC_IP" ]]; then
        printf '%s' "$PUBLIC_IP"
    else
        printf '<服务器公网IP>'
    fi
}

panel_access_url() {
    if [[ "$PROXY_READY" -eq 1 ]]; then
        if [[ -n "$PROXY_DOMAIN" ]]; then
            printf 'https://%s%s' "$PROXY_DOMAIN" "$FRONTEND_PATH"
        else
            printf 'http://%s%s' "$(panel_access_host)" "$FRONTEND_PATH"
        fi
        return
    fi
    if [[ -n "$FRONTEND_URI" ]]; then
        printf '%s' "$FRONTEND_URI"
        return
    fi
    printf 'http://%s:%s%s' "$(panel_access_host)" "$FRONTEND_PORT" "$FRONTEND_PATH"
}

proxy_summary_label() {
    if [[ "$INSTALL_PROXY" -ne 1 ]]; then
        printf '否'
    elif [[ "$PROXY_READY" -eq 1 ]]; then
        printf '是(%s，已启动)' "$PROXY_ENGINE"
    else
        printf '否（未启动）'
    fi
}

xray_summary_label() {
    if [[ "$BUNDLED_XRAY" -eq 1 ]]; then
        echo "是（1S-Core 内置）"
    elif [[ "$INSTALL_XRAY" -eq 1 ]]; then
        [[ "$XRAY_ON_DEMAND" -eq 1 ]] && echo "是（按需）" || echo "是"
    elif [[ "$DISABLE_XRAY" -eq 1 ]]; then
        echo "否（仅 sing-box）"
    else
        echo "否"
    fi
}

agent_summary_label() {
    case "$AGENT_STATE" in
    connected)
        printf '已连接主服务器'
        ;;
    restored)
        printf '已恢复原连接'
        ;;
    configured)
        printf '已配置（未启动）'
        ;;
    *)
        printf '已安装（未绑定休眠）'
        ;;
    esac
}

install_reverse_proxy() {
    local config="/etc/caddy/Caddyfile"
    if command -v caddy >/dev/null 2>&1 && [[ -s "$config" ]] &&
        ! grep -qx '# BEGIN 1S-UI MANAGED REVERSE PROXY' "$config"; then
        echo -e "${yellow}Caddy 已有配置，保留现有站点。面板可直接访问。${plain}"
        return 1
    fi
    if ! install_caddy_pkg; then
        echo -e "${yellow}Caddy 安装失败，继续使用面板直连入口。${plain}"
        return 1
    fi

    local backup
    backup=$(mktemp -d) || return 1
    if [[ -f "$config" ]] && ! cp -p "$config" "$backup/Caddyfile"; then
        rmdir "$backup"
        return 1
    fi
    local old_listen="$FRONTEND_LISTEN" old_domain="$FRONTEND_DOMAIN" old_uri="$FRONTEND_URI"
    local public_uri="" caddy_action="start" settings_changed=0
    [[ -n "$PROXY_DOMAIN" ]] && public_uri="https://${PROXY_DOMAIN}${FRONTEND_PATH}"
    if systemctl is-active --quiet caddy; then
        caddy_action="reload"
    fi

    if write_caddy_config "$PROXY_DOMAIN" "$PROXY_EMAIL" "$FRONTEND_PORT" &&
        caddy validate --config "$config" --adapter caddyfile >/dev/null 2>&1 &&
        systemctl "$caddy_action" caddy && systemctl is-active --quiet caddy; then
        settings_changed=1
        FRONTEND_LISTEN="127.0.0.1"
        if write_panel_proxy_settings "$FRONTEND_LISTEN" "$PROXY_DOMAIN" "$public_uri" &&
            write_panel_frontend_override && systemctl daemon-reload &&
            systemctl restart s-ui && wait_for_panel_frontend; then
            FRONTEND_DOMAIN="$PROXY_DOMAIN"
            FRONTEND_URI="$public_uri"
            systemctl enable caddy >/dev/null 2>&1 || true
            rm -rf "$backup"
            PROXY_READY=1
            echo -e "${green}Caddy 反代已启动：$(panel_access_url)${plain}"
            return 0
        fi
    fi

    if [[ -f "$backup/Caddyfile" ]]; then
        mv -f "$backup/Caddyfile" "$config"
    else
        rm -f "$config"
    fi
    rmdir "$backup"
    if [[ "$caddy_action" == "reload" ]]; then
        systemctl reload caddy >/dev/null 2>&1 || true
    else
        systemctl stop caddy >/dev/null 2>&1 || true
    fi

    if [[ "$settings_changed" -eq 1 ]]; then
        FRONTEND_LISTEN="$old_listen"
        if ! write_panel_proxy_settings "$old_listen" "$old_domain" "$old_uri" ||
            ! write_panel_frontend_override || ! systemctl daemon-reload ||
            ! systemctl restart s-ui || ! wait_for_panel_frontend; then
            echo -e "${red}直连入口恢复失败，请查看 journalctl -u s-ui。${plain}"
            return 2
        fi
    fi
    echo -e "${yellow}Caddy 配置未生效，继续使用面板直连入口。${plain}"
    return 1
}

# Official Hysteria 2. Do not replace an administrator-provided binary.
install_hysteria() {
    [[ "$SINGBOX_ONLY" -eq 0 && "$SKIP_HY2" -eq 0 ]] || return 0
    local dest=/usr/local/s-ui/bin/hysteria target file expected
    [[ ! -x "$dest" ]] || return 0
    case "$(arch)" in
        amd64|arm64|386|s390x|riscv64|loong64) target=$(arch) ;;
        armv7) target=arm ;;
        armv5|armv6) target=armv5 ;;
        *) echo "当前架构缺少官方 Hysteria 2 预编译包，跳过"; return 0 ;;
    esac
    local base="https://github.com/HyNetworks/hysteria/releases/download/app/v2.14.1"
    file="hysteria-linux-$target"
    echo "安装官方 Hysteria 2 v2.14.1（创建 HY2 入站后启动）"
    gh_download "$base/hashes.txt" "$1/hy2.sum" || return 1
    echo "c4a5ece1641cff38bac186ac3288d6bf815ed0d55bfc94743352659156b34401  $1/hy2.sum" | sha256sum -c - || return 1
    expected=$(awk -v name="build/$file" '$2==name {print $1;exit}' "$1/hy2.sum")
    [[ "$expected" =~ ^[[:xdigit:]]{64}$ ]] || return 1
    gh_download "$base/$file" "$1/hy2" || return 1
    echo "$expected  $1/hy2" | sha256sum -c - || return 1
    install -d /usr/local/s-ui/bin && install -m 0755 "$1/hy2" "$dest"
}

install_xray() {
    [[ "$INSTALL_XRAY" -eq 1 ]] || return 0
    # Probe the verified, installed binary. An explicit --with-xray still
    # provisions the external fallback. Never delete an existing Xray.
    if [[ "$FORCE_XRAY" != 1 ]] && /usr/local/s-ui/sui -v 2>/dev/null | grep -q '^1S-Core[[:space:]]'; then
        BUNDLED_XRAY=1
        echo -e "${green}1S-Core 已内置 Xray，跳过独立内核下载${plain}"
        return 0
    fi
    # Reuse the installed component on upgrades. Updates remain available in the panel.
    if [[ -x /usr/local/s-ui/bin/xray ]] && /usr/local/s-ui/bin/xray version >/dev/null 2>&1; then
        return 0
    fi
    if [[ "$OFFLINE" == 1 ]]; then echo "离线包不含 1S-Core 且未找到本地 Xray，无法提供双内核" >&2; return 1; fi
    local asset
    asset="$(xray_asset)"
    if [[ -z "$asset" ]]; then
        echo -e "${yellow}当前架构暂未配置 Xray-core 自动下载，跳过${plain}"
        return 0
    fi

    local xray_version
    xray_version=$(github_latest_tag "XTLS/Xray-core")
    if [[ ! -n "$xray_version" ]]; then
        xray_version="$XRAY_FALLBACK_VERSION"
        echo -e "${yellow}无法从 GitHub 获取 Xray-core 最新版本，改为安装经过测试的 ${xray_version}${plain}"
    fi

    echo -e "${yellow}正在安装 Xray-core ${xray_version}...${plain}"
    local tmp_dir="$1/xray"
    rm -rf "$tmp_dir"
    mkdir -p "$tmp_dir" /usr/local/s-ui/bin

    local zip_path="$tmp_dir/${asset}"
    local url="https://github.com/XTLS/Xray-core/releases/download/${xray_version}/${asset}"
    if ! gh_download "$url" "$zip_path"; then
        echo -e "${yellow}下载 Xray-core 失败，可稍后手动放置到 /usr/local/s-ui/bin/xray${plain}"
        rm -rf "$tmp_dir" "$zip_path"
        return 1
    fi

    local digest_file="$tmp_dir/digest" expected actual
    if ! command -v sha256sum >/dev/null 2>&1 ||
       ! gh_download "${url}.dgst" "$digest_file"; then
        echo -e "${red}无法获取 ${asset} 的 SHA-256 摘要${plain}" >&2
        rm -rf "$tmp_dir" "$zip_path"
        return 1
    fi
    expected=$(awk 'sub(/^SHA2-256[[:space:]]*=[[:space:]]*/, "") { print $1; exit }' "$digest_file")
    actual=$(sha256sum "$zip_path" | awk '{ print $1 }')
    if [[ ! "$expected" =~ ^[[:xdigit:]]{64}$ || "$actual" != "$(printf '%s' "$expected" | tr A-F a-f)" ]]; then
        echo -e "${red}${asset} SHA-256 校验失败${plain}" >&2
        rm -rf "$tmp_dir" "$zip_path"
        return 1
    fi
    unzip -qo "$zip_path" xray -d "$tmp_dir" || return 1
    local name
    for name in geoip.dat geosite.dat; do
        if unzip -Z1 "$zip_path" "$name" >/dev/null 2>&1; then unzip -qo "$zip_path" "$name" -d "$tmp_dir" || return 1; fi
    done
    if [[ ! -f "$tmp_dir/xray" ]]; then
        echo -e "${yellow}Xray-core 压缩包中未找到 xray 二进制，跳过${plain}"
        rm -rf "$tmp_dir" "$zip_path"
        return 1
    fi

    "$tmp_dir/xray" version >/dev/null || return 1
    for name in geoip.dat geosite.dat; do
        [[ ! -f "$tmp_dir/$name" ]] || install -m 644 "$tmp_dir/$name" "/usr/local/s-ui/bin/$name" || return 1
    done
    install -m 755 "$tmp_dir/xray" /usr/local/s-ui/bin/xray || return 1
    echo -e "${green}Xray-core 已安装到 /usr/local/s-ui/bin/xray${plain}"

}

prepare_services() {
    # Do not stop or delete an independent sing-box instance.
    if [[ -f /etc/systemd/system/sing-box.service ]] &&
       grep -Eq '^ExecStart=/usr/local/s-ui/bin/(runSingbox\.sh|sing-box)([[:space:]]|$)' /etc/systemd/system/sing-box.service; then
        if systemctl is-active --quiet sing-box; then LEGACY_ACTIVE=1; systemctl stop sing-box || return 1; fi
    fi
    if [[ -e "/usr/local/s-ui/bin" ]]; then
        echo -e "###############################################################"
        echo -e "${green}/usr/local/s-ui/bin${yellow} 目录已存在，将保留其中自定义二进制${plain}"
        echo -e "###############################################################"
    fi
    systemctl daemon-reload
}

capture_agent_service_state() {
    AGENT_WAS_ACTIVE=0
    AGENT_WAS_ENABLED=0
    if systemctl is-active --quiet s-ui-agent 2>/dev/null; then
        AGENT_WAS_ACTIVE=1
    fi
    if systemctl is-enabled --quiet s-ui-agent 2>/dev/null; then
        AGENT_WAS_ENABLED=1
    fi
}

resolve_managed_connection() {
    [[ -n "$CONNECT_URL" ]] || return 0
    local endpoint code response node_name
    endpoint="${CONNECT_URL%%#*}"
    code="${CONNECT_URL#*#}"
    if [[ ! "$endpoint" =~ ^https?://[^[:space:]\'\"\\]+/agent/v1/(pair|enroll)$ ]] || [[ ! "$code" =~ ^[A-Za-z0-9_-]{32,128}$ ]]; then
        echo -e "${red}主服务器连接 API 或一次性地址格式无效。${plain}"
        return 1
    fi
    node_name="${NODE_NAME:-$(hostname 2>/dev/null)}"
    node_name=$(printf '%s' "$node_name" | tr -d '\r\n' | sed 's/["\\]//g' | cut -c1-80)
    [[ -n "$node_name" ]] || node_name="managed-server"
    local curl_args=(--fail --silent --show-error --max-time 20)
    [[ "$AGENT_INSECURE" -eq 1 ]] && curl_args+=(--insecure)
    echo -e "${yellow}正在连接主服务器...${plain}"
    response=$(printf '{"code":"%s","name":"%s"}' "$code" "$node_name" | curl "${curl_args[@]}" -H 'Content-Type: application/json' --data-binary @- "$endpoint") || {
        echo -e "${red}主服务器拒绝连接 API；请检查地址、密钥或重新生成。${plain}"
        return 1
    }
    CONTROLLER_URL=$(printf '%s' "$response" | sed -nE 's/.*"panel_url"[[:space:]]*:[[:space:]]*"([^\"]+)".*/\1/p' | head -n1)
    AGENT_TOKEN=$(printf '%s' "$response" | sed -nE 's/.*"token"[[:space:]]*:[[:space:]]*"([^\"]+)".*/\1/p' | head -n1)
    if [[ ! "$CONTROLLER_URL" =~ ^https?://[^[:space:]\'\"\\]+$ ]] || [[ ! "$AGENT_TOKEN" =~ ^[A-Za-z0-9_-]{32,128}$ ]]; then
        echo -e "${red}主面板返回的连接信息无效。${plain}"
        return 1
    fi
}

configure_managed_agent() {
    [[ "$INSTALL_AGENT" -eq 1 ]] || return 0
    resolve_managed_connection || return 1
    [[ -n "$CONTROLLER_URL" && -n "$AGENT_TOKEN" ]] || return 0
    if [[ ! -x "$AGENT_BINARY" || ! -f "$AGENT_UNIT_FILE" ]]; then
        echo -e "${red}受管客户端缺少 Agent 二进制或 systemd 服务。${plain}"
        return 1
    fi
    if [[ "$START_SERVICE" -eq 1 ]]; then
        echo -e "${yellow}验证中心面板连接和本机 Web 面板控制通道...${plain}"
        if [[ ! -S /run/s-ui/control.sock ]]; then
            echo -e "${red}本机 1S-UI 控制通道不存在，请检查 s-ui 服务版本和日志。${plain}"
            return 1
        fi
        if ! SUI_AGENT_PANEL="$CONTROLLER_URL" SUI_AGENT_TOKEN="$AGENT_TOKEN" SUI_AGENT_INSECURE="$([ "$AGENT_INSECURE" -eq 1 ] && echo true || echo false)" \
             "$AGENT_BINARY" --local-socket /run/s-ui/control.sock --interval 15s --once; then
            echo -e "${red}Agent 连接验证失败，原配置已保留。${plain}"
            return 1
        fi
    fi
    mkdir -p "$(dirname "$AGENT_ENV_FILE")" || return 1
    local staged
    staged=$(mktemp "$AGENT_ENV_FILE.XXXXXXXX") || return 1
    {
        printf 'SUI_AGENT_PANEL=%s\n' "$CONTROLLER_URL"
        printf 'SUI_AGENT_TOKEN=%s\n' "$AGENT_TOKEN"
        printf 'SUI_AGENT_INTERVAL=15s\n'
        printf 'SUI_AGENT_INSECURE=%s\n' "$([ "$AGENT_INSECURE" -eq 1 ] && echo true || echo false)"
        printf 'SUI_AGENT_LOCAL_SOCKET=/run/s-ui/control.sock\n'
    } >"$staged" && chmod 0600 "$staged" && mv -f -- "$staged" "$AGENT_ENV_FILE" || { rm -f -- "$staged"; return 1; }
    systemctl daemon-reload || return 1
    if [[ "$START_SERVICE" -ne 1 ]]; then
        AGENT_STATE="configured"
        echo -e "${yellow}Agent 已配置但未启动；稍后执行 systemctl enable --now s-ui-agent${plain}"
        return 0
    fi
    systemctl enable --now s-ui-agent || return 1
    systemctl is-active --quiet s-ui-agent || return 1
    AGENT_STATE="connected"
    echo -e "${green}受管客户端已连接中心面板，本地 Web 面板保持可独立使用。${plain}"
}

restore_agent_service_state() {
    if [[ "$CONFIGURE_AGENT" -eq 1 ]]; then
        configure_managed_agent
        return $?
    fi
    if [[ ! -f "$AGENT_ENV_FILE" ]]; then
        AGENT_STATE="installed"
        return 0
    fi
    if [[ ! -x "$AGENT_BINARY" || ! -f "$AGENT_UNIT_FILE" ]]; then
        echo -e "${yellow}检测到旧 Agent 配置，但当前发布包缺少 Agent 文件，跳过恢复。${plain}"
        AGENT_STATE="configured"
        return 0
    fi
    if [[ "$AGENT_WAS_ENABLED" -eq 1 ]]; then
        systemctl enable s-ui-agent >/dev/null 2>&1 || true
    fi
    if [[ "$START_SERVICE" -eq 1 && "$AGENT_WAS_ACTIVE" -eq 1 ]]; then
        if ! systemctl start s-ui-agent; then
            echo -e "${red}原有 Agent 连接恢复失败，请检查：journalctl -u s-ui-agent -n 80${plain}"
            return 1
        fi
        AGENT_STATE="restored"
        echo -e "${green}已恢复升级前的 Agent 连接。${plain}"
        return 0
    fi
    AGENT_STATE="configured"
}

# Reclaimable + swap free, in MB (best-effort).
mem_budget_mb() {
    local avail_kb swap_free_kb swap_limit_kb swap_current_kb cgroup_swap_free_kb
    avail_kb=$(effective_available_kb)
    swap_free_kb=$(meminfo_kb SwapFree)
    avail_kb=${avail_kb:-0}
    swap_free_kb=${swap_free_kb:-0}
    [[ "$CGROUP_SWAP_BLOCKED" -eq 1 ]] && swap_free_kb=0
    if [[ "$CGROUP_SWAP_LIMIT_MB" -gt 0 ]]; then
        swap_limit_kb=$((CGROUP_SWAP_LIMIT_MB * 1024))
        swap_current_kb=$(cgroup_value_kb "$CGROUP_V2_SWAP_CURRENT_FILE")
        if [[ "$swap_current_kb" -ge "$swap_limit_kb" ]]; then
            cgroup_swap_free_kb=0
        else
            cgroup_swap_free_kb=$((swap_limit_kb - swap_current_kb))
        fi
        [[ "$swap_free_kb" -gt "$cgroup_swap_free_kb" ]] && swap_free_kb="$cgroup_swap_free_kb"
    fi
    echo $(((avail_kb + swap_free_kb) / 1024))
}

# Refuse to launch the large static binary if remaining budget is too low.
require_mem_budget() {
    local need="${1:-280}"
    local have
    have=$(mem_budget_mb)
    echo -e "可用内存预算（MemAvailable+SwapFree）：${have}MB（启动面板建议 ≥${need}MB）"
    if [[ "$have" -lt "$need" ]]; then
        echo -e "${red}内存预算不足，强行启动面板进程极易触发 OOM 并造成整机失联。${plain}"
        echo -e "${yellow}请：1) 确认 Swap 已启用  2) 关闭其它占内存进程  3) 或增加可用内存${plain}"
        echo -e "${yellow}排查： free -h; swapon --show; dmesg | grep -i oom | tail${plain}"
        return 1
    fi
    return 0
}

core_start_budget_mb() {
    # The low-memory service profile uses GOMEMLIMIT=180MiB. Reserve 256 MiB
    # of available RAM/swap for startup; re-check just before starting it.
    if [[ "$MEM_TOTAL_MB" -ge "$CONTROLLER_REPORTED_MEM_MB" && "$MEM_TOTAL_MB" -lt 1500 ]]; then
        echo 256; return
    fi
    if [[ "$SKIP_CORE" -eq 1 ]]; then
        echo 384
    elif [[ "$DISABLE_XRAY" -eq 1 || "$INSTALL_XRAY" -eq 0 || "$XRAY_ON_DEMAND" -eq 1 ]]; then
        echo 512
    else
        echo 768
    fi
}

swap_path_is_active() {
    local path="$1"
    awk -v path="$path" 'NR > 1 && $1 == path { found=1 } END { exit found ? 0 : 1 }' "$PROC_SWAPS_FILE" 2>/dev/null
}

disk_free_mb_at() {
    local path="$1"
    df -Pm "$path" 2>/dev/null | awk 'NR == 2 { print $4; exit }'
}

require_install_disk_budget() {
    local need="${1:-384}"
    local have
    have=$(disk_free_mb_at /usr/local)
    [[ -z "$have" ]] && have=$(disk_free_mb_at /)
    have=${have:-0}
    if [[ "$have" -le 0 ]]; then
        echo -e "${red}无法读取根分区剩余空间，已停止安装以避免写满磁盘。${plain}"
        return 1
    fi
    if [[ "$have" -gt 0 && "$have" -lt "$need" ]]; then
        echo -e "${red}磁盘空间不足：仅剩 ${have}MB，安全安装至少需要 ${need}MB。${plain}"
        echo -e "${yellow}已在下载和解压前停止，避免写满根分区导致 VPS 失联。${plain}"
        return 1
    fi
    return 0
}

# Pick a new path owned by this installer. Existing swap files are never
# disabled, resized, removed, or overwritten.
next_managed_swap_path() {
    local candidate suffix
    for suffix in "" ".supplemental" ".supplemental.2" ".supplemental.3"; do
        candidate="${MANAGED_SWAP_FILE}${suffix}"
        if [[ ! -e "$candidate" ]] && ! swap_path_is_active "$candidate"; then
            echo "$candidate"
            return 0
        fi
    done
    return 1
}

ensure_swap_if_needed() {
    [[ "$SWAP_PREPARED" -eq 1 ]] && return 0

    if [[ "$(mem_budget_mb)" -ge "$(core_start_budget_mb)" ]]; then
        SWAP_PREPARED=1
        return 0
    fi

    local desired_total_mb=1024
    local minimum_total_mb=512
    [[ "$MEM_TOTAL_MB" -lt 700 ]] && minimum_total_mb=768

    # Only low-memory hosts need automatic swap. A healthy existing swap of at
    # least the minimum below is enough for the panel + sing-box startup path.
    if [[ "$MEM_TOTAL_MB" -ge 1500 || "$SWAP_MB" -ge "$minimum_total_mb" ]]; then
        SWAP_PREPARED=1
        return 0
    fi

    if [[ "$CGROUP_SWAP_BLOCKED" -eq 1 ]]; then
        echo -e "${red}当前容器的 cgroup 禁止 Swap，无法安全补充内存。${plain}"
        echo -e "${yellow}请在 VPS 管理面板提高内存/Swap 限额，脚本不会冒险继续。${plain}"
        return 1
    fi
    if [[ "$CGROUP_SWAP_LIMIT_MB" -gt 0 && "$CGROUP_SWAP_LIMIT_MB" -lt "$minimum_total_mb" ]]; then
        echo -e "${red}当前容器的 Swap 上限仅 ${CGROUP_SWAP_LIMIT_MB}MB，创建宿主机 Swap 也无法突破该限制。${plain}"
        echo -e "${yellow}请先在 VPS 管理面板提高 cgroup Swap 限额。${plain}"
        return 1
    fi

    local desired_add_mb=$((desired_total_mb - SWAP_MB))
    local minimum_add_mb=$((minimum_total_mb - SWAP_MB))
    [[ "$minimum_add_mb" -lt 1 ]] && {
        SWAP_PREPARED=1
        return 0
    }

    local swap_path swap_dir free_mb max_add_mb size_mb partial
    swap_path=$(next_managed_swap_path) || {
        echo -e "${red}找不到可安全创建的补充 Swap 路径；现有文件均保持不变。${plain}"
        return 1
    }
    swap_dir=$(dirname "$swap_path")
    mkdir -p "$swap_dir"

    free_mb=$(disk_free_mb_at "$swap_dir")
    free_mb=${free_mb:-0}
    if [[ "$free_mb" -le "$SWAP_DISK_RESERVE_MB" ]]; then
        echo -e "${red}磁盘仅剩 ${free_mb}MB，必须保留至少 ${SWAP_DISK_RESERVE_MB}MB；不创建 Swap。${plain}"
        return 1
    fi
    max_add_mb=$((free_mb - SWAP_DISK_RESERVE_MB))
    if [[ "$max_add_mb" -lt "$minimum_add_mb" ]]; then
        echo -e "${red}磁盘不足以安全补充 Swap：需至少 ${minimum_add_mb}MB，保留系统空间后仅可用 ${max_add_mb}MB。${plain}"
        return 1
    fi
    size_mb="$desired_add_mb"
    [[ "$size_mb" -gt "$max_add_mb" ]] && size_mb="$max_add_mb"

    echo -e "${yellow}低内存机器：新增 ${size_mb}MB 独立 Swap（保留已有 Swap，不执行 swapoff）${plain}"
    partial="${swap_path}.partial"
    rm -f "$partial"

    # Btrfs swap files need NOCOW before allocation. Harmless elsewhere.
    : >"$partial"
    chattr +C "$partial" 2>/dev/null || true

    local ok=0
    if command -v fallocate >/dev/null 2>&1 && fallocate -l "${size_mb}M" "$partial" 2>/dev/null; then
        ok=1
    else
        rm -f "$partial"
        # 1MB blocks avoid the old 64MB userspace buffer spike on tiny VPS.
        if dd if=/dev/zero of="$partial" bs=1M count="$size_mb" status=none conv=fsync 2>/dev/null; then
            ok=1
        fi
    fi
    if [[ "$ok" -eq 1 ]]; then
        chmod 600 "$partial"
        if mkswap "$partial" >/dev/null 2>&1; then
            mv "$partial" "$swap_path"
            if swapon "$swap_path" >/dev/null 2>&1; then
                ok=2
            fi
        fi
    fi
    if [[ "$ok" -ne 2 ]]; then
        rm -f "$partial" "$swap_path"
        echo -e "${red}补充 Swap 创建或启用失败；未改动任何已有 Swap。${plain}"
        return 1
    fi

    if ! awk -v path="$swap_path" '$1 == path && $3 == "swap" { found=1 } END { exit found ? 0 : 1 }' "$FSTAB_FILE" 2>/dev/null; then
        printf '%s none swap sw 0 0\n' "$swap_path" >>"$FSTAB_FILE"
    fi
    SWAP_MB=$((SWAP_MB + size_mb))
    SWAP_PREPARED=1
    echo -e "${green}补充 Swap 已启用：${swap_path}（${size_mb}MB，总计约 ${SWAP_MB}MB）${plain}"
    return 0
}

# Sets DOWNLOAD_TARBALL path on success.
download_release() {
    local version="$1"
    local arch_name
    arch_name="$(arch)"
    local name="s-ui-linux-${arch_name}.tar.gz" compact="s-ui-linux-${arch_name}.tar.xz" sums="$2/SHA256SUMS"
    if [[ -n "$BUNDLE_DIR" ]]; then
        cp -- "$BUNDLE_DIR/SHA256SUMS" "$sums" || return 1
        name=$(bundle_archive "$arch_name") || return 1
    else
        gh_download "https://github.com/Hhz0823/1s-ui/releases/download/${version}/SHA256SUMS" "$sums" || return 1
        if command -v xz >/dev/null && awk -v n="$compact" '$2==n || $2=="*"n {found=1} END{exit !found}' "$sums"; then name=$compact; fi
    fi
    DOWNLOAD_TARBALL=""
    get_release_file "$version" "$name" "$2" || return 1
    local out="$RELEASE_FILE" sz
    sz=$(stat -c%s "$out" 2>/dev/null || stat -f%z "$out" 2>/dev/null || echo 0)
    if [[ "${sz:-0}" -lt 5000000 ]]; then
        echo -e "${red}下载文件过小（${sz} bytes），可能 404 或截断${plain}"
        rm -f "$out"
        return 1
    fi
    DOWNLOAD_TARBALL="$out"
}

download_frontend_release() {
    FRONTEND_TARBALL=""
    echo -e "下载独立前端"
    get_release_file "$1" s-ui-frontend.tar.gz "$2" || return 1
    local out="$RELEASE_FILE" sz
    sz=$(stat -c%s "$out" 2>/dev/null || stat -f%z "$out" 2>/dev/null || echo 0)
    if [[ "${sz:-0}" -lt 10000 ]] || ! tar tzf "$out" >/dev/null 2>&1; then
        echo -e "${red}独立前端压缩包无效或下载不完整${plain}"
        rm -f "$out"
        return 1
    fi
    if tar tzf "$out" | awk '/(^|\/)\.\.($|\/)|^\// { bad=1 } END { exit bad ? 0 : 1 }'; then
        echo -e "${red}独立前端压缩包包含不安全路径${plain}"
        rm -f "$out"
        return 1
    fi
    FRONTEND_TARBALL="$out"
}

capture_frontend_entry() {
    FRONTEND_LISTEN=""
    FRONTEND_PORT=2095
	FRONTEND_PATH="/app/"
    FRONTEND_DOMAIN=""
    FRONTEND_URI=""
    SUBSCRIPTION_PORT=2096
	[[ -x /usr/local/s-ui/sui && -f /usr/local/s-ui/db/s-ui.db ]] || return 0

    local output value
    output=$(GOMEMLIMIT=200MiB GOGC=40 /usr/local/s-ui/sui setting -show 2>/dev/null || true)
    value=$(awk -F'\t' '/Panel port/ {gsub(/[[:space:]]/, "", $NF); print $NF; exit}' <<<"$output")
    [[ "$value" =~ ^[0-9]+$ && "$value" -ge 1 && "$value" -le 65535 ]] && FRONTEND_PORT="$value"
    value=$(awk -F'\t' '/Panel path/ {gsub(/^[[:space:]]+|[[:space:]]+$/, "", $NF); print $NF; exit}' <<<"$output")
    [[ -n "$value" ]] && FRONTEND_PATH="$value"
    value=$(awk -F'\t' '/Panel IP/ {gsub(/^[[:space:]]+|[[:space:]]+$/, "", $NF); print $NF; exit}' <<<"$output")
    [[ -n "$value" ]] && FRONTEND_LISTEN="$value"
	value=$(awk -F'\t' '/Panel Domain/ {gsub(/^[[:space:]]+|[[:space:]]+$/, "", $NF); print $NF; exit}' <<<"$output")
	[[ -n "$value" ]] && FRONTEND_DOMAIN="$value"
    value=$(awk -F'\t' '/Panel URI/ {gsub(/^[[:space:]]+|[[:space:]]+$/, "", $NF); print $NF; exit}' <<<"$output")
    [[ "$value" =~ ^https?://[^[:space:]]+$ ]] && FRONTEND_URI="$value"

	value=$(awk -F'\t' '/Sub port/ {gsub(/[[:space:]]/, "", $NF); print $NF; exit}' <<<"$output")
	[[ "$value" =~ ^[0-9]+$ && "$value" -ge 1 && "$value" -le 65535 ]] && SUBSCRIPTION_PORT="$value"
}

validate_frontend_entry() {
    [[ "$FRONTEND_PORT" =~ ^[0-9]+$ && "$FRONTEND_PORT" -ge 1 && "$FRONTEND_PORT" -le 65535 ]] || return 1
    [[ "$FRONTEND_PATH" == /* ]] || FRONTEND_PATH="/${FRONTEND_PATH}"
    [[ "$FRONTEND_PATH" == */ ]] || FRONTEND_PATH="${FRONTEND_PATH}/"
    if [[ "$FRONTEND_PATH" != "/" ]]; then
        [[ "$FRONTEND_PATH" =~ ^/[A-Za-z0-9._~%/-]*/$ && "$FRONTEND_PATH" != *//* ]] || return 1
    fi
	[[ "$FRONTEND_LISTEN" =~ ^[A-Fa-f0-9:.]*$ ]] || return 1
	[[ "$FRONTEND_DOMAIN" =~ ^[A-Za-z0-9.-]*$ ]] || return 1
	[[ "$SUBSCRIPTION_PORT" =~ ^[0-9]+$ && "$SUBSCRIPTION_PORT" -ge 1 && "$SUBSCRIPTION_PORT" -le 65535 ]] || return 1
}

install_frontend_files() {
    local stage="${FRONTEND_ROOT}.new"
    local previous="${FRONTEND_ROOT}.previous"
    rm -rf "$stage" "$previous" && mkdir -p "$stage" || return 1
    if ! valid_release_archive "$FRONTEND_TARBALL" ||
       ! tar xzf "$FRONTEND_TARBALL" -C "$stage" || [[ ! -s "$stage/index.html" || -L "$stage/index.html" ]]; then
        echo -e "${red}无法解压独立前端，或产物缺少 index.html${plain}"
        rm -rf "$stage"
        return 1
    fi
    if [[ -d "$FRONTEND_ROOT" ]]; then
        mv "$FRONTEND_ROOT" "$previous" || return 1
    fi
    FRONTEND_INSTALL_PENDING=1
    mv "$stage" "$FRONTEND_ROOT" || return 1
    rm -f "$FRONTEND_TARBALL"
}

wait_for_panel_frontend() {
    local host="$FRONTEND_LISTEN" attempt
    case "$host" in
        "" | 0.0.0.0) host="127.0.0.1" ;;
        ::) host="[::1]" ;;
        *:*) host="[$host]" ;;
    esac
    for ((attempt=0; attempt<15; attempt++)); do
        if curl -fsS --noproxy '*' --connect-timeout 1 --max-time 1 \
            "http://${host}:${FRONTEND_PORT}/.well-known/1s-ui/config.js" 2>/dev/null |
            grep -q 'window.__SUI_CONFIG__'; then
            return 0
        fi
        sleep 1
    done
    return 1
}

# Only the generated frontend site is retired; an existing public proxy
# can continue forwarding to the panel's original HTTP address.
retire_legacy_frontend_gateway() {
    local backup="$1"
    [[ -f "$LEGACY_FRONTEND_LINK" ]] || return 0
    [[ "$(head -n 1 "$LEGACY_FRONTEND_LINK")" == '# BEGIN 1S-UI MANAGED FRONTEND GATEWAY' &&
       "$(tail -n 1 "$LEGACY_FRONTEND_LINK")" == '# END 1S-UI MANAGED FRONTEND GATEWAY' ]] || return 0
    mv "$LEGACY_FRONTEND_LINK" "$backup/legacy-frontend" || return 1
    if systemctl is-active --quiet nginx; then
        nginx -t && systemctl reload nginx || return 1
        local attempt
        for ((attempt=0; attempt<10; attempt++)); do
            port_in_use "$FRONTEND_PORT" || break
            sleep .2
        done
    fi
    return 0
}

# SQLite must be quiescent. Only mark a complete backup as restorable.
snapshot_panel_database() {
    local backup="$1" suffix file
    [[ -f "$PANEL_DB" ]] || return 0
    mkdir -m 700 "$backup/db" || return 1
    for suffix in '' -wal -shm -journal; do
        file="$PANEL_DB$suffix"
        [[ ! -L "$file" ]] || { echo "数据库文件是符号链接，无法安全切换" >&2; return 1; }
        if [[ -e "$file" ]]; then
            [[ -f "$file" ]] && cp -p -- "$file" "$backup/db/s-ui.db$suffix" || return 1
        fi
    done
    touch "$backup/db/ready"
}

restore_panel_database() {
    local backup="$1" suffix file tmp
    [[ -f "$backup/db/ready" ]] || return 0
    for suffix in -wal -shm -journal ''; do
        file="$backup/db/s-ui.db$suffix"
        if [[ -f "$file" ]]; then
            tmp=$(mktemp "$PANEL_DB$suffix.XXXXXXXX") || return 1
            cp -p -- "$file" "$tmp" && mv -f -- "$tmp" "$PANEL_DB$suffix" || { rm -f -- "$tmp"; return 1; }
        else
            rm -f -- "$PANEL_DB$suffix" || return 1
        fi
    done
}

rollback_panel_install() {
    local backup="$1" was_running="$2"
    shift 2
    local file failed=0
    systemctl stop s-ui-agent 2>/dev/null || true
    if ! systemctl stop s-ui 2>/dev/null && systemctl is-active --quiet s-ui; then
        echo "面板未停止，保留备份，避免覆盖活动数据库" >&2
        return 1
    fi
    restore_panel_database "$backup" || { echo "数据库还原失败，已保留备份" >&2; return 1; }
    for file in "$@"; do
        if [[ -e "$backup$file" || -L "$backup$file" ]]; then
            rm -f "$file"
            cp -a "$backup$file" "$file" || { echo "无法恢复 $file" >&2; failed=1; }
        else
            rm -f "$file"
        fi
    done
    if [[ "$FRONTEND_INSTALL_PENDING" -eq 1 ]]; then
        rm -rf "$FRONTEND_ROOT" "${FRONTEND_ROOT}.new"
        if [[ -d "${FRONTEND_ROOT}.previous" ]]; then
            mv "${FRONTEND_ROOT}.previous" "$FRONTEND_ROOT" || failed=1
        fi
    fi
    if [[ -e "$backup/legacy-frontend" || -L "$backup/legacy-frontend" ]]; then
        mv "$backup/legacy-frontend" "$LEGACY_FRONTEND_LINK" || failed=1
        if systemctl is-active --quiet nginx; then
            systemctl reload nginx || echo -e "${red}无法重新加载原前端入口${plain}" >&2
        fi
    fi
    systemctl daemon-reload
    if [[ "$AGENT_WAS_ENABLED" == 1 ]]; then
        systemctl enable s-ui-agent >/dev/null 2>&1 || true
    else
        systemctl disable s-ui-agent >/dev/null 2>&1 || true
    fi
    if [[ "${LEGACY_ACTIVE:-0}" == 1 ]]; then systemctl start sing-box || failed=1; fi
    [[ "$failed" == 0 ]] || return 1
    if [[ "$was_running" -eq 1 ]]; then
        systemctl start s-ui || { echo "无法重新启动旧面板" >&2; failed=1; }
    fi
    if [[ "$AGENT_WAS_ACTIVE" -eq 1 ]]; then
        systemctl start s-ui-agent || { echo "无法重新启动原 Agent" >&2; failed=1; }
    fi
    return "$failed"
}

# Release payloads contain only regular files and directories. Check both
# current and legacy layouts before extracting any entry as root.
valid_release_archive() (
    set -o pipefail
    LC_ALL=C tar tvf "$1" | awk '
        substr($1,1,1) !~ /^[-d]$/ || $NF ~ /^\/|(^|\/)\.\.(\/|$)/ {bad=1}
        END {exit !NR || bad}'
)

extract_panel_release() {
    local archive="$1" dest="$2" src
    local members=(s-ui/sui s-ui/s-ui.service s-ui/s-ui.sh s-ui/sui-agent s-ui/s-ui-agent.service)
    mkdir -p "$dest" || return 1
    valid_release_archive "$archive" || return 1
    if ! tar xf "$archive" -C "$dest" "${members[@]}" 2>/dev/null; then
        # Older releases used another layout or omitted the optional Agent.
        rm -rf -- "$dest" && mkdir -p "$dest" && tar xf "$archive" -C "$dest" || return 1
    fi
    src="$dest/s-ui"
    [[ -d "$src" ]] || src="$dest"
    [[ ! -L "$src" && ! -L "$src/sui" && ! -L "$src/s-ui.service" && -f "$src/sui" && -s "$src/sui" && -f "$src/s-ui.service" && -s "$src/s-ui.service" ]]
}

install_s-ui() {
    cd /tmp/ || exit 1

	capture_frontend_entry
	if ! validate_frontend_entry; then
		echo -e "${red}现有前端 listen/port/webPath/webDomain 无法安全迁移${plain}"
		exit 1
    fi

    # ------------------------------------------------------------------
    # OOM root-cause controls (see docs/oom-reboot-analysis.md):
    #  - Panel binary ~90MB; each `sui` CLI invocation is a full process.
    #  - Fresh install: migrate is a no-op (no DB) but still costs full RSS.
    #  - Critical path must launch the 90MB binary AT MOST ONCE (systemd start).
    # ------------------------------------------------------------------

    free -h 2>/dev/null || true
    swapon --show 2>/dev/null || true
    require_install_disk_budget 384 || exit 1
    # Stage on the checked installation filesystem. /tmp can be a small tmpfs.
    local workdir
    workdir=$(mktemp -d /usr/local/.s-ui-install.XXXXXXXX) || exit 1
    trap 'rm -rf -- "$workdir"' EXIT

    local last_version
    if [[ -n "$BUNDLE_DIR" ]]; then
        last_version=$(cat "$BUNDLE_DIR/VERSION") || exit 1
        [[ "$last_version" =~ ^v[0-9A-Za-z._-]+$ ]] || { echo "Invalid bundle version" >&2; exit 1; }
    elif [[ -z "$REQUESTED_VERSION" ]]; then
        last_version=$(github_latest_tag "Hhz0823/1s-ui")
        if [[ ! -n "$last_version" ]]; then
            last_version=$(curl -fsSL "https://api.github.com/repos/Hhz0823/1s-ui/releases?per_page=5" | grep '"tag_name":' | head -1 | sed -E 's/.*"([^"]+)".*/\1/')
        fi
        if [[ ! -n "$last_version" ]]; then
            echo -e "${red}获取 s-ui 版本失败：GitHub 和加速线路都无法访问，请稍后重试，或在命令末尾加上版本号（例如 v1.6.3）${plain}"
            exit 1
        fi
        echo -e "已获取 s-ui 版本：${last_version}，开始安装..."
    else
        last_version="$REQUESTED_VERSION"
        [[ "${last_version}" != v* ]] && last_version="v${last_version}"
        echo -e "开始安装 s-ui ${last_version}"
    fi

    if ! download_release "$last_version" "$workdir"; then
        echo -e "${red}下载 s-ui ${last_version} 失败：GitHub 和加速线路都不可用，可加 --mirror 指定可用的加速地址后重试${plain}"
        exit 1
    fi
    local tarball="$DOWNLOAD_TARBALL"
    if ! download_frontend_release "$last_version" "$workdir"; then
        echo -e "${red}下载独立前端 s-ui-frontend.tar.gz 失败，未继续升级${plain}"
        exit 1
    fi

    local extract_dir="$workdir/extract" src_dir
    if ! extract_panel_release "$tarball" "$extract_dir"; then
        echo -e "${red}无法完整解压面板发布包，未切换服务${plain}"
        exit 1
    fi
    rm -f "$tarball"
    src_dir="$extract_dir/s-ui"
    [[ -d "$src_dir" ]] || src_dir="$extract_dir"

    local backup panel_was_running=0 file
    local runtime_files=(
        /usr/local/s-ui/sui "$PANEL_UNIT" "$PANEL_OPTIMIZE_CONF" "$PANEL_FRONTEND_CONF"
        /usr/local/s-ui/s-ui.sh /usr/bin/s-ui "$AGENT_BINARY" "$AGENT_UNIT_FILE" "$AGENT_ENV_FILE"
        /etc/systemd/system/s-ui.service.d/99-xray-runtime.conf
        /usr/local/s-ui/db/.skip_core /usr/local/s-ui/db/.disable_xray
        /usr/local/s-ui/db/.xray_on_demand /usr/local/s-ui/db/.xray_enabled
        /usr/local/s-ui/db/.controller_mode
    )
    if [[ "$INSTALL_XRAY" -eq 1 ]] && ! /usr/local/s-ui/bin/xray version >/dev/null 2>&1; then
        runtime_files+=(/usr/local/s-ui/bin/xray /usr/local/s-ui/bin/geoip.dat /usr/local/s-ui/bin/geosite.dat)
    fi
    if [[ ! -x /usr/local/s-ui/bin/hysteria && "$SINGBOX_ONLY" -eq 0 && "$SKIP_HY2" -eq 0 ]]; then
        runtime_files+=(/usr/local/s-ui/bin/hysteria)
    fi
    backup="$workdir/rollback"
    mkdir "$backup" || exit 1
    for file in "${runtime_files[@]}"; do
        if [[ -e "$file" || -L "$file" ]]; then
            if ! mkdir -p "$backup$(dirname "$file")" || ! cp -a "$file" "$backup$file"; then
                echo -e "${red}无法备份旧安装，未切换面板服务${plain}"
                rm -rf "$backup"
                exit 1
            fi
        fi
    done

    capture_agent_service_state
    systemctl is-active --quiet s-ui && panel_was_running=1
    local LEGACY_ACTIVE=0
    trap 'if rollback_panel_install "$backup" "$panel_was_running" "${runtime_files[@]}"; then rm -rf -- "$workdir"; else echo "恢复未完成，已保留私有备份 $backup" >&2; fi' EXIT
    echo -e "${yellow}切换到 1S-UI 直接提供的网页入口...${plain}"
    if [[ "$AGENT_WAS_ACTIVE" == 1 ]]; then systemctl stop s-ui-agent || exit 1; fi
    if [[ "$panel_was_running" == 1 ]]; then systemctl stop s-ui || exit 1; fi
    if ! snapshot_panel_database "$backup"; then
        echo "无法备份旧数据库，未执行迁移" >&2
        exit 1
    fi
    if ! install_frontend_files; then
        echo -e "${red}独立前端安装失败${plain}"
        rm -rf -- "$extract_dir"
        exit 1
    fi

    mkdir -p /usr/local/s-ui /usr/local/s-ui/db /usr/local/s-ui/bin \
        "$(dirname "$PANEL_UNIT")" "$(dirname "$AGENT_UNIT_FILE")" || exit 1
    install -m 0755 "$src_dir/sui" /usr/local/s-ui/sui || exit 1
    if [[ -f "$src_dir/s-ui.sh" ]]; then
        install -m 0755 "$src_dir/s-ui.sh" /usr/local/s-ui/s-ui.sh || exit 1
        install -m 0755 "$src_dir/s-ui.sh" /usr/bin/s-ui || exit 1
    fi
    install -m 0644 "$src_dir/s-ui.service" "$PANEL_UNIT" || exit 1
    if [[ -f "$src_dir/sui-agent" ]]; then
        install -m 0755 "$src_dir/sui-agent" "$AGENT_BINARY" || exit 1
        if [[ -f "$src_dir/s-ui-agent.service" ]]; then
            install -m 0644 "$src_dir/s-ui-agent.service" "$AGENT_UNIT_FILE" || exit 1
        fi
        echo -e "${green}已安装 sui-agent；未绑定主服务器时不会启动${plain}"
    else
        echo -e "${yellow}当前发布包不含 sui-agent，面板仍可独立运行${plain}"
    fi
    rm -rf -- "$extract_dir"

    if ! write_panel_frontend_override || ! retire_legacy_frontend_gateway "$backup"; then
        echo -e "${red}面板入口切换失败，将恢复原安装${plain}"
        exit 1
    fi

    # systemd: SUI_SKIP_CORE + GOMEMLIMIT before first start
    apply_systemd_optimize || exit 1
    prepare_services || exit 1
    install_hysteria "$workdir" || { echo -e "${red}Hysteria 2 安装或校验失败，将恢复原安装。无需 HY2 时可加 --no-hy2。${plain}"; exit 1; }
    install_xray "$workdir" || { echo -e "${red}Xray-core 安装失败，正在恢复原安装${plain}"; exit 1; }

    local has_db=0
    [[ -f "$PANEL_DB" ]] && has_db=1

    # ---- CLI policy (critical) ----
    # Fresh install: DO NOT run `sui migrate` or `sui admin`.
    #   migrate() exits immediately when DB missing, but still loads ~90MB RSS.
    #   The first browser visit creates the administrator through Web setup.
    # Upgrade: run migrate ONCE only if DB already exists.
    if [[ "$has_db" -eq 1 ]]; then
        echo -e "${yellow}检测到已有数据库：升级路径，执行一次 migrate...${plain}"
        require_mem_budget 300 || exit 1
        if ! GOMEMLIMIT=200MiB GOGC=40 /usr/local/s-ui/sui migrate; then
            echo -e "${red}数据库迁移失败，将恢复数据库与原服务。${plain}" >&2
            exit 1
        fi
    else
        echo -e "${green}全新安装：跳过 migrate/admin CLI（避免无意义的 90MB 进程峰值）${plain}"
        echo -e "${yellow}首次打开面板后可在 Web 向导创建管理员，选择密码或 SSH 免密登录。${plain}"
    fi

    systemctl daemon-reload || exit 1

    if [[ "$START_SERVICE" -eq 1 ]]; then
        # This should be the ONLY full binary launch on a fresh install.
        local start_budget
        start_budget=$(core_start_budget_mb)
        require_mem_budget "$start_budget" || exit 1
        if [[ "$SKIP_CORE" -eq 1 ]]; then
            echo -e "${yellow}启动面板（唯一一次加载主进程；安全模式不启内核）...${plain}"
        else
            echo -e "${yellow}启动面板与代理内核（已通过 ${start_budget}MB 启动预算检查）...${plain}"
        fi
        if ! systemctl start s-ui; then
            echo -e "${red}s-ui 服务启动失败，最近日志：${plain}"
            journalctl -u s-ui -n 80 --no-pager || true
            echo -e "${yellow}请查 OOM: dmesg | grep -iE 'oom|killed' | tail${plain}"
            exit 1
        fi
        if ! wait_for_panel_frontend; then
            echo -e "${red}面板网页入口未通过检查，将恢复原安装。最近日志：${plain}"
            journalctl -u s-ui -n 80 --no-pager || true
            exit 1
        fi
        sleep 2
        if ! systemctl is-active --quiet s-ui; then
            echo -e "${red}面板未能保持运行，将恢复原安装。最近日志：${plain}"
            journalctl -u s-ui -n 80 --no-pager || true
            exit 1
        fi
        echo -e "${green}1S-UI 已直接提供网页和 API${plain}"
    else
        echo -e "${yellow}已按 --no-start 跳过启动。稍后：systemctl start s-ui${plain}"
    fi

    # Keep the previous binary, service and credentials until the new
    # agent can connect. A failed pairing must leave an old binding usable.
    restore_agent_service_state || exit 1
    trap - EXIT
    rm -rf -- "$workdir" "${FRONTEND_ROOT}.previous"
    FRONTEND_INSTALL_PENDING=0
    systemctl enable s-ui >/dev/null 2>&1 || true

    if [[ "$START_SERVICE" -eq 1 ]]; then
        # Optional components are prepared only after the panel has started.
        if [[ "$INSTALL_PROXY" -eq 1 ]]; then
            local proxy_result=0
            install_reverse_proxy || proxy_result=$?
            if [[ "$proxy_result" -eq 2 ]]; then
                exit 1
            fi
        fi
    fi

    echo -e "${green}s-ui ${last_version}${plain} 安装完成"
    local kind_label="统一客户端"
    [[ "$INSTALL_KIND" == "full" ]] && kind_label="全面服务端"
    echo -e "安装摘要：方案=${green}${kind_label}${plain} 升级=${INSTALL_MODE} 档位=${PROFILE}"
    echo -e "  Xray=$(xray_summary_label) 反代=$(proxy_summary_label) Agent=$(agent_summary_label) 自动启内核=$([ "$SKIP_CORE" -eq 1 ] && echo 否 || echo 是) Swap=${SWAP_MB}MB"
    echo -e "访问：浏览器打开 ${green}$(panel_access_url)${plain}（首次访问创建管理员）"
    if [[ "$PROXY_READY" -eq 1 ]]; then
        echo -e "${yellow}安全说明：${FRONTEND_PORT} 仅监听本机，请勿使用公网 IP:${FRONTEND_PORT}；公网入口由 ${PROXY_ENGINE} 提供。${plain}"
    fi
    if [[ "$SKIP_CORE" -eq 1 ]]; then
        echo -e "${yellow}安全模式：配置入站后在面板内重启内核再启用代理。${plain}"
    fi
    if [[ "$AGENT_STATE" == "connected" || "$AGENT_STATE" == "restored" ]]; then
        echo -e "${yellow}当前服务器既可从中心管理，也可直接登录本机 Web 面板操作。${plain}"
    else
        echo -e "${yellow}稍后可在「服务器监控 → 连接主服务器」粘贴连接 API 完成绑定。${plain}"
    fi
    echo -e ""
    echo "检查：s-ui status    网络检测：s-ui tune status    日志：s-ui log"
    apply_install_tuning || exit 2
}

# ---- main ----
if [[ "${SUI_INSTALL_SOURCE_ONLY:-0}" == "1" ]]; then
    return 0 2>/dev/null || exit 0
fi

parse_args "$@" || exit 1
# root required for install (--help exits earlier in parse_args)
[[ $CHECK_ONLY -eq 0 && $EUID -ne 0 ]] && echo -e "${red}致命错误：${plain}请使用 root 权限运行此脚本 \n " && exit 1
detect_os
if [[ "$PROMPT_JOIN" == 1 ]]; then
    IFS= read -r -s -p "请粘贴主控一次性绑定地址并回车：" CONNECT_URL </dev/tty || exit 1
    echo
fi
echo -e "${green}1S-UI 安装程序${plain}"
echo -e "当前系统发行版为：${release}"
echo -e "架构：$(arch)"
if ! analyze_vps; then
    echo -e "${red}安装预检未通过，尚未下载或修改服务。${plain}"
    exit 1
fi

if [[ "$CHECK_ONLY" == 1 ]]; then
    check_install_plan
    exit $?
fi
if command -v flock >/dev/null; then
    exec 9>>/run/1s-ui-install.lock || exit 1
    flock -n 9 || { echo "已有 1S-UI 安装任务正在运行" >&2; exit 1; }
    if [[ -z "$BUNDLE_DIR" ]]; then
        use_release_cache /usr/local/.s-ui-download || echo "无法安全保存断点，仅在本次安装中重试。" >&2
    fi
fi
# Single safety preparation; it is a no-op when memory or existing Swap is sufficient.
if ! ensure_swap_if_needed; then
    echo -e "${red}低内存安全准备失败，已在下载/解压前停止。${plain}"
    echo -e "${yellow}--force 不会绕过可用内存和磁盘保护。${plain}"
    exit 1
fi

if ! install_base; then
    echo -e "${red}基础工具安装失败，已停止；不会继续进入下载和启动阶段。${plain}"
    exit 1
fi

detect_public_ip || true
case "$PUBLIC_IP_SOURCE" in
override)
    echo -e "${green}面板访问地址使用指定公网 IPv4：${PUBLIC_IP}${plain}"
    ;;
external)
    echo -e "${green}已自动识别服务器公网 IPv4：${PUBLIC_IP}${plain}"
    ;;
local)
    echo -e "${yellow}公网 IPv4 查询不可用，暂用本机地址：${PUBLIC_IP}；若服务器经过 NAT，请改用实际公网 IP。${plain}"
    ;;
*)
    echo -e "${yellow}未能自动识别公网 IPv4，安装完成后访问地址会保留 <服务器公网IP> 提示。${plain}"
    ;;
esac
install_s-ui
