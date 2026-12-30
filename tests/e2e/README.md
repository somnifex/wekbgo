# 独立知识库端到端测试

仅在可丢弃的本机 Docker 环境运行。需要支持 !override 的 Docker Compose 2.24.4+、Node.js 22+ 和 Chrome。WSL 中在仓库根目录执行 Docker 命令；Node 和 Chrome 可在 Windows 侧使用同一工作区。默认应用端口为 28080，模拟模型端口为 28082；可用 `E2E_UI_PORT`、`E2E_APP_PORT`、`E2E_MOCK_PORT`、`E2E_DB_PORT` 分别覆盖发布端口。WSL mirrored networking 无法从 Windows 访问回环绑定时，可在隔离测试进程设置 `E2E_BIND_HOST=0.0.0.0`；只用于可信本机测试网络。测试不复用主部署的容器、数据库或密钥，需避免与现存服务端口冲突。

## 运行范围

在 Linux 或 WSL 的仓库根目录执行 `node tests/e2e/compose-check.mjs`，验证 10 种部署组合的 Compose 渲染。再运行 `node scripts/check-deployment.test.mjs`，检查默认卷配置、Doris 就绪条件和 Redis 只读巡检分支。两条命令均不启动容器。

常规双库回归排除微盘和数据源配置。下方命令用 `--grep-invert '微盘|数据源'` 跳过相关用例，保留检索实例绑定、跨库隔离和 FAQ 检索。

浏览器场景包含目录、标签、编辑、上传、预览、FAQ、渠道、治理、检索设置与 Wiki。视觉模型连接用例通过模拟渠道实际等待 45 秒的成功响应和服务端 60 秒超时，再检查按钮恢复与重试。接口场景另测文档检测、版本恢复、跨库检索、MCP 单库和多库的读写授权、普通用户仅下载、平台密钥权限、问答库删除重建、关闭导入结果及并发更新。生产构建下，资料库用例还会检查进入列表时是否提前加载预览和图表脚本。通过浏览器拦截模拟链接附件类型、超大标签序号、首次删除冲突、英文导入统计、问答分页错误、模型费用和撤权响应。DOCX 在内存中用现有表格及 PNG 生成。受保护附件通过预览事件载入，校验连续切换和地址回收。Wiki 连续搜索和切页用例延后真实响应，核对旧页面不会覆盖新页面。Wiki 文档重试先通过实际接口混入无效文档，再拦截一次 503，最后从界面重试成功。调度失败、领取和进程退出恢复由 [Go 事务测试](../../internal/application/service/wiki_transaction_test.go) 单独验证。

标签用例检查引用中的标签无删除请求，删除冲突及重试均不传 `force`。草稿用例在首次取消后重开，核对换行和提交内容。问答列表模拟分页失败后重试，输入关键词并按回车，确认防抖和自动补页不会重复请求。Wiki 分别模拟不返回用量、明确零用量、拒绝结构化格式后再遇 QPM 限流。浏览器对照侧栏和图谱里的文档统计，接口回读摘要、关联页面、索引简介及模型账本。长文用例要求末段原文经过模型转换后的标记出现在摘要页。向量与重排探测还会核对仅返回输入令牌时的结算。

[文档发布恢复](../../internal/application/service/document_recovery_integration_test.go)与 [Wiki 恢复](../../internal/application/service/wiki_transaction_test.go)另用 SQLite 子进程在提交后强制退出。服务层测试在仓库根目录运行 `go test -mod=readonly -tags sqlite_fts5 -count=2 -run 'TestDocumentPublishProcessRecovery|TestWikiProcessRecovery|TestWikiIntroAfterExit|TestWikiRewriteAfterExit|TestSharedReplacementStorage|TestDocumentStalePublication' ./internal/application/service`。涉及历史长库名的 PostgreSQL 验证只使用已初始化的临时测试库，以会话临时表模拟旧版列宽。

在用向量模型改维度应返回 409，修改显示名称仍可成功。内置 PostgreSQL 和 SQLite 的索引重建用例先模拟向量服务拒绝，确认原文仍可通过关键词、向量和混合检索找到。恢复服务后使用新的向量标记轮询检索结果，确认新索引生效且另一个库不受影响。外置引擎的 `reembed` 应在入队前返回 409，再次检索仍可命中原文。仅支持关键词的 Elasticsearch 7 跳过向量召回。腾讯云 VectorDB 的本地协议测试通过 `go test -run TestTencentVectorDBDatabaseScope ./internal/application/repository/retriever/tencentvectordb` 执行，使用官方 SDK 和本机 gRPC 服务。

## 构建和启动

使用当前源码构建。DocReader 与令牌初始化容器共用同一个测试镜像。首次执行 init.mjs 创建随机环境文件，不会覆盖已有文件。默认测试使用 PostgreSQL、Redis 和本地文件，下方筛选命令不启动外部数据源操作。

```bash
npm ci --prefix tests/e2e
node tests/e2e/init.mjs
docker build -t wekbgo-e2e/app:candidate -f docker/Dockerfile.app .
docker build -t wekbgo-e2e/ui:candidate frontend
docker build -t wekbgo-e2e/mock:fixture tests/e2e/mock-model
docker build -t wekbgo-e2e/docreader:fixture -f docker/Dockerfile.docreader .
dc() {
  docker compose -p wekbgo-e2e --env-file tests/e2e/.env.e2e -f docker-compose.yml -f tests/e2e/compose.e2e.yml "$@"
}
E2E_ADMIN=admin@example.test dc up -d --no-build --wait
E2E_REGISTER=1 npm test --prefix tests/e2e -- models.spec.mjs
dc up -d --no-build --wait
E2E_LIVE=0 npm test --prefix tests/e2e -- --grep-invert '微盘|数据源'
```

首次注册后移除管理员引导变量。模拟用例使用独立随机渠道名，可重复执行。测试会创建数据，直到销毁隔离卷才清空。浏览器默认使用 Chrome，设置 E2E_BROWSER=chromium 可使用 Playwright 安装的 Chromium。

### SQLite 与内存队列

复用前述测试镜像和随机环境文件，在最后叠加 [SQLite 配置](compose.sqlite.yml)。使用另一个项目名和端口；若在 Windows 侧运行 Playwright，请在该终端同步设置三个端口变量。以下注册步骤仅用于全新测试卷。

```bash
export E2E_UI_PORT=38280 E2E_APP_PORT=38281 E2E_MOCK_PORT=38282
sq() {
  docker compose -p wekbgo-e2e-sqlite --env-file tests/e2e/.env.e2e -f docker-compose.yml -f tests/e2e/compose.e2e.yml -f tests/e2e/compose.sqlite.yml "$@"
}
E2E_ADMIN=admin@example.test sq up -d --no-build --wait
E2E_REGISTER=1 npm test --prefix tests/e2e -- models.spec.mjs
sq up -d --no-build --wait
E2E_LIVE=0 npm test --prefix tests/e2e -- --grep-invert '微盘|数据源'
```

确认不再需要测试数据后，使用 `sq down -v` 清理该测试项目，在切回 PostgreSQL 前取消这三个端口变量。

## 知识图谱抽取与关系输入

先按[构建和启动](#构建和启动)准备测试镜像和随机环境文件。以下命令使用独立的项目、端口和 Neo4j 实例，首次启动会加载 APOC。请勿连接业务数据库。图谱用例仅在 `E2E_GRAPH=1` 时运行，和 MinerU 用例一起使用同一个模拟服务。

```bash
export E2E_UI_PORT=38080 E2E_APP_PORT=38081 E2E_MOCK_PORT=38082 E2E_DB_PORT=38432
graph_dc() {
  docker compose -p wekbgo-e2e-graph --env-file tests/e2e/.env.e2e \
    -f docker-compose.yml -f tests/e2e/compose.e2e.yml -f tests/e2e/compose.graph.yml "$@"
}
E2E_ADMIN=admin@example.test graph_dc up -d --no-build --wait
E2E_REGISTER=1 E2E_GRAPH=1 npm test --prefix tests/e2e -- graph-compatible.spec.mjs mineru-compatible.spec.mjs
# 仅清除本次隔离项目及其测试数据
graph_dc down --volumes
```

图谱用例验证无标签预览、无示例建库、后台抽取、实体 ID 映射、关系来源和自定义指令中的百分号。浏览器用例覆盖回车整体添加、选择拆分、粘贴换行和制表符、取消、保存重开和手动拆分旧标签。

## 知识库界面回归

完成上面的隔离环境初始化后，运行下列命令。用例创建临时知识库，检查权限菜单对齐、授权时间、设置未修改时退出、文档更新空状态，以及 390 和 900 像素宽度下的 Wiki 目录切换。

```bash
E2E_LIVE=0 npm test --prefix tests/e2e -- controls.spec.mjs
```

## 检索与评测

按前述隔离环境准备正式应用和前端镜像。使用 PostgreSQL 与 Redis、SQLite 与内存队列两种组合，分别启用和关闭 Neo4j 运行以下用例。启用 Neo4j 时叠加 `compose.graph.yml` 并设置 `E2E_GRAPH=1`，关闭时设为 0 并省略图谱用例。

```bash
E2E_GRAPH=0 npm test --prefix tests/e2e -- manual-associations.spec.mjs wiki.spec.mjs wiki-mcp.spec.mjs retrieval-unified.spec.mjs retrieval-evaluation.spec.mjs
E2E_GRAPH=1 npm test --prefix tests/e2e -- manual-associations.spec.mjs wiki.spec.mjs wiki-mcp.spec.mjs retrieval-unified.spec.mjs retrieval-evaluation.spec.mjs graph-compatible.spec.mjs graph-paths.spec.mjs
```

手动构建用例检查无自动生成、幂等提交、取消、版本冲突、人工页面保护与 390 像素宽度下的正文空间。用例还会对比不同状态下构建记录各列的位置，在 320 像素宽度下检查明细分页、失败原因和刷新后的滚动位置。

跨文件关联的「更多」菜单在 320、390 和 1320 像素宽度下应完整显示四个操作，点击区域覆盖整行。

故障恢复仅在可销毁的隔离环境运行。设置 `E2E_ASSOCIATION_FAULT_PROJECT` 为实际 Compose 项目名（wkassoc 后接数字），指定对应的 `E2E_UI_PORT` 和 `E2E_MOCK_PORT`。双实例需额外准备同项目同配置且共享主库、队列和文件的应用容器，命名为项目名加 `-peer`，设置 `E2E_ASSOCIATION_DUAL=1`。执行 `npm test --prefix tests/e2e -- manual-associations.spec.mjs -g 隔离环境中断` 会强制中断并重启测试应用。常规测试保持这两个故障开关未设置。

覆盖更多菜单、键盘与权限隐藏、检索策略、文档选择、单题评测、题集版本和导入、异步任务、报告、对比及窄屏弹窗。图谱用例验证三跳原文定位、跨文档手动确认及拆分、批量删除与相邻数据隔离。部分权限和故障反馈通过浏览器拦截验证，不能替代后端授权测试。

Neo4j 删除集成用例使用 `WEKBGO_NEO4J_TEST_URI` 指向无认证、可丢弃且启用 APOC 的实例，运行 `go test -count=1 -run 'TestOverlappingGraphDeleteIntegration|TestGraphSourceIsolationIntegration' ./internal/application/repository/retriever/neo4j`。测试创建独立命名空间，验证千条以上关系、交叠并发、重复删除、分块证据清理及库隔离。严禁连接业务图谱。

## MinerU Compatible

使用本目录的模拟服务镜像和包含 Poppler、ImageMagick 的应用镜像。启动隔离测试栈后，在仓库根目录执行 `npm test --prefix tests/e2e -- mineru-compatible.spec.mjs`。测试会临时绑定解析模型，结束时还原原有解析设置。覆盖分项检测、系统设置抽屉、双页合成 PDF、表格合并、跨页来源、检索、重解析和停用渠道后的旧数据保护。无需真实网关密钥。

第二页的前两次版面检测依次模拟输出截断和布局无效。用例核对两页共 4 次版面请求，输出上限依次为 4096、4096、8192、8192。表格只识别两次，合并后保留一个表头和两个来源页码。

## 真实模型（可选）

Wiki 图片来源测试默认使用固定 OCR 文本。需要验证真实图片识别时，在当前测试进程中设置 `WEKBGO_TEST_VISION_URL`、`WEKBGO_TEST_VISION_MODEL` 和 `WEKBGO_TEST_VISION_KEY`，然后运行 `go test -mod=readonly -tags sqlite_fts5 -count=1 -run '^TestWikiImageSourceSelection$' ./internal/application/service`。该用例只将仓库中的 `docreader/testdata/images/test_text.png` 发送给视觉模型，随后在本机 SQLite 和模拟聊天模型上核对标题、正文与禁用来源过滤。

只在隔离栈中配置已授权的 HTTPS 渠道和测试凭证。内网域名需将 E2E_MODEL_HOSTS 设置为精确域名的逗号分隔列表，再执行 dc up。不要关闭地址校验或将真实凭证写入仓库。用系统设置指定默认对话、向量、重排模型。独立重排服务使用以 /v1 结尾的 Base URL，先添加重排模型，再测试渠道。

```bash
E2E_LIVE=1 E2E_DIMENSION=4096 npm test --prefix tests/e2e -- live.spec.mjs
```

可用 E2E_EMBEDDING_ID 指向另一个已保存的向量模型，并相应调整 E2E_DIMENSION。用例上传两份合成文档，等待解析完成，验证引用保护、向量检索、混合检索和实际重排，再把首条结果提交给流式模型调试接口核对回答。调用会消耗模型额度；请勿开启 trace。该测试会尝试删除受知识库引用的模型，严禁指向生产服务。

## 隔离服务回归

从仓库根目录运行，需 Go、CGO 工具链、Node.js、Docker 及 `npm ci --prefix tests/e2e`。Windows 通过 WSL Debian 调用 Docker，Linux 直接调用 Docker。脚本使用回环地址上的动态端口，退出时回收自己启动的容器和临时数据。

```bash
node tests/e2e/postgres-tls.mjs
node tests/e2e/external-search.mjs
node tests/e2e/external-search.mjs --redis qdrant
node tests/e2e/external-search.mjs --recreate
# 在 Linux 或 WSL 内运行
node tests/e2e/lifecycle.mjs
```

第一条使用临时 CA 和 PostgreSQL 17 验证安装与运行连接。第二条串行启动 `elasticsearch_v7`、`elasticsearch_v8`、`opensearch`、`qdrant`、`weaviate`、`milvus`，可在命令后指定一个或多个名称。每个实例使用独立 SQLite、模拟向量模型和真实应用接口。第三条在 Qdrant 场景中启用独立 Redis，额外执行文档重解析、摘要与问题生成、问答导入和 CSV 取样，并核对队列活动。

再运行 `node tests/e2e/external-search.mjs --redis elasticsearch_v8 opensearch` 可核对问答导入、删除和文档重解析后的分块 ID 及问答状态。Elasticsearch 8 还会运行资料库用例，包括手工文档共享图片及解除引用、原图重解析、替换和恢复。故障模拟使用 Node.js 24 的 `node:sqlite`，只在脚本新建的临时库写入触发器、在对应的临时索引暂停写入。请勿手动设置 `E2E_FAULT_DB`。Elasticsearch 7 只执行关键词检索相关场景。

第四条依次验证 Weaviate 和 Milvus。双库写入后保留卷和端口，删除容器并重建。应用保持运行，按原文档编号检索并验证删除隔离。可在 `--recreate` 后单独指定 `weaviate` 或 `milvus`。

分别执行 `node tests/e2e/external-search.mjs --restart` 和 `node tests/e2e/external-search.mjs --postgres --restart`，使用 SQLite 或临时 PostgreSQL 配合六种检索服务。后者从 `template0` 创建业务库，退出前检查未安装 vector 和 pg_search。测试先写入两库，再重启应用，检查检索、原件下载、撤权、删除隔离、问答筛选和版本恢复。加 `--redis` 会扩展读取阶段的用例。无重启参数时另核对外置引擎拒绝 `reembed` 后旧索引仍可检索。

`--mixed --restart qdrant elasticsearch_v7` 分别启动内置和所选外置引擎的组合。`--restore` 单独验证内置检索，停止应用后复制原件，SQLite 使用 Node.js 24 的备份接口，PostgreSQL 使用 `pg_dump -Fc` 和 `pg_restore --exit-on-error` 恢复到另一个空库。两种模式都可加 `--postgres`。Milvus 不带 `--restart` 时另建两个临时数据库，在同名集合中写入并直接查询文档 ID，验证删除隔离。

另有两组独立场景，均可加 `--postgres` 切换主库，不能和其他检索选项混用。

- `node tests/e2e/external-search.mjs --restore-stack` 先验证读者下载和检索，再暂停临时 Redis 的默认队列，上传第二份文档。停应用并保存队列，关闭 Qdrant、Neo4j 和 Redis 后分别复制到新卷。恢复主库和本地原件，再用新容器核对任务编号、来源分块、图谱、两库检索及撤权。图谱模型故意返回带未转义引号的属性和重复实体，恢复前后均核对两个属性的原文、去重结果和有向关系。删除旧文档后重新上传修订文本，核对新图谱只关联新文档和新分块。使用 Node.js 24 和带 APOC 的 Neo4j 2025.10.1，匿名服务端口仅绑定本机回环地址。
- `node tests/e2e/external-search.mjs --fanout` 启动两个独立 Qdrant 1.18.1 实例，使用相同集合前缀。通过 Docker 依次暂停第二个和两个实例，把单路超时设为 2 秒。验证单路超时、无命中、全失败和恢复，不操作现有容器。

第五条使用 Node.js 24 的 `node:sqlite`，需要 Linux 信号、Go 的 SQLite 构建环境与 Redis 7 测试镜像。它先用三个独立数据库和一个临时 Redis 核对共享限额与命名空间，再用同一 SQLite 文件启动五次，检查渠道凭据跨编码读取、慢上传、六个工作池、正常退出及第二次信号。随后在表格向量化期间分别强制结束单机和 Redis 模式的测试应用，重启后检查分块与任务计数。Redis 模式会把已退出进程的租约调整到过期，并暂停专用 Redis 容器验证入队失败，恢复后重新解析同一文档。仅使用自动生成的测试密钥和本地模拟渠道。

首次启动时管理员切换本机模拟解析服务，验证切换失败后保留原地址、成功审计仅一条，并修改、回读和重置解析并发上限。模型并发设为 0 后，两个知识库同时上传 PDF，测试通过本机模拟 PaddleOCR 端点统计实际并发，并核对每份文档的分块。

单机测试另在临时 SQLite 中注入损坏的文档元数据并检查接口投影。模拟模型暂停首次问题和摘要响应，分别在用户保存分块、重新解析完成后放行，核对原请求被拒绝且新内容和索引保持不变。摘要用例在放行前把待处理数设为 2。

已启动隔离测试应用和模拟模型时，可在本目录运行 `npx playwright test table.spec.mjs document.spec.mjs`。CSV 用例读取索引完成的表摘要和列说明，边界样本还会重新解析并检查旧分块已消失。

以下 Go 集成测试需要单独准备可丢弃的服务，未设置环境变量时会跳过。使用 `go test -tags sqlite_fts5 -count=1 -v` 加对应包路径和 `-run` 测试名。禁止连接业务实例。

| 测试 | 包 | 环境 |
| --- | --- | --- |
| TestUTCWorkflow | `./internal/application/repository` | SQLite 默认运行。`WEKBGO_SCHEMA_TEST_POSTGRES_DSN` 指向一次性 PostgreSQL 测试库以追加验证。 |
| TestBundledDocReaderReconnect | `./internal/infrastructure/docparser` | 独立网络内设置 `DOCREADER_REQUIRE_LIVE_TESTS=true` 和 `DOCREADER_TEST_ADDR=docreader:50051`，使用共享的只读 `DOCREADER_BUNDLED_TOKEN_FILE`，仅允许该测试服务名。 |
| TestLiveMarkdownImageBoundaries | `./docreader/client` | `DOCREADER_REQUIRE_LIVE_TESTS=true`，另配隔离服务的 `DOCREADER_TEST_ADDR` 和 `DOCREADER_TEST_TOKEN`。 |
| TestMinIOStorageIntegration | `./internal/application/service` | 变量前缀 `WEKBGO_TEST_MINIO_`。`ENDPOINT` 和 `PEER` 填两个不同的 `127.0.0.1:端口`，共用 `ACCESS` 与 `SECRET`。首个实例另配 `NEXT_ACCESS` 和 `NEXT_SECRET`，有权访问相同测试桶。 |
| TestQdrantCollectionIsolation | `./internal/application/repository/retriever/qdrant` | `WEKBGO_RETRIEVER_TEST_QDRANT_PORT` 指定本机 gRPC 端口。 |
| Integration | `./internal/application/repository/retriever/neo4j` | `WEKBGO_NEO4J_TEST_URI` 指向仅监听本机的临时 Bolt 服务，启用 APOC，关闭认证。 |

## 回退和清理

当前代码会初始化或升级数据库。对比旧版本时，分别从同一份测试备份恢复到两个独立项目，使用不同端口和卷。不要让旧程序写入已升级的库。SQLite 测试使用[独立覆盖文件](#sqlite-与内存队列)，不会启动 PostgreSQL 和 Redis。

确认项目名为 wekbgo-e2e 后，仅对该项目执行 dc down -v。移除本地 tests/e2e/.env.e2e 后，下次初始化会生成全新凭证。
