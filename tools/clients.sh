#!/usr/bin/env bash
# Collects the client programs that the tests use, at pinned versions.
set -euo pipefail

out=${1:?output folder missing}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

get() { # url sha256 file
	curl -fsSL -o "$3" "$1"
	echo "$2  $3" | sha256sum --check --quiet
}

if [[ ! -x $out/sing-box ]]; then
	get https://github.com/SagerNet/sing-box/releases/download/v1.14.12/sing-box-1.14.12-linux-amd64.tar.gz \
		46c37c49897680f296d2af2b142ddc02fce6f9db139ffbf51b61389f6c22be2a "$work/sb.tgz"
	tar -xzf "$work/sb.tgz" -C "$work" --strip-components=1
	mv "$work/sing-box" "$out/"
fi
if [[ ! -x $out/mihomo ]]; then
	get https://github.com/MetaCubeX/mihomo/releases/download/v1.19.36/mihomo-linux-amd64-v1.19.36.gz \
		05b3d60ccfd828ce62f5b70e1e24f15b8e4cda312e4795d82775ed3ce0c0ffcf "$work/mihomo.gz"
	gunzip -c "$work/mihomo.gz" >"$out/mihomo"
	chmod +x "$out/mihomo"
fi
if [[ ! -x $out/pebble ]]; then
	CGO_ENABLED=0 GOBIN=$work go install github.com/letsencrypt/pebble/v2/cmd/pebble@v2.10.3
	mv "$work/pebble" "$out/"
fi
if [[ ! -x $out/slipnet ]]; then
	# SlipNet's own command-line client, built from its source.
	git -C "$work" init -q slipnet
	git -C "$work/slipnet" fetch -q --depth 1 https://github.com/anonvector/SlipNet 2ed00fd0072ad0b558e30ec6b5e8b30948f98894
	git -C "$work/slipnet" checkout -q FETCH_HEAD
	(cd "$work/slipnet/cli" && CGO_ENABLED=0 go build -trimpath -o "$out/slipnet" .)
fi
