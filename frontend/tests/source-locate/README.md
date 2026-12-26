# 来源定位回归测试

[文档中心](../../../docs/README.md) · [前端开发](../../../CONTRIBUTING.md#前端) · [测试页面实现](Harness.vue)

## 运行测试

在 `frontend` 目录安装依赖后执行以下命令。

```bash
npm run dev -- --host 127.0.0.1 --port 5199
```

打开[来源定位测试页](http://127.0.0.1:5199/tests/source-locate/index.html)。页面使用实际的 Vue 预览组件、PDF.js、docx-preview、SheetJS 和 EPUB 渲染器。等待汇总数字出现，展开 “Case results” 查看每项的 PASS 或 FAIL。默认样例使用生成的测试文本，无需用户文件或远程解析服务。测试页不随应用发布。

在另一个终端进入 `frontend`，运行 `npm test -- src/components/ChatReferenceSourceView.test.ts`，检查手动引用跳转、预览类型、同文档引用切换、摘要与卡片展示，以及过期片段的处理。

## 检查范围

| 场景 | 预期结果 |
| --- | --- |
| PDF | 页码、区域和跨页片段正确，坐标有限且非空。重复表格、错行、数值变化和过期证据不能导致错误的精确高亮 |
| DOCX | 用原始图片字节和相邻段落区分 OCR 图片。覆盖图片重复、上下文缺失和片段边界情形 |
| Markdown | 按预览页相同的清理规则渲染，覆盖代码围栏、字面标签、表格、改写、跨段引用和滚动定位。引用锚点保留上一个引用之后的相关语句 |
| 片段边界 | 只有唯一核实的来源范围与候选段落相交且满足至少 8 个归一化字符的条件时才补全上下文。重复或被修改的来源不能触发补全。明确引文只高亮对应范围 |
| 生命周期 | 快速切换、销毁和重建预览时，旧结果不能覆盖新文档。局部匹配不得标记为覆盖整个片段 |

Node 测试还覆盖第 501 页、取消、部分映射、数值语义和 DOMRect 原型属性。Python 测试覆盖 PDF 解析、裁切、旋转、重复段落及 Protobuf 传输。

## 更新 PDF 样例

调整 PDF 解析或坐标计算后，按 [DocReader 本地测试](../../../docreader/README.md#本地测试)准备 Python 环境。从仓库根目录运行生成器并核对 [parsedFixtures.json](parsedFixtures.json) 的变化。

```bash
docreader/.venv/bin/python -m docreader.tests.generate_source_location_browser_fixtures
```

## 本地文件回放

将脱敏文件与 `manifest.json` 放入本目录下的 `local/`，再打开[本地回放页](http://127.0.0.1:5199/tests/source-locate/index.html?local=1)。[忽略规则](local/.gitignore)排除了本地样例。请勿把用户文档或查询日志写入公共样例。

清单是 JSON 数组。每项包含 `name`、`file`、`ext`、`request` 和预期的 `precise`。请求结构见 [SourceLocateRequest](../../src/utils/sourceLocator.ts)。

- PDF 提供预期高亮页码数组 `pages`，可用 `firstPage` 指定首次跳转页。
- Markdown 用 `request.sourceMarkdown` 提供去除标记前的原文，用 `highlightText` 核对高亮文本。
- 图片引用可用 `imageDigest` 核对唯一高亮图片的摘要。
