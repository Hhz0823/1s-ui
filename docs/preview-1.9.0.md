# 1S-UI 1.9.0 Preview 3

版本 `1.9.0-preview.3` 聚焦入站配置，涵盖 20 个协议和 29 种协议与内核组合。可用选项以目标主机已安装并启用的内核为准。OpenWrt Lite 仅使用 sing-box。

## 在哪里设置

- 在「入站管理」选择「添加」，选好协议和运行内核后，直接编辑「专属设置」。监听地址、端口、标签和可用的 TLS 模板在上方。
- 在现有入站旁点「节点设置」，可以直接修改当前协议。需要改端口、TLS、客户端地址或限额时，点「编辑完整入站」。更改需点「保存」才会提交。
- 在「网络中心 → 双内核」选择目标协议和内核，即可打开对应表单。安装官方 Hysteria 2 后，该行还会显示「官方内核」入口。
- 一键创建和支持高级配置的受管服务器共用同一套协议字段。一键创建一次可添加多条节点，所填参数会用于本批次。密钥、账户、TLS 和传输方式仍由各自的表单管理。

## 按协议查看参数

| 协议 | 可配置内容 |
| --- | --- |
| Mixed、SOCKS、HTTP | 根据协议选择 UDP 会话超时、系统代理、UDP 应答地址、用户策略等级、透明 HTTP 和协议识别 |
| VMess、VLESS、Trojan | 传输方式、路径、gRPC 服务名和连接参数。sing-box 提供多路复用，Xray 可设置 WebSocket 心跳、mKCP 窗口、VMess 默认等级以及 VLESS 和 Trojan 回落规则 |
| Shadowsocks | 加密方法、密码、网络类型、单独的 UDP 或多路复用选项。根据当前内核限制方法选择 |
| Hysteria、Hysteria 2、TUIC | 按内核显示带宽、心跳、认证超时、拥塞控制和 QUIC 参数。已配置的 QUIC 参数自动展开 |
| Naive、AnyTLS、ShadowTLS | Naive 的 HTTPS 与 QUIC 选项、AnyTLS 逐行填充规则、ShadowTLS 的版本、握手与转交目标 |
| MASQUE、WireGuard | MASQUE 的 HTTP 版本、路径、隧道前缀和 MTU。WireGuard 的隧道地址、对端与允许网段 |
| Direct、Dokodemo-door | 目标地址、目标端口、网络类型、重定向与协议识别 |
| TUN、Redirect、TProxy | 虚拟网卡地址、网络栈、DNS、自动路由、监听网卡和 UDP NAT。按系统能力配置 |

## 编辑注意事项

- 新建时切换协议会分别记住参数和用户选择。首次切换 Shadowsocks 内核会沿用兼容的加密方法和密钥，再次切换会恢复该内核的草稿。关闭窗口会清除未提交的内容。
- 已有入站在 sing-box 和 Xray 之间切换时，会转换兼容的 TCP 保活、快速打开、多路径 TCP 和 gRPC 空闲超时。不能准确转换时会保留原配置，并列出需要处理的选项。
- 标有「默认」的提示只用于参考，保留空白可沿用内核默认值。Hysteria 2 启用端口跳跃后，批量创建会先检查最后一条入站的端口范围。
- 时长输入支持 `45s`、`1m15s` 等格式，标注秒数的数字框只填数字。设置回落时同时填写主机和端口，Xray 多条规则可单独添加或删除。
- 从 `localhost` 或回环 IP 打开面板，编辑已有入站时会保留客户端模板中的有效对外地址。需要指定域名或其他服务地址时，请在「客户端」里单独填写。
- Hysteria 2 可设置认证失败时的响应，官方内核仅提供反向代理。WireGuard 入站可读取旧版字段名，保活间隔按秒填写。Xray 没有指定对端网段时会允许所有 IPv4 和 IPv6 地址，请按需收窄。
- 「进阶配置」与表单共享草稿。未在表单展示的原生选项可在此核对。提交前检查内核支持情况，并妥善保护包含密钥的原始配置。
- 修改系统代理、路由和透明代理设置前，先核对目标主机及其网络环境。使用管理通道以外的测试入口验证，避免影响当前连接。

## 升级

Linux 预览版沿用原服务名和数据目录。升级前请备份数据库、证书、启动参数和原安装包。面板程序和 Web 前端应使用同一版本。升级会重启服务，建议先使用测试环境。桌面和 Android 应用继续使用各自的已有版本。

## 按用途选包

| 用途 | 文件 | 说明 |
| --- | --- | --- |
| 常见 x86_64 服务器 | `Linux/1s-ui-linux-amd64.run` | 含 Web 面板、1S-Core、管理脚本与 Agent |
| 64 位 ARM 服务器 | `Linux/1s-ui-linux-arm64.run` | aarch64 选这一项 |
| 其他 Linux | `Linux/1s-ui-linux-<架构>.run` | 另有 armv5、armv6、armv7、386 和 s390x |
| 路由器 | `OpenWrt/` | Lite 使用 sing-box。按系统架构选 `ipk` 或使用本地安装脚本 |

## 先校验，再安装

在完整预览包根目录执行 `shasum -a 256 -c SHA256SUMS`。Linux 也可用 `sha256sum -c SHA256SUMS`。只上传单个安装器时，请核对对应文件的摘要，并在目标机运行 `--verify`。`Linux` 和 `OpenWrt` 有各自的清单和前端，请分别使用。

### Linux

以下例子适用于 x86_64 测试机。先执行 `uname -m` 确认架构。若已有面板，请先备份数据库、证书、启动参数和当前安装包。升级会重启服务。

```bash
bash 1s-ui-linux-amd64.run --verify
sudo bash 1s-ui-linux-amd64.run --offline --check --manager
```

确认预检结果后，完整主控执行 `sudo bash 1s-ui-linux-amd64.run --offline --manager`。独立客户端将 `--manager` 改为 `--client`。单个 `.run` 已内置所需的面板资源，不需要再上传 `.tar.xz`。离线安装不会下载额外的外部内核。

- 分包部署使用 `Linux` 目录下的 `install.sh`、`VERSION`、`SHA256SUMS`、目标架构的 `.tar.xz` 和 `s-ui-frontend.tar.gz`。在该目录运行 `sudo bash install.sh --bundle . --offline --check --manager` 预检。
- `deploy.sh` 按 SSH 别名选择同目录的 `.run`。默认仅上传和预检。`s-ui-agent-linux-*.tar.gz` 用于独立 Agent。
- 并行模式下单独重启 sing-box 会保留 Xray 连接。低内存互斥模式切换内核仍会断开原内核的连接。ARMv5、ARMv6 和 s390x 的构建未包含 Naive 出站。
- 安装器支持失败恢复。若升级完成后要退回正式版，请停服，恢复升级前配套的程序、前端、数据库和配置，再检查登录、订阅和节点。请勿直接用旧程序打开已迁移的生产数据库。

### OpenWrt Lite

将 `OpenWrt` 中的 `install-openwrt.sh`、`VERSION`、`SHA256SUMS`、匹配架构的 `s-ui-openwrt-*.tar.gz` 和 `s-ui-frontend.tar.gz` 复制到路由器上的同一目录。运行 `sh install-openwrt.sh --bundle . --check` 预检，确认后去掉 `--check` 安装。只由主控管理时可以在两条命令中加 `--no-web` 并省去前端压缩包。`ipk` 是另一种安装方式，无需重复安装。

## 界面和配置

- 在主页点右上角的图表按钮可切换粒子波与实时流量曲线。监控卡片上的线路可打开中转和落地详情，区分已配置、活动连接和检测记录。
- 在入站、路由、出站顶部直接切换工作区。DNS 会检查重复标签和被引用的解析器。客户端订阅列表按每页 40 条显示，搜索覆盖完整列表。
- 用户到期时间按浏览器的本地时区输入，保留秒数。波斯语使用波斯历。
- 登录和系统概况使用彩色粒子波。外观设置提供「自动」「绚彩」「静止」。页面进入后台、粒子离开屏幕或系统选择减少动态效果时停止持续绘制。自动模式会降低窄屏刷新率，在省流量或低并发设备上使用静态图。
- 系统概况分别显示 sing-box、Xray 的已配置入站数。内核运行标记、在线人数和当前速率使用不同的数据，采样中断显示缺失状态。
- 编辑基础配置、DNS 或路由期间，后台刷新保留本地草稿。发生冲突时先核对字段，确认合并后再保存。规则数组按整组处理，避免重排后把不同规则拼到一起。
- 正常编辑用户保留实时用量。流量保留天数留空会阻止保存，设为 `0` 并确认会清除历史，请按需使用。

## 从源码构建

通用 Linux ARMv7 和 OpenWrt `arm_cortex-a9` 要兼容没有硬件整数除法的 CPU。本地预览使用 `GOARM=7`、`CC="zig cc -target arm-linux-musleabihf -mcpu=cortex_a9-neon"` 和对应的 `CXX`。这里的 `-neon` 关闭 NEON。不要复用 Cortex-A7 的 C 编译参数。验证时要在目标 CPU 上启动程序并读写 SQLite，单独检查 ELF 架构无法发现该指令差异。
