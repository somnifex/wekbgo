# 接入 REST API 与 MCP

[文档中心](README.md) · [API 手册](api.md) · [接口索引](api-index.md) · [权限配置](permissions.md) · [Swagger JSON](swagger.json) · [Swagger YAML](swagger.yaml)

业务系统可通过 REST API 检索和写入知识库。支持 Streamable HTTP 的 MCP 客户端可直接连接 MCP 端点。两种方式各自使用凭据，并独立检查知识库授权。

## 使用个人 API Key 检索文档

以下示例在 Bash 中执行，使用[首次检索教程](getting-started.md)中的「工程手册」。

1. 为用户分配已开启「允许绑定凭证」的角色。
2. 在目标库的「访问权限 → 角色授权」中授予该角色「查看知识库」「查看文档」「检索知识库」权限，再到「基本信息」开启「允许对外发布」。
3. 在「设置 → API 集成」创建个人密钥，选择该角色和知识库，勾选「检索知识库」（`retrieve`）。应用只在服务端保存密钥。

### 1. 查看可用知识库

```bash
API=http://localhost:18081/api/v1
read -rsp '输入个人 API Key ' WEKBGO_API_KEY
printf '\n'
curl -fsS -H "X-API-Key: $WEKBGO_API_KEY" "$API/knowledge-bases?search_scope=true"
```

从返回的 `data` 数组找到「工程手册」的 `id`。空列表表示当前身份没有可列出的库。先检查发布、库内授权、Key 范围和身份模式。

`search_scope=true` 只列出当前身份可执行 `search.execute` 的库，返回 `id`、`name`、`allowed_actions` 和可选的 `search_group`。同一响应内，分组编号相同的库可以一起检索。未分组的库不限制分组选择。该编号只在本次响应中有效，不能持久化。省略参数会返回常规知识库列表。

超过 32 个库或存在多个模型组时，先筛选并确认目标范围。不要截断列表或将分批返回的分数混排。若范围变化或权限失效，请重新获取候选并再次确认选择。

### 2. 提交查询

```bash
read -rp '输入知识库 ID ' KB_ID
curl -fsS "$API/knowledge-search" \
  -H "X-API-Key: $WEKBGO_API_KEY" \
  -H 'Content-Type: application/json' \
  --data "{\"query\":\"北辰项目什么时候维护\",\"knowledge_base_ids\":[\"$KB_ID\"]}"
```

在返回的片段中查找「周三 20:00 至 20:30」，并核对来源文档。`query` 不能为空。一次可指定 1 至 32 个知识库，库之间需使用兼容的向量模型。`knowledge_ids` 可选，最多指定 20 个文档，省略或传空数组表示不按文档过滤。

服务端会先核对全部目标库。不要依靠返回结果推断无权访问的库是否存在。正文命中也不会自动授予原件访问权限。

### 3. 按需开放上传

上传会创建内容。请在测试库操作，为密钥开启「写入知识库内容」（`ingest`），并为绑定角色授予该库的「上传文档」权限。使用本地已有文件，表单字段名为 `file`。

```bash
FILE=./maintenance.md  # 换成目标库中尚未上传的文件
curl -fsS "$API/knowledge-bases/$KB_ID/knowledge/file" \
  -H "X-API-Key: $WEKBGO_API_KEY" -F "file=@$FILE"
unset WEKBGO_API_KEY
```

上传响应只确认请求受理，待文档处理完成后再检索。排错时可以用 `curl -i` 查看响应状态，不要在共享日志中记录请求头或正文。

## 地址与身份

| 请求 | 用途 |
| --- | --- |
| `GET /api/v1/knowledge-bases` | 当前身份可访问的库 |
| `POST /api/v1/knowledge-search` | 单库或跨库检索 |
| `POST /api/v1/knowledge-bases/{id}/knowledge/file` | 上传文件 |
| `GET /api/v1/knowledge-bases/{id}/faq/entries` | 读取问答条目 |
| `GET /api/v1/knowledgebase/{kb_id}/wiki/pages` | 读取 Wiki 页面列表。注意路径中的单数 `knowledgebase` |
| `GET /api/v1/mcp-endpoints` | 列出当前用户的 MCP 端点 |

| 身份 | 认证方式 |
| --- | --- |
| 个人或服务账号密钥 | `X-API-Key: <密钥>`，按绑定角色和密钥范围授权 |
| 已登录用户 | `Authorization: Bearer <用户令牌>`，使用当前账号的权限 |
| 平台 API Key | 仅用于系统运维，不用于知识库检索 |

同一请求只使用一种主凭据。MCP 客户端使用独立的端点令牌。

### 应用代用户调用

先为应用配置签名密钥，并将外部用户标识映射到有效的本地账号。请求使用应用的 `X-API-Key`，附加 `X-External-User-Token`。服务端同时检查应用和对应用户的权限。

| 签名令牌字段 | 要求 |
| --- | --- |
| `alg` | 使用该应用的签名密钥按 `HS256` 签发 |
| `aud` | `wekbgo:application:<应用 Key 的数字 ID>`，例如 `wekbgo:application:42` |
| `sub` | 已映射的外部用户标识 |
| `iat`、`exp` | Unix 秒时间戳。签发时间不能晚于当前时间，过期时间须晚于签发时间，令牌有效期不超过五分钟 |

## 文件上传与重复处理

`POST /api/v1/knowledge-bases/{id}/knowledge/file` 沿用既有文件上传授权。可在 multipart 表单中增加以下字段。

| 字段 | 取值 |
| --- | --- |
| `detection_mode` | `off` 为默认值，只核对原件与相同正文。`quick` 增加文本相似度检测，`deep` 增加语义覆盖率比较。 |
| `detection_threshold` | 可选整数 1 到 100。按文件类型覆盖时，将该文件的最终阈值填入此字段。省略则跟随知识库和系统设置。 |
| `detection_batch_id` | 同一用户、同一库的一批上传共享一个标识，最长 64 个字符。 |
| `upload_item_id` | 批次内每个文件使用独立标识，最长 64 个字符。重试原文件时复用两个标识。 |

同一库内相同类型的重复原件返回 HTTP 409 和 `duplicate_file`，在文档更新中登记一次。无查看权限时响应隐藏已有文档详情。相似度检测在解析后执行，不影响正常入库，也不会自动覆盖已有文档。应用密钥可按既有上传授权提交这些参数，处理建议和管理版本需使用用户令牌，详见[文档更新与版本](api.md#文档更新与版本)。

## 连接 MCP 客户端

1. 在「设置 → MCP Server」创建端点，绑定有效角色并选择允许访问的库和工具。只做检索时先启用列库与检索工具。
2. 在知识库的「访问权限 → 角色授权」中为端点绑定的角色授予查看和检索权限，在「基本信息」开启「允许对外发布」。
3. 在客户端选择 Streamable HTTP，粘贴服务页生成的 URL，路径形如 `/mcp/{endpoint_id}`。配置 `Authorization: Bearer <端点令牌>`。不要把令牌放入 URL，也不要复用 REST API Key。
4. 先调用 `list_knowledge_bases`，再用 `search_knowledge` 查询样例。若端点允许，可用 `grep_chunks` 按字面查找。`read_document` 还需要文档读取权限和相应工具权限。

修改端点时同时检查原有范围和新范围。端点在提交期间发生变化时，重新加载后再确认。删除最后一个目标库会自动停用端点。恢复接入前需要重新确认角色绑定和可用知识库。

子路径部署需保留网关前缀。客户端只能使用端点已启用的工具，最终操作还受角色和知识库授权约束。

完整 REST 契约见 [Swagger JSON](swagger.json) 和 [Swagger YAML](swagger.yaml)。默认 `GIN_MODE=release` 不挂载 Swagger UI。非发布模式可在后端的 `/swagger/index.html` 查看，勿向公网开放调试界面。
