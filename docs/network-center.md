# 网络中心

从「运维设置 → 网络中心」或移动端「更多」打开。按 ⌘ K 或 Ctrl K 也能直接搜索双内核、CF 反代、CF 优选和服务器调优。新安装的面板默认关闭内网广播、CF 优选、自动调优和两项限流。

## 双内核

同时查看 sing-box 和 Xray-core 的状态、版本、配置数量与原生配置校验结果。点击刷新会重建配置并在本机验证，不会重启内核。检查结果只包含阶段与计数，不输出密钥、证书内容或完整配置。

- 选择「双核通用」查看两边都可配置的 8 类入站。选中的协议和内核会带入[创建窗口](quick-create.md)。表格列出面板的支持范围，具体功能还取决于实际内核、构建选项和系统权限。
- Mixed、MASQUE、Hysteria 2 由当前内置或外置 Xray 解析小型样例。解析失败时不会用显式指定的 Xray 创建该协议。OpenWrt 精简版仍为单内核。
- 迁移前核对端口、凭据、传输和限额。目标内核按需启动时，先确认它已运行。低内存互斥模式下不要强行双开。内置 Xray 直接检查启动返回值。外置 Xray 使用 warning 日志，若 10 秒内未确认或进程提前退出，按启动失败处理。
- 「已通过」表示当前服务端配置可以解析。外部 DNS、证书链、端口可达性、客户端版本及链路速率需要分别验证。

## 1S-Core

融合版显示「1S-Core」配对页。选择普通本机入站、客户端端口和加密传输，创建后保管好单次提供的客户端配置。原入站的账号验证仍然生效。配对只绑定一个入站。可在「传输明细」查看实际会话、收发数据和最近自检。换证会断开已有连接并使原客户端文件失效，暂停状态不变。参见[启动、配对和试压](onecore.md)。

## CF 反代

1. 为每个站点准备独立域名。选择管理面板、正在运行的订阅服务、已保存的节点或「新建节点入口」。独立前端部署使用面板入口端口，不会直接发布后端 API 端口。外置签名订阅由原服务负责。
2. 选择 Nginx、Caddy 或 Cloudflare Tunnel。使用普通代理时，请在 Cloudflare 开启代理并使用 [Full (strict)](https://developers.cloudflare.com/ssl/origin-configuration/ssl-modes/full-strict/)，确认源站证书覆盖该域名，核对[允许的 HTTPS 端口](https://developers.cloudflare.com/fundamentals/reference/network-ports/)。
3. 新建节点支持 VLESS、VMess、Trojan。WebSocket 需要[启用 WebSocket](https://developers.cloudflare.com/network/websockets/)并核对路径。[gRPC](https://developers.cloudflare.com/network/grpc-connections/) 需要开启相应功能，使用 443 和 HTTP/2，回源代理到本机 h2c。面板不为公共 Tunnel 生成 gRPC 节点配置。
4. 点击「创建回源节点」只会在该面板建立回环监听和客户端凭据。代理和节点须能通过同一个回环网络互通。下载的模板只含域名、端口、服务路径与证书或凭据文件路径。Tunnel 填[本地管理的隧道 UUID](https://developers.cloudflare.com/tunnel/features/locally-managed-tunnels/configuration-file/)，不要粘贴令牌。
5. 部署前核对实际证书位置，使用对应工具验证配置。Nginx 运行 `nginx -t`，Caddy 运行 `caddy validate --config Caddyfile`，cloudflared 检查 `cloudflared tunnel ingress validate`。面板不登录 Cloudflare、不改 DNS、不替换已有反代。为管理面板单独设置访问控制，管理与订阅路径应绕过缓存。确认登录、订阅和测试客户端均正常后再切换使用。

已有 CF 节点可从订阅入口列表点击域名重新打开模板，再点「前往 CF 优选」定位对应域名。跳转本身不会启用测量。

## 接入内网机器

1. 在主控和准备接入的 1S-UI 面板上打开「内网发现」，开启开关并保存。
2. 同一私有 IPv4 网段需要允许 UDP 组播 `239.255.83.49:38659`。面板每 10 秒公布一次面板端口，接收端根据数据包源地址显示 IP。未收到更新的记录 35 秒后过期。只监听回环地址的面板不会公布端口。
3. 核对设备归属后，点击「发起配对」。在弹窗中确认主控地址能从子机访问，再用生成的一次性连接信息完成绑定。绑定后 Agent 主动连接主控，断线后自动重连。关闭发现不影响已经建立的管理关系。

发现记录仅用于提示，不能证明设备身份。无需提供 SSH 密码，面板不会向发现的地址发送配对密钥。跨网段、容器网络或 Wi-Fi 隔离环境无法收到广播时，沿用「服务器监控 → 添加子服务器」。

## CF 优选

- 在「CF 优选」选择已配置的域名与端口并保存，最多 8 组。候选来自面板本地节点链接和 XHTTP 下行 CDN 设置。外部订阅、普通 TCP 和 REALITY 直连地址保持原样。
- 支持本地 VLESS、Trojan、VMess 的 TLS WebSocket 或 gRPC 链接，以及 VLESS 的 XHTTP 下行分离。端口范围沿用项目的 [Cloudflare HTTPS 端口](https://developers.cloudflare.com/fundamentals/reference/network-ports/)。
- 保存后立即测量，之后每 4 分钟刷新。每个域名只使用其 DNS 返回的 Cloudflare 地址，最多测试 4 个 IPv4 地址。若 DNS 混有其他网段则回退。每个地址最多做 3 次请求，至少 2 次通过 HTTPS 证书、HTTP 200 和 CF-Ray 校验才可参与比较。
- 默认「本机测量」反映当前服务器的访问情况。选择「大陆测点」后可勾选 1–3 个出口，包含本机和已通过 WSS 绑定、声明 `network.edge.v1` 的在线受管面板。远程测量需要完整主控。只有 Cloudflare 追踪响应指示 `loc=CN` 的请求才计入大陆模式。机房代码与测点的出口所在地可能不同。面板不保存追踪响应原文或其中的客户端地址。
- 每个测点以自己的 DNS 结果独立测量。只有同时属于主控候选、且获得全部所选测点严格多数有效票的地址可用。按有效测点数优先，再比首字节时间的中位值，偶数个样本取排序后靠右的中间值。离线、非大陆出口或测量失败不会降低多数门槛。
- 分享与订阅保留原始 Host、SNI 和路径。XHTTP 分离模式仅调整下载地址。没有多数、DNS 不合格或结果超过 5 分钟会自动回退到原域名。新结果不会改变已导入的客户端配置。
- 选出的 IP 只反映这些出口的测量。它不保证始终进入某个机房，也不会开通 [Cloudflare 中国网络](https://developers.cloudflare.com/china-network/)。请结合 [Cloudflare 路由说明](https://developers.cloudflare.com/support/troubleshooting/general-troubleshooting/geographic-traffic-routing/) 和实际客户端复测。
- 修改只影响新取出的分享链接和订阅。已导入的客户端需要更新订阅。取消勾选并保存即可恢复。系统不会修改 Cloudflare DNS 记录。

## 服务器调优

需要 Linux、root 权限及可写的 `/proc/sys/net`。远程机器需要完整主控、WSS 和 `network.tuning.v1`。监控专用主控无法提交调优。只安装监控 Agent 的机器不具备该能力。

1. 在「设置 → 网络调优」选择一台服务器，或在「网络中心 → 服务器调优」选择一组状态相同的机器。「按监听推荐」根据已配置的 TCP 和 UDP 入口选择均衡、TCP 优先或 UDP / QUIC。桌面版可先做[线路测试](deployment.md)。
2. 选「BBR 加速」仅调整 TCP 拥塞控制及兼容的默认队列。内核可用算法、当前算法和队列以实际检测为准。预览只读。确认后如有需要会尝试加载本机已有的 `tcp_bbr` 与 `sch_fq` 模块，不安装内核，不自动卸载模块，也不修改启动配置文件。
3. 点「开启 BBR」或「一键调优」，核对目标、方案和展开的参数明细，再点「确认应用」。预览 5 分钟内有效。值已改变或生成了新预览时需重新核对。批量执行按服务器分别保存快照，部分失败时请逐台复查。
4. 默认只修改运行值。「自动维护」在面板启动及之后每 15 分钟核对已批准项目，只重新应用退回初始值的项目。「暂停自动维护」保留当前值和快照。「还原快照」会停止维护，保留管理员后来改成其他值的项目。切换方案前先还原。
5. 本机高级设置也使用同一份快照。快照损坏时会禁止新的写入，请先核对数据库备份。SD-WAN 原有组网调优使用单独的系统持久化配置，有面板快照时该操作会受限。

缓冲区方案在内存低于 1 GiB 时以 8 MiB 为建议值，其余为 16 MiB。已有更高上限、TCP 的最小值和默认值会保留。TCP 拥塞控制主要影响新连接。默认队列变更可能不影响现用队列和虚拟设备。调优影响主机网络栈，请按实际业务复测。详见 [Linux TCP 参数](https://docs.kernel.org/networking/ip-sysctl.html) 和 [默认队列说明](https://docs.kernel.org/admin-guide/sysctl/net.html#default-qdisc)。

## 统一防护

主控远程操作要求完整主控模式、已配对的在线受管面板、`network.guard.v1` 能力及 WSS。单独安装监控 Agent 的服务器不具备防火墙控制能力。先用一台机器验证，再逐步扩大范围。

1. 选择本机或受管服务器，点击「读取当前策略」核对每台机器的现有配置。
2. 设置两项防护。CC 限制面板和订阅入口合计的每来源 IP 请求速率，允许短时突发，超额返回 HTTP 429。直连来源属于 Cloudflare 时读取 [CF-Connecting-IP](https://developers.cloudflare.com/fundamentals/reference/http-headers/#cf-connecting-ip)。使用其他反向代理时，同一代理地址后的请求可能共用限额。
3. UDP Flood 限制指定 UDP 端口的每来源和总包速率。最多 64 个端口，按业务峰值设置。目标机器需要 Linux、`nft` 和 `CAP_NET_ADMIN`。仅操作专用表 `inet sui_guard_v1`，排除回环和连接跟踪识别出的回复方向。限流在主机执行，上游线路拥堵仍需服务商配合处理。
4. 点击「预览策略」。UDP 规则先通过 [nftables](https://netfilter.org/projects/nftables/manpage.html) 的 `nft -c` 检查。全部预览成功后点击「应用到所选服务器」。应用会同时替换两项策略，原有的配置差异请先记录。修改选项或更换服务器后要重新预览。
5. 每台服务器独立保存和执行。部分失败时逐台核对，离线机器不会排队补发。关闭相应开关并重新预览、应用即可撤销。重启会恢复已保存策略。卸载前请先关闭 UDP 防护并应用，以移除专用表。

## SOCKS5 与代理清单

在「代理清单」选择服务器并点击「检查监听端口」。只读取每台机器自己的 TCP 监听信息、进程名和面板配置，不连接未知端口。只返回相关监听和配置，不返回进程参数、代理密码或分享链接。

- **配置与监听匹配** 表示端口、监听地址和代理核心归属相符。Mixed 可兼容 SOCKS 和 HTTP。
- **仅有配置** 表示该机没有找到相符监听，可能是内核未运行或进程权限不足。
- **疑似代理进程** 表示识别到了常见代理程序。一个进程可能承载多个协议，需核实实际配置。

该清单不能确认任意程序使用的具体协议，也不能证明端口对公网开放。要验证已导入节点的实际连通性，请使用「代理监测」。
