#!/usr/bin/env bash
# Collects the packages of this distribution for an offline bundle. Run it as
# root in a clean, minimal system of the target release:
#
#   tools/packages.sh OUT      fills OUT/<codename>/*.deb
set -euo pipefail

# shellcheck disable=SC1091
. /etc/os-release
out=${1:?output folder missing}/$VERSION_CODENAME
[[ ! -d $out ]] || exit 0
export DEBIAN_FRONTEND=noninteractive
cache=$(mktemp -d)
chmod 755 "$cache"
trap 'rm -rf "$cache"' EXIT
mkdir -p "$cache/partial"
apt-get update -qq
apt-get install -qqy --no-install-recommends --download-only -o "Dir::Cache::archives=$cache" -o APT::Sandbox::User=root nftables openvpn ocserv >/dev/null
mkdir -p "$out.new"
cp "$cache"/*.deb "$out.new/"
mv "$out.new" "$out"
