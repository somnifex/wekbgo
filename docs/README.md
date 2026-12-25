# WeKBGo 文档

[项目首页](../README.md) · [贡献指南](../CONTRIBUTING.md) · [配置模板](../.env.example)

## 用户与运维指南

| 文档 | 内容范围 |
| --- | --- |
| [快速上手](getting-started.md) | 首次登录、配置模型渠道、创建知识库、导入示例文档与完成首次检索 |
| [部署与运维](deployment.md) | Docker Compose 配置、首位管理员引导、端口与实例隔离、[子路径部署](deployment.md#子路径部署)、备份恢复与[故障排查](deployment.md#故障排查) |
| [权限与授权](permissions.md) | 成员角色矩阵、附加动作、全员查看、对外发布、撤权与账号交接 |
| [REST API 与 MCP 接入](integrations.md) | 应用 API Key 检索与上传、受托签名令牌、MCP 端点连接及 OpenAPI 契约 |

## 架构、契约与开发参考

| 文档 | 内容范围 |
| --- | --- |
| [架构决策记录](design/decisions.md) | 服务边界、授权单元、存储绑定、配置写入与异步任务取舍 |
| [知识库权限架构](design/permission-architecture.md) | 身份模型、判定顺序、生命周期与[实现及测试索引](design/permission-architecture.md#实现与测试) |
| [图片管线约定](design/image-pipeline-naming.md) | 管线、动作、参数归属、存储键与执行结果字段规范 |
| [回归指南](design/testing.md) | 权限、配置、存储与任务恢复的自动化及手工复验步骤 |
| OpenAPI 契约 | [Swagger JSON](swagger.json) · [Swagger YAML](swagger.yaml)（由 `make docs` 生成并嵌入 [docs.go](docs.go)） |
| 子模块说明 | [DocReader](../docreader/README.md) · [数据源连接器](../internal/datasource/README.md) · [事件总线](../internal/event/README.md) |

服务范围以当前 [Compose 文件](../docker-compose.yml)和[已注册路由](../internal/router/router.go)为准。仓库内部分历史模块仍有源码及单元测试，不能据此判断当前服务提供了相应入口。
