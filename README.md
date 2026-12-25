<div align="center">

# WeKBGo

**可独立部署的开源知识库引擎，提供多源文档解析、混合检索、细粒度权限与原生 REST / MCP 接入**

[![Version](https://img.shields.io/badge/version-v0.10.0-2563eb.svg)](VERSION)
[![Go](https://img.shields.io/badge/Go-1.26+-00ADD8.svg)](go.mod)
[![Vue](https://img.shields.io/badge/Vue-3%20%2B%20TypeScript-42b883.svg)](frontend/package.json)
[![MCP](https://img.shields.io/badge/MCP-Streamable%20HTTP-7c3aed.svg)](docs/integrations.md)
[![License](https://img.shields.io/badge/License-MITNC--1.0-f59e0b.svg)](LICENSE)

[核心特性](#核心特性) · [快速开始](#快速开始) · [系统架构](#系统架构) · [文档中心](docs/README.md) · [API 与 MCP](docs/integrations.md) · [参与贡献](CONTRIBUTING.md)

</div>

---

WeKBGo 将散落在文件、网页与外部协作平台中的资料沉淀为结构化、可溯源、可按权访问的知识库。团队可以通过 Web 控制台集中管理文档、FAQ、Wiki 与知识图谱，业务系统和 AI 应用可以通过 REST API 或 MCP 协议安全调用检索与写入能力。

![WeKBGo 知识库管理界面，展示工程手册、产品资料库和客户支持 FAQ](docs/images/knowledge-bases.png)

*知识库列表界面预览（图中名称、描述与数量为演示数据）*

## 核心特性

### 多源资料接入与智能解析
- **丰富格式支持** — 原生解析 PDF、Word、Excel、PowerPoint、Markdown、纯文本、图片与音频，支持网页抓取与定时更新。
- **外部数据源同步** — 内置连接器持续同步飞书、Notion、Confluence、GitLab、Nextcloud、Seafile 与 RSS，自动跟踪增量变更。
- **可配置解析管线** — 自定义分块策略与智能图片管线（描述 / OCR / 智能预处理），支持文档库、问答库（FAQ）与 Wiki 协同管理。

### 混合检索与可溯源引用
- **多路召回融合** — 结合全文关键词与向量语义检索，支持重排（Rerank）、多库联合查询以及按文档粒度限定检索范围。
- **可选知识图谱** — 按需抽取实体与关系写入 Neo4j，补充跨文档关联检索能力。
- **按权溯源** — 检索正文、查看引用详情、在线预览与原件下载相互独立授权，确保内容可用且原件可控。

### 统一模型渠道管理
- **一渠道多模型** — 在「模型渠道」中统一维护服务商地址、凭据与自定义请求头，一键从目录批量添加问答、嵌入、重排、视觉与语音识别模型。
- **灵活适配与测试** — 兼容主流云端厂商与本地 Ollama 服务，支持按渠道启停和逐模型连通性测试。

### 细粒度知识库权限控制
- **独立单实例模型** — 每套部署拥有独立的账号、配置、存储与数据库边界，部署与运维清晰直接。
- **角色与动作组合** — 支持查看者、编辑者、所有者以及自定义附加角色与到期时间，精细控制预览、下载与对外发布。
- **机器身份隔离** — 为应用 API Key 与 MCP 端点分别划定可访问的知识库名单、工具范围及集成级别（`retrieve` / `read` / `maintain`），并支持受托代用户签名调用。

## 快速开始

环境要求为 Docker 与 Docker Compose v2。首次构建会拉取基础镜像与依赖，模型服务需另行配置（云端 API 或本地 Ollama）。

### 1. 获取源码并准备配置

```bash
git clone https://github.com/somnifex/wekbgo.git
cd wekbgo
cp -n .env.example .env
```

启动前请修改 `.env` 中的默认凭据，包括 `JWT_SECRET`、32 字节的 `SYSTEM_AES_KEY`，以及 PostgreSQL、Redis、MinIO 和 Neo4j 密码。新部署请配置 `WEKBGO_BOOTSTRAP_SYSTEM_ADMIN_EMAIL` 为首位系统管理员的注册邮箱（大小写须完全一致），并在初始化期间限制公网访问。完整参数见[部署与运维指南](docs/deployment.md)。

### 2. 启动服务并检查健康状态

```bash
docker compose config --quiet
docker compose up -d --build
docker compose ps
curl -fsS http://localhost:18081/health
```

返回 `{"status":"ok"}` 后，访问 [http://localhost:18080](http://localhost:18080)。

### 3. 完成初始化与首次检索

1. 使用引导邮箱注册首位系统管理员，登录核实权限后移除 `WEKBGO_BOOTSTRAP_SYSTEM_ADMIN_EMAIL` 并重建 `app` 容器。
2. 进入「设置 → 模型渠道」创建渠道并批量添加问答与嵌入模型，随后在「模型管理」中完成连接测试。
3. 新建知识库并上传测试文档，等待解析完成后即可在知识搜索中验证命中与引用。详细步骤见[快速上手教程](docs/getting-started.md)。

> 新建知识库默认仅直接所有者可见。供外部应用调用时，需在库内为目标 API Key 或 MCP 端点授权并开启对外发布，发布后依然强制认证。

## 系统架构

```mermaid
flowchart LR
    UI[Web 控制台] --> App[WeKBGo 核心服务]
    API[REST API / MCP] --> App
    App --> Auth[身份认证与库级权限判定]
    Auth --> Jobs[Redis / Asynq 异步队列]
    Auth --> Search[混合检索引擎]
    Jobs --> Parse[DocReader 解析与模型渠道]
    Jobs --> Blob[对象存储 / 本地存储]
    Parse --> Index[(PostgreSQL / 向量索引)]
    Search --> Index
    Search --> Graph[(Neo4j 可选图谱)]
```

### 默认技术栈

| 层次 | 组件与说明 |
| --- | --- |
| 前端 | Vue 3、TypeScript、TDesign |
| 后端 | Go 1.26+、Gin、GORM、Asynq |
| 文档解析 | Python DocReader（gRPC，支持 PDF / Office / 图片 / 音频） |
| 数据与索引 | PostgreSQL 17（默认向量检索）、Redis、可选 Qdrant 与 Neo4j |
| 对象存储 | MinIO（默认），支持本地存储与外部 S3 / COS 兼容存储 |

## 文档中心

| 文档 | 适用场景 |
| --- | --- |
| [快速上手教程](docs/getting-started.md) | 首次登录、配置模型渠道、建库导入与检索验证 |
| [部署与运维指南](docs/deployment.md) | 环境变量、管理员引导、端口隔离、子路径反代、备份恢复与故障排查 |
| [权限与授权指南](docs/permissions.md) | 成员角色、附加动作、全员查看、对外发布及撤权交接 |
| [REST API 与 MCP 接入](docs/integrations.md) | API Key 检索上传、受托签名令牌、MCP 客户端配置与 Swagger 契约 |
| [架构与开发文档](docs/design/decisions.md) | 架构决策记录、[权限架构](docs/design/permission-architecture.md)、[图片管线约定](docs/design/image-pipeline-naming.md)与[回归指南](docs/design/testing.md) |
| [参与贡献](CONTRIBUTING.md) | 本地前后端开发环境、测试命令、Swagger 同步与提交流程 |

## 项目定位与来源

WeKBGo 从腾讯 [WeKnora](https://github.com/Tencent/WeKnora) 的知识库模块独立演进而来，专注于知识管理、文档解析、混合检索与细粒度授权。对话编排、Agent 运行时、IM 机器人和沙箱执行不在本项目的标准交付范围内。每套部署需使用独立的数据库、对象存储与配置，旧版数据没有自动迁移路径。

## 许可证

Copyright (c) 2026 WeKBGo Contributors

WeKBGo 贡献者新增的代码、文档及修改部分采用 [MIT + NO CLAUDE（MITNC-1.0）](LICENSE)，条款来自 [the-shop/mitnc](https://github.com/the-shop/mitnc)。该许可明确排除 Anthropic 及条款中定义的相关主体，允许其他符合条件的使用者商业使用。

来自腾讯 WeKnora 的原有代码仍按 MIT 许可使用。腾讯版权声明、MIT 许可全文及原项目列出的第三方声明见 [LICENSE-WeKnora](LICENSE-WeKnora)。第三方组件各自遵循其原有许可。再分发时请一并保留这两份文件及适用的第三方声明。
