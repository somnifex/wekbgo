# 新增数据源连接器

[同步架构与限流](README.md) · [接口定义](connector.go) · [示例实现](connector/rss)

## 1. 先定义资源和身份

在 [datasource.go](../types/datasource.go) 定义稳定的连接器类型，确定外部资源 ID、父子关系、修改时间、删除标记和游标语义。资源 ID 用于增量对账，不能依赖可变标题。平台凭据由现有凭据管理链路保存，不要让客户端日志或错误响应携带原文。

## 2. 实现 Connector

在 `internal/datasource/connector/<类型>` 放置 API 客户端、响应转换和连接器。参考 [HTTP 客户端](httpclient.go)与同类实现，复用请求限制和错误处理。接口签名以 [connector.go](connector.go) 为准。

| 方法 | 应检查的行为 |
| --- | --- |
| `Type` | 与类型常量和注册名称一致 |
| `Validate` | 核验连接、凭据及所选资源。若发现资源前只能验证凭据，可另实现 `ValidateCredentials` |
| `ListResources` | 空 `parentID` 取根，非空值仅取直接子节点。扁平来源对子节点请求返回空结果 |
| `ResolveResourceAncestors` | 返回展示已选节点所需的祖先 ID 集合并去重，扁平来源返回空集 |
| `FetchAll` | 覆盖选定资源的完整分页，返回标准化条目 |
| `FetchIncremental` | 从传入游标获取变化，返回条目和下次可用的游标 |

分页请求传递调用上下文，处理取消、令牌刷新和限流。上游提供 OAuth 时，分别验证授权失效、刷新失败及最小授权范围。只有获得可信的完整结果时才能推断资源删除。

## 3. 选择重试与流式行为

对于大规模来源，可选实现 `StreamingConnector`。逐项调用 `Emit`，在页边界写入 `Checkpoint`。检查点必须是完整、可恢复的快照，消费者须在调用期间同步序列化，不能保留后续会被修改的游标引用。

- 默认遇到 `Emit` 错误即停止。只有各条目进度相互独立，且实现声明支持单项失败隔离时，才能对 `ErrItemIngestFailed` 保留失败项原游标并继续其余条目。
- 全量重拉且需保留旧游标用于删除对账时，参考 `FullStreamingConnector`。对需要在非流式全量完成时返回游标的来源，参考 `FullSyncWithCursor`。
- 区分凭据无效、权限不足、限流、网络故障、空结果和真实删除。有限重试需尊重取消信号与上游等待时间。

## 4. 注册与验证

在[依赖装配](../container/container.go)中注册实例，在[连接器元数据](connector.go)中声明展示及凭据字段，核对[前端 API](../../frontend/src/api/datasource/index.ts)和资源选择器。仅添加类型常量不会启用连接器。

```bash
go test -mod=readonly -count=1 ./internal/datasource/...
```

用模拟服务覆盖空分页、重复页、游标恢复、增删改、限流、取消和部分失败。再用专用测试空间检查端到端同步、重复执行和撤权，确认目标库检索命中正确且不会写入其他租户。
