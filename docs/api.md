# WeKBGo API 手册

[文档中心](README.md) · [全部 REST 接口](api-index.md) · [接入示例](integrations.md) · [Swagger JSON](swagger.json) · [Swagger YAML](swagger.yaml)

## 地址与版本

默认部署的后端地址为 `http://localhost:18081`。REST 接口以 `/api/v1` 开头。经网关接入时，保留服务前缀，例如 `https://kb.example.org/wekbgo/api/v1`。下文除「根路径与文件访问」和 MCP 传输地址外，均省略此前缀。路径里的 `{id}` 需要替换为相应资源的 ID。

- 查找具体操作和密钥能力，请打开[接口索引](api-index.md)。
- 在 Apifox、Postman 或 Swagger Editor 中导入 Swagger 2.0 的 JSON 或 YAML 文件。导入后检查环境地址，确保最终请求只包含一次 `/api/v1`。契约版本 `1.0` 与产品发版号独立。
- 离线查阅参数和响应，安装[前端依赖](../CONTRIBUTING.md#本地开发)后，在仓库根目录执行 `node scripts/build-api-docs.mjs --html api.html`，用浏览器打开生成的单文件。页面不发送请求。非发布模式还可访问后端 `/swagger/index.html`，请勿向公网开放调试界面。

## 选择凭据

| 场景 | 请求头 | 授权范围 |
| --- | --- | --- |
| 用户操作 | `Authorization: Bearer <用户令牌>` | 当前用户的角色、管理权限和库内授权 |
| 个人应用或服务账号 | `X-API-Key: <应用密钥>` | 绑定的角色、操作、库范围、发布状态和密钥能力 |
| 应用代用户调用 | 应用密钥与 `X-External-User-Token` | 同时检查应用授权和映射用户权限，见[签名字段](integrations.md#应用代用户调用) |
| 平台运维 | `X-API-Key: <平台密钥>` | 仅限平台密钥允许的运维操作 |
| MCP 客户端 | `Authorization: Bearer <端点令牌>` | 指定端点的有效期、角色、库、工具和限流配置 |

每次只使用一种主凭据。服务端保存密钥和刷新令牌，避免写入浏览器地址、日志、示例文件或源码。传输真实凭据时使用 HTTPS。用户创建密钥和端点前，请先[配置角色授权与对外发布](permissions.md#给应用和-mcp-客户端授权)。

Swagger 的 `security` 数组列出可选认证方式。`Bearer` 表示用户会话，`ApiKeyAuth` 表示可使用 `X-API-Key`。扩展字段 `x-api-key.scope` 区分 `application` 和 `platform`，`anyOf` 是该操作可接受的能力，至少满足一项。导入工具可能忽略扩展字段，可对照[接口索引](api-index.md)。通过凭据检查后仍需满足资源权限和管理权限。例如，`DELETE /knowledge-bases/{id}/knowledge` 清空库内文档，只接受用户令牌。

| 范围 | 能力 | 用途 |
| --- | --- | --- |
| 应用 | `retrieve` | 浏览、检索、访问获准的资源 |
| 应用 | `ingest` | 导入、更新和删除内容 |
| 应用 | `manage_kbs` | 创建与配置知识库 |
| 应用 | `manage_datasources` | 管理数据源与同步 |
| 应用 | `manage_iam` | 管理授权与身份 |
| 平台 | `manage_models`、`manage_vector_stores`、`manage_storage_backends` | 分别管理模型、向量存储和文件存储 |
| 平台 | `system_settings_read`、`system_settings_manage` | 读取或管理系统设置 |
| 平台 | `system_runtime_read`、`system_runtime_manage` | 查看运行状态或管理任务 |
| 平台 | `system_audit_read` | 查看系统审计日志 |

### 管理权限

使用用户令牌时，以下入口要求系统管理员身份。个人密钥在 `/me/api-keys` 管理。使用平台密钥时，只有索引中明确列出平台密钥且具备对应能力的操作可用。

| 入口 | 要求管理员身份的操作 |
| --- | --- |
| `/api-keys`、`/system/admin`、`/model-channels` | 这些路径及其下属操作 |
| `/storage-backends` | 除 `GET /storage-backends/options` 外的存储管理操作 |
| `/models` | 创建、更新、删除、复制和调试模型 |
| `/model-governance` | 查询用量、读取或更新预算与备选模型策略。仅接受系统管理员的用户令牌 |
| `/initialization` | 远程模型、向量、重排、语音和多模态测试及 `/initialization/extract` 下的操作 |
| `/vector-stores` | 创建、更新、删除和测试向量存储 |
| `/system` | 查询 `/system/info`、检测解析引擎、重连 DocReader、检查存储引擎连接 |

模型连通性测试返回 HTTP 200 时仍需查看 `data.available`，多模态测试查看 `data.success`。重连 DocReader 时检查 `code`，连接成功为 0，失败为 1。

用 `GET /model-governance/usage` 查询用量，`start` 和 `end` 按 UTC 日期填写，格式为 `YYYY-MM-DD`。更新策略前先用 `GET /model-governance/policy` 读取当前配置，再向同一路径 `PUT` 包含原 `revision` 的完整策略。收到 409 时重新读取、核对差异后再提交。

### 登录与刷新

`GET /auth/config` 查询注册策略，`GET /auth/oidc/config` 查询单点登录配置。使用 OIDC 时让浏览器访问 `GET /auth/oidc/start`，授权回调由服务端处理。`POST /auth/auto-setup` 仅供 Lite 桌面端使用，需要 `X-WeKBGo-Desktop-Token`。

本地账号调用 `POST /auth/login`，以 `application/json` 发送以下结构。示例中的账号、密码、ID 和返回值均为演示数据。

```json
{"email":"reader@example.org","password":"<用户密码>"}
```

1. 取成功响应顶层的 `token` 作为用户令牌，保存 `refresh_token`。调用 `GET /auth/me` 确认身份。
2. 访问令牌过期后，向 `POST /auth/refresh` 发送 `{"refreshToken":"<刷新令牌>"}`。用响应顶层的 `access_token` 和 `refresh_token` 一起替换旧值。并发请求共享同一次刷新结果。
3. 刷新失败时重新登录。结束会话调用 `POST /auth/logout` 并清除客户端凭据。`POST /auth/me/close` 会注销账号，切勿用作登出。

## 查看本人权限

两个接口仅接受网页登录令牌，服务端根据会话确定用户，响应禁止缓存。`GET /me/access-summary` 返回判定时间、系统管理员身份、未撤销的角色分配和可见知识库分级统计。`GET /me/knowledge-base-permissions` 同时返回本次查询的概览、动作目录和分页明细。

| 查询参数 | 说明 |
| --- | --- |
| `page`、`page_size` | 从第 1 页开始，默认每页 20 条，最多 100 条 |
| `keyword` | 按知识库名称进行不区分大小写的子串匹配 |
| `level` | `read`、`write`、`manage`、`full`、`custom`，见[等级规则](permissions.md#查看我的权限) |
| `source` | `role`、`direct`、`owner`、`all_users`、`system_admin`。`assigned` 匹配含角色授权、直接授权或所有者身份的库 |
| `role_id` | 仅筛选该角色实际贡献权限的库。可省略来源或搭配 `role`、`assigned`。无匹配时返回空列表 |

例如，`GET /me/knowledge-base-permissions?level=write&source=role` 列出角色参与授权且最终等级为读写的库。`total` 为匹配库数，`knowledge_base_stats` 为筛选前统计。每个库的 `allowed_actions` 包含全部有效动作，`sources` 按来源保留重叠动作。角色来源通过同一响应的 `roles` 解析。`expires_at` 为空表示无固定到期时间。各次请求独立计算，以 `evaluated_at` 为准。

## 读取、检索与写入

[可直接执行的 Bash 示例](integrations.md#使用个人-api-key-检索文档)涵盖读库、查询和上传。下面列出接入过程中需要区分的请求与结果。

### 获取可见知识库

`GET /knowledge-bases` 返回当前身份可见的库，`creator=mine` 或 `creator=others` 按创建者过滤。用 `data[].id` 标识库，`allowed_actions` 判断可用操作。

个人收藏只接受用户令牌。使用 `GET /user/favorites?type=kb` 读取收藏记录，按 `resource_id` 与可见库取交集。发送 `POST /user/favorites` 和请求体 `{"type":"kb","id":"知识库 ID"}` 添加收藏，目标不可见时返回 404。用 `DELETE /user/favorites/kb/{id}` 取消收藏，失去权限后仍可移除记录。重复添加保留首次收藏时间。

旧版 `PUT /knowledge-bases/{id}/pin` 已移除，知识库响应不再包含 `is_pinned` 和 `pinned_at`。应用密钥不能管理个人收藏。

`GET /knowledge-bases?search_scope=true` 只返回允许检索的库。该模式采用精简响应，示例如下。

```json
{"success":true,"data":[{"id":"kb-01","name":"工程手册","allowed_actions":["kb.view","search.execute"],"search_group":1}]}
```

相同 `search_group` 的库可合并检索。无分组的库不限制组别。编号只在当前响应内有效。若目标跨组或超过 32 个库，先让用户缩小范围，不要直接混排多个请求的分数。

### 统一检索与评测

统一入口 `POST /api/v1/retrieval/search` 支持混合、Wiki、图谱多跳及组合检索。评测接口位于 `/api/v1/knowledge-bases/{id}/evaluations`，API Key 同时需要 `retrieve` 和 `run_evaluations`。完整流程、导入格式、指标与边界见[检索与评测](retrieval.md)，逐项操作见[接口索引](api-index.md)。索引维护和实体关联仅接受用户令牌。

## 查找内容

`POST /knowledge-search` 请求体需要非空 `query` 和 1 至 32 个 `knowledge_base_ids`。可选 `knowledge_ids` 最多 20 项，省略或传空数组可检索整个所选范围。每个文档都应属于目标库。

```json
{"query":"北辰项目什么时候维护","knowledge_base_ids":["kb-01"]}
```

响应中的 `data` 是匹配片段数组。下例仅展示常用字段。用 `knowledge_id` 读取文档，`id` 标识片段。`meta` 可包含检索过程信息。

```json
{
  "success": true,
  "data": [{
    "id": "chunk-01", "knowledge_id": "doc-01", "knowledge_base_id": "kb-01",
    "knowledge_title": "维护计划", "content": "每周三 20:00 至 20:30 维护。", "score": 0.91
  }]
}
```

跨库检索、单库混合检索和 FAQ 检索遇到部分后端失败时，仍可返回 HTTP 200 和可用结果，同时返回 `"meta":{"partial":true,"failed_store_count":1,"incomplete_reason":"store_failure"}`。计数按失败的检索实例去重，不包含实例 ID、地址或原始错误。重排诊断仍在 `meta.rerank`。MCP 的 `search_knowledge` 和 `grep_chunks` 在 `structuredContent.meta` 中提供同样的部分失败标识。

完整召回没有命中时不返回这三个字段；没有重排诊断时也省略 `meta`。若结果为空但 `partial=true`，只能说明成功执行的部分没有命中。多实例召回全部不可用时返回错误码 `2201`，不作为零命中处理。

| 目标 | 调用方式 |
| --- | --- |
| 单库混合检索 | 推荐 `POST /knowledge-bases/{id}/hybrid-search`，在 JSON 中传 `query_text`。同路径的 GET 也读取 JSON 请求体，部分客户端会丢弃该请求体 |
| 知识图谱 | `GET /knowledge-bases/{id}/graph/overview` 查看实体概览，`POST /knowledge-bases/{id}/graph/search` 按实体名称搜索 |
| 问答库检索 | `POST /knowledge-bases/{id}/faq/search`，例如 `{"query_text":"如何申请权限","match_count":5}` |
| Wiki | `GET /knowledge-bases/{id}/wiki/pages` 获取列表，`GET /knowledge-bases/{id}/wiki/pages/{slug}` 读取页面。多段路径保留分隔符 |

### 图谱与旧接口迁移

单库接口使用 `/api/v1/knowledge-bases/{id}` 前缀。以下路径均相对此前缀。

| 用途 | 请求 | 结果 |
| --- | --- | --- |
| Wiki 引用 | `GET /wiki/graph?mode=overview` | 页面节点和页面之间的引用 |
| 实体概览 | `GET /graph/overview` | 最多 50 个实体、100 条有向关系、20 个来源片段 |
| 实体搜索 | `POST /graph/search`，提交 `{"query":"泄漏"}` | 按区分大小写的实体名子串匹配，并返回一跳邻居 |

实体接口需要知识库读取与检索权限。应用密钥需要 `retrieve` 和目标库授权。读取 `data.entities`、`data.relationships` 和 `data.source_chunks`，用 `source_id`、`target_id` 连接实体，用 `source_chunk_ids` 定位来源。结果仅包含来源校验通过的实体。遇到 `data.meta.truncated=true` 时，可从 `truncation_reasons` 查看限制原因。概览是局部样本，不能据此统计全库。

自 v0.10.15 起，旧的 `/knowledgebase/{kb_id}/wiki/…` 与 `/knowledge-bases/{id}/graph-search` 仍可用。迁移时分别替换为 `/knowledge-bases/{id}/wiki/…` 和 `/knowledge-bases/{id}/graph/search`。HTTP 方法、请求体和授权要求沿用原约定。跨库 `POST /wiki-search` 保持原路径。

### Wiki 文档进度与重试

1. 调用 `GET /knowledge-bases/{id}/wiki/documents?status=failed` 查询失败文档，部分完成的文档使用 `status=partial`。默认每页 20 条，`page_size` 上限为 100。使用应用密钥时需要 `retrieve`。
2. 向 `POST /knowledge-bases/{id}/wiki/documents/retry` 提交 `{"knowledge_ids":["文档 ID"]}`，单次选择同库的 1 至 100 份文档。需要写入权限，应用密钥还需 `ingest`。
3. 成功后从 `data.requeued` 读取重新排队的数量，再查询文档进度。收到 409 时刷新文档状态并重新选择。若返回 503 且提示重试任务已保存，可再次提交相同选择以唤醒调度。

### 上传与异步任务

向 `POST /knowledge-bases/{id}/knowledge/file` 提交 `multipart/form-data`，文件字段为 `file`。由客户端生成带边界的 Content-Type。以返回的 `data.id` 查询 `GET /knowledge/{id}`，上传和读取分别需要 `ingest` 和 `retrieve`。轮询应设置间隔和超时。

| `data.parse_status` | 处理方式 |
| --- | --- |
| `pending`、`processing` | 等待排队、解析或索引完成 |
| `finalizing` | 主解析完成，可进行向量检索，摘要等后续任务仍在执行 |
| `completed` | 处理完成 |
| `failed`、`cancelled` | 停止轮询，检查失败原因或取消记录 |
| `deleting` | 文档正在删除，停止后续写入 |

用 `GET /knowledge/{id}/stages` 查看处理阶段，`GET /knowledge/{id}/spans?attempt=2` 查询指定尝试，省略 `attempt` 查看最新记录。按库重新解析可用 `POST /knowledge-bases/{id}/knowledge/{knowledge_id}/reparse`。文档 ID 与任务 ID 分开保存。

`POST /knowledge-bases/{id}/rebuild-index` 默认用 `reparse` 重新解析全库。传 `{"mode":"reembed"}` 可利用已有分块和问题重建向量索引。响应 `data.task_ids` 是任务数组，每批最多处理 200 个文档。

`reembed` 仅支持内置 PostgreSQL 和 SQLite，按每窗最多 100 个分块事务替换。当前窗口写入失败会保留该窗口的旧索引，不回滚已经提交的其他窗口。外置或混合配置中有不支持原子替换的引擎时，接口在入队前返回 HTTP 409，不删除旧索引。请先备份，再使用对应引擎的维护工具。已被知识库引用且维度已确定的向量模型，修改维度也会返回 HTTP 409。

| 任务 | 进度接口 |
| --- | --- |
| 复制知识库 | `GET /knowledge-bases/copy/progress/{task_id}` |
| 移动文档 | `GET /knowledge/move/progress/{task_id}` |
| 导入问答 | `GET /faq/import/progress/{task_id}` |

### 文档更新与版本

创建文档库时可传 `update_threshold`。PUT 使用 `config.update_threshold`，PATCH 使用顶层 `update_threshold`。更新时省略保留原值，`null` 恢复跟随系统，整数 1 到 100 为自定义值。库详情的 `effective_update_threshold` 返回生效值。系统设置键为 `document_update.default_threshold`，默认 80。该设置独立于检索阈值。普通文件上传的可选字段见[接入示例](integrations.md#文件上传与重复处理)。

以下路径相对于 `/knowledge-bases/{id}`，仅接受用户令牌。文档限于同库、已解析完成的本地文件。

| 请求 | 参数与结果 |
| --- | --- |
| `GET /document-updates` | `tab=pending`、`history`、`tasks` 返回 `items` 和 `total`。`summary` 返回 `pending` 数量。默认每页 20 项，`size` 最大 100。`from`、`to` 按上传时间过滤，`detected_from`、`detected_to` 按检测时间过滤。时间为 RFC 3339，含起点，不含终点。 |
| `POST /document-updates/detect` | 例如 `{"mode":"quick","threshold":85,"folder":"产品","knowledge_ids":["文档ID"]}`。范围取交集，省略范围则扫描全库。最多指定 1000 个 ID。返回新增任务数。 |
| `GET /document-updates/compare` | 传 `source` 和可选的 `target`，返回文档名、修订标识、人工修订状态及候选项。仅深度检测命中所选目标且两侧修订有效时返回 `blocks`，含两侧分块序号、文本和该组相似度。`has_history=true` 的来源不可归入。 |
| `POST /document-updates/batch` | 传 `action` 和 `items`，如 `{"action":"keep","items":[{"id":"记录ID","revision":1}]}`。逐项读取 `success` 和失败时的 `error`。 |
| `GET /knowledge/{knowledge_id}/versions` | `page` 从 1 开始，每页 20 个版本。返回 `versions`、`total`、`current_name` 和 `revision`。传 `number` 时另返回 `text` 和 `current`，用于左右对比。 |
| `POST /knowledge/{knowledge_id}/versions` | 以 multipart 提交 `file`、`target_revision` 和可选的 `note`。重试同一文件时复用 `detection_batch_id` 与 `upload_item_id`，已发布的任务返回目标文档。接受后异步解析并发布，任务状态以检测任务列表为准。 |
| `GET /knowledge/{knowledge_id}/versions/{number}/download` | 下载指定版本的原件。 |
| `POST /knowledge/{knowledge_id}/versions/{number}/restore` | 传 `target_revision`，返回恢复后的新版本号。 |

待处理列表的 `has_blocks` 表示首选目标是否有深度检测的匹配分块。切换目标后以返回的 `blocks` 为准。每篇文档最多均匀抽取 24 个去重后的有效片段，语义匹配线为余弦相似度 0.88。每个命中的来源片段展示最相近的目标片段，分块编号从 1 开始。双向覆盖率按各方命中的抽样片段字数占比计算。未命中分块时覆盖率为 `null`，不返回全文。历史版本按行比较，独立于更新检测。

批量处理每次最多 100 项。`keep` 保留独立文档，`ignore` 忽略重复原件，`redetect` 重新检测正文，`retry` 和 `cancel` 针对任务。`merge` 只接受一项，需同时提交 `target_id` 和 `target_revision`。直接指定来源时使用 `source_id` 和 `source_revision` 代替建议的 `id` 和 `revision`。修订冲突时先刷新并重新对比。按[文档更新权限](permissions.md#文档更新权限)检查操作。批量接口收到 HTTP 200 后仍需逐项处理失败。`has_history` 表示来源已有历史，`conflict` 表示修订冲突，`unavailable` 表示文档或记录已失效，`forbidden` 表示权限不足，`invalid` 表示操作无效，`failed` 表示执行失败。处理记录中的 `target_name` 和 `similarity` 对应实际选择，手动归入没有评分时返回 `null`。深度检测的 `text_only` 表示仅使用正文，`partial_semantic` 表示部分候选的向量比较失败。

原件下载按当前库授权，使用 `Content-Disposition` 提供文件名。版本历史不包含存储路径、原件指纹或快照二进制。上传响应沿用普通上传的字段可见性规则。

## 响应与错误

先检查 HTTP 状态和 Content-Type，再按接口声明读取正文。常见成功结构为 `{"success":true,"data":...}`，部分操作只返回 `success` 或 `message`。认证、系统设置和任务接口可能直接返回对象，部分系统操作使用 `code`、`msg` 和 `data`。下载、重定向、HEAD 和无正文响应无需解析 JSON。

列表按照各操作声明传 `page` 和 `page_size`，从第 1 页开始。根据返回的 `total`、`has_more` 或空页停止翻页。部分接口把分页信息放在 `data` 内，具体层级见响应模型。客户端应允许未知字段，动态配置和第三方数据的键取决于所选服务。

业务错误示例为 `{"success":false,"error":{"code":1000,"message":"参数错误"}}`，`error.details` 可选。认证、Wiki 等接口也可能返回 `{"error":"..."}`。不要依赖错误文案做分支判断。

| HTTP 状态 | 建议处理 |
| --- | --- |
| 400 | 检查字段名、类型、必填项和范围 |
| 401 | 检查凭据，用户令牌过期时尝试刷新 |
| 403 | 检查凭据类型、能力、绑定角色、库内动作、对外发布和管理权限 |
| 404 | 检查路径和当前身份可见的资源。临时链接失效时重新申请 |
| 409 | 处理重复上传或并发修改，读取最新状态后再决定是否提交 |
| 429 | 降低频率，按服务返回的等待时间或指数退避重试 |
| 500、502、503 | 记录请求时间和操作，检查后端依赖。写入超时先确认是否已生效 |
| 507 | 检查存储空间和配额 |

## 根路径与文件访问

下表从服务根地址开始拼接，保留网关部署前缀。涉及签名的链接按服务返回值原样使用，勿自行拼接或记录到日志。

| 方法与路径 | 条件及结果 |
| --- | --- |
| `GET /health` | 无需认证。正常返回 200 和 `{"status":"ok"}`，仅用于进程存活检查 |
| `GET /files?file_path=...` | 使用用户令牌或限定库范围且具备 `retrieve` 的应用密钥。对文件引用进行 URL 编码，服务端校验权限后返回文件流 |
| `GET /r/{token}`、`HEAD /r/{token}` | 启用资源目录时可用。临时授权链接允许读取或检查文件，失效时返回 404 |
| `POST /mcp/{endpoint_id}`、`GET /mcp/{endpoint_id}`、`DELETE /mcp/{endpoint_id}` | 启用 MCP 服务时按 Streamable HTTP 协议处理。由客户端管理协议协商与会话 |

REST 内的 `GET /files/presigned-preview` 只接受用户令牌，查询参数为 `file_path`。已有签名链接使用 `GET` 或 `HEAD /files/presigned`，包含 `file_path`、`expires` 和 `sig`。阅读检索片段和下载原件分别授权。

## MCP 工具

通过 `GET /mcp-endpoints` 管理端点列表，创建或轮换时立即保存明文 `data.token`。按[连接步骤](integrations.md#连接-mcp-客户端)配置服务返回的 `data.path` 和端点令牌。初始化后先执行 `tools/list`。`GET /mcp-endpoints/tools` 是管理端配置目录，当前服务注册了下表 11 个工具，目录中的 `ask` 尚未注册。每个端点可用的子集以实际 `tools/list` 为准。

| 工具 | 必填参数 | 可选参数与限制 | 动作 |
| --- | --- | --- | --- |
| `list_knowledge_bases` | 无 | 列出端点范围内的库 | `kb.view` |
| `search_knowledge` | `query` | `mode` 默认 `hybrid`，可选 `semantic`、`keyword`。`limit` 默认 10，最大 30。`knowledge_base_ids` 限库，`knowledge_ids` 传入时为 1 至 100 个文档 ID | `search.execute` |
| `grep_chunks` | `query` | 忽略大小写的正则检索。可选 `knowledge_base_ids`、`limit`，默认 10，最大 30 | `search.execute` |
| `list_documents` | `knowledge_base_id` | `keyword` 过滤标题，`page` 从 1 开始，`page_size` 默认 20，最大 100 | `asset.view` |
| `read_document` | `knowledge_id` | `offset` 从 0 开始，`limit` 默认 20，最大 100。指定 `query` 时最多命中 20 处并附上下文，忽略 `limit`。截断时用 `next_offset` 继续 | `asset.view` |
| `wiki_search` | `query` | `regex`、`knowledge_base_ids`、`limit`，默认 10，最大 50 | `search.execute` |
| `wiki_read_page` | `slug` | 多库同名时补充 `knowledge_base_id` | `asset.view` |
| `wiki_index` | `knowledge_base_id` | `limit` 为每类页面上限，默认 50，最大 200 | `asset.view` |
| `add_document` | `knowledge_base_id`、`title`，另传 `content` 或 `url` | Markdown 可传 `publish`，默认发布。URL 异步解析 | `asset.upload` |
| `update_document` | `knowledge_id`、`content` | 替换 Markdown 正文，`title` 可选，`publish` 默认开启，异步更新索引 | `content.edit` |
| `delete_document` | `knowledge_id` | 永久删除文档和索引，调用前确认目标 | `content.delete` |

以下为初始化后 `tools/call` 的 JSON-RPC 请求体示例。先通过 `list_knowledge_bases` 取得当前端点可用的 ID。客户端需同时处理协议错误和工具结果中的 `isError`。

```json
{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"search_knowledge","arguments":{"query":"维护时间","knowledge_base_ids":["kb-01"],"limit":5}}}
```
