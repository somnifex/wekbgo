# 参与 WeKBGo 开发

[项目首页](README.md) · [文档中心](docs/README.md) · [权限架构](docs/design/permission-architecture.md) · [发布前检查](#发布前检查)

## 提交问题或改进建议

说明使用场景、预期行为和最小复现步骤。附上版本、部署方式、数据库类型、浏览器及必要的脱敏日志。涉及权限时，请给出主体类型、目标知识库、库内角色和动作，不要提交真实文档、用户邮箱、访问令牌或完整环境文件。

涉及权限、存储、数据库结构和接口契约的改动，应先说明现有约束、设计选择、受影响的数据与回滚方案，讨论确认后再拆分实现。一般修复建议先用失败用例复现，提交时说明修复后如何验证。

## 本地开发

使用 Go 1.26 或更新版本、支持 CGO 的 C/C++ 工具链、SQLite 开发头文件和 Node.js 24。容器环境见 [Compose 部署](docs/deployment.md)。Windows 开发建议用 WSL，在 Linux 文件系统中执行构建与测试。Windows 与 Linux 之间不要共用 `node_modules`。

| 目录 | 责任 |
| --- | --- |
| [cmd/server](cmd/server) · [internal/container](internal/container) | 启动与依赖装配 |
| [internal/router](internal/router) · [internal/handler](internal/handler) | 入口、鉴权、参数校验和响应 |
| [internal/application/access](internal/application/access) | 请求身份、资源范围与[权限测试](docs/design/permission-architecture.md#实现与测试) |
| [internal/application/service](internal/application/service) · [repository](internal/application/repository) | 业务、异步任务、持久化与事务 |
| [internal/datasource](internal/datasource/README.md) · [docreader](docreader/README.md) | 数据源连接器、解析与图像预处理 |
| [frontend](frontend) | Vue 管理界面、集成示例、静态帮助和[品牌资源](docs/design/branding.md) |
| [PostgreSQL](internal/database/schema.sql) · [SQLite](internal/database/sqlite/schema.sql) | 主库结构与空库初始化，部署组合见[部署指南](docs/deployment.md#主库与部署组合) |
| [docs](docs/README.md) · [tests/e2e](tests/e2e/README.md) | 接口契约、开发文档与隔离环境端到端测试 |

### 后端

从项目根目录执行。与应用镜像和 Makefile 保持一致，开启 CGO 并指定 `sqlite_fts5`，确保内置 SQLite 全文检索可用。避免在测试环境中加载生产凭据。

```bash
export CGO_ENABLED=1
go mod tidy -diff
go build -mod=readonly -tags sqlite_fts5 -o bin/wekbgo ./cmd/server
go test -mod=readonly -tags sqlite_fts5 -count=1 -p 1 ./...
go vet -mod=readonly -tags sqlite_fts5 -p 2 ./...
```

宿主机运行后端时，按[部署组合](docs/deployment.md#主库与部署组合)配置主库、任务队列、DocReader 和存储。默认 Compose 不发布 PostgreSQL、Redis 和 DocReader 端口。仅开发前端时可以直接复用 Compose 后端。

### 前端

```bash
cd frontend
npm ci
VITE_DEV_PROXY_TARGET=http://localhost:18081 npm run dev
```

打开 `http://localhost:15173`。在另一个终端，从项目根目录运行以下检查。内存紧张时可降低测试并发度，按机器容量调整 Node 堆上限。

```bash
cd frontend
export NODE_OPTIONS=--max-old-space-size=8192
npm run type-check
npm run check-i18n
npm test -- --test-concurrency=3
npm run build
```

### 接口和文档

用户操作写入[使用指南](docs/getting-started.md)和[应用帮助](frontend/public/help.html)，部署配置写入[部署指南](docs/deployment.md)，接入示例写入[接口指南](docs/integrations.md)。新增长期维护的说明时，从[文档中心](docs/README.md)添加入口。保留帮助页已有章节 ID，应用会直接跳转到对应章节。

修改接口时更新 Go 注释与实际路由。运行以下命令，检查生成差异。[docs.go](docs/docs.go) 在构建时嵌入 JSON，运行时的 Swagger UI 和操作发现共用这份契约。

```bash
make docs
node scripts/build-api-docs.mjs
go test -mod=readonly -tags sqlite_fts5 -count=1 ./docs ./internal/router
```

[API 手册](docs/api.md)维护认证、调用流程、根路径和 MCP 工具。[接口索引](docs/api-index.md)由 Swagger 生成。每个操作使用中文 `@Summary` 和 `@Tags`，按路由设置 `@Security`。允许密钥的操作同时填写 `@x-api-key`，`scope` 指定应用或平台，`anyOf` 列出路由接受的任一能力，`allOf` 列出必须同时满足的能力。多个方法共用处理器时，按请求和响应差异分别注释。路由测试检查方法、路径、路径参数和密钥声明的一致性。

用 `node scripts/build-api-docs.mjs --check` 检查索引。安装前端依赖后，运行 `node scripts/build-api-docs.mjs --html /tmp/wekbgo-api.html` 生成离线手册。生成的 HTML 作为发布附件保存在仓库外。

## 回归测试

按[端到端测试指南](tests/e2e/README.md)启动独立环境，按改动范围验证 PostgreSQL 和 SQLite 上的用户操作。适配 WeKnora 前先读[同步进度与本地适配原则](docs/weknora/README.md)，只扫描截止点之后的增量。中间方案、审计表和验证报告放在仓库外。

PostgreSQL 集成测试只使用可丢弃的独立数据库。未设置对应的连接字符串时，相关用例会跳过。先用下列命令初始化结构测试库，使收藏迁移用例可以引用 `public.vector`。账号注销测试可复用这个临时库。数据修复测试也需要已初始化的权限表，关键词检索测试则要单独使用未安装 `pg_search` 的空库。

```bash
# 仅在设置了结构测试库连接时执行
go test -mod=readonly -tags sqlite_fts5 -count=1 -run '^TestPostgresStandalone$' ./internal/database

# 数据修复测试使用另一个临时库时，先初始化该库
WEKBGO_SCHEMA_TEST_POSTGRES_DSN="$WEKBGO_REPAIR_TEST_POSTGRES_DSN" \
  go test -mod=readonly -tags sqlite_fts5 -count=1 -run '^TestPostgresStandalone$' ./internal/database
```

初始化后，按[后端](#后端)的命令用 `-p 1` 串行执行全量测试。

| 环境变量 | 验证范围 |
| --- | --- |
| `WEKBGO_SCHEMA_TEST_POSTGRES_DSN` | 空库初始化、重复启动、[收藏迁移与回滚](internal/database/kb_favorites_test.go)、不兼容结构与审计 |
| `WEKBGO_CLOSURE_TEST_POSTGRES_DSN` | 注销账号、所有者和管理员保护，需已初始化的临时库 |
| `WEKBGO_REPAIR_TEST_POSTGRES_DSN` | 独立部署的数据修复测试 |
| `WEKBGO_RETRIEVER_TEST_POSTGRES_DSN` | 关键词评分函数兼容性，使用未安装 `pg_search` 的空库 |

涉及权限和并发时，补跑 `go test -tags sqlite_fts5 -race -shuffle=on -count=1 ./internal/application/access/...`。解析与文件预览分别参照 [DocReader 测试](docreader/README.md#本地测试)和[来源定位测试](frontend/tests/source-locate/README.md)。

| 变更范围 | 在隔离环境中验证 |
| --- | --- |
| [标志与主题](docs/design/branding.md) | 核对标志比例、明暗主题、窄屏页头和图表。检查[帮助页链接](frontend/src/utils/docsUrl.test.ts)及首页的两张示例截图 |
| [知识库导航](docs/getting-started.md#切换与收藏知识库) | 核对侧栏与未筛选的卡片列表。验证收藏、折叠切换、键盘操作、新建与删除、未配置模型提示，以及跨库切换后的查询和批量选择 |
| [角色和知识库授权](docs/design/permission-architecture.md#实现与测试) | 用所有者、授权用户、无权用户核对列表、检索、引用、预览和下载。验证到期、撤权、注销交接、最后一位管理员保护、版本冲突和审计回滚 |
| [知识库配置](internal/application/service/kb_update_test.go) | 覆盖新建、初始化、PUT 和 PATCH。检查非法模型、零值、并发删除、写入失败和重启回读。图库属性修改后刷新并重置 |
| [模型与文档](internal/handler/kb_model_bindings_test.go) | 一条渠道添加多个模型，测试停用与恢复。用含唯一短语的文件、图片和音频核对解析、索引和来源，重试后检查重复分块 |
| 存储与任务 | 核对不同存储实例的同名文件、已有文件换绑限制、队列中断恢复、任务执行前撤权、跨库移动和删除后的资源清理 |
| [外部接入](docs/integrations.md) | 验证未发布、角色撤销、只读和写入。对照 API Key 能力与 MCP 工具范围。启用受托身份或 OIDC 的环境另测真实映射、登录回调和登出 |

## 提交前检查

- 一个改动说明一个目的。列出测试命令及未验证场景，区分单测、模拟接口和真实服务验证。
- 新增资源入口时补齐授权动作、调用主体、父库解析、失败处理和拒绝测试。权限改动对照[知识库权限架构](docs/design/permission-architecture.md)。
- 配置更新覆盖零值、未传字段、非法配置不写入、并发删除和存储故障。修改表结构后验证空库初始化、重复启动及拒绝不兼容的数据库。
- 核对相对链接、章节锚点、示例命令和静态资源。只提交正式文档使用的脱敏图片。构建目录、临时截图、请求转储和运行日志无需提交。
- 保留原项目来源、第三方声明和 [WeKBGo 许可证](LICENSE)。再分发时同时检查 [WeKnora 许可](LICENSE-WeKnora)。

## 发布前检查

- [ ] 在[更新日志](CHANGELOG.md)说明影响、部署要求和回退方式。发布版本确定后，同步 [VERSION](VERSION)、[前端版本](frontend/package.json)和[锁文件](frontend/package-lock.json)的根包版本。产品版本和 API 契约版本分别维护。
- [ ] 运行上面的构建、静态检查和测试。确认 `make docs` 生成结果与本次接口变更一致，记录跳过的测试和未验证的外部服务。
- [ ] 对照[配置模板](.env.example)准备隔离部署，运行 `docker compose config --quiet` 和 `docker compose build frontend app docreader`。用空库启动并重启，确认引导完成后已移除临时管理员配置。
- [ ] 在 PostgreSQL 和 SQLite 的旧库副本上验证[收藏迁移](docs/deployment.md#更新与回退)。核对同一账号的重复记录保留原收藏时间、不同账号的收藏互不影响、取消收藏后重启不会恢复。
- [ ] 按[上手教程](docs/getting-started.md)完成一次真实检索。核对普通用户和管理员的权限差异、版本信息、审计名称和帮助链接。子路径部署另测刷新、文件预览和 MCP 请求。
- [ ] 验证备份与恢复，清理专用账号、临时凭据和测试资源。检查 `git status --short` 与 `git diff --check`，确认发布内容不含本地配置、访问令牌或测试日志。
