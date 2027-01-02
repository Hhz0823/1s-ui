# 1S-UI 1.9.1 使用与升级说明

这是 1S-UI `1.9.1` 正式版（2027-01-02），先行发布 macOS（Apple 芯片 arm64）、Windows x64、Linux（7 架构）与 OpenWrt Lite（11 架构）四平台。四平台离线包为 `1s-ui-1.9.1-offline-no-android.zip`（含桌面、Linux、独立 Agent 与 OpenWrt），源码 `1s-ui-1.9.1-source.zip` 与校验清单 `SHA256SUMS` 另列提供。

Android 暂继续使用 [v1.9.0 原发布证书签名正式版](https://github.com/Hhz0823/1s-ui/releases/download/v1.9.0/1s-ui-monitor-android.apk)，`v1.9.1` 将于原证书签名后另行补发。桌面正式版沿用 `1S-UI Desktop` 数据目录（与 `1S-UI Desktop Preview` 相互独立），Linux 与 OpenWrt 升级沿用原数据库，升级前请做好完整备份。

## 使用提示

在 Mac 主控打开 **服务器监控 → 资源采集**，按需要选择筛选项。选好后，还可以按地区、分组、主 IP、附加 IP 或网络应答情况缩小范围。

| 筛选项 | 什么时候用 |
| --- | --- |
| 有效在线 | 查看哪些服务器正在通过 SSH 或 Agent 上报资源数据。 |
| 已配置但异常 | 查找连接失败或长时间没有更新数据的 SSH 或 Agent。 |
| 暂停/等待 | 查看已暂停、正在连接或等待上报的服务器。清单还在加载或读取失败时，请先核对页面提示。 |
| 未配置 | 找出还没有接入 SSH 或 Agent 的服务器。 |

例如，SSH 连接失败，但 Agent 仍在上报 CPU 和内存数据。这台服务器会同时出现在「有效在线」和「已配置但异常」中，总数只计一台。网络探测显示「已应答」只说明收到了回包，不能据此判断资源采集在线。

**换主 IP 或更换实例时**，请先在服务器清单中核对服务商、实例编号和主 IP。修改其中任一项并保存后，主控会清除这台服务器的本地监控历史，解除原有的 SSH 和 Agent 授权。请重新接入 SSH 或配对 Agent，新实例不会沿用旧记录。

**VPS 代理监控**更换目标后会清空旧检测结果。只想换个显示名称时，修改名称即可保留历史。删除监控或更换目标后，稍后才完成的旧检测不会重新写入结果。自动刷新节点链接也不会覆盖你刚保存的新目标。

在手机上浏览面板时，窄屏底栏不再突然变高，给页面内容留出更多空间。

## 从 1.9.0 升级

- **macOS**：`1.9.1` 仅支持 Apple 芯片（arm64）和 macOS 13 或更高版本，安装包为 `Desktop/1s-ui-desktop-1.9.1-macos-arm64.zip`（沿用 `1S-UI Desktop` 数据目录，使用本地临时签名，未经 Apple 公证）。请先完全退出原程序并备份数据目录，再解压替换。Intel Mac 请保留 `1.9.0` 或更早程序。
- **Windows**：完整解压 `Desktop/1s-ui-desktop-1.9.1-windows-x64.zip` 后运行 `1S-UI.exe`（兼容启动使用 `1S-UI-Edge.cmd`），沿用 `1S-UI Desktop` 数据目录。程序未使用商业代码签名证书，更新前请先完全退出原程序。
- **Android**：本次四平台正式发布不含 `v1.9.1` APK；请暂继续使用 [v1.9.0 原发布证书签名正式版](https://github.com/Hhz0823/1s-ui/releases/download/v1.9.0/1s-ui-monitor-android.apk)，`v1.9.1` 将于原发布证书签名完成后另行补发。原证书指纹与迁移细则见 [android/README.md](https://github.com/Hhz0823/1s-ui/blob/v1.9.1/android/README.md#签名与升级)。
- **Linux**：升级前请备份 `/usr/local/s-ui/db`、自定义证书、配置和原程序。单文件安装器已内置网页、双内核与管理脚本，升级时保留管理员账号、端口路径、入站出站和用户数据，并在启动时自动升级历史分享链接。
- **OpenWrt Lite**：提供 11 个架构的 `s-ui-lite_1.9.1-1_<arch>.ipk`（OpenWrt/opkg 标准 gzip 压缩 tar 外层格式）与 `s-ui-openwrt-<arch>.tar.gz`（仅使用 sing-box，保留完整局域网透明代理）。新增 LuCI 左侧一级 **1S-UI** 入口（`admin/onesui`），HTTP LuCI 同机嵌入显示、HTTPS LuCI 由用户在可信网络手动另开 HTTP 面板、`--no-web` 或停服时不显示；全新安装无旧数据库时订阅默认仅监听 `127.0.0.1` 回环，老库升级保持原有订阅监听设置不变，详见 [OpenWrt 说明](openwrt-lite.md)。

### 1.9.1 协议、入站与订阅升级要点

- 20 种入站共用监听检查。创建时按实际地址和 TCP、UDP 分配端口。TUN 不占监听端口，批量端口溢出后从 1024 继续。
- 新增 v2rayN 订阅。保留同一节点的原生链接，区分不同账号。1S-Core 客户端可直接导入 MASQUE 和 Xray 专用 VLESS 链接。
- 修复 TUIC 的默认 ALPN、HY1 和 HY2 跳端口、VMess 传输参数、多地址 TLS 隔离及 Xray 转 sing-box 时的证书丢失。WireGuard 会检查每个对等体的路由和保活间隔。
- 订阅刷新保留未变化节点的编号、选择和测速结果。下载失败或订阅地址已变更时，旧响应无法覆盖现有节点。大批量分享分页显示，超长配置可直接复制。

升级前请备份数据库和证书。启动时会重新生成可恢复的节点链接，保留外部订阅和已发布的域名。请在用户页面检查跳过的账号，补齐原有凭据后再刷新。外部 HTTPS 订阅源需要有效证书，订阅下载上限为 16 MiB。若回退，请恢复升级前的程序、面板资源和数据库副本。

在「订阅与客户端导入」里复制对应格式的地址。普通订阅保留原始分享链接。v2rayN 订阅使用 `?format=v2rayn`，适合希望合并重复链接的用户。sing-box JSON 和 Clash 订阅只列出各自可用的节点。只有 XHTTP、MASQUE 或 VLESS Encryption 的账号请使用支持相应模式的 Xray 客户端。Naive 请使用支持该出站的 sing-box 构建。

## 从 Preview 1–4 升级与迁移

- **桌面端**：此前 Preview 1–4 使用独立的 `1S-UI Desktop Preview` 数据目录（macOS 预览包 ID 为 `com.onesui.desktop.preview`），正式版使用 `1S-UI Desktop`（`com.onesui.desktop`）。两种版本请勿共用正在读写的数据库；从预览版切回正式版前请先退出所有实例并按需备份配置。
- **Android**：此前 Preview 1–4 使用调试签名和独立包名 `com.onesui.monitor.preview`，与正式版（`com.onesui.monitor`）互不覆盖且数据不自动合并；本次四平台正式发布暂不含 `v1.9.1` APK，请暂继续使用 [v1.9.0 原发布证书签名正式版](https://github.com/Hhz0823/1s-ui/releases/download/v1.9.0/1s-ui-monitor-android.apk)，待 `v1.9.1` 正式签名补发后再升级。
- **Android 远程地址与 HTTP 兼容（自 Preview 2 起）**：可直接粘贴 `/app/settings`、登录页或首次设置页地址，反向代理前缀会保留。已有远程 HTTP 绑定在确认前暂停刷新，在「设置 → 已绑定的面板」核对 HTTP 地址后可恢复，推荐改用 HTTPS；禁止将监控密钥转发到跳转地址。监控密钥失效或面板失联时，首页会将其从实时汇总中排除，网络恢复后自动刷新。
- **桌面端 SSH 部署与展示（自 Preview 2 起）**：SSH 部署失败后，重试会保留该服务器本次连接的调优和 2096 订阅选项，确认框列出本次操作的实际设置。网络探测未启用时卡片优先展示 SSH 或 Agent 连接状态，趋势图优先选取有数据的指标。自动动效空闲 15 秒后暂停，不影响采样。
- **Linux 与 OpenWrt**：预览版沿用了原面板数据库与配置目录，升级到正式版前请先停止面板并备份数据库、证书、配置与原程序，再使用正式版安装器或离线包升级。

## 1.9.1 核心更新

1. **v2rayN 多协议导入**
   - 修复 MASQUE、HTTP、Hysteria v1、TUIC、VMess（XHTTP / gRPC / mKCP / TLS）、Naive、Shadowsocks 与自签名证书节点的链接导出与客户端解析；
   - 新增原生 `v2rayn://masque/`、`v2rayn://http/`、`v2rayn://outbound/` 导出支持；MASQUE 已在 **Xray 26.11.9 与 26.12.31** 上验证。`sing-box 1.14` 无法加载 MASQUE，试用 1.15 预览版前请确认应用支持对应的端点配置。
   - 面板首次启动时升级旧版链接。配置不完整时先保留原链接，修复配置后可从二维码窗口重试。
2. **统一代理与监控面板 + 桌面端绑定修复**：
   - 前后端移除「运行角色」切换限制，面板默认即为统一的「代理与监控面板」，开箱即用服务器面板、代理节点、服务器监控与 SD-WAN；首次设置精简为单步创建管理员；
   - 桌面支持绑定码和手工输入主控地址。远程地址默认使用 HTTPS；远程 HTTP 需填写完整协议并确认明文风险，旧版 HTTP 记录需要重新绑定；远程 HTTP 无法发送调优授权码。
   - 标准 VPS 部署默认隐藏并禁用本机客户端代理，网页按服务端能力显示功能；桌面端「本机代理」与 OpenWrt Lite 软路由透明代理保持完整可用。
3. **全新 1.9.1 科幻磨砂玻璃视觉与订阅导入中心**：
   - 升级「订阅与客户端导入」中心（支持按全部 / v2rayN 专用 / 通用链接筛选、一键复制全部链接、公网 HTTP 面板兼容剪贴板、MASQUE 内核提示与一键刷新链接）；
   - 「服务器面板」顶部新增实时主机状态条（脉冲状态灯、版本号、主机名、一键复制 IPv4/IPv6、三引擎在线指示、BBR 拥塞算法与运行时长）；
   - 登录页与首次设置页加入响应式星空粒子连线场与磨砂玻璃卡片，支持一键暂停动效与系统减弱动态效果偏好。
4. **桌面主控增强与并发稳定**：
   - 桌面端内置 **SSH 一键部署**（面板 / 双内核 / BBR）与 **AI MCP 服务**（支持 Claude Desktop、Claude Code、Cursor、Codex、Antigravity、Windsurf 一键配置），详见 [桌面端说明](desktop.md)；
   - Mac 主控新增「服务器监控 → 资源采集」独立筛选；更换主 IP 或实例后自动清理旧本地历史与授权；VPS 代理监控新增更换目标清理与并发回写保护。
5. **OpenWrt LuCI 一级入口与默认订阅监听**：
   - 在带标准 LuCI 菜单的路由器左侧 Dashboard 下方新增一级 **1S-UI** 入口（`admin/onesui`），点击后在内容区嵌入打开同机面板并保留侧边栏，提供「刷新」与「另开面板」；需独立登录 1S-UI，不传递登录令牌、不读取服务环境、无需新增 RPC 权限。
   - HTTP LuCI 可直接同机嵌入；HTTPS LuCI 因原生面板使用 HTTP，会提示混合内容限制，由用户在可信网络下手动另开 HTTP 面板。
   - 菜单仅在前端文件与运行中服务发布端口同时存在时显示，`--no-web` 安装（同时停用既有前端而不删除）或停止服务后不显示该入口，升级或启停后刷新 LuCI 生效。
   - 全新安装首次启动尚无 `/etc/s-ui/db/s-ui.db` 且未预设时，init 自动写入 `SUI_SUB_LISTEN=127.0.0.1` 至 `/etc/s-ui/env`，订阅（2096）默认仅本机回环访问；已有数据库升级（无覆盖项）保持原有保存的订阅地址不变。如需开放局域网订阅，请将 `SUI_SUB_LISTEN` 改为路由器具体局域网 IP 后重启 `/etc/init.d/s-ui-lite`（面板首次启动如需绑定局域网地址可预设 `SUI_API_LISTEN`），详见 [OpenWrt 说明](openwrt-lite.md)。

## 选择安装包

| 设备 / 资产 | 四平台离线包（`1s-ui-1.9.1-offline-no-android.zip`）或 Release 位置 | 安装前核对 |
| --- | --- | --- |
| Linux | `Linux/1s-ui-linux-<架构>.run`（另提供 Release 单文件 `.tar.gz`/`.tar.xz`） | `x86_64` 选 `amd64`，`aarch64` 选 `arm64`。另有 `386`、`armv5`、`armv6`、`armv7`（含 `cortex_a9-neon`）、`s390x`；`Agent/` 另含 7 架构独立 Agent 与只读监控 Agent |
| OpenWrt | `OpenWrt/` | 11 个架构的 `s-ui-lite_1.9.1-1_<架构>.ipk`（gzip tar 外层）与 `s-ui-openwrt-<架构>.tar.gz`，仅运行 sing-box，保留完整局域网透明代理；含 LuCI 一级 `1S-UI` 入口（`admin/onesui`，`--no-web` 不显示，新装订阅默认回环且老库不变） |
| macOS | `Desktop/1s-ui-desktop-1.9.1-macos-arm64.zip` | macOS 13 及以上，仅适用于 Apple 芯片（arm64）。应用 ID 为 `com.onesui.desktop`，使用本地临时签名，未经 Apple 公证；Intel Mac 请保留 `v1.9.0` |
| Windows | `Desktop/1s-ui-desktop-1.9.1-windows-x64.zip` | 完整解压后启动 `1S-UI.exe`。程序未签名，兼容启动使用 `1S-UI-Edge.cmd` |
| 源码与校验 | Release 单列 `1s-ui-1.9.1-source.zip` 与 `SHA256SUMS` | 四平台离线包不含源码与 Android；单文件下载请按 `SHA256SUMS` 校验 |
| Android（v1.9.0 原签名） | [v1.9.0/1s-ui-monitor-android.apk](https://github.com/Hhz0823/1s-ui/releases/download/v1.9.0/1s-ui-monitor-android.apk) | 本次四平台发布不含 `v1.9.1` APK；当前请暂用 `v1.9.0` 原发布证书签名正式版，`v1.9.1` 将于原证书签名完成后另行补发 |

## 校验与升级

在四平台离线包（`1s-ui-1.9.1-offline-no-android.zip`）解压根目录可运行 `shasum -a 256 -c SHA256SUMS`（Linux 可用 `sha256sum -c SHA256SUMS`）核对包内全部文件摘要；单独下载 Release 文件时请核对同页 `SHA256SUMS`。更多离线部署与回滚细节见 [部署手册](deployment.md)。

Linux 升级前请先备份 `/usr/local/s-ui/db`、自定义证书与原配置。使用单文件安装器检查并升级：

```bash
uname -m
bash ./1s-ui-linux-amd64.run --verify
sudo bash ./1s-ui-linux-amd64.run --offline --check --manager
sudo bash ./1s-ui-linux-amd64.run --offline --manager
```

OpenWrt 的离线安装需保留同目录的前端、校验清单与版本文件。在路由器上进入 `OpenWrt` 目录，先运行 `sh install-openwrt.sh --bundle . --check`。确认架构与校验结果再去掉 `--check`（加 `--no-web` 跳过网页界面且不显示 LuCI `1S-UI` 入口；若使用带前端安装，升级或启停后刷新 LuCI 即可在 Dashboard 下方看到 `1S-UI` 一级入口，HTTPS LuCI 需手动另开 HTTP 面板；新装订阅默认 `127.0.0.1` 回环，老库升级保持原有设置）。

首次升级时，面板按原有公网地址更新链接，保留凭据和外部订阅。成功后重启不再重复迁移。二维码窗口只刷新该用户，用户管理中的全量刷新会先确认。生成失败时保留仍有关联的旧链接，并提示未能完整刷新的用户 ID。

回退前请先停止面板，再成套恢复升级前备份的旧版程序、前端、数据库及证书，并保留回退前的数据副本以便核对差异。
