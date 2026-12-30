#!/usr/bin/env bash
# Integration test on a disposable runner with the build workflow's MySQL and Redis.
set -euo pipefail
[[ "${GITHUB_ACTIONS:-}" == true && -n "${APP_VERSION:-}" ]]
kit=$(cd "$1" && pwd)
work=$(mktemp -d)
export COMPOSE_PROJECT_NAME=lanchattest
cp "$kit/compose.yaml" "$work/"
update() { bash "$kit/update.sh" "$work"; }
compose() { (cd "$work" && docker compose "$@"); }
reject() {
  if update > "$work/result" 2>&1; then echo 'Expected failure'; exit 1; fi
  cat "$work/result"
  grep -Fq "$1" "$work/result"
}

[[ ! -e "$kit/.env" ]]
reject '.env 不存在'
[[ ! -e "$work/.env" ]]
cat > "$work/.env" <<'ENV'
PUBLIC_ORIGIN=http://127.0.0.1:8080
MYSQL_ADDR=host.docker.internal:3306
MYSQL_PASSWORD=mysql-ci-only
REDIS_ADDR=host.docker.internal:6379
ENV
cp "$work/.env" "$work/original"
docker rm -f ci
docker image rm lanchat:offline "lanchat:$APP_VERSION"
trap 'compose logs --tail=50 lanchat || true' ERR
update
before=$(compose ps -q lanchat)
[[ -n "$before" ]]
docker image inspect "lanchat:$APP_VERSION" --format '{{.Id}}'

# Reject a corrupted copy while the original container is running.
original=$kit
kit="$work/bad"
mkdir "$kit"
cp "$original"/{update.sh,VERSION,SHA256SUMS} "$kit/"
echo damaged > "$kit/lanchat-v$APP_VERSION-linux-amd64.tar"
reject '镜像校验失败'
kit=$original

# Simulate a blocked Docker CLI for just the import, keeping real Compose checks.
mkdir "$work/bin"
export REAL_DOCKER
REAL_DOCKER=$(command -v docker)
cat > "$work/bin/docker" <<'MOCK'
#!/usr/bin/env bash
if [[ "$1 $2" == 'image load' ]]; then exec sleep 30; fi
exec "$REAL_DOCKER" "$@"
MOCK
chmod +x "$work/bin/docker"
PATH="$work/bin:$PATH" LOAD_TIMEOUT=1 reject '导入超时'
[[ "$(compose ps -q lanchat)" == "$before" ]]

update
[[ "$(compose ps -q lanchat)" != "$before" ]]
cmp "$work/original" "$work/.env"
curl -fsS http://127.0.0.1:8080/api/version | jq -e --arg version "$APP_VERSION" '.server == $version'
compose down
rm -rf "$work"
