# 部署与运维

[文档中心](README.md) · [子路径部署](#子路径部署) · [故障排查](#故障排查)

本文适用于仓库的 [Docker Compose](../docker-compose.yml) 部署。以下命令从项目根目录执行。使用 Linux 或 WSL 时，可将源码放在 Linux 文件系统中以缩短构建时间。首次构建需要访问镜像仓库、Go 模块、npm 和 Python 依赖源。

## 初次配置

该版本只支持全新安装。为每套部署准备独立的空 PostgreSQL 数据库、Redis 队列、对象存储位置、向量索引及签名密钥。首次启动创建[独立数据库结构](../migrations/versioned/000001_standalone.up.sql)。后续启动检查结构标识、版本和迁移状态。旧版、未知非空数据库或未完成迁移的数据库会被拒绝。请保留原实例和数据，使用新的数据库连接。关闭自动迁移不会跳过检查。

系统管理员可以在运行设置中设置存储上限，单位为 MiB，0 表示不限制。用量按已登记的物理文件和文档索引估算字节数合计，重复引用同一文件只计一次。它不代表磁盘的全部占用。

1. 安装 Docker 和 Compose v2，用 `docker compose version` 确认命令可用。已有 `.env` 时先自行备份。首次部署运行 `cp -n .env.example .env`。
2. 编辑 `.env`。容器服务名用于内部通信，宿主机端口供浏览器和外部程序访问。应用容器读取 `.env`，Compose 的其他服务只接收各自明确传入的变量。
3. 按下表设置凭据和注册策略。样例值只用于说明格式。将真实配置保存在受控位置，避免提交到仓库、粘贴到工单或展示完整的 Compose 渲染结果。

| 变量 | 配置要点 |
| --- | --- |
| `JWT_SECRET` | 使用独立随机值。轮换会影响已有登录会话 |
| `SYSTEM_AES_KEY` | 使用 32 字节的随机字符串。随数据备份安全保管，直接替换会影响已加密凭据的读取 |
| `DB_PASSWORD`、`REDIS_PASSWORD`、`NEO4J_PASSWORD` | 分别设置，已有数据卷需在对应服务中完成密码轮换 |
| `MINIO_ACCESS_KEY_ID`、`MINIO_SECRET_ACCESS_KEY` | 默认 Compose 同时用于 MinIO 和应用。外接存储建议分配专用凭据并限定桶权限 |
| `WEKBGO_BOOTSTRAP_SYSTEM_ADMIN_EMAIL` | 新部署填写首位系统管理员的已核实邮箱，大小写须与注册账号完全一致。系统已有管理员时不再授予权限 |
| `DISABLE_REGISTRATION` | 默认允许注册。若指定邮箱尚未注册，请保留受控注册通道。数据库中的注册设置可覆盖环境配置 |
| `FRONTEND_BASE_URL` | 通过域名或网关访问时设置完整外部前端地址，含部署前缀 |

## 首位系统管理员

1. 使用全新数据库和独立依赖，先在防火墙或网关限制前端与 API 访问，仅允许初始化人员进入。在 `.env` 设置 `WEKBGO_BOOTSTRAP_SYSTEM_ADMIN_EMAIL`。若指定账号尚不存在，保留其注册途径。
2. 按下节启动服务，用指定邮箱注册并登录。邮箱不符的用户不会因首先注册而获得管理员权限。如果漏填邮箱，启动日志会在没有管理员时给出提示。若账号已存在且尚无管理员，运维核实账号归属后设置变量，执行 `docker compose up -d --force-recreate app` 使新环境生效。
3. 重新登录，核实只有预期账号获得系统管理权限。移除引导变量，按需要调整注册策略，再执行 `docker compose up -d --force-recreate app`。检查数据库中保存的注册设置与实际注册入口。确认管理员仍可登录后再开放访问。
4. 由管理员创建模型渠道、批量添加模型并测试连接。普通账号选择已获授权的资源，按[首次检索教程](getting-started.md)建库。

以上流程用于服务端部署。Lite 桌面版通过原生客户端凭据初始化，服务端部署不会通过该入口创建默认账号。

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
- **存储**。新库使用系统默认实例或指定实例，原件和衍生资源按实例定位。修改全局默认桶不会搬迁旧文件。凭据轮换时应先确认原实例物理位置，分别抽查旧文件下载和新文件上传，再停用旧凭据。
- **同机部署**。Compose 项目名和多个容器名固定。并行运行另一套实例时，要分别配置项目名、容器名、端口、网络、卷、数据库、桶、向量集合和密钥。只改变 `-p` 不能消除固定容器名冲突。
- **Redis**。Asynq 需要独立实例或 DB。默认 `REDIS_DB=1`，`REDIS_PREFIX=wekbgo:stream:` 只区分流。Pub/Sub 跨 DB，多个部署共用 Redis 时为每个部署设置独立的 `WEKBGO_REDIS_NAMESPACE`。当前 Compose 没有为 Redis 显式配置命名数据卷，重建前核对队列持久化安排。

完整变量见[配置模板](../.env.example)。解析并发、PDF 渲染和预处理见 [DocReader](../docreader/README.md)。

## 备份与恢复

1. 记录当前源码版本、镜像和配置。暂停新的写入与同步，确认队列中的任务可恢复。备份 PostgreSQL、对象桶或本地文件、外部向量索引、图谱、队列及密钥，确认可以在独立环境恢复。
2. 恢复时使用与备份匹配的程序版本，完整还原数据库、文件、索引和密钥。不要混用不同版本的数据库和应用。
3. 更新后执行启动检查，抽查登录、读写、原件下载、撤权和任务恢复。若有迁移故障，先核实目标库、版本及日志，再决定修复或从同一时间点的备份恢复。仅回退应用镜像不能逆转数据库变更。

临时停机用 `docker compose stop`，恢复用 `docker compose start`。保留数据时不要删除卷。

## 子路径部署

以下示例让浏览器访问 `[https://example.com/wekbgo/](https://example.com/wekbgo/)`。前端按此前缀构建，外层网关去掉前缀后转给内部前端 Nginx，内部仍使用 `/api/` 和 `/mcp/`。

### 构建前端

在根目录 `.env` 设置 `FRONTEND_BASE_URL=[https://example.com/wekbgo](https://example.com/wekbgo)`。默认 Compose 未将 `VITE_BASE_PATH` 传入 Docker 构建，新建本地覆盖文件 `compose.subpath.yaml`。

```yaml
services:
  frontend:
    build:
      args:
        VITE_BASE_PATH: /wekbgo/
```

```bash
docker compose -f docker-compose.yml -f compose.subpath.yaml config --quiet
docker compose -f docker-compose.yml -f compose.subpath.yaml up -d --build
```

若直接构建静态资源，在 `frontend` 目录执行 `VITE_BASE_PATH=/wekbgo/ npm run build`。路径会写入构建产物，修改后需重新构建，默认根路径为 `/`。

### 配置外层网关

以下片段放在 Nginx 的 `http` 上下文中，合并到已有 HTTPS 站点时沿用原有证书与监听配置。示例假定网关与前端在同一 Docker 网络，若网关运行在宿主机，将上游地址改为 `[http://127.0.0.1:18080/](http://127.0.0.1:18080/)`。

```nginx
map $http_upgrade $connection_upgrade {
    default upgrade;
    '' close;
}

server {
    server_name example.com;
    # 在此配置站点的 HTTPS 监听与证书
    location = /wekbgo { return 308 /wekbgo/; }
    location ^~ /wekbgo/ {
        proxy_pass http://frontend:80/;
        proxy_set_header Host $http_host;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection $connection_upgrade;
        proxy_buffering off;
        proxy_read_timeout 3600s;
        proxy_send_timeout 3600s;
        client_max_body_size 55m;
    }
}
```

`proxy_pass` 结尾的斜线会将 `/wekbgo/api/v1/...` 转发为 `/api/v1/...`。上传体积限制需与应用和 DocReader 对齐，并为 multipart 请求预留余量。

### 上线前核对

- 打开 `/wekbgo/`，登录后刷新知识库详情，确认脚本、样式、帮助页与原件预览正常。
- 在浏览器网络面板核对请求前缀，确认同域 REST 根地址为 `/wekbgo/api/v1`、MCP 端点为 `/wekbgo/mcp/{endpoint_id}`，分别检查认证和流式响应。
- 若使用 OIDC，向身份提供商登记 `[https://example.com/wekbgo/api/v1/auth/oidc/callback](https://example.com/wekbgo/api/v1/auth/oidc/callback)`，在真实环境验证登录、回调与登出。

## 故障排查

### 服务状态检查

```bash
docker compose ps
docker compose logs --tail=100 app docreader postgres
curl -fsS http://localhost:18081/health
```

确认操作的是目标 Compose 项目，日志对外分享前先脱敏。前端 Nginx 可能对未知路径返回首页 HTML，因此需直接对后端检查 JSON 响应。

| 现象 | 优先检查 |
| --- | --- |
| 容器名或端口冲突 | 同机其他实例和固定容器名，核对 `FRONTEND_PORT`、`APP_PORT`、MinIO、Neo4j 和可选 Qdrant 端口 |
| 启动时缺表或连接失败 | 目标主机、数据库名、卷、数据库就绪状态和应用迁移日志。先备份，避免直接删除卷或重置迁移版本 |
| 上传被拒绝或中途断开 | 外层网关请求体大小、`MAX_FILE_SIZE_MB`、DocReader 解析上限及超时，核对库内上传动作和 Key 的 `ingest` 能力 |
| 模型测试连接失败 | 从应用容器视角核对模型渠道地址、协议、模型名与凭据。容器中的 `localhost` 指向容器自身 |
| 文件上传成功但检索没有结果 | 先看处理状态、正文分块和索引，确认所选库与文档过滤条件，再核对模型和任务日志 |
| 图片或音频没有内容 | 确认绑定了可用模型，检查图片管线开关或语音识别、解析器、任务记录和原件读取。关闭能力后重新启用需重新绑定模型 |
| 能搜索但不能看原件 | 预览、下载、引用详情分别授权，核对文件与父库绑定、存储实例以及实际内容是否存在 |
| 子路径页面空白或刷新 404 | 检查构建时路径、反向代理斜线、外部 URL 和请求实际前缀，见[子路径部署](#子路径部署) |
| Swagger 页面 404 | 发布模式未注册调试界面，直接使用 [Swagger JSON](swagger.json) 或 [Swagger YAML](swagger.yaml) |

### 常见 HTTP 状态码

- **400** 检查必填项、模型能力、解析器、动作组合、已有文件的换绑限制和查询范围。
- **401** 确认登录状态或凭据是否失效，区分应用 API Key、用户令牌和 MCP 端点令牌。
- **403 或 404** 先确认账号状态、库角色、有效期、知识库授权和发布状态。部分无权访问的资源也会返回 404，避免暴露其存在性。
- **409** 权限配置可能已被其他人修改。保留本地差异，重新读取最新版本再提交。文档移动中也可能产生冲突。
- **500 或 503** 记录请求关联 ID 和时间，排查应用与依赖服务。数据库故障不能当作普通参数错误反复重试。

反馈问题时请附上脱敏后的最小复现样例、存储与检索后端、主体类型、操作步骤与实际响应，避免粘贴请求原文、私有文件链接、完整 Cookie 或模型密钥。
