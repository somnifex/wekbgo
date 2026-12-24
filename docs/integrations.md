# 接入 REST API 与 MCP

[文档中心](README.md) · [权限配置](permissions.md) · [Swagger JSON](swagger.json) · [Swagger YAML](swagger.yaml)

应用自己发起 HTTP 请求时使用 REST API。支持 Streamable HTTP 的 MCP 客户端可直接连接 MCP 端点。两种方式各自使用凭据，并独立检查知识库授权。

## 用应用 API Key 检索文档

以下示例在 Bash 中执行，使用[首库教程](getting-started.md)中的「工程手册」。先在 API 集成页创建应用 Key，限定目标知识库并勾选 `retrieve`。在该库的「访问权限」中给这个 Key 授予 `retrieve`，开启对外发布。应用只应在服务端保存密钥。

### 1. 查看可用知识库

```bash
API=http://localhost:18081/api/v1
read -rsp '输入应用 API Key ' WEKBGO_API_KEY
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
  --data "{\"query\":\"北辰项目什么时候维护\",\"knowledge_base_ids\":[\"$KB_ID\"],\"knowledge_ids\":[]}"
```

检查结果中是否有目标文档的维护时间。`query` 不能为空。一次可指定 1 至 32 个知识库，库之间需使用兼容的向量模型。`knowledge_ids` 最多指定 20 个文档，空数组表示不按文档过滤。处理器允许省略该字段，当前生成的 Swagger 将它列为必填，因此示例显式发送空数组。

服务端会先核对全部目标库。不要依靠返回结果推断无权访问的库是否存在。正文命中也不会自动授予原件访问权限。

### 3. 按需开放上传

上传会创建内容。请在测试库操作，另给 Key 开启 `ingest` 能力，并把该库的集成级别设为 `maintain`。使用本地已有文件，表单字段名为 `file`。

```bash
FILE=./maintenance.md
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
| `GET /api/v1/mcp-endpoints` | 仅限登录的系统管理员，且须拥有所有目标库的 `kb.key.manage` |

应用 Key 使用 `X-API-Key`，用户登录态使用 `Authorization: Bearer <用户令牌>`，同一请求只能使用一种凭据。平台 Key 仅用于系统运维。代用户调用时，先为该应用配置签名密钥和外部标识到有效本地账号的映射，再传入 `X-External-User-Token`。令牌使用该应用的签名密钥按 `HS256` 签发，`aud` 取 `wekbgo:application:<应用 Key 的数字 ID>`，例如 `wekbgo:application:42`。`sub` 填写已映射的外部用户标识，`iat` 和 `exp` 使用 Unix 秒时间戳，有效期不超过五分钟。服务端同时检查应用授权和对应账号的库权限。

## 连接 MCP 客户端

1. 在 MCP 服务页创建端点，选择允许访问的库和工具。只做检索时先启用列库与检索工具。
2. 在目标库的访问权限中为该端点授予 `retrieve` 并启用发布。
3. 在客户端选择 Streamable HTTP，粘贴服务页生成的 URL，路径形如 `/mcp/{endpoint_id}`。配置 `Authorization: Bearer <端点令牌>`。不要把令牌放入 URL，也不要复用 REST API Key。
4. 先调用 `list_knowledge_bases`，再用 `search_knowledge` 查询样例。若端点允许，可用 `grep_chunks` 按字面查找。`read_document` 还需要读取级别和相应工具权限。

修改端点时同时检查原有范围和新范围。端点在提交期间发生变化时，重新加载后再确认。删除最后一个目标库会自动停用端点。空范围端点只能查看和删除，恢复接入须新建端点并由库所有者授权。

子路径部署需保留网关前缀。客户端只能使用端点已启用的工具，最终操作还受知识库级别约束。

完整 REST 契约见本文顶部两个文件。默认 `GIN_MODE=release` 不挂载 Swagger UI。非发布模式可在后端的 `/swagger/index.html` 查看，勿向公网开放调试界面。
