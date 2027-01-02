<div align="center">

# 1S-UI

**开源多服务器监控、双内核代理面板与 SD-WAN 控制中心**

*Open-Source Multi-Server Monitor, Dual-Core Proxy Panel (sing-box + Xray-core + Hysteria 2) & SD-WAN Controller with AI MCP*

[![Release](https://img.shields.io/badge/release-v1.9.1-0ea5e9?style=flat-square)](https://github.com/Hhz0823/1s-ui/releases/latest)
[![License](https://img.shields.io/badge/license-GPL--3.0-10b981?style=flat-square)](LICENSE)
[![Cores](https://img.shields.io/badge/cores-sing--box%20%7C%20Xray--core%20%7C%20HY2-6366f1?style=flat-square)](docs/hysteria2-runtime.md)
[![AI MCP](https://img.shields.io/badge/AI%20MCP-Claude%20%7C%20Cursor%20%7C%20Codex-8b5cf6?style=flat-square)](docs/desktop.md)
[![Platforms](https://img.shields.io/badge/platform-Linux%20%7C%20macOS%20%7C%20Windows%20%7C%20Android%20%7C%20OpenWrt-334155?style=flat-square)](#v191-下载)

[项目官网 (GitHub Pages)](https://hhz0823.github.io/1s-ui/) · [下载 v1.9.1 正式版](#v191-下载) · [快速安装](#安装) · [升级说明](#更新) · [更新日志](CHANGELOG.md)

[English](#english) · [日本語](#日本語) · [한국어](#한국어) · [Tiếng Việt](#tiếng-việt) · [فارسی](#فارسی)

</div>

**桌面版优先作为多服务器监控主控（含 SSH 一键装机与 AI MCP）；Linux VPS 面板专注代理节点、双内核、路由与服务器资源；OpenWrt Lite 专注单进程局域网透明代理。**

1S-UI 是基于 [S-UI](https://github.com/alireza0/s-ui) 深度演进的开源自托管面板。单台 VPS 可直接一键创建全协议代理节点并原生导入 v2rayN / sing-box / Clash / Shadowrocket，多台服务器可由主控统一监控、测速、BBR 调优与 SD-WAN 组网。Linux 面板内置 Web 服务，无需 Nginx。

## 简介

| 想做什么 | 从哪里开始 |
| --- | --- |
| 查看服务器状态 | 在「服务器监控」接入子服务器，查看在线状态、资源占用、延迟和流量。可直接打开远程入站编辑器。[接入指南](#纳管服务器和设备) |
| 为不同协议选择内核 | 在「设置 → 内核类型」为 8 种协议指定默认内核。常规入站支持 sing-box 与 Xray-core，新建 HY2 默认优先使用官方 Hysteria 2。[内核与适用范围](docs/hysteria2-runtime.md) |
| 将 SOCKS5 批量转成 VLESS | 在完整主控的「订阅入口 → 批量 SOCKS5 自动中转」逐行粘贴 `IP:端口:账号:密码`。预览后按行创建节点，每条绑定自己的出口，最多 32 条。[配置固定落地](docs/sd-wan.md) |
| 让客户端直连中转 | 在「域名选路」指定落地和候选中转。主控负责 DNS、管理和探测，业务流量从客户端直接到中转。切换时间受 DNS 缓存和客户端重连影响。[域名选路指南](docs/sdwan-domain-routing.md) |

**主控转发与域名选路的区别**　使用主控地址的 VLESS 入口会经过主控转发。主控根据全程延迟和剩余容量为新连接选择中转。某条中转故障时，后续连接优先走备用线路，固定落地保持不变。全部中转不可用或满载时，绑定入口拒绝新连接。

## v1.9.1

在 Mac 主控打开 **服务器监控 → 资源采集**，选「已配置但异常」查找需要处理的服务器。还可以按地区、分组或 IP 缩小范围。

例如，一台服务器的 SSH 连接异常，但 Agent 仍在上报 CPU 和内存数据。选「有效在线」或「已配置但异常」都能找到它，服务器总数只计一台。仅收到网络回包，不能说明资源采集在线。

更换主 IP 或服务器实例后，请在清单中更新并核对服务器资料，重新接入 SSH 或配对 Agent。新实例不会沿用旧实例的授权和监控记录。

VPS 代理监控更换目标会清空旧检测结果，只改名会保留历史。用手机浏览面板时，底栏不再突然变高。

本次 `v1.9.1`（2027-01-02）率先发布 **macOS（仅 Apple 芯片 arm64，macOS 13+，本地临时签名未经 Apple 公证；Intel Mac 请保留 [v1.9.0](https://github.com/Hhz0823/1s-ui/releases/tag/v1.9.0)）、Windows x64（未签名）、Linux 7 架构与 OpenWrt Lite 11 架构（含 LuCI 一级 `1S-UI` 入口与新装默认回环订阅监听）** 四平台正式版；Android 当前提供 [v1.9.0 原发布证书签名正式版](https://github.com/Hhz0823/1s-ui/releases/download/v1.9.0/1s-ui-monitor-android.apk)，`v1.9.1` Android 正式包将在原发布证书签名完成后另行补发。Linux 升级前请备份数据库、证书和原程序。

[安装与升级说明](docs/release-1.9.1.md) · [v1.9.1 发布说明](.github/release-notes/v1.9.1.md) · [更新日志](CHANGELOG.md)

### 此前的预览版

Preview 3 的 Mac 版仅支持 Apple 芯片。桌面主控改进了监控采样和地图绘制，面板优化了 20 种入站协议的配置校验和订阅导出。新增 v2rayN 专用订阅，修复 TUIC 连接、多地址证书配置、跳端口和批量刷新问题。

Preview 2 修复了 Android 粘贴设置页地址无法绑定、失联后仍显示实时数据的问题。桌面端分开显示 SSH 资源采集和网络探测，自动动效在空闲时暂停。历史预览桌面端及 Android 预览包使用独立数据目录，不与正式版合并；Linux 升级会沿用原面板数据库，请先备份。

### 1.9.1 功能概览

- **v2rayN 导入兼容改进**　参考上游 `2dust/v2rayN`，新增 `v2rayn://masque/`、`v2rayn://http/`、`v2rayn://outbound/` 导出与导入解析，修复 TUIC、VMess（XHTTP / gRPC / mKCP / TLS）及自签名/私有 CA 证书叶节点指纹（`pcs` / `pinSHA256`）。使用 v2rayN 订阅可合并同一节点的两种分享格式。MASQUE 建议使用 **Xray 26.11.9 或更新版本**。sing-box 1.14 无法加载 MASQUE，1.15 还需应用支持对应的端点配置。
- **订阅刷新**　升级时保留公网地址和外部订阅。二维码窗口只刷新当前用户，全量刷新需确认。生成失败时保留仍有关联的原链接。重构「订阅与客户端导入」弹窗，支持协议筛选（全部 / v2rayN 专用 / 通用）、一键复制全部链接、公网 HTTP 面板兼容剪贴板、MASQUE 内核提示与一键刷新链接。
- **科幻磨砂玻璃新界面 & 实时主机状态条**：「服务器面板」顶部新增实时主机状态条（脉冲状态灯、版本号、主机名、一键复制 IPv4/IPv6、三引擎在线指示、BBR 与运行时长）；登录页与首次设置页加入响应式粒子星座场与深浅双主题磨砂玻璃卡片。
- **按设备显示入口**　VPS 和 OpenWrt 使用同一份网页。标准 VPS 默认关闭客户端代理，OpenWrt 保留透明代理入口。桌面本机代理独立运行。
- **桌面主控 + SSH 一键部署 + AI MCP**：桌面端只需 SSH 即可为远端 VPS 一键部署面板、双内核与 BBR，内置 AI MCP 服务一键配置 Claude Desktop、Claude Code、Cursor、Codex、Antigravity 与 Windsurf。

## v1.9.1 下载

[部署手册](docs/deployment.md) · [使用与升级说明](docs/release-1.9.1.md) · [全部安装包与发布说明](https://github.com/Hhz0823/1s-ui/releases/tag/v1.9.1)

[Linux x86_64](https://github.com/Hhz0823/1s-ui/releases/download/v1.9.1/1s-ui-linux-amd64.run) · [Linux ARM64](https://github.com/Hhz0823/1s-ui/releases/download/v1.9.1/1s-ui-linux-arm64.run) · [Windows x64](https://github.com/Hhz0823/1s-ui/releases/download/v1.9.1/1s-ui-desktop-1.9.1-windows-x64.zip) · [macOS Apple 芯片](https://github.com/Hhz0823/1s-ui/releases/download/v1.9.1/1s-ui-desktop-1.9.1-macos-arm64.zip) · [四平台离线包（不含 Android 与源码）](https://github.com/Hhz0823/1s-ui/releases/download/v1.9.1/1s-ui-1.9.1-offline-no-android.zip) · [源码包](https://github.com/Hhz0823/1s-ui/releases/download/v1.9.1/1s-ui-1.9.1-source.zip) · [校验清单](https://github.com/Hhz0823/1s-ui/releases/download/v1.9.1/SHA256SUMS) · [Android（v1.9.0 原签名）](https://github.com/Hhz0823/1s-ui/releases/download/v1.9.0/1s-ui-monitor-android.apk)

Linux（7 架构单文件安装器、`.tar.gz`/`.tar.xz`、独立 Agent 与只读监控 Agent）和桌面版内置 1S-Core 0.1.0；OpenWrt Lite 提供 11 架构 gzip tar `.ipk` 与 `.tar.gz`（含 LuCI 一级 `1S-UI` 入口与默认回环订阅监听）。四平台离线包 `1s-ui-1.9.1-offline-no-android.zip` 包含桌面、Linux、独立 Agent 与 OpenWrt，不含 Android 与源码；完整源码 `1s-ui-1.9.1-source.zip` 单列提供。Android 当前提供 [v1.9.0 原发布证书签名正式版](https://github.com/Hhz0823/1s-ui/releases/download/v1.9.0/1s-ui-monitor-android.apk)，`v1.9.1` 将于原证书签名完成后另行补发；旧调试包用户请先阅读[签名迁移说明](android/README.md#签名与升级)。Intel Mac 用户请继续保留 [v1.9.0](https://github.com/Hhz0823/1s-ui/releases/tag/v1.9.0)。

**[部署与调优](docs/deployment.md)**　支持本地安装包校验、预检、离线安装、SSH 单机部署与失败恢复。设置页可搜索分类，调优支持 BBR、TCP 和 UDP / QUIC。桌面版可从目标服务器启动轻量测试，在取得临时授权后应用参数并自动复测。

[桌面版](docs/desktop.md)支持 Apple 芯片 Mac 和 Windows x64。桌面默认作为监控主控，支持 SSH 一键部署服务器面板/双内核/BBR、网络延迟丢包探测、私网只读 Agent 上报，并内置 **AI MCP 服务**（支持 Claude Desktop、Claude Code、Cursor、Codex、Antigravity、Windsurf 一键配置），也可用监控绑定码连接已有主控。本机代理可单独启用。

[Tsubasa 配置指南](docs/tsubasa.md)介绍如何在「网络中心」管理服务端和设备，在客户端导入分享链接，或将它用作 1S-Core 的共享出站。上游程序单独安装。

[1S-Core 融合版](docs/onecore.md)在同一进程运行 sing-box 和 Xray，入站可调用另一内核的代理出站。服务器监控支持中转到落地的方向连线，区分路由会话与代理探测。面板从「网络中心 → 1S-Core」为本机入站配对轻量客户端。支持配对自检、证书轮换、TLS、QUIC、WSS、自动回退和分块压缩。压缩默认关闭，可先在本机试压。

从入站或出站行打开[路由工作台](docs/routing-desk.md)，按内核配置分流、查看组成员和预览草稿。支持单端口、端口区间、域名后缀、IP 网段、规则排序与引用检查。完整功能需要网页和后端一起更新。

在[网络中心](docs/network-center.md)查看 sing-box 和 Xray-core 的运行状态、版本、配置校验及 20 种入站的适用范围。点选协议和内核可直接打开快速创建或完整编辑器。

- **Cloudflare 反代**　为面板、订阅和独立回源节点生成 Nginx、Caddy 或 Tunnel 配置。新节点只监听本机，公开链接保留 TLS、SNI 与传输参数。
- **大陆测点**　从 1–3 个已授权测点比较域名的候选地址。多数测点验证成功才参与优选，失败或过期自动返回原域名。
- **服务器调优**　先核对 Linux 参数差异，再决定仅本次调整或每 15 分钟自动维护。默认关闭，可暂停或还原。

在「服务器监控」点击地球标记或「地区分布」筛选服务器，右上角可以切换平面地图。地图使用本地数据和手动设置的地区。点击「需要关注」查看全网异常，再点一次回到原分组。

- **查峰值**　点速率曲线选中一分钟，切换上下行、CPU、内存、延迟或丢包率查看排行。未勾选服务器时，速率显示上报服务器合计，其他指标显示单机最高值。最多勾选 4 台对比，和远程批量操作互相独立。
- **回看与导出**　回看打开时固定最近 60 个已结束的分钟，缺失上报留空。CSV 只包含临时编号、UTC 时间和指标。回看需要配套的主控后端和网页，复用原有分钟记录，无需更新子服务器。
- **值守大屏**　点击「多机对比」旁的显示器图标，默认以编号代替名称，隐藏地址和备注。多页时可开启每 15 秒翻页。按 Esc 退出，重新进入时恢复隐藏名称。
- **全局搜索**　按 ⌘ K 或 Ctrl K 查找有权访问的页面、服务器、入口、用户或操作。用方向键选择，回车打开。搜索词只在本页匹配。

## 已发布的 v1.8.8 功能

在「入站管理 → 更多 → 一键添加节点」选择 Hysteria2，点击 **Salamander + 跳端口** 或 **Gecko + 跳端口**。普通「添加」窗口也支持这两种组合。保存前请核对 UDP 范围，并在云防火墙放行相应端口。[配置步骤和内核限制](docs/hysteria2-runtime.md#混淆与端口跳跃)

Xray-core 可创建 MASQUE 和 VLESS + XHTTP/3 节点。「进阶配置」按内核提供 QUIC 参数。[完整发布说明](.github/release-notes/v1.8.8.md)

## 选择默认内核

在「设置 → 内核类型」保存常用选择，创建节点时仍可为本次操作单独改选。在「网络中心 → 双内核」查看可用的协议和内核组合。修改偏好不会迁移已有节点。

![1S-UI 协议与内核兼容性](docs/screenshots/191/cores-light.png)

- **只重试未完成的节点**　如果一键创建在中途失败，已创建的节点和分享链接会保留。处理冲突后，点击「重试剩余」即可继续。
- **独立恢复**　订阅端口冲突时仍可登录后台。单个官方 HY2 监听启动失败时，其他节点继续运行。到「服务器面板 → 内核状态」查看原因。
- **升级前注意**　官方 HY2 每个监听使用一个进程，通过本机直接出站。需要固定落地或 sing-box 分流时，请继续使用相应的 sing-box 入站。

## 截图

全新 **v1.9.1** 磨砂玻璃科幻界面，可在[官网](https://hhz0823.github.io/1s-ui/#preview)交互切换明暗双主题与手机视图。

| 服务器面板（浅色） | 服务器面板（深色） |
| --- | --- |
| ![1S-UI v1.9.1 浅色服务器面板](docs/screenshots/191/panel-light.png) | ![1S-UI v1.9.1 深色服务器面板](docs/screenshots/191/panel-dark.png) |

| 桌面主控 · 战术地图（深色） | 订阅与客户端导入中心（深色） |
| --- | --- |
| ![1S-UI v1.9.1 桌面主控](docs/screenshots/191/desktop-dark.png) | ![1S-UI v1.9.1 订阅导入中心](docs/screenshots/191/import-hub-dark.png) |

## 功能

在「运维管理 → [网络中心](docs/network-center.md)」可发现同网段的 1S-UI 面板、为分享与订阅优选 Cloudflare 地址、批量配置 CC 与 UDP 限流，以及核对受管服务器的 SOCKS5 等代理监听。

| 模块 | 能力 |
| --- | --- |
| 服务器监控 | Komari 风格的网格 / 表格视图，分组、地区、标签、价格、到期和月流量；在线状态、CPU、内存、磁盘、负载、进程、网速、TCP / UDP 连接数、延迟、P95 和丢包，实时到 30 天的历史曲线 |
| 远程管理 | 远程增删改查和启停入站、一次创建 1–100 条节点、IPv6 / 上游 SOCKS5 中转、批量命令、网页终端；主控一键登录子服务器自己的面板 |
| 代理协议 | sing-box：Mixed、SOCKS、HTTP、Shadowsocks、VMess、Trojan、VLESS、Hysteria2、ShadowTLS、TUIC、Naive、AnyTLS、Direct；Xray-core：VLESS、VMess、Trojan、Shadowsocks、SOCKS、HTTP、Mixed、Hysteria2、MASQUE、Dokodemo-door、WireGuard，传输 XHTTP（含 HTTP/3）、RAW、mKCP、gRPC、WebSocket、HTTPUpgrade |
| 一键创建 | VLESS 六种模式（默认 REALITY + Vision，另有 XHTTP、抗量子 VLESS Encryption、XHTTP 下载走 CDN）、NaiveProxy、Hysteria2、TUIC、AnyTLS 等；证书、密钥、用户和链接一次生成 |
| TLS 与订阅 | ACME、ECH、REALITY、证书指纹锁定；Clash、JSON 和标准链接三种订阅，sing-box App 用普通订阅链接也会自动拿到 sing-box 配置 |
| 流量 | 端口实时速率与累计流量、用户流量与带宽排行；sing-box 入站可限速，可设每月流量上限、重置日和客户端 IP 数上限 |
| 代理客户端 | 类似 PassWall / v2rayN：订阅（显示已用流量和到期时间，可定时更新）、分享链接、测延迟、手动或自动选最快节点；绕过中国大陆 / 仅 GFW 列表 / 全局；TUN 透明代理局域网、SOCKS5 + HTTP 端口、分流 DNS |
| 代理与节点监测 | 定时检测 SOCKS5 / HTTP 代理和各协议节点能不能用、延迟多少、出口 IP 在哪；可以交给任意一台服务器或家里的设备检测，保留 3 天记录 |
| 测速 | 手机或另一台服务器到服务器的 TCP / UDP 延迟、丢包、抖动和上下行速度 |
| 一键中转 | IPv6 出口池或上游 SOCKS5，自动创建入站、出站、用户和路由，可导出 BitBrowser 表格 |
| SD-WAN | 入口域名按路径耗时和中转容量返回 DNS 应答，用户直连中转并使用指定落地。也支持经主控转发的入站和组网诊断 |
| 安卓 App | 所有面板的服务器集中显示，节点、测速、监测和家用设备的代理管理，离线与故障通知，检查更新 |
| OpenWrt | 单进程精简版，面板、sing-box 和 Agent 共用一个进程，约 50 MB 内存，11 个架构的安装包随 Release 发布 |
| 界面 | 跟随系统的浅色或深色外观、SVG 控件和响应式导航，可调整主题、强调色和圆角；简体中文、繁體中文、English、Русский、Tiếng Việt、فارسی |
| 下载线路 | 安装、在线更新和子服务器安装都有中国大陆加速线路，GitHub 连不上或太慢时自动切换 |
| 反向代理 | 在面板里管理 Caddy / Nginx 的状态、域名和配置 |

## 快速开始

### 安装

多机部署建议至少 **1 核 / 标配 512 MiB**。安装器预检使用 400 MiB 的 Linux 可识别内存下限。小内存主机启动时会复查可用内存和可用 Swap，预算达到 256 MiB 即可，不强制创建 Swap；高并发、庞大规则集和多服务器负载需要额外内存。

适用于 Ubuntu / Debian 等使用 systemd 的 Linux，提供 amd64、arm64、armv7、armv6、armv5、386、s390x 七种架构。用 root 执行：

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/Hhz0823/1s-ui/main/install.sh)
```

下载与架构匹配的单文件安装器后执行 `sudo bash 1s-ui-linux-amd64.run`。要绑定子服务器，可追加 `--join-prompt` 并按提示粘贴一次性地址。也可以把分拆的安装资料放在同一目录，执行 `sudo bash ./install.sh --bundle .`。面板与 Agent 复用一份可执行文件；支持 xz 时优先下载压缩版，并验证发布清单。仅监控的机器使用独立 Agent 小包。首次安装 Xray-core 和官方 Hysteria 2 时仍需联网下载对应组件和校验文件。

- 新装默认面向统一管理，运行 sing-box 和 Xray。绑定子服务器使用主控生成的 `--connect` 命令；`--client` 兼容独立服务器安装参数。升级保留已有 Xray 禁用设置。未经选择不安装反代。
- 在 **中转服务器 → 添加子服务器** 填写名称和子服务器可达的主控地址，复制一次性命令到子服务器执行。待上线后返回中转页，选择 **加入组网**。已有面板也可以粘贴一次性连接地址。
- 初始化时可选择自定义长口令或 **仅使用 SSH 免密登录**。在可信 SSH 会话中执行 `/usr/local/s-ui/sui login-link https://你的面板域名/app/`，得到 60 秒有效、仅能消费一次的管理员链接。也支持已有的 SSH 隧道启动器。不要分享链接。长口令没有应用层字符数上限，仍受 HTTP 请求大小和可用内存约束。


中国大陆服务器（GitHub 慢或连不上）改用加速线路，脚本和安装包都经 ghfast.top 等镜像下载：

```bash
bash <(curl -fsSL https://ghfast.top/https://raw.githubusercontent.com/Hhz0823/1s-ui/main/install.sh) --mirror cn
```

- 主控和子服务器用同一条命令。飞牛 NAS 和 OpenWrt 用主控生成的带密钥命令，见[飞牛 NAS 和 OpenWrt](#飞牛-nas-和-openwrt)。
- 默认 `--mirror auto`：GitHub 连不上或太慢时自动换加速线路；`--mirror github` 只用 GitHub，`--mirror https://你的加速地址/` 用自建镜像。安装包按 Release 附带的 SHA256SUMS 校验。
- 在线安装时若终端断开，先确认原任务已结束，再运行同版本的安装命令。有安装锁和私有缓存时，脚本会根据新取的 SHA-256 校验值续传面板及网页包。线路不支持续传时会从头下载，完整校验通过后才解压。
- 在命令末尾加上版本号（例如 `v1.9.1`）可以安装指定版本。
- 完整安装包含原生 Web、sing-box 和 Agent。支持的 Linux 架构默认同时运行 sing-box 和 Xray-core。官方 Hysteria 2 按入站启动，可用 `--no-hy2` 跳过安装。Agent 绑定后启动。

如需让用户直连中转，并保留选定的落地，可使用[入口域名选路](docs/sdwan-domain-routing.md)。

### 首次设置

首次打开面板时，直接一步创建管理员即可进入统一的 **代理与监控面板**（无需切换复杂的运行角色）：默认首页为「服务器面板」，侧边栏同时提供「代理管理」、「监控」、「网络选路」与「运维设置」四大分区；如需将本机作为子节点接入其他主控，可展开向导底部的「连接主服务器」选填主控地址。

管理员可设置至少 8 个字符的密码，或选择「无密码（SSH 登录）」。无密码模式下，首次设置完成后直接进入面板；以后从服务器 SSH 会话运行向导给出的 `sui login-link` 命令，以一次性链接登录。HTTP 公网面板的登录页会提供 SSH 隧道命令。在完成向导之前，请限制面板端口的访问来源。

### 访问地址

| 安装方式 | 面板地址 |
| --- | --- |
| 默认 | `http://服务器IP:2095/app/` |
| 安装时加 `--with-proxy`，不填域名 | `http://服务器IP/app/` |
| 安装时加 `--domain 你的域名`（Caddy 自动申请 HTTPS 证书） | `https://你的域名/app/` |
| OpenWrt | `http://路由器IP:2095/app/`（打开 `http://路由器IP:2095/` 会自动跳转） |

标准 Linux 安装由 1S-UI 直接在同一端口提供网页和 API。通过安装器启用 Caddy 后，面板绑定到本机，公网从 Caddy 的 80 / 443 端口访问。订阅默认使用 `2096` 端口的 `/sub/`，数据保存在 `/usr/local/s-ui/db`。

旧版升级会保留面板端口和路径，并停用安装器生成的 Nginx 前端站点。现有公网反代仍可转发到同一个面板端口。

### 常用命令

```bash
s-ui            # 管理菜单
s-ui status     # 运行状态
s-ui log        # 查看日志
s-ui restart    # 重启面板
s-ui update     # 重新安装最新版，数据保留
s-ui uninstall  # 卸载
```

### 更新

升级前请备份 `/usr/local/s-ui/db` 和自定义证书。建议先升级主控，再逐台升级子服务器及 Agent。首次启用官方 HY2 时请确认目标机已安装 `hysteria`，详见[安装与检查](docs/hysteria2-runtime.md#安装与检查)。

- **面板内**：在 **设置 → 版本更新** 检查新版本，点 **更新到最新版本**（Linux、systemd、安装在 `/usr/local/s-ui` 时可用）。更新器只下载当前架构的 Release 包，校验新程序后原子替换并重启；数据库、入站、证书和 Xray-core 都会保留，网页界面一起更新。
- **命令行**：重新运行安装命令，数据同样保留。v1.6.3 及更早版本自带的 `s-ui update` 会下载过时的安装脚本，请改用安装命令。
- **下载线路**：在 **设置 → 版本更新 → 下载线路** 选择，默认自动切换。服务器连不上 api.github.com 时，更新和 Xray-core 安装会改走 github.com 或加速镜像：Xray-core 按官方或面板内置的 SHA256 校验；面板更新包在拿不到 GitHub 的校验值时，只从 GitHub 或你在 **GitHub 加速地址** 里填写的地址下载。

## 纳管服务器和设备

### 纳管 VPS

1. 在主控打开 **服务器监控 → 添加子服务器**，主控会打开一个 5 分钟有效、只能成功使用一次的连接窗口。
2. 新装的子服务器在设置向导最后一步填写主控的面板地址；已经设置过的，在 **服务器监控 → 连接主服务器** 里填写。
3. 连接后主控按主机名登记这台服务器，并为它签发独立的 Agent Token。之后可以在主控里改名，设置分组、地区、标签、价格、到期时间和月流量上限。

- Agent 从子服务器主动连接主控（WebSocket，断开时退回 HTTP 心跳），子服务器不用开放额外端口。Token 只保存在子服务器的 `/etc/default/1s-ui-agent`（权限 `0600`）。
- 远程入站操作由子服务器自己的面板校验和执行，主控不会直接修改子服务器的数据库。
- 子服务器的面板会显示当前绑定的主控，可以解绑或重新绑定，本机入站和设置不受影响。

### 飞牛 NAS 和 OpenWrt

在主控打开 **服务器监控 → 添加子服务器**，展开 **飞牛 NAS / OpenWrt / 面板地址 + 密钥接入**，点 **生成接入密钥**（只显示一次，可以重复用于多台设备），再按设备类型复制命令：

| 设备类型 | 安装内容 | 适合 |
| --- | --- | --- |
| **1S-UI 客户端** | 完整 1S-UI，并绑定主控 | 飞牛 NAS、家里的 Linux：当[代理客户端](#代理客户端)，也当监测和测速的检测点 |
| **OpenWrt 软路由** | 单进程精简版，约 50 MB 内存 | 软路由：透明代理整个局域网，也当检测点，见 [OpenWrt 软路由](#openwrt-软路由) |
| **仅监控 Agent** | 只装 `sui-agent` | 只需要监控和远程命令的服务器 |

飞牛 NAS 先在 **设置 → SSH** 开启 SSH，用管理员账号登录后粘贴面板给出的命令（会提示输入管理员密码），命令形如：

```bash
curl -fsSL https://raw.githubusercontent.com/Hhz0823/1s-ui/main/install.sh -o /tmp/1s-ui.sh \
  && sudo bash /tmp/1s-ui.sh --panel 'https://主控面板地址/app/' --key '接入密钥' '1.9.1'
```

OpenWrt 用 root 登录 SSH 后粘贴：

```sh
wget -O /tmp/1s-ui-openwrt.sh https://raw.githubusercontent.com/Hhz0823/1s-ui/main/install-openwrt.sh \
  && sh /tmp/1s-ui-openwrt.sh --panel 'https://主控面板地址/app/' --key '接入密钥' --version '1.9.1'
```

- 面板给出的命令带上了主控的版本号，装好的设备和主控版本一致。中国大陆的设备使用 **中国大陆** 版命令，经加速镜像下载并按 SHA256SUMS 校验。
- 主控校验密钥通过后，才给这台设备签发它自己的 Agent Token。重新生成或停用密钥只影响之后的接入，已经接入的设备不受影响。
- 在同一台设备上重新运行命令，会用新的绑定替换旧的。其它使用 systemd 的 Linux 设备也可以用 **1S-UI 客户端** 命令。

### 打开子服务器的面板

在主控的服务器详情点 **打开客户端后台**：主控通过 Agent 连接签发一张 60 秒有效、只能用一次的登录票据，在新窗口进入子服务器自己的面板，不需要也不会共享子服务器的管理员密码。浏览器需要能访问子服务器上报的面板地址。

## 使用说明

### 单独调整协议和节点

[1.9.0](docs/release-1.9.0.md) 默认显示基础字段。点入站、出站或端点旁的 **编辑** 可修改名称、地址等信息。需要调整传输、拨号或多路复用时，展开 **进阶配置**。在入站的 **专属设置** 中可以调整 Hysteria 2 带宽、TUIC 拥塞控制和心跳间隔。收起后保留草稿，点 **保存** 才会提交。

在 **客户端代理 → 节点** 中，点击节点右侧的设置图标即可调整该节点的代理参数。订阅同步仍能更新原始配置，同一节点的本地设置会保留。清空设置并保存可恢复使用订阅值。

### 一键创建节点

在 **入站管理 → 快速添加** 选择协议和内核，核对名称、端口及数量，点击 **创建节点**。一次可建 1–100 条，面板按协议生成账户、证书和分享链接。需要指定用户、监听地址或 TLS 模板时，选 **手动添加**。主控在服务器详情点 **管理入站** 可为子服务器创建节点。

VLESS 的模式在 **进阶配置** 中选择。部分模式需要 Xray-core，具体以目标主机显示的选项为准。

| 模式 | 内核 | v2rayN | v2rayNG | 小火箭（Shadowrocket） | Anywhere | PassWall / PassWall 2 |
| --- | --- | --- | --- | --- | --- | --- |
| REALITY + Vision（默认，推荐） | sing-box / Xray-core | ✅ | ✅ | ✅ | ✅ | ✅ |
| REALITY + XHTTP | Xray-core | ✅ | ✅ | ✅ | ✅ | ✅ |
| REALITY + XHTTP + Vision（含 VLESS Encryption） | Xray-core | ✅ | ✅ | 未确认 | iOS 26+ | ✅ |
| VLESS Encryption + Vision | Xray-core | ✅ | ✅ | 未确认 | iOS 26+ | ✅ 订阅导入；在节点页粘贴链接会丢失 flow，需手动选 `xtls-rprx-vision` |
| VLESS Encryption + XHTTP | Xray-core | ✅ | ✅ | 未确认 | iOS 26+ | ✅ |
| TLS + 自签名证书 | sing-box / Xray-core | ✅ | ✅ | ✅ | 需先在 Trusted Certificates 添加链接中的 `pcs` 指纹 | ✅ |
| NaiveProxy（HTTPS / HTTP/2） | sing-box | ✅（分享链接，已用 v2rayN 所用的 sing-box 实测） | ❌ 客户端未实现 | 手动添加：NaiveProxy 类型，旧版为 HTTPS/HTTP2 并开启 Padding | ❌ 客户端未实现 | 可解析 `naive+https` 链接（未实测） |

- 三种 XHTTP 模式可以打开「下行分离」：上传直连服务器，下载经 Cloudflare 等 CDN 回源，适合回程线路差的服务器；创建前面板会经 CDN 检查域名是否真的到达本机。
- 一键创建的 Naive 节点使用面板私有 CA 和 45 天的服务器证书，自动续期（Chromium 内核的客户端不接受有效期超过 200 天的证书）。
- REALITY 伪装目标、Xray-core 版本要求、PassWall 的注意事项、其它协议的默认值和分享链接格式，见[一键创建节点与客户端兼容性](docs/quick-create.md)。

### 代理客户端

**代理 → 客户端代理** 把这台设备变成像 PassWall / v2rayN 那样的代理客户端，适合飞牛 NAS、OpenWrt 软路由和家里的 Linux：

- 导入订阅（显示已用流量、总流量和到期时间）或粘贴分享链接；测延迟，手动选节点，或从一组节点中自动选最快的。
- 三种分流模式：绕过中国大陆、仅 GFW 列表、全局。
- TUN 透明代理：本机和局域网设备不用设置代理；在 OpenWrt 上接管整个局域网（fw4 无需额外规则），绕过大陆模式下大陆 IP 不进 sing-box。
- SOCKS5 + HTTP 端口（默认 7890，默认只接受局域网连接）；分流 DNS（大陆域名走国内 DNS，其余走 DoH）；可以指定设备或域名走 / 不走代理。
- 运行在面板自己的 sing-box 里，不额外起进程。
- 主控的 **客户端代理** 页面可以选择任意一台绑定的设备，远程开关代理、切换模式和节点、测延迟、更新订阅；安卓 App 的「客户端」页也可以。

### 代理与节点监测

**总览 → 代理与节点监测** 定时检查代理和节点能不能用：

- 可以添加 SOCKS5 / HTTP 代理（粘贴 `socks5://`、`http://`、v2rayN 的 `socks://` 链接或 `IP:端口:用户名:密码`），各协议节点的分享链接（VLESS、VMess、Trojan、Shadowsocks、Hysteria2、TUIC、AnyTLS、Naive），或直接选择某台服务器的入站（节点改了端口或密码会自动跟上，页面和 App 都不显示链接和密钥）。
- 检测可以交给主控、任意一台子服务器或家里的 NAS / 软路由：只允许中转服务器 IP 连接的落地代理，就交给那台中转服务器；交给家里的设备，就能看到节点在家里的网络下能不能用。
- 每 30 秒到 1 小时检测一次，分别记录连接、握手和访问测试网址的耗时，以及出口 IP 和国家；失败时说明原因（连不上、认证失败、代理类型不对、握手失败、节点没有转发等），保留 3 天。
- 网页和安卓 App 都能管理，App 可以在不可用和恢复时通知。

### 测速

- **手机到服务器**：在安卓 App 的服务器详情测 TCP 延迟、UDP 延迟（丢包、抖动）、TCP 下载 / 上传（多连接）和 UDP 下载 / 上传（按设定速率，可以看出运营商是否限制 UDP）。
- **服务器到服务器**：网页的服务器详情点 **中转测速**，或在 App 里把「从哪里测」选成另一台服务器，例如家里的飞牛 NAS 或 OpenWrt，测出家宽到 VPS 的真实线路。
- 测速端口（默认 5201，TCP 和 UDP）只在测速时打开、只回应持有本次令牌的一方，测完自动关闭；需要在防火墙和安全组放行。端口可以在 **设置 → 监控与桌面** 修改。

### 一键中转

| 项目 | 支持 |
| --- | --- |
| 来源 | 本机公网 IPv6 池、上游 SOCKS5 |
| 协议 | SOCKS5、HTTP、Mixed、Shadowsocks、VLESS、VMess、Trojan、Hysteria2、TUIC、Naive、AnyTLS |
| 批量 | 每批 1–100 条，已用端口自动跳过 |
| 导出 | VLESS 等协议导出分享链接，SOCKS5 / Mixed 支持四段式文本及 BitBrowser 表格 |
| IPv6 连接方式 | 客户端连接原 VPS 的 IPv4 / 域名，每条代理绑定各自的 IPv6 出口 |

IPv6 池模式只向选定的网卡添加地址，不修改系统默认路由；每个地址都经过 DAD 和公网出口验证，失败会回滚。VPS 必须有服务商已路由或授权的 IPv6 前缀，随便添加 `/64` 里的地址无法绕过源地址过滤。实现参考了 [help660vip/auto-add-ipv6](https://github.com/help660vip/auto-add-ipv6) 的流程，但用的是内置的 Go 代码，不执行第三方脚本。

### SD-WAN 组网

域名选路时，用户流量走「客户端 → 中转 → 固定落地」。使用主控地址的 VLESS 节点则走「客户端 → 主控 → 中转 → 固定落地」。主控可按落地选择可用中转，也可设置 TCP 走 Naive、UDP 和 QUIC 走 Hysteria2。[域名选路](docs/sdwan-domain-routing.md) · [SD-WAN 组网](docs/sd-wan.md)

## 安卓 App

**[下载 APK（v1.9.0 原发布证书签名）](https://github.com/Hhz0823/1s-ui/releases/download/v1.9.0/1s-ui-monitor-android.apk)**（Android 8.0 及以上；`v1.9.1` Android 正式包将在原发布证书签名完成后另行补发）

1. 在面板打开 **设置 → 监控与桌面**，生成监控密钥。
2. 在 App 里扫码绑定；可以绑定多个面板。

App 有三个标签：

- **服务器**：所有面板的服务器集中显示，可按面板、分组、在线状态筛选；服务器详情有实时状态、历史曲线、节点（协议、端口、TLS / REALITY、传输方式、用户数和流量，不含任何密码和密钥）和测速。
- **客户端**：飞牛 NAS、OpenWrt 等设备的代理开关、分流模式、当前节点和延迟，可以切换节点和模式、测延迟、更新订阅、检测出口 IP。
- **监测**：代理和节点的可用率、延迟和出口 IP，可以添加、修改和立即检测。

后台会在服务器离线、资源过高或代理 / 节点不可用时通知；打开 App 时检查新版本，可以直接下载或经加速镜像下载。监控密钥默认还能管理监测、发起测速和管理客户端代理，这三项可以在面板里分别关闭；密钥不能登录面板，读不到节点密码、订阅地址和代理端口密码，也不能修改节点。详见 [android/README.md](android/README.md)。

## OpenWrt 软路由

OpenWrt 版是给软路由和小内存设备的单进程精简版：面板、sing-box、Agent 和网页界面在同一个进程里，约 50 MB 内存，Go 堆上限为内存的四分之一（48–256 MiB），仅运行 sing-box。

- 和 PassWall 一样当透明代理用：订阅、测速、自动选择、三种分流模式、防污染 DNS（经 dnsmasq），透明代理整个局域网。
- 标准 LuCI 左侧边栏 Dashboard 下方提供一级 **1S-UI** 入口（`admin/onesui`），HTTP LuCI 同机嵌入，HTTPS LuCI 提示后手动另开，`--no-web` 不显示；新装默认订阅监听 `127.0.0.1` 回环，老库升级保持原设置。
- 作为主控的检测点，节点监测和测速从家里的网络发起。
- 绑定主控后，可以在主控和安卓 App 里远程切换模式、节点、订阅和代理开关。

用 SSH 以 root 登录路由器后执行（要同时绑定主控，用主控面板生成的命令，见[飞牛 NAS 和 OpenWrt](#飞牛-nas-和-openwrt)）：

```sh
wget -O /tmp/1s-ui-openwrt.sh https://raw.githubusercontent.com/Hhz0823/1s-ui/main/install-openwrt.sh && sh /tmp/1s-ui-openwrt.sh
```

装好后打开 `http://路由器IP:2095/` 创建管理员。支持 OpenWrt 21.02 及以上（opkg 或 apk）、iStoreOS、ImmortalWrt，x86_64、ARM64、ARMv7、MIPS、RISC-V 共 11 个架构，建议 256 MB 以上内存。卸载用 `sh /tmp/1s-ui-openwrt.sh --uninstall`（加 `--purge` 同时删除配置）。安装选项、透明代理和构建方法见 [docs/openwrt-lite.md](docs/openwrt-lite.md)。

## 资源占用

| 形态 | 建议配置 | 说明 |
| --- | --- | --- |
| 单机 / 子服务器 | 1 核 512 MB | 网页面板 + sing-box + Xray-core + Agent |
| 主控（完整或仅监控） | 1 核 / 512 MiB | 完整主控，默认同时运行 sing-box 和 Xray |
| 飞牛 NAS 等家用 Linux | 与子服务器相同 | 另有代理客户端 |
| OpenWrt | 建议 256 MB 以上内存 | 单进程约 50 MB |

低配服务器以「安装和运行不会把系统拖到 OOM 或重启」为前提：

- 支持 Xray 发布包的 Linux 服务器默认同时运行 sing-box 和 Xray。没有 Xray 入站时，Xray 保持待命，不额外开放代理端口。
- 如需仅使用 sing-box，安装时传入 `--singbox-only`。每个入站仍使用它原先选择的内核。
- Xray-core 在设置页可以安装 / 更新、启用 / 禁用、启动 / 停止和卸载；还有 Xray 入站时不能卸载，避免节点被悄悄破坏。

## Docker

仓库里的 `Dockerfile` 构建的是后端镜像（API 端口 `2097`，不含网页界面），适合自己集成；一般部署请用上面的安装命令。

```bash
docker build -t 1s-ui .
docker run -d --name 1s-ui --network host --restart unless-stopped \
  -v "$PWD/db:/app/db" -v "$PWD/cert:/app/cert" \
  1s-ui
```

要让容器同时提供网页界面，把 Release 里的 `s-ui-frontend.tar.gz` 解压到 `./web`，运行时再加 `-v "$PWD/web:/app/web" -e SUI_FRONTEND_DIR=/app/web`，然后访问 `http://服务器IP:2097/app/`。

## 源码构建

需要 Go、Node.js / npm 和 C 编译器：

```bash
cd frontend
npm ci
npm run build
cd ..
tar -C frontend/dist -czf s-ui-frontend.tar.gz .
cd backend
go build -o ../sui .
go build -o ../sui-agent ./cmd/sui-agent
```

验证：

```bash
(cd backend && go test ./...)
(cd backend && go test -tags openwrt_lite ./...)
(cd backend && go vet ./...)
(cd frontend && npm run build)
```

OpenWrt 安装包用 `scripts/build-openwrt-lite.sh <架构>` 构建（交叉编译需要 musl 工具链），见 [docs/openwrt-lite.md](docs/openwrt-lite.md)。正式 Release 由 GitHub Actions 构建带 CGO、musl 和 Naive 支持的 Linux 多架构包、OpenWrt 安装包和安卓 APK，普通本地 `go build` 不等同于正式构建。

## 目录结构

```text
android/            安卓 App（Kotlin + Jetpack Compose，说明见 android/README.md）
backend/            Go 后端（独立 Go 模块）
docs/               文档与截图
frontend/           Vue 3 + Vuetify 网页界面
packaging/          OpenWrt 服务脚本（procd）
scripts/            构建（含 OpenWrt 安装包）与安装脚本安全测试
desktop/            macOS 与 Windows 桌面监控和本机代理
windows/            旧版 Windows 服务器脚本（暂停维护）
install.sh          Linux 安装（面板、子服务器、飞牛 NAS 客户端）
install-agent.sh    只装 Agent
install-openwrt.sh  OpenWrt 安装
```

## 环境变量

| 变量 | 默认 | 说明 |
| --- | --- | --- |
| `SUI_LOG_LEVEL` | `info` | 日志级别 |
| `SUI_DEBUG` | `false` | 调试模式 |
| `SUI_DB_FOLDER` | 程序目录下 `db` | 数据库目录 |
| `SUI_BIN_FOLDER` | 程序目录下 `bin` | 运行时二进制目录 |
| `SUI_API_LISTEN` | 内置网页使用面板设置，API-only 为 `127.0.0.1` | 显式设置时覆盖面板监听地址 |
| `SUI_API_PORT` | 内置网页使用面板设置，API-only 为 `2097` | 显式设置时覆盖面板监听端口，订阅仍使用自己的端口 |
| `SUI_ALLOWED_ORIGINS` | 空 | 允许携带 Cookie 的跨域 Origin，逗号分隔；为空时只允许同源 |
| `SUI_SESSION_SAME_SITE` | `lax` | 可设为 `none`，此时 Cookie 强制 `Secure` |
| `SUI_XRAY_PATH` | `$SUI_BIN_FOLDER/xray` | Xray 程序路径 |
| `SUI_XRAY_CONFIG` | `$SUI_BIN_FOLDER/xray.json` | Xray 配置路径 |
| `SUI_DISABLE_XRAY` | `false` | 禁止启动 Xray 和创建 Xray 入站；单内核模式开启 |
| `SUI_XRAY_ON_DEMAND` | `false` | 保留 Xray 但不自动启动；可显式选择按需模式 |
| `SUI_SKIP_CORE` | `false` | 启动时不自动启动内核，可以稍后在面板里启动；开启客户端代理时仍会启动 sing-box |
| `SUI_CONTROLLER_MODE` | `false` | 安装时直接设为主控制端（兼容旧版 `--full`），之后以面板设置为准 |
| `SUI_CONTROL_SOCKET` | `/run/s-ui/control.sock` | 面板的本地控制套接字，Agent 经它转发主控的请求 |
| `SUI_AGENT_ENV_FILE` | `/etc/default/1s-ui-agent` | 主控连接信息（面板地址、Agent Token），权限 `0600` |
| `SUI_AGENT_EMBEDDED` | `false` | 在面板进程里运行 Agent，省去单独的 `sui-agent` 进程；OpenWrt 使用 |
| `SUI_FRONTEND_DIR` | 空 | 由后端直接提供网页界面的目录。Linux 安装设为 `/usr/local/s-ui/frontend`，OpenWrt 由启动脚本设置，Docker 可选用 |
| `GOMEMLIMIT` | 不限 | Go 堆的软上限；OpenWrt 按内存的四分之一自动设置（48–256 MiB） |

数据库中的 `webListen / webPort / webPath / webDomain` 表示面板入口。API 固定使用 `/api`、`/apiv2`、`/agent/v1`，并在 `webPath` 下保留兼容路径。Go 服务提供网页和无缓存的运行时配置 `/.well-known/1s-ui/config.js`。修改监听地址、端口或路径后，重启面板即可应用。

## 安全建议

1. 首次访问时创建管理员，选择 SSH 免密登录或独立的强密码。
2. 公网访问面板时使用 HTTPS，并限制访问来源。
3. 保护好数据库、证书私钥、管理员 Token 和每台服务器的 Agent Token。
4. 添加子服务器的连接窗口只在需要时打开（接入一台后自动关闭），不要反复长时间开着。
5. 网页终端和远程命令的权限等同 Agent 的系统用户，通常是 root，请严格保护主控账号。
6. 定期备份 `/usr/local/s-ui/db`，升级前保留一份可以回滚的副本。
7. IPv6 中转不要修改系统默认路由，使用面板内置的源地址绑定和验证。
8. 监控密钥默认可以管理监测、测速和客户端代理；用不到时在 **设置 → 监控与桌面** 分别关闭。代理与节点检测不会连接本机回环、链路本地（含云厂商元数据）等地址。
9. 飞牛 NAS / OpenWrt 的接入密钥可以重复使用，只发给要接入的设备；泄露后在 **服务器监控 → 添加子服务器** 里重新生成或停用。
10. 客户端代理的 SOCKS5 / HTTP 端口默认只接受局域网连接；改成对所有地址开放时必须设置用户名和密码。

## 更新日志

v1.9.1 汇总 Mac 主控资源采集独立筛选、本地服务器替换清理、VPS 代理监控并发保护、v2rayN 多协议导入与专用订阅（含 MASQUE / HTTP / HY1 / TUIC / VMess 与自动升级历史链接）、重构订阅与客户端导入中心、科幻磨砂玻璃视觉与实时主机状态条，并在标准 VPS 部署默认关闭客户端代理。[v1.9.1 发布说明](.github/release-notes/v1.9.1.md) · [历次更新](CHANGELOG.md)

---

## English

1S-UI **v1.9.1** is a self-hosted, open-source platform for monitoring servers, managing proxies with **sing-box**, **Xray-core** and **Hysteria 2**, and configuring SD-WAN routes. It includes **AI MCP** and **one-click VPS deployment over SSH**.

On the Mac controller, open **Server Monitor → Resource Collection** (服务器监控 → 资源采集). Choose **已配置但异常** to find servers that need attention. You can narrow the list by region, group or IP address.

If SSH fails but the Agent still reports CPU and memory usage, the server appears under both **有效在线** (online) and **已配置但异常** (collection issues). It counts only once in the total. A network reply alone does not mean the server is reporting resource usage.

After changing the primary IP or replacing a server, update and verify its entry in the server list. Set up SSH or pair the Agent again. The new instance does not inherit the previous server's permissions or monitoring history.

Changing a VPS proxy monitor's target clears earlier results. Renaming it keeps them. On phones, the bottom bar no longer grows unexpectedly.

The `v1.9.1` release (2027-01-02) publishes formal builds for **macOS** (Apple silicon arm64 only, macOS 13+, `1s-ui-desktop-1.9.1-macos-arm64.zip`, locally ad-hoc signed, not notarized; Intel Mac users should stay on [v1.9.0](https://github.com/Hhz0823/1s-ui/releases/tag/v1.9.0)), **Windows x64** (`1s-ui-desktop-1.9.1-windows-x64.zip`, unsigned), **Linux** (7 architectures + standalone/monitor Agents), and **OpenWrt Lite** (11 architectures, gzip-tar IPKs, LuCI top-level `1S-UI` entry `admin/onesui`). The 4-platform offline bundle is [`1s-ui-1.9.1-offline-no-android.zip`](https://github.com/Hhz0823/1s-ui/releases/download/v1.9.1/1s-ui-1.9.1-offline-no-android.zip) (excludes Android and source; [`1s-ui-1.9.1-source.zip`](https://github.com/Hhz0823/1s-ui/releases/download/v1.9.1/1s-ui-1.9.1-source.zip) and [`SHA256SUMS`](https://github.com/Hhz0823/1s-ui/releases/download/v1.9.1/SHA256SUMS) are listed separately). Android currently points to the [v1.9.0 release-signed APK](https://github.com/Hhz0823/1s-ui/releases/download/v1.9.0/1s-ui-monitor-android.apk); the v1.9.1 Android build will follow once signed with the original release certificate. Back up the database, certificates and program files before upgrading Linux. [v1.9.1 release notes](.github/release-notes/v1.9.1.md) · [Upgrade guide](docs/release-1.9.1.md) · [Downloads](#v191-下载)

- **v2rayN import improvements (v1.9.1)**: Native `v2rayn://masque/`, `v2rayn://http/`, and `v2rayn://outbound/` links, fixed TUIC `allow_insecure`, VMess (XHTTP / gRPC / mKCP / self-signed TLS), and leaf SHA-256 certificate pin (`pcs` / `pinSHA256`) export. Use the v2rayN subscription to merge matching native and portable links. For MASQUE in v2rayN, use **Xray 26.11.9 or later**. The [sing-box MASQUE endpoint](https://sing-box.sagernet.org/en/docs/configuration/endpoint/masque-client/) requires version 1.15 and a compatible client. Existing client links upgrade automatically on startup and can be refreshed in one click from the new **Subscription & Client Import Hub**.
- **Clean Platform Separation**: The desktop app for Apple silicon Macs and Windows x64 focuses on multi-server fleet monitoring, SSH one-click VPS provisioning, AI MCP (Claude Desktop / Claude Code / Cursor / Codex / Antigravity / Windsurf), and optional local proxy; standard Linux VPS panels focus on proxy nodes, dual cores, routing, and host telemetry (proxy client is disabled on VPS); OpenWrt Lite retains full single-process LAN transparent proxy.
- **Sci-Fi Frosted-Glass UI & Live Host Telemetry**: New server panel telemetry ribbon (live version pill, one-click IPv4/IPv6 copy, engine status dots, BBR badge, uptime) and responsive constellation particles on Login and Setup with reduced-motion and static-mode support.

Assign a fixed exit to an entry domain and the controller returns a healthy relay based on measured path time and capacity. Clients connect directly to that relay. When a relay becomes unavailable, clients can pick up the new route on their next DNS lookup and reconnect.

On a full controller, open **Subscription entries → Batch SOCKS5 auto-relay**. Paste one `IP:port:username:password` per line, preview the exits and confirm creation. Each VLESS link uses the controller address and stays bound to its SOCKS5 exit. The controller chooses an available relay for new connections. For direct connections to SOCKS5, use **Exit outbounds → Advanced import → Legacy direct mapping**.

### Install

On Ubuntu / Debian or another systemd Linux (amd64, arm64, armv7, armv6, armv5, 386, s390x), as root:

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/Hhz0823/1s-ui/main/install.sh)
```

Add `--mirror cn` (and fetch the script through `https://ghfast.top/`) on servers in mainland China; append a version such as `v1.9.1` to install that release. Open `http://server-ip:2095/app/`: a single-step setup wizard creates the administrator (there is no default password) and enters the unified proxy & monitor panel (1 vCPU and 512 MiB of RAM minimum, with fleet management, SD-WAN and both proxy cores).

To add a VPS, click **Server Monitor → Add child server** on the controller, which opens a five-minute single-use window, and enter the controller's panel address in the child's setup wizard (or under **Server Monitor → Connect to controller**). A fnOS NAS or an OpenWrt router installs with the command the controller shows under **Add child server → fnOS NAS / OpenWrt / panel address + key**. The controller can open a child's own panel with a 60-second single-use login grant.

### Features

- Komari-style server monitor: grid and table views, groups, regions, tags, price, expiry and monthly traffic caps; CPU, memory, disk, load, processes, network, TCP / UDP connections, latency, P95 and loss, from live to 30 days of history.
- Remote inbound management, 1–100 nodes at a time, IPv6 / upstream SOCKS5 relays with BitBrowser export, batch commands and a PTY terminal; a monitoring-only role rejects all control in the backend.
- sing-box inbounds (Mixed, SOCKS, HTTP, Shadowsocks, VMess, Trojan, VLESS, Hysteria2, ShadowTLS, TUIC, Naive, AnyTLS, Direct) and Xray-core inbounds (VLESS, VMess, Trojan, Shadowsocks, SOCKS, HTTP, Mixed, Hysteria2, Dokodemo-door, WireGuard) with XHTTP, RAW, mKCP, gRPC, WebSocket and HTTPUpgrade.
- One-click VLESS in six modes (REALITY + Vision by default, XHTTP, post-quantum VLESS Encryption, XHTTP downloads through a CDN) and NaiveProxy with a private CA; links are checked against the v2rayN, v2rayNG, Anywhere and PassWall parsers. See the [compatibility table](#一键创建节点) and [docs/quick-create.md](docs/quick-create.md) (Chinese).
- Proxy and node monitors for SOCKS5 / HTTP proxies and nodes of every protocol, checked from any server or home device; phone-to-server and server-to-server TCP / UDP speed tests.
- SD-WAN supports DNS-selected relays with fixed exits as well as controller-forwarded inbounds with REALITY or Hysteria2 uplinks ([docs/sd-wan.md](docs/sd-wan.md), Chinese).
- Per-port traffic, per-user traffic ranking, per-inbound speed limits, monthly caps and client IP limits (sing-box inbounds).
- Responsive UI with system light and dark modes, in Simplified Chinese, Traditional Chinese, English, Russian, Vietnamese and Persian.
- OpenWrt: a one-process build of about 50 MB of memory for 11 architectures ([docs/openwrt-lite.md](docs/openwrt-lite.md)).
- Android app: [download the v1.9.0 release-signed APK](https://github.com/Hhz0823/1s-ui/releases/download/v1.9.0/1s-ui-monitor-android.apk) (Android 8.0+; v1.9.1 will follow once signed with the original release certificate), bind it under **Settings → Monitor & Desktop** (`设置 → 监控与桌面`).

### Resource profiles

| Profile | Minimum target | Notes |
| --- | --- | --- |
| Managed child / single server | 1 vCPU / 512MB | Web UI + sing-box + Xray-core + Agent |
| Full or monitoring controller | 1 vCPU / 512 MiB | Full controller with both proxy cores |
| Home client (fnOS NAS, Linux) | Same as a managed child | Plus the proxy client |
| OpenWrt router | 256MB RAM recommended | One process of about 50 MB |

Linux servers run sing-box and Xray-core concurrently by default on supported architectures. The official Hysteria 2 server starts on demand for each configured listener. Use `--no-hy2` to skip its installation or `--singbox-only` for a single-core installation.

## 日本語

1S-UI **v1.9.1** は sing-box（インバウンドごとに Xray-core / Hysteria 2 も選択可）を使うプロキシサーバー管理パネルです。1 台のパネルとして使えるほか、複数 VPS の状態、履歴メトリクス、ポート通信量、インバウンド、1–100 ノードの一括作成、IPv6 / SOCKS5 中継、SD-WAN、コマンドと PTY、AI MCP を集中管理できます。子サーバーは完全なローカル Web UI と sing-box を保持し、コントローラーが停止しても既存ノードは独立して動作します。

v1.9.1 では macOS（Apple シリコン arm64）、Windows x64、Linux（7 アーキテクチャ）、OpenWrt Lite（11 アーキテクチャ・LuCI トップレベル `1S-UI` メニュー対応）の正式版を公開しています。Android 版は現在 [v1.9.0 正式署名 APK](https://github.com/Hhz0823/1s-ui/releases/download/v1.9.0/1s-ui-monitor-android.apk) を案内しており、v1.9.1 は原署名完了後に追補予定です。インストールは上の「[安装](#安装)」のコマンドを使い、初回 Web ウィザードで管理者を設定します。ダウンロードは「[v1.9.1 下载](#v191-下载)」、詳細は [English](#english) を参照してください。

## 한국어

1S-UI **v1.9.1**은 sing-box(인바운드별로 Xray-core / Hysteria 2 선택 가능)를 사용하는 프록시 서버 관리 패널입니다. 단일 서버 패널로 쓸 수 있고, 여러 VPS의 상태, 이력 지표, 포트 트래픽, 인바운드, 1–100개 노드 일괄 생성, IPv6 / SOCKS5 릴레이, SD-WAN, 명령·PTY, AI MCP를 중앙에서 관리할 수 있습니다. 관리 대상 서버는 완전한 로컬 Web UI와 sing-box를 유지하므로 컨트롤러가 중단되어도 기존 노드는 계속 동작합니다.

v1.9.1은 macOS(Apple Silicon arm64), Windows x64, Linux(7개 아키텍처), OpenWrt Lite(11개 아키텍처·LuCI 최상위 `1S-UI` 메뉴 지원) 정식 버전을 먼저 공개합니다. Android는 현재 [v1.9.0 정식 서명 APK](https://github.com/Hhz0823/1s-ui/releases/download/v1.9.0/1s-ui-monitor-android.apk)를 제공하며 v1.9.1은 기존 배포 인증서 서명 완료 후 추가 배포됩니다. 설치는 위 "[安装](#安装)" 섹션의 명령을 사용하고, 첫 Web 마법사에서 관리자를 설정합니다. 다운로드는 "[v1.9.1 下载](#v191-下载)", 자세한 내용은 [English](#english)를 참고하세요.

## Tiếng Việt

1S-UI **v1.9.1** là bảng điều khiển máy chủ proxy dùng sing-box (mỗi inbound có thể chọn Xray-core / Hysteria 2). Có thể dùng cho một máy chủ, hoặc quản lý tập trung nhiều VPS: trạng thái, số liệu lịch sử, lưu lượng theo cổng, inbound, tạo hàng loạt 1–100 node, relay IPv6 / SOCKS5, SD-WAN, chạy lệnh, terminal PTY và AI MCP. Mỗi máy con giữ Web UI đầy đủ và sing-box riêng, nên các node vẫn hoạt động khi bộ điều khiển tạm ngừng.

Bản chính thức v1.9.1 phát hành trước cho macOS (Apple Silicon arm64), Windows x64, Linux (7 kiến trúc) và OpenWrt Lite (11 kiến trúc, bổ sung mục LuCI cấp 1 `1S-UI`). Ứng dụng Android hiện dùng [bản APK v1.9.0 ký chính thức](https://github.com/Hhz0823/1s-ui/releases/download/v1.9.0/1s-ui-monitor-android.apk); bản v1.9.1 sẽ bổ sung sau khi ký bằng chứng chỉ phát hành gốc. Cài đặt bằng lệnh trong mục "[安装](#安装)" và thiết lập quản trị viên ở trình hướng dẫn lần đầu. Tải xuống tại "[v1.9.1 下载](#v191-下载)", xem thêm phần [English](#english).

## فارسی

1S-UI **v1.9.1** پنل مدیریت سرورهای پروکسی بر پایه sing-box است (برای هر inbound می‌توان Xray-core یا Hysteria 2 را نیز انتخاب کرد). می‌توان آن را روی یک سرور به کار برد یا وضعیت چند VPS، شاخص‌های تاریخی، ترافیک پورت‌ها، inboundها، ساخت گروهی ۱ تا ۱۰۰ نود، رله IPv6/SOCKS5، SD-WAN، فرمان‌ها، ترمینال PTY و AI MCP را متمرکز مدیریت کرد. هر سرور فرزند رابط Web کامل و sing-box خود را حفظ می‌کند؛ بنابراین با قطع کنترل‌گر، نودهای موجود به کار ادامه می‌دهند.

نسخه رسمی v1.9.1 ابتدا برای macOS (فقط Apple Silicon arm64)، Windows x64، Linux (۷ معماری) و OpenWrt Lite (۱۱ معماری با ورودی سطح اول LuCI به نام `1S-UI`) منتشر می‌شود. برای Android اکنون [نسخه رسمی امضاشده v1.9.0](https://github.com/Hhz0823/1s-ui/releases/download/v1.9.0/1s-ui-monitor-android.apk) در دسترس است و v1.9.1 پس از امضا با گواهی اصلی منتشر خواهد شد. برای نصب از بخش «[安装](#安装)» و برای دانلود از «[v1.9.1 下载](#v191-下载)» استفاده کنید. جزئیات بیشتر در بخش [English](#english).

---

## 致谢

- [SagerNet/sing-box](https://github.com/SagerNet/sing-box)
- [XTLS/Xray-core](https://github.com/XTLS/Xray-core)
- [alireza0/s-ui](https://github.com/alireza0/s-ui)
- 所有参与测试与反馈的用户

## License

[GPL-3.0](LICENSE)

### 开发回归检查

在仓库根目录构建前后端后，可运行 `python3 scripts/test-panel-integration.py /绝对路径/sui frontend/dist`。脚本创建临时数据库，从本机回环地址登录，验证配置冲突、保存后应用失败的提示，以及带进阶参数的 Mixed 节点能否转发真实请求。结束后会停止临时面板并删除测试数据。

本机项目根目录的 `.env` 可记录单独的 SSH 测试服务器。填写 `SSH_HOST`、`SSH_PORT`、`SSH_USER`，使用密钥时将 `SSH_KEY_PATH` 设为私钥文件路径。该文件不纳入 Git 或 Docker 构建，以上回归脚本和 PR 工作流均不会读取 SSH 凭据或连接远端。

网页会话保存配置时会提交开始编辑时的 `expected_revision`。如果另一会话已提交更新，服务端返回 HTTP 409，当前草稿可以复制、重新打开后合并。使用 Token API v2 的现有脚本仍可按旧方式保存。需要相同冲突保护时，从读取配置的响应中取 `obj.revision`，保存时将该值作为 `expected_revision` 表单字段原样传回。成功响应中的 `apply_error` 表示配置已写入，但后续应用失败，请先检查运行状态。

### 在本机通过 SSH 免密打开后台

在 macOS 上双击仓库根目录的 `打开面板后台.command`。它读取权限为 `0600` 的本地 `.env`，使用已信任主机密钥的 SSH 连接，将本机回环端口 22095 转发到服务器上的面板端口 2095，然后在默认浏览器打开后台。SSH 用户需要有权访问面板的本机控制套接字。一次性登录凭证有效期为 60 秒，用过即失效。浏览器会话过期或隧道断开时，再次打开启动器即可。公网后台仍需正常认证。
