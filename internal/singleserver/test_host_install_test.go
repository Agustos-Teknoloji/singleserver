package singleserver

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Exercise the remote script against a disposable filesystem and fake
// Docker and systemd commands. No daemon or SSH connection is needed.
func TestTestHostReinstall(t *testing.T) {
	if _, err := exec.LookPath("flock"); err != nil {
		t.Skip("requires Linux flock")
	}
	dir := t.TempDir()
	data, err := os.ReadFile("../../ops/agustos-test/install-remote.sh")
	if err != nil {
		t.Fatal(err)
	}
	script := strings.NewReplacer("/etc/singleserver/", "./etc/", "/usr/local/bin/singleserver", "./installed", "/proc/", "./proc/", "export HOME=/root", "export HOME=$PWD").Replace(string(data))
	const fake = `
hostname() { echo agustos-test; }
df() { echo 25000M; }
docker() {
  case "$1 $2" in
    "buildx inspect") test -e builder ;;
    "buildx create") test ! -e builder && touch builder ;;
    "buildx stop"|"exec buildx_buildkit_agustos-test0") return 0 ;;
    "inspect -f") echo "2952790016 3 host" ;;
    *) exit 2 ;;
  esac
}
systemctl() {
  case "$1" in
    show) echo 42 ;;
    restart) cp installed proc/42/exe; echo restart >> restarts ;;
    is-active) test -f proc/42/exe ;;
    *) exit 2 ;;
  esac
}
`
	cmd := exec.Command("bash", "-ec", `
mkdir -p proc/42 etc
printf '#!/bin/sh\necho old\n' >installed
printf '#!/bin/sh\necho new\n' >singleserver
touch test-server-queue.yml
bash remote
bash remote
grep -q old installed.before-memory
mv installed.before-memory installed
bash remote
grep -q old installed.before-memory
cmp installed singleserver
test "$(wc -l < restarts)" -eq 2
`)
	cmd.Dir = dir
	if err := os.WriteFile(filepath.Join(dir, "remote"), []byte(fake+script), 0600); err != nil {
		t.Fatal(err)
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}
