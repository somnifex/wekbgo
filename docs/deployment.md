# 部署与运维

[文档中心](README.md) · [子路径部署](subpath-deployment.md) · [排障](troubleshooting.md)

本文适用于仓库的 [Docker Compose](../docker-compose.yml) 部署。以下命令从项目根目录执行。使用 Linux 或 WSL 时，可将源码放在 Linux 文件系统中以缩短构建时间。首次构建需要访问镜像仓库、Go 模块、npm 和 Python 依赖源。

## 初次配置

1. 安装 Docker 和 Compose v2，用 `docker compose version` 确认命令可用。已有 `.env` 时先自行备份。首次部署运行 `cp -n .env.example .env`。
2. 编辑 `.env`。容器服务名用于内部通信，宿主机端口供浏览器和外部程序访问。应用容器读取 `.env`，Compose 的其他服务只接收各自明确传入的变量。
3. 按下表设置凭据和注册策略。样例值只用于说明格式。将真实配置保存在受控位置，避免提交到仓库、粘贴到工单或展示完整的 Compose 渲染结果。

| 变量 | 配置要点 |
| --- | --- |
| `JWT_SECRET` | 使用独立随机值。轮换会影响已有登录会话 |
| `SYSTEM_AES_KEY` | 使用 32 字节的随机字符串。随数据备份安全保管，直接替换会影响已加密凭据的读取 |
| `DB_PASSWORD`、`REDIS_PASSWORD`、`NEO4J_PASSWORD` | 分别设置，已有数据卷需在对应服务中完成密码轮换 |
| `MINIO_ACCESS_KEY_ID`、`MINIO_SECRET_ACCESS_KEY` | 默认 Compose 同时用于 MinIO 和应用。外接存储建议分配专用凭据并限定桶权限 |
| `WEKBGO_BOOTSTRAP_SYSTEM_ADMIN_EMAIL` | 可选。系统尚无管理员时，匹配该邮箱的注册用户可成为系统管理员。先限制注册入口，完成引导后移除该变量 |
| `DISABLE_REGISTRATION` | 默认允许注册。确认已有可登录账号后按需要关闭开放注册 |
| `FRONTEND_BASE_URL` | 通过域名或网关访问时设置完整外部前端地址，含部署前缀 |

## 启动与检查

```bash
docker compose config --quiet
docker compose up -d --build
docker compose ps
curl -fsS http://localhost:18081/health
curl -fsS -o /dev/null -w '%{http_code}\n' http://localhost:18080/
```

后端预期返回 `{"status":"ok"}`，前端首页返回 200。应用健康接口只证明进程可以应答。继续完成一次[小文件导入与检索](getting-started.md)，确认模型、队列、解析和存储都可用。

## 端口与服务

| 服务 | 宿主机默认端口 | Compose 内部地址 | 用途 |
| --- | --- | --- | --- |
| frontend | 18080 | `frontend:80` | 页面、`/api/` 与 `/mcp/` 代理 |
| app | 18081 | `app:8080` | REST、MCP 和后端健康检查 |
| postgres | 无 | `postgres:5432` | 元数据、权限、默认检索后端 |
| redis | 无 | `redis:6379` | 队列、流与运行时协调 |
| docreader | 无 | `docreader:50051` | gRPC 文档解析 |
| minio | 19000 / 19001 | `minio:9000` / `minio:9001` | 对象 API / 控制台 |
| neo4j | 17474 / 17687 | `neo4j:7474` / `neo4j:7687` | 图谱 HTTP / Bolt |
| qdrant | 16333 / 16334 | `qdrant:6333` / `qdrant:6334` | 可选向量库 REST / gRPC |

Compose 端口映射未限定为回环地址。请按环境限制入站访问，尤其是后台服务和管理控制台。对外使用 HTTPS，通常只需经网关开放前端站点。调整宿主机 `APP_PORT` 时，前端仍默认连接容器的 8080 端口。

## 服务选择与隔离

- **检索**。默认 `RETRIEVE_DRIVER=postgres`。用 `docker compose --profile qdrant up -d qdrant` 启动可选实例后，还需在应用内配置向量后端，并在新建知识库时选择。启动容器不会迁移已有索引。
- **模型**。默认允许在 Ollama 未就绪时启动。服务随模型提供商而异，先用后端可达的地址测试连接。图谱使用 Neo4j 和可用的抽取模型。关闭应用的图谱功能不会从 Compose 移除 Neo4j 服务。
- **存储**。新库使用租户默认实例，原件和衍生资源按实例定位。修改全局默认桶不会搬迁旧文件。凭据轮换时应先确认原实例物理位置，分别抽查旧文件下载和新文件上传，再停用旧凭据。
- **同机部署**。Compose 项目名和多个容器名固定。并行运行另一套实例时，要分别配置项目名、容器名、端口、网络、卷、数据库、桶、向量集合和密钥。只改变 `-p` 不能消除固定容器名冲突。
- **Redis**。Asynq 需要独立实例或 DB。默认 `REDIS_DB=1`，`REDIS_PREFIX=wekbgo:stream:` 只区分流。Pub/Sub 跨 DB，多个部署共用 Redis 时为每个部署设置独立的 `WEKBGO_REDIS_NAMESPACE`。当前 Compose 没有为 Redis 显式配置命名数据卷，重建前核对队列持久化安排。

完整变量见[配置模板](../.env.example)。解析并发、PDF 渲染和预处理见 [DocReader](../docreader/README.md)。

## 升级与恢复

1. 记录当前源码版本、镜像和配置。暂停新的写入与同步，确认队列中的任务可恢复。备份 PostgreSQL、对象桶或本地文件、外部向量索引、图谱、队列及密钥，确认可以在独立环境恢复。
2. 核对迁移集和新配置。默认启动会运行迁移。特别检查[知识库权限表](../migrations/versioned/000136_kb_permissions.up.sql)和[成员生命周期触发器](../migrations/versioned/000137_kb_member_lifecycle.up.sql)。勿直接指向原版 WeKnora 的数据库或桶。
3. 更新后执行启动检查，抽查登录、读写、原件下载、撤权和任务恢复。若有迁移故障，先核实目标库、版本及日志，再决定修复或从同一时间点的备份恢复。仅回退应用镜像不能逆转数据库变更。

临时停机用 `docker compose stop`，恢复用 `docker compose start`。保留数据时不要删除卷。
