#!/usr/bin/env bash
# install.sh sends this script and its inputs in one temporary archive.
set -euo pipefail
test "$(hostname)" = agustos-test || { echo "Wrong host" >&2; exit 1; }
export HOME=/root
exec 9>>/etc/singleserver/registry.lock
flock -n 9 || { echo "Deploy or registry maintenance in progress" >&2; exit 1; }

if docker buildx inspect agustos-test >/dev/null 2>&1; then
  echo "Reusing the agustos-test builder and its cache"
  docker buildx inspect agustos-test --bootstrap >/dev/null
else
  test "$(df -BM --output=avail /var/lib/docker | tail -1 | tr -dc 0-9)" -ge 24576 || {
    echo "Need 24 GiB free for the first builder installation" >&2
    exit 1
  }
  echo "Creating the agustos-test builder"
  docker buildx create --name agustos-test --driver docker-container \
    --driver-opt network=host --driver-opt memory=2816m --driver-opt cpuset-cpus=3 \
    --buildkitd-config "$PWD/buildkitd.toml" --bootstrap
fi
builder=buildx_buildkit_agustos-test0
settings=$(docker inspect -f '{{.HostConfig.Memory}} {{.HostConfig.CpusetCpus}} {{.HostConfig.NetworkMode}}' "$builder")
if [ "$settings" != "2952790016 3 host" ] ||
   ! docker exec "$builder" grep -Eq '^[[:space:]]*max-parallelism[[:space:]]*=[[:space:]]*1[[:space:]]*$' /etc/buildkit/buildkitd.toml; then
  echo "Incompatible builder. Expected 2816 MiB, CPU 3, host network and one BuildKit step. Check the builder before retrying." >&2
  exit 1
fi
docker buildx stop agustos-test

bin=/usr/local/bin/singleserver
backup=$bin.before-memory
if [ -e "$backup" ]; then
  echo "Keeping the original rollback binary at $backup"
else
  echo "Saving the current binary at $backup"
  cp -p "$bin" "$backup.next"
  mv "$backup.next" "$backup"
fi
install -m 0644 test-server-queue.yml /etc/singleserver/
if cmp -s singleserver "$bin" && systemctl is-active --quiet singleserver &&
   cmp -s singleserver "/proc/$(systemctl show -p MainPID --value singleserver)/exe"; then
  echo "Single Server is already running this build"
else
  echo "Installing and restarting Single Server"
  install -m 0755 singleserver "$bin.next"
  mv "$bin.next" "$bin"
  systemctl restart singleserver
fi
systemctl is-active singleserver
"$bin" --version
