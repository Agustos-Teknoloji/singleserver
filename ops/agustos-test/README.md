# Test server memory limits

Use this only on agustos-test, between deployments. The installer replaces
the Single Server binary and restarts its webhook daemon. It leaves all app
containers running. Check that the deploy queue is idle before the restart.
The new builder has its own cache. Allow 24 GiB free for its 14 GB cache
target, temporary layers and the host. The first command discards unused
build cache on the default builder. Skip it if 24 GiB is already free.

Run from the reviewed Single Server checkout on the Mac.

```sh
ssh agustos-test 'test "$(hostname)" = agustos-test && docker buildx prune --builder default --all --force && df -h /var/lib/docker'
mise x go@1.26.11 -- bash ops/agustos-test/install.sh
```

The next automatic deploy of each app picks up its runtime settings.
Use the next distinct revision for each app so Kamal creates a new container.
The first cold build may take longer than the 45 minute deploy timeout.
A failed capacity check or build leaves the current container serving.
Check during a build and again after handover.

```sh
ssh agustos-test 'free -m; docker stats --no-stream --format "{{.Name}} {{.MemUsage}}"'
ssh agustos-test 'docker inspect -f "{{.Name}} {{.HostConfig.Memory}} {{.HostConfig.MemoryReservation}}" $(docker ps -q --filter name=-test-web-); docker top $(docker ps -qf name=iesdesk-test-web) -eo pid,ppid,comm'
```

Expect a 3584 MiB builder during builds, five IESDesk Ruby processes
after handover, and hard/soft limits of 1152/704 MiB for IESDesk and
768/448 MiB for Pataraz. Check the kernel journal for further OOMs.
The one test queue worker handles all queues in order. Long jobs can delay
other work. A Docker reservation is a soft target.

To revert while idle, restore the previous daemon. Leave the queue file
in place until all containers that use it have been replaced. The next
deploys use the original settings. The dedicated builder stays stopped.

```sh
ssh agustos-test 'test "$(hostname)" = agustos-test && mv /usr/local/bin/singleserver.before-memory /usr/local/bin/singleserver && systemctl restart singleserver'
```

## Repeat installation

Run the installer again after an interruption or rollback. It checks the
existing builder's memory, CPU, network and parallelism before reuse. The
24 GiB check applies only when creating a builder. Leave the default cache
alone on repeat runs. The installer preserves the original backup until
rollback consumes it. It skips the restart when the installed and running
binaries both match. Each SSH transfer uses a temporary directory with
an exit trap.

## Compiler settings

Single Server gives Kamal a temporary Dockerfile for the two test apps.
It adds stage-specific ARG defaults for one Bundler job and, in each
IESDesk Rust stage, one Cargo job and one release codegen unit. Both
IESDesk release profiles already specify one codegen unit. Keep their fat
LTO setting because the proof build ID depends on the binary bytes.
Keep job flags out of the build
commands because explicit command-line flags can override these defaults.
IESDesk 1.5.92 and later take a ready-built engine package and compile no
Rust, so their Dockerfile has no Rust stage. The deploy then adds the Bundler
default only. A Dockerfile that compiles Rust without both stages still stops.

The largest individual compiler RSS observed was 2095 MiB. That leaves
1489 MiB of the 3584 MiB cap for BuildKit, Cargo, cache and other usage at
that instant. This is an estimate. Check the first cold build for cgroup
OOMs and record its peak before changing the cap.

On 27 Dec 2026, the builder cap was raised from 2816 MiB to 3584 MiB after
the iesdesk 1.5.79 engine build needed about 2.83 GB. `agustos-test` already
runs the 3584 MiB builder.
