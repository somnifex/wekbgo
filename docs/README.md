# WeKBGo 文档

[项目首页](../README.md) · [贡献指南](../CONTRIBUTING.md) · [配置模板](../.env.example)

## 按任务查找

| 我想… | 从这里开始 |
| --- | --- |
| 在本机运行并完成首次检索 | [部署与运维](deployment.md) → [首库教程](getting-started.md) |
| 允许同事查阅资料，但限制原件下载 | [权限配置与角色对照](permissions.md) |
| 给内部应用接入检索或上传 | [REST API 与 MCP](integrations.md) · [Swagger JSON](swagger.json) · [Swagger YAML](swagger.yaml) |
| 部署到已有网站的子路径 | [反向代理与构建参数](subpath-deployment.md) |
| 调整解析性能或检查图片处理 | [DocReader](../docreader/README.md) · [图片管线约定](design/image-pipeline-naming.md) |
| 排查启动、解析、搜索和授权问题 | [常见问题](troubleshooting.md) |

## 理解和扩展系统

- [架构决策](design/decisions.md)说明服务边界、授权单元、存储绑定、配置写入和异步任务取舍。
- [权限架构](design/permission-architecture.md)说明主体、动作、来源、交集判定和事务。修改入口时同时检查[访问控制包](../internal/application/access/README.md)。
- [数据源同步](../internal/datasource/README.md)说明同步模型和飞书限流。[连接器指南](../internal/datasource/CONNECTOR_IMPLEMENTATION_GUIDE.md)列出新增连接器的接入点。
- [事件总线](../internal/event/README.md)说明进程内事件的同步、并发和错误处理边界。
- [回归指南](testing.md)收录权限、配置、存储和任务恢复的复验步骤，列出尚未覆盖的部署场景。

服务范围以当前 [Compose 文件](../docker-compose.yml)和[已注册路由](../internal/router/router.go)为准。仓库内部分历史模块仍有源码及单元测试，不能据此判断当前服务提供了相应入口。
