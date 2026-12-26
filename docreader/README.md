# DocReader 文档解析服务

[文档中心](../docs/README.md) · [部署与运维](../docs/deployment.md) · [图片管线](../docs/design/image-pipeline-naming.md)

DocReader 是 Python 解析服务。默认部署由 Go 应用通过 gRPC 请求解析，DocReader 将提取出的临时图片写到共享卷，Go 应用以只读方式挂载该目录，按知识库绑定处理后续存储。对象存储的读写、原件访问权限和模型选择由应用侧管理。

## 运行与诊断

从项目根目录执行。先依照部署指南准备 `.env`。健康探针在容器内运行，宿主机默认不发布 50051 端口。

```bash
docker compose up -d --build docreader
docker compose exec -T docreader grpc_health_probe -addr=localhost:50051
docker compose logs --tail=100 docreader
```

| 配置 | 默认值 | 作用位置 |
| --- | --- | --- |
| `DOCREADER_ADDR` / `DOCREADER_TRANSPORT` | `docreader:50051` / `grpc` | 应用连接参数 |
| `DOCREADER_GRPC_PORT` | `50051` | 解析服务监听端口，修改时同步检查应用和探针 |
| `DOCREADER_GRPC_MAX_WORKERS` | `4` | gRPC 工作线程数 |
| `MAX_FILE_SIZE_MB` | `50` | 网关、应用与解析服务的共享配置，另设的 `DOCREADER_GRPC_MAX_FILE_SIZE_MB` 可覆盖解析侧上限 |
| `DOCREADER_IMAGE_OUTPUT_DIR` | `/tmp/docreader` | 容器间共享的临时目录 |

完整变量见 [config.py](config.py) 与 [Compose](../docker-compose.yml)。以下解析器选项需要通过 `services.docreader.environment` 显式传入容器。外部访问代理可分别设置 `DOCREADER_EXTERNAL_HTTP_PROXY` 和 `DOCREADER_EXTERNAL_HTTPS_PROXY`。上传超限先检查外层代理和应用限制，再检查解析侧。批量 PDF 资源紧张时优先降低渲染并行度。

## 解析器资源控制

扫描 PDF 时，`DOCREADER_PDF_RENDER_MAX_WORKERS` 限制同时处理的文档数，`DOCREADER_PDF_RENDER_PARALLELISM` 控制每份文档的渲染进程数。PDFium 使用独立进程渲染页面。内存紧张时先降低单份文档的并行度。

| 变量 | 默认值 | 用途 |
| --- | --- | --- |
| `DOCREADER_MARKITDOWN_MAX_WORKERS` | `1` | MarkItDown 解析并发上限，设为 0 关闭限流 |
| `DOCREADER_PDF_RENDER_MAX_WORKERS` | `1` | 扫描 PDF 渲染并发上限，设为 0 关闭限流 |
| `DOCREADER_PDF_RENDER_PARALLELISM` | CPU 数量，最多 4 | 同一 PDF 内多页并行渲染的进程数 |
| `DOCREADER_PDF_RENDER_DPI` | `200` | 扫描页渲染分辨率 |
| `DOCREADER_PDF_JPEG_QUALITY` | `85` | JPEG 输出质量，自动限制在 1 到 95 之间 |
| `DOCREADER_PDF_RENDER_MAX_EDGE` | `2000` | 渲染或提取的页图最长边，单位为像素 |
| `DOCREADER_DOCX_MAX_PAGES` | `0` | DOCX 页数限制，非正值按 100000 页处理 |
| `DOCREADER_ODL_MAX_WORKERS` | `1` | OpenDataLoader 并发上限，每次转换启动一个 JVM |
| `DOCREADER_ODL_HYBRID` | `off` | 混合模式引擎，例如 `docling-fast` |
| `DOCREADER_ODL_HYBRID_URL` | `http://127.0.0.1:5002` | 混合模式服务地址，启动时检查 `/health` |
| `DOCREADER_ODL_HYBRID_MODE` | `auto` | 混合模式工作方式 |
| `DOCREADER_ODL_HYBRID_FALLBACK` | `false` | 混合模式失败时是否回退 |
| `DOCREADER_ODL_MARKDOWN_WITH_HTML` | `false` | 在 Markdown 中保留 HTML |

## 上传 HTML 的正文抽取

- `DOCREADER_HTML_MAIN_CONTENT`: 上传的 `.html` / `.htm` 文件是否只索引正文（默认：`false`）。开启后用 trafilatura 抽取正文，与 URL 导入路径一致，导航栏 / 侧栏 / 页脚不再进入索引；抽取结果过短（< 250 字符）、不足整页转换的 15%，或抽取器额外重复正文段落时自动回退整页转换。默认关闭，升级后既有行为不变。 正文图片引用会保留在 Markdown 中，供 Go 侧解析；Python 侧不会下载远程图片。

## OCR / VLM

扫描 PDF 会被渲染为 JPEG 图片后交由 Go App 调用 VLM 提取文字。DocReader 可选用 RapidOCR 为文档照片做几何预处理，返回摆正、裁剪后的图片；最终文字识别仍由 Go App 的 VLM 完成。

在知识库的「图像处理 → 智能模式 → 文档预处理」中显式选择「自动」或「总是」才会启用。默认「关闭」，未保存该设置的旧知识库也保持关闭。「总是」仍受前面的 OCR 策略限制。此功能需要 gRPC docreader；HTTP/云端 reader 使用原图。

预处理使用独立的 RPC 执行器和受限子进程，不占用普通 `Read` / `ReadStream` 的工作线程。没有可用子进程时立即返回原图，不等待推理队列。一个子进程串行复用一套模型，空闲 60 秒后退出，释放模型内存。关闭服务、请求取消或超过本地/RPC 中较短的截止时间时，终止并回收对应子进程，后续请求会创建替代进程。

| 环境变量 | 默认值 | 含义 |
|---|---:|---|
| `DOCREADER_PREPROCESS_MAX_WORKERS` | `1` | 每个 docreader 实例最多同时运行的预处理子进程 |
| `DOCREADER_PREPROCESS_TIMEOUT_SECONDS` | `30` | 单次处理上限，含启动、模型加载和编码；RPC 截止时间可以进一步缩短 |
| `DOCREADER_PREPROCESS_THREADS` | `2` | 每个 ONNX 模型的算子内线程数及 OpenCV/数值库线程设置；算子间线程数为 1 |
| `DOCREADER_PREPROCESS_MEMORY_MB` | `2048` | 每个子进程的内存预算，单位 MiB；Linux 同时设置硬地址空间上限 `RLIMIT_AS`，父进程监测 RSS，超额即终止 |
| `DOCREADER_PREPROCESS_MAX_PIXELS` | `16000000` | 解码前检查图片头的像素上限，过大的输入直接回退 |
| `DOCREADER_PREPROCESS_PROBE_EDGE` | `2000` | 仅用于检测的工作图最长边；RapidOCR 自身也把检测器限在 2000，裁切仍回原图 |
| `DOCREADER_PREPROCESS_MAX_EDGE` | `2000` | 裁切结果的最长边上限，超过才按比例缩小；不改写原图分辨率 |

所有限制必须为正数；非法值回落到默认值，`0` 不会关闭限制。编码后的输入最多为 20 MiB。未启用此功能时不启动子进程、不加载 RapidOCR 模型。

内存预算按子进程计算，部署时还需为主进程和普通解析预留空间。Linux 的地址空间上限包含共享库与映射文件，可能在 RSS 达到预算前拒绝分配；这类失败也会回退原图。macOS 开发环境使用 RSS 监测，监测间隔约 50 ms，不能代替容器的总内存限制。提高并发会同时放大模型内存和 CPU 开销。

`PreprocessImageResponse.status` 会区分 `busy`、`timeout`、`cancelled`、`memory_limit`、`image_too_large`、`worker_failed` 等回退原因。Go 侧沿用原图 OCR 的降级路径。几何阈值 `WEKBGO_PREPROCESS_*` 在预处理子进程启动时记录。

## 本地测试

使用 [pyproject.toml](pyproject.toml) 和锁文件准备隔离 Python 环境。以下命令从仓库根目录运行，适用于 Linux 或 WSL，需要 Python 3.10.18 及以上版本和 uv。

```bash
(cd docreader && uv sync --locked --no-dev)
docreader/.venv/bin/python -m unittest docreader.tests.test_standalone_image_names \
  docreader.tests.test_parser_engine_selection docreader.tests.test_config
```

引擎支持表见[解析器注册代码](parser/registry.py)。加入新解析器时同步检查应用端引擎目录、格式适配、配置校验和实际解析结果。
