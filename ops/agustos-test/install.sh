#!/usr/bin/env bash
# Run from the reviewed Single Server checkout while deployments are idle.
set -euo pipefail
cd "$(dirname "$0")/../.."
test -z "$(git status --porcelain)" || { echo "Use a clean checkout" >&2; exit 1; }
sha=$(git rev-parse HEAD)
pkg=github.com/dvassallo/singleserver/internal/singleserver
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath \
  -ldflags "-X $pkg.Commit=$sha -X $pkg.Version=agustos-test" \
  -o "$stage/singleserver" ./cmd/singleserverd
# Create and clean up the staging directory in the same SSH session, even
# when the transfer fails. The remote script never runs on a partial archive.
COPYFILE_DISABLE=1 tar -cf - -C "$stage" singleserver -C "$PWD/ops/agustos-test" \
  buildkitd.toml test-server-queue.yml install-remote.sh |
  ssh agustos-test 'set -eu
    test "$(hostname)" = agustos-test || { echo "Wrong host" >&2; exit 1; }
    stage=$(mktemp -d)
    trap '\''rm -rf -- "$stage"'\'' EXIT
    cd "$stage"
    tar -xf -
    bash install-remote.sh'
