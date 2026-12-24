# 知识库访问控制

[权限架构](../../../docs/design/permission-architecture.md) · [回归检查](../../../docs/testing.md)

新增入口时，从数据库记录确定父库，在[路由](../../router/permissions.go)声明需要的[动作](policy/actions.go)。[请求策略](request_policy.go)负责取得授权并调用[判定函数](policy/evaluate.go)。管理员身份不能代替库权限。

| 场景 | 实现 | 验证 |
| --- | --- | --- |
| 成员、发布、版本与审计 | [配置事务](permissions.go) | [冲突及回滚](permission_store_test.go) |
| 接口和文件读取 | [请求策略](request_policy.go) | [权限](permissions_test.go)、[文件](files_test.go) |
| 写入与跨库操作 | [写入](kb_write.go)、[复制和移动](kb_transfer.go) | [写权限](kb_write_test.go)、[双库授权](kb_transfer_test.go) |
| 后台任务 | [范围与复核](task_scope.go) | [任务范围](task_scope_test.go) |
