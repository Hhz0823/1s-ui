# Web 面板外观

首次使用时跟随系统外观。工具栏的外观菜单提供跟随系统、浅色、深色三种快捷选择。完整主题、强调色和圆角设置仍在设置页，浏览器已经保存的选择优先。页头、侧边栏和底部导航继续使用原有位置，节点、协议和 SD-WAN 配置没有改变。

## 修改位置

| 文件 | 用途 |
| --- | --- |
| `frontend/src/plugins/vuetify.ts` | 默认浅深色调色板。背景、表面、主色、次要标签、输入框填充和状态色在这里定义。 |
| `frontend/src/styles/appearance.scss` | `--ui-*` 颜色别名、字体、圆角、留白、材料、焦点和动效。布局、弹层和原生控件共用。 |
| `frontend/src/plugins/themes.ts` | 读取用户选择，监听系统外观和跨标签页变更。 |
| `frontend/src/styles/settings.scss` | 将已有组件使用的 `--app-*` 变量映射到新的默认圆角及表面。 |

| 默认主题 | 页面 | 卡片 | 主按钮与开关 | 次要文字 | 第三级文字 |
| --- | --- | --- | --- | --- | --- |
| 浅色 | `#F2F2F7` | `#FFFFFF` | `#007AFF` | `#8E8E93` | `#AEAEB2` |
| 深色 | `#1C1C1E` | `#2C2C2E` | `#0A84FF` | `#AEAEB2` | `#8E8E93` |

卡片默认圆角 14px，按钮和输入框为 10–12px。浅色卡片用 6% 黑色边线和轻微阴影，深色卡片通过表面色差分层。顶部和移动端导航使用 20px 模糊，当前选项以独立底色标识。主按钮使用白字，浅灰底的次要操作使用深浅模式各自的蓝色文字。

正文使用系统字体和 1.5 行高，标题字重 600。统计数字使用等宽数字、450 字重和随视口调整的字号，统计标签默认 12px。按钮过渡为 220ms，按下缩放至 98%。系统启用减弱动态效果时取消缩放和过渡。

默认浅灰标签和系统蓝填充搭配白字时，部分小字号组合低于 4.5∶1。提高对比度模式会加深按钮底色，并让次要标签使用主文字色。浏览器启用提高对比度或降低透明度时，导航会切换为实色背景。

参考 Apple Human Interface Guidelines 中的[颜色](https://developer.apple.com/design/human-interface-guidelines/color)、[材质](https://developer.apple.com/design/human-interface-guidelines/materials)和[排版](https://developer.apple.com/design/human-interface-guidelines/typography)。具体 CSS 数值对应本面板的 Web 实现。
