#!/usr/bin/env bash
# Runs a disposable virtual machine for the test bench. It needs KVM but no root,
# and it never touches the network, firewall or services of the computer it runs on.
#
#   bench/vm.sh up   <name> <image> [memory-MB] [cpus]   boot a fresh machine
#   bench/vm.sh sh   <name> <command...>                 run a command as root in it
#   bench/vm.sh down <name>                              stop it and delete its disk
#
# Images: jammy, noble, resolute (Ubuntu 22.04, 24.04, 26.04) and bookworm (Debian 12).
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
work=$root/.bench
mkdir -p "$work/img" "$work/share"

image_url() {
  case $1 in
    jammy) echo https://cloud-images.ubuntu.com/jammy/current/jammy-server-cloudimg-amd64.img ;;
    noble) echo https://cloud-images.ubuntu.com/noble/current/noble-server-cloudimg-amd64.img ;;
    resolute) echo https://cloud-images.ubuntu.com/resolute/current/resolute-server-cloudimg-amd64.img ;;
    bookworm) echo https://cloud.debian.org/images/cloud/bookworm/latest/debian-12-genericcloud-amd64.qcow2 ;;
    *) echo "unknown image: $1" >&2; exit 2 ;;
  esac
}

ssh_vm() {
  local dir=$work/vm/$1
  shift
  ssh -F /dev/null -i "$work/key" -p "$(cat "$dir/port")" \
    -o IdentitiesOnly=yes -o IdentityAgent=none -o LogLevel=ERROR \
    -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null \
    -o ConnectTimeout=3 -o ServerAliveInterval=15 root@127.0.0.1 "$@"
}

up() {
  local name=$1 image=$2 memory=${3:-1024} cpus=${4:-2}
  local dir=$work/vm/$name base=$work/img/$image.qcow2
  [[ -f $work/key ]] || ssh-keygen -q -t ed25519 -N '' -C bench -f "$work/key"
  if [[ ! -f $base ]]; then
    curl -fsSL "$(image_url "$image")" -o "$base.part"
    mv "$base.part" "$base"
  fi
  mkdir -p "$dir/seed"
  qemu-img create -q -f qcow2 -b "$base" -F qcow2 "$dir/disk.qcow2" 40G
  python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1])' >"$dir/port"
  printf 'instance-id: %s\nlocal-hostname: %s\n' "$name" "$name" >"$dir/seed/meta-data"
  cat >"$dir/seed/user-data" <<EOF
#cloud-config
disable_root: false
ssh_authorized_keys: ["$(cat "$work/key.pub")"]
users:
  - name: root
    ssh_authorized_keys: ["$(cat "$work/key.pub")"]
mounts:
  - [share, /mnt/share, 9p, "trans=virtio,version=9p2000.L,msize=1048576,nofail", "0", "0"]
EOF
  qemu-system-x86_64 -name "$name" -machine q35,accel=kvm -cpu host -smp "$cpus" -m "$memory" \
    -drive "file=$dir/disk.qcow2,if=none,id=disk,cache=unsafe" \
    -device virtio-blk-pci,drive=disk,bootindex=0 \
    -blockdev "driver=vvfat,node-name=seed,dir=$dir/seed,label=CIDATA,read-only=on" \
    -device virtio-blk-pci,drive=seed \
    -virtfs "local,path=$work/share,mount_tag=share,security_model=none" \
    -netdev "user,id=n0,hostfwd=tcp:127.0.0.1:$(cat "$dir/port")-:22" -device virtio-net-pci,netdev=n0 \
    -device virtio-rng-pci -display none -serial "file:$dir/console.log" \
    -pidfile "$dir/pid" -daemonize
  for _ in $(seq 90); do
    if ssh_vm "$name" 'cloud-init status --wait >/dev/null 2>&1; mountpoint -q /mnt/share || mount -a; true' 2>/dev/null; then
      return 0
    fi
    sleep 1
  done
  echo "the machine $name did not start; see $dir/console.log" >&2
  exit 1
}

down() {
  local dir=$work/vm/$1
  if [[ -f $dir/pid ]]; then
    kill "$(cat "$dir/pid")" 2>/dev/null || true
  fi
  rm -rf "$dir"
}

command=${1:?command missing}
shift
case $command in
  up) up "$@" ;;
  sh) ssh_vm "$@" ;;
  down) down "$@" ;;
  *) echo "unknown command: $command" >&2; exit 2 ;;
esac
