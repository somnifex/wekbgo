# 知识库权限架构

[文档中心](../README.md) · [权限指南](../permissions.md) · [实现与测试](#实现与测试) · [发布前检查](../../CONTRIBUTING.md#发布前检查)

## 身份与范围

用户在部署内拥有唯一账号。注册、管理员建号及 OIDC 产生相同的账号身份。登录后只能列出已授权的知识库。普通用户可创建新库并成为直接所有者。系统管理员可以管理账号和运行配置。系统管理员在网页登录后可管理全部知识库，此身份不传递给个人密钥、服务账号或 MCP 端点。

服务端从认证上下文取得调用者，从资源记录取得父库。客户端的库 ID 只用于定位。读取附件时还需核对存储实例、资源和有效绑定。批量查询、跨库复制和移动按真实来源及目的地分别检查。无法确定身份、授权来源或目标时拒绝请求。

[角色服务](../../internal/application/service/iam.go)维护角色、分配、管理范围和凭证绑定。执行与转授分别判定。每个角色先计算自身在当前库获准的动作，再合并有效授权。角色 A 的库范围不能与角色 B 的操作拼出一项额外权限。授权过期、角色停用或绑定撤销后，后续请求按最新状态判定。

## 判定顺序

1. 路由把操作映射为动作，详情见[路由表](../../internal/router/permissions.go)。服务层写入入口还要做[写权限校验](../../internal/application/access/kb_write.go)。
2. [请求策略](../../internal/application/access/request_policy.go)读取知识库、发布状态和当前授权。[授权查询](../../internal/application/access/grant_source.go)分别计算每个角色在当前库的有效动作，再合并所有者、直接授权和全员查看权限。全员查看不适用于匿名请求或机器身份。
3. 集成必须命中目标库，且库已发布。凭据的能力和库内授权共同决定动作范围。受托调用还要验证[签名令牌](../integrations.md#应用代用户调用)和本地账号映射。任何一方缺少必要权限都会拒绝请求。系统运维密钥不能替代应用凭据。
4. [策略判定](../../internal/application/access/policy/evaluate.go)对所有参与方使用同一时间。前端依据 `allowed_actions` 展示入口，服务端在每次请求中独立检查。

## 本人权限查询

[自查服务](../../internal/application/service/my_access.go)仅使用当前网页用户身份。读取系统全员可见开关后，在同一只读、可重复读事务中固定判定时间，批量读取角色分配、非临时且未删除的库及所有者状态、用户直接授权、角色绑定和角色动作。概览和分页都遍历候选库，查询次数不随库数增长，计算量仍随库数和有效授权数量增长。

[批量查询](../../internal/application/access/my_access.go)与单库鉴权复用授权组装和策略判定。每个库先检查 `kb.view`，再按允许决策逐项收集所有命中来源。角色授权取账号分配和库绑定的有效期交集。仅可转授的动作不计入。响应仅保留角色关联所需字段，排除授权人、分配记录和内部来源标识。查询失败返回错误，避免以零权限掩盖故障。

每个可见库只计入一个[展示等级](../permissions.md#查看我的权限)。角色只要贡献一项有效动作，就在该角色的计数中计入此库。筛选、分页在汇总后执行。等级与部分权限标记仅供展示，后续操作仍按具体动作鉴权。

## 写入和生命周期

- [权限事务](../../internal/application/access/permissions.go)检查操作者、版本和有效所有者，变更及审计一起提交。并发写入返回冲突，客户端需重新读取配置。新库默认受限，复制不会继承发布状态。
- [后台任务](../../internal/application/access/task_scope.go)记录发起者、任务类型、来源、目标及载荷摘要。复制、移动和 FAQ 导入在执行或重试前复核载荷和当前权限。查询进度时检查任务记录和库权限。
- [账号注销](../../internal/application/repository/account_closure.go)仅接受本人重新认证后的确认。保留文档、库与审计，清理身份、授权和会话。最后一位系统管理员和唯一所有者的交接检查与账号变更一起执行。
- [数据库初始化](../../internal/database/schema.sql)在全新 PostgreSQL 中建立账号、权限、资源和任务表。部署之间通过独立数据库、队列、存储位置和密钥隔离。

## 资源与写入约束

- **原件和引用**分别检查正文检索、引用详情、预览和下载权限。不能从路径前缀或 Markdown 链接推断文件归属。跨库复用文件时逐库检查绑定，撤销授权后已下载的副本仍然存在。
- **存储**按实例和物理路径识别文件，去重和删除也要区分实例。新库省略 `storage_backend_id` 时解析默认存储。已有文件或无法确认文件状态时拒绝换绑，轮换凭据应保持物理位置不变。
- **模型与解析**由渠道保存连接配置和凭据。建库、初始化和更新共用[模型校验](../../internal/application/service/kb_models.go)。关闭视觉或语音功能时清除相应模型引用。未知解析器和非法[图片管线参数](image-pipeline-naming.md)应在写入前拒绝。
- **并发更新**由[处理器](../../internal/handler/knowledgebase.go)合并请求，[服务层](../../internal/application/service/knowledgebase.go)按库 ID 和未删除状态更新。区分字段省略和显式零值，保留创建信息、后台生成的画像和固定的向量库绑定。删除先完成时更新返回 404。
- **异步处理**涉及数据库、队列、文件、向量和图谱，重试需复核授权与任务范围。验证新库复制、覆盖目标库和跨库移动时，分别检查源库的读取、下载、删除及目标库的写入权限，按操作核对实际所需动作。

## 实现与测试

新增入口时，在[路由表](../../internal/router/permissions.go)声明所需[动作](../../internal/application/access/policy/actions.go)，根据资源记录确定父库。按下表补充允许和拒绝用例。

可分配动作以[后端目录](../../internal/application/access/policy/catalog.go)为准。变更目录时同步核对[前端分组、风险和模板](../../frontend/src/views/iam/rolePermissionMeta.ts)及各语言词条。未映射的可分配动作显示在「其他」中。模板只生成草稿，实际授权由服务端判定。

| 场景 | 实现 | 验证 |
| --- | --- | --- |
| 角色模板、矩阵与保存 | [角色编辑器](../../frontend/src/views/iam/RoleManagement.vue)、[权限矩阵](../../frontend/src/views/iam/components/RolePermissionMatrix.vue) | [目录与模板](../../frontend/src/views/iam/rolePermissionMeta.test.ts)、[筛选与提交](../../frontend/src/views/iam/RoleManagement.test.ts) |
| 角色分配、范围与凭证 | [角色服务](../../internal/application/service/iam.go) | [统一授权测试](../../internal/application/service/iam_unified_test.go)、[角色变更生效](../../internal/application/service/iam_role_effect_test.go) |
| 成员、发布、版本与审计 | [配置事务](../../internal/application/access/permissions.go) | [冲突及回滚](../../internal/application/access/permission_store_test.go) |
| 接口和文件读取 | [请求策略](../../internal/application/access/request_policy.go) | [权限](../../internal/application/access/permissions_test.go)、[文件](../../internal/application/access/files_test.go) |
| 写入与跨库操作 | [写入](../../internal/application/access/kb_write.go)、[复制和移动](../../internal/application/access/kb_transfer.go) | [写权限](../../internal/application/access/kb_write_test.go)、[双库授权](../../internal/application/access/kb_transfer_test.go) |
| 后台任务 | [范围与复核](../../internal/application/access/task_scope.go) | [任务范围](../../internal/application/access/task_scope_test.go) |
