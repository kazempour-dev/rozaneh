#!/usr/bin/env bash
# Collects the packages of this distribution for an offline bundle. Run it as
# root in a clean, minimal system of the target release:
#
#   tools/packages.sh OUT      fills OUT/<codename> with a package source for apt
#
# Every dependency is included, down to the C library. A server may be older or
# smaller than the system that this runs on, and apt takes only what it needs.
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
# With an empty list of installed packages, apt gets all of them.
: >"$cache/status"
apt-get install -qqy --no-install-recommends --download-only -o "Dir::State::status=$cache/status" \
  -o "Dir::Cache::archives=$cache" -o APT::Sandbox::User=root nftables openvpn ocserv >/dev/null
rm -rf "$out.new"
mkdir -p "$out.new"
for file in "$cache"/*.deb; do
  # The name holds the epoch as %3a, which apt would read as a colon.
  name=${file##*/}
  name=${name//%3a/.}
  cp "$file" "$out.new/$name"
  dpkg-deb --field "$file"
  printf 'Filename: ./%s\nSize: %s\nSHA256: %s\n\n' "$name" "$(stat -c %s "$file")" "$(sha256sum "$file" | cut -d' ' -f1)"
done >"$out.new/Packages"
mv "$out.new" "$out"
