<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="frontend/public/brand/logo-dark.svg">
  <img src="frontend/public/brand/logo.svg" width="160" alt="">
</picture>

# WeKBGo

[![Go](https://img.shields.io/badge/Go-1.26+-00ADD8.svg)](go.mod)
[![Vue](https://img.shields.io/badge/Vue-3%20%2B%20TypeScript-42b883.svg)](frontend/package.json)
[![MCP](https://img.shields.io/badge/MCP-Streamable%20HTTP-7c3aed.svg)](docs/integrations.md)
[![License](https://img.shields.io/badge/License-MITNC--1.0-f59e0b.svg)](LICENSE)

[快速开始](#快速开始) · [文档中心](docs/README.md) · [REST API 与 MCP](docs/integrations.md) · [更新日志](CHANGELOG.md) · [参与贡献](CONTRIBUTING.md)

</div>

WeKBGo 是可独立部署的知识库。将文件、网页和协作平台的资料导入文档库，或在问答库维护标准答案。成员可跨库检索并核对原件，应用可通过 [REST API 或 MCP](docs/integrations.md) 访问获授权的内容。

已有可用实例的用户可直接从[首次检索](docs/getting-started.md)开始，或查看[团队授权](docs/permissions.md)和[常见问题](docs/deployment.md#故障排查)。

> [!IMPORTANT]
> **v0.10.1 包含破坏性变更。** 请使用独立的空 PostgreSQL 数据库。已有部署请先阅读[升级说明](CHANGELOG.md#部署与回退)，保留原实例及数据。本版本不提供原地升级或增量迁移脚本。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/knowledge-bases-dark.png">
  <img src="docs/images/knowledge-bases.png" alt="WeKBGo 知识库列表，包含工程手册、产品资料库和客户支持 FAQ">
</picture>

## 核心特性

| 功能 | 使用方式 |
| --- | --- |
| 资料导入 | 上传 PDF、Office、Markdown、图片和音频，或同步飞书、Notion、Confluence、GitLab 等[外部数据源](internal/datasource/README.md) |
| 内容整理 | 配置分块、OCR 和图片描述，维护 FAQ，按需生成 Wiki 或提取知识图谱 |
| 混合检索 | 结合关键词与向量检索，按库或文档限定范围，可选重排并核对来源 |
| 模型渠道 | 同一渠道共用地址和凭据，批量添加问答、嵌入、重排、视觉和语音识别模型 |
| 访问控制 | 按角色或用户授权，分别控制检索、引用、预览、下载和编辑，记录权限变更 |
| 应用接入 | 为个人 API Key、服务账号和 MCP 端点选择角色，限制可用知识库与操作 |

## 快速开始

准备 Docker、Docker Compose v2 和可从应用容器访问的模型服务。以下命令在 Bash 中执行。首次构建需要联网下载镜像和依赖。

```bash
git clone https://github.com/somnifex/wekbgo.git
cd wekbgo
cp -n .env.example .env
```

先限制前端、API 和管理端口的访问。按照[初次配置](docs/deployment.md#初次配置)替换 `.env` 中的示例密钥和服务凭据，设置首位管理员邮箱 `WEKBGO_BOOTSTRAP_SYSTEM_ADMIN_EMAIL`，保留该邮箱的注册入口。

```bash
docker compose config --quiet
docker compose up -d --build
docker compose ps
curl -fsS http://localhost:18081/health
```

1. 健康检查返回 `{"status":"ok"}` 后，打开 [WeKBGo](http://localhost:18080)，使用与引导配置完全一致的邮箱注册。核实权限后[移除引导配置](docs/deployment.md#首位系统管理员)。
2. 按[首次检索教程](docs/getting-started.md)配置模型，创建「工程手册」，上传示例文档并核对检索结果。
3. 按需[授权给同事](docs/permissions.md#给团队分配权限)或[接入应用](docs/integrations.md)。对外发布知识库后仍需认证。

## 系统架构

```mermaid
flowchart LR
    Web[Web 控制台] --> App[WeKBGo · Go]
    Client[REST API / MCP 客户端] --> App
    App --> DB[(PostgreSQL · 元数据与检索)]
    App --> Queue[Redis / Asynq]
    Queue --> Worker[应用内后台任务]
    Worker --> Parser[DocReader · 文档解析]
    Worker --> DB
    Worker --> Storage[MinIO / 外部存储]
    App --> Storage
    Worker --> Models[模型渠道]
    App --> Models
    App -.-> Graph[(Neo4j · 图谱)]
    App -.-> Vector[(Qdrant · 可选向量库)]
```

默认部署使用 PostgreSQL 17、Redis、MinIO 和 DocReader。Compose 同时启动 Neo4j，知识图谱按库启用。可选服务、端口、备份和反向代理见[部署与运维](docs/deployment.md)。

## 项目来源

WeKBGo 从腾讯 [WeKnora](https://github.com/Tencent/WeKnora) 的知识库模块独立演进。每套部署独立管理账号、权限、模型和存储。标准服务聚焦知识管理和检索，对话编排、Agent 运行时、IM 机器人和沙箱执行由外部系统承担。

## 许可证

Copyright (c) 2026 WeKBGo Contributors

WeKBGo 贡献者新增的代码、文档及修改部分采用 [MIT + NO CLAUDE（MITNC-1.0）](LICENSE)，条款来自 [the-shop/mitnc](https://github.com/the-shop/mitnc)。该许可明确排除 Anthropic 及条款中定义的相关主体，允许其他符合条件的使用者商业使用。

来自腾讯 WeKnora 的原有代码仍按 MIT 许可使用。腾讯版权声明、MIT 许可全文及原项目列出的第三方声明见 [LICENSE-WeKnora](LICENSE-WeKnora)。第三方组件各自遵循其原有许可。再分发时请一并保留这两份文件及适用的第三方声明。
