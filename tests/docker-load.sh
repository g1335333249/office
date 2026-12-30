#!/usr/bin/env bash
# Run only on disposable GitHub-hosted runners. Never start the application in the inner daemon.
set -euo pipefail
kit=$(cd "$1" && pwd)
mode=${2:-containerd}
version=$(cat "$kit/VERSION")
[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
archive="lanchat-v$version-linux-amd64.tar"
[[ -f "$kit/$archive" ]] || archive+=.gz
(cd "$kit" && sha256sum -c SHA256SUMS)
engine=docker:29.3.1-dind@sha256:686d2c5464787b0ca42420e0aa03a94fc9781ff9bf8b5ff947614b9fa4c3c3e0
docker pull "$engine"
work=$(mktemp -d)
trap 'docker rm -fv load-check >/dev/null 2>&1 || true; rm -rf "$work"' EXIT
cp "$kit/$archive" "$work/"
if [[ "$mode" == single ]]; then
  # Compare a one-tag export of the exact same image, with the same outer compression.
  timeout 60s docker load -i "$kit/$archive"
  if [[ "$archive" == *.gz ]]; then
    docker save lanchat:offline | gzip -1 > "$work/$archive"
  else
    docker save -o "$work/$archive" lanchat:offline
  fi
elif [[ "$mode" == plain && "$archive" == *.gz ]]; then
  gzip -dc "$kit/$archive" > "$work/${archive%.gz}"
  archive=${archive%.gz}
fi
backend=true
if [[ "$mode" == classic ]]; then backend=false; fi
printf '{"features":{"containerd-snapshotter":%s}}\n' "$backend" > "$work/daemon.json"
docker run -d --privileged --network none --name load-check -e DOCKER_TLS_CERTDIR= \
  -v /var/lib/containerd -v "$work:/check:ro" "$engine" \
  --config-file=/check/daemon.json --bridge=none --iptables=false --ip6tables=false
inner() { timeout -k 5s 45s docker exec load-check docker "$@"; }
trap 'docker logs --tail 50 load-check 2>&1' ERR
for i in {1..30}; do
  if inner info >/dev/null 2>&1; then break; fi
  sleep 1
done
inner version --format 'client={{.Client.Version}} server={{.Server.Version}}'
inner info --format 'driver={{.Driver}} status={{json .DriverStatus}}'
echo "Loading $archive ($mode)"
time inner load -i "/check/$archive"
actual=$(inner image inspect lanchat:offline --format '{{ index .Config.Labels "org.opencontainers.image.version" }}')
[[ "$actual" == "$version" ]]
echo "Verified LanChat v$actual on Docker 29.3.1 ($mode)"
