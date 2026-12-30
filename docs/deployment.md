# 部署与运维

[文档中心](README.md) · [更新与回退](#更新与回退) · [备份与恢复](#备份与恢复) · [子路径部署](#子路径部署) · [故障排查](#故障排查)

本文适用于仓库的 [Docker Compose](../docker-compose.yml) 部署。请先[获取源码](../README.md#快速开始)。以下命令从项目根目录执行。使用 Linux 或 WSL 时，可将源码放在 Linux 文件系统中以缩短构建时间。首次构建需要访问镜像仓库、Go 模块、npm 和 Python 依赖源。

## 初次配置

首次部署为每套实例准备独立的主库、队列、文件存储、索引和密钥。已有实例请先查阅[更新与回退](#更新与回退)。

默认 `AUTO_INIT_DB=true`，应用安装与主库匹配的结构，并在兼容的存量库中补齐文档版本、模型目录、用量、Wiki 和异步任务所需的表、字段与索引。无法识别的结构会阻止启动。预建库时先用同版本应用在维护窗口完成初始化，备份后可改用 `AUTO_INIT_DB=false` 仅校验。仅执行初始 SQL 文件无法覆盖后续升级。

PostgreSQL 的 Wiki 来源查询使用 `pg_trgm`。升级会为带标题的来源引用建立 `idx_wiki_pages_source_refs_trgm` 索引。大库请在维护窗口预留建索引时间及磁盘空间。只检查模式发现索引缺失会停止启动。

> PostgreSQL 容器只在首次初始化数据目录时按 `DB_NAME` 创建数据库。使用已有 PostgreSQL 集群时，请先创建独立的空数据库，再配置连接。仅修改 `DB_NAME` 不会在现有数据卷中创建新库。

1. 安装 Docker 和 Compose v2，用 `docker compose version` 确认命令可用。已有 `.env` 时先自行备份。首次部署运行 `cp -n .env.example .env`。
2. 编辑 `.env`。容器服务名用于内部通信，宿主机端口供浏览器和外部程序访问。应用容器读取 `.env`，Compose 的其他服务只接收各自明确传入的变量。
3. 初始化期间仅允许部署人员访问前端、API 及管理端口。按下表设置凭据和注册策略。样例值只用于说明格式。将真实配置保存在受控位置，避免提交到仓库、粘贴到工单或展示完整的 Compose 渲染结果。

| 变量 | 配置要点 |
| --- | --- |
| `JWT_SECRET` | 使用独立随机值。轮换会影响已有登录会话 |
| `SYSTEM_AES_KEY` | 支持 32 字节原文、64 位十六进制、标准或 URL 安全 Base64，可省略填充。非空且无法解析时启动失败。请随数据安全备份，保留原始配置以兼容使用它签名的链接 |
| `MAX_FILE_URL_SIZE_MB` | URL 导入大小上限。未设、非正数或无效时取 10 MB，再与 `MAX_FILE_SIZE_MB` 取较小值。Compose 通过 app 的 `env_file` 传入 |
| `DB_PASSWORD`、`REDIS_PASSWORD`、`NEO4J_PASSWORD` | 分别设置，已有数据卷需在对应服务中完成密码轮换 |
| `MINIO_ACCESS_KEY_ID`、`MINIO_SECRET_ACCESS_KEY` | 启用内置 MinIO 时供 MinIO 和应用共用。外接存储建议分配专用凭据并限定桶权限 |
| `WEKBGO_BOOTSTRAP_SYSTEM_ADMIN_EMAIL` | 新部署填写首位系统管理员的已核实邮箱，大小写须与注册账号完全一致。系统已有管理员时不再授予权限 |
| `DISABLE_REGISTRATION` | 默认允许注册。若指定邮箱尚未注册，请保留受控注册通道。数据库中的注册设置可覆盖环境配置 |
| `FRONTEND_BASE_URL` | 通过域名或网关访问时设置完整外部前端地址，含部署前缀 |

## 主库与部署组合

| 组合 | 配置 | Compose 调整 |
| --- | --- | --- |
| 默认 | `DB_DRIVER=postgres`，`RETRIEVE_DRIVER=`，`STORAGE_TYPE=local` | 保留 PostgreSQL 17、Redis、DocReader、应用与前端。另有令牌初始化容器，正常执行后退出 |
| 单机 SQLite | `DB_DRIVER=sqlite`，`DB_PATH=/data/db/wekbgo.db`，`RETRIEVE_DRIVER=` | 启用 `app.volumes` 中的 `sqlite-data:/data/db`，移除 `postgres` 服务和 `app.depends_on.postgres`。挂载整个可写目录以保存主文件、WAL 和 SHM |
| 单进程任务 | 显式设置 `REDIS_ADDR=`、`STREAM_MANAGER_TYPE=memory` | 移除 `redis` 服务和 `app.depends_on.redis`。仅运行一个应用实例，重启前等待内存任务结束 |
| 外接 PostgreSQL | 配置 `DB_HOST`、`DB_PORT`、`DB_USER`、`DB_PASSWORD`、`DB_NAME` | 移除 `postgres` 服务和应用对它的依赖。使用 `PGSSLROOTCERT=/run/pg/ca.pem` 时启用 `./certs/root.crt` 只读挂载 |
| 外置检索 | `RETRIEVE_DRIVER` 填写一种或多种驱动，逗号分隔 | 仅选外部引擎时无需安装内置向量和全文检索扩展。切换主库不会迁移数据，切换检索配置也不会搬迁原索引 |

PostgreSQL 支持 `DB_SSLMODE=disable`、`require`、`verify-ca` 和 `verify-full`。远程服务建议校验证书和主机名。业务表依赖 `uuid-ossp`、`pg_trgm`，内置检索另需 `vector`、`pg_search`。SQLite 内置检索需要 CGO、FTS5 和 sqlite-vec，仓库应用镜像已指定 `sqlite_fts5` 构建标签。内置检索驱动必须与主库一致。外置驱动和连接参数见[集成说明](integrations.md)。

### 只读预检

如果正在运行 v0.10.9 或支持预检的后续版本，在变更默认检索引擎、外置实例或部署服务前，用原配置执行 `docker compose exec app ./wekbgo --preflight --report-only`。报告列出默认检索实例、跟随默认值的知识库、显式绑定的实例 ID、引擎类型和记录是否存在。未显式绑定的旧库会跟随 `RETRIEVE_DRIVER`，改动前必须核对原实例与数据。显式绑定不会因环境变量变化自动迁移。

报告还列出环境中的文件存储类型、逐库文件存储绑定和状态、任务队列类型。外部后端连通性与 Redis 持久化均标为 `not_checked`，内存队列的持久化为 `none`。请另查[Redis 命名卷](#redis-命名卷迁移)。预检不输出连接地址或凭据，不改绑、不迁移、不初始化数据库、不启动后台恢复。去掉 `--report-only` 后，存在待核对项时返回非零；读取失败在两种模式下均报错。

### 表格取样与解析服务

表格取样默认使用本地读取器。启用 DuckDB 需要在支持该驱动的环境中用 `CGO_ENABLED=1 go build -tags 'sqlite_fts5 duckdb' ./cmd/server` 构建应用，再设置 `WEKBGO_DUCKDB_ENABLED=true`。它只负责取样，不承担业务主库存储。`DUCKDB_SKIP_EXTENSION_LOAD=true` 跳过在线安装，仍尝试从本地加载 excel 和 spatial，可用 `DUCKDB_EXTENSION_DIRECTORY` 指定应用内可访问的扩展目录。未设置离线开关时会尝试安装扩展。启动最多等待 30 秒，之后在后台继续加载。excel 不可用时 XLSX 仍由本地读取器取样。

内置 DocReader 使用独立网络，初始化容器只在私有卷缺少令牌时创建。应用和解析服务只读挂载该卷。外接解析服务时同步设置 `GRPC_AUTH_TOKEN`，确认服务地址与传输协议。不要将令牌写进命令行、日志或测试报告。升级时同步更新应用、解析服务与初始化镜像。

## 启动与检查

```bash
docker compose config --quiet
docker compose up -d --build
docker compose ps
curl -fsS http://localhost:18081/health
frontend=http://localhost:18080
for path in / /brand/theme.css /brand/theme.js /brand/icon.svg /config.js /tdesign-icons/0.4.1/fonts/index.js; do
  curl -fsS -o /dev/null -w '%{http_code} %{content_type} %{url_effective}\n' "$frontend$path" || break
done
```

后端预期返回 `{"status":"ok"}`。将 `frontend` 替换为实际访问地址，确认首页和所有静态资源均返回 200，且 CSS、脚本、图标没有返回 HTML。若主题或图标返回 403，检查容器内 Nginx 工作进程能否读取 `/usr/share/nginx/html` 下的文件。首次构建和依赖初始化可能需要几分钟。如果后端尚未就绪，请查看[服务状态检查](#服务状态检查)。

## 模型目录

新安装的目录为空。系统管理员可在「设置 → 模型目录」下载 [models.json 模板](../config/templates/models.json)，修改后导入，核对新增、修改、移除的模型和厂商后发布。发布会替换整个目录。维护现有目录时先从「更多」导出当前目录。最近 20 个版本可在「版本历史」中恢复。当前实例立即应用，其他实例每 5 秒同步。

模板包含 16 家厂商的 74 个对话模型。嵌入、重排序和语音识别模型可手动添加或在同一文件中声明。每个厂商的 `models` 数组按类型和模型 ID 区分条目，省略 `type` 时默认为 `KnowledgeQA`。其他类型使用 `Embedding`、`Rerank`、`ASR`。嵌入模型需填写正确的 `dimension`。视觉能力通过对话模型的 `input` 声明。导入文件上限为 1 MiB，凭据和连接地址在模型渠道或部署配置中维护。

`config/models.json` 或 `MODELS_CONFIG` 仍可设置厂商连接，见[配置示例](../config/models.json.example)。其中的 `models` 和 `model_overrides` 不再自动生效。`builtin_models.yaml` 仍单独管理模型实例。模板随后端的 `config/templates/` 目录部署，勿放入前端公开目录。

### 从旧目录升级

1. 备份数据库和部署配置，停止旧实例。仅在部署文件中维护的模型，请提前整理成独立目录文件，移除地址、密钥、请求头等连接字段，升级后由系统管理员合并到当前导出文件再导入。保留原部署配置直到迁移完成。
2. 默认初始化会为旧库添加格式标记。关闭 `AUTO_INIT_DB` 时先执行 `ALTER TABLE model_catalog_configs ADD COLUMN IF NOT EXISTS standalone boolean NOT NULL DEFAULT false;`。源码部署请保留与 `config` 同级的 `scripts/migrations/catalog-v1.json`，容器已包含该文件。
3. 首次读取旧版已发布目录时，服务使用旧参数快照和部署设置补齐管理员明确维护过的模型，同时转换历史记录。转换成功后一次写入，保留版本、时间与作者。失败时保留原记录，修复配置或补齐快照后重新加载。没有发布过的目录保持为空。
4. 核对模型数量和已有渠道的实际调用，尤其是上下文、思考等级、嵌入维度和语音协议。未收录的模型使用厂商默认值和实例显式参数。新导入的模板只使用文件中声明的模型参数。需要回退时同时还原升级前的数据库与配置。

## 更新与回退

### 从 v0.12.0 升级至 v0.13.0

1. 保留现有部署配置、镜像标签和数据备份。更新应用与前端镜像，保留原有环境变量、卷和代理配置。本次升级无需新增配置、迁移数据或重建索引。
2. 检查应用健康状态，刷新浏览器。用同一个知识库打开文档更新、Wiki、图谱以及「更多」中的检索测试和跨文件关联。在窄窗口中打开 Wiki 目录，选择索引并核对正文。
3. 如需回退，恢复升级前的镜像标签和部署配置，重新创建对应服务。仅调整前端时可单独恢复前端镜像并执行 `docker compose up -d --no-deps frontend`。刷新页面并确认入口可用。

### 从 v0.11.0 升级至 v0.12.0

1. 暂停写入并停掉所有旧应用和后台消费者。记录当前镜像、环境和挂载，备份主库、队列、Neo4j、文件及配置，先在隔离副本验证恢复。禁止新旧消费者共用队列并行运行。
2. 使用一个新版应用实例启用 `AUTO_INIT_DB=true`，初始化表、触发器和映射字段。PostgreSQL 和 SQLite 均需初始化。确认启动成功后可恢复只检查模式，更新其余实例和前端。
3. 按下方只读查询检查旧操作归档。空结果表示没有待归档记录。`blocked` 表示旧任务的计数归属无法确认，应核对原文档任务和剩余子任务，禁止直接清零或重新派发。核对文档、页面和模型数量，验证文档处理完成后只增加待处理计数。按需使用[跨文件关联](retrieval.md#跨文件关联)。
4. 回退时暂停新写入、停新版实例，恢复同一时点的数据、队列、配置和旧镜像。使用 PostgreSQL 自定义归档恢复至空库时，以 `template0` 创建目标库，避免继承模板中的扩展对象。恢复后核对健康状态、人工页面、队列和子任务计数。备份后的业务写入需另行核对。

```sql
SELECT disposition, COUNT(*) FROM association_legacy_ops GROUP BY disposition;
```

### 早期版本升级

**从 v0.10.16 升级到 v0.11.0** 时，先备份主库、Neo4j、文件存储与部署配置，暂停评测和构建写入，再更新应用及前端。默认初始化会在 PostgreSQL 和 SQLite 中增加六张表，分别保存评测集、任务、逐题结果、图谱构建代次、实体关联和 Wiki 检索向量缓存，并增加三个检索与队列索引。关闭 `AUTO_INIT_DB` 的部署需先由同版本应用完成初始化，随后再以只检查模式启动。无需修改旧表中的业务文档。

升级后在隔离测试库中核对「更多 → 检索测试 / 检索评测」、[细分权限](permissions.md#检索与评测权限)、Wiki 缓存及一条带来源的多跳路径。新 MCP 工具需显式开启，旧端点保持原授权。旧图谱缺少分块修订、内容指纹或有效代次时会退出新路径召回，可按文档重新抽取，升级不会自动重跑。仅 v0.11.0 沿用自动生成设置。升级至 v0.12.0 后按需手动构建。

本版修复 APOC 关系删除的重复匹配和并行锁冲突，支持有界分批重试与同进程同文档互斥。跨实例仍依赖数据库事务和重试。升级不会重放历史失败删除任务，也不会修补其残留数据。需处理历史任务时，先核对业务文档及备份，再由管理员单独操作。

回退前停止新评测及图谱写入，先恢复旧前端、再恢复旧应用。需要精确还原升级前状态时，同时恢复同一备份点的主库、Neo4j、文件存储与配置。仅更换镜像不会撤销新增评测、实体映射、图谱写入或已完成的删除。详见[备份与恢复](#备份与恢复)。

**从 v0.10.15 升级到 v0.10.16** 时，先更新应用，再更新前端。无需新增数据库迁移。在知识库设置中检查[远程文件数据源](integrations.md#只读导入远程文件)，选择一个测试文件连续同步两次，核对首次导入和增量跳过。回退前暂停新类型的数据源并等待同步结束，再恢复旧版前端和应用。旧版无法处理这四种来源。

**从 v0.10.14 升级到 v0.10.15** 时，先更新应用再更新前端。无需迁移数据库或重建现有图谱。打开同时启用 Wiki 和知识图谱的文档库，使用具备内容查看和检索权限的账号[切换视图并核对来源](getting-started.md#查看知识图谱)。回退时先恢复旧前端，再恢复旧应用。旧客户端可继续调用兼容接口。

**从 v0.10.13 升级到 v0.10.14** 时，同步更新应用和前端镜像。无需迁移数据库或更改配置。使用 Redis 队列时，在「设置 → 任务队列」核对「累计成功」。该值按 Redis 保存的累计处理次数减去累计失败次数计算，清空队列计数器后会重新累计。

升级不会主动重试最终失败任务。修复失败原因后，管理员可按[任务队列](getting-started.md#任务队列)中的说明重试当前队列，审计日志会记录操作。回退时按[使用 Compose 更新与回退](#使用-compose-更新与回退)恢复原应用和前端镜像。回退镜像不会撤销已提交的重试。

**从 v0.10.12 升级到 v0.10.13** 时，同步更新应用和前端镜像。无需迁移数据库，挂载的旧图谱模板可沿用 `%s`。使用一小段示例核对[知识图谱抽取](#知识图谱抽取)，再用两页 PDF 验证解析与来源页码。升级不会重跑已完成的文档。回退前恢复旧模板及旧版能保存的知识库配置，尤其是新版中留空的关系类型和示例，再按[使用 Compose 更新与回退](#使用-compose-更新与回退)恢复旧镜像。

**从 v0.10.11 升级到 v0.10.12** 无需迁移数据库或更改配置。重建应用和前端镜像后，按[启动与检查](#启动与检查)核对静态资源。镜像只调整随包文件的权限。默认 Compose 会挂载宿主机的 `config/config.yaml`，请单独确认容器内的 `appuser` 可读取该文件。回退时按[使用 Compose 更新与回退](#使用-compose-更新与回退)恢复原镜像。

**从 v0.10.10 升级到 v0.10.11** 无需迁移数据库。同步更新应用和前端镜像，按需配置 [MinerU Compatible](#mineru-compatible)。已有知识库保持原有路由。若已启用新渠道，回退前先将使用它的知识库和会话文档解析规则切回旧引擎，等待在途任务结束，再按下文恢复旧镜像。

**从 v0.10.9 升级到 v0.10.10** 无需迁移数据库或修改配置。按[使用 Compose 更新与回退](#使用-compose-更新与回退)同步更新应用和前端。已启用知识图谱的实例可导入一份测试文档，核对同名实体的属性和关系方向。升级不会自动重跑已完成的抽取任务。

**从 v0.10.8 升级到 v0.10.9 或更新版本**，暂停写入并等待在途任务完成，备份主库、原件、索引、队列、卷和配置。保留旧镜像。随包 Redis 改用命名卷，重建前必须核对原 `/data` 挂载；需要迁移时先按[迁移步骤](#redis-命名卷迁移)操作，不要执行 `docker compose down -v`。单进程内存队列部署显式设置 `REDIS_ADDR=` 和 `STREAM_MANAGER_TYPE=memory`。

核对[检索与存储绑定](#只读预检)。关闭 `AUTO_INIT_DB` 时，PostgreSQL 不会自动补建向量索引。升级不需要重建全库向量；外置或混合配置中存在不支持原子替换的引擎时，[重建向量索引](api.md#上传与异步任务)会返回 HTTP 409。

### 跨过 v0.10.8 的收藏迁移

**从 v0.10.1 至 v0.10.7 的任一版本升级到 v0.10.8 或更新版本** 时，先停止所有旧应用实例并备份数据库。同步更新前后端，禁止混跑旧实例。默认启动事务将个人置顶合入收藏，冲突保留原收藏时间，核对无遗漏后删除 `user_kb_pins`。存量 `knowledge_bases` 的两个历史置顶列没有账号归属，保留且不读取。升级后抽查两个账号的收藏、取消收藏后重启及账号权限。回退需恢复升级前备份和旧版应用。

关闭 `AUTO_INIT_DB` 时，若目标库仍有 `user_kb_pins`，应用会拒绝启动。停服备份后从源码根目录按主库类型选一条命令执行一次。PostgreSQL 连接的当前 schema 必须是应用所在的 schema，SQLite 请指定现有主库文件。

```bash
psql "$DATABASE_URL" -X -1 -v ON_ERROR_STOP=1 -f internal/database/kb_favorites_postgres.sql
sqlite3 -bail "$DB_PATH" 'BEGIN IMMEDIATE;' '.read internal/database/kb_favorites_sqlite.sql' 'COMMIT;'
```

### 跨版本升级注意事项

**从 v0.10.6 更新到 v0.10.7** 时，保留原 PostgreSQL 主库及检索、存储和图谱配置。新模板默认使用本地文件，切换主库或检索实例不会自动迁移数据。升级前暂停写入，备份数据库、原件、索引和队列。核对 DocReader 认证卷，按下方步骤同步更新应用、前端和解析服务。关闭 `AUTO_INIT_DB` 时，须先完成本版本的数据库结构升级和校验。

**从 v0.10.5 跨版本更新** 时，请在维护窗口停止写入和旧应用实例，备份数据库、文件存储、向量索引及配置。升级涉及[文档更新模块](#首次启用文档更新)和[模型目录](#从旧目录升级)。关闭 `AUTO_INIT_DB` 时，请先在维护窗口使用相同版本应用完成初始化与校验。

### 使用 Compose 更新与回退

1. 按[备份与恢复](#备份与恢复)保留数据、配置和当前镜像，记录镜像 ID。切换到目标版本源码，沿用当前 Compose 项目和环境配置。
2. 原部署若连接 `minio:9000` 或 `neo4j:7687`，先启用对应服务块，沿用原项目名、卷、桶和凭据。核对旧库绑定的实例，包括当前已不作为默认存储的实例。保留原索引名和 `RETRIEVE_DRIVER`。运行 `bash scripts/check-env.sh` 检查开发环境，核对 `docker compose config --services`。使用随包 Redis 的旧部署还须运行 `bash scripts/check-redis-volume.sh`，需人工核对时先完成[Redis 命名卷迁移](#redis-命名卷迁移)，再同步更新镜像和服务。

```bash
docker compose config --quiet
docker compose build docreader app frontend
```

3. 使用刚构建的目标镜像和原有配置做只读预检。旧版本容器不识别新参数。确保原主库可访问，SQLite 须挂载原数据库目录。审阅报告并解决绑定、卷和队列问题后再启动服务。

```bash
docker compose run --rm --no-deps --entrypoint /app/wekbgo app --preflight --report-only
```

4. 确认预检结果后同步切换服务。

```bash
docker compose up -d --no-build
docker compose restart frontend
```

5. 按[启动与检查](#启动与检查)核对服务状态和版本。刷新页面，核对模型目录及历史版本，抽查已有渠道的模型调用和文档更新检测。
6. 如需回退，先按[文档更新回退要求](#首次启用文档更新)停止写入并核对暂存件与维护队列。恢复升级前同一时间点的数据库、文件、向量索引、队列和配置，再部署对应版本的应用和前端。回退会丢失备份后的变更，请提前留存。

从 v0.10.3 或 v0.10.4 更新时，请额外抽查已有角色的权限与管理范围，在「个人设置 → 用户信息」中[核对权限来源](permissions.md#查看我的权限)。

从 v0.10.2 更新还包含 v0.10.3 的模型保存、连接探测和侧栏改动，请同时验证模型添加、渠道测试以及普通账号的知识库可见范围、收藏、切换和检索。

从 v0.10.1 更新时，请按 [v0.10.2 更新说明](../CHANGELOG.md)同步更新前端和应用。v0.10.0 及更早版本的数据库结构不兼容，须按[独立部署说明](../CHANGELOG.md#部署与回退)另建实例，保留原服务和数据。

### 首次启用文档更新

升级前备份 PostgreSQL、文件存储和向量索引，并同时更新应用与前端。兼容的 v0.10.5 安装可直接升级。升级增加阈值、原件指纹和暂存标记，创建六张检测与版本业务表、一张维护表及相应触发器和索引。无需重新上传文档或重建整库向量。数据库需支持 `pg_trgm` 和 `uuid-ossp`。已有文件先登记待计算状态，首次检测按每批 32 份补齐正文特征。历史版本会占用原件存储和数据库空间，请一并纳入容量与备份计划。

大库可在维护窗口先执行下列命令。将 `DATABASE_URL` 指向已备份的目标数据库。在单独的会话中并发创建文档表索引，避免在应用启动事务内长时间阻塞写入。

```bash
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f internal/database/document_updates.sql
sed 's/^CREATE INDEX /CREATE INDEX CONCURRENTLY /' internal/database/document_update_indexes.sql | psql "$DATABASE_URL" -v ON_ERROR_STOP=1
```

并发索引语句需在事务外执行。若中断，请同时检查 `pg_index.indisvalid` 和 `indisready`，修复本次创建的无效索引后再启动。自动安装在验证通过后将 `wekbgo_schema.document_updates` 置为 2。手动安装后只读校验同时检查表结构，旧候选项需重新执行深度检测才能获得分块匹配结果。校验失败时排查缺失列、主外键、约束、触发器及索引，切勿手动改标记跳过检查。

`knowledge_version_maintenance` 记录待清理分块和发布后的工作。进程重启后会继续处理已到期的记录。旧文档的原件指纹由后台从原文件补齐，读取失败会稍后重试。任务长时间等待时检查文档解析状态、维护队列和应用日志。深度检测显示「仅比较正文」时检查向量模型和索引。发布失败时先核对目标是否已更新，再决定重试或重新上传。

回退程序前停止写入，等待任务结束并清理已取消的暂存件。旧程序无法识别暂存标记，回退前确认 `SELECT count(*) FROM knowledges WHERE version_stage AND deleted_at IS NULL` 为零，并确认 `knowledge_version_maintenance` 无待处理记录。保留新增表、列、历史原件与快照。要撤销已经发布的内容，请先恢复对应版本，或在停机状态下恢复同一时间点的整套备份。

## 首位系统管理员

1. 打开 [Web 控制台](http://localhost:18080)，使用引导邮箱注册并登录。系统根据指定邮箱授予权限，注册顺序不影响结果。
2. 在「设置 → 版本信息」核对应用、前端和 DocReader 版本、构建时间、运行时长及引擎。该页面仅系统管理员可见。若指定账号已存在且系统尚无管理员，核实账号归属并设置引导邮箱，执行下方两条 Compose 命令后重新登录。
3. 在「设置 → 系统设置 → 注册与访问」确认注册策略。从 `.env` 移除 `WEKBGO_BOOTSTRAP_SYSTEM_ADMIN_EMAIL`，运行以下命令使环境配置生效。重建应用后重启前端代理，确保其使用当前容器地址。

```bash
docker compose up -d --no-deps --no-build --force-recreate app
docker compose restart frontend
curl -fsS --retry 12 --retry-all-errors --retry-delay 2 http://localhost:18081/health
```

4. 重新登录，确认管理员权限和注册策略。按[首次检索教程](getting-started.md)测试模型连接、文件上传与检索，再开放访问。

系统管理员可在「系统设置 → 运行与并发」配置存储上限，单位为 MiB，0 表示不限制。用量包括已登记的物理文件和文档索引估算值。相同文件的重复引用只计一次。实际磁盘占用还包括日志、缓存等数据。

## 端口与服务

| 服务 | 宿主机默认端口 | Compose 内部地址 | 用途 |
| --- | --- | --- | --- |
| frontend | 18080 | `frontend:80` | 页面、`/api/` 与 `/mcp/` 代理 |
| app | 18081 | `app:8080` | REST、MCP 和后端健康检查 |
| postgres | 无 | `postgres:5432` | 元数据、权限、默认检索后端 |
| redis | 无 | `redis:6379` | 队列、流与运行时协调 |
| docreader | 无 | `docreader:50051` | gRPC 文档解析 |
| minio（可选） | 19000 / 19001 | `minio:9000` / `minio:9001` | 对象 API / 控制台 |
| neo4j（可选） | 17474 / 17687 | `neo4j:7474` / `neo4j:7687` | 图谱 HTTP / Bolt |
| qdrant | 16333 / 16334 | `qdrant:6333` / `qdrant:6334` | 可选向量库 REST / gRPC |

Compose 端口映射未限定为回环地址。请按环境限制入站访问，尤其是后台服务和管理控制台。对外使用 HTTPS，通常只需经网关开放前端站点。调整宿主机 `APP_PORT` 时，前端仍默认连接容器的 8080 端口。

## 服务选择与隔离

- **检索**。`RETRIEVE_DRIVER` 留空跟随主库。用 `docker compose --profile qdrant up -d qdrant` 启动可选实例后，还需在应用内配置向量后端，并在新建知识库时选择。启动容器不会迁移已有索引。
- **模型**。在模型渠道中配置外部服务，并从后端测试连接。应用不负责安装或下载模型。图谱使用 Neo4j 和可用的抽取模型。使用内置图谱时启用 neo4j 服务块，设置 `NEO4J_ENABLE=true`，确认 APOC 就绪后按库启用。
- **存储**。新库使用系统默认实例或指定实例，原件和衍生资源按实例定位。修改全局默认桶不会搬迁旧文件。凭据轮换时应先确认原实例物理位置，分别抽查旧文件下载和新文件上传，再停用旧凭据。
- **同机部署**。Compose 项目名和多个容器名固定。并行运行另一套实例时，要分别配置项目名、容器名、端口、网络、卷、数据库、桶、向量集合和密钥。只改变 `-p` 不能消除固定容器名冲突。
- **Redis**。Asynq 需要独立实例或 DB。默认 `REDIS_DB=1`，`REDIS_PREFIX=wekbgo:stream:` 只区分流。Pub/Sub 跨 DB，多个部署共用 Redis 时为每个部署设置独立的 `WEKBGO_REDIS_NAMESPACE`。Compose 将 AOF 保存在 `redis-data` 命名卷中。旧部署升级前先运行只读检查，再按下方步骤迁移旧容器数据；在新卷恢复并验证前保留旧容器和备份。

- **Qdrant** 的容器 gRPC 端口为 6334。宿主发布端口优先读取 `QDRANT_PUBLISH_PORT`，未设置时兼容旧 `QDRANT_PORT`。应用使用 `QDRANT_HOST` 和 `QDRANT_CLIENT_PORT`，同一网络内使用服务名与容器端口。
- **Milvus** 单机模板使用内嵌 etcd 和本地卷，保留大写的 `DEPLOY_MODE=STANDALONE`。启用后检查 9091 健康状态，核对库名、集合、度量与 `MILVUS_ANALYZER_MODE`。**Weaviate** 同时配置 HTTP 和 gRPC 地址，启用 `ENABLE_TOKENIZER_GSE=true` 后再创建集合，保留数据卷。启用各块后先校验配置，再对新建测试库执行写入、检索、重启后回读。

完整变量见[配置模板](../.env.example)。解析并发、PDF 渲染和预处理见 [DocReader](../docreader/README.md)。

### 知识图谱抽取

确认 Neo4j、APOC 和抽取模型可用后，在「知识库设置 → 知识图谱」启用抽取。关系类型留空时，模型根据原文和自定义指令提取关系。填入标签后，仅保留类型与标签相符的关系。示例可留空。要预览效果，请填写示例文本并点击「开始提取」。预览会调用模型，可在核对后取消修改。

输入单个关系后按回车添加。粘贴 `位于，输送、属于,输送` 时，直接回车会保留整段，选择「拆分为 3 个关系」或按 ↓ 再回车可按首次出现顺序添加。支持中英文逗号、顿号、中英文分号、换行和制表符。按 Esc 可关闭选项。保存过的复合标签需要手动确认拆分。

自定义模板用 `{{relation_types}}` 引用允许的关系类型。模型应返回一个 JSON 对象，无可提取内容时返回 `{"entities":[],"relations":[]}`。下例中关系从「松林站」指向「东港区」。

```json
{
  "entities": [
    {"entity": "松林站", "entity_attributes": ["类型：车站"]},
    {"entity": "东港区", "entity_attributes": []}
  ],
  "relations": [{"entity1": "松林站", "entity2": "东港区", "relation": "位于"}]
}
```

当服务明确拒绝结构化输出参数时，应用会去掉该参数后再请求。完整回答的字段结构不匹配，或所有候选关系均无效时，可追加一次格式纠正。检查处理记录中的 `relations_detected`、`relations_rejected` 和 `retry_count`，区分关系被过滤、格式错误和响应截断。

### MinerU Compatible

适用于通过 OpenAI Chat Completions 提供 MinerU 专用版面、文字、表格和公式识别指令的模型。文档页面和区域会作为 PNG 发送给所选模型，请先确认该服务可以处理相应数据。

1. 在模型管理中创建兼容 Chat Completions 的渠道，填写服务地址（如 `https://gateway.example.org/v1`）和认证信息，添加视觉模型（如 `MinerU-4.0`）。只填域名时使用 `/v1/chat/completions`。自定义路径需包含网关要求的版本前缀，也可填写完整的 `/chat/completions` 地址。内网地址须符合部署的出站访问策略。
2. 在系统设置的“解析引擎”中打开 **MinerU Compatible**，选择视觉模型并保存。这里仅保存模型 ID 和开关。表格、公式和合并跨页续表默认开启。清空选择可解除绑定，旧的知识库路由会保留，需按需另选引擎。
3. 在知识库原有的解析设置中，将 PDF 或图片组指向此引擎。独立图片仍需启用知识库的视觉模型，插图说明与图片索引继续由原有任务完成。停用绑定的模型或渠道会阻止新的解析，不会自动改用其他模型。

打开设置、保存与预检不会发起模型推理。点击“测试连接”才会用合成样张做基础检测（2 次）、完整检测（5 次）或单项检测（1 次）。样张不匹配表示本次识别内容不符合预期，未确认表示没有可用响应。图片检测用于检查模型的图像分析指令，不会替代知识库的图片任务。

应用容器内置 Poppler 和 ImageMagick。直接运行 Go 程序时，PDF 需 `pdfinfo` 与 `pdftoppm`，图片需 `magick` 或 Linux 的 `convert`。服务按依赖可用性列出 PDF 和整组 JPG、JPEG、PNG、BMP、GIF、TIFF、WebP。每份 PDF 最多 200 页，图片最多 32 帧，超限时拒绝解析。引擎不接收网页 URL。

页面版面检测和普通文本区域识别遇到临时网络错误、HTTP 408、429、5xx、空响应或截断时，仅重试失败的调用。版面格式无效也可重试。每次调用最多追加两次，默认等待 1 秒和 3 秒，并尊重更长的 `Retry-After` 及任务时限。明确截断时，后续请求的输出上限从 4096 提升到 8192。认证失败、超出布局限制或取消任务时停止重试。成功恢复后，可在文档解析记录查看 `recovered_pages` 和 `retry_count`。

每个非空页面先做版面检测，再按区域识别，复杂文档会产生多次模型调用。表格优先解析 OTSL 和 TSV，结构不完整时只重试当前区域，最多追加两次识别。若网关省略结构标记，仅在原图网格和识别文本可核对时再重建。跨页合并要求紧邻的物理页、相同表头、边界对齐和连续序号或递增时间。跨行跨列的复杂表格按原页保留。无法可靠还原的表格或公式以裁剪图保留，标记待复核。

### 查看解析服务并发

系统管理员可在「设置 → 任务队列 → 模型与解析服务并发占用」查看后台调用。以 MinerU Compatible 为例，解析服务按引擎和服务地址限流，视觉模型按模型 ID 单独限流。两行反映不同处理阶段，同一份文档可能触发多次模型调用，不能将两行相加来估算文档数。多个地址使用同一引擎时，悬停名称可查看完整标识。

### Redis 命名卷迁移

新部署会自动创建 `redis-data` 命名卷并挂载到 Redis 的 `/data`。升级现有部署时，先从仓库根目录运行只读检查：

```bash
bash scripts/check-redis-volume.sh
```

该脚本只查询 Docker 容器状态和挂载，不连接业务主库、不读取 AOF 或队列内容，也不自动执行迁移。退出码 0 表示未发现旧容器或挂载符合预期，1 表示需要迁移或人工核对，2 表示检查失败。`--report-only` 仅将人工核对项改为退出码 0，检查失败仍返回 2；它不能代替迁移。默认检查 `wekbgo-redis` 和 `wekbgo_redis-data`，自定义部署可显式设置 `REDIS_CONTAINER_NAME`、`COMPOSE_PROJECT_NAME` 或 `REDIS_DATA_VOLUME`，必须与目标 Compose 配置一致。

若提示旧容器没有预期的可写命名卷，先暂停所有新写入和外部队列生产者。可在旧应用中排空任务后停机，也可按下列步骤完整迁移；排空时同时核对定时、重试任务及其他 Redis 数据。旧镜像可能为 `/data` 自动创建匿名卷，`docker inspect` 中的 `Type=volume` 本身不能证明数据已进入新命名卷。

以下 Bash 命令以默认项目名 `wekbgo`、容器名 `wekbgo-redis` 和目标卷 `wekbgo_redis-data` 为例；自定义项目名或卷名时同步调整卷名和标签。备份放在仓库外新的绝对路径。先记录旧 Redis 的 keyspace，停止应用后再单独停止 Redis，复制完整 `/data`。Redis 7 的 `appendonlydir`、manifest、基础 RDB 和增量 AOF 必须一起保留，不能只复制单个 AOF 文件。

```bash
docker compose stop app
docker exec -it wekbgo-redis redis-cli --askpass INFO keyspace
docker compose stop -t 60 redis
mkdir -m 700 /absolute/path/redis-migration
docker cp wekbgo-redis:/data/. /absolute/path/redis-migration/
```

逐条执行并确认成功，停止失败时不要继续。旧容器与原匿名卷保持原样，先校验新 Compose 配置、恢复新卷并逐文件比较备份：

```bash
docker compose config --quiet
docker volume create --label com.docker.compose.project=wekbgo --label com.docker.compose.volume=redis-data wekbgo_redis-data
docker run --rm --network none --user 0:0 --mount type=volume,src=wekbgo_redis-data,dst=/data --mount type=bind,src=/absolute/path/redis-migration,dst=/redis-backup,readonly --entrypoint sh redis:7.0-alpine -c 'test -n "$(ls -A /redis-backup)" && test -z "$(ls -A /data)" && cp -a /redis-backup/. /data/ && chown -R redis:redis /data && diff -qr /redis-backup /data'
```

恢复命令只向空的新卷复制数据；失败时不要清空或覆盖已有卷。先用无网络、无应用连接的临时 Redis 加载新卷，等待 `PING` 返回 `PONG`，核对日志、`loading:0`、`aof_enabled:1` 及与停机前一致的 keyspace（带过期时间的键可能减少）：

```bash
docker run -d --name wekbgo-redis-verify --network none --mount type=volume,src=wekbgo_redis-data,dst=/data redis:7.0-alpine redis-server --appendonly yes
docker logs --tail=100 wekbgo-redis-verify
docker exec wekbgo-redis-verify redis-cli PING
docker exec wekbgo-redis-verify redis-cli INFO persistence
docker exec wekbgo-redis-verify redis-cli INFO keyspace
```

全部通过后才停止临时实例，并允许 Compose 替换旧 Redis 容器。不要提前执行 `compose up`、`compose down -v`、`docker rm -v` 或卷清理。只重命名旧容器也不能防止 Compose 按服务标签将其重建。

```bash
docker stop -t 60 wekbgo-redis-verify
docker rm wekbgo-redis-verify
docker compose up -d --no-deps redis
bash scripts/check-redis-volume.sh
docker compose logs --tail=100 redis
```

确认 Redis 已就绪后，保持应用停机。返回[使用 Compose 更新与回退](#使用-compose-更新与回退)，从构建目标镜像继续。完成只读预检并核对报告后再启动应用。

应用恢复后核对待处理任务与重试任务；恢复失败时保持停机并从备份调查，不要清空数据。旧匿名卷和宿主备份至少保留到队列恢复及重启回读验证完成。

### Doris 单机示例

Doris 用于检索。模板采用 [Doris 4.1.0 官方入口](https://github.com/apache/doris/tree/4.1.0/docker/runtime) 的单节点初始化方式，使用隔离网络和镜像自带的空密码 root 账户，仅供本机试用。生产环境应接入已配置认证的集群，使用专用账户，保留原有库名、表前缀和兼容模式。

1. 使用 Compose 2.23.1 或更新版本。在 `docker-compose.yml` 中同时取消 `doris-fe` 和 `doris-be` 服务块、`app.depends_on` 下的 `doris-be`、`app.networks` 下的 `doris-network`、底部的 `doris-network` 和 `configs` 块的注释。保留 FE 元数据卷和 BE 数据卷。应用对 BE 的 `service_healthy` 依赖必须一起启用。
2. 在 `.env` 中启用示例的 `DORIS_*` 配置，将 `doris` 加入 `RETRIEVE_DRIVER`。选择一个未使用的私有 /24 网段，例如 `DORIS_SUBNET_PREFIX=172.29.86`。FE 使用尾号 10，BE 使用尾号 11。首次部署后保持地址稳定。应用通过 `doris-fe:9030` 查询，通过 8030 导入。Compose 会将 BE 地址加入应用的额外白名单，以便导入请求转到 8040。若自定义白名单，须保留 `doris-fe`。
3. 运行 `docker compose config --quiet` 和 `docker compose up -d --wait doris-be`。BE 注册后执行建库脚本，默认创建 `wekbgo`。修改 `DORIS_DATABASE` 时同步修改 `configs.doris-init.content` 中的库名。BE 探针同时检查本地 HTTP、`SHOW BACKENDS` 中目标 `BE_ADDR` 的 `Host`、`HeartbeatPort` 和 `Alive`；应用依赖 BE 健康后才会启动。随后上传测试文档，执行关键词与向量检索，重启后再次检索。

FE 使用 `SHOW FRONTENDS` 检查自身就绪状态。FE healthy 不代表 Doris 整组就绪；验收整组时等待 `doris-be` healthy，并让应用依赖 BE。Doris 4.1.0 在 BE 注册前执行 `SELECT 1` 会失败，导致 BE 无法按依赖顺序启动。只启动 FE 时可用下列命令检查缺失的 BE 注册状态：

```bash
docker compose ps doris-fe doris-be
docker compose logs --tail=100 doris-fe doris-be
docker compose exec doris-fe mysql -uroot -h127.0.0.1 -P9030 -e 'SHOW BACKENDS'
```

官方 FE 镜像的初始堆和最大堆均为 8 GiB。小内存环境需预先评估资源。一组 WSL 测试将 FE 内存上限设为 1,800 MiB，在 `fe.conf` 中保留其余 JVM 参数，将堆改为 `-Xms256m -Xmx1024m`。镜像内 JDK 读取 cgroup v2 报错时，测试额外使用 `-XX:-UseContainerSupport -XX:ActiveProcessorCount=2`。BE 限制为 2,400 MiB，默认批量下构建 768 维 ANN 索引曾申请 4 GiB 内存。将 `ann_index_build_chunk_size` 调至 2048 后写入成功。通过 BE 接口临时调整的参数重启后需重新设置，长期使用请写入 `be.conf` 并按实际负载验证。

外接 Doris 时保持内置模板和 `DORIS_SUBNET_PREFIX` 关闭，按集群实际配置填写地址和端口。只将受信任的 FE 与可能接收导入重定向的 BE 地址加入白名单。

## 备份与恢复

1. 记录当前源码版本、镜像和配置。暂停新的写入与同步，确认队列中的任务可恢复。备份 PostgreSQL 或停写后通过 SQLite 在线备份接口生成一致副本，另存对象桶或本地文件、外部向量索引、图谱、队列及密钥，确认可以在独立环境恢复。
2. 恢复时使用与备份匹配的程序版本，完整还原数据库、文件、索引和密钥。不要混用不同版本的数据库和应用。
3. 更新后执行启动检查，抽查登录、读写、原件下载、撤权和任务恢复。若初始化失败，先核实目标库、版本及日志，再决定修复或从同一时间点的备份恢复。仅回退应用镜像不能逆转数据库变更。

ParadeDB 的默认建库模板可能已经包含 `paradedb` 架构。恢复 `pg_dump -Fc` 备份时，在具备相同扩展的实例上用 `createdb -T template0 restored` 创建独立空库，再执行 `pg_restore --exit-on-error -d restored backup.dump`。请按实际连接参数、目标库名和备份路径调整。验证新库的读者授权、当前及历史原件下载、撤权和版本回退后再切换业务。

临时停机用 `docker compose stop`，恢复用 `docker compose start`。保留数据时不要删除卷。

## 子路径部署

以下示例让浏览器访问 `https://example.com/wekbgo/`。前端按此前缀构建，外层网关去掉前缀后转给内部前端 Nginx，内部仍使用 `/api/` 和 `/mcp/`。

### 构建前端

在根目录 `.env` 设置 `FRONTEND_BASE_URL=https://example.com/wekbgo`。默认 Compose 未将 `VITE_BASE_PATH` 传入 Docker 构建，新建本地覆盖文件 `compose.subpath.yaml`。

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

若直接构建静态资源，在 `frontend` 目录执行 `NODE_OPTIONS=--max-old-space-size=4096 VITE_BASE_PATH=/wekbgo/ npm run build`。路径会写入构建产物，修改后需重新构建，默认根路径为 `/`。

### 配置外层网关

以下片段放在 Nginx 的 `http` 上下文中，合并到已有 HTTPS 站点时沿用原有证书与监听配置。示例假定网关与前端在同一 Docker 网络，若网关运行在宿主机，将上游地址改为 `http://127.0.0.1:18080/`。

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

- 打开 `/wekbgo/` 和 `/wekbgo/help.html`，确认两页都能加载 `/wekbgo/brand/` 下的标志、样式和主题脚本。登录后刷新知识库详情并预览原件。
- 在浏览器网络面板核对请求前缀，确认同域 REST 根地址为 `/wekbgo/api/v1`、MCP 端点为 `/wekbgo/mcp/{endpoint_id}`，分别检查认证和流式响应。
- 若使用 OIDC，向身份提供商登记 `https://example.com/wekbgo/api/v1/auth/oidc/callback`，在真实环境验证登录、回调与登出。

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
| DocReader 构建时下载失败 | 核对构建环境能否访问 Python 依赖源、GitHub Releases 和 Playwright 下载源。可为 [protoc 准备离线包](../packages/README.md)，`grpc_health_probe` 仍需单独下载 |
| 启动时缺表或连接失败 | 目标主机、数据库名、卷、数据库就绪状态和应用初始化日志。先备份，避免直接删除卷 |
| URL 导入提示文件过大 | 核对 `MAX_FILE_URL_SIZE_MB` 和 `MAX_FILE_SIZE_MB`。远端声明的响应长度和实际读取量都受限，分块响应也会按读取量检查 |
| 上传被拒绝或中途断开 | 外层网关请求体大小、`MAX_FILE_SIZE_MB`、DocReader 解析上限及超时，核对库内「上传文档」权限和密钥的「写入知识库内容」能力 |
| 添加模型报 `FOR UPDATE is not allowed with aggregate functions` | v0.10.2 及更早的渠道加锁查询在 PostgreSQL 上触发聚合行锁限制。升级应用服务至 v0.10.3 或更新版本即可修复，无需更换模型凭据或重置数据卷 |
| 模型测试连接失败 | 从应用容器视角核对模型渠道地址、协议、模型名与凭据。容器中的 `localhost` 指向容器自身 |
| 文件上传成功但检索没有结果 | 先看处理状态、正文分块和索引，确认所选库与文档过滤条件，再核对模型和任务日志 |
| 图片或音频没有内容 | 确认绑定了可用模型，检查图片管线开关或语音识别、解析器、任务记录和原件读取。关闭能力后重新启用需重新绑定模型 |
| 能搜索但不能看原件 | 预览、下载、引用详情分别授权，核对文件与父库绑定、存储实例以及实际内容是否存在 |
| 子路径页面空白或刷新 404 | 检查构建时路径、反向代理斜线、外部 URL 和请求实际前缀，见[子路径部署](#子路径部署) |
| 帮助页或标志加载异常 | 打开站点下的 `help.html`，检查 `brand/theme.css` 和 `brand/logo.svg` 是否返回 CSS 和 SVG。若返回首页 HTML，核对静态资源路径和网关前缀 |
| Swagger 页面 404 | 发布模式未注册调试界面，直接使用 [Swagger JSON](swagger.json) 或 [Swagger YAML](swagger.yaml) |

### 常见 HTTP 状态码

- **400** 检查必填项、模型能力、解析器、动作组合、已有文件的换绑限制和查询范围。
- **401** 确认登录状态或凭据是否失效，区分个人或服务账号密钥、用户令牌和 MCP 端点令牌。
- **403 或 404** 先确认账号状态、库角色、有效期、知识库授权和发布状态。部分无权访问的资源也会返回 404，避免暴露其存在性。
- **409** 权限配置可能已被其他人修改。保留本地差异，重新读取最新版本再提交。文档移动中也可能产生冲突。
- **500 或 503** 记录请求关联 ID 和时间，排查应用与依赖服务。数据库故障不能当作普通参数错误反复重试。

反馈问题时请附上脱敏后的最小复现样例、存储与检索后端、主体类型、操作步骤与实际响应，避免粘贴请求原文、私有文件链接、完整 Cookie 或模型密钥。
