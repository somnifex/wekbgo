# 参与 WeKBGo 开发

[项目首页](README.md) · [文档中心](docs/README.md) · [架构决策](docs/design/decisions.md) · [回归指南](docs/design/testing.md)

## 提交问题或改进建议

说明使用场景、预期行为和最小复现步骤。附上版本、部署方式、数据库类型、浏览器及必要的脱敏日志。涉及权限时，请给出主体类型、目标知识库、库内角色和动作，不要提交真实文档、用户邮箱、访问令牌或完整环境文件。

涉及权限、存储、迁移和接口契约的改动，应先说明现有约束、设计选择、受影响的数据与回滚方案，讨论确认后再拆分实现。一般修复建议先用失败用例复现，提交时说明修复后如何验证。

## 本地开发

使用 Go 1.26 或更新版本、支持 CGO 的 C/C++ 工具链、SQLite 开发头文件和 Node.js 24。容器环境见 [Compose 部署](docs/deployment.md)。Windows 开发建议用 WSL，在 Linux 文件系统中执行构建与测试。Windows 与 Linux 之间不要共用 `node_modules`。

| 目录 | 责任 |
| --- | --- |
| [cmd/server](cmd/server) · [internal/container](internal/container) | 启动与依赖装配 |
| [internal/router](internal/router) · [internal/handler](internal/handler) | 入口、鉴权、参数校验和响应 |
| [internal/application/access](internal/application/access) | 请求身份、资源范围与[权限测试](docs/design/permission-architecture.md#实现与测试) |
| [internal/application/service](internal/application/service) · [repository](internal/application/repository) | 业务、异步任务、持久化与事务 |
| [internal/datasource](internal/datasource/README.md) · [docreader](docreader/README.md) | 数据源连接器、解析与图像预处理 |
| [frontend](frontend) | Vue 管理界面、集成示例和静态帮助 |
| [migrations/versioned](migrations/versioned) · [docs](docs/README.md) | 版本化迁移、接口契约与开发文档 |

### 后端

从项目根目录执行。Go 装配和单元测试使用当前模块依赖，避免在测试环境中加载生产凭据。

```bash
go mod tidy -diff
go build -mod=readonly -o bin/wekbgo ./cmd/server
go test -mod=readonly -count=1 -p 2 ./...
go vet -mod=readonly -p 2 ./...
```

若要在宿主机直接运行后端，需提供宿主机可达的数据库、Redis、DocReader 和存储地址。默认 Compose 不发布 PostgreSQL、Redis 和 DocReader 端口。仅开发前端时可以直接复用 Compose 后端。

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
npm test -- --test-concurrency=3
npm run build
```

### 接口和文档

修改接口时更新 Go 注释与实际路由。运行以下命令，检查生成差异。[docs.go](docs/docs.go) 在构建时嵌入 JSON，运行时的 Swagger UI 和操作发现共用这份契约。

```bash
make docs
go test -mod=readonly -count=1 ./docs
```

## 提交前检查

- 一个改动说明一个目的。列出测试命令及未验证场景，区分单测、模拟接口和真实服务验证。
- 新增资源入口时补齐授权动作、调用主体、父库解析、失败处理和拒绝测试。权限改动对照[知识库权限架构](docs/design/permission-architecture.md)。
- 配置更新覆盖零值、未传字段、非法配置不写入、并发删除和存储故障。需要迁移时同时验证新库与升级路径。
- 用户可见变更同步更新 [文档中心](docs/README.md) 和[应用帮助](frontend/public/help.html)。架构变更记录原因和取舍。临时环境路径、截图、请求转储与一次性执行日志保存在仓库外。
- 保留原项目来源、第三方声明和 [WeKBGo 许可证](LICENSE)。再分发时同时检查 [WeKnora 许可](LICENSE-WeKnora)。
