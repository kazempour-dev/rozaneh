#!/usr/bin/env bash
# Builds the root filesystems of the test bench: one clean server for every
# target system, and one with client tools. Run it as root in a disposable
# machine; the results are kept in $1. More arguments build only the named ones.
set -euo pipefail

out=${1:?output folder missing}
wanted=" ${*:2} "
mkdir -p "$out"
export DEBIAN_FRONTEND=noninteractive
if ! command -v mmdebstrap >/dev/null || ! command -v systemd-nspawn >/dev/null; then
  apt-get update -qq
  apt-get install -qqy mmdebstrap systemd-container nftables iproute2 ubuntu-keyring debian-archive-keyring zstd >/dev/null
fi

# What a typical fresh VPS image offers, and nothing that Rozaneh needs on top.
server=apt,systemd-sysv,dbus,iproute2,curl,ca-certificates,sudo,udev,kmod,procps,tar,gzip,passwd,login
tools=$server,openconnect,openvpn,unbound,dnsutils,python3,nftables,openssl,iputils-ping,tcpdump,wireguard-tools

build() {
  local name=$1 suite=$2 packages=$3 mirror components keyring
  [[ ! -f $out/$name.tar.zst ]] || return 0
  [[ -z ${wanted// /} || $wanted == *" $name "* ]] || return 0
  case $suite in
    bookworm)
      mirror=http://deb.debian.org/debian components=main
      keyring=/usr/share/keyrings/debian-archive-keyring.gpg ;;
    *)
      mirror=http://archive.ubuntu.com/ubuntu components=main,universe
      [[ $(dpkg --print-architecture) == amd64 ]] || mirror=http://ports.ubuntu.com/ubuntu-ports
      keyring=/usr/share/keyrings/ubuntu-archive-keyring.gpg ;;
  esac
  mmdebstrap --quiet --variant=minbase --components="$components" --keyring="$keyring" \
    --include="$packages" "$suite" "$out/$name.part.tar.zst" "$mirror"
  mv "$out/$name.part.tar.zst" "$out/$name.tar.zst"
}

build jammy jammy "$server"
build noble noble "$server"
build resolute resolute "$server"
build bookworm bookworm "$server"
build tools noble "$tools"
ls -la "$out"
