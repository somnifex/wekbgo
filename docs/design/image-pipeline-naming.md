# 图片处理管线与参数命名

[文档中心](../README.md) · [资源与写入约束](permission-architecture.md#资源与写入约束) · [DocReader](../../docreader/README.md)

## 1. 管线、动作和执行记录

`default` 管线让用户独立选择图像描述和 OCR。`smartocr` 先观察图片属性，再决定是否预处理及执行 OCR。管线名称标识本次执行方案，动作名称标识实际执行者。由观察步骤生成的描述记在 `observation.*`，独立描述步骤使用 `caption.*`。执行记录应能区分没有调用、调用但跳过、完成和失败。

## 2. 参数归属

只对某一管线有意义的参数使用裸名，如 `caption_enabled`。由共享动作声明的参数通过 `ActionParam` 拼接动作名和参数名，例如 `ocr.thinking_enabled`、`preprocess.mode`。复用动作时通过 `ActionField` 取得同一份字段声明，避免界面和执行代码各自设置默认值。定义见 [image_actions.go](../../internal/types/image_actions.go)。

## 3. 存储键与运行时键

[SlotKey](../../internal/types/knowledgebase.go) 为持久化参数增加管线前缀。在 `image_pipeline_params` 中，`default.caption_enabled` 与 `default.ocr_enabled` 控制默认管线。读取共享参数时同样按当前管线取值，例如 `smartocr.preprocess.mode`。运行时字段键本身不再重复携带管线名。切换方案不应覆盖另一条管线的参数。

## 4. 开关与校验

[默认管线](../../internal/application/service/image_pipeline_default.go)至少启用描述或 OCR 之一。未知管线或默认管线两项全关时保存失败，原配置不变。执行时由动作读取管线传入的开关键并记录跳过原因。[智能管线](../../internal/application/service/image_pipeline_smartocr.go)先决定是否需要 OCR，选择预处理也不能强制绕过这一判断。预处理不可用时可回到原图。

## 5. 结果字段与变更检查

[动作注册与执行](../../internal/application/service/image_action_registry.go)使用 `ocr.result`、`ocr.error_code`、`ocr.error` 和 `ocr.chars` 驱动处理进度、错误提示与摘要。结果值包括 `done`、`failed` 和 `skipped_no_text`。排障用的预览和诊断字段不能替代这些结果字段。

修改名称时同时检查字段声明、存储键、执行器、处理记录读取端、[设置界面](../../frontend/src/views/knowledge/ImagePipelineSettings.vue)和[校验测试](../../internal/application/service/kb_update_test.go)。新请求校验与历史数据读取分开检查，不能把读取时的名称转换当成新请求接受的合法值。
