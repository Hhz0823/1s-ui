# 在 1S-UI 使用官方 Hysteria 2

## 选择默认内核

完整面板的「设置 → 内核类型」列出 Mixed、SOCKS、HTTP、Shadowsocks、VMess、Trojan、VLESS 和 Hysteria2。前七种可选 sing-box 和 Xray-core，Hysteria2 还可使用官方内核。选好后点击「保存」。恢复默认内核后也需要保存。

偏好用于本机和受管服务器的新建入站。「添加」和「一键添加节点」都可以临时改选，批量创建时对本批节点生效。若受管服务器未提供首选内核，请核对创建窗口中实际选中的内核。已有节点、固定落地和批量 SOCKS5 转 VLESS 线路保持原配置。

## 创建一个节点

1. 在完整面板进入「订阅入口 → 一键添加节点」，选择 Hysteria2。确认内核框显示「Hysteria 2」。也可以在「系统概况与双内核」点击 HY2 的添加按钮。
2. 填写对外地址可达的服务器所用端口。协议使用 UDP。按需设置 Salamander 密码、上下行带宽和 BBR 配置。快速创建会生成用户和 TLS 证书。批量创建时，每个入站使用独立端口。
3. 保存后在结果框选择节点，扫码或复制分享链接。首次导入请核对地址、端口和证书指纹。管理页面经本机隧道访问时，需要确认分享地址能从客户端访问。
4. 在「系统概况与双内核」检查进程数。子服务器需要同步升级面板和 Agent，安装对应平台的官方二进制。通过加密的管理通道可直接返回本次创建的节点链接。

批量创建中途失败时，已创建的节点会保留。先检查失败端口，再点击「重试剩余」。若已有监听启动失败，可在「系统概况与双内核」查看节点名和原因。修复冲突后，运行中的面板会通过巡检重试。

## 内核分工

| 范围 | 工作方式 |
| --- | --- |
| 常规节点 | sing-box 与 Xray-core 沿用原有的并行管理方式。显式设置的安全启动和精简选项仍有效。 |
| 选择官方 Hysteria 2 的入站 | 完整面板调用官方 hysteria。每个 UDP 监听对应一个进程，使用本机直接出站。每增加一个监听都会增加进程和内存开销。 |
| 已有 HY2 | 保持原 core_type 和原分享方式。升级不会自动改写现有路由。 |
| 固定落地、批量 SOCKS5 转 VLESS、SD-WAN 内部上行 | 继续使用原有的 sing-box 路由和健康检查。官方 HY2 入站不继承 sing-box 分流规则、固定落地、入站 IP 数或月流量上限。用户流量和到期时间仍由面板管理。 |
| OpenWrt Lite | 保留单内核构建。 |

## 安装与检查

v1.8.7 的 Linux 安装器及 Docker 构建使用 [Hysteria 2 v2.14.1](https://github.com/HyNetworks/hysteria/releases/tag/app/v2.14.1)。安装器会校验发布清单及二进制的 SHA-256。Linux 默认路径为 `/usr/local/s-ui/bin/hysteria`，已有可执行文件会保留。可通过 `SUI_HYSTERIA_PATH` 指定绝对路径。仅在不需要此组件时使用 `--no-hy2`，该参数不会删除已安装的内核。自定义二进制应与官方配置格式兼容。

```bash
/usr/local/s-ui/bin/hysteria version
systemctl status s-ui --no-pager
```

面板为每个进程创建私有配置及证书副本，在本机回环地址提供用户认证和读取流量统计。请勿公开这些接口。启动失败时先检查二进制权限、证书和密钥是否匹配、UDP 端口是否已占用。修改入站启动失败时面板会尝试恢复原实例。恢复失败会返回错误，需检查内核状态。

参考 [官方服务端配置](https://v2.hysteria.network/docs/advanced/Full-Server-Config/) 和 [流量统计接口](https://v2.hysteria.network/docs/advanced/Traffic-Stats-API/)。
