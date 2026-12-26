# 模型管理端到端测试

仅在可丢弃的本机 Docker 环境运行。需要支持 !override 的 Docker Compose 2.24.4+、Node.js 22+ 和 Chrome。WSL 中在仓库根目录执行 Docker 命令；Node 和 Chrome 可在 Windows 侧使用同一工作区。测试只访问 127.0.0.1:28080，经 Nginx 连接应用，不复用主部署的容器、数据库或密钥。确保端口 28080、28081、28432 空闲，未设置生产数据库等同名环境变量。

## 构建和启动

使用当前源码构建，DocReader 可替换为本地同版本镜像。首次执行 init.mjs 创建随机环境文件，不会覆盖已有文件。

```bash
npm ci --prefix tests/e2e
node tests/e2e/init.mjs
docker build -t wekbgo-e2e/app:candidate -f docker/Dockerfile.app .
docker build -t wekbgo-e2e/ui:candidate frontend
docker build -t wekbgo-e2e/mock:fixture tests/e2e/mock-model
docker tag wekbgo/wekbgo-docreader:latest wekbgo-e2e/docreader:fixture
dc() {
  docker compose -p wekbgo-e2e --env-file tests/e2e/.env.e2e -f docker-compose.yml -f tests/e2e/compose.e2e.yml "$@"
}
E2E_ADMIN=admin@example.test dc up -d --no-build --wait
E2E_REGISTER=1 npm test --prefix tests/e2e -- models.spec.mjs
dc up -d --no-build --wait
npm test --prefix tests/e2e
```

首次注册后移除管理员引导变量。模拟用例使用独立随机渠道名，可重复执行。测试会创建数据，直到销毁隔离卷才清空。浏览器默认使用 Chrome，设置 E2E_BROWSER=chromium 可使用 Playwright 安装的 Chromium。

## 真实模型（可选）

只在隔离栈中配置已授权的 HTTPS 渠道和测试凭证。内网域名需将 E2E_MODEL_HOSTS 设置为精确域名的逗号分隔列表，再执行 dc up。不要关闭地址校验或将真实凭证写入仓库。用系统设置指定默认对话、向量、重排模型。独立重排服务使用以 /v1 结尾的 Base URL，先添加重排模型，再测试渠道。

```bash
E2E_LIVE=1 E2E_DIMENSION=4096 npm test --prefix tests/e2e
```

可用 E2E_EMBEDDING_ID 指向另一个已保存的向量模型，并相应调整 E2E_DIMENSION。用例上传两份合成文档，等待解析完成，验证引用保护、向量检索、混合检索和实际重排，再把首条结果提交给流式模型调试接口核对回答。调用会消耗模型额度；请勿开启 trace。该测试会尝试删除受知识库引用的模型，严禁指向生产服务。

## 回退和清理

未改数据库结构。若已另行从原提交构建同名 baseline 标签，可用 E2E_TAG=baseline dc up -d --no-build --wait 在同一隔离卷上验证只读兼容性，再用 candidate 恢复。原版仍存在 PostgreSQL 保存缺陷。

确认项目名为 wekbgo-e2e 后，仅对该项目执行 dc down -v。移除本地 tests/e2e/.env.e2e 后，下次初始化会生成全新凭证。
