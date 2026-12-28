# WeKBGo 独立知识库改动方案 · 2026-12-27

[跟踪规则与审阅进度](../README.md) · [252 条提交及判定依据](commits.csv)

> 本文保留首次审阅时的判断。下文的“本地”“当前”和行号均以当时的快照为准。S 编号在同目录提交表中查询，K 编号标识可追溯的改动目标。后续实施前重新核对代码与最新要求。

从 [975b10c3](https://github.com/Tencent/WeKnora/commit/975b10c3df8b99c6ec0917fb034e5d4a6dadec71) 之后到 [f2a246292](https://github.com/Tencent/WeKnora/commit/f2a246292687a1c16ef0e82e011f714ca50d3679)，共 252 条提交、121 个主线入口、131 条支线记录，含 68 条合并。按首次进入主线的顺序复核，净差异涉及 1164 个文件。上游截止北京时间 2026-12-27 10:19。

**全部 91 项均在实施范围内**。其中 143 条提交提供增量或配套证据，含 116 条有收益和 27 条配套。其余 109 条保留逐条判断依据。单个提交可对应多个行为，同一行为在支线、合并和后续修订之间只规划一次。验收条件供后续实现使用，尚未执行。

## 范围与判定

- 本地基准为 1d51cf66bdd59b347ef3b642301c09354e1a127e，VERSION 为 0.10.5，同时核对当前工作区、已提交的文档更新功能和管理员导入目录的最新变化。独立版从 17eba60 重新初始化，缺少共同历史。975b10c3 是同级原版快照，有 1783 个初始同路径对象相同，作为推定分离点。
- 每个提交核对当时差异、合入主线后的实际行为、后续变更及本地落点。合并看第一父净变化，同步主线不重复算功能。共 179 个独立复核组，每组核 1 或 2 条。S 为审阅记录，G 为分组，K 为方案，编号不表示执行先后。
- 截至 c718a921c 的 250 条逐项记录保留原核查时点。随后 fac0be5ae 仅涉及手工编辑器与测试，f2a246292 仅涉及图片证据与测试。已复核四个文件与早期改动的交集，最终方案采用后改语义。按本地职责调整，保留原授权、存储和发布边界。文件行号对应各自审阅时点，工作区有并行更新时以函数名定位。
- [#7074 原提交 74acdffb](https://github.com/Tencent/WeKnora/pull/7074/changes/74acdffb5005a35aae71f92570d8ddec380ffc8d) 没有以原 SHA 进入主线。[cf7befb9](https://github.com/Tencent/WeKnora/commit/cf7befb9686cd80d7f3637e19635a1bdc4708d0b) 为实际依据。结构化请求覆盖 JSON 摘要与五类 Wiki 操作，自动标签仍沿用原请求。该提案不另计一条。
- 仅对审阅产物做完整性核验。没有执行仓库代码修改、数据库变更、应用测试或部署。


## 方案索引

| 模块 | 方案 | 数量 |
| --- | --- | ---: |
| [文档管理](#文档管理) | K001–K008 | 8 |
| [解析](#解析) | K009–K021 | 13 |
| [预览](#预览) | K022–K024 | 3 |
| [任务与发布](#任务与发布) | K025–K030 | 6 |
| [模型与生成](#模型与生成) | K031–K043 | 13 |
| [FAQ](#faq) | K044–K047 | 4 |
| [检索与读取](#检索与读取) | K048–K055 | 8 |
| [数据源](#数据源) | K056–K060 | 5 |
| [Wiki](#wiki) | K061–K079 | 19 |
| [辅助工具](#辅助工具) | K080–K081 | 2 |
| [部署与配置](#部署与配置) | K082–K091 | 10 |

[共同约束](#独立版必须共同满足的约束) · [版本与数据契约](#版本与数据契约对照)

## 文档管理

### K001 · 文件夹名称大小写与字面量边界

仅补 PostgreSQL 仓储回归。验证大小写、斜线边界、百分号和下划线的分页与重命名，保持目录原有语义。

**本地依据**　internal/container/container.go 第 379 行使用 PostgreSQL，internal/database/schema.sql 第 248 行 folder\_path 为普通 varchar。internal/application/repository/knowledge.go 第 181 至 193、230 至 233、317 至 318 行按库限定，使用区分大小写的 LIKE 和斜杠边界，escapeLikeKeyword 已转义反斜杠、% 与 \_。internal/types/knowledge\_folder\_test.go 测规范化和建树，未见仓储层对子树分页与重命名的同类测试。

**兼容**　保持现有按知识库隔离和空路径语义，数据库结构不变。

**验收**　每组精确查询仅返回本层 1 条，子树返回 3 条且总数一致。重命名仅影响这 3 条，保留后缀原始大小写，根目录、相似路径与其他库不变。

**依据**　[S008 · 3b0a3a4e6](https://github.com/Tencent/WeKnora/commit/3b0a3a4e6fe97d1fa24696f4d97a2bb143d2bf20)

### K002 · 刷新和重排后卡片操作仍绑定原文档

菜单按文档 ID 和锚点有效性维护。菜单、选择文件夹和移动状态同时清理，保留新版本、检测、人工归入等入口各自的动作权限。

**本地依据**　本地 DocumentCardView.vue 第 100 至 114、307、315 至 339、406 至 419 行仍按下标控制菜单，卸载只清悬浮预览，列表原位换人会让菜单落到另一文档。KnowledgeBase.vue 第 321 至 325、366 至 371、1657 至 1661 行在收到关闭时才复位共享移动菜单，打开时按文档探测追踪信息。第 270 行 canEdit 只代表编辑权限，documentPermissions.ts 第 13 至 15 行允许仅下载等角色显示菜单。

**兼容**　沿用原有事件参数及 permissions 缺省时的 canEdit 回退，保留现有逐操作授权和移动目标限制。

**验收**　同 ID 原位刷新仍使用最新数据。重排、移除、切批量、菜单权限撤销和卸载后关闭并重置父级，不随重新插入恢复。由 A 切到 B 后，A 的迟到关闭不影响 B。仅下载用户可正常开关，版本与检测等动作仍只作用于所选文档。

**依据**　[S010 · 06ef54839](https://github.com/Tencent/WeKnora/commit/06ef54839a99f590b8de267f3f2b5d3ca8dac63b)

### K003 · 删除标签统一传字符串 UUID

抽屉及选择器使用已保存的 UUID，避免 int64 序号经过 JS number 后丢失精度。保留旧 API 接受数字序号的能力，并维持两个入口对强制删除、使用中标签的不同规则。

**本地依据**　frontend/src/api/knowledge-base/index.ts:729 接收 tagSeqId:number，views/knowledge/components/KbTagManageDrawer.vue:504–508 和 KnowledgeTagPicker.vue:153 仍传 seq\_id，对应测试第 507、151 行要求数字。internal/types/tag.go:9–13 已同时提供 UUID 与 int64 序号，internal/handler/tag.go:42–53、231 已支持两种入参。数字通常可用，但 JS number 无法精确表示全部 int64，删除还需多一次序号查找。

**兼容**　服务端继续支持旧数字路径，保留 seq\_id 字段、FAQ 排除条目序号以及 API Key 范围，无需数据迁移。

**验收**　用 UUID 和大于 JS 安全整数范围的序号组合，确认两处请求路径精确包含 UUID，抽屉带 force=true，选择器不带 force 且仅清除被删标签的选中状态。已引用标签在选择器不发请求，旧数字调用仍可解析。

**依据**　[S031 · 21cfc01d5](https://github.com/Tencent/WeKnora/commit/21cfc01d55f3e200a36c336ac1d1326231dad9eb)

### K004 · 按最终入库名称校验长度

以写入字段的字符数为准。上传去目录并清洗后在 prepareDetection 前验证，替换看 safeFileName，手工文件补全 .md，网址导入校验标题及回退名。255 个字符通过，256 个拒绝。未改名历史记录允许编辑其他字段，单项同步失败不阻塞后续。

**本地依据**　internal/database/schema.sql:145,225,231 中 knowledge\_bases.name、knowledges.title 和 file\_name 都为 varchar(255)。internal/application/service/knowledgebase.go:127,442 和 knowledge.go:824 未校验字符数。knowledge\_create.go:122 清洗文件名后在 142 进入 prepareDetection，186-187 用于标题及文件名，网页标题和文件 URL 的 displayName 在 439、624-679 直接使用，828、1106 直接调用 ensureManualFileName。utils/security.go 的 ValidateInput 仅校验内容并去空白。knowledge\_replace.go:78 另有替换入口。datasource\_service.go:1206-1217 已把 ErrValidation 记作单项失败并继续，但文案只有非法字符。缺少统一前置校验，超长值可能触发 PostgreSQL 写入错误。

**兼容**　无需迁移或修改协议，不截断名称，不将目录前缀计入文件名。未改名的历史库仍可修改其他配置。document\_updates.sql 中任务和版本文件名为 text，维持现状，校验用于写入 knowledges 的名称，不改变版本历史。

**验收**　ASCII、中文及单码点表情各测 255 通过、256 拒绝，旧长库名仅改描述成功。覆盖目录加合法文件名、URL 回退名和标题、替换文件、手工标题 252 加 .md 通过、253 加 .md 拒绝及已有 .MD 不重复追加。超限返回 400，不落文件、不改旧记录、不建检测任务、不入队。批量和流式同步均只标记该项失败并推进游标。

**依据**　[S040 · e79dce436](https://github.com/Tencent/WeKnora/commit/e79dce4368e9a98a2dff0284fd87f8dcc9ce22f8)

### K005 · 链接附件与网页共用来源筛选

Source=url 包括 url 与 file\_url，其他筛选继续取交集，FileType=url 仅表示网页。连接器来源名称优先，版本和检测入口沿用现有行操作，统计与列表使用相同条件。

**本地依据**　internal/application/service/knowledge\_create.go:665–670 将链接文件存为 file\_url 并保留实际 FileType。KnowledgeBase.vue:665、844 与 internal/handler/knowledge.go:1196 已传递 source=url。internal/application/repository/knowledge.go:143–162 却将该值和 manual 一同按 type 等值匹配，导致列表和总数漏掉链接文件。DocumentListView.vue:107–128 对普通 file\_url 回退为上传。六语 knowledge.ts 已有 sourceUrl，DocumentFolderEntries.test.ts 未覆盖该组合，本地缺上游同名仓储测试文件。

**兼容**　不迁移存量记录，不改接口参数和导入流程。仅需网页的调用方可继续使用 file\_type=url。测试使用本地无租户签名，复用六语 sourceUrl。

**验收**　同一库、同为 web 渠道的网页、链接 PDF、上传 PDF，source=url 返回前两条且总数 2，叠加 file\_type=pdf 仅链接 PDF，file\_type=url 单独仅网页，source=web 返回三条。核对分页总数与结果一致，跨库记录不出现。普通链接文件显示 URL 导入，上传仍显示上传，飞书 file\_url 仍显示飞书。

**依据**　[S067 · 7068551d6](https://github.com/Tencent/WeKnora/commit/7068551d63776ed1fea9329d8847258fc2e71c36)　[S068 · e96d2d5ed](https://github.com/Tencent/WeKnora/commit/e96d2d5edaffaa1298e013992e8a05412d2068ac)

### K006 · 按真实存储绑定复制和释放文件

保留同实例限制。克隆普通文档和 FAQ 图片按原绑定读、目标服务写，外部图片保留 URL。重解析与替换先排除原件、共享资源与历史 file\_path、image\_paths，再通过现有事务按所有者释放。绑定解析失败时停止清理，local 拒绝异种协议。

**本地依据**　internal/application/access/kb\_transfer.go:233 对克隆和移动均要求同实例。internal/application/service/knowledge\_storage.go:17-88 已严格选择具体实例，resource.go:121-141 已按实例查哈希并复核持久资源。knowledgebase.go:803、851、961-1052 和 knowledgebase\_storage.go:20、97 已带快照，汇总历史、目录和切片，逐路径解析、过滤外链，先删文件再删切片并事务记账。internal/application/repository/resource\_delete.go:16 的 DeleteForOwners 用行锁和事务保护共享引用，knowledgebase\_delete\_storage\_test.go:33 覆盖文件和记账重试。差距在 knowledge\_clone\_move.go:105-138 仍以 dstSvc 读写每张图，未跳过外链。knowledge\_delete.go:782-786、knowledge\_process.go:622-643 仅经 knowledge\_version\_files.go:40 的 unarchivedImages 过滤已归档资源，未明确排除当前原件，且使用单个库服务。knowledge\_replace.go:206-213 对变更的旧路径直接 DeleteFile，未核对归档和其他所有者。file/local.go:137 删除前仅做路径归一和目录校验。

**兼容**　沿用 KBDeletePayload 快照和 resource://、storage:// 绑定，普通路径缺少必要实例快照时继续报错，不引入租户、全局默认实例回退或跨实例克隆。兼容 knowledge\_version.go、document\_updates.sql 的 knowledge\_versions.file\_path 与 image\_paths，保留历史预览和恢复能力。

**验收**　同实例克隆普通文档和 FAQ 时保留 HTTP(S) 外链并从已登记的历史实例读取托管图，目标不可用不写其他实例，两库实例不同仍拒绝转移。原件与图片同句柄时重解析后原件可读，替换后其他文档及历史版本仍可读取旧件，最后一个所有者释放才删除。异种协议交给 local 删除应报错，整库删除遇存储失败后重试不丢绑定、不重复记账。

**依据**　[S165 · 29cab1de3](https://github.com/Tencent/WeKnora/commit/29cab1de318bf26b9fa805d7906a8cf22d48aa3d)　[S167 · 169c3eeb5](https://github.com/Tencent/WeKnora/commit/169c3eeb5cb8724c29b8b2dee3cc660e2eb2bf7c)

### K007 · 文件签名和路由共用存储路径校验

资源句柄先解析，再按实例、提供商及规范对象键校验。签发、验签和文件读取共用同一套物理路径及单层实例解包规则。现有活动绑定、版本读取权限和文档所属库复核继续生效。

**本地依据**　internal/types/knowledgebase.go:18 和 internal/utils/presign.go 的 unwrapStorageBackendPath 分别解包。validStorageKey 已过滤空段、点段、反斜线等，但未统一校验实例标识和提供商，SignFileURL、VerifyFileURLSig 也未复用它。internal/types/resource.go 的 StoredResource.StoragePath 已核对登记实例和提供商。internal/application/service/file/local.go:59 使用 objects/文档ID，backend\_scoped.go 的 GetFileURL 会为本地预签名地址补上实例再签名。

**兼容**　保留现有 file\_path、expires、sig 及签名载荷。允许本地服务内部先处理未包装的规范路径，再由实例服务包装重签。兼容 objects、历史数字目录、云端桶和前缀，非规范路径不因已有签名而放行。

**验收**　验证本地对象、历史规范路径、带数字前缀的云对象及实例重签可用。非法实例包装、未知提供商和不规范路径段在签发、验签及读取时均拒绝。不同实例的同名对象仍按各自实际绑定和权限判断。

**依据**　[S190 · a53126dc7](https://github.com/Tencent/WeKnora/commit/a53126dc77cd7684f7f3cb43adbddcdd23692f95)　[S188 · 07836eb68](https://github.com/Tencent/WeKnora/commit/07836eb686316ff0ad884832b3205f590cffff5e)

### K008 · 手工编辑器按文本框换行计算选区

用与 textarea 一致的 LF 视图计算格式化、键盘编辑、链接图片、插入块、计数及初始光标位置。保留未编辑原文的换行，只有实际编辑才采用规范化后的文本。保留本地文档设置、保存权限和加载时效校验。

**本地依据**　本地 frontend/src/components/manual-knowledge-editor.vue:684、710 直接载入草稿和预填原文，163 读 textarea.selectionStart，218、232、249、325、341、500 却按 form.content 原文切片或计算键盘编辑，908 用原文长度定位，先前每个 CRLF 都使切片偏移一位。205–225 仅按 LF 找行，558 调用的 frontend/src/utils/markdownEditing.ts:119 countContent 用原文长度、按 LF 分行，单独 CR 会漏行。本地 manualKnowledgeLoading.test.ts 缺少这两例。

**兼容**　保留 v-model、snapshot 和保存载荷使用的 form.content 原文，未改正文的存量草稿保留原换行，编辑后正文采用 LF。无需接口或存储迁移。

**验收**　在 manualKnowledgeLoading.test.ts 补上两例，验证加载不触发 isDirty、第二行指定词加粗后选区仍覆盖该词、混合换行预填末行标题正常。补查混合换行统计及 Tab、回车、链接插入位置。

**依据**　[S002 · fac0be5ae](https://github.com/Tencent/WeKnora/commit/fac0be5aea0b6bcb1203af8fd8bf250e5874aef9)

## 解析

### K009 · 直连解析按实际服务排队

使用按引擎和生效端点隔离的最终实现。MinerU、自建及云端 PaddleOCR-VL 以实际地址分组，固定端点的 MinerU Cloud 按引擎分组。排队只占父任务时限，取得名额后检查取消，再创建单次解析时限。热设值优先于环境，默认每组 4，非正值放开。

**本地依据**　internal/infrastructure/docparser/engines.go:104-210 注册 MinerU、MinerU Cloud、PaddleOCR-VL 及其云端四种直连读器，无 WeKnora Cloud。engine\_registry.go 的 NewReader 直接返回注册读器，engine\_registry\_reader\_test.go:74 对 XLSX 断言裸 MinerUReader。internal/application/service/knowledge\_process.go:4605、4651、4709-4720 合并覆盖配置后直接设单次超时调用 Read，没有按后端排队。internal/container/container.go:307、323 已安装 Redis 或进程内限流器，但 governor.go:60 的 GateNamedN 仅限后台模型，system\_setting.go:201、383、423 只接入模型并发。批量入库可能同时占满同一外部解析服务，Python 工作池无法约束。

**兼容**　沿用独立版变量前缀 WEKBGO\_DOCPARSE\_MAX\_CONCURRENCY，数据库设置优先，缺省 4，非正值恢复不限流。Redis 共享副本名额并续租，进程内模式只约束本实例，限流后端异常允许继续解析。无需迁移文档或变更读器接口，保留模型并发配置与原单次超时。

**验收**　上限 1 时同引擎同端点（含尾斜杠差异）跨库并发峰值为 1，不同引擎或端点可同时执行，键不含明文地址。分别验证本机及 Redis 多副本、热更新与禁用、关闭模型限额、限流后端故障、排队取消不发请求、排队不消耗单次调用时间、读失败释放、XLSX 解包仍为 MinerU、简单格式与远程 DocReader 无二次排队。

**依据**　[S018 · 97c42b6a1](https://github.com/Tencent/WeKnora/commit/97c42b6a1110e18950182b682e68b0f9a3d32867)　[S019 · 19136406b](https://github.com/Tencent/WeKnora/commit/19136406b1939c179b341568922f157b848bc612)　[S020 · cb09c1411](https://github.com/Tencent/WeKnora/commit/cb09c1411fad0d01e4435ee3097eadf528365ed4)　[S022 · 82669ee1e](https://github.com/Tencent/WeKnora/commit/82669ee1eb0db2515dca845c1ce131835928ff7a)

### K010 · 大文件读取结束后控制空闲连接的 TCP 预读

DocReader 采用 grpc.experimental.tcp\_max\_read\_buffer\_size=4194304。仅适用启用该选项的 POSIX 传输，保留文件大小、消息上限及必要余量。声明最低 1.84.0，按最终锁文件验证 1.86.0，不能只在当前 1.80.0 添加参数。

**本地依据**　docreader/main.py:407–408 仅设置双向消息上限，config.py:96 按文件限额另加 1 MiB，未约束 TCP 预读。pyproject.toml:12 仍要求 grpcio\>=1.78.0，uv.lock:630–631 锁定 1.80.0。tests/test\_docreader\_memory.py:43 仍覆盖服务端选项。

**兼容**　POSIX 传输层支持该选项需 grpcio\>=1.84.0，随服务镜像更新。沿用原有 protobuf、Go 客户端和上传配置，4 MiB 仅限制预读缓冲。

**验收**　核对启动选项，并在 Linux/glibc 下用现有 80 MiB 测试配置发送 64 MiB 的 PDF，验证 Read、ReadStream、无效 PDF 及并发流处理后 5 秒内 RssAnon 增量低于 32 MiB。保留原始文件和消息边界测试。

**依据**　[S065 · d48fed795](https://github.com/Tencent/WeKnora/commit/d48fed7952f363a4090c5d6315e047b13e503ff1)　[S066 · bf6579bff](https://github.com/Tencent/WeKnora/commit/bf6579bff2e504419087d6c29b43638aaacad564)

### K011 · 区分显式处理设置与继承值

省略 process\_config 沿用文档选择，明确空对象恢复继承，非空提交当前完整覆盖集合。按字段判定 false、零、空列表与缺省的差异。旧完整快照有人工设置歧义，保留原始元数据与有效行为，显示继承预览并允许明确重置，不静默批量清空。读旧版本及恢复时复用同一解码。保留本地模型 ID 绑定。

**本地依据**　本地 UploadConfirmDialog.vue:1351–1432、1683 每次提交整份表单，KnowledgeBase.vue:2049–2070 详情缺失时使用列表旧值。internal/types/knowledge\_process.go:38 仅 token\_limit 使用指针，knowledge\_process\_config.go:70–98、318–378 整段赋值部分配置、忽略零重叠和空列表、无条件写父子开关。types/knowledge.go:407、495 只保留迁移标记且未识别旧快照，knowledge\_process\_test.go 仅有基本往返及其他元数据保留测试。knowledge\_process.go:3150 在 3171 预检前写元数据，4096 忽略解码错误，2252、2572、4471–4472 使用任务旧值，4579–4580、4806–4807 在合并后又应用引擎规则。image\_multimodal.go:938–959 仍回退库模型，:1048 仅先投递再删计数，router/task.go:385 过滤图片死信，四个 api 客户端仍按 IsMultimodalNotSupportedError 去图。已有 handler/knowledge.go:431 合并文件表单开关，internal/mcpserver/tools\_ingest.go:92–96 URL 导入已传 nil，types/knowledgebase.go:569–582 只接受已绑定模型。

**兼容**　旧完整表单、手动完整覆盖无法仅凭形状区分。保存当前有效值和快照，提供明确恢复继承操作。新完整覆盖仅内部加标记。旧 URL 任务按原关闭意图处理，保留 enable\_multimodel 字段名。

**验收**　以空对象、字段省略、显式 false、零重叠和空列表做往返。检查库设置改变、切库、撤权、失败预检、文档更新和恢复后的实际配置与历史原值。

**依据**　[S077 · 9934eb999](https://github.com/Tencent/WeKnora/commit/9934eb99935cae283c988a4abb340e0244b4f8a3)　[S081 · 175747df9](https://github.com/Tencent/WeKnora/commit/175747df96d30bb6210d8266f2feafa3a088d5ca)　[S079 · bfc0bb90c](https://github.com/Tencent/WeKnora/commit/bfc0bb90cc4b08942aac28613b319bbe74b745a1)

### K012 · 需要图片的任务必须使用有效图像和已选模型

上传预检和任务执行按同一份生效配置处理。需要图片时拒绝空图、去图重发及错误的跨模型回退。普通纯文本能力不变。处理停用、429 和可恢复读取失败时恰好结算一次，保留局部失败信息及最后一张图的交接。

**本地依据**　本地 UploadConfirmDialog.vue:1351–1432、1683 每次提交整份表单，KnowledgeBase.vue:2049–2070 详情缺失时使用列表旧值。internal/types/knowledge\_process.go:38 仅 token\_limit 使用指针，knowledge\_process\_config.go:70–98、318–378 整段赋值部分配置、忽略零重叠和空列表、无条件写父子开关。types/knowledge.go:407、495 只保留迁移标记且未识别旧快照，knowledge\_process\_test.go 仅有基本往返及其他元数据保留测试。knowledge\_process.go:3150 在 3171 预检前写元数据，4096 忽略解码错误，2252、2572、4471–4472 使用任务旧值，4579–4580、4806–4807 在合并后又应用引擎规则。image\_multimodal.go:938–959 仍回退库模型，:1048 仅先投递再删计数，router/task.go:385 过滤图片死信，四个 api 客户端仍按 IsMultimodalNotSupportedError 去图。已有 handler/knowledge.go:431 合并文件表单开关，internal/mcpserver/tools\_ingest.go:92–96 URL 导入已传 nil，types/knowledgebase.go:569–582 只接受已绑定模型。

**兼容**　沿用本地多模态模型绑定，旧 URL 任务的显式关闭仍有效。缺少必需图片不得自动改成无图调用，纯文本探测继续可用。

**验收**　必需图片为空、模型停用、供应商拒图均不产出无图结果。429 后不连续重试 OCR，末图投递失败只补投，旧任务不扣新计数。

**依据**　[S077 · 9934eb999](https://github.com/Tencent/WeKnora/commit/9934eb99935cae283c988a4abb340e0244b4f8a3)　[S081 · 175747df9](https://github.com/Tencent/WeKnora/commit/175747df96d30bb6210d8266f2feafa3a088d5ca)

### K013 · 对外元数据隐藏内部覆盖标记和旧连接信息

统一文档序列化与 GetMetadata 的只读输出。保持显式零、空列表、false 和来源标识，旧覆盖结构异常时仅省略该字段。内部重试和版本快照读取原数据，外部不得借内部标记改写继承规则。

**本地依据**　internal/types/knowledge.go:227、290–303、495–539 直接暴露 JSON 元数据，GetMetadata 对原始值格式化，ProcessOverrides 的类型解析不改变原始元数据。internal/application/service/knowledgebase\_search\_results.go:400 使用 GetMetadata，故即使当前 VLMConfig 不写密钥，旧元数据或非标准覆盖仍可能原样进入响应。当前未写 \_explicit。internal/types/knowledgebase.go:569–584 及 UploadConfirmDialog.vue:1059–1074、1385–1390 只支持注册模型，亦无上游双结构 Go SDK。

**兼容**　无需迁移或重写旧数据。保留显式 false、0、空列表与字段缺失的差别。内部解析及重试继续读存储原值，保留 datasource\_id 和 external\_id 供数据源同步与替换判断。

**验收**　以带旧凭据、\_explicit、畸形覆盖及普通稀疏设置的元数据分别核对详情、列表、上传响应和搜索结果。无内部标记和密钥，合法内容及来源保留，畸形项被省略，读取前后原始元数据不变。空接收者 GetMetadata 返回空映射。

**依据**　[S079 · bfc0bb90c](https://github.com/Tencent/WeKnora/commit/bfc0bb90cc4b08942aac28613b319bbe74b745a1)　[S077 · 9934eb999](https://github.com/Tencent/WeKnora/commit/9934eb99935cae283c988a4abb340e0244b4f8a3)

### K014 · 限制 OpenDataLoader 图片资源并流式读取

按正文引用次序处理，过滤碎图、空图及超限图，按内容去重，高频剔除后回填额度。默认 500 张、单张 10 MiB、累计 100 MiB、重复阈值 10、正文不限长。扫描回退只传张数约束，保持原始总页数。流式逐图读取并负责清理，Go 的三处改写统一按区间一次拼接。仅通过本地存储服务落图。

**本地依据**　独立版 docreader/parser/registry.py:211 已注册 ODL。opendataloader\_parser.py:184、320 起仍将输出树下所有图读入并转 Base64，仅改写 Markdown，低文本时全页回退。未实现 parse\_stream，parser.py:113–124 会先完整解析再发帧。pdf\_parser.py:2070 起扫描解析没有 max\_pages。config.py:114–124 和 docker-compose.yml:123–128 均无提取图预算。Go image\_resolver.go:63 已有小图判定，:529 已有批量改写函数，但 :228、657、1890 仍逐次拼接全文，:231 后直接追加 HTML 结果，远程处理逆序优先文末。现有 test\_opendataloader\_parser.py:59、image\_resolver\_relative\_html\_test.go:48 仅覆盖原收集和引用变体等。

**兼容**　DOCREADER\_ODL\_ 下 MAX\_IMAGES、MAX\_IMAGE\_MB、MAX\_TOTAL\_IMAGE\_MB 默认 500、10、100，体积单位 MiB，非正值回退默认。REPEAT\_IMAGE\_THRESHOLD 默认 10，0 仅去重，MAX\_CONTENT\_CHARS 默认 0 不截断。高频有效图片也可能被剔除，超长扫描回退只渲染前 N 页。远程图按 Markdown、HTML 分别取前 30 个成功结果。维持原单次和流式协议、原页数元数据及存量文档，重新解析时生效。

**验收**　覆盖海量未引用图、宽高 64 边界、同内容多路径及同路径高频引用、达到预算后水印释放回填、单图和总体积上限、正文截断及孤图清理。校验单次与流式结果一致、异常与提前关闭清理临时目录、回退页数和来源块一致。Go 验证大批重复与混合引用只存一次，远程失败项原样保留且不占用成功配额，超额保留尾部原链接。

**依据**　[S111 · 15ea2b3dd](https://github.com/Tencent/WeKnora/commit/15ea2b3dd50f0d931f71283636829fbf4f8bdaf5)　[S112 · cbed4de51](https://github.com/Tencent/WeKnora/commit/cbed4de515eca21e03cbf935ba326cbe435284c9)

### K015 · 新分块大小校验与存量运行时限幅

新提交的非零 chunk\_size 必须在 100 至 10000 之间，建库零用默认，文档零继承。批量先验通用配置，再逐篇验类型。未变的历史值不阻塞改名、换源和恢复，旧正值只在构建切分器时限幅。显式零重叠仍可生效。

**本地依据**　internal/types/knowledgebase.go:251 仅有 minimum/maximum 标签，internal/handler/initialization.go:156 的 binding 仅适用另一请求，:296 可直接写值。internal/application/service/knowledgebase.go:182、491 校验解析规则但未校验分块大小。knowledge\_process\_config.go:175、203、253 只检查文件及其他有效配置，:323 已支持零继承。knowledge\_process.go:3143 单篇重解析已有校验入口，internal/handler/knowledge.go:3385 批量直接入队。knowledge\_process.go:383 透传大小，internal/infrastructure/chunker/strategy.go:206 只给非正数补默认值，未约束正值。未见同类接口边界测试。

**兼容**　建库 0 走默认，文档 0 继承，允许旧库仅改名或无关配置。knowledge\_replace.go:93 从 existing.ProcessOverrides 取旧值再调用 resolveFileImportProcessConfig，应将新参数检查与已存配置的文件类型校验分开，避免阻断旧文档替换及版本流程。旧值仅在运行时收敛，不改原记录、父子大小或 token 预算。

**验收**　覆盖 -1、0、1、99、100、10000、10001。非法请求返回含 chunk\_size 的 400，不改库和元数据、不保存文件、不入队。0 继承库值或采用创建默认值，两端通过。历史 1 与 10001 分别按 100 与 10000 处理，改名、无关覆盖、替换和重解析可用，原始大小不变。

**依据**　[S113 · e27b35f73](https://github.com/Tencent/WeKnora/commit/e27b35f7333e500170d729ba10aabfa9f73c3883)　[S114 · 8a724c8b6](https://github.com/Tencent/WeKnora/commit/8a724c8b6d3baadb3a2bfff8521acdad7504c77c)　[S077 · 9934eb999](https://github.com/Tencent/WeKnora/commit/9934eb99935cae283c988a4abb340e0244b4f8a3)

### K016 · Markdown 内嵌图片从自身标记开始匹配

限制 b64\_pattern 的替代文本捕获范围，避免从上一张普通图或引用图跨到内嵌图。沿用转义、代码和文件处理。

**本地依据**　docreader/parser/registry.py:172–173 的 md、markdown 使用 MarkdownParser。markdown\_parser.py:379 仍用 (.\*?)，第 497–517 行按 match.start() 判定转义和代码范围。错用前图起点会提取代码示例中的图片，或因前图已转义而漏掉真实图片。现有 test\_markdown\_inline\_images.py 缺少上述组合。

**兼容**　保留带字面 \] 的路径、反斜杠转义、图片格式、标题及数据捕获组，保持 replace=False 行为。仅影响之后的解析。

**验收**　普通图和引用图后接行内代码中的 Base64 示例时，正文不变且 images 为空。转义两种前图再接真实嵌入图时，只改写后图、提取一份匹配的图片数据。

**依据**　[S153 · 54c1a641d](https://github.com/Tencent/WeKnora/commit/54c1a641dca92e6d98111ff8dddcc9b7252e42a8)

### K017 · 文档级参数限定在允许的格式选项内

沿用最终 17 键清单，覆盖 PDF、表格、MinerU、本地和云端 PaddleOCR-VL、ODL。系统默认之上应用有效规则，最后应用文档显式值，包含 false。上传、批量、换源、单篇重解析及执行合并共用校验。连接和凭据保留在系统配置。旧任务配置失效时保留原件及已发布内容，记终态并区分状态写入失败。

**本地依据**　internal/application/service/knowledge.go:454 读取系统解析配置。knowledge\_process\_config.go:175、203、253 未检查文档选项键，:383 直接叠加。knowledge\_process.go:4573–4575、4800 合并后再写入表头规则，另有 URL 检查但用途不同。knowledge\_replace.go:97 已复用导入入口，knowledge\_version.go:559–563 的 publishDocument 会从版本快照恢复处理配置，需兼顾存量。

**兼容**　沿用原 JSON、空配置继承和管理员配置，不改快照、索引及人工确认流程。历史版本恢复后若需重新解析，按现行规则复验，提示移除不支持的文档选项并由管理员在系统设置配置连接。

**验收**　覆盖三入口与执行复验、空配置返回可写映射、合法文档值不修改系统配置、显式 Excel 表头 false 覆盖规则、连接或未知键被拒。历史版本重解析预检失败应保留原内容，旧任务报错后不调用解析器，已替换来源不被旧任务覆写。

**依据**　[S183 · 2bc57259d](https://github.com/Tencent/WeKnora/commit/2bc57259df8bc260e627b984ac71015d285d082b)　[S180 · 4c8771ab8](https://github.com/Tencent/WeKnora/commit/4c8771ab88ec072df49984aa98f5282412c2d3e2)　[S181 · 765bac8e7](https://github.com/Tencent/WeKnora/commit/765bac8e701d14bacb36b21a28ac4d406a8d5bd7)　[S077 · 9934eb999](https://github.com/Tencent/WeKnora/commit/9934eb99935cae283c988a4abb340e0244b4f8a3)　[S114 · 8a724c8b6](https://github.com/Tencent/WeKnora/commit/8a724c8b6d3baadb3a2bfff8521acdad7504c77c)　[S079 · bfc0bb90c](https://github.com/Tencent/WeKnora/commit/bfc0bb90cc4b08942aac28613b319bbe74b745a1)

### K018 · 原生格式转换按文件类型隔离

DOC、表格、幻灯片和矢量图共用离线受限转换流程。默认 60 秒，表格与幻灯片 120 秒。按真实容器及允许的媒体类型处理，保留直接读取、可识别后缀纠正和坏图跳过行为。镜像补齐运行依赖并与只读根目录、临时空间一起验证。

**本地依据**　本地 docreader/parser/doc\_parser.py:21、65、243、306 的执行器复制环境并设置代理，已有进程组超时回收。excel\_convert.py:78、112 和 ppt\_convert.py:62 直接运行 LibreOffice，表格未知内容仍尝试多个后缀。excel\_parser.py:288、330 和 markitdown\_parser.py:159 共用表格转换。pptx\_media.py:85–91 在位图失败及未知格式下仍尝试通用 convert。docker/Dockerfile.docreader:114 安装 LibreOffice，未配本条三个依赖与专用策略。test\_sandbox\_executor.py:24、49 已覆盖超时，缺少隔离与格式限制验收。

**兼容**　Linux 镜像需 libseccomp2、librsvg2-bin、imagemagick 及匹配版本的 policy.xml。macOS 依赖 sandbox-exec，Windows 原生转换需改走 Linux 容器。默认超时 60 秒，表格与幻灯片 120 秒。非 OLE 的旧文档、改后缀的文本和 EMF 图片在重解析时可能失去转换结果，需说明按真实格式上传或先转格式。既有索引无需迁移。

**验收**　验证子进程只继承允许的环境并维持离线限制，隔离不可用时不直接运行转换器，超时回收仍生效。覆盖正常 DOC、ET、ODS 和错误扩展名的旧 PPT，未知表格及非 OLE 幻灯片不启动 Office。检查 SVG、WMF 正常输出，透明位图不变，超限或不支持的图片跳过且后续图片位置正确。

**依据**　[S197 · 1d6429db0](https://github.com/Tencent/WeKnora/commit/1d6429db0bc7a3f47a05b4127a24632fc8fb536b)　[S198 · c4fd85a35](https://github.com/Tencent/WeKnora/commit/c4fd85a35e627154f110a55f475fc27fbe277767)

### K019 · MarkItDown 的 PDF 字符映射依赖升级

pdfminer-six 显式下限 20251230，跟随最终锁定值 20260107 重新解析独立版依赖图。校验实际镜像安装版本和中文 PDF 提取。内建 pypdfium2 不换引擎。

**本地依据**　docreader/pyproject.toml:17 启用 MarkItDown 的 pdf 扩展，uv.lock:1018–1019、1420–1421 仅间接引入 20250506。parser/registry.py:171、191–195 将 builtin 和 markitdown 的 PDF 分别交给 PDFParser 与 MarkitdownParser。后者经 markitdown\_parser.py:206–210 调用转换库，前者使用 pypdfium2。docker/Dockerfile.docreader:66–68 按锁文件安装，旧版本会随镜像保留。

**兼容**　保留本地 MarkItDown 扩展、Python 版本范围和其他依赖约束。无需更改 gRPC 协议、迁移历史文档或重建存量索引。

**验收**　验证 uv sync --locked --no-dev 可安装 20260107，指定 markitdown 导入含中日文字体映射的 PDF 并核对抽取文字。用相同文档及混合扫描件验证 builtin 仍按页分流。

**依据**　[S199 · 68f10a63d](https://github.com/Tencent/WeKnora/commit/68f10a63d4c10904d75aba0f61f306dde1715dd0)　[S200 · 509eb06dc](https://github.com/Tencent/WeKnora/commit/509eb06dc2fbff0261c2ab3dfb024cbcaba2c917)

### K020 · 读取归档及转换产物时校验实际大小

普通和流式入口在识别前统一检查。ZIP 上限 8192 项、目录 4 MiB、单项 64 MiB、总展开 256 MiB，按实际读取核对。支持存储与 Deflate，分卷和 ZIP64 目录不支持。DOCX、XLSX、PPTX 转换结果限读 128 MiB 并再次检查。与 MinerU 结果包额度分开。

**本地依据**　docreader/parser/parser.py:18、73、105 仅做格式识别和路由，main.py:159 仅限制传输文件大小。doc\_parser.py:333、excel\_convert.py:99、ppt\_convert.py:83 直接读回完整转换结果。已有 tests/test\_parser\_routing.py 覆盖识别和分派，无共享归档限额模块和对应测试。

**兼容**　只依赖 Python 标准库。沿用上述固定上限，保留传输限制、WPS/Office 格式识别和流式返回。存量文档无需迁移，重新解析时超限或不支持的归档须拆分或另存为支持的格式。

**验收**　正常文本、常规 Office 文档和空条目可读。缩小测试限额，验证每项恰好达限可用，超限或大小不一致时两个入口均在分派前拒绝。三类转换产物都须满足 128 MiB 读取上限和归档规则。

**依据**　[S202 · 90ae0e7b4](https://github.com/Tencent/WeKnora/commit/90ae0e7b43eeb62aa259bcab5fb629af5717e5e1)　[S201 · 4d13d394c](https://github.com/Tencent/WeKnora/commit/4d13d394c5453340bb5776980e4a0022adacaa5e)　[S197 · 1d6429db0](https://github.com/Tencent/WeKnora/commit/1d6429db0bc7a3f47a05b4127a24632fc8fb536b)

### K021 · MinerU 结果包和条目可独立调整上限

为 Cloud、自建 V1 及 Tasks 对应读取点接入 WEKBGO\_MINERU\_MAX\_ZIP\_BYTES 和 WEKBGO\_MINERU\_MAX\_ZIP\_ENTRY\_BYTES。下载默认 1 GiB，解压单项默认 64 MiB，图片累计保留原有 512 MiB。保留正文、单图和布局的不同处理方式，部署文档说明限额与并发内存占用。

**本地依据**　本地 internal/infrastructure/docparser/mineru\_image\_budget.go:12–27 仅支持 WEKBGO\_MINERU\_MAX\_IMAGE\_BYTES。mineru\_cloud\_converter.go:380 和 mineru\_v1\_client.go:34、90 固定下载 1 GiB，前者 507、517 行和 mineru\_layout.go:122 固定单条目 64 MiB。mineru\_converter.go:158–161 的 Tasks 路径共用 V1 客户端。zip\_limits\_test.go 已测固定上限与图片预算，缺两项可配置行为。

**兼容**　去除首尾空白后按十进制正 int64 字节数解析，空值默认，非法、非正或溢出值告警回退。默认下载 1 GiB、单条目 64 MiB、图片累计 512 MiB。保留原图片变量，不修改 CSV、JSON 共用常量及旧 /file\_parse 内联响应限制，不涉及数据迁移。

**验收**　验证未设置、空白、零、负数、无效、溢出和有效覆盖。用小包在 Cloud、V1、Tasks 验证等于上限通过、多一字节失败且错误含配置名。分别验证正文超限保留 errResultPackageTooLarge、超限单图跳过、布局候选可回退、累计图片超限整包失败。

**依据**　[S003 · c718a921c](https://github.com/Tencent/WeKnora/commit/c718a921c408998e83859a0991e47f7c65735542)

## 预览

### K022 · DOCX 内嵌网页片段不进入预览

文档预览和原件下载分离。仅 DOCX 的 renderAsync 关闭 renderAltChunks，保留原有图文索引。依赖内嵌 HTML 的部分内容不会显示，原件与独立 HTML 预览不变。

**本地依据**　本地 frontend/src/components/document-preview.vue:673–674 将 DOCX 交给 renderDocx，281–293 行未覆盖 renderAltChunks。安装的 docx-preview/dist/docx-preview.js:3977 默认值为 true。document-preview.encoding.test.ts 仅覆盖 csv、tsv、tab。

**兼容**　本地锁定的 docx-preview 0.3.7 已支持该选项。旧 DOCX 的内嵌 HTML 片段将不再展示，原件和下载保持不变。

**验收**　调用 loadPreview 预览 DOCX，断言无错误且 renderAsync 只收到一次调用，renderAltChunks 严格为 false。核对普通正文和内嵌图片仍可预览。

**依据**　[S027 · 3d8a81428](https://github.com/Tencent/WeKnora/commit/3d8a814284a4622f48c9353df37044d3c8265142)　[S028 · ab0bafaaf](https://github.com/Tencent/WeKnora/commit/ab0bafaafe21f3443af7a86100b7d2f0c2f26d62)

### K023 · 按文件实际编码返回 TXT 预览

在 PreviewKnowledgeFile 为 TXT 单独打开文本解码。可定位流在转码后按新字节处理 Range，非可定位流按既有响应方式处理。清理临时文件，保留授权和响应头。CSV、原件及历史版本下载不转码。

**本地依据**　internal/handler/knowledge.go:2178 的 PreviewKnowledgeFile 通过 KBRead 校验并从 GetKnowledgeFile 取原文件，仅传文件名和缓存策略。internal/filetransport/response.go 的 Serve 直接发送原字节，internal/utils/fileutil.go:50 却声明 TXT 为 UTF-8。frontend/src/components/document-preview.vue:339 的 renderText 用 blob.text()，CSV 的单独解码不覆盖 TXT，因此 GBK 等存量文件会乱码。本地 internal/utils/textencoding/text.go:55 已有 NewReader，内置解析器使用 Decode，但预览未接入。

**兼容**　不迁移或回写文件，保留有效 UTF-8 及其 BOM，按现有策略识别带 BOM 的 UTF-16、GB18030 等。转码后禁用原长度，保留 private, no-store 和 nosniff。CSV、手工文档、原件下载、批量下载及 knowledge\_version.go 的 DownloadDocumentVersion 仍输出原始字节。临时目录须可写并在完成或失败后清理。

**验收**　覆盖 GBK 大写 .TXT 流式预览、带 BOM 的 UTF-16 转 UTF-8、UTF-8 BOM 保留。可定位 GBK 原文 CentOS常用命令加 CRLF，Range bytes=6-11 应得 206、常用及 bytes 6-11/20。验证流式源不承诺 Range、不沿用错误长度，CSV 与原件和历史版本下载逐字节不变，预览准备失败返回 500 并清理文件，原有库权限验证仍有效。

**依据**　[S051 · 3b7f18c98](https://github.com/Tencent/WeKnora/commit/3b7f18c988802a65b27a2dbecc6df4bb3122e087)

### K024 · 受保护预览按需加载并复用渲染依赖

按文件懒加载预览。统一语法别名、未知语言转义及无标签自动识别。保留现有扩展名映射。Mermaid 首次并发只初始化一次，失败释放缓存。区分运行时、共享和渲染包，独立资源保留原地址。核查 pagefind、webpack、less-loader 的直接调用后清理未用项并同步锁文件。

**本地依据**　本地 frontend/vite.config.ts:81 仅构建 main，路由无嵌入入口。App.vue:6/149 常驻 ProtectedResourcePreview.vue，后者第 3 行静态依赖 document-preview.vue。doc-content.vue:8/662、document-preview.vue:8/356、utils/documentPreviewMarkdown.ts:1/31、markdownEnhancements.ts:2、mermaidShared.ts:3 仍用全量 highlight.js，部分显式未知语言转自动检测。doc-content.vue:803 和 wiki/wikiMermaid.ts:28 已动态引入共享渲染器，mermaidShared.ts:105 已先找节点，且有主题重绘和旧结果保护，但第 19/40 行未合并首次并发加载、同主题初始化失败后会复用拒绝的 Promise。vite.config.ts:85 仅粗分三类，package.json:37/49/60 仍列三项工具，未见构建调用。

**兼容**　保留 utils/filePreview.ts:205-210、274 既有扩展名映射，补注册上游精简集缺少的 Erlang、Haskell、F# 等已支持语法。保留 Markdown 无标签 32768 字符阈值、受保护 Blob 预览、原有下载权限、来源定位、主题缩放及六语。保留 mermaid-file/renderImages.ts 的 ?url\&no-inline 独立资源。

**验收**　比较构建产物及主入口网络请求，未进入文档时不因全局抽屉拉入预览主体，无图不加载 Mermaid。首次打开和切换受保护文件可正常预览、定位。覆盖语言别名、带属性的代码围栏、未知语言转义、超长无标签文本及本地扩展名。验证并发图表、加载或初始化失败重试、深浅主题切换和 Wiki 重绘。同步更新 document-preview.protectedImages.test.ts 的高亮替身。

**依据**　[S150 · 6027c0d17](https://github.com/Tencent/WeKnora/commit/6027c0d176134947f491960577309f0809d231c6)　[S136 · 0ba620714](https://github.com/Tencent/WeKnora/commit/0ba620714723a9914e3404058b5a7066b759bf7b)

## 任务与发布

### K025 · 普通重解析在新内容完整后再发布

将普通重解析的逐窗索引与文档版本的持久化边界对齐。先建新块及暂存索引，锁内复核文档、库、处理尝试与用户修订后再切换可见块和用量。失败只回收本次暂存 ID，不改变上一版。发布后按确切块 ID 清理，不能整篇清空。

**本地依据**　internal/application/service/knowledge\_process.go:3179-3211 已延迟原地清理并开新处理代次，但 processChunks 在 630-654 按文档删除旧块及索引，847 先写块，938 才逐窗索引，失败路径 963-968 仍整文档删除，1090 单独投后处理。image\_multimodal.go:1027 使用 Redis 计数。repository/retriever/postgres/repository.go:250、361 未先筛存活块，knowledgebase\_search\_image.go:221 仅补被剔除的图片。datasource\_service.go:543-551 仍用原对象回写同步失败，可能覆盖并发暂停或已接手进度。

**兼容**　兼容文档更新的旧版本资源。提交状态不确定时核实已发布块再清理，用户文件历史不随普通重解析增长。

**验收**　让第二个索引窗口失败，旧内容和用量不变。并发重解析、换源、手工修订、移库和取消时旧执行者不能覆盖新结果或删除历史资源。

**依据**　[S140 · a34ca57af](https://github.com/Tencent/WeKnora/commit/a34ca57af7111d16c14b6c2dec0f276ff4d659b8)

### K026 · 图片和后处理在进程重启后可恢复

文档切换事务内登记图片及后处理待办。按领取代次核对回执，图片未完不提前投递。重复回执只结算一次。丢失交接时扫描过期待办并校验库及文档仍有效。兼容没有显式处理尝试标识的存量任务。

**本地依据**　internal/application/service/knowledge\_process.go:3179-3211 已延迟原地清理并开新处理代次，但 processChunks 在 630-654 按文档删除旧块及索引，847 先写块，938 才逐窗索引，失败路径 963-968 仍整文档删除，1090 单独投后处理。image\_multimodal.go:1027 使用 Redis 计数。repository/retriever/postgres/repository.go:250、361 未先筛存活块，knowledgebase\_search\_image.go:221 仅补被剔除的图片。datasource\_service.go:543-551 仍用原对象回写同步失败，可能覆盖并发暂停或已接手进度。

**兼容**　本地 internal/database/schema.sql:430 和 internal/types/task\_pending\_op.go 有 claimed\_at、fail\_count，缺 claim\_epoch。新库与存量库同步增补非空 bigint 默认 0，补文档作用域及可选图片任务字段。无处理代次旧任务在锁内认领且不得覆盖显式处理代次，旧图片保留 Redis 收尾。按库和文档核验归属，不引入租户账本或 SQLite。

**验收**　模拟提交后断队列、进程重启、重复图片及旧领取者迟到。只结算一次，永久索引失败保留 OCR，库删除后不重投。

**依据**　[S140 · a34ca57af](https://github.com/Tencent/WeKnora/commit/a34ca57af7111d16c14b6c2dec0f276ff4d659b8)

### K027 · 删除与取消只清理相应处理尝试

以 #7037 的 markDeleting 覆盖 #6756 早期的逐文档做法。标记前读取原状态及清理上界，成功标记者才登记清理，批次中途失败仍处理已登记项。pending、processing、finalizing 均覆盖。保留不支持批量检查的实现，异步回收不得越过新尝试，零代次取消须有明确旧任务接管依据。

**本地依据**　internal/application/service/knowledge\_process.go:3202、3479–3576 重解析及取消仍按文档同步扫队列，取消按 ID 更新后才取最新轮。router/task\_inspector.go:108、758 只按文档匹配并直接 DeleteTask，handler/system.go:1904、1980 未传处理代次且任意回读错误可报成功。knowledge\_delete.go:492–509 只收 pending/processing，批中失败直接退出。knowledge\_post\_process.go:96–165 查库开 span 后才判中止，knowledge\_process.go:1666、1686、2174、2424 的摘要与问答已有终态扣数但部分读取错误返回 nil，:4848 图片派发已有缺额回收。knowledge\_auto\_tag.go:135、270 无写前处理代次复查，extract.go:483 只特判文档消失，knowledge\_reembed.go:60、69 和 knowledge\_reparse\_scope.go:48 直接返回读取错误。knowledge\_faq\_import.go:2253 缺文档直接 SkipRetry，:1415 仍 ensureFAQKnowledge。:1570、1597 已走 faq\_batch\_commit.go 的 commitFAQBatch/swapFAQChunks，PG 行锁校验库、类型、时间并事务复核授权和替换，已有分批回滚，但未筛 deleting。knowledge\_version.go 的文档历史版本与解析处理代次分开。

**兼容**　沿用任务 JSON，处理代次与刷新标志仅运维内部使用。缺 attempt 按 0，不能推定等于首轮，只有可靠接管标记才放行跨轮。FAQ 无实例号时要求非零且相等的入队时间。无 Redis 依赖数据库状态与执行前复核，普通取消保留独立刷新、FAQ、库级任务和归档。

**验收**　验证连续重解析、重复 ID、跨页清理、旧载荷、批删中断与执行中转重试。清理只影响已标记目标。独立摘要、其他版本和归档保留。

**依据**　[S093 · a95039846](https://github.com/Tencent/WeKnora/commit/a950398469d4a0d0cd23108fd396deb1248af1a7)　[S082 · c51097d11](https://github.com/Tencent/WeKnora/commit/c51097d116c8cde6e077426cbc27f9dfd85bb383)　[S087 · d5b6c7319](https://github.com/Tencent/WeKnora/commit/d5b6c73195eb5c6d157c9f1e1a7ce3a2ae172cdd)　[S083 · 3ffebf848](https://github.com/Tencent/WeKnora/commit/3ffebf84836bc6197e720599f5071d50b939948e)　[S084 · 053ce1b7e](https://github.com/Tencent/WeKnora/commit/053ce1b7eeb032102449d078b4a0503278cdf1e1)

### K028 · 区分已删除对象、短暂故障与已经交接的子任务

真实缺失或过期时停止写入，读取暂时失败返回可重试错误，保留原待办，重试耗尽才结算。派发中断需同时存在真实缺口、入队失败和上下文结束才返回中断错误。Wiki 的持久交接另行记录。测试开启问题生成并设置每块 3 题。

**本地依据**　internal/application/service/knowledge\_process.go:3202、3479–3576 重解析及取消仍按文档同步扫队列，取消按 ID 更新后才取最新轮。router/task\_inspector.go:108、758 只按文档匹配并直接 DeleteTask，handler/system.go:1904、1980 未传处理代次且任意回读错误可报成功。knowledge\_delete.go:492–509 只收 pending/processing，批中失败直接退出。knowledge\_post\_process.go:96–165 查库开 span 后才判中止，knowledge\_process.go:1666、1686、2174、2424 的摘要与问答已有终态扣数但部分读取错误返回 nil，:4848 图片派发已有缺额回收。knowledge\_auto\_tag.go:135、270 无写前处理代次复查，extract.go:483 只特判文档消失，knowledge\_reembed.go:60、69 和 knowledge\_reparse\_scope.go:48 直接返回读取错误。knowledge\_faq\_import.go:2253 缺文档直接 SkipRetry，:1415 仍 ensureFAQKnowledge。:1570、1597 已走 faq\_batch\_commit.go 的 commitFAQBatch/swapFAQChunks，PG 行锁校验库、类型、时间并事务复核授权和替换，已有分批回滚，但未筛 deleting。knowledge\_version.go 的文档历史版本与解析处理代次分开。

**兼容**　沿用任务 JSON，处理代次与刷新标志仅运维内部使用。缺 attempt 按 0，不能推定等于首轮，只有可靠接管标记才放行跨轮。FAQ 无实例号时要求非零且相等的入队时间。无 Redis 依赖数据库状态与执行前复核，普通取消保留独立刷新、FAQ、库级任务和归档。

**验收**　真实缺失跳过，暂时失败重试。检查计数不提前扣减，关闭图谱后超时可正常收尾，实际派发失败且超时须补还差额并返回错误。旧任务不得写标签。

**依据**　[S082 · c51097d11](https://github.com/Tencent/WeKnora/commit/c51097d116c8cde6e077426cbc27f9dfd85bb383)　[S086 · 55084b641](https://github.com/Tencent/WeKnora/commit/55084b641e24e3cc7a9cb8a1a014afd97d67f29f)　[S088 · f85a35e27](https://github.com/Tencent/WeKnora/commit/f85a35e27cb5ec90c8fc78eeacf615c7a0e85085)　[S084 · 053ce1b7e](https://github.com/Tencent/WeKnora/commit/053ce1b7eeb032102449d078b4a0503278cdf1e1)　[S072 · cceded3ff](https://github.com/Tencent/WeKnora/commit/cceded3ff6c05a7531beb7ff1e92d0b740aef0e7)　[S071 · 4a0fdb5d9](https://github.com/Tencent/WeKnora/commit/4a0fdb5d95f530a675b8aaa54ee9ce7647cabf0b)

### K029 · 图谱抽取识别已消失的来源

父文档只查一次，沿用其有效配置。老任务按块取父 ID，不改原始载荷上的计数依据。父级、库或块已删除或已取消时正常收尾，查询故障保留错误链重试。抽取后复核来源、处理代次和当前块，再写图。

**本地依据**　本地 internal/application/service/extract.go:289–330 两次读父并忽略错误，首次分块和库缺失都报错重试，372–377 将复查的任何错误视为消失。repository/knowledge.go:79、chunk.go:98、knowledgebase.go:94 已返回相应 NotFound 错误。service/knowledge\_version.go:399、529–532 发布版本时重新分配 ID 并替换旧分块，旧任务确有可能找不到分块。

**兼容**　沿用无租户 GetChunkByID(ctx, id) 与现有队列载荷。旧任务从分块补查父记录时不回填载荷 KnowledgeID，避免误扣计数。无需改表或迁移历史版本。

**验收**　验证已删除父记录不读分块、首次分块或库缺失不调模型、抽取期间分块消失不写图。活文档最后一个缺失分块任务可使 pending\_subtasks\_count 从 1 降到 0 并完成，过期批次不扣新批次计数。

**依据**　[S094 · 5d0289629](https://github.com/Tencent/WeKnora/commit/5d02896299919897ff3fea10a15bdb3e34cbe8fd)　[S095 · c8b1cb914](https://github.com/Tencent/WeKnora/commit/c8b1cb9148297dad6bfe43f935bcdee24829038c)　[S096 · 08563f093](https://github.com/Tencent/WeKnora/commit/08563f0934247d0ea461e3570915b2c273fc08e9)

### K030 · 问题生成共用入口，摘要写回校验处理代次

批量 ID 优先，兼容单块和旧整文消息。按执行时的生效配置判断，数量非正取 3，最高 10，手动生成保留 UUID。更新块修订成功后再写索引。摘要连空结果在内按当前处理尝试与修订条件写入。仅刷新引用时保持原摘要、问题和标签。

**本地依据**　本地 internal/application/service/knowledge\_process.go 仍超 5100 行。1987、2394 已兼容三种载荷，2253、2573、2906 重复限定数量，2310–2350 和 2659–2693 重复复查修订号、组装问题和索引。未找到对应入口回归测试。摘要入口 1622 附近检查处理代次，但 1741–1765 读块为空时清空描述并调用 1350 saveSummaryState。internal/application/repository/knowledge.go:613 的 UpdateKnowledgeColumns 只按 ID 写入，678 的 FinalizeSubtask 才在事务内比较处理代次，故已保护新计数，仍可能覆盖新摘要。

**兼容**　保留原任务类型、整文及单块在途载荷、批量优先级和来源 ID 格式。测试使用独立版 PG 与模拟模型，沿用 knowledge\_version.go 发布及修订校验，不引入租户或内置模型目录。

**验收**　从序列化载荷调用公共入口，覆盖默认 3、单块 1、批量 2、两字段同时出现且 11 截为 10，核对问题修订号、来源 ID、索引和结算次数。过期批次不调模型、不写索引、不减新计数。无效模型两路均记录失败。旧摘要任务读块时启动新处理代次并写入完成状态和剩余数 2，旧任务返回空块后新摘要、状态和计数均保持。

**依据**　[S137 · 48c8b39a6](https://github.com/Tencent/WeKnora/commit/48c8b39a645c4d318d390f3595a217244fb943e4)　[S140 · a34ca57af](https://github.com/Tencent/WeKnora/commit/a34ca57af7111d16c14b6c2dec0f276ff4d659b8)　[S077 · 9934eb999](https://github.com/Tencent/WeKnora/commit/9934eb99935cae283c988a4abb340e0244b4f8a3)　[S082 · c51097d11](https://github.com/Tencent/WeKnora/commit/c51097d116c8cde6e077426cbc27f9dfd85bb383)

## 模型与生成

### K031 · 按实际输出契约请求结构化 JSON

以 cf7befb9 为准。原提案 74acdffb 的自动标签请求已撤回。仅标记 json 的摘要以及 Wiki 抽取、候选标识、引用、去重、分类规划携带格式。只在 400 或 422 明确拒绝 response\_format 时清空格式重试。Wiki 计入原三次预算，摘要最多降级一次。自定义自由文本、Markdown 和自动标签维持原请求。只修复可确定的字符串值引号，拒绝歧义数组和截断结果。

**本地依据**　本地 generate\_summary.yaml 已要求 JSON，internal/config/config.go:894 只回填内容。internal/application/service/knowledge\_process.go:1519 的 getSummary 未设 Format，:1195 的 parseDocumentSummaryOutput 遇疑似 JSON 解析失败即报错。wiki\_ingest.go:2673、2711、3534 已区分用途且最多尝试三次，但未设格式或处理明确拒绝，cleanLLMJSON 只去围栏和转义控制字符。internal/models/api/openaicompletions/request.go:235 已支持按渠道能力发送 JSON 模式。

**兼容**　未标记模板、旧自定义摘要和 Wiki 正文继续自由输出，不改存量数据。复用本地 api.HTTPError、utils.GenerateSchema 和 SupportsResponseFormat。本地无 api.BeforeRetry，按现有调用限制检查上下文及重试次数。

**验收**　验证默认摘要和五类 Wiki 任务带格式，纯文本模板与页面编辑不带。明确拒绝格式的 400/422 仅降级一次，错误模式、其他参数、401 或已取消请求不降级。中文值内裸双引号可恢复，合法 JSON 原样保留，缺逗号的 ID 数组及截断画像仍失败。

**依据**　[S052 · cf7befb96](https://github.com/Tencent/WeKnora/commit/cf7befb9686cd80d7f3637e19635a1bdc4708d0b)

### K032 · 表格摘要给大单元格设置输入边界

取其中的表格入库行为。保留 CSV、XLSX、XLS 本地解析器，样本最多十行，按编码后含换行的整行同时计字符与字节，超限保留此前完整行，首行放不下时两次提示都只用结构及行数。保留真实解析错误。后续删除 database\_query 不影响此路径。

**本地依据**　knowledge\_create.go:330、761 与 knowledge\_process.go:3331、3383 会入队表格摘要，router/task.go:252 和 sync\_task.go:277 注册处理器。internal/application/service/extract.go:602–650 通过库级文件服务读取，64 MiB 限制只约束原文件，extractTableSample 在本地解析 CSV/XLSX/XLS，formatSampleRows:732 仅限 10 行，逐行写入全部 JSON，同一样本进入两次模型请求。单个长单元格仍可撑大两次提示。internal/kbtools/definitions.go 保留旧工具名，未见对应查询执行器。

**兼容**　保留 10 行上限、data\_table 标签和既有任务载荷，字符预算可复用 internal/kbtools/output\_budget.go 的 OutputBudget，默认 24000，字节上限 256 KiB。无须迁移已存摘要。

**验收**　普通样本仍最多 10 行。首行含 3 万汉字时两次提示均含表头及行数、不含长值，两块仍索引。后续超限仅保留此前完整 JSON 行，验证多字节、转义和恰好达到预算的边界，损坏表格仍报解析错误。

**依据**　[S029 · 406dec26f](https://github.com/Tencent/WeKnora/commit/406dec26f02c9ea1b2c3f1a50e93db7e5a95ec77)

### K033 · 摘要拒绝已知异常终止的内容

上游只改会话压缩。本地共享 validateSummaryOutput 处理文档摘要和表列说明。忽略大小写及首尾空白，拒绝 network\_error、incomplete、content\_filter、sensitive，保留 stop、空原因、未知原因及结构化长度校验。先判终态，再做 JSON 修复，最后按来源修订校验写回。

**本地依据**　本地没有 Agent 压缩器，但非流式文档摘要也能收到这些终止原因。internal/models/api/openaicompletions/client.go:366 透传 choice.FinishReason，googlegenai/client.go:286、324 映射过滤原因。internal/application/service/knowledge\_process.go:1278 的 validateSummaryOutput 仅剔除思考块和空文本，:1298 的 validateStructuredSummaryDocument 仅拦截结构化长度截断，:1545 调用后可把非空纯文本前缀作为摘要。extract.go:896、924 对表和列说明复用同一校验。

**兼容**　保留空原因、正常 stop、未知原因的原处理，以及纯文本 length 可用、结构化长度截断拒绝的差异。无需更改渠道协议或迁移存量摘要。

**验收**　模拟带非空文本和上述异常原因的 ChatResponse，含大小写及空白变化，文档和表列均应拒绝前缀。验证重试期间旧描述保留、重试耗尽后沿用既有失败回退，异常文本不写入摘要索引。回归正常结束、空原因、纯文本与结构化 length 及过期版本丢弃。

**依据**　[S036 · febf85006](https://github.com/Tencent/WeKnora/commit/febf8500677289547918f37b0fbe69a483bfd1ac)

### K034 · 传递显式设置的零温度

调试参数由非空指针表达设置意图，视觉模型配置以成功解析显式值为准。空参数仍沿用原默认值，向支持对应采样参数的协议发送 0，保留推理模式和固定温度限制。

**本地依据**　frontend/src/components/ModelDebugDrawer.vue:133,549 允许并提交 0。internal/router/routes\_infra.go:28 管理员模型调试进入 internal/handler/model.go:294,573-600，允许 0 到 2，但将非空指针解引用后只复制数值。internal/models/chat/chat.go:36 的 ChatOptions 是 api.Options 别名，api/options.go:47 无标记。四种 request.go:286,268,211,330 仅判断正值，导致 0 被省略。internal/models/vlm/remote\_api.go:76-86,148 对字符串配置 temperature=0 也有相同问题。

**兼容**　标记不序列化。旧调用未标记的零值仍省略，正值照发，视觉模型缺省仍为 0.1。保持固定温度、禁采样及推理模式限制。

**验收**　调试接口分别提交省略、0、正值，核验四种出站请求中字段存在性及值，Google 核验 generationConfig。验证固定温度、禁采样、Anthropic 思考限制及视觉模型显式 0 和默认 0.1。

**依据**　[S038 · 55f5ab244](https://github.com/Tencent/WeKnora/commit/55f5ab2442664b2ed6aeb1e02c18e3eb46d7cebf)

### K035 · 嵌入服务明确拒绝时停止无效重试

以最终 ErrPermanentEmbedding 为准。仅在嵌入调用处识别类型化 4xx，408、429 除外，保留原错误链。终态处理覆盖单条、批量、文档、FAQ 和版本发布。FAQ 按已提交和验证失败数量记进度，仅终态清文件及匹配锁。复用本地事务和暂存清理，不重复删 SQL 数据。

**本地依据**　internal/models/api/endpoint.go:153 已返回 \*HTTPError。retriever/keywords\_vector\_hybrid\_indexer.go:82、194–206 原样返错或最多尝试 5 次，窗口测试仅覆盖普通失败等。knowledge\_process.go:963–997 按剩余次数决定是否重试及回退预留量，错误码仅区分限流和写入失败。knowledge\_faq\_import.go:2282–2284、2445–2451 仅读 Asynq 计数，失败填 len(validEntries)，提前 SkipRetry 仍受末次删文件条件限制。faq\_batch\_commit.go:21–94 已先暂存索引再事务切换，失败核实新 ID 未入库后清理向量，覆盖上游回滚目的。knowledge\_version.go:422–433 发布版本也调用同一 BatchIndex 并有独立清理记录。

**兼容**　沿用现有错误码、任务载荷和存量数据，无需迁移或引入原生 Ollama。无类型状态码、408、429、5xx 沿用原退避策略。保留库级存储选择、版本发布维护记录及人工确认流程。

**验收**　包裹的 400、401、404 在单条及单窗口仅调用一次，错误链可还原，文档有剩余次数仍进入提供商失败终态。408、429、503 和网络错误仍退避。分别用 Asynq 和上下文计数验证 FAQ 多批追加失败不虚增进度，替换失败保留原问答和用量，暂存向量清理且仅终态删文件并释放匹配锁。验证版本发布遇永久错误不切换当前版本。

**依据**　[S115 · d537eab60](https://github.com/Tencent/WeKnora/commit/d537eab60206710c5da407877c4d7d8b015923f2)　[S116 · 87d464322](https://github.com/Tencent/WeKnora/commit/87d4643224f7d7fd9de99533425a0a0e46978d34)　[S118 · be120da84](https://github.com/Tencent/WeKnora/commit/be120da84db72f314cd81ad6ed137d8c56e19944)　[S082 · c51097d11](https://github.com/Tencent/WeKnora/commit/c51097d116c8cde6e077426cbc27f9dfd85bb383)

### K036 · 按真实模型请求记录用量和归属

覆盖生成、向量、重排、视觉、转写。协议拆批或重试按实际请求各计一次，跨库共享向量只记一次，批量 Wiki 不套用首篇作者。记录请求来源、库、文档、任务、主体和 Key 标识以及实际模型，区分上报、估算、未知。日志不记正文、密钥及原始错误。价格来自管理员导入目录或显式配置。

**本地依据**　internal/application/service/model.go:412、464、482 提供向量、生成、视觉实例，wiki\_ingest\_batch.go:395 调用生成模型。internal/models/embedding/protocol.go:148、198 在外层分批，api/embeddings\_settings.go:133 只取配置上限，图片沿用 ImageInput 限制，api/openaiembeddings/client.go:190 已在非批量模式逐条 POST。anthropicmessages/request.go:193 和 openairesponses/request.go:233 已调整真实报文上限，vlm/remote\_api.go:146 从 vlmMaxTokens 取初值。无 modelgov 逐次预算账本、自动切换和 Agent 续调链，repository/model\_usage.go 只统计模型引用。现有请求格式已覆盖，缺口在新增计量时的请求边界和上限复用。

**兼容**　保留批量 messages、普通 input 和图片对象格式及原输入顺序。上限读取管理员下载模板后导入的模型参数或渠道配置，无内置目录。协议未给上限时生成计量先取模型 MaxOutputTokens，再按 4096 预留，视觉沿用本地 vlmMaxTokens 默认值。

**验收**　非批量 messages 三条文本或三张图在额度仅一次时只发一次，第二次拦截，批量模式仍按原上限合并。Anthropic 显式思考 16384、回答 2000 时预留 18384，跳过上限 3000 的备用模型。Responses 指定 1 时按 16，不支持该字段时不发送。

**依据**　[S119 · 5625bc5cc](https://github.com/Tencent/WeKnora/commit/5625bc5cca53036df891fca83957c7247e170e69)　[S120 · 33593fe3d](https://github.com/Tencent/WeKnora/commit/33593fe3d30fadf797c2bda68505b54d160bc874)　[S121 · 5a66b36bd](https://github.com/Tencent/WeKnora/commit/5a66b36bd510003f790a67ac0ea774c85cd2de1f)

### K037 · 独立实例的模型预算和管理员用量视图

按 UTC 日月、次数、Token、分币种费用预留和结算。默认无限制，缺价显示未知，命中硬费用限制且缺价时阻止发出。数据库先锁策略并预留，释放锁后请求，结算只更新待定记录。系统管理员用户令牌看报表和维护策略，旧修订返回 409。沿用本地模型设置和六语，无内置目录、租户或跨空间汇总。

**本地依据**　internal/application/service/model.go:197-205 已校验模型和统一渠道均启用，412-514 的五个工厂直接返回实例。getModelUsageDetails 与 repository/model\_usage.go 统计配置引用，internal/models/model.go 有目录价格，api/usage\_log.go 有用量日志，chat/concurrency\_wrapper.go:38 有并发控制，internal/database/schema.sql 未见治理四表。实际存在 knowledge\_process.go:579、1827、2228、4312 的向量、摘要、提问和转写，wiki\_ingest\_batch.go:395 的合成，image\_multimodal.go:938 的视觉，knowledgebase\_search\_rerank.go:158 的重排和 knowledge\_version.go:413 的版本处理。knowledgebase\_search.go:44、95 仅标记查询，router/task.go:154 仅标记后台。routes\_infra.go:20 与 settingsAccess.ts 已有模型、渠道管理，无调用账本、预算和备选策略。

**兼容**　默认无额度限制。语音时长独立处理，价格缺失与零价分开。管理员导入目录前已有渠道可正常使用。

**验收**　并发争抢最后一次额度，核对重试、取消、未知结算、重复结算、跨日和币种。非管理员和 API Key 不得读取或修改策略。

**依据**　[S119 · 5625bc5cc](https://github.com/Tencent/WeKnora/commit/5625bc5cca53036df891fca83957c7247e170e69)　[S121 · 5a66b36bd](https://github.com/Tencent/WeKnora/commit/5a66b36bd510003f790a67ac0ea774c85cd2de1f)　[S120 · 33593fe3d](https://github.com/Tencent/WeKnora/commit/33593fe3d30fadf797c2bda68505b54d160bc874)

### K038 · 生成模型按显式策略切换并保持执行身份

默认固定。仅允许显式配置的兼容生成模型，最多五个备选。瞬时失败或熔断后重验渠道、能力、窗口、输出上限及预算。已输出可见内容、鉴权失败、主动取消、预算拒绝、调试、签名绑定和固定视觉任务不切换。向量、重排和转写不切换。Wiki 步骤缓存按实际模型隔离。

**本地依据**　internal/application/service/model.go:197-205 已校验模型和统一渠道均启用，412-514 的五个工厂直接返回实例。getModelUsageDetails 与 repository/model\_usage.go 统计配置引用，internal/models/model.go 有目录价格，api/usage\_log.go 有用量日志，chat/concurrency\_wrapper.go:38 有并发控制，internal/database/schema.sql 未见治理四表。实际存在 knowledge\_process.go:579、1827、2228、4312 的向量、摘要、提问和转写，wiki\_ingest\_batch.go:395 的合成，image\_multimodal.go:938 的视觉，knowledgebase\_search\_rerank.go:158 的重排和 knowledge\_version.go:413 的版本处理。knowledgebase\_search.go:44、95 仅标记查询，router/task.go:154 仅标记后台。routes\_infra.go:20 与 settingsAccess.ts 已有模型、渠道管理，无调用账本、预算和备选策略。

**兼容**　仅对管理员显式设置的可替换生成任务启用。保留旧渠道及原有固定模型选择，实际窗口、图像能力、签名和输出上限必须匹配。

**验收**　验证 429、首帧超时与禁用渠道。已输出、取消、预算拦截、签名绑定和调试不切换。切换后只记录实际模型用量，Wiki 不复用不匹配的缓存。

**依据**　[S119 · 5625bc5cc](https://github.com/Tencent/WeKnora/commit/5625bc5cca53036df891fca83957c7247e170e69)　[S120 · 33593fe3d](https://github.com/Tencent/WeKnora/commit/33593fe3d30fadf797c2bda68505b54d160bc874)　[S121 · 5a66b36bd](https://github.com/Tencent/WeKnora/commit/5a66b36bd510003f790a67ac0ea774c85cd2de1f)

### K039 · 模型操作按钮补足无障碍名称

在模型卡片的更多和删除按钮绑定已有六语 menu.moreActions 和 common.delete，保留 AppIcon、操作权限和确认流程。

**本地依据**　frontend/src/views/settings/Settings.vue:54 挂载 ModelSettings。ModelSettings.vue:111–139 的两个 t-button 仅渲染 AppIcon，均未指定可访问名称，删除提示放在外层 tooltip。components/AppIcon.vue:244 对图标设置 aria-hidden。六语 model.ts 没有 modelSettings.moreActions，但六语 common.ts 已提供 menu.moreActions（英日第 52 行，其余第 613 行）和 common.delete。

**兼容**　复用六语文案，无数据或接口变更，不触及统一模型渠道及管理员下载模板、修改后导入模型目录的流程。

**验收**　六语下检查可访问性树中两按钮的名称，确认无翻译键回显。键盘操作能打开菜单、触发和取消删除确认，权限不足时对应按钮仍隐藏。

**依据**　[S158 · f32dc4bcd](https://github.com/Tencent/WeKnora/commit/f32dc4bcd3cd81c1b1e246d0352d0555ee7ee6c2)

### K040 · 重复图片的说明按原文位置写入

从原始文本收集每一处图片的区间与 URL，按位置逆序应用，防止先前替换插入的图片被再次命中。保留未引用图片追加、摘要阈值与 Wiki 原图标记。

**本地依据**　internal/searchutil/imageinfo.go:442、653、718 仍在变化中的内容上调用 strings.Replace(..., 1)。imageinfo\_match\_test.go:135 只覆盖另一个 ForChat 函数。knowledge\_process.go:1486–1488 在正文短于 imageDominatedTextThreshold 时用说明加 OCR，否则仅加说明。wiki\_ingest.go:3106 和 wiki\_ingest\_cite.go:439 会插入完整 XML，三条路径均受影响。

**兼容**　沿用现有图片 JSON 和输出标签，无需迁移。修复在重新生成摘要或 Wiki 内容时生效，已有生成结果不会自动刷新。

**验收**　复用 imageinfo\_html\_test.go 的 imageInfoJSON。前后含中文且中间隔有正文的两处相同图片应各有一个独立 XML 块，原图标签不得嵌套。另两种输出均应逐处紧跟说明，只有启用 OCR 时才附识别文本。补验说明中出现另一原文图片链接时不被重复加工，未引用的图片仍按原规则追加。

**依据**　[S164 · 3f24ee545](https://github.com/Tencent/WeKnora/commit/3f24ee545df86c76f49d596d9e357a243181f1b4)

### K041 · 按实际服务地址及能力选择部署配置

仅在协议、主机和有效端口与该类型默认地址一致时继承部署密钥和头。保留显式渠道值和协议固定头。校验重排、向量和转写的路径配置。视觉调用与连接检查传真实模型类型，管理员导入的目录不携带连接凭据。

**本地依据**　internal/router/routes\_infra.go:26-60 已限制管理、调试和测试入口，平台 API Key 单独要求 manage\_models。internal/handler/initialization.go:873 的 loadTestModel 经 BindChannelForProbe 绑定统一渠道，无工作空间凭据回退。internal/application/service/model\_catalog.go:104、398 将部署配置与管理员导入分开，禁止导入连接字段。internal/models/runtime/overlay.go:129、239-246 剔除部署模型列表但保留部署密钥和头，connection.go:28-48 在渠道密钥为空时直接取默认密钥并合并头，api/endpoint.go:132 未区分头来源。runtime/resolve.go:360、438、527 未统一校验协议路径，chat/chat.go:143、176 固定用 KnowledgeQA，vlm/remote\_api.go 经此构造客户端。现有 runtime/catalog\_test.go:401 验证环境变量加载，未覆盖按源选用。

**兼容**　空类型沿用 KnowledgeQA。空路径和以单个 / 起始且不含空白的路径继续支持，非标准旧配置在预览时提示修正。自定义源需要的凭据由对应渠道明确配置。保留部署层与管理员导入层隔离，无数据库迁移。

**验收**　用本地模拟请求核对默认端口等价、同源不同路径、不同源、渠道显式覆盖及固定头保留。验证视觉与文本不同默认地址各自生效，三类协议对合法及非法路径给出一致结果。确认模板导入仍排除连接与凭据字段，模型管理权限和平台 API Key 范围不变。

**依据**　[S236 · 3f273a1c3](https://github.com/Tencent/WeKnora/commit/3f273a1c30c46189b89af690b52739bbb1dc7923)　[S233 · 9d28d7f00](https://github.com/Tencent/WeKnora/commit/9d28d7f004039d2cf8cec14ade95020ef34642d9)

### K042 · 视觉模型连接检查使用合成图并验证完整回复

在现有 CheckRemoteModel 入口按视觉能力分流。草稿和已存模型经原渠道发送合成 PNG，不能发送图片时报告不可用。拒绝仅推理、空白、截断或未完成的结果。服务端 60 秒，前端视觉探测 65 秒。固定测试目标，保留普通文本探测和生产推理默认行为。

**本地依据**　frontend/src/components/ModelEditorDialog.vue:1112–1127 已发 channelId、vision、spec、extraConfig。internal/handler/initialization.go:873–931 的 loadTestModel 处理 channelId/modelId 二选一及渠道绑定，957–965 行按 vision 选类型后统一调用 checkChatModelConnection，1102 行起仅发送 Reply with OK，纯推理内容也可通过，无法确认渠道能否收图。internal/handler/model.go:685 的手动上传图片调试仅用于已存模型。internal/models/vlm/remote\_api.go:165 已拒绝 length，未按需拒绝 incomplete。frontend/src/api/initialization/index.ts:163 使用 utils/request.ts:59 的默认 30 秒。

**兼容**　沿用 vision 布尔字段及现有返回结构，常规文本请求保持原行为和超时。现有 Predict 默认对 incomplete 的处理不变。沿用管理员导入的模型配置及渠道凭据，无需迁移，不引入内置目录、租户凭据或原生 Ollama。

**验收**　模拟渠道断言草稿和已存视觉模型发出可解码 PNG，兼容支持视觉的聊天模型。正常正文通过，拒图、仅推理、空白、length、incomplete、超时均不可用。文本请求仍发纯文本且保持默认超时，模型测试不保存草稿，其他 Predict 调用维持既有行为。

**依据**　[S242 · 4a0a32b5a](https://github.com/Tencent/WeKnora/commit/4a0a32b5aeadc16bca3e2f3b2449a161cb9b6d90)　[S244 · f8dec6e31](https://github.com/Tencent/WeKnora/commit/f8dec6e31ddeea48556105bd026192716149cfe6)　[S246 · db548e054](https://github.com/Tencent/WeKnora/commit/db548e05433d66d43119d9847c553d9ba54e1e44)　[S245 · a382185a2](https://github.com/Tencent/WeKnora/commit/a382185a2c97141114ead571f43daea83455c17a)

### K043 · MiniMax M4 两种协议分别使用各自推理配置

ModelSpec 增加可选 alternate\_compat，先按主协议或备选协议取设置，再应用行级显式覆盖。管理员下载模板补 M4 五档映射，主协议使用 max\_tokens 和 reasoning\_effort，Anthropic Messages 使用 adaptive thinking 和 effort。保留人民币定价，旧目录不自动覆盖，同步本地 Swagger。

**本地依据**　internal/models/runtime/resolve.go:167–218、259 的 applyRawCompat 遇 layerAPI 与 target 不同便跳过。providers/minimax.go:111–115 没有启用分级 effort，也未替换 api/compat\_settings.go:124 的 max\_completion\_tokens 默认值。api/openaicompletions/request.go:370 和 anthropicmessages/request.go:161 已有按开关发送分级参数的逻辑。config/templates/models.json:285–302 已有 M4 规格与 CNY 价格，但缺少上述映射与开关。

**兼容**　本地 internal/models/api/types.go:38 仅识别四种已实现协议，无需引入 APIOllama。老条目缺字段时沿用原行为，不替换人民币计价，不自动迁移已发布目录，不推及高速版或其它型号。

**验收**　用显式导入的模板测试 /v1 与 /anthropic 的流式和非流式请求，指定 16 时均发送 max\_tokens=16。五档只发送对应协议的 effort，空值和 off 不带推理参数。行级 supports\_effort=false 可关闭目录设置，错误协议名导致预览失败且旧配置不变。

**依据**　[S241 · 68a4604a7](https://github.com/Tencent/WeKnora/commit/68a4604a7914f7d2c966618331ec6193e763b7d6)　[S239 · 240cc8d67](https://github.com/Tencent/WeKnora/commit/240cc8d67cf2f8af64b1e51e184054326bae3752)　[S240 · 330c54a07](https://github.com/Tencent/WeKnora/commit/330c54a07eea5f8652a18b43808b53ecc134dab6)

## FAQ

### K044 · 导入的推荐状态与查询、索引一致

新增 FAQ 在构造时把缺省和 true 初始化为推荐，false 为关闭，已有条目只改显式输入。仓储写入须在 FAQ 行显式传零，使用 FAQ 专用写入映射或对普通行保留原先的默认值处理。不得让通用 CreateChunks 更改普通分块的零值语义。测试以修改前普通行的真实回读为基准，不套用上游对普通块的 0 断言。历史数据不反推。

**本地依据**　本地 internal/application/service/knowledge\_faq\_import.go:1535–1551 创建新条目只赋 IsEnabled，Flags 恒为零。:2654 的推荐位处理仅覆盖已有条目更新。faq\_batch\_commit.go 的 commitFAQBatch 先经 knowledge\_faq.go:1927、1956、1982 按位生成索引并 BatchIndex，随后 swapFAQChunks 在 :132 调用 CreateChunks。repository/chunk.go:73–79 仅对 IsEnabled 使用指针，types/chunk.go:162 的 default:1 会把零写为 1，导致新条目索引按不可推荐生成、数据库却可推荐。单条创建 knowledge\_faq.go:177–204 已判断输入，但也经过同一仓储。

**兼容**　保留 is\_recommended 可选输入及现有 PG 表。历史 1 无法反推原输入，保持不变。普通块仍走原默认值。

**验收**　混合写入两种 FAQ 与普通文本，按 ID 核对数据库和索引。追加、替换和单条创建分别验证 false、true、缺省及禁用状态。普通文本与改动前回读相同，替换失败不丢旧条目。

**依据**　[S063 · 82ee1c735](https://github.com/Tencent/WeKnora/commit/82ee1c73554e0a48c0ed0465bd42ea05172ab14d)　[S054 · e822b3de4](https://github.com/Tencent/WeKnora/commit/e822b3de460e2117c6edf9d432d76506da27ec1b)　[S064 · 3693ca2da](https://github.com/Tencent/WeKnora/commit/3693ca2dad56ec4d624dac03d6e23a5f10fb1487)

### K045 · 导入绑定原目标并按实例结算

提交前及 swapFAQChunks 事务锁内复查原文档、删除状态及授权。仅追加导入遇明确的快照竞争时，复核去重、授权、容量及索引配置后重读，最多提交三次，替换冲突直接返回。旧消息缺实例号时只接受非零且相同的入队时间。保留独立版替换补偿并测试失败不清空旧条目。

**本地依据**　internal/application/service/knowledge\_faq\_import.go:1570、1597 调用 faq\_batch\_commit.go 的 commitFAQBatch，暂存向量后由 swapFAQChunks 锁行、验时间和 recheck 授权，冲突立即失败，替换依赖 task\_scopes.faq\_cleanup。standalone\_repair\_test.go:212–221 明确要求过期快照被拒。knowledge\_process.go:3203、3553 仍按文档整体出队，重解析在 OpenAttempt 前执行。extract.go:94 关闭 Neo4j 返回 false,nil，knowledge\_post\_process.go:497–510 已用 knowledge.go:298 的独立上下文补还差额，但未区分超时伴随派发失败，:402 仍用原上下文记摘要失败。

**兼容**　旧任务按非零且相同的入队时间核验，缺少依据时不释放新实例的锁。旧数据和替换补偿机制保留。

**验收**　投递前、下载后和索引暂存后分别删除重建目标，确保新容器和锁不变。仅容量变化时追加只索引一次，连续冲突最多提交三次。撤权、同题新增和替换过期不得覆盖。

**依据**　[S082 · c51097d11](https://github.com/Tencent/WeKnora/commit/c51097d116c8cde6e077426cbc27f9dfd85bb383)　[S085 · 0c1702032](https://github.com/Tencent/WeKnora/commit/0c1702032008f22e82f91115c9f1fee6994ba04a)　[S084 · 053ce1b7e](https://github.com/Tencent/WeKnora/commit/053ce1b7eeb032102449d078b4a0503278cdf1e1)　[S083 · 3ffebf848](https://github.com/Tencent/WeKnora/commit/3ffebf84836bc6197e720599f5071d50b939948e)

### K046 · 导入结果状态、文案和预检隔离

用同一统计规则驱动通知、最近结果图标和六语文案，分清新增、合并、失败与跳过，保留任务错误详情。DryRun 不读取真实导入结果，实际导入仍核对库和任务实例。

**本地依据**　本地 FAQEntryManager.vue:58 固定成功 AppIcon，1207–1233 优先取 message 且无合并时忽略成功 0，2070 完成时统一 success。2262–2289 已映射计数并检查 canViewTasks、代次及 close。knowledge\_faq\_import.go:2547–2554 生成中文消息，2807–2848 已校验库 ID 和 TaskID，缺少预检排除。frontend/src/i18n/locales 六语 knowledge.ts 已含所需文案，AppIcon.vue:72、98 已有错误及警告图标。

**兼容**　沿用 internal/types/faq.go:432 起的进度字段，缺省可选计数按 0，旧 message 保留给其他客户端。内存分支不变，无表结构调整。

**验收**　用中文 message 和 50 条全失败的英文界面验证成功 0、错误图标与错误通知，覆盖混合失败、仅部分失败、合并成功及总数 0，切换语言后摘要更新。用 miniredis 连续完成两次导入，确认前次统计及失败文件不变、后次可关闭，同 ID 预检不读实际导入统计或显示状态。

**依据**　[S157 · 3e7749a8d](https://github.com/Tencent/WeKnora/commit/3e7749a8d9082336adf0e532393f3f806937426f)　[S115 · d537eab60](https://github.com/Tencent/WeKnora/commit/d537eab60206710c5da407877c4d7d8b015923f2)

### K047 · 列表加载失败后停止自动补页

只允许当前请求成功更新列表和布局后触发自动补页。错误时恢复加载状态并显示原提示，用户滚动、筛选或刷新仍可重试。

**本地依据**　本地 FAQEntryManager.vue:1048 初始 hasMore 为真，1440–1516 的 loadEntries 已有 loadRequestSeq 防过期，但失败也会复位加载标志并定时调用 checkAndLoadMore。1535–1547 在 hasMore 为真且 scrollHeight \<= clientHeight + 50 时再次 loadEntries(true)，持续失败时会循环请求。FAQEntryManager.test.ts:67 已测过滤重置后的过期响应，缺少失败停止补页用例。

**兼容**　不改变分页接口、页码和 hasMore 语义，成功后仍等待 350 毫秒。

**验收**　模拟容器内容和视口均为 600，分别令首次请求和追加页失败，推进多个 350 毫秒检查请求数不再增长且加载状态复位。手动刷新成功后仍能按高度补页，过滤重置时旧响应不触发补页。

**依据**　[S162 · 91da83771](https://github.com/Tencent/WeKnora/commit/91da837714736d80502eaf963d036bc5e89939a4)

## 检索与读取

### K048 · Weaviate 保留关键词原始分数

保留真实有限分值，兼容数值与字符串，缺失、非数值及无穷值用原有兜底。关键词评分修正不替换向量距离换算。

**本地依据**　internal/container/engine\_factory.go:75、286–320 可按存储实例构建 Weaviate 检索引擎。internal/application/repository/retriever/weaviate/repository.go:640–695 的 KeywordsRetrieve 发起 BM25 查询，1069 已请求 score，但 1114–1135 仅识别 float64 且把关键词分强制设为 1，字符串分数保持为 0，丢失命中间的分差。score\_test.go:11 仅验证向量余弦换算。

**兼容**　兼容返回字符串或 JSON 数字的服务端，异常分数回退为 0，BM25 分值可大于 1。无需修改索引、存储结构或重建存量数据。

**验收**　将 GraphQL 模拟响应经 JSON 解码，字符串 9.205988 与数字 2.5 应分别保留，零、缺失、null、非法字符串、NaN、+Inf 和 1e999 均得到 0，保留全部九条结果及顺序。原向量余弦用例继续通过。

**依据**　[S009 · cd2ff5b74](https://github.com/Tencent/WeKnora/commit/cd2ff5b742f12de71e32ba6413806987509938df)

### K049 · 必填知识库标识拒绝空白

上游改 Python 客户端。本地 mcp-go v1.1.1 的 RequireString 只查类型，scope.go 的空选择会返回全部授权库。仅在要求单库的新增和列表入口拒绝空白，避免误选第一个可见库。可选多库检索继续允许省略。

**本地依据**　独立版入站 MCP 直接调用 Go 服务。internal/mcpserver/tools\_ingest.go 的 handleAddDocument 和 tools\_retrieve.go 的 handleListDocuments 对必填 knowledge\_base\_id 只检查 RequireString 错误。go.mod 指定的 mcp-go v1.1.1 的 mcp/tools.go:182 仅校验存在且为字符串。scope.go:118–125 的 selectKnowledgeBases 略过空白后返回全部已授权库，两处调用均取 kbs\[0\]，可能误列或误写首库。optionalKnowledgeBaseSelectors、documentSearchTargets 和 knowledgeInKnowledgeBases 已校验各自的空白项。

**兼容**　继续接受合法库 ID 和精确库名，保留搜索、Wiki 等可选参数省略时的默认范围，不改存量数据。

**验收**　单库及多库端点下，两工具收到空串或纯空白应返回参数错误，不调用列表、手工创建或 URL 创建服务。合法 ID 及库名应选中指定库，授权范围外仍拒绝，省略可选搜索范围仍正常。

**依据**　[S011 · 5cd1a6a6d](https://github.com/Tencent/WeKnora/commit/5cd1a6a6d0ff9f140da0240147a0f81ce251a24d)

### K050 · 已授权读取的 FAQ 可按答案匹配

按查询词分别检查正文、标准问题及答案，单个匹配表达式不跨字段。仍按原有启用状态、片段预算和分页返回。只修文档内读取。

**本地依据**　独立版入站 MCP 的 internal/mcpserver/tools\_retrieve.go:365–406 handleReadDocument 校验范围后将 query 转给 kbtools.NewReadDocumentTool。internal/kbtools/read\_document.go:230–240 已读取启用的文本与 FAQ，451–456 却只查增强正文和标准问题，506–511、631 起已从元数据计算预算并展示答案。internal/application/service/knowledge\_faq.go:1617 的 buildFAQChunkContent 仅在 question\_answer 模式写入答案，因此仅索引问题时可见答案会漏查。

**兼容**　直接使用存量 FAQ 元数据，无需重建索引或改变索引模式。MCP 继续只透传关键词 query，正则只沿用 kbtools 内部已有入口。

**验收**　以 question\_only 多答案 FAQ 验证仅答案、问题加答案、跨答案多词能命中，缺词或仅负向问题不命中。内部正则验证单字段锚点、真实换行可匹配且不跨字段，检查普通文本与坏元数据回退、结果计数及分块 ID。

**依据**　[S014 · ba04f7cf0](https://github.com/Tencent/WeKnora/commit/ba04f7cf0ff88a4e6efb7e390ee8451d8c58b47d)

### K051 · 只让已发布的有效切片参与召回

PG 关键词与向量查询在排序截断前按存活块过滤。远端查询按本地库授权及已发布块 ID 核验并有限补查。保留已有图片补查，避免未发布新块挤掉当前可见结果。

**本地依据**　internal/application/service/knowledge\_process.go:3179-3211 已延迟原地清理并开新处理代次，但 processChunks 在 630-654 按文档删除旧块及索引，847 先写块，938 才逐窗索引，失败路径 963-968 仍整文档删除，1090 单独投后处理。image\_multimodal.go:1027 使用 Redis 计数。repository/retriever/postgres/repository.go:250、361 未先筛存活块，knowledgebase\_search\_image.go:221 仅补被剔除的图片。datasource\_service.go:543-551 仍用原对象回写同步失败，可能覆盖并发暂停或已接手进度。

**兼容**　存量块按当前有效发布关系参与查询。外部索引沿用现有 ID 格式、权限和检索阈值。

**验收**　在 PG 和外部引擎让排在前面的命中均为暂存或失效块，确认下一批有效块可返回。回读失败不放行未经校验的结果。

**依据**　[S140 · a34ca57af](https://github.com/Tencent/WeKnora/commit/a34ca57af7111d16c14b6c2dec0f276ff4d659b8)

### K052 · 入站 MCP 列出的工具与有效授权一致

借用上游按目标能力注册工具的规则。filterTools 与 guardTool 共用判定，要求同一库同时具备相应动作和有效索引。search\_knowledge、grep\_chunks 要求向量或关键词能力，Wiki 三个工具要求启用 Wiki。保留勾选、限速和处理器逐项复核，不增加图谱工具。

**本地依据**　本地无 Agent 注册流程，internal/application/service/graph\_search.go:43 已按 IsGraphEnabled 校验，internal/types/knowledgebase.go:843 同时检查图谱索引和抽取开关。入站 MCP 存在对应差距。internal/mcpserver/server.go 的 toolAvailable 只要求端点启用工具且任一库通过对应动作的 CheckPolicy，filterTools 和 guardTool 均依此判断。tools\_retrieve.go:175、236 和 tools\_wiki.go:66 才按 scope.go 的 retrievableKnowledgeBases、wikiKnowledgeBases 筛选，故仅绑定纯 Wiki 库的端点仍可能列出无法执行的检索工具，反之亦然。

**兼容**　保持端点存量白名单、工具名、参数、结果及顺序，动态过滤不回写配置。保留独立 IAM、授权来源及 API Key 范围，避免跨库拼接权限与能力。

**验收**　同一白名单下验证纯 Wiki、纯关键词、混合库及无匹配库的 tools/list 和 tools/call。仅无权库具备所需能力时隐藏该工具。列表生成后关停索引或收回授权，调用时重新判断。混合范围指定不匹配的单库仍按原规则拒绝，文档读取不受影响。

**依据**　[S124 · e09481552](https://github.com/Tencent/WeKnora/commit/e09481552bd15752d450ca08b167d09a75229f5f)　[S125 · 3e477b671](https://github.com/Tencent/WeKnora/commit/3e477b6716a8e1068685d13d8df455a9c0d8e8b5)

### K053 · ParadeDB 中排除生成问题的前缀判断

只把 PG 关键词查询中的前缀拼接改成 concat(chunk\_id, '-')，保留 starts\_with、来源类型、绑定参数、库交集和评分函数。与已发布块过滤一并验证，向量判断不变。

**本地依据**　internal/application/service/knowledgebase\_search.go:465-468,548,558 按检索库与关闭问题生成的库取交集。postgres/repository.go:290,801-816 仍向关键词查询加入含 \|\| 的前缀表达式。向量路径第 422 行另用 GeneratedQuestionRowPredicate。已有 keyword\_retrieval\_integration\_test.go 的 TestKeywordsRetrieveWithQuestionGenerationOff 依赖真实 ParadeDB 和环境变量，缺少独立 SQL 形态断言。

**兼容**　沿用 source\_id 的块 ID 加连字符前缀，无需改表、迁移或重建索引。若另引入活跃块过滤，真实 BM25 测试需同时准备对应的 chunks 行。

**验收**　空列表返回 nil，多库占位符与参数顺序匹配，SQL 使用 concat 且不含 \|\|。真实 BM25 检索关闭问题生成的库时 TopK=1 命中正文且分数为正，混合检索仍可召回开启库的生成问题，无 XX000。

**依据**　[S144 · ee0b7e628](https://github.com/Tencent/WeKnora/commit/ee0b7e628789213248c7cd5414cd4b1f3ededc33)　[S140 · a34ca57af](https://github.com/Tencent/WeKnora/commit/a34ca57af7111d16c14b6c2dec0f276ff4d659b8)

### K054 · 相邻文本按已知的真实重叠拼接

共享 MergeTextChunks 先校验新块字符长度与坐标跨度，再验证前后文字相同，按已知长度去重。校验失败保留原文本搜索，保留间隙分隔及完全覆盖处理。手改 Wiki 块按独立段处理。

**本地依据**　internal/searchutil/chunkmerge.go:165 已有 AppendWithExactOverlap，但 MergeTextChunks:237 仍直接调用第 124 行的 AppendWithOverlap。正重叠时搜索最长后缀，重复行的匹配可能长于真实重叠而删掉正文。internal/application/service 下 knowledge\_process.go:1463 的摘要、wiki\_ingest.go:3072 的 Wiki 和 graph.go:351 的图谱均使用此函数。已有单测覆盖精确函数，缺少重复正文合并回归。

**兼容**　旧块补写表头、HTML 实体造成长度偏差或首尾校验失败时保持原有模糊匹配。缺失 EndAt 时仍独立拼接，无需迁移存量分块。

**验收**　按字符坐标切分重复行、周期日志及中文列表，合并后逐字等于原文。零重叠保留相同句子，长度不符或内容错位时走旧逻辑，间隙分隔与补表头场景保持原行为。

**依据**　[S156 · e651516b8](https://github.com/Tencent/WeKnora/commit/e651516b8695d7d704b15ff5dd3ba407909402e5)　[S015 · 3d7c0f137](https://github.com/Tencent/WeKnora/commit/3d7c0f13708bb50da66f13eaf655d5fae19670b0)

### K055 · 稳定合并分块中的图片证据

先按块 ID 排序，再以 URL 或回退的 OriginalURL 合并。保留首条基础记录，OCR 和说明各自取首个非空值，不覆盖已有非空内容。两处序列化仍按 URL 排序，保留禁用块过滤和 PDF 页引用。

**本地依据**　internal/searchutil/imageinfo.go 的 collectChildEvidence 在单个目标块内已合并互补字段，但 :328 的 MergeImageInfoJSON 仍直接遍历 map 并用 seen 丢弃同键后续整条记录，且未排序。internal/application/service/knowledge\_process.go:1471–1489 的摘要和 wiki\_ingest.go:3101–3106 的 Wiki 正文重建会因此缺少图注或 OCR。本地缺少 imageinfo\_sort\_test.go。

**兼容**　沿用现有 ImageInfo JSON、OriginalURL 回退和无有效图片时返回空串的约定，存量数据无需迁移。go.mod 的 Go 1.26.0 可直接使用 maps.Keys 和 slices.Sorted。

**验收**　复现三块同图的互补与冲突场景，改变输入顺序反复合并，断言只输出一条且两个字段各取首个非空值。覆盖仅有 OriginalURL、多图排序、坏 JSON 和双空地址。核对图片型文档摘要与 Wiki 正文同时保留 OCR 和图注，文字型摘要仍只加图注。

**依据**　[S001 · f2a246292](https://github.com/Tencent/WeKnora/commit/f2a246292687a1c16ef0e82e011f714ca50d3679)　[S163 · 2bb781eb6](https://github.com/Tencent/WeKnora/commit/2bb781eb6a25bc48c0d5b52d1d7ee259d8996a90)

## 数据源

### K056 · 飞书 Wiki 在局部失败时保留正确副本

只把列举不完整的原节点及祖先标记为不完整。其他分支继续按原件去重，已删除或不可访问原件的快捷方式不得因此消失。

**本地依据**　internal/container/container.go:1038、1042 为飞书和 Lark 注册同一 Wiki 连接器。internal/datasource/connector/feishu/wiki/connector.go:315–339 仅在 err == nil 时过滤，任意分支列举失败都会让其他分支的重复快捷方式进入同步。paths.go:21 仅接收节点，paths\_regression\_test.go:125 已覆盖原节点自身失败时保留可访问副本。

**兼容**　失败列表采用可变参数，兼容现有单参数调用。继续返回部分错误，不改变节点 ExternalID、增量游标或存量文档版本。

**验收**　增量同步时无关分支失败，成功项仅含 origin 与 other，保留失败记录。原节点自身或其下级目录失败时仍能同步快捷方式和可访问子项。原节点在选区外、仅能通过另一快捷方式访问或空间标识冲突时不误删。

**依据**　[S007 · 066032b34](https://github.com/Tencent/WeKnora/commit/066032b342caf81364d6e5beaa1da7e53c4e6ad5)

### K057 · 企业微信微盘按空间和选中资源同步

以可见空间为根，逐层浏览、搜索并明确勾选目录或文件。支持在线正文，按外部 ID 与内容指纹处理新增和更新。换机器人先暂停并清旧范围，再验证启用。仅以机器人读取来源，保留本地数据源授权、库级存储、版本及人工确认，撤选不删，默认关闭同步删除。

**本地依据**　本地 internal 与 frontend/src 未检出 wecom\_drive 或 wecomdrive。internal/types/knowledge.go:28 的 wecom 仅是已有渠道。internal/container/container.go:1034、internal/datasource/connector.go:309 有钉钉等注册与元数据。datasource\_service.go:235、1154 的草稿激活和超限分支仅特判钉钉，:1369 的 Emit 已有逐项隔离但未反馈微盘拒收，:1841–1866 已按库、数据源、外部 ID 查找并按冲突策略替换。knowledge\_create.go:1214 仅列 GitLab、Confluence、Seafile 和 Nextcloud。DataSourceEditorDialog.vue:766 及其 test.ts:411 已有钉钉配置与测试，缺微盘范围选择和换 Bot 流程。

**兼容**　沿用资源键 类型:ID、settings.wecom\_names、外部 ID wecom\_drive:文件ID、SourceResourceID 及按 Bot 隔离的 SyncCursor，既有 wecom 渠道和其他连接器保持原义。默认关闭同步删除，不复制源端成员权限。分页接口和限流错误需随 a67ae905f 配套，保留旧 ListResources 调用。无需安装企微 CLI，golang.org/x/term v0.44.0 仅交互验证用。

**验收**　覆盖空范围草稿可探测但不可激活、换 Bot 后第二次保存失败仍暂停且旧选择已清、跨页与重叠范围只导入一次、同内容不同外部 ID 并存、无变更跳过、在线正文变化触发更新。验证表格缺页、超限、入库失败及授权丢失保留旧文档并可重试，限流续跑不重复累计，撤选不删除。验证越权库与超出 API Key 范围的请求被拒，六语来源和预览正常。

**依据**　[S128 · 673e78551](https://github.com/Tencent/WeKnora/commit/673e785516f8c191a19e72f2298724f2d9d757ac)　[S126 · f8b6bb114](https://github.com/Tencent/WeKnora/commit/f8b6bb11412f0ee43e7c04da90e25b4f06a16685)　[S127 · a67ae905f](https://github.com/Tencent/WeKnora/commit/a67ae905fea9e95b9068ead3334a2ddebcfd344d)

### K058 · 微盘分页和限流后续传

发现接口按需分页，目录同步逐页去重，校验整页范围和文件长度。仅明确限流时按机器人冷却，保留有效断点、已入库计数和运行状态。切换范围丢弃旧响应，暂停或耗尽按当前同步实例结算。

**本地依据**　internal/types/datasource.go:21–44 与 internal/datasource/connector 下无 wecom\_drive。internal/handler/datasource.go:333 和 frontend/src/api/datasource/index.ts:135 只按 parent\_id 取整层，DataSourceEditorDialog.vue:401、546 使用数组。internal/application/service/datasource\_service.go:416 验证失败置 error，1464 仅读 Asynq 重试次数，1510–1517、1648 流式抓取报错立即记失败且未暂停源转 error。knowledge\_clone\_move.go:1071 已有兼容本地执行器和 Asynq 的 taskRetryState。飞书 core/client.go:364 等有独立退避，但未映射为这一共享错误。

**兼容**　依赖微盘基础连接器。无分页参数继续返回数组，其他来源沿用原接口和超时，未实现分页时拒绝分页请求。仅对明确的 ErrRateLimited 保留状态，微盘专属计数及游标判断按类型隔离。沿用存量同步日志、指纹和游标结构，无需改 PG 表。

**验收**　覆盖旧数组、新分页、页长越界、空页续取、跨页去重、切换目录丢弃旧响应、越权拒绝。模拟 429 和 850005，验证同 Bot 冷却、轮询不重建任务、首个断点前全量重试不沿用上轮游标、后页限流保留已入库进度与统计、截断文件不写成功指纹。重试中维持 running，耗尽只记该轮失败，已启用源继续调度，暂停源编辑后仍暂停。

**依据**　[S127 · a67ae905f](https://github.com/Tencent/WeKnora/commit/a67ae905fea9e95b9068ead3334a2ddebcfd344d)　[S126 · f8b6bb114](https://github.com/Tencent/WeKnora/commit/f8b6bb11412f0ee43e7c04da90e25b4f06a16685)　[S128 · 673e78551](https://github.com/Tencent/WeKnora/commit/673e785516f8c191a19e72f2298724f2d9d757ac)

### K059 · 跨副本调度和入队失败的状态一致

按 WEKBGO\_REDIS\_NAMESPACE 广播来源 ID 与动作。收到消息、重连及每五分钟回查数据库，忽略旧读，未确认删除不撤计划。跳过手动来源，验证恢复写库后重挂。消费者先声明接手，手动和定时入队失败只收尾匹配的未接手日志。

**本地依据**　internal/datasource/scheduler.go:128–208 仅维护进程内 entries，触发时只查 active，未排除已改手动的来源。现有运行中检查、按分钟任务 ID 去重和日志清理不能同步计划。repository/datasource\_repo.go:58、166 已区分缺失并支持 FindActive。service/datasource\_service.go:423 验证恢复只写库，1673 的重挂仅覆盖同步恢复。cmd/server/main.go:85–151 只有 Handler，已有分段停机和二次信号，但清理后才取消订阅。router/task.go:310 仍执行 srv.Run，sync\_task.go:145 的执行器没有停机入口。container/cleanup.go:102 已逆序执行，container.go:102、199–256、1092 未配齐连接和任务清理。initDatabase:369 已用 URL 编码凭据，固定 disable，schema.go:75 用 lib/pq，运行时用 pgx。user.go:90 在缺省或旧占位值时随机生成 JWT 密钥。无邀请路由，router/routes\_auth.go:27 的销户验证用进程限流，internal/ratelimit/limiter.go:51 已有 Redis 降级实现。internal/stream/factory.go 虽在，容器没有接入聊天流，也无桌面端、自动化或联网搜索临时库。

**兼容**　无 Redis 沿用单机调度。全部实例支持消息后才能依赖跨实例对账。沿用现有来源 ID 和同步日志。

**验收**　双副本覆盖编辑、暂停、转手动、删除、乱序、断线漏报、查询失败与验证恢复。同分钟只入队一次。入队失败晚于消费者接管或暂停时，旧状态不得回写。

**依据**　[S152 · 430a701e0](https://github.com/Tencent/WeKnora/commit/430a701e0ddab97149dc158b073f7f54d724cd51)　[S140 · a34ca57af](https://github.com/Tencent/WeKnora/commit/a34ca57af7111d16c14b6c2dec0f276ff4d659b8)

### K060 · 保留已有凭据并隔离敏感配置日志

普通配置更新在写入时保留当前凭据子树，专用接口处理替换与清除。数据源嵌套字符串和存储实例显式新值使用专用明文写入入口，失败返回错误。保留非字符串类型。敏感配置路径不记录请求及响应正文，保留访问元数据与权限审计。

**本地依据**　独立版没有 IM 渠道表和处理器，types/session.go:264 仅有 IMChannelID 字段。共享逻辑有实际落点。internal/types/datasource.go:541、600 仅处理凭据第一层字符串，utils/crypto.go:29 遇保留前缀直接返回，解密失败的字段会置空。application/service/datasource\_service.go 的 updateDataSource 把解析后的旧凭据与新设置重新序列化，repository/datasource\_repo.go:82 普通更新会写回整个 config，可能覆盖不可读或并发更新的凭据。PatchSyncSettings:419 已有原配置比对。router/routes\_infra.go 注册 /datasource 和 /storage-backends，middleware/logger.go:196、217 对模型渠道跳过正文，未覆盖上述凭据管理路由。

**兼容**　沿用 data\_sources.config JSONB、既有明文及 enc:v1: 数据，不全局改写 EncryptAESGCM 的幂等语义。仅对明确的新明文使用 Always，无密钥时沿用普通明文兼容行为并拒绝新凭据中的保留前缀，保留 RSS 的非凭据字段规则与专用删除接口。

**验收**　扩展 internal/types/datasource\_test.go 覆盖嵌套字符串、数字布尔值、旧明文及新明文往返。验证缺失或轮换密钥时修改元数据不会改写原凭据，并发换凭据后旧配置提交不回滚新值。扩展 TestSkipsBodyLoggingForSecretRoutes 验证创建、凭据更新、连接测试跳过正文，普通路由不受影响。

**依据**　[S231 · d0569a0dc](https://github.com/Tencent/WeKnora/commit/d0569a0dce09a21e12d3fadca358a3325c9ace76)　[S232 · e6dda4e19](https://github.com/Tencent/WeKnora/commit/e6dda4e19535469fb1484e0dc87c0a4129aecaa0)　[S143 · 0aadb3112](https://github.com/Tencent/WeKnora/commit/0aadb3112cad9b6a3066e7bca1bf4852fd1ad936)

## Wiki

### K061 · 手工编辑与禁用来源在重建时生效

手改块作为独立段，未改段才按坐标处理重叠。正文、标题候选、图片和引用按同一有效来源规则取值，仍用原始块集合识别禁用的 OCR 父块。

**本地依据**　internal/application/repository/chunk.go:204 按文档和类型取回含禁用项的分块。internal/application/service/wiki\_ingest.go:3063、3081 只按类型筛选，统一合并并汇集图片父块 ID。internal/searchutil/chunkmerge.go:145–150 的 AppendWithOverlap 会连同重叠前新增的前缀一起裁掉。wiki\_ingest\_batch.go:1426 从原始 chunks 取缺省标题，1565 才调用已有的 wikiCitationChunks。chunk.go:546、573 已保存原文并递增修订号，knowledge\_process.go:1388 已有排序函数，普通文档摘要路径的修订保护未覆盖 Wiki。

**兼容**　沿用 ContentRevision、SourceContent 和现有无租户仓储接口。旧修订缺少原文时完整保留，有原文且正文相同的启停或回滚仍按原规则去重。编辑边界允许重复重叠文字。无需迁移。

**验收**　核验 Wiki 候选词和摘要输入完整保留重叠前、后的人工增补。未改、恢复原文、仅切换启用状态及旧修订相邻的未改段只保留一次重叠。禁用首块及其 OCR、共享图片说明不得进入正文或回退标题，独立 OCR 仍可用。

**依据**　[S015 · 3d7c0f137](https://github.com/Tencent/WeKnora/commit/3d7c0f13708bb50da66f13eaf655d5fae19670b0)

### K062 · 锁行时复查任务领取状态

生产逻辑来自 a34ca57af，267a8d8e 只补测试。PG 的 claimBatch 在内层选中候选后，锁行的外层也检查 claimed\_at 为空或早于 staleBefore。快照后首项被其他事务领取时，同批领取后续可用项。指定文档的 ClaimKnowledge 不得改领别的文档。

**本地依据**　internal/application/repository/task\_queue.go:243–257 的 ClaimBatch 和指定文档的 ClaimKnowledge 共用 claimBatch。PG 查询第 286 行外层仅 WHERE id IN，内层按快照过滤 claimed\_at，第二步按 ID 筛选时才再查领取时间，首项可耗掉唯一名额而返回空批。本地没有对应并发测试，service/standalone\_repair\_test.go:96 使用连接内临时表，无法覆盖多连接时序。

**兼容**　使用独立测试 schema，写入、领取和观察等待状态需要至少三个可同时连接同一 schema 的会话。使用 PG 默认读已提交隔离级别，无生产迁移。

**验收**　确认领取事务取得快照后才提交 first，单次 ClaimBatch 必须无错、只返回 second，不能返回空或重领 first。指定 first 的 ClaimKnowledge 应返回空，不能改领 second。

**依据**　[S140 · a34ca57af](https://github.com/Tencent/WeKnora/commit/a34ca57af7111d16c14b6c2dec0f276ff4d659b8)　[S030 · 267a8d8e9](https://github.com/Tencent/WeKnora/commit/267a8d8e90ae407c35053b1281862b455381d430)

### K063 · 限时生成和断点续跑共用来源校验

把长文抽取、整页归并、可选目录和收尾纳入同一总时限。默认 1 小时，规范化到 1 秒至 24 小时，领取有效期不短于 90 分钟或总时限加 30 分钟。持久化有效分段，重试验证请求、图像映射、模型与已发布来源后复用，旧执行者的迟到结果不生效。

**本地依据**　本地 internal/application/service/wiki\_ingest.go:44、612、1122–1124、1252、2673 固定领取 90 分钟、任务 60 分钟、单一复查 ID，失败按待办计数释放，输出固定 32768。document\_progress\_start.go:67、115 与 internal/container/recover\_pending\_wiki\_tasks.go:90 也写死时限。wiki\_ingest\_batch.go:591 实时撤回查询失败仅告警，639、700 共用批次上下文，1408–1409 在 32768 字符截尾，2101 直接赋摘要。已有页快照和冲突重试（wiki\_ingest\_page\_retry.go），但 repository/wiki\_page.go:223 仅按 ID、正文版本更新，knowledge\_delete.go:300 无删除快照，wiki\_lint.go:184 仅看正文长度。internal/database/schema.sql:430、563 有待办和页面，无持久页回执、Map 步骤和来源表。WikiBrowser.vue:1376 解析来源链接，internal/mcpserver/tools\_wiki.go:153 复用 kbtools/wiki\_tools.go:948、1036 的正文及页级范围判断，均无独立来源说明。

**兼容**　沿用 WEKBGO\_WIKI\_ 前缀，超时和来源阈值默认 1h、65536 字节、32 个来源，额外改写字节限制 0 仅关闭该项。保留旧任务较短截止时间，调低配置前排空旧任务。PG 新装及存量库均补表，来源版本默认 0，详情字段 contribution\_version、contributions 可选，旧正文及无法归属的引用原样保留，正文回滚不恢复已撤来源。任务删除级联清除中间结果，页面软删除同步清理说明。

**验收**　短时限下慢文档及目录超时不阻断其他页。重启只复用同模型、同输入、同来源的步骤。换图、移库、换版本、接管后拒绝旧结果。

**依据**　[S089 · 568e4fc14](https://github.com/Tencent/WeKnora/commit/568e4fc14462f3a079ec7dce9563637b2a506f34)　[S092 · 7936139e2](https://github.com/Tencent/WeKnora/commit/7936139e25cd4bf2e8cc0f911eef68a9bdff2fc6)　[S108 · 5ac734457](https://github.com/Tencent/WeKnora/commit/5ac734457705dd122831b37264de707508797e98)　[S110 · 2ddfb11e8](https://github.com/Tencent/WeKnora/commit/2ddfb11e867d9dd97e0786a00e2611cdafd7ea3e)　[S216 · dc74b04fe](https://github.com/Tencent/WeKnora/commit/dc74b04fefe6cb179c7a30f5c24701664074718d)　[S203 · a24367d00](https://github.com/Tencent/WeKnora/commit/a24367d0011d6685ebddc0ee081e5d3b13e4d726)

### K064 · 多来源页独立更新，撤回不误删其他来源

已采用分来源更新、正文达到 65536 字节或合并新增后不同来源达到 32 个时走来源路径。相同来源的撤回和新增合成一次替换，保留原正文，按当前来源过滤引文。短正文页整理前复核来源，纠错时恢复链接。界面在正文外折叠展示只读说明，沿用原件查看权限与 MCP 输出预算。

**本地依据**　本地 internal/application/service/wiki\_ingest.go:44、612、1122–1124、1252、2673 固定领取 90 分钟、任务 60 分钟、单一复查 ID，失败按待办计数释放，输出固定 32768。document\_progress\_start.go:67、115 与 internal/container/recover\_pending\_wiki\_tasks.go:90 也写死时限。wiki\_ingest\_batch.go:591 实时撤回查询失败仅告警，639、700 共用批次上下文，1408–1409 在 32768 字符截尾，2101 直接赋摘要。已有页快照和冲突重试（wiki\_ingest\_page\_retry.go），但 repository/wiki\_page.go:223 仅按 ID、正文版本更新，knowledge\_delete.go:300 无删除快照，wiki\_lint.go:184 仅看正文长度。internal/database/schema.sql:430、563 有待办和页面，无持久页回执、Map 步骤和来源表。WikiBrowser.vue:1376 解析来源链接，internal/mcpserver/tools\_wiki.go:153 复用 kbtools/wiki\_tools.go:948、1036 的正文及页级范围判断，均无独立来源说明。

**兼容**　沿用 WEKBGO\_WIKI\_ 前缀，超时和来源阈值默认 1h、65536 字节、32 个来源，额外改写字节限制 0 仅关闭该项。保留旧任务较短截止时间，调低配置前排空旧任务。PG 新装及存量库均补表，来源版本默认 0，详情字段 contribution\_version、contributions 可选，旧正文及无法归属的引用原样保留，正文回滚不恢复已撤来源。任务删除级联清除中间结果，页面软删除同步清理说明。

**验收**　检查字节与来源数量两个临界值，多来源重解析和撤回不影响其他来源，旧快照不能清新反链。核对手工编辑、正文回滚、来源标题、图片授权及 MCP 阅读预算。

**依据**　[S089 · 568e4fc14](https://github.com/Tencent/WeKnora/commit/568e4fc14462f3a079ec7dce9563637b2a506f34)　[S092 · 7936139e2](https://github.com/Tencent/WeKnora/commit/7936139e25cd4bf2e8cc0f911eef68a9bdff2fc6)　[S090 · 77864f0fe](https://github.com/Tencent/WeKnora/commit/77864f0feaf865f2ce763ce30d056a7d875cf713)　[S091 · 8f02a73ff](https://github.com/Tencent/WeKnora/commit/8f02a73ff2616174d1f56be84f46ebaed6f41a31)

### K065 · 长文逐段抽取并生成全文摘要

重建全文再判断可用文字。未知窗口默认 32768 个码点，否则取窗口三分之一并限制在 512 至 32768 之间。按自然边界切段并保留图片及长表头，组内最多 4 个并发。仅补提失败段，按原顺序合并标题与 slug。摘要最多做 4 次中间压缩，再分摊裁剪。单段沿用旧模板，超时、取消或停用后不再补提。

**本地依据**　internal/application/service/wiki\_ingest.go:38 固定 32768，wiki\_ingest\_batch.go:1408–1417 先截断再判文字，1462、1466、1536 的候选、旧提取和摘要仅收到前缀。1564 虽把 wikiCitationChunks(chunks) 交给引用分类，但文首全图会在此前跳过，且分类无法补全独立生成的摘要。wiki\_ingest\_cite.go:72 仍接收单字符串。已有 wiki\_ingest\_dedup.go:209、359 的标题规范化、身份合并及 wiki\_ingest.go:2616、2636 的截停判断和带停止原因的生成函数。internal/types/prompts\_wiki.go:60 只有原单篇摘要模板，未见分段实现或 TokenLimits 方法。

**兼容**　短文维持单次抽取及原摘要格式，保留 summary 标识、旧页面 slug、引用块 ID 与知识库范围。沿用统一模型渠道，能取得上下文窗口时按最终预算缩小，未知时默认 32768。无需引入 Agent 或改库表。仅消费当前已发布文档的块，兼容 knowledge\_version.go 的 publishDocument 和回滚，不绕过版本发布或相似度确认。旧摘要在重摄取后才受益。

**验收**　覆盖恰好窗口与多一字的中文文档、跨段台账表头和末行实体、首段图片而末段正文、全图跳过。核对短文调用次数、乱序完成后实体与概念去重及旧 slug 延续、局部坏 JSON 补提与全坏回退、摘要超长分层合并、空白或截停不写残缺页、取消无追加调用。小窗口和未知窗口分别验证预算，重解析后引用指向当前版本块。

**依据**　[S108 · 5ac734457](https://github.com/Tencent/WeKnora/commit/5ac734457705dd122831b37264de707508797e98)　[S110 · 2ddfb11e8](https://github.com/Tencent/WeKnora/commit/2ddfb11e867d9dd97e0786a00e2611cdafd7ea3e)　[S089 · 568e4fc14](https://github.com/Tencent/WeKnora/commit/568e4fc14462f3a079ec7dce9563637b2a506f34)　[S092 · 7936139e2](https://github.com/Tencent/WeKnora/commit/7936139e25cd4bf2e8cc0f911eef68a9bdff2fc6)

### K066 · 阅读历史只记录成功打开的页面

侧栏、正文链接、深链、问题与索引统一导航。只有最新请求成功后才更新详情和历史。初始化、问题、刷新和回索引各自校验当前目标，不抢占用户刚发起的跳转。

**本地依据**　本地 frontend/src/views/knowledge/wiki/WikiBrowser.vue:3712–3748 的 selectPage 和 navigateToSlug 在请求前入栈、退出索引，响应直接赋值。2809、3751 开索引和返回未使在途请求失效，3295、3700 刷新和问题无序号，1097 失败后仍展开问题。3114–3192 保存、覆盖、删除及回滚缺少当前草稿或页面校验。wikiBacklinkBrowser.test.ts:177 只验证失败后页面、反链标题和日志，未检查历史或乱序。

**兼容**　仅改前端阅读状态，沿用 getWikiPage 和 pending 问题接口、原 WikiPage 历史项及反链标题映射，无需迁移数据或引入上游侧栏组件。

**验收**　用可控延迟模拟从首页依次打开慢页和快页，慢页晚到时快页不变且返回直达首页。失败不改索引或历史，旧问题、旧刷新和卸载后的回包不覆盖当前页。返回索引清空历史，删除前后完成的其他页面导航均保留，重新打开同页草稿不接收旧覆盖请求，保留只读权限测试。

**依据**　[S133 · a910f826f](https://github.com/Tencent/WeKnora/commit/a910f826f93d1b39611342be1cfbbd9da01f5387)　[S131 · b05c61327](https://github.com/Tencent/WeKnora/commit/b05c61327cb6073c55a93601f9bb9445f22a294d)　[S132 · 1a5cbbbfd](https://github.com/Tencent/WeKnora/commit/1a5cbbbfd7544b81489d73aa87cb6526ac3bc791)

### K067 · 保存、冲突与删除只改变对应页面

按库、slug、编辑状态和草稿引用核实保存回调，重复保存只发一次。409 由用户确认后覆盖。删除只清目标历史和对应请求，更新问题、搜索和标题缓存。保留编辑、删除的独立权限。

**本地依据**　本地同目录 WikiBrowser.vue:3092-3178 仅监听 slug 变化退出编辑。savePageEdit 检查 canEdit 和选中页后，响应直接合并到届时选中页，409 直接写冲突版本。overwriteSavePage 取版本后用当下草稿提交，reloadLatestIntoEditor 无条件重开。confirmDeletePage 检查 canDelete 后等待成功便无条件清空选中页与编辑状态，未清理历史。3295、3700-3765 的刷新、问题和跳转缺少请求顺序校验，跳转先压栈。2985-3022 重载清空搜索且可能自动打开路由页或索引，3250 未显式更新搜索命中项，3780 的搜索可被旧结果覆盖。7433 已加载抽屉样式。wikiBacklinkBrowser.test.ts 覆盖顺序刷新、保存保留标题与只读限制，缺少交错完成用例。

**兼容**　保持现有 Wiki API、version 乐观锁、409 current\_version、库级权限和用户主动覆盖流程。复用或补齐导航与搜索请求失效机制，无需迁移，来源笔记非前置依赖。

**验收**　延迟 A 页保存、冲突或刷新至 B 页打开后，B 的详情和编辑状态不变。同一草稿经后台刷新后仍能处理成功及 409，取消或重开后旧取版本和重载不得提交新稿或重开编辑。A 删除在 B 打开前后完成均停留于 B，返回不出现 A，未完成的 A 请求也不能恢复它。过滤中删除、改名及旧搜索迟到时结果正确，保留只读权限测试。

**依据**　[S132 · 1a5cbbbfd](https://github.com/Tencent/WeKnora/commit/1a5cbbbfd7544b81489d73aa87cb6526ac3bc791)　[S131 · b05c61327](https://github.com/Tencent/WeKnora/commit/b05c61327cb6073c55a93601f9bb9445f22a294d)

### K068 · 目录和图谱各自维护搜索状态

目录分页和观察器归侧栏管理，图谱与侧栏分别持有查询状态。清空、切库、退出或重查后先前请求失效，包括错误和加载状态。无命中显示空结果，刷新保留搜索词并重查，改名同步更新反链标题。

**本地依据**　本地 KnowledgeBase.vue:2531 已按 kbId 重建。wiki/WikiBrowser.vue:2985 起 loadPages 清掉搜索结果、先等索引再加载目录。228-229、3780-3798、5308 起的回车和防抖各自触发 doSearch，共用目录 loading，旧请求可覆盖新词或清空状态。5142-5182 按命中数回退默认列表且空词分支早于序号递增，5319、5358 切换和卸载未重置两套搜索。目录树、平铺、展开状态和拖放已有，344-361、2406、2641 等另有独立 canEdit 与 canDelete 控制。

**兼容**　沿用 frontend/src/api/wiki/index.ts:344 的 searchWikiPages(kbId,q,limit?)，兼容 data.pages 与 pages，保留 wekbgo.wiki.sidebar.viewMode、本地主题缩放、受保护文件预览和按库编辑与删除分权。无需数据库变动。

**验收**　用假时钟和可控 Promise 验证连续输入、回车取消防抖、清空、切出图谱和换库后旧响应不回填或提前关闭加载。图谱零命中为空，清空恢复默认。检查删除后重查、改名同步、索引与目录并发不抢占路由，迁移目录展开、分组总数和反链测试并覆盖仅编辑与仅删除权限。

**依据**　[S134 · 0046aee97](https://github.com/Tencent/WeKnora/commit/0046aee9717bdc1a6d53a5d1c5d19cddebf2ec3d)　[S131 · b05c61327](https://github.com/Tencent/WeKnora/commit/b05c61327cb6073c55a93601f9bb9445f22a294d)

### K069 · 退出图谱时停止加载和交互

按库隔离图谱和画布。释放拖动、点击、动画和延迟回调，分批扩展及异步跳转检查当前视图。保留同库图例偏好、抽屉和缩放。

**本地依据**　本地 frontend/src/views/knowledge/wiki/WikiBrowser.vue:3326–3368 直接写入概览响应并延时定位 slug，:3921–3932 重绘仅清理动画、悬停和平移缩放，:4497 单击延时及 :4651 拖拽独立管理。:5319–5378 切到阅读页只处理正文，图谱监听主要在整个组件卸载时释放。:5170 的 graphSearchSeq 只管检索，不能阻止上次图谱会话的请求回写。wikiGraphHighlight.test.ts:7、wikiGraphViewport.test.ts:10 仍读取 WikiBrowser.vue。

**兼容**　沿用现有 Wiki 接口、slug 深链、库级文件权限和六语文案。同库切换保留图例偏好，换库重新实例化。无数据迁移。

**验收**　概览、邻域扩展、搜索或抽屉请求未完成时切出再进入或换库，晚到响应不得改变新图、打开旧页或错误结束加载。拖动和单击等待期间重绘或退出，确认无残留监听、定时跳转或重复回调。验证同库筛选保留、图外 slug 跳转、窄屏抽屉居中、受保护图片及高亮和视口回归用例。

**依据**　[S135 · 24c73b3eb](https://github.com/Tencent/WeKnora/commit/24c73b3ebb9a78b69cceb467d44c91212ea87920)　[S131 · b05c61327](https://github.com/Tencent/WeKnora/commit/b05c61327cb6073c55a93601f9bb9445f22a294d)

### K070 · 阅读页、索引和图谱抽屉共用正文渲染

用挂载节点、已清洗 HTML 和库标识判断受保护图片及图表是否仍有效。相同 HTML 重挂也要渲染，主题变化强制重绘当前节点。保留索引分页、错误重试及预览授权，来源说明与可编辑正文分离。

**本地依据**　本地同目录 WikiBrowser.vue:201、603、673 仍有三处独立 v-html。1648–1654、2171–2190 按内容变化加载图片并在 await 后重新读取 ref，3073、5324 只给正文补编辑结束和切回浏览的刷新。同 HTML 的索引或抽屉重新挂载可能漏处理，旧异步回调也可能读到新节点。utils/security.ts:745 已校验单图请求键，未覆盖图表渲染。空态仍分散在 164、246、424、669、684、690 行。另有本地专用的 effectiveTheme 监听（5380–5384）和索引失败重试（675）。

**兼容**　直接复用本地 hydrateProtectedFileImages 的知识库访问上下文及 wikiMermaid.ts:26 的刷新参数，维持按库授权，无需租户逻辑、接口或数据迁移。

**验收**　复用 frontend/src/test-utils/vueFixture.ts 验证同 HTML 重挂、旧加载延迟完成和切库时使用正确库 ID，旧任务不再启动图表渲染。核验取消编辑、索引切回与追加、图谱抽屉重开、主题切换、两类导航和图片预览，并检查加载、空态与失败重试互不遮挡。

**依据**　[S136 · 0ba620714](https://github.com/Tencent/WeKnora/commit/0ba620714723a9914e3404058b5a7066b759bf7b)　[S131 · b05c61327](https://github.com/Tencent/WeKnora/commit/b05c61327cb6073c55a93601f9bb9445f22a294d)　[S089 · 568e4fc14](https://github.com/Tencent/WeKnora/commit/568e4fc14462f3a079ec7dce9563637b2a506f34)

### K071 · 列表按中文子串及跨字段多词搜索

List 按空白拆词，逐词对标题、正文、别名做忽略大小写的字面子串匹配，各词都须命中。复用现有转义，分页与计数同条件。保留 SearchAcross 排序及相似度判定。核实复合目录索引后，清理仅服务旧查询且确认冗余的索引，同步建库结构和模型标签。

**本地依据**　internal/handler/wiki\_page.go:136 传 query，internal/application/repository/wiki\_page.go:441–471 的 PG List 仍以标题正文 simple 全文匹配或整串别名 ILIKE 过滤，中文子串和词分散到别名时可漏查。:1604 SearchAcross 是独立排序搜索。internal/database/schema.sql:882–902 同时建上述五项及复合目录索引，internal/types/wiki\_page.go:215、221 仍带 index。仓储 :671 用来源文本 LIKE，:81、585 目录排序先取分类权重，parent\_slug 无筛选，:483、897、924、965 目录条件均限制库。

**兼容**　英文也按子串匹配。PG 核查 fulltext、source\_refs\_text、tree、parent\_slug、folder\_id 五项索引，目录复合索引必须可用。按全局数据契约验证查询计划和恢复脚本，保留 JSONB、标题和唯一约束。

**验收**　PG 验证连续中文在标题、正文、别名各自可命中，多词跨字段全满足且缺词排除，英文忽略大小写，空白、空别名、百分号、下划线和反斜杠按预期处理。校验隔库、软删除、目录和分页总数。对新库、旧库缺复合目录索引、回退再升级核对 pg\_indexes 和原有页面数据。

**依据**　[S142 · 61f2189dc](https://github.com/Tencent/WeKnora/commit/61f2189dc29a16937ce8be2f44a2dfcfc049b1de)

### K072 · 批内单文档隔离及暂停归档

领取、预留、计划、归档或收尾失败只影响相关文档，其他文档先完成结算。只把准备成功的撤回送入目录清理。停用时按锁定行分组，每组最多 500 行，先保存已处理任务进度再删除并释放计数，保留活跃领取与撤回。401 及非限流 403 停止本批新调用，包含共享请求等待者。

**本地依据**　internal/application/service/wiki\_ingest\_batch.go:643、1002–1045 已按文档汇总 Map 和页面失败。wiki\_ingest.go:1252–1320 的 requeueFailedOps 按 fail\_count 重排，超限仅存操作负载，归档报错后仍尝试删除。停用时 :728 调用 repository/task\_queue.go:402 的 DELETE RETURNING，虽排除活跃文档并按文档释放计数，却无计划、回执或恢复前归档。wiki\_ingest.go:2712、2912 只做单请求重试和 status 403 文本限流判断，未阻止同批后续调用。

**兼容**　依赖 Wiki 结果、计划、回执与手动恢复流程。旧死信无检查点时补建待处理记录并从头执行，普通未开始任务沿用清理语义。按库和文档校验领取代次、来源尝试及 knowledge\_version.go 的当前版本，替换或恢复版本后不重放旧计划。沿用本地按库 IAM，无租户字段。

**验收**　同批一份计划损坏或保存失败时，其他文档只生成一次且正常完成。停用跨 500 行批次后保留已完成页面及刚恢复的旧死信，重启手动重试仅补未完成工作，归档失败不丢队列。验证活跃领取、并发新增、撤回和新版本受保护。401 或普通 403 阻止本批新请求，在途请求可结束，下一批可重新调用，限流 403 仍退避。页面数增加时整份计划读取次数不随之增长。

**依据**　[S204 · f32e53b3b](https://github.com/Tencent/WeKnora/commit/f32e53b3b5aa3e2ac136f5b333e419df4d716b4f)　[S203 · a24367d00](https://github.com/Tencent/WeKnora/commit/a24367d0011d6685ebddc0ee081e5d3b13e4d726)

### K073 · 长页面标识完整入队并可恢复

task\_pending\_ops.dedup\_key 与对应模型使用 text，保留完整键、默认值、相同键多条待办及按库聚合。处理已有 v2 和文档更新已安装的数据库，兼容只检查和手动安装。

**本地依据**　internal/database/schema.sql:567 允许 wiki\_pages.slug 达 255 字符，但同文件第 437 行及 internal/types/task\_pending\_op.go:38 仍限制 dedup\_key 为 128 字符。internal/application/service/wiki\_ingest.go:765-771 的 enqueueFinalize 将完整 slug 写入键，129 至 255 字符的合法页面路径可能令收尾任务整批落库失败。document\_updates.sql 未扩此列。

**兼容**　保留 NOT NULL、空串默认值、旧任务和 JSON 字段。已完成 document\_updates=2 的库也须覆盖，避免仅改旧文档升级脚本。降级须先在同一事务排他锁表并拒绝任何字符长度超过 128 的键，包括末尾空格，待任务排空再缩列。

**验收**　验证新库、既有库、手动部署与重复启动，旧 128 字符键和默认值不变。用前 128 字符相同、后缀不同的中英文合法长 slug 验证批量入队和分开消费。验证超长及 128 字符加空格时降级返回 22001，排空后可恢复 varchar(128)。

**依据**　[S213 · e9473853d](https://github.com/Tencent/WeKnora/commit/e9473853dc3b25200bf31b28ead7c0990d448180)　[S218 · 882650cda](https://github.com/Tencent/WeKnora/commit/882650cdabbc35761efa531437a0ff2c2f39cd9e)　[S203 · a24367d00](https://github.com/Tencent/WeKnora/commit/a24367d0011d6685ebddc0ee081e5d3b13e4d726)

### K074 · 逐文档显示生成结果并从归档恢复

GET documents 列出原文和 Wiki 两类状态、次数、用量及脱敏原因，pages 支持 source\_ref。POST retry 在事务中只恢复当前已发布、同修订、同代次且索引就绪的失败或部分完成项。自动生成须开启，排除暂存，已有待办不重复建。复用本地库级读写和 Key 范围。侧栏、图谱共用六语抽屉、本地主题与字号变量，沿用页面编辑权限。

**本地依据**　internal/application/service/wiki\_ingest.go:1223、1262–1315 已有按 attempt 结算、失败自动重试和归档，:587 有 enqueueWikiIngestTrigger，internal/container/recover\_pending\_wiki\_tasks.go 处理遗留待办。internal/database/schema.sql:174、415、431 有处理轨迹、死信与待办，未见 Wiki 结果及页进度表。internal/router/routes\_knowledge.go:209–247 未提供逐文档结果与重试。repository/wiki\_page.go:619、679 已支持裸 ID 与 ID\|标题，但 :441 的 List 和 handler/wiki\_page.go:102 未接 source\_ref。WikiBrowser.vue:645、3029 有原文跳转和统计，无恢复面板。repository/knowledge.go:125 排除 version\_stage，service/knowledge\_version.go:373 的 publishDocument 会保留目标 ID 并替换分块。

**兼容**　新增可选 source\_ref，沿用现有双格式来源匹配。列表默认第 1 页每页 20、上限 100，重试提交 1–100 个 knowledge\_ids，响应 requeued。旧归档缺失 attempt 按 0 处理，保留语言与处理代次，无法确认对应当前发布版本的旧失败不得自动套用。完整续跑需同步迁移结果、映射、计划和页进度表及相关 worker。结合 document\_updates.sql、knowledge\_similarity.go 的 documentRevision 核对版本，保持原有相似度检测和人工确认流程。

**验收**　验证解析成功而 Wiki 失败时可独立查阅并恢复，failed/partial 仅重做待完成部分。并发重复请求只新增一次待办及计数，调度失败后重发可唤醒。混入跨库、缺分块或索引未就绪项时全批回滚。覆盖只读与 API Key 范围、版本替换、暂存文档、旧处理代次与撤回不被错误恢复，裸 ID 和带标题引用精确分页，切库不串数据。

**依据**　[S208 · 725ea0102](https://github.com/Tencent/WeKnora/commit/725ea0102ab763ec641d4e02b1fcd37d1028ca9e)　[S205 · c95019b19](https://github.com/Tencent/WeKnora/commit/c95019b1983dbe10b857f0d82b4fcb909d152a6f)　[S221 · 156460824](https://github.com/Tencent/WeKnora/commit/156460824e7b8d5632368d89523f8e1d90b891bd)　[S223 · 8ad54f82a](https://github.com/Tencent/WeKnora/commit/8ad54f82a2a897809c0940fa4e567715cb8875ed)　[S203 · a24367d00](https://github.com/Tencent/WeKnora/commit/a24367d0011d6685ebddc0ee081e5d3b13e4d726)　[S207 · 032060bcd](https://github.com/Tencent/WeKnora/commit/032060bcd45bb3afc4bd2686b4ae1ce894bfa597)　[S204 · f32e53b3b](https://github.com/Tencent/WeKnora/commit/f32e53b3b5aa3e2ac136f5b333e419df4d716b4f)

### K075 · 跨投递累计尝试，保留失败进度和实际用量

文档和页面分别最多三次，均含首次。生成前预扣，纠正最多一次。纯锁忙每次延后十秒，最多十八次。计划保存重试复用同一产物。中断后只补未完成工作，人工恢复重置尝试额度并保留累计用量。共享请求可分文档展示，实例账本按真实调用去重。

**本地依据**　本地 internal/application/service/wiki\_ingest.go:87、937–959 等锁 2 分钟，SetNX 出错仍执行，固定值加锁并直接删除。:1252–1304 只在失败后递增，次数不超过 5 时重新排队，wiki\_ingest\_batch.go:522 提早退出只释放领取。模型请求已有三次上限，:2019 的页面冲突上限只在当轮有效。document\_progress\_start.go:42–69 的 StartWiki 仅重新调度已有待办。internal/database/schema.sql:431–441 的 dedup\_key 仍为 varchar(128)，没有持久计划、页面回执和结果表。routes\_knowledge.go:209–247 未注册文档结果与重试，现有 Wiki 前端无恢复面板。knowledge\_version.go:507–511 已有 documentRevision 和 VersionStage 检查，须防同 ID 换版后复用旧进度。

**兼容**　仅接入 PG，无租户列。先停旧 worker，扩展待办键为 text，建计划及回执后再加计数、纠正、交接字段与结果 JSONB，旧字段默认 0 或 false。旧待办保留 fail\_count，旧死信核验当前代次、原文、分块与索引后无检查点才重新提取。手动恢复新分配次数、沿用语言和累计用量，已有待办不重复建。改写字节限制默认 0，缺用量显示破折号。索引简介预占后若进程中断可待下次变更刷新。

**验收**　模拟 Map 后崩溃、租约回收、巡检重投、归档失败，验证次数不重置且 stopping 只补结算。纯锁忙最多延后 18 次，混合失败不退款，失锁停写。共享页冲突及纠正不越限，计划保存三次只生成一份，收尾重投不再生成索引简介。部分成功手动重试仅补缺页或收尾，同批正常文档可完成。验证旧死信、停用再启用、重复请求、跨库和只读权限、同 ID 换版失效及用量缺报。

**依据**　[S207 · 032060bcd](https://github.com/Tencent/WeKnora/commit/032060bcd45bb3afc4bd2686b4ae1ce894bfa597)　[S204 · f32e53b3b](https://github.com/Tencent/WeKnora/commit/f32e53b3b5aa3e2ac136f5b333e419df4d716b4f)　[S203 · a24367d00](https://github.com/Tencent/WeKnora/commit/a24367d0011d6685ebddc0ee081e5d3b13e4d726)　[S208 · 725ea0102](https://github.com/Tencent/WeKnora/commit/725ea0102ab763ec641d4e02b1fcd37d1028ca9e)　[S119 · 5625bc5cc](https://github.com/Tencent/WeKnora/commit/5625bc5cca53036df891fca83957c7247e170e69)

### K076 · 重写整页时限制包括续写历史在内的实际输入

WEKBGO\_WIKI\_REWRITE\_MAX\_INPUT\_BYTES 只约束整页重写，计算已渲染消息的 UTF-8 字节总数。严格超限不发送、不截断、不落半页。有可分离来源时改写来源说明，否则保护原页并记录结果。独立检查模型窗口和输出上限。

**本地依据**　本地 internal/application/service/wiki\_ingest.go:2657–2673 已渲染 types.WikiPageModifyUserPrompt，MaxTokens=32768 只限输出。2709–2712 直接进入重试调用，2754–2792 最多续写三轮并追加历史，没有输入上限。wiki\_ingest\_batch.go:2320–2370 提交现有正文及各类来源，失败时标记新增失败并保留错误。未见来源分节回退或对应字节测试。.env.example:56 使用 WEKBGO\_ 前缀，docker-compose.yml:54–55 已加载 .env。

**兼容**　未配置或 0 关闭，非正值不触发。字节限额与模型上下文和输出限制分别生效。基础检查无需数据库迁移，不改统一模型渠道、文档版本或现有权限。

**验收**　中文按 UTF-8 字节计量，等于上限照常发送，超一字节零调用。首轮合规而续写超限时只调用一次且不落半页。关闭上限、非重写模板不受影响，正常请求保留完整旧页与证据。验证批处理不会误报完成，配套分节时只更新对应来源。

**依据**　[S217 · b52b4f91d](https://github.com/Tencent/WeKnora/commit/b52b4f91dc9774469b1d73ced70ca2cb73a3e868)　[S210 · 29ff687bd](https://github.com/Tencent/WeKnora/commit/29ff687bdabd6173fb577860e93a768cd6053a3f)　[S089 · 568e4fc14](https://github.com/Tencent/WeKnora/commit/568e4fc14462f3a079ec7dce9563637b2a506f34)　[S092 · 7936139e2](https://github.com/Tencent/WeKnora/commit/7936139e25cd4bf2e8cc0f911eef68a9bdff2fc6)

### K077 · 页面写入、关联更新和交接各有回执

申请任务时递增领取代次，冻结计划绑定库、文档、来源代次与发布修订。页面与写入回执同事务，补反链和发布后分别登记。普通任务和指定文档走同一路径。单篇完成即可结算，已删来源仍可撤回，旧任务不能更新新版本的计数。

**本地依据**　internal/application/repository/task\_queue.go:349 只更新 claimed\_at，ReleaseByIDs 按 ID 释放。internal/application/service/wiki\_ingest\_batch.go:466、872、914、957、1037 分别领取、批尾发布和交接、扣计数及删行，失败走 requeueFailedOps。wiki\_ingest.go:2303 的 publishDraftPages 按 slug 重读草稿后 UpdatePageMeta，未绑定本次写入版本。现有 wiki\_page.go 的 UpdateWithRevision 和冲突重试不能记录逐页完成状态。internal/database/schema.sql:174、431 已有处理记录与待处理表，缺代次、计划与回执。knowledge\_version.go:526–585 的替换可沿用文档 ID 并改写内容，单查处理 attempt 不足以识别换版。

**兼容**　在 internal/database/schema.go 为新库和存量库接入独立的幂等升级，保留 document\_updates.sql 的版本标记。旧行 claim\_epoch 默认 0，首次领取递增，无计划则首次生成，计划按版本解码，任务删除级联清理回执。旧 payload 的 attempt 可为 0，首次读取绑定实际源代次。PG 触发器与 READ COMMITTED 需在启用新消费者前就绪，切换时排空旧消费者。

**验收**　模拟已写正文但反链失败、交接后中断、过期重领和指定文档重试，确认不重复提取、写版本、交接已完成页或扣计数。共享页按同一版本只发布一次，慢文档不阻塞已完成文档。重解析、人工换版、删除同 slug 后重建、手改草稿时旧回执不得误发布或覆盖，新任务计数保持正确。验证旧队列升级、源删除后撤回与跨库隔离。

**依据**　[S214 · cd6d85137](https://github.com/Tencent/WeKnora/commit/cd6d85137b393095b8200eb914c577705d710d3f)　[S216 · dc74b04fe](https://github.com/Tencent/WeKnora/commit/dc74b04fefe6cb179c7a30f5c24701664074718d)　[S203 · a24367d00](https://github.com/Tencent/WeKnora/commit/a24367d0011d6685ebddc0ee081e5d3b13e4d726)　[S207 · 032060bcd](https://github.com/Tencent/WeKnora/commit/032060bcd45bb3afc4bd2686b4ae1ce894bfa597)　[S204 · f32e53b3b](https://github.com/Tencent/WeKnora/commit/f32e53b3b5aa3e2ac136f5b333e419df4d716b4f)

### K078 · 页面锁只允许持有者续期和释放

每次持锁分配独立标识，5 分钟过期，续期和释放前原子校验。锁丢失时取消本次调用并阻止晚写，获取失败保留待办。页面锁与数据库内的修订核验同时生效。纯锁等待按独立次数结算。

**本地依据**　internal/application/service/wiki\_ingest.go:937-963 的 SetNX 使用 1，Redis 报错亦运行回调，5 分钟后无续期且退出直接 DEL。wiki\_ingest\_batch.go:762-790 捕获外层 reduceCtx，锁忙和锁错误均收集未应用更新。:2005 起已有 ErrWikiPageConflict 重试，只能处理落库冲突，仍可能重复生成并误删接替者的锁。go.mod 已含 miniredis/v2 与 go-redis/v9。

**兼容**　沿用 wiki:slug:\<库ID\>:\<slug\> 键和 5 分钟 TTL。无 Redis 直接传原上下文，Redis 需支持 EVAL。待旧 worker 排空后切换，避免旧版直接 DEL。锁本身无需迁移页面数据。

**验收**　用 miniredis 验证旧持有者不可续期或删除新锁、正常退出即释放、同库同页串行且不同库互不阻塞。用可控时钟验证跨 TTL 续期、失锁或续期错误取消、30 分钟上限、抢锁报错不执行写入，短任务等待不超剩余时间一半，锁忙延期不消耗模型重试预算。

**依据**　[S224 · 4a8a3e969](https://github.com/Tencent/WeKnora/commit/4a8a3e9697be01ea66c40dd1888d1a263032c5d6)　[S212 · e658b1d80](https://github.com/Tencent/WeKnora/commit/e658b1d8012801b888fbe4eda144dc3d1c8325f6)　[S207 · 032060bcd](https://github.com/Tencent/WeKnora/commit/032060bcd45bb3afc4bd2686b4ae1ce894bfa597)

### K079 · 执行每篇文档的页面数限制

合并引用候选后按不同 slug 排序，正上限 N 留一页摘要，其余最多 N−1 页。只把未入选且目标不存在的摘要链接改为文字。已有目标和代码片段保留，清单和更新使用同一集合。重解析不追删历史来源。

**本地依据**　internal/types/wiki\_page.go:542–543 已约定 0 不限，frontend/src/views/knowledge/KnowledgeBaseEditorModal.vue:1164、1589 读写配置。internal/application/service/wiki\_ingest.go:1362 的上下文无上限，wiki\_ingest\_batch.go:1588–1610 只收集具名候选供跟踪，1670–1702 对所有非空 slug 发更新，故正值无效。已有 SlugTitleMany（248）、rewriteMarkdownWikiLinks（wiki\_links\_markdown.go:33）及按新旧交集撤回逻辑（1734–1758）。

**兼容**　复用现有字段，无需迁移。缺省、0 或非正值保持不限。正值包含摘要，约束单文档本次创建或更新的不同页面，不追删历史页，不作为整批配额。

**验收**　同一批多个文档各自验证 0 不限、1 仅摘要、2 取首个候选和摘要。乱序、重复、混合实体与概念及引用阶段补入项不突破页数。超额已有页留链接，缺失页退为文本。重解析只为入选重叠非摘要页传递旧摘要撤回，未入选旧页来源保留。

**依据**　[S219 · cdac5b582](https://github.com/Tencent/WeKnora/commit/cdac5b5825a250e12f69e6f639d41caea2fd5fbd)　[S211 · 3c20effb1](https://github.com/Tencent/WeKnora/commit/3c20effb15d71bb3e12f90665fa82162cc0d4093)　[S215 · eebc324ed](https://github.com/Tencent/WeKnora/commit/eebc324edd4014b656b06b471cb79e958215d31a)　[S203 · a24367d00](https://github.com/Tencent/WeKnora/commit/a24367d0011d6685ebddc0ee081e5d3b13e4d726)

## 辅助工具

### K080 · 分页越界提示与结构化结果一致

复用 listScoped 可见总数和末页计算。此修正只覆盖仓内保留的 kbtools.ListDocumentsTool，当前无生产注册点，验收限定为工具级一致性，不承诺改变入站 MCP 的输出。

**本地依据**　internal/kbtools/list\_documents.go 第 158–180 行保留 total\_docs，却在空页且 keyword 非空时一律提示无匹配。listScoped 第 264–268 行明确会在越界时返回空行和正总数。仓库内未发现 NewListDocumentsTool 的外部调用。入站 MCP 在 internal/mcpserver/tools\_retrieve.go 的 handleListDocuments 第 310–361 行独立查库，internal/application/repository/knowledge.go 第 219 行起按同一条件先计数再分页，MCP 返回 total、page、page\_size 和 documents，不生成上述错误文本。

**兼容**　保留工具参数、分页默认值和上限、Data 字段及 next\_page 规则，仅调整关键词命中但当前页为空时的文本。无需迁移。

**验收**　补充 internal/kbtools/list\_documents\_test.go。范围内 alpha 命中 2 条，每页 2 条查第 2 页，断言成功、空 documents、total\_docs 为 2、无 next\_page，文本保留关键词并提示末页为 1。另验零命中、非整除末页、无关键词空库和范围外文档不计入总数。

**依据**　[S004 · 0ec9492af](https://github.com/Tencent/WeKnora/commit/0ec9492af624f35a434a080edc3208584e102061)

### K081 · 已停用的数据库工具停止参与可用能力计算

按最终工具目录处理旧名。旧配置不再把 database\_query 当成可用能力，保留历史卡片与结果类型。移除该工具独占的注册和来源解码分支前核对调用图。仅在专用依赖没有其他使用方时清理。现有 PostgreSQL 业务查询和通用授权检查保持原样。

**本地依据**　独立版没有 Agent 执行入口。internal/mcpserver/tools\_retrieve.go、tools\_wiki.go 分别直接构造检索和 Wiki 工具，不使用 internal/kbtools/definitions.go:95、110 仍列出的数据库工具。internal/utils/inject.go:97、593、787、916 的 SQL 接口仅余测试使用，pg\_query\_cgo.go、pg\_query\_nocgo.go 和 go.mod:40 仍引入解析库，query\_and\_redirect\_boundaries\_test.go:41 直接调用 pg\_query.Parse。internal/modelcontext/tool\_policy.go:115、registry.go:120、model\_output.go:63 仍为 SQL 特殊解码并登记结果，Wiki 引用和 slug 另用 HandleTable。frontend/src/utils/tool-capabilities.ts:66 仍声明文件及索引需求，legacy-tool-names.ts 未过滤此名，六语仍含编辑文案。

**兼容**　旧名不映射到其他工具，保留既有结果展示类型与卡片。保留 data\_analysis 的 knowledge\_id 策略、Wiki 引用、入站 MCP 范围和独立 IAM。仅在依赖图确认无其他需求时移除 pg\_query\_go 的模块声明与校验记录，不改 PG 业务查询，无数据迁移。

**验收**　核验仅旧工具时归一化为空，混合列表保留有效工具且不额外要求索引或文件。断言旧调用无内置策略，文档标识按普通 URI 恢复，旧查询行不注册来源。确认 utils 测试不再直接依赖 CGO 解析函数，保留重定向、签名、Wiki 引用与 MCP 授权回归。

**依据**　[S026 · 6e740a05a](https://github.com/Tencent/WeKnora/commit/6e740a05a1baa9f4118b39eb8ee2d327abbe9264)

## 部署与配置

### K082 · 说明链接文件导入的有效上限

保留独立版版本和镜像命名。补齐 MAX\_FILE\_URL\_SIZE\_MB 示例及超限排障，默认 10 MiB，并受 MAX\_FILE\_SIZE\_MB 约束。覆盖带长度和流式下载两种情形。

**本地依据**　VERSION、frontend/package.json:4 和 CHANGELOG.md:5 为 WeKBGo 0.10.5，README.md:24 已列独立 PG 升级路径。无对应官网、Helm、聊天附件和沙箱回收测试。docker-compose.yml:46、121 仍挂载 docreader-tmp。internal/utils/filesize.go:GetMaxFileURLSizeMB 已按两项上限取小值，internal/application/service/knowledge\_util.go:235–269 同时检查响应声明大小和实际读取字节数。docker-compose.yml 的 app 通过 env\_file 加载 .env，但 .env.example:24 与 docs/deployment.md:203 只提 MAX\_FILE\_SIZE\_MB，缺少 URL 导入单独限额的说明。

**兼容**　文档增量，不改运行时及存量数据。未设置、非正或解析失败时使用 10 MiB，再受 MAX\_FILE\_SIZE\_MB 限制，后者默认 50 MiB。

**验收**　按 internal/utils/filesize\_test.go:TestGetMaxFileURLSizeMB 核对说明。默认 URL 上限为 10 MiB，URL 配 100 且上传配 20 时为 20 MiB，URL 未设且上传配 5 时为 5 MiB。

**依据**　[S023 · 4818e29f8](https://github.com/Tencent/WeKnora/commit/4818e29f8a7dd6d33402181e4eb7441a6691270f)

### K083 · 默认配置输出隐藏代理凭据

只处理 DocReader 的 HTTP 和 HTTPS 代理配置展示。验证启动日志、异常格式和显式读取原配置。

**本地依据**　docreader/main.py:400 启动调用 print\_config。docreader/config.py:229-233 虽传入 mask\_secrets=True 并逐项记录 INFO 日志，但 :195、222-223 直接返回两项代理原值，未使用 :48 已有的 \_mask\_secret。docreader/tests/test\_config.py 仅有常规配置及文件大小测试。

**兼容**　使用标准库 urllib.parse。保留 docreader/config.py 第 150 至 155 行的 DOCREADER\_EXTERNAL\_HTTP\_PROXY、DOCREADER\_EXTERNAL\_HTTPS\_PROXY 及旧 EXTERNAL\_\* 别名和空值默认值，保留 mask\_secrets=False 返回原值。保持 CONFIG 原值供 parser/doc\_parser.py:33 和 parser/web\_parser.py:221 使用。

**验收**　默认导出及 print\_config 日志隐藏两类代理密码，用户名单独出现或密码为空时遮盖用户名。验证裸地址、无凭据地址和解析失败回退，显式关闭脱敏及实际解析器读取仍得到原值。

**依据**　[S034 · bade61aac](https://github.com/Tencent/WeKnora/commit/bade61aac5fa0fffd652e88c54315aa9db980344)

### K084 · 统一系统密钥格式与启动校验

GetAESKey 优先识别原始 32 字节，再识别 64 个十六进制字符及标准或 URL 安全 Base64，解码后须为 32 字节。非空无效值在标记服务启动前终止，不回显内容。同步环境检查和样例，保留开发脚本的必填要求。

**本地依据**　internal/utils/crypto.go:19 只识别原始 32 字节。internal/runtime/startup.go:139 只警告，cmd/server/main.go:67-68 随即标记启动。internal/types/api\_key.go:172 BeforeSave 在密钥为空时跳过加密，internal/application/service/model\_channel.go:67 则拒绝保存渠道凭证。scripts/check-env.sh:45,62 要求非空且原文为 32 字节，.env.example:27 也仅说明这一种格式。

**兼容**　继续优先使用原始 32 字节，含形似十六进制的旧密钥。保持 enc:v1: 和存量明文读取、空配置的原服务端行为。internal/utils/presign.go 的 SystemHMACKey 优先使用 SYSTEM\_SIGNING\_KEY，回退使用环境变量原文，避免自动重写配置或更改既有签名语义。

**验收**　覆盖空值、原始 32 字节、64 字符十六进制和四种 Base64，同一密钥不同编码可读取旧密文。非法字符或解码长度错误时启动提前失败且日志无密钥值。核对脚本接受合法编码并拒绝空值，API Key 和渠道凭证可加密保存再读回。

**依据**　[S143 · 0aadb3112](https://github.com/Tencent/WeKnora/commit/0aadb3112cad9b6a3066e7bca1bf4852fd1ad936)

### K085 · 统一无时区字段写入及缺省时间

对数据源状态、游标、同步日志、资源删除、存储实例的无时区列显式写 UTC。Wiki 更新和失败任务归档只在未传时间时补当前时刻。保留原有显式时刻与 nil 语义。旧值无法判定原时区，不批量平移。

**本地依据**　internal/container/container.go:360–381 只接受 PG，DSN 时区和 GORM NowFunc 均设 UTC，PrepareSchema 失败即退出。internal/database/schema.go:13–20、74–129 已嵌入基线及两份文档升级 SQL，在事务锁下检查 standalone-v2 并校验文档结构。schema.sql:124–131、357–361、373–375、382–393 中来源、资源、存储、同步日志部分列为 timestamp without time zone，pgx v5.9.2 的 pgtype/timestamp.go:234 discardTimeZone 保留墙钟值，连接时区不能替代写入前转换。repository/datasource\_repo.go:117 用 time.Now()，141 直接传 LastSyncAt，service/datasource\_service.go:516、859 等主要调用已用 UTC。repository/resource.go:95 删除和 service/storagebackend.go:77、144 仍用本地时间。知识、任务等多为 timestamptz，不能套用 SQLite 文本排序问题，但 repository/wiki\_page.go:217–244 直接写 page.UpdatedAt，task\_queue.go:557 的 Insert 未补 FailedAt，types/task\_dead\_letter.go:52 无自动时间标记。

**兼容**　不改列类型和接口，保留可空时间 nil 及已有 UTC 调用。旧无时区数据无法仅从列值判明原时区，不批量平移。保留 AUTO\_INIT\_DB=false 时的结构校验。

**验收**　在非 UTC 进程和 UTC 的 PG 会话中写入来源同步、资源删除及存储创建时间，用同一时刻的 +08:00 和 UTC 输入验证无时区列读回一致，空结束时间仍为 NULL。Wiki 更新与死信插入在零值时记录当前时间，非零值保持原时刻，Wiki 版本冲突仍拒绝写入。

**依据**　[S148 · b6cb51c8d](https://github.com/Tencent/WeKnora/commit/b6cb51c8dc1e53c34dbbf8e4df942a84a77272e1)

### K086 · 有序停机和请求时限

读头 10 秒、空闲 120 秒，保留长上传。停止取任务并排空 HTTP，取消后台订阅，有限等待 Asynq 与本地执行器并停止延时重试。部分初始化失败也按依赖顺序回收资源，Redis 和 PG 最后关闭。

**本地依据**　internal/datasource/scheduler.go:128–208 仅维护进程内 entries，触发时只查 active，未排除已改手动的来源。现有运行中检查、按分钟任务 ID 去重和日志清理不能同步计划。repository/datasource\_repo.go:58、166 已区分缺失并支持 FindActive。service/datasource\_service.go:423 验证恢复只写库，1673 的重挂仅覆盖同步恢复。cmd/server/main.go:85–151 只有 Handler，已有分段停机和二次信号，但清理后才取消订阅。router/task.go:310 仍执行 srv.Run，sync\_task.go:145 的执行器没有停机入口。container/cleanup.go:102 已逆序执行，container.go:102、199–256、1092 未配齐连接和任务清理。initDatabase:369 已用 URL 编码凭据，固定 disable，schema.go:75 用 lib/pq，运行时用 pgx。user.go:90 在缺省或旧占位值时随机生成 JWT 密钥。无邀请路由，router/routes\_auth.go:27 的销户验证用进程限流，internal/ratelimit/limiter.go:51 已有 Redis 降级实现。internal/stream/factory.go 虽在，容器没有接入聊天流，也无桌面端、自动化或联网搜索临时库。

**兼容**　保留现有停机总时限。Lite 本地任务和共享队列的等待分别处理，长文件上传不设整段读取时限。

**验收**　验证已有大上传、闲置连接、在途任务、延时重试、启动中断及依赖关闭顺序，停止后不再拉取任务。

**依据**　[S152 · 430a701e0](https://github.com/Tencent/WeKnora/commit/430a701e0ddab97149dc158b073f7f54d724cd51)

### K087 · 初始化和运行时共用 PostgreSQL TLS 选项

两种数据库驱动共用 DB\_SSLMODE 验证、凭据编码和根证书配置，保留 UTC 与本地安装检查。Compose、脚本、示例同步。

**本地依据**　internal/datasource/scheduler.go:128–208 仅维护进程内 entries，触发时只查 active，未排除已改手动的来源。现有运行中检查、按分钟任务 ID 去重和日志清理不能同步计划。repository/datasource\_repo.go:58、166 已区分缺失并支持 FindActive。service/datasource\_service.go:423 验证恢复只写库，1673 的重挂仅覆盖同步恢复。cmd/server/main.go:85–151 只有 Handler，已有分段停机和二次信号，但清理后才取消订阅。router/task.go:310 仍执行 srv.Run，sync\_task.go:145 的执行器没有停机入口。container/cleanup.go:102 已逆序执行，container.go:102、199–256、1092 未配齐连接和任务清理。initDatabase:369 已用 URL 编码凭据，固定 disable，schema.go:75 用 lib/pq，运行时用 pgx。user.go:90 在缺省或旧占位值时随机生成 JWT 密钥。无邀请路由，router/routes\_auth.go:27 的销户验证用进程限流，internal/ratelimit/limiter.go:51 已有 Redis 降级实现。internal/stream/factory.go 虽在，容器没有接入聊天流，也无桌面端、自动化或联网搜索临时库。

**兼容**　缺省 disable，支持 require、verify-ca、verify-full。按驱动能力适配证书和 SNI，verify-ca 未指定 PGSSLSNI 时仅给 lib/pq 初始化连接补 sslsni=0。

**验收**　验证两种 PG 驱动的四种模式、无效值、根证书、特殊字符及只检查模式，保留文档结构校验。

**依据**　[S152 · 430a701e0](https://github.com/Tencent/WeKnora/commit/430a701e0ddab97149dc158b073f7f54d724cd51)

### K088 · 销户验证共享限额并提示登录配置风险

沿用现有销户验证的限额及访问条件，复用 Redis 命名空间限流与故障回退。启动提示 JWT 配置缺失、示例占位及随机回退的影响，不输出内容。

**本地依据**　internal/datasource/scheduler.go:128–208 仅维护进程内 entries，触发时只查 active，未排除已改手动的来源。现有运行中检查、按分钟任务 ID 去重和日志清理不能同步计划。repository/datasource\_repo.go:58、166 已区分缺失并支持 FindActive。service/datasource\_service.go:423 验证恢复只写库，1673 的重挂仅覆盖同步恢复。cmd/server/main.go:85–151 只有 Handler，已有分段停机和二次信号，但清理后才取消订阅。router/task.go:310 仍执行 srv.Run，sync\_task.go:145 的执行器没有停机入口。container/cleanup.go:102 已逆序执行，container.go:102、199–256、1092 未配齐连接和任务清理。initDatabase:369 已用 URL 编码凭据，固定 disable，schema.go:75 用 lib/pq，运行时用 pgx。user.go:90 在缺省或旧占位值时随机生成 JWT 密钥。无邀请路由，router/routes\_auth.go:27 的销户验证用进程限流，internal/ratelimit/limiter.go:51 已有 Redis 降级实现。internal/stream/factory.go 虽在，容器没有接入聊天流，也无桌面端、自动化或联网搜索临时库。

**兼容**　不更改 JWT 的取值或 API Key、MCP 限额。Redis 不可用时维持本机限流。

**验收**　验证不同实例共用额度、命名空间隔离和 Redis 失效回退，JWT 警告与真实回退条件相符。

**依据**　[S152 · 430a701e0](https://github.com/Tencent/WeKnora/commit/430a701e0ddab97149dc158b073f7f54d724cd51)

### K089 · DocReader 默认认证与解析服务隔离

Go 两个拨号入口共享鉴权，显式令牌优先，内置文件只用于 docreader:50051。服务端支持令牌或双向 TLS。使用同版本镜像离线初始化私有卷，保持凭据只读、专网、非 root 及受限临时空间。保留本地 ARM 和自建镜像。同步启动探针、重连配置及解析服务调用方。

**本地依据**　docreader/main.py:402 已装载 AuthInterceptor，但 docreader/auth.py:168-177 缺令牌仅告警。docreader/client/client.go:44、internal/infrastructure/docparser/grpc\_parser.go:57 仅读环境配置。docker-compose.yml:46、76、99-136 中 app 有 env\_file，解析器未传认证配置，50051 已仅 expose，但仍与其他服务共用 wekbgo-network 和 app 共享临时卷。docker/Dockerfile.docreader:166 仍创建共享目录，未切换用户。main.py:74-97、140-155 及 grpc\_parser.go:217、253 已支持普通和流式响应直接传图片。

**兼容**　同步升级 app、解析器及 Compose。旧端与自定义地址可先在两端显式配置相同令牌，跨主机启用 TLS 或使用双向 TLS，并相应配置探针与证书权限。仅隔离开发允许显式匿名。确认旧客户端不再读图片路径后再移除共享挂载，保留存量卷。

**验收**　验证默认部署首次启动及重启复用令牌，缺失或空凭据文件报错，显式令牌优先，非默认主机或端口不取内置令牌。验证单向 TLS 单独配置不满足认证、双向 TLS 可用、健康检查正常、普通及流式解析和图片入库正常。核对专网成员、只读挂载、临时空间及非 root 网页解析。 相同令牌且服务与示例网址可用时，TestReadURL 和 TestReadFile 均实际执行并返回非空 Markdown。严格模式下服务不可用或令牌不一致时测试失败，默认模式无服务仍跳过。

**依据**　[S172 · 7ba10144b](https://github.com/Tencent/WeKnora/commit/7ba10144beb9f05b413f68c138181a2229d056ca)　[S174 · f0383673b](https://github.com/Tencent/WeKnora/commit/f0383673b80daebb98a92cb79bc39c5804ea583e)　[S173 · 384da4dc3](https://github.com/Tencent/WeKnora/commit/384da4dc343376932b9433376f20751b5d858275)

### K090 · 统一 IPv4 转换地址的分类

共享 ipclass 对 IPv4-translated 地址沿用已有 IPv4 分类，使用相同原因描述。维持现有网络访问策略和其余地址类型的判断。

**本地依据**　本地 internal/ipclass/ipclass.go:194–208 的 embeddedIPv4 在 NAT64 后直接处理 IPv4-compatible，未纳入本条对应类型。internal/utils/security.go:295–307 的 isRestrictedIP 和 IsPublicIP 复用该分类结果，直接服务独立版外部 URL 校验。

**兼容**　沿用原分类枚举、接口及授权规则，无配置或数据迁移。保留原有 IPv4-mapped、NAT64 和 IPv4-compatible 行为。

**验收**　TestClassify 中转换地址携带链路本地或私网地址时返回 Translated 且原因非空，携带公网地址时返回 Public 且原因为空。原有地址类型的分类应保持一致。

**依据**　[S225 · f0c62a0af](https://github.com/Tencent/WeKnora/commit/f0c62a0afa856bc8e537345a09e21e4b3a12b46e)　[S226 · 2034db081](https://github.com/Tencent/WeKnora/commit/2034db08173a559b47c886dff991774a09bdb189)

### K091 · 重连 DocReader 先验证新连接，失败保留旧连接

沿用独立版已发布的系统管理员用户令牌或获准的平台密钥与 manage\_vector\_stores 契约。校验目标、凭据来源与协议，限时探测后再锁内切换。关闭竞争和失败均释放候选连接。检查、列表与重连以当前地址为准，脱敏记录操作者、协议及前后地址。

**本地依据**　internal/router/routes\_auth.go:40-46 已用 g.SystemAdmin()，但该组声明了平台密钥的 ManageVectorStores 能力，internal/middleware/rbac.go:11 的 RequireSystemAdmin 允许通过前置授权的平台密钥。internal/handler/system.go:372、423 仅从环境取连接信息，重连后原样回传 addr，无处理器身份复核和切换审计。grpc\_parser.go:85 先关闭原连接再拨号，http\_parser.go:90 验址后直接替换，均无候选探测。internal/container/container.go:982 对 HTTPS 裸地址也补 http://。

**兼容**　保留 docs/api-index.md 的现有令牌类型、动作、addr、code、data 和 connected。默认 gRPC，旧服务返回 Unimplemented 视为已响应。显式 URL 保留协议和请求路径。自定义地址不读取内置服务凭据。

**验收**　按现有路由矩阵验证管理员用户令牌、获准的平台密钥、普通用户和范围不符凭证。探测失败旧连接仍可用。检查 HTTPS 裸地址、旧 gRPC、并发关闭及成功后唯一一条脱敏审计。

**依据**　[S250 · 2936e4404](https://github.com/Tencent/WeKnora/commit/2936e44049cb63671a4c3d561b6338b991efe53f)　[S252 · e4f6a4ce6](https://github.com/Tencent/WeKnora/commit/e4f6a4ce6bd25828607359e996d0328dfdbdc389)　[S251 · 659557bb1](https://github.com/Tencent/WeKnora/commit/659557bb1217a8feb3b49f49a4c961834221b7c8)　[S172 · 7ba10144b](https://github.com/Tencent/WeKnora/commit/7ba10144beb9f05b413f68c138181a2229d056ca)

## 独立版必须共同满足的约束

### 版本、增量安装与回退

- 本地发布号、独立数据库格式、文档版本号、异步尝试标识、队列领取代次分别管理。上游 VERSION 从 0.9.1 更新到 0.9.3，不能写入 WeKBGo 的产品版本。下一次发版沿用本地 VERSION、前端包清单与锁文件、镜像、帮助页和发布记录的一致性检查。规划不预占版本号。
- 现用 PostgreSQL 的 standalone-v2 和独立 IAM 是安装基线。internal/database/schema.go 的 PrepareSchema 持有安装事务锁，文档更新组件已按 document_updates 版本安装和校验。新功能沿用其安装锁、initialize 开关和结构复核，使用各自的独立版本标记，不占用文档版本号。只检查模式不得自行改库，未知更高版本拒绝降级写入。每项同时覆盖空库初始化、现有 v2、已装文档更新、只完成部分新增结构和重复启动。缺少结构时先确认本地安装身份。对大表先增可兼容字段，再分批补值并核对，禁止复用腾讯的迁移编号、部署目录及租户字段。单独安排不能放在事务内的并发索引，检查索引有效性。
- 新消息字段兼容旧消息缺失值。先确保所有读写方识别新格式，旧进程不能读新协议时切换前排空或隔离旧队列。只在消费者能处理新消息时发布。历史失败记录和已发布数据保持可读。回退保留可兼容的增量列及记录，检查长键、状态值和索引可见性，阻止旧程序误消费无法识别的载荷。这里只规定相互依赖的生效条件，清单全部属于同一个范围。

### 发布、检测与任务共用边界

- 文档更新工作区的 knowledge_version.go 已有 publishStaged、publishDocument、历史快照、重新分配块 ID、事务内锁定及修订校验。复用它们的可见性判断、索引构建和精确清理。当前普通重解析的 knowledge_process.go 仍有按整篇删除旧索引的路径。普通重解析只切换处理结果，不能悄悄制造一条用户文件历史。文件替换、归入和恢复沿用本地版本流程，修订冲突返回 409。用户确认前，检测命中不改变原文档。
- 处理尝试标识负责阻止旧任务写回，领取代次负责阻止旧执行者提交，人工修订标识保护用户修改。三者均核对库、文档和操作对象。任务因取消、失败或过期只能清理自身暂存资源，禁止用原文档 ID 清空所有版本。远端索引不在 PostgreSQL 事务内，在库内切换可见版本、登记待办和清理清单，提交成功再处理旧资源。检索必须验证切片仍属于当前已发布结果，保留原有库范围、启用过滤、版本历史和资源授权。
- 维持上传后正常处理、可选快速或深度检测、重复项人工处理。保留系统默认、库级和单次阈值的继承关系，区分省略与显式清除。相似度检测、检索阈值和文本拼接去重互不替代。摘要、图片、问题、自动标签、图谱和 Wiki 的异步结果都不得覆盖更新的修订。

### 权限、渠道和界面

- 保留首个用户的系统管理员机制。角色按库求有效权限后再合并个人授权，授权来源继续可查。机器凭证受自身选择的角色、端点范围和能力限制。沿用入站 MCP 已发布资源约束。列表、正文、原件、任务详情、版本操作、重试和删除分别检查现有动作。用户令牌专用接口保持原来的身份边界。
- 模型由一个渠道绑定多个模型，凭据、端点、协议和能力来自本地渠道。保留库级存储实例、资源目录与同实例复制限制。只修改实际调用入口，不恢复内置 Agent、聊天、租户、工作空间、外连 MCP 或沙箱。前端沿用品牌、AppIcon、明暗主题、缩放、弹窗、六语模块和全部可见库侧栏。外部参数变化同步本地 API 文档、帮助、错误响应和回归样例。

### 本地文档检测的实际入口

- document_update.default_threshold 当前默认 80，库级 update_threshold 为 1 至 100，更新省略时保留，null 恢复继承。上传时可单独选择。仅深度检测提供块级对比，不检测和快速检测不生成伪对比。归入、替换和回退仍须核对用户看到的修订，回退产生新版本。
- 数据源配置、端点、模型渠道与入站 MCP 均保留本地作用范围。外部读取凭据不代表库内使用者的授权。微盘的可见空间只描述外部文件目录。
- VersionStage 标识的暂存文档不得进入线上检索、图谱和 Wiki。发布后 RefreshReferencesOnly 只重建引用，不触发摘要、问题与自动标签。领取、重放、重试与清理均保留这个标志。

### 实现时共用的处理规则

- 解析入队与重新处理使用同一个配置解析函数。上传确认框比较打开时、默认和当前三份状态，保留隐藏选项。无改动不发覆盖，预检失败不保存。执行时重读最新有效设置，顶层多模态开关优先。图片明确被拒、调用受限或能力不支持时停止同次 OCR，末图交接重试不重复调用模型。
- 取消与删除只回收已经确认归属的工作。取消的排他上限取当前处理代次加一，重解析取新代次，确认整篇已经消失才允许全量回收。先通知运行中任务，再合并清理请求，从尾页检查等待、定时和重试队列。运维操作绑定选中的代次与载荷。删除竞争仅在其余字段一致、剩余计数减少或恰好结束时重试一次。
- 处理开始时锁定原文，复核路径、来源、修订和存储绑定。清理旧 Wiki 生成待办时保留撤回。图片处理完再激活后处理，重放每批最多 100 条，领取后超过 5 分钟未完成可重新核验。已进入等待图片的待办不得提前重投。入队不确定时由持久化记录确认是否需要补发。
- Wiki 共享页的全部贡献者在同一事务记入页回执。完成文档可独立结算，撤回在批尾收口。保留客户端手工修订与表格保护。来源版本独立于正文版本，来源说明按当前文档和标签过滤，删除成功后再清反链。超大引文分片仍使用原块标识。独立配置采用 WEKBGO_WIKI_INGEST_TIMEOUT、WEKBGO_WIKI_HUB_MAX_BYTES、WEKBGO_WIKI_HUB_MAX_SOURCES 和 WEKBGO_WIKI_REWRITE_MAX_INPUT_BYTES。
- 连接配置、模型定义和价格分别校验。管理员目录的模板下载、预览、版本冲突和发布流程照旧。新用量策略不改变模型连接探测的测试目标。旧文档相似度检测复用的向量由实际调用计量，不重复扣减。


## 版本与数据契约对照

|对象|当前或原始状态|规划采用的最终行为|既有数据和旧调用|
|---|---|---|---|
|文档处理与 Wiki 共用队列|task_pending_ops 有 claimed_at，dedup_key 为 varchar(128)|增加非空 bigint claim_epoch 默认 0，去重键扩到 text。成功领取、超时接管与重放按代次校验，长键保留完整值|先补字段再启用依赖它们的写入。零代次不等于永久放行。回退检查是否存在超过 128 字符的值，禁止直接截断|
|Wiki 抽取与页面进度|现有待办、失败归档和页面修订各自独立|以 pending_op_id 关联持久化生成计划，按待办和 slug 唯一保存页面写入及副作用完成状态。合入最终 attempts、correction、handed_off 与计划 lock_waits 字段。effects_done 必须蕴含 applied|任务删除时级联清理活跃计划。旧任务无快照则从有效来源重建。失败快照随文档结果保留，成功后释放。重试不得重复应用已完成的写入或反链|
|Wiki 来源与份额|已有 knowledge_processing_spans.attempt、文档修订及页面版本|来源更新与 Wiki 写页共用事务锁命名规则。按文档记录最终结果、尝试数、实际调用与已上报用量，按待办、来源尝试和请求摘要保存分段产物。按页面和来源文档唯一保存贡献，页面增加 contribution_version 默认 0|在独立版事务锁顺序下复核来源及人工修订。保留旧整页正文，未建立来源贡献时不推断归属。页面软删清理贡献、硬删级联。历史版本引用的资源由 versionPaths、unarchivedImages 保护|
|Wiki 查询及索引|本地实际保留树、父级、文件夹、全文和来源多种索引|按标题、正文、别名的最新查询语义调整检索。将查询行为与物理索引变动拆开核对|不按腾讯的迁移清单直接删除五个索引。仍有调用的路径保留其索引，只有在独立版查询覆盖与执行计划确认冗余后才移除。保留 slug 唯一约束、来源 JSON 和标题检索用途|
|DocReader 运行依赖|本地锁定 grpcio 1.80.0 和 pdfminer-six 20250506|pyproject.toml 的最低要求分别为 1.84.0 和 20251230，最终 uv.lock 对应 1.86.0 和 20260107。按独立版 Python 和目标镜像解析并验证同一组锁定结果|上游最终仍保留 grpcio-health-checking 和 grpcio-tools 1.80.0、protobuf 6.33.6。验证健康探针、大 PDF、中文字符映射、老客户端及回退镜像，预读上限不改变单次消息额度|
|独立版产品和客户端|上游发布模板、SDK、站点和部署配置与本地分开|服务端按本地接口定义生成 Swagger，六语界面、帮助与配置示例同步相同字段、默认值和失败码|新增字段保持可选，旧地址和合法参数保留原语义。显式拒绝的无效参数列出字段和修正方式。兼容历史展示不代表继续提供已撤销的执行入口|

上游 PostgreSQL 迁移 139、140、141、142、146、147 分别是进度、来源并发保护、长去重键、重试预算、分段缓存与来源贡献的证据。独立版按当前最终结构设计增量，不重演历史迁移的改号过程。143 为索引调整，144 涉及已移除的会话机密，145 中的工作空间账本不能套入独立部署。

### 模型用量与已有模型渠道

- 增加实例策略、逐次尝试、按日累计及熔断状态四类记录。策略保存以修订号防止并发覆盖，记账与实际调用分开。日月边界按 UTC，USD 和 CNY 用微单位分别汇总。取消排队未发请求不扣款，已发且用量未知的中断保留预留，迟到或重复结算不能多扣。默认查询近 30 天，最多 93 天，明细最近 100 次。已有配置引用统计保持原义。
- 模型目录仅由管理员通过模板导入。目录为空也能使用现有渠道。窗口、能力、价格取已导入的记录或显式配置，禁止隐式加载上游目录。记录当次价格快照，目录更新不改历史。升级前调用不补算，无归属的旧任务不挂靠其他用户。调试始终验证所选模型，Wiki 的实际模型变更会让依赖原模型的缓存失效。

### 本地结构的兼容起点

- 当前 document_updates 已到 2，除 file_path、image_paths、hash_retry_at 等字段外还复核 block_pairs。新装、旧标记缺失或为 0、版本 1、版本 2 和更高未知版本都纳入迁移验收，保留深度检测保存的块对。
- 当前模型目录工作区已具备 model_catalog_configs.standalone 和管理员模板下载、预览、发布接口。旧目录存在且未转独立格式时遵循原迁移检查。目录修订和基线校验仍生效，模型预算另设修订标识，导入模板本身不触发预算修改。
