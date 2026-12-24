# 数据源同步

[文档中心](../../docs/README.md) · [新增连接器](#新增连接器) · [飞书限流与重试](#飞书限流与重试) · [接口契约](../../docs/swagger.yaml)

数据源绑定目标知识库。管理员配置连接凭据与资源范围，可手动触发或由调度器触发同步。同步服务读取来源、处理增量和删除、写入知识条目，随后交给文档解析和索引流程。同步任务成功与文档已可检索需要分别确认。

## 接入点

| 关注点 | 代码 |
| --- | --- |
| 数据源配置、资源、同步游标与日志 | [types/datasource.go](../types/datasource.go) |
| 连接器接口、可选流式接口与元数据 | [connector.go](connector.go) |
| 实际启用的连接器 | [容器注册](../container/container.go) · [各平台实现](connector) |
| 定时触发、任务和持久化 | [调度器](scheduler.go) · [服务](../application/service/datasource_service.go) · [仓储](../application/repository/datasource_repo.go) |
| HTTP 与前端调用 | [路由](../router/routes_infra.go) · [前端 API](../../frontend/src/api/datasource/index.ts) |

当前注册了飞书和 Lark 的知识库与云盘、Notion、Confluence、语雀、钉钉、IMA、RSS、GitLab、Seafile 和 Nextcloud。类型常量可能多于实际注册的实现。部署时用 `GET /api/v1/datasource/types` 核对可选项。

## 调试顺序

1. 先验证凭据并列出允许访问的资源。分层选择器要验证根节点、子节点和已选资源的祖先定位。凭据和用户正文不得写入调试记录。
2. 从少量样本开始同步。对比同步日志的新增、更新、删除、跳过与失败数量，再检查目标库的处理状态和正文命中。
3. 重复同一批输入，检查游标是否正确推进、未变更内容是否重复入库。模拟超时、部分失败和重试，确保不会把不完整的枚举当成整批删除。
4. 需要扩展时，分别评估 webhook、冲突处理、跨实例限流、时区调度、监控、筛选、转换和跨来源去重。以连接器已经实现的能力为准。

## 新增连接器

1. 在 [datasource.go](../types/datasource.go) 声明类型。用稳定的外部 ID 对账，明确父子关系、修改时间、删除标记和游标含义。标题变化不能导致重复入库。凭据交由现有管理流程保存，日志和错误响应中不得包含凭据原文。
2. 按 [Connector](connector.go) 实现客户端和条目转换。参考 [RSS](connector/rss) 和[公共 HTTP 客户端](httpclient.go)，为每页请求传递上下文，处理取消、限流和令牌刷新。OAuth 来源还要验证最小授权范围、授权失效和刷新失败。
3. 在[容器](../container/container.go)注册实例，补齐连接器元数据、凭据字段、[前端接口](../../frontend/src/api/datasource/index.ts)和资源选择器。用上方的类型接口核对注册结果。

| 方法 | 应检查的行为 |
| --- | --- |
| `Type` | 与类型常量和注册名称一致 |
| `Validate` | 核验连接、凭据及所选资源。若发现资源前只能验证凭据，可另实现 `ValidateCredentials` |
| `ListResources` | 空 `parentID` 取根，非空值仅取直接子节点。扁平来源对子节点请求返回空结果 |
| `ResolveResourceAncestors` | 返回展示已选节点所需的祖先 ID 集合并去重，扁平来源返回空集 |
| `FetchAll` | 覆盖选定资源的完整分页，返回标准化条目 |
| `FetchIncremental` | 从传入游标获取变化，返回条目和下次可用的游标 |

### 游标与重试

对于大规模来源，可选实现 `StreamingConnector`。逐项调用 `Emit`，在页边界写入 `Checkpoint`。检查点必须是完整、可恢复的快照，消费者须在调用期间同步序列化，不能保留后续会被修改的游标引用。

- 默认遇到 `Emit` 错误即停止。只有各条目进度相互独立，且实现声明支持单项失败隔离时，才能对 `ErrItemIngestFailed` 保留失败项原游标并继续其余条目。
- 全量重拉且需保留旧游标用于删除对账时，参考 `FullStreamingConnector`。对需要在非流式全量完成时返回游标的来源，参考 `FullSyncWithCursor`。
- 区分凭据无效、权限不足、限流、网络故障、空结果和真实删除。有限重试需尊重取消信号与上游等待时间。

只有完整、可信的枚举结果才能用于删除对账。用模拟服务覆盖空页、重复页、增删改、取消、限流、游标恢复和部分失败，运行 `go test -mod=readonly -count=1 ./internal/datasource/...`。再在专用测试库验证重复同步、撤权和检索结果，确认其他库未被写入。

## 飞书限流与重试

创建导出任务、轮询导出进度、下载导出文件和列出 Wiki 节点分别限速。同一后端进程中，使用相同 API 主机和 App ID 的数据源与重试任务共享各自的额度。更换文档令牌、导出票据或请求参数不会增加额度。多实例部署时按同一应用的总流量核算配额。

| 环境变量 | 默认值 | 含义 |
| --- | --- | --- |
| `FEISHU_API_REQUESTS_PER_MINUTE` | `80` | 每种限速接口均匀发出请求，默认间隔 750 毫秒，空闲时不积攒突发额度 |
| `FEISHU_RATE_LIMIT_RETRY_WAIT` | `10s` | 响应没有有效重试时间时的等待时间 |
| `FEISHU_RATE_LIMIT_MAX_WAIT` | `5m` | 单次等待的上限，包括响应头给出的时间 |
| `FEISHU_EXPORT_MAX_POLLS` | `30` | 每个导出任务最多查询的次数，接口重试不额外计数 |
| `FEISHU_EXPORT_POLL_INTERVAL` | `2s` | 导出仍在处理时，两次查询之间的间隔 |

次数用正整数，时间用正的 Go duration。无效值回退到默认值。实现见[请求限流](connector/feishu/core/request_limits.go)与[导出客户端](connector/feishu/core/client.go)。

- **隔离范围**　其他接口保持原有请求节奏，触发限流后按 HTTP 方法和标准化路径分别等待。同一接口的文档令牌、表 ID、单元格范围和查询参数共享等待时间。媒体、文件、文档块、原文、多维表字段和记录、表格、文件夹及 Wiki 的不同接口各自计时。未知路径按服务、版本和资源前缀处理。
- **重试条件**　JSON 请求在 HTTP 429 或带飞书错误码 `99991400` 的 HTTP 400、200 时重试。下载请求在 HTTP 429 或带该错误码的 HTTP 400 时重试，错误正文仍有大小限制。普通权限或校验错误直接返回。
- **等待时间**　取 `x-ogw-ratelimit-reset` 与 `Retry-After` 中较长的有效值，后者也接受 HTTP 日期。每个请求最多重试三次。无有效提示时默认三次共等待约 30 秒，共享限流可能延长总等待时间。重试用尽后，后续访问同一接口仍受等待限制。任务可在等待期间取消。
- **导出与刷新**　以轮询次数控制导出进度检查。等待与重试受调用上下文的总时限约束，等待限流期间不另建任务。轮询次数耗尽时返回 `feishu_timeout`。等待结束重新检查令牌，刷新后再次排队，避免刷新期间错过新的限流通知。
