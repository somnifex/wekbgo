# WeKBGo

**可独立部署的知识库，支持混合检索、细粒度授权、REST API 和 MCP。**

[快速启动](#快速启动) · [创建第一个知识库](docs/getting-started.md) · [接入应用](docs/integrations.md) · [文档中心](docs/README.md) · [参与开发](CONTRIBUTING.md)

WeKBGo 把文件、网页和外部数据源整理成可检索的知识库。团队可以在 Web 界面维护内容，业务应用通过 API 或 MCP 查询资料。比如，支持团队可以共用产品手册，允许客服应用检索正文，同时只让指定成员下载原件。

![WeKBGo 知识库管理界面，展示工程手册、产品资料库和客户支持 FAQ](docs/images/knowledge-bases.png)

*知识库列表预览。名称、描述和数量为演示数据。*

## 可以做什么

| 任务 | 功能 |
| --- | --- |
| 汇集资料 | 上传 PDF、Office、Markdown、图片和音频，导入网页，定期同步飞书、Notion、Confluence、GitLab、RSS 等来源 |
| 整理内容 | 配置分块与解析规则，维护 FAQ，按需生成 Wiki、标签、摘要和知识图谱 |
| 查找答案依据 | 结合关键词与向量检索，跨库搜索正文，按文档限定范围，按权限查看引用和原件 |
| 管理协作 | 直接为账号按知识库分配角色、附加动作和有效期，独立控制预览、下载和对外发布 |
| 连接应用 | 为 API Key 和 MCP 端点划定可访问的知识库和操作范围，分别授予检索、读取或维护权限 |

项目从腾讯 [WeKnora](https://github.com/Tencent/WeKnora) 的知识库模块独立演进。当前服务聚焦知识管理与检索，对话编排、Agent 运行时、IM 和沙箱不在部署范围内。请使用独立的数据库、存储和配置，旧版数据没有自动迁移路径。

## 快速启动

准备 Docker 和 Docker Compose v2。在仓库根目录运行以下命令。首次构建会下载依赖和基础镜像，模型服务需要另行配置。

```bash
git clone https://github.com/somnifex/wekbgo.git
cd wekbgo
cp -n .env.example .env
```

已有源码时直接进入项目根目录，仅在缺少 `.env` 时复制模板。**启动前替换样例凭据**，包括 JWT、32 字节的 `SYSTEM_AES_KEY` 以及数据库、Redis、MinIO 和 Neo4j 凭据。首次部署请限制访问，在 `.env` 中设置 `WEKBGO_BOOTSTRAP_SYSTEM_ADMIN_EMAIL` 为运维人员控制的邮箱，大小写须与注册账号完全一致。若该账号尚未注册，保留受控注册通道。具体配置见[部署指南](docs/deployment.md)。

```bash
docker compose config --quiet
docker compose up -d --build
docker compose ps
curl -fsS http://localhost:18081/health
```

看到 `{"status":"ok"}` 后，打开 [管理界面](http://localhost:18080)。使用指定邮箱注册首位系统管理员。若账号已存在且系统还没有管理员，服务启动时会为该账号授权。核实权限后移除引导变量，重新创建应用容器并确认实际注册策略，再开放访问。管理员添加问答与嵌入模型并测试连接。普通账号可选用已授权的模型，新建文档库并上传一篇短文。等解析完成后，搜索文中的独特短语。完整示例见[从建库到第一次检索](docs/getting-started.md)。

> 新库默认仅直接所有者可见。给应用使用时，先为它授权，再开启对外发布。对外发布仍需要认证。

## 工作原理

```mermaid
flowchart LR
    UI[Web 管理界面] --> App[Go 服务]
    API[REST API / MCP] --> App
    App --> Auth[身份与知识库动作校验]
    Auth --> Jobs[Redis / Asynq 任务]
    Auth --> Search[混合检索]
    Jobs --> Parse[DocReader 与模型服务]
    Jobs --> Blob[原件与对象存储]
    Parse --> Index[(PostgreSQL 与向量索引)]
    Search --> Index
    Search --> Graph[(可选知识图谱)]
```

默认部署使用 PostgreSQL 17、Redis、MinIO、Neo4j 和 DocReader。前端使用 Vue 3、TypeScript 和 TDesign，后端使用 Go、Gin 和 GORM。可按需选择其他存储与检索后端。

## 文档与贡献

- **使用者** · [首库教程](docs/getting-started.md) · [成员与应用授权](docs/permissions.md) · [常见问题](docs/troubleshooting.md)
- **部署者** · [配置与运维](docs/deployment.md) · [子路径部署](docs/subpath-deployment.md) · [文档解析](docreader/README.md)
- **开发者** · [REST API 与 MCP](docs/integrations.md) · [架构决策](docs/design/decisions.md) · [贡献指南](CONTRIBUTING.md)

## 许可证与来源

Copyright (c) 2026 WeKBGo Contributors

WeKBGo 贡献者新增的代码、文档及修改部分采用 [MIT + NO CLAUDE（MITNC-1.0）](LICENSE)，条款来自 [the-shop/mitnc](https://github.com/the-shop/mitnc)。该许可明确排除 Anthropic 及条款中定义的相关主体，允许其他符合条件的使用者商业使用。

来自腾讯 WeKnora 的原有代码仍按 MIT 许可使用。腾讯版权声明、MIT 许可全文及原项目列出的第三方声明见 [LICENSE-WeKnora](LICENSE-WeKnora)。第三方组件各自遵循其原有许可。再分发时请一并保留这两份文件及适用的第三方声明。
