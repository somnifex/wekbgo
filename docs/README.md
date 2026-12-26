# WeKBGo 文档

[项目首页](../README.md) · [更新日志](../CHANGELOG.md) · [配置模板](../.env.example)

## 使用与部署

| 任务 | 指南 |
| --- | --- |
| 首次部署 | [配置环境](deployment.md#初次配置) → [启动服务](deployment.md#启动与检查) → [创建首位系统管理员](deployment.md#首位系统管理员) |
| 从已有版本切换 | [兼容性与回退](../CHANGELOG.md#部署与回退) · [备份与恢复](deployment.md#备份与恢复) |
| 建库和检索 | [配置模型、上传示例文档并核对命中](getting-started.md) · [图库设置](getting-started.md#图库设置) |
| 团队协作 | [分配角色和知识库权限](permissions.md) · [交接与注销](permissions.md#交接与注销) |
| 接入应用 | [REST API 示例](integrations.md) · [连接 MCP 客户端](integrations.md#连接-mcp-客户端) · [Swagger JSON](swagger.json) · [Swagger YAML](swagger.yaml) |
| 运行维护 | [服务与端口](deployment.md#端口与服务) · [子路径部署](deployment.md#子路径部署) · [故障排查](deployment.md#故障排查) |

## 开发与维护

- [本地开发](../CONTRIBUTING.md) · [发布前检查](../CONTRIBUTING.md#发布前检查) · [架构与测试](design/permission-architecture.md)
- [DocReader](../docreader/README.md) · [图片处理管线](design/image-pipeline-naming.md) · [数据源连接器](../internal/datasource/README.md) · [事件总线](../internal/event/README.md)

接口契约由 `make docs` 生成。[docs.go](docs.go) 将 Swagger JSON 嵌入应用。
