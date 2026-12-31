#!/usr/bin/env bash
# Installs a finished release on clean systems, exactly as its files are. Run
# it as root on a disposable machine with internet:
#
#   bench/release.sh ASSETS VERSION [system...]
#
# ASSETS holds the files of the release. Inside the test systems, a small
# stand-in for curl answers the addresses of this repository from that folder,
# so that the release can be tested before anybody can download it. The
# signature check is the real one.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
assets=$(realpath "${1:?folder of the release missing}") version=${2:?version missing}
shift 2
[[ $# -gt 0 ]] || set -- jammy noble resolute bookworm
work=${WORK:-/var/bench-release}
arch=$(dpkg --print-architecture)
mkdir -p "$work"
"$root/bench/rootfs.sh" "$work/rootfs" "$@" >/dev/null

stop() { machinectl terminate release-test 2>/dev/null || true; while machinectl status release-test >/dev/null 2>&1; do sleep 0.3; done; }
inside() { systemd-run --quiet --wait --pipe --machine=release-test /bin/bash -euo pipefail -c "$1"; }

# start SYSTEM NETWORK: a fresh system, with or without a way to the internet.
start() {
  stop
  rm -rf "${work:?}/root"
  mkdir -p "$work/root"
  tar --zstd -xf "$work/rootfs/$1.tar.zst" -C "$work/root"
  rm -f "$work/root/etc/resolv.conf"
  echo "nameserver 1.1.1.1" >"$work/root/etc/resolv.conf"
  cat >"$work/root/usr/local/bin/curl" <<'EOF'
#!/bin/bash
real=/usr/bin/curl url=${*: -1} out=""
case $url in
https://github.com/kazempour-dev/rozaneh/releases/download/v*) file=/assets/${url##*/} ;;
https://raw.githubusercontent.com/kazempour-dev/rozaneh/main/*) file=/repository/${url##*/} ;;
*/cosign-linux-*) [[ -f /tmp/cosign ]] || exec $real "$@"; file=/tmp/cosign ;;
*) exec $real "$@" ;;
esac
while [[ $# -gt 0 ]]; do [[ $1 != -o ]] || out=$2; shift; done
cat "$file" >"${out:-/dev/stdout}"
EOF
  chmod 755 "$work/root/usr/local/bin/curl"
  systemd-run --quiet --collect --unit=release-test --property=Delegate=yes --property='DeviceAllow=/dev/net/tun rw' \
    systemd-nspawn --quiet --boot --machine=release-test --directory="$work/root" --network-veth --capability=CAP_NET_ADMIN \
    --bind=/dev/net/tun --bind-ro="$assets:/assets" --bind-ro="$root:/repository" --resolv-conf=off --timezone=off
  until inside 'systemctl is-system-running --wait >/dev/null || true' 2>/dev/null; do sleep 0.5; done
  ip addr replace 10.77.0.1/24 dev ve-release-test 2>/dev/null || ip addr replace 10.77.0.1/24 dev "$(ip -br link | grep -o '^ve-release[^@ ]*')"
  ip link set "$(ip -br link | grep -o '^ve-release[^@ ]*')" up
  inside 'ip link set host0 up; ip addr replace 10.77.0.2/24 dev host0; ip route replace default via 10.77.0.1'
  while iptables -D FORWARD -s 10.77.0.0/24 -j DROP 2>/dev/null; do :; done
  iptables -t nat -D POSTROUTING -s 10.77.0.0/24 -j MASQUERADE 2>/dev/null || true
  iptables -D FORWARD -s 10.77.0.0/24 -j ACCEPT 2>/dev/null || true
  iptables -D FORWARD -d 10.77.0.0/24 -j ACCEPT 2>/dev/null || true
  if [[ $2 == offline ]]; then
    iptables -I FORWARD -s 10.77.0.0/24 -j DROP
    return
  fi
  sysctl -qw net.ipv4.ip_forward=1
  iptables -t nat -A POSTROUTING -s 10.77.0.0/24 -j MASQUERADE
  iptables -I FORWARD -s 10.77.0.0/24 -j ACCEPT
  iptables -I FORWARD -d 10.77.0.0/24 -j ACCEPT
}

# check OUTPUT: the panel must let the administrator in, and the program must report its version.
check() {
  local url password
  url=$(grep -oE 'https://[^ ]+' <<<"$1" | head -1)
  password=$(grep -oP 'Password: *\K\S+' <<<"$1" | head -1)
  username=$(grep -oP 'Username: *\K\S+' <<<"$1" | head -1)
  inside "cd /tmp; real=/usr/bin/curl
    body() { printf '{\"username\":\"%s\",\"password\":\"%s\"}' '$username' '$password'; }
    \$real -fsSk -c jar -H 'X-Requested-With: test' -H 'Content-Type: application/json' -d \"\$(body)\" ${url}api/session | grep -q '\"signedIn\":true'
    \$real -fsSk -b jar ${url} | grep -q '<div id=\"root\">'
    rozaneh version | grep -qF '$version'"
}

result() { printf '%-9s %-6s %s\n' "$system" "$arch" "$1"; }
seconds() { echo $(($(date +%s) - began)); }

for system; do
  start "$system" online
  began=$(date +%s)
  out=$(inside "bash <(curl -fsSL https://raw.githubusercontent.com/kazempour-dev/rozaneh/main/install.sh) --version $version --address 10.77.0.2")
  took=$(seconds)
  check "$out"
  result "installed from the release with a checked signature in $took s, the panel lets the administrator in"
  inside 'rozaneh uninstall --yes >/dev/null; [[ ! -e /usr/local/bin/rozaneh && ! -e /opt/rozaneh ]]'
  result "uninstalled"
  # A copy with one changed line must be refused.
  inside "mkdir /tmp/bad; cp /assets/SHA256SUMS* /tmp/bad/; echo x >>/tmp/bad/SHA256SUMS; sed -i 's#/assets/#/tmp/bad/#' /usr/local/bin/curl
    ! bash <(/usr/bin/cat /repository/install.sh) --version $version --address 10.77.0.2 >/tmp/refused 2>&1; grep -q 'The signature is not valid' /tmp/refused; ! command -v rozaneh"
  result "a release with a wrong signature was refused"
  # A false cosign that accepts everything must not get the chance to run.
  inside "printf '#!/bin/sh\ntouch /tmp/ran\n' >/tmp/cosign
    ! bash <(/usr/bin/cat /repository/install.sh) --version $version --address 10.77.0.2 >/tmp/refused 2>&1; grep -q 'The signature is not valid' /tmp/refused; [[ ! -e /tmp/ran ]]; ! command -v rozaneh"
  result "a changed cosign was refused"

  start "$system" offline
  inside '! /usr/bin/curl -fsS --max-time 4 https://github.com >/dev/null 2>&1'
  began=$(date +%s)
  out=$(inside "mkdir -p /root/r; tar -xzf /assets/rozaneh-$version-offline-linux-$arch.tar.gz -C /root/r --strip-components=1; bash /root/r/install.sh --address 10.77.0.2")
  took=$(seconds)
  check "$out"
  result "installed without internet from the offline bundle in $took s, the panel lets the administrator in"
done
stop
