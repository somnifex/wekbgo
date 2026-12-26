# DocReader 离线安装包

[文档中心](../docs/README.md) · [构建故障排查](../docs/deployment.md#故障排查) · [构建脚本](../docker/Dockerfile.docreader)

构建前可将目标架构对应的 protoc 压缩包放入本目录，保留原文件名。

| 目标架构 | 文件名 |
| --- | --- |
| amd64 | `protoc-3.19.4-linux-x86_64.zip` |
| arm64 | `protoc-3.19.4-linux-aarch_64.zip` |
| arm | `protoc-3.19.4-linux-arm.zip` |

缺少匹配文件时，构建脚本会尝试在线下载。此目录只提供 protoc，构建 DocReader 仍需获取 Python 依赖和 `grpc_health_probe` 等资源。安装包已由 Git 忽略。
