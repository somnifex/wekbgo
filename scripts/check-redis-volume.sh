#!/usr/bin/env bash
set -u

container=${REDIS_CONTAINER_NAME:-wekbgo-redis}
expected_volume=${REDIS_DATA_VOLUME:-${COMPOSE_PROJECT_NAME:-wekbgo}_redis-data}
review_status=1
case "${1:-}" in
    --report-only) review_status=0 ;;
    "") ;;
    *) echo '用法：bash scripts/check-redis-volume.sh [--report-only]' >&2; exit 2 ;;
esac
if (( $# > 1 )); then
    echo '只支持 --report-only 参数。' >&2
    exit 2
fi

if ! command -v docker >/dev/null 2>&1; then
    echo "docker 命令不可用，无法检查容器 $container。" >&2
    exit 2
fi
if ! docker info >/dev/null 2>&1; then
    echo "无法连接 Docker 服务，未检查容器 $container。" >&2
    exit 2
fi

if ! names=$(docker container ls --all --filter "name=$container" --format '{{.Names}}' 2>/dev/null); then
    echo "无法列出容器，未检查 $container。" >&2
    exit 2
fi
found=false
while IFS= read -r name; do
    if [[ "$name" == "$container" ]]; then found=true; fi
done <<< "$names"
if [[ "$found" == false ]]; then
    echo "未发现 $container；新部署将由 Compose 创建 redis-data 命名卷。"
    exit 0
fi
if ! status=$(docker inspect --type container --format '{{.State.Status}}' "$container" 2>/dev/null); then
    echo "无法读取 $container 状态，不能确认可安全升级。" >&2
    exit 2
fi

mount=$(docker inspect --type container --format '{{range .Mounts}}{{if eq .Destination "/data"}}{{.Type}}|{{.Name}}|{{.RW}}{{end}}{{end}}' "$container" 2>/dev/null) || {
    echo "无法读取 $container 的 /data 挂载信息。" >&2
    exit 2
}

if [[ "$mount" == "volume|$expected_volume|true" ]]; then
    printf '%s 的 /data 已挂载预期命名卷：%s（容器状态：%s）。\n' "$container" "$expected_volume" "$status"
    exit 0
fi

if [[ -z "$mount" ]]; then
    printf '阻断升级：%s 的 /data 未挂载卷，数据可能位于容器可写层。\n' "$container" >&2
else
    printf '阻断升级：%s 的 /data 不是预期的可写命名卷 %s，需核对匿名卷、绑定目录或自定义卷。\n' "$container" "$expected_volume" >&2
fi
echo '本检查不读取 AOF 或队列内容；未确认挂载时，即使队列看似为空也需人工核对。' >&2
echo '先停止应用和 Redis，备份 /data，按 docs/deployment.md 的“Redis 命名卷迁移”恢复并验证；完成前保留旧容器。' >&2
exit "$review_status"
