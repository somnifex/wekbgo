# 在子路径下部署

[文档中心](README.md) · [部署与运维](deployment.md)

以下示例让浏览器访问 `https://example.com/wekbgo/`。前端按此前缀构建，外层网关去掉前缀后转给内部前端 Nginx。内部仍使用 `/api/` 和 `/mcp/`。

## 构建前端

在根目录的 `.env` 设置 `FRONTEND_BASE_URL=https://example.com/wekbgo`。默认 Compose 没有把 `VITE_BASE_PATH` 传给 Docker 构建。新建本地文件 `compose.subpath.yaml`，写入以下覆盖配置。

```yaml
services:
  frontend:
    build:
      args:
        VITE_BASE_PATH: /wekbgo/
```

```bash
docker compose -f docker-compose.yml -f compose.subpath.yaml config --quiet
docker compose -f docker-compose.yml -f compose.subpath.yaml up -d --build
```

如直接构建静态资源，在 `frontend` 执行 `VITE_BASE_PATH=/wekbgo/ npm run build`。路径写入构建产物，修改后需重建。默认根路径为 `/`。

## 配置外层网关

以下片段放在 Nginx 的 `http` 上下文中，合并到已有 HTTPS 站点时沿用原有证书和监听配置。示例假定网关与前端在同一 Docker 网络。若网关运行在宿主机，将上游地址改为 `http://127.0.0.1:18080/`。

```nginx
map $http_upgrade $connection_upgrade {
    default upgrade;
    '' close;
}

server {
    server_name example.com;
    # 在此配置站点的 HTTPS 监听与证书
    location = /wekbgo { return 308 /wekbgo/; }
    location ^~ /wekbgo/ {
        proxy_pass http://frontend:80/;
        proxy_set_header Host $http_host;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection $connection_upgrade;
        proxy_buffering off;
        proxy_read_timeout 3600s;
        proxy_send_timeout 3600s;
        client_max_body_size 55m;
    }
}
```

`proxy_pass` 结尾的斜线会将 `/wekbgo/api/v1/...` 转成 `/api/v1/...`。上传限制需与应用和 DocReader 对齐，并为 multipart 请求预留余量。

## 上线前核对

- 打开 `/wekbgo/`，登录后刷新知识库详情，确认脚本、样式、帮助页与原件预览都正常。
- 在浏览器网络面板核对请求前缀。同域 REST 根地址为 `/wekbgo/api/v1`，MCP 端点为 `/wekbgo/mcp/{endpoint_id}`。分别检查认证和流式响应。
- 若使用 OIDC，向身份提供商登记 `https://example.com/wekbgo/api/v1/auth/oidc/callback`，在真实环境验证登录、回调和登出。表单登录测试无法证明 OIDC 可用。
