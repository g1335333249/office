#!/usr/bin/env bash
# Usage: bash /path/to/unpacked-kit/update.sh [/path/to/existing-deployment]
set -euo pipefail

fail() { printf '错误：%s\n' "$*" >&2; exit 1; }
[[ $# -le 1 ]] || fail '用法：bash update.sh [原部署目录]'
kit=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)
cd -- "${1:-$kit}" || fail '找不到部署目录'
[[ -f .env && -r .env && -s .env ]] || fail "$PWD/.env 不存在、为空或不可读。请指定原部署目录，首次部署请先配置 .env。"
[[ -f compose.yaml ]] || fail "$PWD/compose.yaml 不存在，请指定原部署目录。"

for tool in docker timeout sha256sum awk; do
  command -v "$tool" >/dev/null || fail "缺少命令 $tool"
done
limit=${LOAD_TIMEOUT:-180}
[[ "$limit" =~ ^[1-9][0-9]*$ ]] || fail 'LOAD_TIMEOUT 必须是正整数（秒）'
version=$(cat "$kit/VERSION")
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || fail '部署包 VERSION 格式错误'
archive="lanchat-v$version-linux-amd64.tar"
echo "[1/4] 校验蓝信 v$version 镜像，部署目录为 $PWD"
expected=$(awk -v name="$archive" '$2 == name {print $1}' "$kit/SHA256SUMS")
[[ "$expected" =~ ^[a-f0-9]{64}$ ]] || fail "SHA256SUMS 缺少有效的 $archive 校验值"
(cd "$kit" && printf '%s  %s\n' "$expected" "$archive" | sha256sum -c -) || fail '镜像校验失败，请重新传输部署包。'

diagnose() {
  cat >&2 <<'HELP'
请勿并行重复导入。请检查 Docker 服务、存储空间和最近的守护进程日志：
  timeout 15s docker info
  df -h
  df -i
  journalctl -u docker -u containerd --since '15 minutes ago' --no-pager | tail -100
HELP
}
echo '[2/4] 检查 Docker 和 Compose 配置'
timeout -k 5s 20s docker version --format 'Docker client={{.Client.Version}} server={{.Server.Version}}' || { diagnose; exit 1; }
timeout -k 5s 20s docker info --format '存储驱动={{.Driver}} 状态={{json .DriverStatus}} 数据目录={{.DockerRootDir}}' || { diagnose; exit 1; }
compose=(docker compose --env-file .env -f compose.yaml)
"${compose[@]}" config --quiet
[[ $("${compose[@]}" config --images lanchat) == lanchat:offline ]] || fail '请检查 compose.yaml，lanchat 服务应使用 lanchat:offline。'
current=$("${compose[@]}" ps -aq lanchat)
others=$(docker ps -aq --filter label=com.docker.compose.service=lanchat)
if [[ -z "$current" && -n "$others" ]]; then
  fail '已有其他 Compose 项目部署了蓝信。请指定原部署目录，如曾用 -p 指定项目名，请设置相同的 COMPOSE_PROJECT_NAME。'
fi

echo "[3/4] 导入 $archive，最长等待 $limit 秒"
timeout -k 10s "${limit}s" docker image load -i "$kit/$archive" </dev/null &
loader=$!
trap 'kill "$loader" 2>/dev/null || true; exit 130' INT TERM
elapsed=0
while kill -0 "$loader" 2>/dev/null; do
  sleep 1
  elapsed=$((elapsed + 1))
  if (( elapsed % 10 == 0 )); then echo "仍在等待 Docker 导入，已用 $elapsed 秒…"; fi
done
status=0
wait "$loader" || status=$?
trap - INT TERM
if (( status != 0 )); then
  if (( status == 124 || status == 137 )); then
    echo '导入超时，Docker 守护进程可能仍在处理。' >&2
  fi
  diagnose
  fail "镜像导入失败（退出码 $status），未重建服务。"
fi
metadata='{{.Os}}/{{.Architecture}} {{index .Config.Labels "org.opencontainers.image.version"}}'
[[ $(docker image inspect --format "$metadata" lanchat:offline) == "linux/amd64 $version" ]] || fail '镜像版本或平台不匹配，未重建服务。'
docker image tag lanchat:offline "lanchat:$version"

echo '[4/4] 更新蓝信并等待健康检查'
"${compose[@]}" up -d --no-build --pull never --no-deps --force-recreate --wait --wait-timeout 120 lanchat ||
  fail "服务启动或健康检查失败。请在 $PWD 执行 docker compose logs --tail=100 lanchat 检查。"
container=$("${compose[@]}" ps -q lanchat)
[[ $(docker inspect --format '{{index .Config.Labels "org.opencontainers.image.version"}}' "$container") == "$version" ]] ||
  fail '运行中的服务版本不符合预期，请检查 Compose 配置。'
echo "蓝信 v$version 已启动，健康检查通过。"
