# REST 接口索引

[API 手册](api.md) · [接入示例](integrations.md) · [Swagger JSON](swagger.json) · [Swagger YAML](swagger.yaml)

共 31 组、345 个推荐操作、24 个兼容操作。以下路径均以 `/api/v1` 开头。密钥能力仅约束 API Key，满足任一列出的能力后仍需通过[权限检查](api.md#选择凭据)。

[API 密钥（13）](#group-1) · [认证与账号（16）](#group-2) · [文档分块（11）](#group-3) · [数据源（18）](#group-4) · [问答库（14）](#group-5) · [文件访问（5）](#group-6) · [角色与授权（26）](#group-7) · [图库与图片处理（6）](#group-8) · [初始化与模型测试（11）](#group-9) · [知识库（12）](#group-10) · [审计日志（2）](#group-11) · [跨文件关联（11）](#group-12) · [知识管理（8）](#group-13) · [检索评测（14）](#group-14) · [检索（14）](#group-15) · [文档管理（30）](#group-16) · [知识库授权（3）](#group-17) · [标签（4）](#group-18) · [Wiki（24）](#group-19) · [MCP 端点（7）](#group-20) · [模型渠道（10）](#group-21) · [模型管理（19）](#group-22) · [文件存储（10）](#group-23) · [用户管理（7）](#group-24) · [系统设置（11）](#group-25) · [任务管理（8）](#group-26) · [服务账号（11）](#group-27) · [系统信息（9）](#group-28) · [收藏（3）](#group-29) · [向量存储（8）](#group-30) · [已弃用的兼容接口（24）](#group-31)

<a id="group-1"></a>

## API 密钥

| 方法 | 路径 | 操作 | 凭据 | 密钥能力 |
| --- | --- | --- | --- | --- |
| `GET` | `/api-keys` | 列出可管理的应用密钥 | 用户令牌 | — |
| `POST` | `/api-keys` | 创建应用密钥，仅本次返回明文 | 用户令牌 | — |
| `PUT` | `/api-keys/{key_id}` | 更新应用密钥及目标知识库 | 用户令牌 | — |
| `DELETE` | `/api-keys/{key_id}` | 撤销应用密钥 | 用户令牌 | — |
| `GET` | `/api-keys/{key_id}/identity` | 查询应用外部用户映射 | 用户令牌 | — |
| `PUT` | `/api-keys/{key_id}/identity` | 更新应用外部用户映射 | 用户令牌 | — |
| `GET` | `/me/api-keys` | 列出个人密钥 | 用户令牌 | — |
| `POST` | `/me/api-keys` | 创建个人密钥 | 用户令牌 | — |
| `PUT` | `/me/api-keys/{key_id}` | 更新个人密钥 | 用户令牌 | — |
| `DELETE` | `/me/api-keys/{key_id}` | 撤销个人密钥 | 用户令牌 | — |
| `GET` | `/system/admin/api-keys` | 列出平台密钥 | 用户令牌 | — |
| `POST` | `/system/admin/api-keys` | 创建平台密钥 | 用户令牌 | — |
| `DELETE` | `/system/admin/api-keys/{key_id}` | 撤销平台密钥 | 用户令牌 | — |

<a id="group-2"></a>

## 认证与账号

| 方法 | 路径 | 操作 | 凭据 | 密钥能力 |
| --- | --- | --- | --- | --- |
| `POST` | `/auth/auto-setup` | 自动初始化（Lite 桌面版） | 桌面端令牌 | — |
| `POST` | `/auth/change-password` | 修改密码 | 用户令牌 | — |
| `GET` | `/auth/config` | 获取认证配置 | 无需登录 | — |
| `POST` | `/auth/login` | 用户登录 | 无需登录 | — |
| `POST` | `/auth/logout` | 用户登出 | 用户令牌 | — |
| `GET` | `/auth/me` | 获取当前用户信息 | 用户令牌 | — |
| `POST` | `/auth/me/close` | 注销本人账号 | 用户令牌 | — |
| `POST` | `/auth/me/close/verify` | 重新验证本人身份 | 用户令牌 | — |
| `PUT` | `/auth/me/preferences` | 更新当前用户的个性化设置 | 用户令牌 | — |
| `GET` | `/auth/oidc/callback` | OIDC登录重定向回调 | OIDC 回调 | — |
| `GET` | `/auth/oidc/config` | 获取OIDC登录配置 | 无需登录 | — |
| `GET` | `/auth/oidc/start` | 发起 OIDC 登录（直接 302） | 无需登录 | — |
| `GET` | `/auth/oidc/url` | 获取OIDC授权地址 | 无需登录 | — |
| `POST` | `/auth/refresh` | 刷新令牌 | 刷新令牌 | — |
| `POST` | `/auth/register` | 用户注册 | 无需登录 | — |
| `GET` | `/auth/validate` | 验证令牌 | 用户令牌 | — |

<a id="group-3"></a>

## 文档分块

| 方法 | 路径 | 操作 | 凭据 | 密钥能力 |
| --- | --- | --- | --- | --- |
| `POST` | `/chunker/preview` | 预览分块结果 | 用户令牌或应用密钥 | ingest 或 retrieve |
| `GET` | `/chunks/by-id/{id}` | 通过ID获取分块 | 用户令牌或应用密钥 | retrieve |
| `PUT` | `/chunks/by-id/{id}/questions` | 新增或修改分块问题 | 用户令牌或应用密钥 | ingest |
| `DELETE` | `/chunks/by-id/{id}/questions` | 删除生成的问题 | 用户令牌或应用密钥 | ingest |
| `POST` | `/chunks/by-id/{id}/questions/regenerate` | 重新生成分块问题 | 用户令牌或应用密钥 | ingest |
| `GET` | `/chunks/{knowledge_id}` | 获取知识分块列表 | 用户令牌或应用密钥 | retrieve |
| `DELETE` | `/chunks/{knowledge_id}` | 删除知识下所有分块 | 用户令牌或应用密钥 | ingest |
| `PUT` | `/chunks/{knowledge_id}/{id}` | 更新分块 | 用户令牌或应用密钥 | ingest |
| `DELETE` | `/chunks/{knowledge_id}/{id}` | 删除分块 | 用户令牌或应用密钥 | ingest |
| `POST` | `/chunks/{knowledge_id}/{id}/revert` | 恢复分块历史版本 | 用户令牌或应用密钥 | ingest |
| `GET` | `/chunks/{knowledge_id}/{id}/revisions` | 获取分块历史版本 | 用户令牌或应用密钥 | retrieve |

<a id="group-4"></a>

## 数据源

| 方法 | 路径 | 操作 | 凭据 | 密钥能力 |
| --- | --- | --- | --- | --- |
| `GET` | `/datasource` | 获取数据源列表 | 用户令牌或应用密钥 | manage_datasources |
| `POST` | `/datasource` | 创建数据源 | 用户令牌或应用密钥 | manage_datasources |
| `GET` | `/datasource/logs/{log_id}` | 获取数据源同步进度 | 用户令牌或应用密钥 | manage_datasources |
| `GET` | `/datasource/types` | 列出可用连接器 | 用户令牌或应用密钥 | manage_datasources |
| `POST` | `/datasource/validate-credentials` | 测试数据源凭据 | 用户令牌或应用密钥 | manage_datasources |
| `GET` | `/datasource/{id}` | 获取数据源详情 | 用户令牌或应用密钥 | manage_datasources |
| `PUT` | `/datasource/{id}` | 更新数据源 | 用户令牌或应用密钥 | manage_datasources |
| `DELETE` | `/datasource/{id}` | 删除数据源 | 用户令牌或应用密钥 | manage_datasources |
| `PUT` | `/datasource/{id}/credentials` | 设置数据源凭据 | 用户令牌或应用密钥 | manage_datasources |
| `DELETE` | `/datasource/{id}/credentials/{field}` | 清除数据源凭据 | 用户令牌或应用密钥 | manage_datasources |
| `GET` | `/datasource/{id}/logs` | 获取数据源同步记录 | 用户令牌或应用密钥 | manage_datasources |
| `POST` | `/datasource/{id}/pause` | 暂停数据源同步 | 用户令牌或应用密钥 | manage_datasources |
| `POST` | `/datasource/{id}/resource-ancestors` | 查询资源的上级目录 | 用户令牌或应用密钥 | manage_datasources |
| `GET` | `/datasource/{id}/resources` | 列出数据源资源 | 用户令牌或应用密钥 | manage_datasources |
| `POST` | `/datasource/{id}/resume` | 恢复数据源同步 | 用户令牌或应用密钥 | manage_datasources |
| `POST` | `/datasource/{id}/sync` | 同步数据源 | 用户令牌或应用密钥 | manage_datasources |
| `PATCH` | `/datasource/{id}/sync-settings` | 修改数据源同步配置 | 用户令牌或应用密钥 | manage_datasources |
| `POST` | `/datasource/{id}/validate` | 测试数据源连接 | 用户令牌或应用密钥 | manage_datasources |

<a id="group-5"></a>

## 问答库

| 方法 | 路径 | 操作 | 凭据 | 密钥能力 |
| --- | --- | --- | --- | --- |
| `GET` | `/faq/import/progress/{task_id}` | 获取FAQ导入进度 | 用户令牌或应用密钥 | ingest 或 retrieve |
| `GET` | `/knowledge-bases/{id}/faq/entries` | 获取FAQ条目列表 | 用户令牌或应用密钥 | retrieve |
| `POST` | `/knowledge-bases/{id}/faq/entries` | 批量更新/插入FAQ条目 | 用户令牌或应用密钥 | ingest |
| `DELETE` | `/knowledge-bases/{id}/faq/entries` | 批量删除FAQ条目 | 用户令牌或应用密钥 | ingest |
| `PATCH` | `/knowledge-bases/{id}/faq/entries` | 批量修改 FAQ 状态和标签 | 用户令牌或应用密钥 | ingest |
| `GET` | `/knowledge-bases/{id}/faq/entries/export` | 导出FAQ条目 | 用户令牌或应用密钥 | retrieve |
| `PUT` | `/knowledge-bases/{id}/faq/entries/fields` | 批量更新FAQ字段 | 用户令牌或应用密钥 | ingest |
| `PUT` | `/knowledge-bases/{id}/faq/entries/tags` | 批量更新FAQ标签 | 用户令牌或应用密钥 | ingest |
| `GET` | `/knowledge-bases/{id}/faq/entries/{entry_id}` | 获取FAQ条目详情 | 用户令牌或应用密钥 | retrieve |
| `PUT` | `/knowledge-bases/{id}/faq/entries/{entry_id}` | 更新FAQ条目 | 用户令牌或应用密钥 | ingest |
| `POST` | `/knowledge-bases/{id}/faq/entries/{entry_id}/similar-questions` | 添加相似问 | 用户令牌或应用密钥 | ingest |
| `POST` | `/knowledge-bases/{id}/faq/entry` | 创建单个FAQ条目 | 用户令牌或应用密钥 | ingest |
| `PUT` | `/knowledge-bases/{id}/faq/import/last-result/display` | 更新FAQ最后一次导入结果显示状态 | 用户令牌或应用密钥 | ingest |
| `POST` | `/knowledge-bases/{id}/faq/search` | 搜索FAQ | 用户令牌或应用密钥 | retrieve |

<a id="group-6"></a>

## 文件访问

| 方法 | 路径 | 操作 | 凭据 | 密钥能力 |
| --- | --- | --- | --- | --- |
| `GET` | `/files/presigned` | 读取已有签名链接指向的文件 | 签名链接 | — |
| `HEAD` | `/files/presigned` | 获取签名文件的响应头 | 签名链接 | — |
| `GET` | `/files/presigned-preview` | 查询文件预览地址 | 用户令牌 | — |
| `GET` | `/knowledge-bases/{id}/files` | 预览知识库文件 | 用户令牌或应用密钥 | retrieve |
| `GET` | `/knowledge-bases/{id}/files/download` | 下载知识库文件 | 用户令牌或应用密钥 | retrieve |

<a id="group-7"></a>

## 角色与授权

| 方法 | 路径 | 操作 | 凭据 | 密钥能力 |
| --- | --- | --- | --- | --- |
| `GET` | `/iam/audit-log` | 查询权限审计日志 | 用户令牌或应用密钥 | manage_iam |
| `GET` | `/iam/knowledge-bases/{id}/grants` | 查询知识库授权 | 用户令牌或应用密钥 | manage_iam |
| `POST` | `/iam/knowledge-bases/{id}/owners` | 添加知识库所有者 | 用户令牌或应用密钥 | manage_iam |
| `DELETE` | `/iam/knowledge-bases/{id}/owners/{user_id}` | 移除知识库所有者 | 用户令牌或应用密钥 | manage_iam |
| `PUT` | `/iam/knowledge-bases/{id}/role-grants` | 设置知识库角色授权 | 用户令牌或应用密钥 | manage_iam |
| `DELETE` | `/iam/knowledge-bases/{id}/role-grants/{role_id}` | 撤销知识库角色授权 | 用户令牌或应用密钥 | manage_iam |
| `PUT` | `/iam/knowledge-bases/{id}/user-grants` | 设置知识库用户授权 | 用户令牌或应用密钥 | manage_iam |
| `DELETE` | `/iam/knowledge-bases/{id}/user-grants/{user_id}` | 撤销知识库用户授权 | 用户令牌或应用密钥 | manage_iam |
| `GET` | `/iam/me/summary` | 当前账号的管理权限 | 用户令牌或应用密钥 | manage_iam |
| `GET` | `/iam/permissions` | 权限目录 | 用户令牌或应用密钥 | manage_iam |
| `GET` | `/iam/roles` | 查询角色 | 用户令牌或应用密钥 | manage_iam |
| `POST` | `/iam/roles` | 创建角色 | 用户令牌或应用密钥 | manage_iam |
| `GET` | `/iam/roles/{role_id}` | 获取角色 | 用户令牌或应用密钥 | manage_iam |
| `PUT` | `/iam/roles/{role_id}` | 更新角色、权限和管理范围 | 用户令牌或应用密钥 | manage_iam |
| `DELETE` | `/iam/roles/{role_id}` | 删除角色 | 用户令牌或应用密钥 | manage_iam |
| `GET` | `/iam/roles/{role_id}/impact` | 查看角色影响范围 | 用户令牌或应用密钥 | manage_iam |
| `PUT` | `/iam/roles/{role_id}/permissions` | 设置角色权限 | 用户令牌或应用密钥 | manage_iam |
| `PUT` | `/iam/roles/{role_id}/scopes` | 设置角色管理范围 | 用户令牌或应用密钥 | manage_iam |
| `PATCH` | `/iam/roles/{role_id}/status` | 启用或停用角色 | 用户令牌或应用密钥 | manage_iam |
| `GET` | `/iam/users/{user_id}/roles` | 查询用户角色 | 用户令牌或应用密钥 | manage_iam |
| `POST` | `/iam/users/{user_id}/roles` | 分配用户角色 | 用户令牌或应用密钥 | manage_iam |
| `DELETE` | `/iam/users/{user_id}/roles/{user_role_id}` | 撤销用户角色 | 用户令牌或应用密钥 | manage_iam |
| `GET` | `/me/access-summary` | 查看本人当前角色与知识库权限统计 | 用户令牌 | — |
| `POST` | `/me/credential-scope/preview` | 预览个人凭证权限 | 用户令牌 | — |
| `GET` | `/me/knowledge-base-permissions` | 查看本人可见知识库的权限及来源 | 用户令牌 | — |
| `GET` | `/me/roles` | 查询本人角色 | 用户令牌 | — |

<a id="group-8"></a>

## 图库与图片处理

| 方法 | 路径 | 操作 | 凭据 | 密钥能力 |
| --- | --- | --- | --- | --- |
| `GET` | `/image-attrs/schema` | 获取图片属性字典 | 用户令牌或应用密钥 | retrieve |
| `GET` | `/image-pipelines` | 列出图片处理流程及参数规则 | 用户令牌或应用密钥 | retrieve |
| `POST` | `/image-pipelines/validate` | 校验图片处理参数 | 用户令牌或应用密钥 | retrieve |
| `GET` | `/knowledge-bases/{id}/gallery-config` | 获取图库属性与搜索设置 | 用户令牌或应用密钥 | retrieve |
| `GET` | `/knowledge-bases/{id}/images` | 列出知识库图片资产 | 用户令牌或应用密钥 | retrieve |
| `POST` | `/knowledge-bases/{id}/images` | 列出知识库图片资产（body 版） | 用户令牌或应用密钥 | retrieve |

<a id="group-9"></a>

## 初始化与模型测试

| 方法 | 路径 | 操作 | 凭据 | 密钥能力 |
| --- | --- | --- | --- | --- |
| `POST` | `/initialization/asr/check` | 检查ASR模型 | 用户令牌或平台密钥 | manage_models |
| `GET` | `/initialization/config/{kbId}` | 获取知识库配置 | 用户令牌或应用密钥 | retrieve |
| `PUT` | `/initialization/config/{kbId}` | 更新知识库配置 | 用户令牌或应用密钥 | manage_kbs |
| `POST` | `/initialization/embedding/test` | 测试Embedding模型 | 用户令牌或平台密钥 | manage_models |
| `POST` | `/initialization/extract/fabri-tag` | 生成随机标签 | 用户令牌或平台密钥 | manage_models |
| `POST` | `/initialization/extract/fabri-text` | 生成示例文本 | 用户令牌或平台密钥 | manage_models |
| `POST` | `/initialization/extract/text-relation` | 提取文本关系 | 用户令牌或平台密钥 | manage_models |
| `POST` | `/initialization/initialize/{kbId}` | 初始化知识库配置 | 用户令牌或应用密钥 | manage_kbs |
| `POST` | `/initialization/multimodal/test` | 测试多模态功能 | 用户令牌或平台密钥 | manage_models |
| `POST` | `/initialization/remote/check` | 检查远程模型 | 用户令牌或平台密钥 | manage_models |
| `POST` | `/initialization/rerank/check` | 检查Rerank模型 | 用户令牌或平台密钥 | manage_models |

<a id="group-10"></a>

## 知识库

| 方法 | 路径 | 操作 | 凭据 | 密钥能力 |
| --- | --- | --- | --- | --- |
| `GET` | `/knowledge-bases` | 获取知识库列表 | 用户令牌或应用密钥 | retrieve |
| `POST` | `/knowledge-bases` | 创建知识库 | 用户令牌或应用密钥 | manage_kbs |
| `POST` | `/knowledge-bases/copy` | 复制知识库 | 用户令牌或应用密钥 | manage_kbs |
| `GET` | `/knowledge-bases/copy/progress/{task_id}` | 获取知识库复制进度 | 用户令牌或应用密钥 | manage_kbs 或 retrieve |
| `GET` | `/knowledge-bases/{id}` | 获取知识库详情 | 用户令牌或应用密钥 | retrieve |
| `PUT` | `/knowledge-bases/{id}` | 更新知识库 | 用户令牌或应用密钥 | manage_kbs |
| `DELETE` | `/knowledge-bases/{id}` | 删除知识库 | 用户令牌或应用密钥 | manage_kbs |
| `PATCH` | `/knowledge-bases/{id}` | 部分更新知识库 | 用户令牌或应用密钥 | manage_kbs |
| `POST` | `/knowledge-bases/{id}/duplicate` | 创建知识库副本 | 用户令牌或应用密钥 | manage_kbs |
| `GET` | `/knowledge-bases/{id}/move-targets` | 获取可移动目标知识库列表 | 用户令牌或应用密钥 | retrieve |
| `POST` | `/knowledge-bases/{id}/profile/generate` | 生成知识库描述 | 用户令牌或应用密钥 | manage_kbs |
| `POST` | `/knowledge-bases/{id}/rebuild-index` | 重建整个知识库的索引 | 用户令牌或应用密钥 | ingest |

<a id="group-11"></a>

## 审计日志

| 方法 | 路径 | 操作 | 凭据 | 密钥能力 |
| --- | --- | --- | --- | --- |
| `GET` | `/knowledge-bases/{id}/activity` | 查询知识库活动记录 | 用户令牌 | — |
| `GET` | `/system/admin/audit-log` | 获取平台审计日志 | 用户令牌或平台密钥 | system_audit_read |

<a id="group-12"></a>

## 跨文件关联

| 方法 | 路径 | 操作 | 凭据 | 密钥能力 |
| --- | --- | --- | --- | --- |
| `GET` | `/knowledge-bases/{id}/associations/builds` | 查看构建历史 | 用户令牌 | — |
| `POST` | `/knowledge-bases/{id}/associations/builds` | 创建跨文件关联任务 | 用户令牌 | — |
| `GET` | `/knowledge-bases/{id}/associations/builds/{run_id}` | 查看构建进度 | 用户令牌 | — |
| `POST` | `/knowledge-bases/{id}/associations/builds/{run_id}/cancel` | 取消构建 | 用户令牌 | — |
| `GET` | `/knowledge-bases/{id}/associations/builds/{run_id}/items` | 查看构建明细 | 用户令牌 | — |
| `POST` | `/knowledge-bases/{id}/associations/builds/{run_id}/retry` | 重试失败项 | 用户令牌 | — |
| `GET` | `/knowledge-bases/{id}/associations/entities/candidates` | 查看实体候选 | 用户令牌 | — |
| `POST` | `/knowledge-bases/{id}/associations/entities/candidates/{candidate_id}/confirm` | 确认实体对应关系 | 用户令牌 | — |
| `POST` | `/knowledge-bases/{id}/associations/entities/candidates/{candidate_id}/reject` | 拒绝实体候选 | 用户令牌 | — |
| `POST` | `/knowledge-bases/{id}/associations/maintenance` | 修复 Wiki | 用户令牌 | — |
| `GET` | `/knowledge-bases/{id}/associations/status` | 查看跨文件关联状态 | 用户令牌 | — |

<a id="group-13"></a>

## 知识管理

| 方法 | 路径 | 操作 | 凭据 | 密钥能力 |
| --- | --- | --- | --- | --- |
| `GET` | `/knowledge-bases/{id}/document-updates` | 文档更新列表 | 用户令牌 | — |
| `POST` | `/knowledge-bases/{id}/document-updates/batch` | 处理文档更新 | 用户令牌 | — |
| `GET` | `/knowledge-bases/{id}/document-updates/compare` | 获取归入信息和深度检测匹配的分块 | 用户令牌 | — |
| `POST` | `/knowledge-bases/{id}/document-updates/detect` | 检测文档 | 用户令牌 | — |
| `GET` | `/knowledge-bases/{id}/knowledge/{knowledge_id}/versions` | 版本历史 | 用户令牌 | — |
| `POST` | `/knowledge-bases/{id}/knowledge/{knowledge_id}/versions` | 上传新版本 | 用户令牌 | — |
| `GET` | `/knowledge-bases/{id}/knowledge/{knowledge_id}/versions/{number}/download` | 下载版本 | 用户令牌 | — |
| `POST` | `/knowledge-bases/{id}/knowledge/{knowledge_id}/versions/{number}/restore` | 恢复版本 | 用户令牌 | — |

<a id="group-14"></a>

## 检索评测

| 方法 | 路径 | 操作 | 凭据 | 密钥能力 |
| --- | --- | --- | --- | --- |
| `POST` | `/knowledge-bases/{id}/evaluations/compare` | 同版本实验对比 | 用户令牌或应用密钥 | retrieve 且 run_evaluations |
| `GET` | `/knowledge-bases/{id}/evaluations/datasets` | 列出评测集 | 用户令牌或应用密钥 | retrieve 且 run_evaluations |
| `POST` | `/knowledge-bases/{id}/evaluations/datasets` | 新建评测集 | 用户令牌或应用密钥 | retrieve 且 run_evaluations |
| `GET` | `/knowledge-bases/{id}/evaluations/datasets/{dataset_id}` | 读取评测集 | 用户令牌或应用密钥 | retrieve 且 run_evaluations |
| `DELETE` | `/knowledge-bases/{id}/evaluations/datasets/{dataset_id}` | 归档评测集 | 用户令牌或应用密钥 | retrieve 且 run_evaluations |
| `PATCH` | `/knowledge-bases/{id}/evaluations/datasets/{dataset_id}` | 保存评测集新版本 | 用户令牌或应用密钥 | retrieve 且 run_evaluations |
| `POST` | `/knowledge-bases/{id}/evaluations/datasets/{dataset_id}/import` | 导入评测题目 | 用户令牌或应用密钥 | retrieve 且 run_evaluations |
| `GET` | `/knowledge-bases/{id}/evaluations/datasets/{dataset_id}/versions` | 列出评测集版本 | 用户令牌或应用密钥 | retrieve 且 run_evaluations |
| `GET` | `/knowledge-bases/{id}/evaluations/runs` | 列出评测任务 | 用户令牌或应用密钥 | retrieve 且 run_evaluations |
| `POST` | `/knowledge-bases/{id}/evaluations/runs` | 提交批量检索评测 | 用户令牌或应用密钥 | retrieve 且 run_evaluations |
| `GET` | `/knowledge-bases/{id}/evaluations/runs/{run_id}` | 读取评测报告 | 用户令牌或应用密钥 | retrieve 且 run_evaluations |
| `POST` | `/knowledge-bases/{id}/evaluations/runs/{run_id}/cancel` | 取消评测任务 | 用户令牌或应用密钥 | retrieve 且 run_evaluations |
| `GET` | `/knowledge-bases/{id}/evaluations/runs/{run_id}/export` | 导出评测报告 | 用户令牌或应用密钥 | retrieve 且 run_evaluations |
| `GET` | `/knowledge-bases/{id}/evaluations/runs/{run_id}/items` | 查看逐题评测结果 | 用户令牌或应用密钥 | retrieve 且 run_evaluations |

<a id="group-15"></a>

## 检索

| 方法 | 路径 | 操作 | 凭据 | 密钥能力 |
| --- | --- | --- | --- | --- |
| `POST` | `/knowledge-bases/{id}/evaluations/test` | 运行单题检索评测 | 用户令牌或应用密钥 | retrieve 且 run_evaluations |
| `POST` | `/knowledge-bases/{id}/graph/entities/confirm` | 确认或拆分跨文档实体映射 | 用户令牌 | — |
| `GET` | `/knowledge-bases/{id}/graph/entities/mappings` | 查看已确认的文档实体映射 | 用户令牌 | — |
| `POST` | `/knowledge-bases/{id}/graph/entities/split` | 确认或拆分跨文档实体映射 | 用户令牌 | — |
| `GET` | `/knowledge-bases/{id}/graph/overview` | 获取实体关系图谱概览 | 用户令牌或应用密钥 | retrieve |
| `POST` | `/knowledge-bases/{id}/graph/paths` | 按知识库检索多跳路径 | 用户令牌或应用密钥 | retrieve |
| `POST` | `/knowledge-bases/{id}/graph/search` | 查询知识图谱 | 用户令牌或应用密钥 | retrieve |
| `GET` | `/knowledge-bases/{id}/hybrid-search` | 混合搜索 | 用户令牌或应用密钥 | retrieve |
| `POST` | `/knowledge-bases/{id}/hybrid-search` | 混合搜索 | 用户令牌或应用密钥 | retrieve |
| `GET` | `/knowledge-bases/{id}/retrieval/capabilities` | 查看检索能力或索引状态 | 用户令牌 | — |
| `GET` | `/knowledge-bases/{id}/retrieval/indexes` | 查看检索能力或索引状态 | 用户令牌 | — |
| `POST` | `/knowledge-bases/{id}/retrieval/indexes/rebuild` | 提交 Wiki 检索索引重建任务 | 用户令牌 | — |
| `POST` | `/knowledge-search` | 跨知识库检索 | 用户令牌或应用密钥 | retrieve |
| `POST` | `/retrieval/search` | 统一检索文档、Wiki 与关系路径 | 用户令牌或应用密钥 | retrieve |

<a id="group-16"></a>

## 文档管理

| 方法 | 路径 | 操作 | 凭据 | 密钥能力 |
| --- | --- | --- | --- | --- |
| `GET` | `/knowledge-bases/{id}/knowledge` | 获取知识列表 | 用户令牌或应用密钥 | retrieve |
| `DELETE` | `/knowledge-bases/{id}/knowledge` | 清空知识库内容 | 用户令牌 | — |
| `POST` | `/knowledge-bases/{id}/knowledge/batch-download` | 批量下载知识文件 | 用户令牌或应用密钥 | retrieve |
| `POST` | `/knowledge-bases/{id}/knowledge/batch-reparse` | 在指定知识库批量重新解析文档 | 用户令牌或应用密钥 | ingest |
| `POST` | `/knowledge-bases/{id}/knowledge/file` | 从文件创建知识 | 用户令牌或应用密钥 | ingest |
| `GET` | `/knowledge-bases/{id}/knowledge/folders` | 获取知识库文件夹目录树 | 用户令牌或应用密钥 | retrieve |
| `PUT` | `/knowledge-bases/{id}/knowledge/folders` | 重命名或移动文件夹 | 用户令牌或应用密钥 | ingest |
| `POST` | `/knowledge-bases/{id}/knowledge/manual` | 手工创建知识 | 用户令牌或应用密钥 | ingest |
| `POST` | `/knowledge-bases/{id}/knowledge/url` | 从URL创建知识 | 用户令牌或应用密钥 | ingest |
| `POST` | `/knowledge-bases/{id}/knowledge/{knowledge_id}/reparse` | 在指定知识库重新解析文档 | 用户令牌或应用密钥 | ingest |
| `GET` | `/knowledge/batch` | 批量获取知识 | 用户令牌或应用密钥 | retrieve |
| `POST` | `/knowledge/batch-delete` | 批量删除知识 | 用户令牌或应用密钥 | ingest |
| `POST` | `/knowledge/batch-reparse` | 批量重新解析知识 | 用户令牌或应用密钥 | ingest |
| `POST` | `/knowledge/folder` | 移动知识到文件夹 | 用户令牌或应用密钥 | ingest |
| `PUT` | `/knowledge/image/{id}/{chunk_id}` | 更新图像信息 | 用户令牌或应用密钥 | ingest |
| `PUT` | `/knowledge/manual/{id}` | 更新手工知识 | 用户令牌或应用密钥 | ingest |
| `POST` | `/knowledge/move` | 移动知识到其他知识库 | 用户令牌或应用密钥 | ingest |
| `GET` | `/knowledge/move/progress/{task_id}` | 获取知识移动进度 | 用户令牌或应用密钥 | retrieve |
| `GET` | `/knowledge/search` | 搜索文档 | 用户令牌或应用密钥 | retrieve |
| `PUT` | `/knowledge/tags` | 批量更新知识标签 | 用户令牌或应用密钥 | ingest |
| `GET` | `/knowledge/{id}` | 获取知识详情 | 用户令牌或应用密钥 | retrieve |
| `PUT` | `/knowledge/{id}` | 更新知识 | 用户令牌或应用密钥 | ingest |
| `DELETE` | `/knowledge/{id}` | 删除知识 | 用户令牌或应用密钥 | ingest |
| `POST` | `/knowledge/{id}/cancel-parse` | 取消知识解析 | 用户令牌或应用密钥 | ingest |
| `GET` | `/knowledge/{id}/download` | 下载知识文件 | 用户令牌或应用密钥 | retrieve |
| `GET` | `/knowledge/{id}/preview` | 预览知识文件 | 用户令牌或应用密钥 | retrieve |
| `POST` | `/knowledge/{id}/regenerate-summary` | 重新生成文档摘要 | 用户令牌或应用密钥 | ingest |
| `POST` | `/knowledge/{id}/reparse` | 重新解析知识 | 用户令牌或应用密钥 | ingest |
| `GET` | `/knowledge/{id}/spans` | 获取知识文档解析的 Span 树（含历史尝试） | 用户令牌或应用密钥 | retrieve |
| `GET` | `/knowledge/{id}/stages` | 查询文档处理阶段 | 用户令牌或应用密钥 | retrieve |

<a id="group-17"></a>

## 知识库授权

| 方法 | 路径 | 操作 | 凭据 | 密钥能力 |
| --- | --- | --- | --- | --- |
| `GET` | `/knowledge-bases/{id}/permissions` | 读取知识库权限与可选授权对象 | 用户令牌 | — |
| `PUT` | `/knowledge-bases/{id}/permissions` | 使用当前版本更新知识库权限 | 用户令牌 | — |
| `GET` | `/knowledge-bases/{id}/permissions/users` | 所有者按用户名查找可添加的成员 | 用户令牌 | — |

<a id="group-18"></a>

## 标签

| 方法 | 路径 | 操作 | 凭据 | 密钥能力 |
| --- | --- | --- | --- | --- |
| `GET` | `/knowledge-bases/{id}/tags` | 获取标签列表 | 用户令牌或应用密钥 | retrieve |
| `POST` | `/knowledge-bases/{id}/tags` | 创建标签 | 用户令牌或应用密钥 | ingest |
| `PUT` | `/knowledge-bases/{id}/tags/{tag_id}` | 更新标签 | 用户令牌或应用密钥 | ingest |
| `DELETE` | `/knowledge-bases/{id}/tags/{tag_id}` | 删除标签 | 用户令牌或应用密钥 | ingest |

<a id="group-19"></a>

## Wiki

| 方法 | 路径 | 操作 | 凭据 | 密钥能力 |
| --- | --- | --- | --- | --- |
| `POST` | `/knowledge-bases/{id}/wiki/auto-fix` | 自动修复 Wiki 问题 | 用户令牌 | — |
| `GET` | `/knowledge-bases/{id}/wiki/documents` | 查询 Wiki 文档处理进度 | 用户令牌或应用密钥 | retrieve |
| `POST` | `/knowledge-bases/{id}/wiki/documents/retry` | 重试指定 Wiki 文档 | 用户令牌 | — |
| `GET` | `/knowledge-bases/{id}/wiki/folders` | 列出 Wiki 文件夹 | 用户令牌或应用密钥 | retrieve |
| `POST` | `/knowledge-bases/{id}/wiki/folders` | 创建 Wiki 文件夹 | 用户令牌或应用密钥 | ingest |
| `PUT` | `/knowledge-bases/{id}/wiki/folders/{folder_id}` | 重命名或移动 Wiki 文件夹 | 用户令牌或应用密钥 | ingest |
| `DELETE` | `/knowledge-bases/{id}/wiki/folders/{folder_id}` | 删除空的 Wiki 文件夹 | 用户令牌或应用密钥 | ingest |
| `GET` | `/knowledge-bases/{id}/wiki/graph` | 获取 Wiki 链接图谱 | 用户令牌或应用密钥 | retrieve |
| `GET` | `/knowledge-bases/{id}/wiki/index` | 获取 Wiki 目录 | 用户令牌或应用密钥 | retrieve |
| `GET` | `/knowledge-bases/{id}/wiki/issues` | 列出 Wiki 页面问题 | 用户令牌或应用密钥 | retrieve |
| `PUT` | `/knowledge-bases/{id}/wiki/issues/{issue_id}/status` | 更新 Wiki 问题状态 | 用户令牌或应用密钥 | ingest |
| `GET` | `/knowledge-bases/{id}/wiki/lint` | 检查 Wiki 内容 | 用户令牌或应用密钥 | retrieve |
| `PUT` | `/knowledge-bases/{id}/wiki/move-page` | 将 Wiki 页面移入文件夹 | 用户令牌或应用密钥 | ingest |
| `GET` | `/knowledge-bases/{id}/wiki/pages` | 列出 Wiki 页面 | 用户令牌或应用密钥 | retrieve |
| `POST` | `/knowledge-bases/{id}/wiki/pages` | 创建 Wiki 页面 | 用户令牌或应用密钥 | ingest |
| `GET` | `/knowledge-bases/{id}/wiki/pages/{slug}` | 读取 Wiki 页面 | 用户令牌或应用密钥 | retrieve |
| `PUT` | `/knowledge-bases/{id}/wiki/pages/{slug}` | 更新 Wiki 页面 | 用户令牌或应用密钥 | ingest |
| `DELETE` | `/knowledge-bases/{id}/wiki/pages/{slug}` | 删除 Wiki 页面 | 用户令牌或应用密钥 | ingest |
| `POST` | `/knowledge-bases/{id}/wiki/rebuild-links` | 重建 Wiki 链接 | 用户令牌 | — |
| `POST` | `/knowledge-bases/{id}/wiki/revert` | 恢复 Wiki 页面历史版本 | 用户令牌或应用密钥 | ingest |
| `GET` | `/knowledge-bases/{id}/wiki/revisions/{slug}` | 列出 Wiki 页面历史版本 | 用户令牌或应用密钥 | retrieve |
| `GET` | `/knowledge-bases/{id}/wiki/search` | 搜索 Wiki 页面 | 用户令牌或应用密钥 | retrieve |
| `GET` | `/knowledge-bases/{id}/wiki/stats` | 获取 Wiki 统计信息 | 用户令牌或应用密钥 | retrieve |
| `POST` | `/wiki-search` | 跨知识库搜索 Wiki | 用户令牌或应用密钥 | retrieve |

<a id="group-20"></a>

## MCP 端点

| 方法 | 路径 | 操作 | 凭据 | 密钥能力 |
| --- | --- | --- | --- | --- |
| `GET` | `/mcp-endpoints` | 获取 MCP 端点列表 | 用户令牌 | — |
| `POST` | `/mcp-endpoints` | 创建 MCP 端点 | 用户令牌 | — |
| `GET` | `/mcp-endpoints/tools` | 获取 MCP 端点工具目录 | 用户令牌 | — |
| `GET` | `/mcp-endpoints/{endpoint_id}` | 获取 MCP 端点详情 | 用户令牌 | — |
| `PUT` | `/mcp-endpoints/{endpoint_id}` | 更新 MCP 端点 | 用户令牌 | — |
| `DELETE` | `/mcp-endpoints/{endpoint_id}` | 删除 MCP 端点 | 用户令牌 | — |
| `POST` | `/mcp-endpoints/{endpoint_id}/rotate-token` | 轮换 MCP 端点令牌 | 用户令牌 | — |

<a id="group-21"></a>

## 模型渠道

| 方法 | 路径 | 操作 | 凭据 | 密钥能力 |
| --- | --- | --- | --- | --- |
| `GET` | `/model-channels` | 列出模型渠道 | 用户令牌或平台密钥 | manage_models |
| `POST` | `/model-channels` | 创建模型渠道 | 用户令牌或平台密钥 | manage_models |
| `GET` | `/model-channels/{id}` | 获取模型渠道 | 用户令牌或平台密钥 | manage_models |
| `PUT` | `/model-channels/{id}` | 更新渠道配置 | 用户令牌或平台密钥 | manage_models |
| `DELETE` | `/model-channels/{id}` | 删除空渠道 | 用户令牌或平台密钥 | manage_models |
| `PUT` | `/model-channels/{id}/credentials` | 轮换共享凭据 | 用户令牌或平台密钥 | manage_models |
| `DELETE` | `/model-channels/{id}/credentials/{field}` | 清除共享凭据 | 用户令牌或平台密钥 | manage_models |
| `GET` | `/model-channels/{id}/models` | 列出渠道模型 | 用户令牌或平台密钥 | manage_models |
| `POST` | `/model-channels/{id}/models` | 批量添加模型 | 用户令牌或平台密钥 | manage_models |
| `POST` | `/model-channels/{id}/test` | 检查渠道连接 | 用户令牌或平台密钥 | manage_models |

<a id="group-22"></a>

## 模型管理

| 方法 | 路径 | 操作 | 凭据 | 密钥能力 |
| --- | --- | --- | --- | --- |
| `GET` | `/model-governance/policy` | 查询模型预算和备选模型 | 用户令牌 | — |
| `PUT` | `/model-governance/policy` | 更新模型预算和备选模型 | 用户令牌 | — |
| `GET` | `/model-governance/usage` | 按 UTC 日期统计模型用量 | 用户令牌 | — |
| `GET` | `/models` | 获取模型列表 | 用户令牌或平台密钥 | manage_models |
| `POST` | `/models` | 创建模型 | 用户令牌或平台密钥 | manage_models |
| `GET` | `/models/catalog/resolve` | 解析模型的有效接入配置 | 用户令牌或平台密钥 | manage_models |
| `POST` | `/models/catalog/resolve` | 解析模型的有效接入配置（JSON 请求体） | 用户令牌或平台密钥 | manage_models |
| `GET` | `/models/providers` | 获取模型厂商列表 | 用户令牌或平台密钥 | manage_models |
| `GET` | `/models/providers/{provider}` | 获取单个模型厂商 | 用户令牌或平台密钥 | manage_models |
| `GET` | `/models/{id}` | 获取模型详情 | 用户令牌或平台密钥 | manage_models |
| `PUT` | `/models/{id}` | 更新模型 | 用户令牌或平台密钥 | manage_models |
| `DELETE` | `/models/{id}` | 删除模型 | 用户令牌或平台密钥 | manage_models |
| `PATCH` | `/models/{id}` | 修改模型显示信息 | 用户令牌或平台密钥 | manage_models |
| `POST` | `/models/{id}/copy` | 复制模型 | 用户令牌或平台密钥 | manage_models |
| `POST` | `/models/{id}/debug` | 调试已配置的模型 | 用户令牌或平台密钥 | manage_models |
| `GET` | `/system/admin/model-catalog` | 读取系统模型目录 | 用户令牌 | — |
| `PUT` | `/system/admin/model-catalog` | 发布模型目录配置 | 用户令牌 | — |
| `POST` | `/system/admin/model-catalog/preview` | 预览模型目录配置 | 用户令牌 | — |
| `GET` | `/system/admin/model-catalog/template` | 下载模型目录模板 | 用户令牌 | — |

<a id="group-23"></a>

## 文件存储

| 方法 | 路径 | 操作 | 凭据 | 密钥能力 |
| --- | --- | --- | --- | --- |
| `GET` | `/storage-backends` | 列出存储实例 | 用户令牌或平台密钥 | manage_storage_backends |
| `POST` | `/storage-backends` | 创建存储实例 | 用户令牌或平台密钥 | manage_storage_backends |
| `GET` | `/storage-backends/options` | 列出知识库可选的存储实例 | 用户令牌 | — |
| `POST` | `/storage-backends/test` | 测试存储连接配置 | 用户令牌或平台密钥 | manage_storage_backends |
| `GET` | `/storage-backends/types` | 列出存储服务类型 | 用户令牌或平台密钥 | manage_storage_backends |
| `GET` | `/storage-backends/{id}` | 获取存储实例 | 用户令牌或平台密钥 | manage_storage_backends |
| `PUT` | `/storage-backends/{id}` | 更新存储实例 | 用户令牌或平台密钥 | manage_storage_backends |
| `DELETE` | `/storage-backends/{id}` | 删除存储实例 | 用户令牌或平台密钥 | manage_storage_backends |
| `PUT` | `/storage-backends/{id}/default` | 设置默认存储实例 | 用户令牌或平台密钥 | manage_storage_backends |
| `POST` | `/storage-backends/{id}/test` | 测试存储实例或待保存的凭据 | 用户令牌或平台密钥 | manage_storage_backends |

<a id="group-24"></a>

## 用户管理

| 方法 | 路径 | 操作 | 凭据 | 密钥能力 |
| --- | --- | --- | --- | --- |
| `GET` | `/system/admin/list` | 查询系统管理员 | 用户令牌 | — |
| `POST` | `/system/admin/promote` | 授予系统管理员权限 | 用户令牌 | — |
| `POST` | `/system/admin/revoke` | 撤销系统管理员权限 | 用户令牌 | — |
| `GET` | `/system/admin/users` | 查询平台用户 | 用户令牌 | — |
| `POST` | `/system/admin/users/create` | 创建用户 | 用户令牌 | — |
| `POST` | `/system/admin/users/reset-password` | 重置用户密码 | 用户令牌 | — |
| `POST` | `/system/admin/users/status` | 启用或停用用户 | 用户令牌 | — |

<a id="group-25"></a>

## 系统设置

| 方法 | 路径 | 操作 | 凭据 | 密钥能力 |
| --- | --- | --- | --- | --- |
| `PUT` | `/system/admin/model-defaults` | 设置模型默认值 | 用户令牌 | — |
| `GET` | `/system/admin/parser-config` | 查询解析配置 | 用户令牌 | — |
| `PUT` | `/system/admin/parser-config` | 设置解析配置 | 用户令牌 | — |
| `GET` | `/system/admin/retrieval-config` | 查询检索配置 | 用户令牌 | — |
| `PUT` | `/system/admin/retrieval-config` | 设置检索配置 | 用户令牌 | — |
| `GET` | `/system/admin/settings` | 列出系统设置 | 用户令牌或平台密钥 | system_settings_read 或 system_settings_manage |
| `GET` | `/system/admin/settings-summary` | 查询系统设置 | 用户令牌 | — |
| `GET` | `/system/admin/settings/{key}` | 读取单项系统设置 | 用户令牌或平台密钥 | system_settings_read 或 system_settings_manage |
| `PUT` | `/system/admin/settings/{key}` | 修改系统设置 | 用户令牌或平台密钥 | system_settings_manage |
| `DELETE` | `/system/admin/settings/{key}` | 恢复环境变量或内置默认值 | 用户令牌或平台密钥 | system_settings_manage |
| `GET` | `/system/admin/storage-usage` | 查询原件、衍生文件与索引用量（字节） | 用户令牌或平台密钥 | system_settings_read 或 system_settings_manage |

<a id="group-26"></a>

## 任务管理

| 方法 | 路径 | 操作 | 凭据 | 密钥能力 |
| --- | --- | --- | --- | --- |
| `GET` | `/system/admin/runtime/documents` | 列出文档导入和 Wiki 处理进度 | 用户令牌 | — |
| `POST` | `/system/admin/runtime/documents/wiki-start` | 立即启动待处理的 Wiki 任务 | 用户令牌 | — |
| `GET` | `/system/admin/runtime/documents/{knowledge_id}` | 查看文档处理阶段与历史失败记录 | 用户令牌 | — |
| `GET` | `/system/admin/runtime/queues` | 获取解析任务队列运行时状态 | 用户令牌或平台密钥 | system_runtime_read 或 system_runtime_manage |
| `DELETE` | `/system/admin/runtime/queues/{queue}/archived` | 清空队列中的归档任务 | 用户令牌或平台密钥 | system_runtime_manage |
| `POST` | `/system/admin/runtime/queues/{queue}/archived/retry` | 重试当前队列的全部最终失败任务 | 用户令牌或平台密钥 | system_runtime_manage |
| `GET` | `/system/admin/runtime/queues/{queue}/tasks` | 查询队列任务与失败记录 | 用户令牌或平台密钥 | system_runtime_read 或 system_runtime_manage |
| `POST` | `/system/admin/runtime/queues/{queue}/tasks/{task_id}/actions/{action}` | 执行队列任务操作 | 用户令牌或平台密钥 | system_runtime_manage |

<a id="group-27"></a>

## 服务账号

| 方法 | 路径 | 操作 | 凭据 | 密钥能力 |
| --- | --- | --- | --- | --- |
| `GET` | `/system/admin/service-accounts` | 列出服务账号 | 用户令牌 | — |
| `POST` | `/system/admin/service-accounts` | 创建服务账号 | 用户令牌 | — |
| `GET` | `/system/admin/service-accounts/{id}` | 获取服务账号 | 用户令牌 | — |
| `PUT` | `/system/admin/service-accounts/{id}` | 更新服务账号 | 用户令牌 | — |
| `DELETE` | `/system/admin/service-accounts/{id}` | 删除服务账号 | 用户令牌 | — |
| `GET` | `/system/admin/service-accounts/{id}/api-keys` | 列出服务账号密钥 | 用户令牌 | — |
| `POST` | `/system/admin/service-accounts/{id}/api-keys` | 签发服务账号密钥 | 用户令牌 | — |
| `DELETE` | `/system/admin/service-accounts/{id}/api-keys/{key_id}` | 撤销服务账号密钥 | 用户令牌 | — |
| `POST` | `/system/admin/service-accounts/{id}/credential-scope/preview` | 预览服务账号密钥权限 | 用户令牌 | — |
| `POST` | `/system/admin/service-accounts/{id}/roles` | 分配服务账号角色 | 用户令牌 | — |
| `DELETE` | `/system/admin/service-accounts/{id}/roles/{sa_role_id}` | 撤销服务账号角色 | 用户令牌 | — |

<a id="group-28"></a>

## 系统信息

| 方法 | 路径 | 操作 | 凭据 | 密钥能力 |
| --- | --- | --- | --- | --- |
| `GET` | `/system/capabilities` | 获取部署能力清单 | 用户令牌 | — |
| `POST` | `/system/docreader/reconnect` | 重连文档解析服务 | 用户令牌或平台密钥 | manage_vector_stores |
| `GET` | `/system/info` | 获取系统信息 | 用户令牌或平台密钥 | manage_vector_stores |
| `GET` | `/system/model-defaults` | 查询模型默认值 | 用户令牌 | — |
| `GET` | `/system/parser-engines` | 列出可用的文档解析引擎 | 用户令牌或平台密钥 | manage_vector_stores |
| `POST` | `/system/parser-engines/check` | 使用当前参数检测解析引擎可用性 | 用户令牌或平台密钥 | manage_vector_stores |
| `GET` | `/system/prompt-templates` | 查询提示词模板 | 用户令牌 | — |
| `POST` | `/system/storage-engine-check` | 测试存储引擎连通性 | 用户令牌或平台密钥 | manage_vector_stores |
| `GET` | `/system/storage-engine-status` | 获取存储引擎状态 | 用户令牌或平台密钥 | manage_vector_stores |

<a id="group-29"></a>

## 收藏

| 方法 | 路径 | 操作 | 凭据 | 密钥能力 |
| --- | --- | --- | --- | --- |
| `GET` | `/user/favorites` | 列出我的收藏 | 用户令牌 | — |
| `POST` | `/user/favorites` | 收藏资源 | 用户令牌 | — |
| `DELETE` | `/user/favorites/{type}/{id}` | 取消收藏 | 用户令牌 | — |

<a id="group-30"></a>

## 向量存储

| 方法 | 路径 | 操作 | 凭据 | 密钥能力 |
| --- | --- | --- | --- | --- |
| `GET` | `/vector-stores` | 列出向量存储 | 用户令牌或平台密钥 | manage_vector_stores |
| `POST` | `/vector-stores` | 创建向量存储 | 用户令牌或平台密钥 | manage_vector_stores |
| `POST` | `/vector-stores/test` | 测试向量存储连接配置 | 用户令牌或平台密钥 | manage_vector_stores |
| `GET` | `/vector-stores/types` | 列出向量存储类型 | 用户令牌或平台密钥 | manage_vector_stores |
| `GET` | `/vector-stores/{id}` | 获取向量存储 | 用户令牌或平台密钥 | manage_vector_stores |
| `PUT` | `/vector-stores/{id}` | 更新向量存储 | 用户令牌或平台密钥 | manage_vector_stores |
| `DELETE` | `/vector-stores/{id}` | 删除向量存储 | 用户令牌或平台密钥 | manage_vector_stores |
| `POST` | `/vector-stores/{id}/test` | 测试已保存的向量存储连接 | 用户令牌或平台密钥 | manage_vector_stores |

<a id="group-31"></a>

## 已弃用的兼容接口

| 方法 | 路径 | 操作 | 凭据 | 密钥能力 |
| --- | --- | --- | --- | --- |
| `POST` | `/knowledge-bases/{id}/graph-search` | 查询知识图谱 | 用户令牌或应用密钥 | retrieve |
| `POST` | `/knowledgebase/{id}/wiki/auto-fix` | 自动修复 Wiki 问题 | 用户令牌 | — |
| `GET` | `/knowledgebase/{id}/wiki/documents` | 查询 Wiki 文档处理进度 | 用户令牌或应用密钥 | retrieve |
| `POST` | `/knowledgebase/{id}/wiki/documents/retry` | 重试指定 Wiki 文档 | 用户令牌 | — |
| `GET` | `/knowledgebase/{id}/wiki/folders` | 列出 Wiki 文件夹 | 用户令牌或应用密钥 | retrieve |
| `POST` | `/knowledgebase/{id}/wiki/folders` | 创建 Wiki 文件夹 | 用户令牌或应用密钥 | ingest |
| `PUT` | `/knowledgebase/{id}/wiki/folders/{folder_id}` | 重命名或移动 Wiki 文件夹 | 用户令牌或应用密钥 | ingest |
| `DELETE` | `/knowledgebase/{id}/wiki/folders/{folder_id}` | 删除空的 Wiki 文件夹 | 用户令牌或应用密钥 | ingest |
| `GET` | `/knowledgebase/{id}/wiki/graph` | 获取 Wiki 链接图谱 | 用户令牌或应用密钥 | retrieve |
| `GET` | `/knowledgebase/{id}/wiki/index` | 获取 Wiki 目录 | 用户令牌或应用密钥 | retrieve |
| `GET` | `/knowledgebase/{id}/wiki/issues` | 列出 Wiki 页面问题 | 用户令牌或应用密钥 | retrieve |
| `PUT` | `/knowledgebase/{id}/wiki/issues/{issue_id}/status` | 更新 Wiki 问题状态 | 用户令牌或应用密钥 | ingest |
| `GET` | `/knowledgebase/{id}/wiki/lint` | 检查 Wiki 内容 | 用户令牌或应用密钥 | retrieve |
| `PUT` | `/knowledgebase/{id}/wiki/move-page` | 将 Wiki 页面移入文件夹 | 用户令牌或应用密钥 | ingest |
| `GET` | `/knowledgebase/{id}/wiki/pages` | 列出 Wiki 页面 | 用户令牌或应用密钥 | retrieve |
| `POST` | `/knowledgebase/{id}/wiki/pages` | 创建 Wiki 页面 | 用户令牌或应用密钥 | ingest |
| `GET` | `/knowledgebase/{id}/wiki/pages/{slug}` | 读取 Wiki 页面 | 用户令牌或应用密钥 | retrieve |
| `PUT` | `/knowledgebase/{id}/wiki/pages/{slug}` | 更新 Wiki 页面 | 用户令牌或应用密钥 | ingest |
| `DELETE` | `/knowledgebase/{id}/wiki/pages/{slug}` | 删除 Wiki 页面 | 用户令牌或应用密钥 | ingest |
| `POST` | `/knowledgebase/{id}/wiki/rebuild-links` | 重建 Wiki 链接 | 用户令牌 | — |
| `POST` | `/knowledgebase/{id}/wiki/revert` | 恢复 Wiki 页面历史版本 | 用户令牌或应用密钥 | ingest |
| `GET` | `/knowledgebase/{id}/wiki/revisions/{slug}` | 列出 Wiki 页面历史版本 | 用户令牌或应用密钥 | retrieve |
| `GET` | `/knowledgebase/{id}/wiki/search` | 搜索 Wiki 页面 | 用户令牌或应用密钥 | retrieve |
| `GET` | `/knowledgebase/{id}/wiki/stats` | 获取 Wiki 统计信息 | 用户令牌或应用密钥 | retrieve |
