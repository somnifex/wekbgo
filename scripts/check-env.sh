#!/bin/bash
# 检查开发环境。只报告变量名和检查结果，不将 .env 作为 Shell 脚本执行。
set -u
cd "$(dirname "${BASH_SOURCE[0]}")/.." || exit 1

if [[ ! -f .env ]]; then
    echo '缺少 .env，请复制 .env.example 并填写配置。' >&2
    exit 1
fi

errors=0
for tool in go node npm docker; do
    if ! command -v "$tool" >/dev/null; then
        echo "$tool 未安装" >&2
        errors=1
    fi
done
if (( errors )); then exit 1; fi

if ! docker info >/dev/null 2>&1; then
    echo '无法连接 Docker 服务。' >&2
    errors=1
fi
if ! docker compose version >/dev/null 2>&1; then
    echo '需要 Docker Compose v2 或更高版本。' >&2
    errors=1
elif ! docker compose config --quiet >/dev/null 2>&1; then
    echo 'Compose 配置无效，请检查 .env 和 docker-compose.yml。' >&2
    errors=1
fi

node --input-type=module <<'JS' || errors=1
import { readFileSync } from 'node:fs'
import { parseEnv } from 'node:util'

let env
try {
    env = parseEnv(readFileSync('.env', 'utf8'))
} catch {
    console.error('无法读取 .env，请检查权限及文件格式。')
    process.exit(1)
}
const required = [
    'DB_DRIVER', 'DB_HOST', 'DB_PORT', 'DB_USER', 'DB_PASSWORD', 'DB_NAME',
    'JWT_SECRET', 'SYSTEM_AES_KEY', 'REDIS_ADDR', 'STORAGE_TYPE',
]
switch (env.STORAGE_TYPE) {
    case 'minio': required.push('MINIO_BUCKET_NAME'); break
    case 'tos': required.push('TOS_ENDPOINT', 'TOS_REGION', 'TOS_ACCESS_KEY', 'TOS_SECRET_KEY', 'TOS_BUCKET_NAME'); break
    case 's3': required.push('S3_REGION', 'S3_BUCKET_NAME'); break
}
for (const key of required) {
    if (!env[key]?.trim()) {
        console.error(key + ' 未设置')
        process.exitCode = 1
    }
}
if (env.DB_DRIVER && env.DB_DRIVER !== 'postgres') {
    console.error('仅支持 PostgreSQL，请设置 DB_DRIVER=postgres。')
    process.exitCode = 1
}
if (env.SYSTEM_AES_KEY && Buffer.byteLength(env.SYSTEM_AES_KEY) !== 32) {
    console.error('SYSTEM_AES_KEY 必须为 32 字节。')
    process.exitCode = 1
}
JS

if (( errors )); then exit 1; fi
echo '开发环境检查通过。'
echo '启动服务请执行 docker compose up -d --build。'
