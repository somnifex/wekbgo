<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../frontend/public/brand/logo-dark.svg">
  <img src="../frontend/public/brand/logo.svg" width="90" alt="">
</picture>

# WeKBGo 文档

[项目首页](../README.md) · [更新日志](../CHANGELOG.md) · [配置模板](../.env.example)

## 使用与部署

| 任务 | 操作指南 |
| --- | --- |
| 首次安装 | [准备源码](../README.md#快速开始) → [配置环境](deployment.md#初次配置) → [启动服务](deployment.md#启动与检查) → [创建管理员](deployment.md#首位系统管理员) |
| 部署选择 | [PostgreSQL 与 SQLite](deployment.md#主库与部署组合) · [存储、图谱与队列](deployment.md#服务选择与隔离) · [检索实例](integrations.md#选择检索实例) · [Doris 单机示例](deployment.md#doris-单机示例) |
| 使用知识库 | [建库与首次检索](getting-started.md) · [MinerU Compatible](deployment.md#mineru-compatible) · [浏览 Wiki](getting-started.md#浏览-wiki) · [切换与收藏](getting-started.md#切换与收藏知识库) · [切换主题](getting-started.md#切换主题) · [图库设置](getting-started.md#图库设置) |
| 检索与评测 | [检索测试](retrieval.md#检索测试) · [题集与报告](retrieval.md#检索评测) · [检索权限](permissions.md#检索与评测权限) · [REST 与 MCP](retrieval.md#rest-与-mcp) |
| 团队协作 | [分配权限](permissions.md#给团队分配权限) · [选择角色模板](permissions.md#选择角色模板) · [核对权限变更](permissions.md#核对权限变更) · [可见范围与发布](permissions.md#可见范围与发布) · [交接与注销](permissions.md#交接与注销) |
| 接入应用 | [授权给应用](permissions.md#给应用和-mcp-客户端授权) · [可见知识库与个人收藏](api.md#获取可见知识库) · [REST API 示例](integrations.md) · [代用户调用](integrations.md#应用代用户调用) · [MCP 客户端](integrations.md#连接-mcp-客户端) |
| 运行维护 | [端口与服务](deployment.md#端口与服务) · [解析服务并发](deployment.md#查看解析服务并发) · [子路径部署](deployment.md#子路径部署) · [备份与恢复](deployment.md#备份与恢复) · [故障排查](deployment.md#故障排查) |
| 切换版本 | [更新与回退](deployment.md#更新与回退) · [只读预检](deployment.md#只读预检) · [Redis 命名卷迁移](deployment.md#redis-命名卷迁移) · [从 v0.10.0 及更早版本迁移](../CHANGELOG.md#部署与回退) · [发布前检查](../CONTRIBUTING.md#发布前检查) |

默认部署可直接打开 [WeKBGo 使用指南](http://localhost:18080/help.html)。使用子路径部署时，请保留站点前缀，例如 `/wekbgo/help.html`。

## 开发与维护

| 模块 | 参考资料 |
| --- | --- |
| 参与开发 | [本地环境](../CONTRIBUTING.md#本地开发) · [回归测试](../CONTRIBUTING.md#回归测试) · [提交前检查](../CONTRIBUTING.md#提交前检查) |
| 上游跟踪 | [相对 WeKnora 功能演进](feature-evolution.md) · [同步进度与增量范围](weknora/README.md) · [本地适配原则](weknora/README.md#本地适配原则) |
| 验收与复现 | [双库端到端测试](../tests/e2e/README.md) · [隔离服务回归](../tests/e2e/README.md#隔离服务回归) |
| 接口契约 | [API 手册](api.md) · [全部 REST 接口](api-index.md) · [Swagger JSON](swagger.json) · [Swagger YAML](swagger.yaml) · [生成与验证](../CONTRIBUTING.md#接口和文档) |
| 前端 | [标志与主题](design/branding.md) · [来源定位测试](../frontend/tests/source-locate/README.md) |
| 导入与解析 | [数据源连接器](../internal/datasource/README.md) · [DocReader](../docreader/README.md) · [离线安装包](../packages/README.md) · [图片处理管线](design/image-pipeline-naming.md) |
| 权限与服务 | [权限架构](design/permission-architecture.md) · [进程内事件](../internal/event/README.md) |
| 检索与引用 | [模型上下文标识](../internal/modelcontext/README.md) · [繁简转换词典来源](../internal/textconv/data/README.md) |
| 跨文件关联 | [更新关联与实体确认](retrieval.md#跨文件关联) · [设计与验证边界](design/manual-cross-file-build.md) |
