# 浏览器回归夹具

[主项目回归指南](../../docs/testing.md) · [原件定位测试](../tests/source-locate/README.md)

[novnc.spec.ts](novnc.spec.ts) 保留了历史对话界面的浏览器回归场景。测试让 `VideoDecoder.isConfigSupported` 一直处于等待状态，检查远程桌面组件的加载是否会阻塞首条消息、回复渲染及页面刷新。相关设计约束是仅在打开远程桌面时加载 RFB。

当前知识库应用不提供该对话入口，`package.json` 没有 `test:e2e` 脚本，历史用例依赖的 `./fixtures` 也不在该目录。此文件不作为当前版本的验收依据。若单独恢复这一场景，需准备匹配的路由、模拟接口、Playwright 测试框架与 Chromium。

当前前端单元测试、类型检查和构建命令见[贡献指南](../../CONTRIBUTING.md)。
