# 知识库权限架构

[权限指南](../permissions.md) · [实现与测试](#实现与测试) · [回归检查](../testing.md)

## 身份与范围

用户在部署内拥有唯一账号。注册、管理员建号及 OIDC 产生相同的账号身份。登录后只能列出已授权的知识库。普通用户可创建新库并成为直接所有者。系统管理员可以管理账号和运行配置。访问库内容时，管理员和其他用户使用同一套库内授权规则。

服务端从认证上下文取得调用者，从资源记录取得父库。客户端的库 ID 只用于定位。读取附件时还需核对存储实例、资源和有效绑定。批量查询、跨库复制和移动按真实来源及目的地分别检查。无法确定身份、授权来源或目标时拒绝请求。

## 判定顺序

1. 路由把操作映射为动作，详情见[路由表](../../internal/router/permissions.go)。服务层写入入口还要做[写权限校验](../../internal/application/access/kb_write.go)。
2. [请求策略](../../internal/application/access/request_policy.go)读取知识库、发布状态和当前授权。账号只获得有效直接成员模板、附加角色以及已启用全员查看带来的动作。全员查看不适用于匿名请求或机器身份。
3. 集成必须命中目标库，且库已发布。凭据的能力和库内授权共同决定动作范围。受托调用还要验证签名和本地账号映射。任何一方缺少必要权限都会拒绝请求。系统运维密钥不能替代应用凭据。
4. [策略判定](../../internal/application/access/policy/evaluate.go)对所有参与方使用同一时间。前端依据 `allowed_actions` 展示入口，服务端在每次请求中独立检查。

## 写入和生命周期

- [权限事务](../../internal/application/access/permissions.go)检查操作者、版本和有效所有者，变更及审计一起提交。并发写入返回冲突，客户端需重新读取配置。新库默认受限，复制不会继承发布状态。
- [后台任务](../../internal/application/access/task_scope.go)记录发起者、任务类型、来源、目标及载荷摘要。复制、移动和 FAQ 导入在执行或重试前复核载荷和当前权限。查询进度时检查任务记录和库权限。
- [账号注销](../../internal/application/repository/account_closure.go)仅接受本人重新认证后的确认。保留文档、库与审计，清理身份、授权和会话。管理员、库所有者和建库责任人的交接检查与账号变更一起执行。
- [数据库初始化](../../migrations/versioned/000001_standalone.up.sql)在全新 PostgreSQL 中建立账号、权限、资源和任务表。部署之间通过独立数据库、队列、存储位置和密钥隔离。

## 实现与测试

新增入口时，在[路由表](../../internal/router/permissions.go)声明所需[动作](../../internal/application/access/policy/actions.go)，根据资源记录确定父库。按下表补充允许和拒绝用例。

| 场景 | 实现 | 验证 |
| --- | --- | --- |
| 成员、发布、版本与审计 | [配置事务](../../internal/application/access/permissions.go) | [冲突及回滚](../../internal/application/access/permission_store_test.go) |
| 接口和文件读取 | [请求策略](../../internal/application/access/request_policy.go) | [权限](../../internal/application/access/permissions_test.go)、[文件](../../internal/application/access/files_test.go) |
| 写入与跨库操作 | [写入](../../internal/application/access/kb_write.go)、[复制和移动](../../internal/application/access/kb_transfer.go) | [写权限](../../internal/application/access/kb_write_test.go)、[双库授权](../../internal/application/access/kb_transfer_test.go) |
| 后台任务 | [范围与复核](../../internal/application/access/task_scope.go) | [任务范围](../../internal/application/access/task_scope_test.go) |
