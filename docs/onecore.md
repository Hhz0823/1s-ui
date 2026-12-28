# 1S-UI 内置的 1S-Core 0.1.0

1S-UI v1.8.9 同步了 [1S-Core v0.1.0](https://github.com/Hhz0823/1s-core/releases/tag/v0.1.0) 的双引擎配置检查、VPN 文件校验和 1S-Link 传输代码，保留面板的出站监控与动态端口重试。独立的命令行程序单独发行。升级前先备份面板数据库、证书和启动参数。保留能恢复的旧版程序和网页。

| 用途 | 选择 |
| --- | --- |
| 管理入站、出站、路由和配对 | 1S-UI 1.8.9 融合版 Linux 安装包，已内置两个引擎和 1S-Link |
| 直接运行双引擎或单个原生配置 | `1s-core`，也可以作为配对任意一端 |
| 设备只负责加密传输或接入面板 | `1s-link`，省去两个代理引擎和面板，支持配对、传输、试压和回环测试 |

完整版本新增 [Tsubasa 出站](tsubasa.md)。在运行内核的设备安装 Yamabiko 命令行程序。Xray 可通过共享出站使用同一个连接。轻量版 1S-Link 不包含此功能。

Linux 的七种目标架构都内置双引擎。Naive 出站仅随 amd64、arm64、armv7 和 386 包提供。ARMv6 包停用需要 ARMv7 指令的预编译组件。OpenWrt Lite 采用 sing-box 精简配置。

## 双向跨内核路由

1. 在「网络中心 → 双内核」确认 sing-box 与内置 Xray 都在运行。协议表会按已安装版本与编译选项标识可用组合。
2. 从「网络中心 → 1S-Core」选择转发方向。Xray 入站可使用面板里的 sing-box 代理出站、手动组和优选组。普通 SOCKS5 和 HTTP 保留 Xray 的直接处理路径。HTTP 仅限 TCP。
3. 反向使用时，在「出站管理」选择「Xray 原生出站」。粘贴 Xray `outbounds` 数组中的一个对象。面板按本地 ID 分配内部标签，保留协议的 `settings`、`streamSettings`、`mux` 等参数。可先填入 VLESS + XHTTP、Trojan 或 SOCKS5 的示例，再换成自己的合法节点参数。原生配置可能含有凭据，请只在受信任设备上编辑。
4. 在「路由工作台」按入站所属内核添加分流。跨内核转发不额外开放端口。规则未命中时仍按原内核的默认路由处理。指定出站不可用时，这条转发会失败。对必须经代理的入口，可在末尾加拒绝规则覆盖未命中流量。

面板原生代理对象支持 SOCKS、HTTP、VLESS、VMess、Trojan、Shadowsocks、Hysteria、MASQUE、WireGuard。配置需通过当前 Xray 的校验。面板不接收整份 Xray 实例配置、嵌套桥接、`proxySettings` 或 `dialerProxy` 引用。切换到外置模式或旧版本前，先迁移原生 Xray 出站和共享路由。内存不足而启用互斥运行的节点不提供共享出站。

## 监控中转与落地

- 同步更新主控网页与后端、子服务器上的面板和 Agent。只更新主控时，旧节点仍可显示服务器及已有的监测路径。子服务器需要能读取本机面板的控制套接字。
- 在「服务器监控」点击地球上的线路、某台服务器的线路数量或「展开线路地图」。可按中转、协议、落地区域、活跃或待定位筛选。箭头指向落地。点列表条目可聚焦，平面地图可看全部经度。
- 实线代表采样时有路由会话，虚线代表配置或组成员，点线代表独立的代理检测。连接数不是吞吐量或端到端可用性。中转离线或快照过期时不显示活跃连接。多个出站落在同一地区时，地图合并同向连线，列表保留每个编号。
- 子服务器复用本机面板的 30 秒缓存，随心跳提交摘要。摘要不含出站地址、原标签、认证数据或目标用户信息。每台最多 256 个出站，活跃项优先。主面板打开地图不会自动发起网络探测。
- 位置取地区中心点。公网数字地址使用 [DB-IP IP to Country Lite](https://db-ip.com/db/download/ip-to-country-lite) 的 2026 年 12 月离线数据，已转换为二进制范围表，遵循 [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)。IP 估算反映服务器地址所在地区，可能与实际出口不同。域名和内网地址可以在完整主控上手动标注。备注按子服务器、出站编号和协议保存，清空后恢复自动定位。OpenWrt Lite 不嵌入地区库。

## 选择 IP 检测点

「代理与节点监测 → 添加监测」支持选择检测点或填写自定义 HTTP(S) 地址。默认 Cloudflare Trace 保持不变。出站管理、客户端代理的出口检测和 SOCKS5 批量预览也提供以下选项。

| 服务 | 检测地址 |
| --- | --- |
| IP.SB 自动 | `https://api.ip.sb/geoip` |
| IP.SB IPv4 | `https://api-ipv4.ip.sb/geoip` |
| IP.SB IPv6 | `https://api-ipv6.ip.sb/geoip` |
| ipapi.is | `https://api.ipapi.is` |
| InternetData | `https://api.internetdata.io/myip` |

每次只请求选中的检测点，不会自动改用另一家服务。检测服务能看到请求的出口 IP。IPv4、IPv6 专用点需要出口具备相应地址族的连通性。第三方服务可能限流，尤其是定时监测或多个节点共享出口时。具体见 [IP.SB](https://ip.sb/api/)、[ipapi.is](https://ipapi.is/developers.html) 和 [InternetData](https://docs.internetdata.io/api/lookup/lookupMyIp)。自定义 URL 保留原有可达性和延迟检测，任意网页不作 IP 证据。

## 从 preview.1 或 preview.2 升级

升级前请保存旧版程序及数据库。新主控为服务器记录增加一个可选的落地标注字段。preview.2 与 preview.3 使用相同的 1S-Link 配对协议。

保留原来的数据库与客户端文件。固定 TLS、QUIC 和 WSS 模式兼容 preview.1，可先升级任意一端。两端都升级到 preview.2 或更新版本后，再使用配对自检、自动传输和换证。回退前将自动模式换成固定传输，使用重新签发的文件。旧数据库备份也包含旧的配对身份，恢复备份可能使已撤销的设备重新获得访问权限。

## 先测自己的数据

在解压目录运行。Windows PowerShell 把 `./1s-link` 改成 `.\1s-link.exe`。只有完整版时也可以用 `./1s-core` 执行这组命令。

```sh
./1s-link version
./1s-link estimate -file sample.log -mib 4 -mbps 10
./1s-link bench -source-mbps 100 -mbps 10 -mib 4
./1s-link bench -sample alternating -source-mbps 100 -mbps 10 -mib 4
```

将 `sample.log` 换成本地文件。`estimate` 只在内存试压文件开头，默认 4 MiB，最多 32 MiB。`plain` 是原始字节，`framed` 含帧头与可选对齐填充。每种模式的理论上限忽略外层传输、源端限速和 CPU 成本。该命令不监听端口，不上传内容。

`bench` 用合成日志、混合数据和随机字节比较关闭和自动压缩。实际建立本机双向 TLS 连接，分别限制源端数据和下行密文速度，核对接收内容。`delivered_mbps` 按还原后的字节计算。`first_byte_ms` 包含建连和首批传输。公网时延、链路丢包和设备解压能力会改变结果。使用 `-sample alternating` 单独测试按 32 KiB 交替出现的随机数据与日志，也可以选择 `log`、`mixed` 或 `random`。加 `-compression s2` 或 `-compression zstd` 可与关闭压缩对照。

10 Mbps 链路要持续交付接近 100 Mbps 的原始数据，需要实际压缩约 10 倍并留出传输开销。物理带宽保持不变。重复日志和部分表格可能受益，视频、归档文件和已加密连接通常收益很低。不要为压缩关闭应用的 TLS 或原节点的认证。包含秘密与不可信输入的流量请保持压缩关闭，避免通过长度泄露信息。

## 从面板配对

1. 使用 1S-UI 融合版和配套网页。进入「网络中心 → 双内核」核对版本，按需启动目标入站。内置模式在同一进程运行 [sing-box v1.14.11](https://github.com/SagerNet/sing-box/tree/v1.14.11) 和 [Xray-core v26.11.9](https://github.com/XTLS/Xray-core/releases/tag/v26.11.9)。两套原生规则分别保存。
2. 经 HTTPS 或本机回环打开「网络中心 → 1S-Core」。选择已运行的普通本机入站。建议原入站只监听回环并保留账号验证。配对不会自动关闭入站原有的公网监听。独立 Hysteria 2、跳端口、限制客户端 IP 数量和部分特殊入站无法配对。
3. 选择应用 TCP 或 UDP，再选外层传输。默认仅本机可连。跨设备需要指定可达域名或 IP、选择对应接口并确认允许对外监听。只向需要的设备放行配对端口。TLS 和 WSS 使用 TCP，QUIC 使用 UDP。选择自动传输时需同时放行同一端口的 TCP 和 UDP。
4. 点击「创建并下载客户端配置」。将收到的 JSON 私下交给配对设备，使用页面给出的文件名。文件包含客户端私钥。Unix 上设置为仅当前用户可读写，Windows 限制文件访问权限。关闭确认页后面板不能补发。服务端私钥保存在面板数据库内，请保护数据库及备份。
5. 先用 `./1s-link check -c client.json` 检查文件，再用 `./1s-link probe -c client.json` 自检。成功后执行 `./1s-link run -c client.json -stats 30s`。请将文件名换成实际值。应用只把连接地址改为客户端本地端口，保留原协议、验证、域名和证书检查。服务端原入站看到回环来源，客户端本机其他进程也可能访问该端口。
6. 查看「配对链路」的收发、节省、错误与丢弃。节省率按双向帧统计，未扣除外层网络开销。暂停会断开现有连接。移除可撤销该配对。每个入口限一组，最多 64 组。证书有效期一年，到期会断开连接并释放配对端口。可在「编辑并换证」调整传输、地址、压缩、填充与并发上限。操作会撤销旧客户端并断开原连接，即使只改一个选项也要分发新文件。暂停状态会保留。相同端口换证时会短暂释放监听，失败后尝试恢复旧配对。

## 读取链路状态

- `probe` 只接受单条客户端配置，验证双向认证和传输，不占用客户端端口，不向原应用发送数据。`carrier` 为此次实际传输，`elapsed_ms` 含握手及确认耗时，`fallback` 说明本次自检是否回退。它不证明入站账号、出站路由及目标服务可用。
- 在「传输明细」核对服务端实际会话、入口状态、最近传输和自检。色条显示数据块数量比例。原始字节与分帧字节包含不同内容，分帧字节包括帧头和可选填充，节省率可能为负。所有计数以本次监听为周期。
- 客户端和服务端均可使用 `-stats 30s`。`rx`、`tx` 分别代表本端接收和发送。`raw`、`s2`、`zstd` 记录块数。`padding` 为累计填充字节。`tls`、`quic`、`wss` 记录已进入转发的会话数，客户端 `fallbacks` 计入冷却期内走 TLS 的连接。
- 旧版未保存的跨设备连接地址或客户端端口需在首次换证时核对。配对过期、客户端文件遗失或疑似泄露时可直接换证。不要把客户端配置发到工单、公开频道或截图中。

## 直接运行双引擎

完整版解压目录附带 `onecore.example.json`。示例仅监听回环，没有账号，请在可信单用户环境试用。31515 是 sing-box Mixed 入口，调用 Xray 的 `xr-native` 出站。31516 是 Xray SOCKS 入口，调用 sing-box 的 `sb-native` 出站。样例的两个原生出口均为直连，便于在本地回环测试。跨内核标签不依赖监听端口。

```sh
./1s-core version
./1s-core check -c onecore.example.json
./1s-core run -c onecore.example.json
```

顶层 `version` 固定为 1，`sing_box`、`xray` 与 `links` 至少配置一项。`run` 和 `check` 可从入站、出站及路由语法识别常见原生 JSON。也支持 `run -config config.json -test`、`-format json` 和从标准输入读取 `-c -` 或 `-c stdin:`。仅有日志或 DNS 等共用字段时，请显式指定格式。单独运行已有 JSON 时，使用 `./1s-core run -format sing-box -c config.json` 或 `./1s-core run -format xray -c config.json`。只加载可信配置，保留所需证书及数据文件。`check` 解析配置，不占端口，不证明远端可达。启动失败会回收已启动的组件。按 Ctrl+C 退出。

跨内核引用只在完整 1S-Core 中解释。sing-box 侧使用 `{"type":"xray","tag":"via-xray","outbound":"xr-native"}`，Xray 侧使用 `{"protocol":"sing-box","tag":"via-sing","settings":{"outbound":"sb-native"}}`。两者分别引用对方的原生出站。普通单核 JSON 继续使用原有语法。请核实编译选项与平台权限，进程级故障可能同时影响两个内核。

## 无面板的固定目标转发

下面用同机的 TCP 服务测试。先让已有测试服务监听 `127.0.0.1:8080`。在新目录生成一对配置，在第一个终端启动服务端，然后在第二个终端自检并启动客户端。应用连接 `127.0.0.1:9090`。选择其他空闲端口时同步更新 `-server` 和 `-peer`。

```sh
./1s-link pair -out demo-pair -server 127.0.0.1:9443 -peer 127.0.0.1:9443 -target 127.0.0.1:8080 -client 127.0.0.1:9090 -network tcp -carrier auto -compression auto
./1s-link run -c demo-pair/server.json -stats 30s
./1s-link probe -c demo-pair/client.json
./1s-link run -c demo-pair/client.json -stats 30s
```

跨设备使用时，`-server` 是服务端实际监听的 IP 与端口，`-peer` 是客户端能到达的地址，`-target` 是服务端访问的固定应用地址。服务端只保留 `server.json`，接收设备只使用 `client.json`。客户端仅可监听回环。每对配置独立签发证书，不输出签发私钥。任一文件泄露时停止原服务，重新配对。

| 选项 | 作用 |
| --- | --- |
| `-network tcp` 或 `udp` | 传递 TCP 字节流或逐个 UDP 数据报。每个 UDP 来源独立，单报文至多 65,507 字节，系统上限可能更小。可靠流在丢包时可能延迟后续报文。只作用于指定端口，不接管全机流量。 |
| `-carrier auto` | 在同号 UDP 和 TCP 端口监听。每个新会话优先尝试 QUIC，留出 1.5 秒握手及确认时间。网络不可达或超时可回退到双向 TLS，30 秒冷却后再试 QUIC。认证错误和协议错误不触发重试。开始转发后不做流量重放，已中断的会话需应用重新连接。 |
| `-carrier tls`、`quic`、`wss` | 都用 [Go TLS](https://pkg.go.dev/crypto/tls) 的 TLS 1.3 双向认证。QUIC 复用连接。WSS 使用固定 WebSocket 子协议，必须保留端到端证书验证。普通 Cloudflare HTTP 反代终止 TLS 时无法直接承载此配对。 |
| `-compression off`、`auto`、`s2`、`zstd` | 默认关闭。自动模式对小块用 [S2](https://pkg.go.dev/github.com/klauspost/compress/s2)，较大块用 [Zstandard](https://www.rfc-editor.org/rfc/rfc8878.html)。独立分块，小于 128 字节或收益不足的块原样加密。遇到不可压缩的大块时，下一个大块先估算收益，识别到重复数据就恢复压缩。 |
| `-padding 0`、`128`、`512`、`1024`、`4096` | 默认关闭。`-padding-mode bucket` 向上对齐帧长，`random` 随机增加小于所选上限的字节数。填充增加开销，只减弱部分长度特征，不能隐藏连接或消除全部侧信道。 |
| `-max-sessions 64` | 每条链路默认最多 64 个活跃会话。面板支持 1–512，命令行最高 4096。弱设备可调小。超出时拒绝新会话，UDP 队列满时丢包。 |

## 构建与回退

使用项目锁定的 Go 1.27.5 工具链，在源码根目录执行。独立版无需数据库或 C 编译器。Android ARM64 为命令行程序，需要允许执行本地二进制的环境。

```sh
bash scripts/build-onecore.sh linux amd64 full
bash scripts/build-onecore.sh linux arm64 link
(cd backend && go test -race ./onecore/transport)
(cd backend && go test -tags with_onecore,with_quic,with_grpc,with_utls,with_wireguard,badlinkname,tfogo_checklinkname0 -ldflags=-checklinkname=0 ./onecore)
```

独立版在 `dist/onecore` 下生成。面板从完整仓库构建时可用 `SUI_ENGINE=onecore sh build.sh` 加入 `with_onecore` 标签，需原面板的 Node、CGO 与平台编译环境。OpenWrt Lite 继续使用原有精简模式。安装包探测到内置 Xray 后默认跳过外置下载，已有外置程序会保留。`--with-xray` 可单独准备外置程序。

融合面板默认选内置引擎。显式配置 `SUI_XRAY_PATH` 的旧部署保留外置选择。可在面板服务环境设置 `SUI_ENGINE=onecore` 或 `SUI_ENGINE=external` 并重启。切回外置前先确认程序可执行且支持当前配置。独立官方 Hysteria 2 仍单独管理。回退到旧面板前先移除配对，备份现状并成套恢复旧面板、网页及兼容数据库。
