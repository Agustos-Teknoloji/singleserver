#!/usr/bin/env bash
# Run from the reviewed Single Server checkout while deployments are idle.
set -euo pipefail
cd "$(dirname "$0")/../.."
test -z "$(git status --porcelain)"
sha=$(git rev-parse HEAD)
pkg=github.com/dvassallo/singleserver/internal/singleserver
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath \
  -ldflags "-X $pkg.Commit=$sha -X $pkg.Version=agustos-test" \
  -o "$stage/singleserver" ./cmd/singleserverd
remote=$(ssh agustos-test 'test "$(hostname)" = agustos-test && mktemp -d')
scp "$stage/singleserver" ops/agustos-test/{buildkitd.toml,test-server-queue.yml} "agustos-test:$remote/"
ssh agustos-test bash -se -- "$remote" <<'REMOTE'
set -euo pipefail
test "$(hostname)" = agustos-test
cd "$1"
export HOME=/root
test "$(df -BM --output=avail /var/lib/docker | tail -1 | tr -dc 0-9)" -ge 24576 || {
  echo "Free 24 GiB for the separate builder cache first" >&2
  exit 1
}
exec 9>/etc/singleserver/registry.lock
flock -n 9 || { echo "Deploy or registry maintenance in progress" >&2; exit 1; }
test ! -e /usr/local/bin/singleserver.before-memory
docker buildx create --name agustos-test --driver docker-container \
  --driver-opt network=host --driver-opt memory=2816m --driver-opt cpuset-cpus=3 \
  --buildkitd-config "$PWD/buildkitd.toml" --bootstrap
test "$(docker inspect -f '{{.HostConfig.Memory}}' buildx_buildkit_agustos-test0)" = 2952790016
docker buildx stop agustos-test
install -m 0644 test-server-queue.yml /etc/singleserver/
cp -p /usr/local/bin/singleserver /usr/local/bin/singleserver.before-memory
install -m 0755 singleserver /usr/local/bin/singleserver.next
mv /usr/local/bin/singleserver.next /usr/local/bin/singleserver
systemctl restart singleserver
systemctl is-active singleserver
singleserver --version
rm -f singleserver buildkitd.toml test-server-queue.yml
rmdir "$1"
REMOTE
