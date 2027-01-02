# 一键创建节点与客户端兼容性

在 1.9.1 中从 **入站管理 → 快速添加** 打开「一键添加节点」。选好协议后核对内核、名称和端口，默认创建 1 条，最多 100 条。需要改变传输方式或其他参数时再展开 **进阶配置**。主控在 **服务器监控 → 服务器详情 → 管理入站** 里为子服务器创建节点时，用的是同一套表单。

## 从协议表创建

进入[网络中心 → 双内核](network-center.md)，按协议或用途搜索。表格显示本机配置数量和实际可选内核。8 种双核通用协议为 Mixed、SOCKS、HTTP、Shadowsocks、VMess、Trojan、VLESS 和 Hysteria 2。协议相同也可能需要不同的传输参数。

- 快速创建共 14 种。sing-box 另有 TUIC、Naive、AnyTLS、Direct，Xray 另有 MASQUE、Dokodemo-door。Direct 与 Dokodemo-door 用于转发，不生成用户链接。
- 「手动添加」可配置 sing-box 的 Hysteria v1、ShadowTLS、TUN、Redirect、TProxy，以及 Xray 的 WireGuard。请先核对设备权限、对端或系统转发规则。
- 已有节点切换内核前请检查提示。无法无损转换的传输、限速、流量、IP 限额和特殊字段会阻止切换。若 Mixed 与 SOCKS 分别改过密码，请在用户配置中统一两者后再切换。切换可能断开已建立的连接。
- 通过 CF 反代创建时请使用专用域名。普通节点的 TLS、REALITY、QUIC 或原始 TCP 配置不能直接套用 WebSocket 模板。

## 选择订阅格式

- 普通地址保留通用和原生两种链接。选择 v2rayN 地址（`?format=v2rayn`）可将同一账号、地址、端口和名称的配套链接合并，优先保留带证书的原生格式。
- `?format=json` 提供 sing-box 配置，`?format=clash` 提供适用于 mihomo 的 YAML。两种格式都会省略当前无法转换的节点，只有不兼容节点时会返回原因。
- XHTTP、MASQUE 和 VLESS Encryption 可导入内置 1S-Core 的桌面客户端。v2rayN 使用 MASQUE 时建议选择 Xray 26.11.9 或更新版本。sing-box 1.14 无法加载 [MASQUE 端点](https://sing-box.sagernet.org/en/docs/configuration/endpoint/masque-client/)。
- 端口旁会显示实际监听的 TCP 或 UDP。TUIC 默认使用 `h3`，自定义 ALPN 时服务端和客户端需一致。手动设置接管系统路由的入站前，请确认部署环境具备所需权限。

## VLESS 模式与客户端兼容性

VLESS 默认 **REALITY + Vision**。在「进阶配置」中选择 Xray 专属模式时，入站自动改用可用的 Xray-core。TLS + XHTTP / HTTP/3 还需要可用的 UDP 路径和兼容客户端。

| 模式 | 内核 | v2rayN | v2rayNG | 小火箭（Shadowrocket） | Anywhere | PassWall / PassWall 2 |
| --- | --- | --- | --- | --- | --- | --- |
| REALITY + Vision（默认，推荐） | sing-box / Xray-core | ✅ | ✅ | ✅ | ✅ | ✅ |
| REALITY + XHTTP | Xray-core | ✅ | ✅ | ✅ | ✅ | ✅ |
| REALITY + XHTTP + Vision（含 VLESS Encryption） | Xray-core | ✅ | ✅ | 未确认 | iOS 26+ | ✅ |
| VLESS Encryption + Vision | Xray-core | ✅ | ✅ | 未确认 | iOS 26+ | ✅ 订阅导入；在节点页粘贴链接会丢失 flow，需手动选 `xtls-rprx-vision` |
| VLESS Encryption + XHTTP | Xray-core | ✅ | ✅ | 未确认 | iOS 26+ | ✅ |
| TLS + 自签名证书 | sing-box / Xray-core | ✅ | ✅ | ✅ | 需先在 Trusted Certificates 添加链接中的 `pcs` 指纹 | ✅ |
| NaiveProxy（HTTPS / HTTP/2） | sing-box | ✅（分享链接，已用 v2rayN 所用的 sing-box 实测） | ❌ 客户端未实现 | 手动添加：NaiveProxy 类型，旧版为 HTTPS/HTTP2 并开启 Padding | ❌ 客户端未实现 | 可解析 `naive+https` 链接（未实测） |

- **REALITY**：每批节点生成独立的 x25519 密钥和 Short ID，客户端使用 Chrome 指纹；伪装目标留空时服务器自动探测最快可达的 TLS 1.3 + HTTP/2 网站。自动候选已排除 Xray-core 警告会增加 IP 被封概率的 Apple、iCloud、Microsoft 及 `.cn/.ru/.ir` 网站；REALITY 在 443 端口（未被占用时）最自然。
- **Xray-core 版本**　以网络中心显示的本机版本和目标客户端为准。配置自检只验证服务端能否解析配置。升级前请在测试入口验证目标客户端的 REALITY 握手、证书和实际转发。
- **VLESS Encryption**：抗量子的 `mlkem768x25519plus`（ML-KEM-768 + X25519），不需要 TLS 层，可叠加 XTLS Vision；服务端私钥只保存在面板，链接中只有客户端公钥。
- **XHTTP**：随机路径、`mode=auto`。REALITY + XHTTP 和 VLESS Encryption + XHTTP 不下发 `flow`。
- **REALITY + XHTTP + Vision**：Xray-core 只在 VLESS Encryption 之上允许 XTLS Vision 走 XHTTP（否则报错 “XTLS only supports TLS and REALITY directly”，已用 26.3.27 与 26.9.9 实测），因此该模式同时启用抗量子 VLESS Encryption，链接同时带 `encryption`、`flow=xtls-rprx-vision`、`security=reality` 与 `type=xhttp`。只有这种组合会在 XHTTP 上保留用户的 Vision flow；只开 VLESS Encryption 的 XHTTP 节点仍不下发，老链接不受影响。
- **PassWall / PassWall 2**：订阅导入和在节点页粘贴链接都已按其解析代码逐项校验，并按它生成的 Xray 出站配置实测连通。XHTTP 节点会自动使用 Xray-core；当前 PassWall 生成的配置需要 Xray-core 26.7.11 及以上。

## NaiveProxy

- 一键创建默认使用 HTTPS / HTTP/2（小火箭只支持这一种），QUIC / HTTP/3 仍可选。sing-box 的 Naive 入站只接受带 NaiveProxy Padding 的请求，普通 HTTPS 代理客户端无法连接；v2rayNG 与 Anywhere 请使用 VLESS REALITY 节点。
- **证书**：v2rayN 用 sing-box 的 Naive 出站（Chromium 内核）连接，Chromium 自 2026-03-15 起拒绝有效期超过 200 天的服务器证书（2027-03-15 起 100 天，2029-03-15 起 47 天），即使证书是用户自己信任的也一样（`ERR_CERT_VALIDITY_TOO_LONG`）。因此一键创建的 Naive 节点使用面板私有 CA：分享链接携带并锁定 CA 证书，服务器证书有效期 45 天，面板在到期前 15 天自动续期，客户端无需重新导入。v1.6.3 及更早版本创建的 Naive 节点升级后会自动换成私有 CA，**需要在客户端重新导入一次**。手动选择的 TLS 配置若证书有效期超过 200 天，一键创建会直接提示。

## 下行分离（下载走 CDN）

REALITY + XHTTP、REALITY + XHTTP + Vision 与 VLESS Encryption + XHTTP 可以打开「下行分离」并填写 CDN 域名：上传仍直连服务器 IP，下载经 CDN 回源到本机，适合回程线路差的服务器。

- **域名要求**：在 CDN 开启代理（Cloudflare 橙色云朵）并解析到本服务器 IP；Cloudflare 的 SSL/TLS 模式设为「完全（Full）」；防火墙与云服务器安全组放行 CDN 端口；不要对该域名启用会质询非浏览器客户端的 Bot Fight Mode 或 WAF 规则。CDN 端口默认从 Cloudflare 的 HTTPS 端口 443、2053、2083、2087、2096、8443 中选空闲的，也可手动指定。
- **创建前检查**：面板会在 CDN 端口临时提供一个随机令牌，并经 `https://域名:端口` 取回：域名未开启代理、没有指向本机、端口被防火墙拦截或 SSL 模式不对时直接给出原因，不会创建任何节点。节点地址固定为服务器本身（即使用 CDN 域名打开面板也不会写成 CDN 域名）。
- **实现**：XHTTP 只在同一个 XHTTP 入站内配对上下行，所以该节点在 Xray 中是一个不带安全层的 XHTTP 入站（抽象 Unix 套接字）、节点端口上带 REALITY 的入口，以及 CDN 端口上的 TLS 入口，两个入口都用 VLESS 回落交给同一个 XHTTP 入站。
- **客户端**：分享链接在 XHTTP 的 `extra` 中携带 `downloadSettings`，v2rayN、v2rayNG、PassWall / PassWall 2 与 Anywhere 会按它走 CDN 下载；不支持的客户端（如小火箭）上下行都直连，同样可用。已用真实 Xray-core 在两端、中间模拟 CDN 实测三种模式。

## 其他协议的默认值

- SOCKS / HTTP / Mixed 自动生成用户，不会创建无认证的开放代理，并可生成导入链接。
- Shadowsocks 默认 `2022-blake3-aes-256-gcm`。
- sing-box 的 VMess 使用 WebSocket 传输。
- ShadowTLS 通过「手动添加」配置，需要后置入站和握手目标。v3 可选择「新建独立用户」，或指派至少一个已启用且有对应凭据的用户。全部用户停用时跳过该监听，避免影响其他入站。

## 批量 SOCKS5 自动中转

在有控制权限的主控上进入「入站 → 批量 SOCKS5 自动中转」。需要已启用的中转配置、在线的受管中转、运行中的内核和匹配入口的 TLS 证书。入口使用 VLESS、WebSocket 和 TLS。

1. 粘贴或导入不超过 64 KiB 的 TXT，最多 32 条有效输入行。每行使用 `IP:端口`、`IP:端口:账号:密码` 或 `socks5://账号:密码@IP:端口`，IPv6 用方括号包围。空行和以 `#` 开头的注释行会跳过。
2. 默认通过在线中转检测出口。关闭自动检测可先核对输入。预览、取消和重试不写入节点。对失败项重试时保留已填写的备注与勾选。换掉原中转后，相关记录会重新检测。
3. 按地区、IP、端口、备注或状态筛选。选中与取消仅作用于当前列表。「每个 IP 仅选最快一条」会重新选择整批，按检测延迟取最小值，并列时保留第一条。同一出口的不同账号可以手动分别勾选。
4. 单独填写备注，或对已选行使用前缀与起始编号。留空时使用默认名称。默认从 31000 分配端口，避开已配置的监听端口、跳跃区间及 CDN 端口。最终以服务端校验为准。
5. 核对数量并确认创建。提交可能重载转发配置，宜避开直播时间。先写入所需出口和空入站，再确认落地绑定，最后发放用户链接。发生并发修改或保存结果不确定时先检查现有配置，避免重复提交。

创建成功后可导出 TXT 或离线 HTML 二维码卡片，也可逐条查看、保存 PNG、复制图片和链接。已有入站可从「复制链接」选择启用的用户。剪贴板权限受限时可下载 PNG 或手动复制链接。导出内容含可用节点凭据，应仅交给获授权的使用者。

## 分享链接与订阅

- 分享链接按 v2rayN 与小火箭的解析方式生成：Shadowsocks 使用 SIP002 URL 安全 Base64，SOCKS 使用 `socks://BASE64(用户:密码)@主机:端口`（v2rayN 不识别 `socks5://`），IPv6 地址自动加方括号，备注统一 URL 编码。
- 使用自动生成的自签证书时，链接同时携带证书指纹（`pcs` / `pinSHA256`）和 `allowInsecure=1` / `insecure=1` 兼容标记：支持指纹的客户端仍会校验证书，不支持指纹的客户端（小火箭、v2rayN 内置 sing-box）也能正常连接。使用受信任的 CA 证书时不会添加该标记。
- VLESS 仅在 TLS / REALITY + TCP 传输时下发 `xtls-rprx-vision`，WebSocket / gRPC 节点不会出现 flow 不匹配。
- 订阅附加的流量 / 到期信息写入节点备注，不会拼接在链接末尾导致无法导入。
- 订阅支持 Clash、JSON 和标准 URI 三种格式。sing-box 官方 App（安卓、苹果、Windows、Linux）请求普通订阅链接时，面板按它的 User-Agent 自动返回 sing-box 配置（JSON）；链接里写了 `?format=` 时以它为准。sing-box 配置包含跑在 Xray-core 上、但 sing-box 也能连接的节点（REALITY / TLS 走 TCP、WebSocket、gRPC 等）；sing-box 不支持 XHTTP 和 VLESS Encryption，这两类节点不会出现在 sing-box 配置里，用户只有这类节点时，订阅会返回一段说明。

## 出站导入

出站可以直接粘贴 SOCKS5 / SOCKS4、HTTP(S)、VMess、VLESS、Trojan、Shadowsocks、Hysteria2、TUIC、AnyTLS 和 Naive 链接。Hysteria2 支持 `主机:443,20000-30000` 端口跳跃和 `user:pass` 认证，并去掉 sing-box 不支持的 `fastopen` 与证书指纹字段，导入后可直接保存运行。

## 测试

在 backend 目录设置 XRAY_TEST_BINARY、SINGBOX_TEST_BINARY 和 HYSTERIA_TEST_BINARY 为本机可执行文件的绝对路径。使用正式构建所用的 Go 标签执行下列测试。缺少对应内核会跳过相关用例。

```sh
go test -count=1 -timeout=8m -tags 'with_quic,with_grpc,with_utls,with_acme,with_gvisor,badlinkname,tfogo_checklinkname0,with_tailscale,with_naive_outbound' ./core ./service ./sub ./util
```

v1.8.9 在内置 sing-box 1.14.11 与 Xray 26.11.9 上同时启动了 22 种快速创建组合。另用本地客户端从分享链接验证实际转发，包括 12 种双内核反代组合。6 种 VLESS 变体有专门的 Xray 测试。26.7.11 的 MASQUE 配置未通过该二进制的解析检查，面板会在保存前拦截。测试使用回环地址，不代表公网线路、每个移动客户端或全部参数组合都已实测。
