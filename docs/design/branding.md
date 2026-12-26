# WeKBGo 标志与主题

[文档中心](../README.md) · [参与开发](../../CONTRIBUTING.md)

## 标志

应用标题为 **WeKBGo**，本地帮助标题为「WeKBGo 使用指南」。登录页、注册页和侧栏共用 [BrandLogo.vue](../../frontend/src/components/BrandLogo.vue)。图形与产品名同时出现时，屏幕阅读器只朗读产品名。通用操作图标使用 Lucide。

| 用途 | 资源与规格 |
| --- | --- |
| 应用与文档 | [浅色标志](../../frontend/public/brand/logo.svg)和[深色标志](../../frontend/public/brand/logo-dark.svg)共用 880 × 592 画布 |
| 浏览器标签页 | [方形 SVG](../../frontend/public/brand/icon.svg) 在原画布上下各补 144 个单位的背景。[ICO](../../frontend/public/favicon.ico) 包含 16、32 和 48 像素三个尺寸 |
| Apple 主屏幕 | [180 × 180 PNG](../../frontend/public/brand/apple-touch-icon.png) 由方形 SVG 等比导出 |

所有尺寸保留原稿的五条路径、填充规则、渐变位置和宽高比。只允许调整背景色、透明度和主题色。小图标也应保留细线，禁止简化、加粗、裁切或拉伸。

## 配色

| 用途 | 浅色 | 深色 |
| --- | --- | --- |
| 标志主色和标题 | #1F3633 | #DCEFE9 |
| 标志辅色和次要文字 | #526D68 | #A0BEB6 |
| 金色页边 | #C2A378 | #D6B88C |
| 页面背景 | #F4F7F6 | #111C1A |
| 内容表面 | #FFFFFF | #1B2927 |
| 主操作背景 | #2F6259 | #9CCFC1 |
| 主操作文字与图标 | #FFFFFF | #152320 |
| 选中背景 | #E5EFEC | #263F39 |

[共享主题](../../frontend/public/brand/theme.css)定义应用和帮助页的基础色。[组件主题](../../frontend/src/assets/theme/theme.css)负责 TDesign 色阶、状态和边框。填充式主按钮使用 `--app-on-brand`。金色用于页边和收藏，浅色背景下收藏使用更深的 `#89602B`。保留成功、警告和错误的独立语义色。

[首屏脚本](../../frontend/public/brand/theme.js)读取当前账号或匿名主题，默认浅色。应用启动后由 [useTheme.ts](../../frontend/src/composables/useTheme.ts)接管。跟随系统时，Wiki 图谱的节点和图例同步切色，已渲染的 Mermaid 图表按[图表配色](../../frontend/src/utils/mermaidConfig.ts)重新绘制。

## 资源维护

在 `frontend` 目录运行 `node --test src/assets/theme/brand.test.mjs`，检查各版本的路径一致性、图标尺寸、主题读取和文字对比度。

项目首页使用 `picture` 按阅读环境选择标志和截图。更新[浅色截图](../images/knowledge-bases.png)和[深色截图](../images/knowledge-bases-dark.png)时，保持相同的演示数据和 1440 × 930 视口，避免展示真实账号和业务数据。
