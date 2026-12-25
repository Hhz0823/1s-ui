# 更新日志

每个版本的完整说明和下载文件见 [GitHub Releases](https://github.com/Hhz0823/1s-ui/releases)。这里汇总 v1.6.0 以来各版本的更新重点。

## v1.8.8

- 一键添加和普通入站均支持 HY2 的 Salamander、Gecko 混淆与端口跳跃。批量创建时每条节点独占一段连续 UDP 端口，分享链接包含混淆与跳端口参数。
- Linux 面板可用 nftables 管理转发。修改范围、关闭跳跃或删除入站时同步更新规则。已有外部转发保持原状。
- Xray-core 新增 MASQUE 和 VLESS + XHTTP/3 组合。首次将旧用户绑定到 MASQUE 时，面板会生成独立凭据。
- 升级内置 sing-box 至 1.14.11，增加按内核显示的 QUIC 设置。更新 Axios、chi 和 DHCP 依赖。[升级注意事项](.github/release-notes/v1.8.8.md)

## v1.8.7

- 新增[官方 Hysteria 2](docs/hysteria2-runtime.md)，可为 8 种协议指定新建节点的默认内核。支持在本机和子服务器上临时改选。
- 修复 HY2 切换内核时的同端口冲突，失败时尝试恢复原监听。单个 HY2 节点故障不影响其他节点，批量绑定会跳过缺少协议凭据的用户。
- 批量创建部分成功时保留已创建的节点，并支持只重试未完成的部分。订阅服务启动失败时仍可使用后台，故障详情可在系统概况中查看。
- 固定落地的新连接会暂时避开故障中转。更新服务器监控、侧栏和节点设置界面。[安装及升级说明](.github/release-notes/v1.8.7.md)

## v1.8.6

- 完整主控支持批量检测 SOCKS5、预览出口地区和节点名称、创建固定落地 VLESS，并通过二维码或 TXT 分享节点。
- [落地与路由](docs/sd-wan.md)支持分别查看 TCP、UDP 和 QUIC 延迟，可选择 TCP 走 Naive、UDP 和 QUIC 走 Hysteria2。关闭转发时，仍绑定固定落地的入口拒绝新连接。
- 服务器监控增加下游 SOCKS5 延迟、月度流量、到期时间和续费网站。调整面板布局，修复入站管理、双内核端口冲突和订阅导出问题。[安装及升级说明](.github/release-notes/v1.8.6.md)

## v1.8.5

- 完整主控在普通模式下默认打开服务器监控。新增「星轨」主题，支持调整卡片列数、查看地区和多 IP 数量，监控界面隐藏地址中间段。
- 新增[网络拓扑](docs/network-topology.md)，可追踪入口、中转和固定落地，核对批量 VLESS 与 SOCKS5 的对应关系，并保存依赖级别和备注。
- 新增[网络中心](docs/network-center.md)，集中管理内网面板发现、Cloudflare 接入地址优选、CC 与 UDP 限流和代理监听清单。
- 修复域名选路把健康探测算入业务连接的问题。主控和中转都需升级才能分开计数。[安装及升级说明](.github/release-notes/v1.8.5.md)

## v1.8.1

- 首次设置支持电商、面板监控和普通三种模式，管理员可选密码或 SSH 免密登录。
- 监控首页按服务器显示实时资源卡片，支持通过一次性安装命令接入子服务器。电商首页可直接打开 SOCKS5 转 VLESS。
- 新建 SOCKS5 转 VLESS 批次默认启用 TLS，修复 v2rayN 的 Xray 内核拒绝公网明文 VLESS 的问题。
- Ubuntu 安装器优先使用已有 APT 索引安装依赖，并显示进度。[安装及升级说明](.github/release-notes/v1.8.1.md)

## v1.8.0Q1

- 在「SOCKS5 转 VLESS」粘贴列表后自动计数并创建，每个有效出口对应一个节点。支持每批 1–100 条，空行和注释会跳过，错误行保留草稿。
- 面板和 Android 更新检查支持 Q 修订版本。[安装及升级说明](.github/release-notes/v1.8.0Q1.md)

## v1.8.0

- 支持为入口域名指定落地，按候选中转的路径探测结果和活动连接数选择 DNS 应答。
- 支持在本机或受管服务器批量导入 SOCKS5 出口，为每行创建独立的 VLESS 入站、用户和路由。
- Linux 新装默认启用受支持的双内核，提供单文件安装器、独立 Agent 包和一次性配对命令。
- 更新面板浅深色界面、移动端导航、SVG 控件和协议高级设置。[完整发布说明](.github/release-notes/v1.8.0.md)

## v1.7.3

- **sing-box 导入报 `initialize outbound[1]: missing tags`**：用户的节点都跑在 Xray-core 上时，sing-box 配置里一个节点都没有，只剩空的自动选择组。现在 Xray-core 上 sing-box 也能连接的节点（REALITY / TLS 走 TCP、WebSocket、gRPC，VMess、Trojan 等）会按用户的分享链接转换后加入；sing-box 不支持的 XHTTP 和 VLESS Encryption 节点不加入。一个可用节点都没有时，订阅返回一段说明，sing-box 会显示它，而不是给出无效配置。
- VLESS Encryption 链接转换成 sing-box 出站时明确报不支持，不再被静默转成连不上的节点（影响出站导入、代理客户端订阅和节点监测）。
- Clash 订阅同样包含 Xray-core 上能转换的节点。

## v1.7.2

- **sing-box App 可以导入用户订阅链接**：把「用户管理 → 二维码」里的订阅链接粘贴到 sing-box 时，会报 `decode config: invalid character 'd' looking for beginning of value`，因为普通链接返回的是给 v2rayN 等客户端的 base64 节点列表。现在 sing-box 官方 App（安卓、苹果、Windows、Linux）请求普通订阅链接时，面板自动返回 sing-box 配置；v2rayN、Hiddify、NekoBox 等仍拿到节点列表，链接里写了 `?format=` 时以它为准。
- sing-box 配置不再设置 sing-box 1.15 起弃用的 TUN `stack` 选项。
- 用户二维码弹窗标明每个链接适合的客户端；sing-box 导入码可以复制，电脑上点「在 sing-box 中打开」可直接导入。
- 安全：Go 升级到 1.26.9（12 个标准库漏洞），`golang.org/x/net` 升级到 v0.60.0（5 个 HTTP/2 漏洞），网页界面依赖 vue 升级到 3.5.44、source-map-js 升级到 1.2.2。

## v1.7.1

- **客户端代理（类似 PassWall / v2rayN）**：面板可当代理客户端，支持订阅、测速、自动选择、绕过大陆 / 仅 GFW 列表 / 全局、TUN 透明代理局域网和分流 DNS；主控和安卓 App 可远程切换节点与模式，详见 [README · 代理客户端](README.md#代理客户端)。
- **飞牛 NAS / OpenWrt 当客户端**：主控生成密钥后一条命令安装并绑定；OpenWrt 单进程精简版约 50 MB 内存，11 个架构的安装包随 Release 发布，详见 [README · 飞牛 NAS 和 OpenWrt](README.md#飞牛-nas-和-openwrt) 与 [OpenWrt 说明](docs/openwrt-lite.md)。
- **节点监测与中转测速**：监测所有协议的节点（分享链接或服务器入站），可交给家里的 NAS / 软路由检测；从一台服务器测到另一台的 TCP / UDP 延迟和速度。
- **安卓 App**：所有面板合并显示、节点与测速、客户端页、节点监测、中转测速和检查更新，详见 [README · 安卓 App](README.md#安卓-app)。
- **修复**：Shadowsocks 2022（AES-128）一键节点与单用户入站的链接和订阅；日志缓冲区的并发写入。

## v1.7.0

v1.6.4 未单独发布，其修复一并包含在 v1.7.0 中。

- **Komari 风格服务器监控**：「服务器监控」移到「总览」分组；列表支持网格 / 表格、分组标签、可切换的统计栏，卡片显示国旗、系统、CPU / 内存 / 磁盘、流量、网速、在线时长和价格 / 到期 / 标签；详情页提供实时、1 小时到 30 天的历史曲线（1 天内按分钟、之后按 15 分钟保存 31 天）。在 Komari 之外还有月流量上限与重置日、sing-box / Xray 运行状态、TCP / UDP 连接数、丢包与 P95、端口流量、需要关注的服务器计数，以及远程控制和批量命令。
- **精简主控制端**：1 核 512MB 起的低配 VPS 也能当主控，群控功能完整，本机代理和路由照常可用，只用 sing-box 内核；2 核 2GiB 及以上不受影响。面板首屏脚本从 2.3 MB 降到约 0.6 MB，静态文件 gzip 压缩并长期缓存（已安装的面板重新运行一次安装命令即可启用新的网关配置）。
- **端口流量限制**：入站可设置每月流量上限（上传 + 下载）、重置日和客户端 IP 数上限，达到上限后停止转发，到重置日或手动重置后恢复；端口流量页显示本月用量、下次重置日期和在线 IP 数。仅对 sing-box 入站生效，与已有的限速一致。
- **中国大陆加速下载**：安装脚本、`s-ui` 菜单、面板在线更新和子服务器安装命令都有加速线路（ghfast.top、gh-proxy.com、ghproxy.net），GitHub 连不上或太慢时自动切换，也可用 `--mirror cn` 或 **设置 → 前端与后端 → 下载线路** 手动选择；发布附带 SHA256SUMS 用于校验。
- **飞牛 NAS 安装服务端**：主面板生成接入密钥，飞牛 NAS 用 **面板地址 + 密钥** 一条命令绑定主控，并提供中国大陆加速版命令。
- **更多主题与样式**：主题增至 28 个（新增宝塔暗色、GitHub Light、Solarized、Catppuccin、Tokyo Night、Gruvbox、Rose Pine 等），以预览卡片选择；可设置跟随系统时的浅色 / 深色主题、强调色和圆角风格。
- **安卓监控 App**：面板生成只读监控密钥，App 扫码绑定后实时查看所有服务器，可在离线、恢复和资源过高时通知，APK 随 Release 发布。
- **在线更新同步更新网页界面**：面板内更新会一起安装同版本的网页界面；界面与面板版本不一致时（例如用 v1.6.3 及更早的更新器升级后），面板启动后自动换成匹配的界面。
- **NaiveProxy 在 v2rayN 中恢复可用**：Chromium 拒绝有效期超过 200 天的证书，一键创建的 Naive 节点改用面板私有 CA 与 45 天服务器证书并自动续期；从 v1.6.3 及更早版本升级后，已有的 Naive 节点需要在客户端重新导入一次，详见[一键创建节点与客户端兼容性](docs/quick-create.md#naiveproxy)。
- **XHTTP 下行分离**：REALITY + XHTTP、REALITY + XHTTP + Vision 与 VLESS Encryption + XHTTP 可让下载经 CDN 域名回源，上传仍直连；创建前自动检查 CDN 是否能到达本机，CDN 防护返回 403 时给出原因。

## v1.6.3

- **宝塔 / 1Panel 风格面板**：分组侧栏与面包屑、服务器仪表盘（负载 / CPU / 内存 / 磁盘 / 交换分区仪表与实时曲线）、工具栏 + 表格列表页，路由和 DNS 规则可拖动排序；新增宝塔绿、1Panel 蓝与 1Panel 暗色主题，「设置 → 界面」仍可切回玻璃、实色或清透风格。
- **一键创建 REALITY + XHTTP + Vision**：Xray-core 只在 VLESS Encryption 之上允许 Vision 走 XHTTP，因此该模式同时启用抗量子 VLESS Encryption；可导入 v2rayN、v2rayNG、PassWall / PassWall 2 与 iOS 26+ 的 Anywhere，兼容性见[一键创建节点与客户端兼容性](docs/quick-create.md)。
- **PassWall / PassWall 2**：所有 VLESS 模式都按它的订阅与粘贴链接解析规则校验并实测连通。
- **连不上 GitHub 也能安装 Xray-core、更新面板**：api.github.com 不可用时改用 github.com；再不行时 Xray-core 从加速镜像安装经过测试的 v26.3.27 并按官方校验值校验；设置中新增「GitHub 加速地址」，下载不再因总超时中断。

## v1.6.2

- **SD-WAN 智能组网**：多台受管服务器合并为一个入口，用户只连主控；每台服务器同时部署 VLESS REALITY + Vision（TCP）与 Hysteria2（QUIC）上行，主控按实时延迟走最快线路，故障约 5 秒内切换；内置网络检测（延迟、抖动、丢包、带宽、内核、时钟）与一键调优（BBR/fq 内核参数、协议升级、上行修复、自适应切换容差），详见 [SD-WAN 智能组网](docs/sd-wan.md)。
- **一键创建 VLESS**：新增 REALITY + Vision（默认）、REALITY + XHTTP、抗量子 VLESS Encryption + Vision / XHTTP 与自签名 TLS 五种模式；默认的 REALITY + Vision 可直接导入 v2rayN、v2rayNG、小火箭和 Anywhere。
- **一键创建 NaiveProxy** 默认改为 HTTPS / HTTP/2（小火箭可用），对话框按模式说明各客户端的支持情况。
- 本机一键创建改由后端统一生成（与受管服务器同一套逻辑），证书、REALITY 密钥、用户和链接一次性创建完成。
- **分享链接修复**：Shadowsocks 使用 SIP002 URL 安全 Base64，SOCKS 使用 v2rayN 格式，IPv6 地址加方括号，自签名证书同时携带指纹与 `allowInsecure` 兼容标记，Vision 仅在 TCP 上下发，订阅信息不再破坏链接。
- **一键创建修复**：SOCKS/HTTP/Mixed 自动生成用户，sing-box VMess 改用 WebSocket，移除无法导入的 ShadowTLS。
- **出站导入修复**：支持 SOCKS5/SOCKS4/HTTP(S) 链接、Hysteria2 端口跳跃与 `user:pass` 认证，旧的无效出站不再导致 sing-box 无法启动。
- REALITY 自动伪装目标排除 Xray-core 警告的 Apple、iCloud、Microsoft 网站；修复 Windows 版编译失败。
- 安全：升级 `google.golang.org/grpc` 至 1.83.2、`golang.org/x/crypto` 至 0.56.0，修复 govulncheck 报告的 4 个可达漏洞（gRPC 服务端崩溃与 HTTP/2 内存耗尽、SSH 通道死锁 DoS）。

## v1.6.1

- 一键创建 NaiveProxy 默认使用 QUIC / HTTP/3、UDP over TCP、`bbr` 拥塞控制和 0 不安全并发，账号密码使用浏览器加密随机源生成 256 位凭据。
- 增加 v2rayN 完整导入链接，已按 v2rayN 7.23.4 的真实解析器验证，可保留 QUIC、UoT、拥塞控制、SNI 和公开证书；链接不包含证书私钥，也不会关闭 TLS 校验。
- 使用公有可信证书时同时保留通用 `naive+https://` / `naive+quic://` 链接；自动专用证书只导出携带公开证书的 v2rayN 完整链接，避免 `cert authority invalid`，升级时会自动重建已有旧链接。
- 本机与受管服务器的一键 NaiveProxy 使用相同参数模型，支持已有可信 TLS、自动专用证书、协议身份、额外请求头及 Chromium 原生 TLS 指纹。
- 修复安装完成后仍显示 `http://服务器IP:2095/app/`：安装器会自动识别公网 IPv4，外部查询失败时回退本机地址，并在无法识别时给出明确占位提示。
- 保持群控、远程入站、IPv6 / SOCKS5 中转、用户流量排行、端口限速和低配置内存保护兼容。

## v1.6.0-boost

- 增加用户流量与带宽排行：支持 1/6/24 小时、7/30 天和自定义时间，提供总流量、平均带宽、采样峰值、搜索排序及折线趋势。
- 流量排行直接聚合现有 SQLite 时间桶，不增加常驻采集进程，继续面向 1 核 512MiB 的受管客户端优化。
- 完成液态玻璃侧栏统一：图标与选中背景居中，按钮边缘不再被挤压，收起状态悬停显示功能名称。
- 增加背景感知文字：浅色背景使用黑字、深色背景使用白字，跨明暗图片时生成黑白渐变；支持透明 PNG 和加载失败回退。
- 保留一条命令安装与首次 Web 向导，客户端只需粘贴主面板公网地址即可安全绑定，主控可通过一次性票据打开客户端后台。
- 保持 sing-box 默认内核、可选 Xray-core、远程入站、IPv6 中转、端口流量与限速等现有能力兼容。

## v1.6.0

- Linux 新安装统一为一条命令；SSH 不再选择安装类型或设置 Web 密码，首次 Web 向导负责管理员、运行角色和可选主控绑定。
- 新手向导右上角可跳过说明并直达必要设置，但不能跳过首个管理员创建。
- 主控支持从节点详情直接打开客户端后台，使用 Agent WebSocket 签发 60 秒一次性登录票据，不保存或共享客户端密码。
- 重构客户端/主控制端运行角色：新安装默认关闭 Agent 公共入口，主控制端必须在设置中显式开启；旧控制面自动兼容。
- 低配置服务器可在设置页按需安装或更新官方 Xray-core；下载、校验、原子安装后保持 sing-box 默认和 Xray 按需启动。
- 增加 Xray 完整生命周期管理与入站保护；低于 1.5GiB 的主机采用 sing-box/Xray 互斥运行，并在停止或切换失败时自动恢复可用内核。
- 子服务器增加当前主面板绑定状态、重新绑定确认和安全解绑，不再需要编辑 Agent 环境文件。
- 修复低配置安装误进入纯面板模式的问题：轻量版和受管客户端默认启动 sing-box，Xray-core 仍保持禁用。
- 修复自动生成的 HY2 TLS 证书指纹可能与实际证书不一致的问题；启动时会同步修复 TLS、出站配置和已保存的分享链接。
- 修复批量节点与远程快速创建使用 IPv6 监听地址后，客户端无法通过原 VPS 公网 IPv4 连接的问题。
- 主服务器新增 5 分钟单次地址连接窗口：子服务器只粘贴公网面板地址即可自动登记、获取独立 Token 并建立 WebSocket。
- 地址窗口首次连接成功后立即关闭；所有新装客户端均保留完整 Web 面板，旧连接格式只保留升级兼容。
- 修复 HTTP/IP 面板中复制按钮失败的问题，在非安全上下文自动回退到兼容剪贴板方案。
- 全新的服务器监控列表和节点详情页，提供实时指标、历史曲线、网络流量和远程控制标签页。
- 修复低负载 Linux VPS 的 CPU 长期显示 `0.0%`，小于 1% 时显示两位小数。
- 修复节点详情页在桌面和移动端无法继续下滑的问题。
- 受管客户端支持远程入站 CRUD、1–100 快速创建和 IPv6 / 上游 SOCKS5 中转。
- 修复 HY2、TUIC、AnyTLS、VLESS、Trojan、VMess、Naive 分享链接在 v2rayN 的转义、TLS 钉扎和传输兼容。
- 增加服务端反向代理管理、Xray 自检与 WireGuard / Hysteria2 / Dokodemo-door 配置生成。
- 恢复低配主机的可选双内核：sing-box 默认运行，Xray 可从 Web 设置按需安装，且低配仅按需启动。
- 设置页增加 GitHub 最新稳定版检测与受保护的 Linux 在线更新流程，更新前校验架构 Release 包和新面板二进制。
- Linux Release 提供 `amd64`、`arm64`、`armv5`、`armv6`、`armv7`、`386`、`s390x` 七种架构包。
- 前后端物理拆分为 `backend/` Go 模块与 `frontend/` Vue + TypeScript SPA；Node 只参与构建，VPS 运行时不需要 Node.js。
- 玻璃界面升级为统一液态材质：按钮以低透明层和 `backdrop-filter` 直接采样后方背景，并提供跟随鼠标的局部折射、悬停与按压反馈；下拉菜单、侧栏、标签、展开面板和二级弹窗共享景深动画。
- 前端 Logo 更新为透明 SVG 的可爱玻璃 S 角色，在侧栏、登录、初始化和首页不同尺寸下保持清晰。
- 增加本机与受管服务器端口流量页，3 秒采样实时上下行并结合 SQLite 时间桶显示累计流量；100 条入站在移动端和桌面端只渲染一套列表。
- 增加 sing-box 单入站上传/下载限速，限额由共享连接追踪层同时作用于 TCP/UDP；Xray 入站会明确拒绝非零限速，避免系统级规则误伤 SSH 或面板端口。
- 服务端角色扩展为完整主控制端与仅监控；仅监控模式保留在线指标和端口流量，并在 Service 层拒绝远程控制。

## 更早版本

v1.5.9 及更早版本的说明见 [GitHub Releases](https://github.com/Hhz0823/1s-ui/releases)。
