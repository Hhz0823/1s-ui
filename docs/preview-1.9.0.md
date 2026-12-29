# 1S-UI 1.9.0 · 第一个预览版

版本号为 `1.9.0-preview.1`。本次只提供本地构建，公开下载和自动更新仍沿用原发布渠道。建议用测试环境体验。Linux 预览版沿用正式版的服务名和数据目录，在已安装的主机运行安装命令会升级现有服务。

## 按用途选包

| 用途 | 文件 | 说明 |
| --- | --- | --- |
| 常见 x86_64 服务器 | `Linux/1s-ui-linux-amd64.run` | 含 Web 面板、1S-Core、管理脚本与 Agent |
| 64 位 ARM 服务器 | `Linux/1s-ui-linux-arm64.run` | aarch64 选这一项 |
| 其他 Linux | `Linux/1s-ui-linux-<架构>.run` | 另有 armv5、armv6、armv7、386 和 s390x |
| 路由器 | `OpenWrt/` | Lite 使用 sing-box。按系统架构选 `ipk` 或使用本地安装脚本 |
| macOS | `1S-UI-1.9.0-preview.1-macOS-universal.zip` | macOS 13 起，支持 Apple 芯片和 Intel，临时签名，未经 Apple 公证 |
| Windows | `1S-UI-1.9.0-preview.1-Windows-x64.zip` | x64，使用 WebView2，附 Microsoft Edge 兼容启动脚本。未做发行签名 |
| Android | `1S-UI-1.9.0-preview.1-Android.apk` | Android 8 起，独立包名 `com.onesui.monitor.preview`，开发签名，可与正式版并存 |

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

### 桌面与 Android

- 桌面版请解压到独立文件夹，先退出旧版。macOS 打开 `1S-UI.app`，Windows 打开 `1S-UI.exe`。若 WebView2 没有弹出窗口，且已安装 Edge，可运行同目录的 `1S-UI-Edge.cmd`。
- 预览版使用独立的默认配置目录 `1S-UI Desktop Preview`。显式指定的 `SUI_DESKTOP_HOME` 优先。系统代理和本机监听端口仍由整台设备共享，避免两个版本同时接管代理。
- 在 Web 面板的「设置 → 监控与桌面」生成绑定资料，在客户端添加主控。Android 预览版需要单独绑定，不覆盖正式版的本地配置。绑定码和密钥请妥善保管。
- 测试时先确认监控数据刷新，再尝试本机代理或调优。对远端执行调优前，请核对目标设备、预览结果和恢复入口。

## 界面和配置

- 登录和系统概况使用彩色粒子波。外观设置提供「自动」「绚彩」「静止」。页面进入后台、粒子离开屏幕或系统选择减少动态效果时停止持续绘制。自动模式会降低窄屏刷新率，在省流量或低并发设备上使用静态图。
- 系统概况分别显示 sing-box、Xray 的已配置入站数。内核运行标记、在线人数和当前速率使用不同的数据，采样中断显示缺失状态。
- 编辑基础配置、DNS 或路由期间，后台刷新保留本地草稿。发生冲突时先核对字段，确认合并后再保存。规则数组按整组处理，避免重排后把不同规则拼到一起。
- 正常编辑用户保留实时用量。流量保留天数留空会阻止保存，设为 `0` 并确认会清除历史，请按需使用。
