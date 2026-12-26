# 模型上下文中的临时标识

[文档中心](../../docs/README.md) · [权限判定](../../docs/design/permission-architecture.md#判定顺序) · [排查标识泄漏](#排查标识泄漏)

每次请求创建一个 [Registry](registry.go)，在同一请求的工具调用、结果和历史重放中复用。UUID、Wiki 路径、URL 和 `resource://` 引用可持久化。临时标识仅在当前注册表内有效，工具执行、持久化和展示之前必须还原。工具仍需校验对真实资源的访问权限。

## 编码和还原

1. 注册来源。用 `EncodeTools` 处理工具定义中的路由枚举，在调用模型前执行 `EncodeMessages`。先处理[资源引用](resources.go)，再处理[来源标识](sources.go)，避免把 Wiki 路径中的文档 ID 替换成临时链接。重放工具结果时先收集标识，再编码调用参数，保持编号稳定。
2. 执行工具前用 `DecodeToolCalls` 还原参数。保留 `ModelArguments` 以便核对原始输入。参数中的未知标识应阻止执行，不能当作资源 ID 继续传递。
3. 用 `DecodeResponse` 处理完整回答。流式回答的每个通道分别创建 [StreamDecoder](stream.go)，结束时排空缓冲区，避免截断跨片段的标识。输出中无法解析的来源标识会被丢弃。

## 导航和引用

[来源语法](source_text.go)区分 `kb://N`、`doc://N`、`chunk://N` 和 `url://N`。旧式 `bN`、`dN`、`cN`、`wN` 只在声明过的 ID 字段中作为完整值识别，避免误改正文。普通文本还原为 `wekbgo://kb/<id>`、`wekbgo://doc/<id>`、`wekbgo://chunk/<id>` 或网页地址。

[引用规则](citations.go)要求当前请求有证据。`RegisterContextChunk`、历史引用和工具参数只提供导航。当前检索结果或 `ModelToolResultForTool` 可使同一编号成为可引用证据。回答中有证据的切片展开为引用，其余切片回到所属文档。完整回答和流式回答使用相同规则。

[Wiki 路由](../kbtools/wiki_route_resolver.go)单独记录页面来源。读取时检查所有授权范围，避免缓存掩盖同名页面。修改时必须确定唯一归属，建页可依据链接来源、唯一授权范围或唯一来源文档确定目标。文档或标签受限的 Wiki 和图谱请求仍受 `SearchTargets` 约束，只有明确的整库授权才能访问全库内容。

## 工具参数与 MCP

- [工具策略](tool_policy.go)用 `sourceKeySpaces` 定义字段对应的标识类型，用 `sourceIDKeys` 限定每个工具可用的字段。声明的 ID 字段恢复原值。`database_query.sql` 中的标识也还原为原值，`data_analysis` 使用固定表 `dataset`，只解码 `knowledge_id`。Wiki 问题使用 `iN`，持久资源使用 `res://NNNN`。
- [MCP 桥接](mcp.go)仅对 `discover_mcp_tools.server_id` 和 `call_mcp_tool.tool_ref` 等自有路由字段分配 `msN` 和 `mtN`。目录、工具定义和重放共用注册表。外部 `input_schema` 与结果保持原样。动态工具参数中的显式标识按文本还原，不能从外部字段名猜测 ID 含义。
- `call_mcp_tool.arguments` 允许多一层 JSON 字符串编码，解开后必须是完整对象。先规范化外层对象，再解码资源标识。保留嵌套业务字符串，拒绝数组、`null`、残缺 JSON 和更多编码层。还原后的对象仍需经过路由、校验和审批。
- 开启引用时，[候选来源](mcp_sources.go)从成功的 MCP 结果中提取最多 50 个不同的 HTTP(S) 链接，放入 `external_source_candidates`。不扫描工具定义，也不从文章 ID 推测 URL。候选链接仅说明结果包含该地址，引用时需核实关联内容。没有标识时可使用原始来源链接，不能借用知识库引用。

## 排查标识泄漏

[LeakedIdentifiers](leaks.go)可检查编码后仍出现的 UUID，跳过用户自己输入的内容。已注册的残留通常表示漏掉了一处转换，未注册的残留需追查产生字段的代码。保留 `CompactKnownText` 兜底，直至来源修复且检查持续通过。追踪系统沿用同一份映射，敏感工具仅记录参数名和解析计数。

在仓库根目录运行 `go test -mod=readonly ./internal/modelcontext`，覆盖[注册表](registry_test.go)、[引用](source_text_test.go)、[工具策略](tool_policy_test.go)和 [MCP](mcp_test.go)。
