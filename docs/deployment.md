# 1S-UI 安装、部署和调优

从完整包的 `Linux` 目录，或[版本发布页](https://github.com/Hhz0823/1s-ui/releases)中对应的版本，选择匹配架构的安装器。先备份现有面板数据库与配置，确认维护窗口后再升级。此包面板内置 1S-Core 0.1.0。服务端、Agent、网页和桌面程序建议使用同一批次。独立发布的 1S-Core 不需要覆盖面板文件。

## 先在桌面端测试

1. 在网页版「设置 → 监控与桌面」创建或使用已有监控密钥，并启用测速。只在需要时放行配置的测速端口，TCP 和 UDP 分开检查。重新生成监控密钥会断开原有设备。
2. macOS 解压后打开 `1S-UI.app`，Windows x64 完整解压后打开 `1S-UI.exe`。用「连接主控」填写绑定码或地址与监控密钥，远端主控默认使用 HTTPS。HTTP 明文连接需明确确认，禁止发送调优授权码。Windows WebView2 无法启动时，双击同目录的 `1S-UI-Edge.cmd`，或在程序目录使用 `.\1S-UI.exe --edge-window`。
3. 从服务器卡片点「测试调优」，或在「线路与调优」选择主控和目标。点「一键测试」记录 6 次 TCP、10 次 UDP 探测的延迟、抖动、丢包和回包数。勾选「实测带宽」才会额外单连接下载 2 秒、上传 2 秒，可能产生较多流量。
4. 点「打开主控授权页」并登录管理员账号，核对服务器后生成授权码。粘贴到桌面端，选择「BBR 加速」或按监听推荐的方案，查看预览，确认后再应用。开启测速权限时，调优后自动复测轻量项目，可与上一次结果对照。带宽需要手动重测。
5. 编号 0 代表主控所在服务器。子服务器须配套安装面板和 Agent，通过 WSS 在线受管，并上报调优能力。独立监控 Agent 只能上报和执行已获准的操作。监控密钥本身不授予调优写入权限。

只读状态使用监控密钥。调优还需要指定目标的临时授权码，同一主控一次保留一份授权，限时 15 分钟。重新签发、撤销、轮换监控密钥或重启主控后原码失效。离开桌面调优页会清除当前输入，使用后请清除剪贴板。不要把绑定码、授权码、密码或一次性链接贴到公开日志。

## 用单文件包安装或更新

在使用 systemd 的 Linux 服务器上运行 `uname -m`，选用匹配的安装器。`x86_64` 选 `amd64`，`aarch64` 选 `arm64`，`i686` 选 `386`，`armv7l`、`armv6l`、`armv5tel` 依次选 `armv7`、`armv6`、`armv5`，`s390x` 同名。下面以 amd64 为例。先校验下载文件与可信来源的校验清单，再执行。内嵌校验用于识别缺失或损坏的载荷。

```bash
grep '  1s-ui-linux-amd64.run$' SHA256SUMS | sha256sum -c -
bash ./1s-ui-linux-amd64.run --verify
bash ./1s-ui-linux-amd64.run --check --manager --offline --skip-core
sudo bash ./1s-ui-linux-amd64.run --manager --offline --skip-core
```

- `--check` 预检资源、安装模式、包校验值及当前 TCP 状态，不安装、不消耗绑定码。`--manager` 安装主控，`--client` 安装客户端，`--skip-core` 仅启动面板。需要启动内核时去掉 `--skip-core`。升级已有实例时保留原启动策略，除非明确指定 `--start-core` 或 `--skip-core`。默认不改网络参数。
- `--offline` 使用内置面板、双内核和网页，跳过公网 IP 查询、外置 HY2、在线依赖及代理安装。预备好 Bash、systemd、curl、tar、xz 和 sha256sum。该选项只约束安装流程，已有服务、订阅和代理的运行配置仍按原设置生效。
- 在线安装时去掉 `--offline`。需要同时纳管子服务器，在「服务器监控 → 添加子服务器」生成一次性地址，选择「本地安装包」，按给出的预检和安装命令操作。`--client --join-prompt` 在终端隐藏读取地址。全新绑定需要能访问主控。
- 只加装监控 Agent，可将 `install-agent.sh`、对应的 `s-ui-agent-linux-*.tar.gz` 和 `SHA256SUMS` 放到同一目录。执行 `bash install-agent.sh --bundle . --check` 后使用 `sudo bash install-agent.sh --bundle . --join-prompt`。先验证连接，成功后切换服务。请勿同时运行两个安装器。
- `--bbr` 在面板健康检查通过后执行一次 BBR 方案。也可用 `--tune adaptive`、`--tune balanced`、`--tune tcp` 或 `--tune quic`。附加 `--tune-auto` 才开启周期维护。`--no-start` 与安装后调优互斥。若返回状态 2，请看输出，若已显示面板安装完成则只需检查调优结果。
- 升级时会在服务停下后临时备份默认 SQLite 数据库及相应的日志文件。切换期间若数据库迁移、面板健康检查或 Agent 绑定失败，会尝试恢复旧文件及服务状态。自定义数据库路径、系统依赖和外部反代需另行备份。这些临时副本不能替代长期备份。

## 使用分拆包

同目录放置 `install.sh`、`VERSION`、`SHA256SUMS`、对应架构的 `s-ui-linux-*.tar.xz` 和 `s-ui-frontend.tar.gz`。如需独立 Agent 二进制，可改用 `.tar.gz`。在该目录执行以下命令。

```bash
bash ./install.sh --bundle . --check --manager --offline
sudo bash ./install.sh --bundle . --manager --offline
```

## OpenWrt 本地安装

将 `install-openwrt.sh`、`VERSION`、`SHA256SUMS` 和对应架构的 `s-ui-openwrt-*.tar.gz` 放在同一目录。使用 opkg 时也可放入匹配架构的 `.ipk`。需要 Web 界面时放入 `s-ui-frontend.tar.gz`，仅由主控管理时在两条命令后加 `--no-web`。安装前先备份 `/etc/s-ui`。本地模式跳过在线获取系统模块，请自行预装所需依赖。

```sh
sh install-openwrt.sh --bundle . --check
sh install-openwrt.sh --bundle .
```

## 从管理电脑通过 SSH 部署

把 `deploy.sh`、`SHA256SUMS` 和目标架构的 `.run` 放在同一目录。使用已核对主机指纹并配置登录密钥的 SSH 别名。默认只向一台机器上传临时安装包、比对两端校验值和执行预检，结束后清理临时目录。执行安装需 root 或具备 `sudo -n` 权限。

```bash
bash deploy.sh my-vps --check --manager --offline --skip-core
bash deploy.sh my-vps --apply --manager --offline --skip-core
```

`my-vps` 为示例别名。预检仍需要 SSH 连接。只在确认目标和部署方案后添加 `--apply`。部署助手不携带服务器密码和绑定码。

## 已安装主机的调优与还原

打开「设置 → 网络调优」或进入「网络中心 → 服务器调优」进行批量操作。下列 Linux 命令通过本机运行中的面板执行。省略 `--yes` 和 `--confirm` 时只查看或预览。

```bash
sudo s-ui tune status
sudo s-ui tune once bbr --confirm
sudo s-ui tune restore --confirm
```

先看 [方案选择和还原说明](https://github.com/Hhz0823/1s-ui/blob/v1.9.1/docs/network-center.md#服务器调优)。自动维护每 15 分钟检查一次已批准的参数。暂停、恢复分别用 `s-ui tune pause --confirm` 和 `s-ui tune resume --confirm`。手工调优也使用同一份快照。恢复旧版本或卸载前先还原。对指定协议、实际线路和业务负载做前后比较，BBR 无法保证带宽翻倍，也不会扩大运营商提供的链路容量。
