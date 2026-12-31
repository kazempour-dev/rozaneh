#!/usr/bin/env bash
# Runs the end-to-end tests in a disposable virtual machine.
#
#   bench/run.sh [test pattern]     KEEP=1 keeps the machine and reuses it
#
# The machine is named "e2e". The results are in .bench/share/results.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root"
# shellcheck disable=SC1091 # Written by tools/setup.sh.
[[ ! -f .tools/env.sh ]] || . .tools/env.sh
share=$root/.bench/share
mirror=$share/mirror
mkdir -p "$share/clients" "$share/results" "$mirror"

tools/clients.sh "$share/clients"
CGO_ENABLED=0 go build -o "$share/world" ./bench/world
CGO_ENABLED=0 go test -c -tags e2e -o "$share/e2e.test" ./bench/e2e
cp install.sh "$share/"

if [[ -z ${KEEP:-} || ! -d .bench/vm/e2e ]]; then
	bench/vm.sh down e2e
	bench/vm.sh up e2e noble "${BENCH_MEMORY:-7000}" "${BENCH_CPUS:-4}"
fi
[[ -n ${KEEP:-} ]] || trap 'bench/vm.sh down e2e' EXIT
cp bench/rootfs.sh "$share/"
bench/vm.sh sh e2e 'bash /mnt/share/rootfs.sh /mnt/share/rootfs >/dev/null'
cp tools/packages.sh "$share/"
# The packages for offline installations come from systems with all updates, and are installed on systems without them.
# shellcheck disable=SC2016 # The variables belong to the machine.
bench/vm.sh sh e2e 'for name in jammy noble resolute bookworm; do
	mkdir -p /var/bench/base/$name
	[ -d /var/bench/base/$name/usr ] || tar --zstd -xf /mnt/share/rootfs/$name.tar.zst -C /var/bench/base/$name
	systemd-nspawn --quiet --volatile=overlay --directory=/var/bench/base/$name --bind=/mnt/share:/share --resolv-conf=replace-uplink \
		bash -c "sed -n \"s/ $name / $name-updates /p\" /etc/apt/sources.list >/etc/apt/sources.list.d/updates.list
			grep -q updates /etc/apt/sources.list.d/updates.list && bash /share/packages.sh /share/packages"
done'

# An own mirror with three versions: the present one, a newer one, and one that does not start.
[[ -f $share/mirror.key ]] || {
	openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-256 -out "$share/mirror.key"
	openssl pkey -in "$share/mirror.key" -pubout -out "$share/mirror.pub"
}
cat VERSION >"$mirror/VERSION"
for version in "$(cat VERSION)" 90.0.0 91.0.0; do
	out=$mirror/v$version
	go run ./tools/release build -version "$version" -out "$out"
	if [[ $version == 91.0.0 ]]; then
		printf '#!/bin/sh\nexit 1\n' >"$out/rozaneh-$version-amd64/rozaneh"
		go run ./tools/release pack -version "$version" -out "$out"
	fi
	if [[ $version == "$(cat VERSION)" ]]; then
		go run ./tools/release bundle -version "$version" -out "$out" -packages "$share/packages"
		mv "$out/rozaneh-$version-amd64" "$share/release.new"
		rm -rf "$share/release"
		mv "$share/release.new" "$share/release"
	fi
	rm -rf "$out/rozaneh-$version-amd64"
	go run ./tools/release sums -version "$version" -out "$out" -key "$share/mirror.key"
done

bench/vm.sh sh e2e "mkdir -p /var/bench && cd /var/bench && /mnt/share/e2e.test -test.v -test.timeout 90m -test.run '${1:-.}'"
