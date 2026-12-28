# 在 1S-UI 中使用 Tsubasa

1S-UI 1.8.9 和内置的 1S-Core 0.1.0 支持 Tsubasa。已有 `tsubasa://` 分享链接的用户只需要客户端。自建服务端时才需要配置 Linux 和 TUN。

## 安装所需组件

| 用途 | 上游命令行程序 | 建议放置位置 |
| --- | --- | --- |
| Linux 主面板托管服务端 | [tsubasa-tun](https://github.com/AFK-in-RL/tsubasa/releases/tag/v313.05) | `/usr/local/s-ui/bin/tsubasa-tun` |
| Linux 面板客户端或出站 | [yamabiko](https://github.com/AFK-in-RL/yamabiko/releases/tag/v313.05) | `/usr/local/s-ui/bin/yamabiko` |
| Windows 本机代理 | `yamabiko.exe` | 与 `1S-UI.exe` 同目录，或 `%AppData%\1S-UI Desktop` |
| macOS 本机代理 | `yamabiko` | `~/Library/Application Support/1S-UI Desktop/yamabiko` |
| 独立 1S-Core | `yamabiko` 或 `yamabiko.exe` | 放在 `1s-core` 所在目录 |

上游两个项目各自采用 PolyForm Noncommercial 1.0.0，使用前请阅读 [Tsubasa 许可](https://github.com/AFK-in-RL/tsubasa/blob/v313.05/LICENSE)和 [Yamabiko 许可](https://github.com/AFK-in-RL/yamabiko/blob/v313.05/LICENSE)。安装包不含这两个程序。兼容测试使用两个项目的 v313.05 源码构建。

按系统和处理器选择官方命令行程序，核对来源和校验值。文件名须与上表一致，Windows 请选择 `yamabiko.exe`。Linux 和 macOS 需有执行权限。主面板和独立内核也会检查绝对路径 `SUI_BIN_FOLDER`、程序目录下的 `bin`、程序目录及常用系统安装目录。请确保只有可信账户可以修改这些目录。

## 已有分享链接

1. 网页进入「客户端代理」，桌面程序进入「本机代理」。粘贴完整分享链接，也可添加包含这种链接的订阅。支持多行、Base64 和带 `type: tsubasa`、`link` 的出站列表。
2. 手动选中节点，开启本机 HTTP / SOCKS5 混合端口，随后执行测速。若提示缺少 Yamabiko，按上表放好程序并刷新。自动选优跳过这类节点，避免批量启动外部程序。
3. 上游进程在首次连接或测速时启动，使用随机回环端口。切换节点或停止代理时释放。客户端代理使用混合端口，不能与该客户端的透明 TUN 模式同时开启。

## 用作路由出站

打开「出站管理 → 添加」，选 Tsubasa 粘贴链接，也可以通过「外部链接」导入。保存后到「路由工作台」选择该标签。出站编辑器不会回填已保存的链接，留空可以只改名。共用出站需要同时运行内置 Xray 与 sing-box，Xray 通过 1S-Core 的共享出站转发。该出站不提供 SD-WAN 链式拨号。

独立完整版可把下面的对象加入 `sing_box.outbounds`，或加入独立的 sing-box 格式配置的 `outbounds`。请将占位值整体替换为真实链接。该类型依赖 1S-Core 扩展。

```json
{
  "type": "tsubasa",
  "tag": "office",
  "link": "tsubasa://REPLACE_WITH_YOUR_LINK"
}
```

使用 `1s-core check -c config.json` 校验格式。校验不会创建端口或启动 Yamabiko。运行时需要可以解析服务端域名，并能连接目标 UDP 端口。

## 管理服务端

1. 用管理员账户打开「网络中心 → Tsubasa」。仅监控模式不提供此功能。填入客户端可访问的 IP 或域名，选择监听范围。默认仅监听回环地址。远程接入需选择实际地址族的外部监听并按需放行 UDP。
2. 选择起始端口和 1 到 64 个连续端口。填写不与现有网络冲突的私有 IPv4 隧道地址，前缀支持 /16 到 /30。默认 `10.9.0.1/24`。共享带宽填 0 表示不在此处限速。保存后添加设备，每台设备有独立地址和密码。
3. 选择「分享」复制链接、显示二维码或下载 `yamabiko.toml`。链接使用首个监听端口。导出服务端配置时将 `exit.toml` 和 `peers.toml` 放在同一私有目录，从该目录运行 `tsubasa-tun -config exit.toml -check`。停用的设备不进入导出文件。
4. 托管启动需要 Linux、`/dev/net/tun` 和网络管理权限。启动前检查端口和现有路由。默认开启 Streams，网关模式关闭。开启网关后，上游程序会修改主机转发、NAT 和防火墙规则，请先核实需求。已手动启动同一服务时请避免重复托管。
5. 启动成功后面板会记住启动状态。仅监控模式或跳过内核启动的安全模式下不会按常规自动恢复。停服会断开当前连接。修改设备、轮换密码或更换网段前先停服。轮换后需重新分享，独立部署的服务端还需同步配置并重启。

## 兼容范围与保密

本版对接单服务器 UDP 传输的代理模式，可承载 TCP 与 UDP。支持 IPv4 隧道、域名和 IPv4 或 IPv6 服务器地址、FEC 与 HARQ。需要 FakeTCP、多跳或其他专用选项时，请使用上游客户端。面板会拒绝不能正确执行的链接参数。自定义关闭 FEC 或 HARQ 的链接包含 1S-UI 参数，跨客户端使用时优先导出 TOML。

请使用 HTTPS 或本机回环管理密钥。二维码、链接、配置文件、数据库与备份都可能含有凭据。只分享给对应设备，避免放入截图、工单、日志或公开仓库。导出的客户端配置默认监听 `127.0.0.1:10818`，与桌面端自动管理的内部端口独立。
