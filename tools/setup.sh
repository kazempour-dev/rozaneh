#!/usr/bin/env bash
# Puts all development tools into .tools, at pinned versions. Nothing is
# installed on the system. Source .tools/env.sh to use them by hand.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
tools=$root/.tools
mkdir -p "$tools/dl" "$tools/bin"

get() { # name url sha256
	local file=$tools/dl/$1
	if ! echo "$3  $file" | sha256sum --check --quiet 2>/dev/null; then
		curl -fsSL -o "$file" "$2"
		echo "$3  $file" | sha256sum --check --quiet
	fi
}

cat >"$tools/env.sh" <<EOF
R=$tools
export GOROOT=\$R/go GOPATH=\$R/gopath GOCACHE=\$R/gocache GOTOOLCHAIN=local GOFLAGS=-modcacherw GOTELEMETRY=off
export npm_config_cache=\$R/npm PLAYWRIGHT_BROWSERS_PATH=\$R/browsers GOLANGCI_LINT_CACHE=\$R/lintcache XDG_CACHE_HOME=\$R/cache XDG_CONFIG_HOME=\$R/config
export PATH=\$R/go/bin:\$R/node/bin:\$R/gopath/bin:\$R/bin:\$PATH
EOF
# shellcheck disable=SC1091 # The file was written just now.
. "$tools/env.sh"

go=go1.27.5.linux-amd64.tar.gz
get "$go" "https://go.dev/dl/$go" 174b28eaedab04ef98bf14ee72d24122d14f66fcde618c76028b61d9f88fff91
[[ $("$tools/go/bin/go" env GOVERSION 2>/dev/null) == go1.27.5 ]] || {
	rm -rf "$tools/go"
	tar -xzf "$tools/dl/$go" -C "$tools"
}
node="node-v26.15.1-linux-x64"
get "$node.tar.xz" "https://nodejs.org/dist/v26.15.1/$node.tar.xz" 382e7f8a496c242fcfa2063d23d7904cb5b0629a6cb059e26548f047511e41ae
[[ $("$tools/node/bin/node" --version 2>/dev/null) == v26.15.1 ]] || {
	rm -rf "$tools/node"
	tar -xJf "$tools/dl/$node.tar.xz" -C "$tools"
	mv "$tools/$node" "$tools/node"
}
get shellcheck.tar.xz https://github.com/koalaman/shellcheck/releases/download/v0.12.0/shellcheck-v0.12.0.linux.x86_64.tar.xz 28827970d4166f58329182a0593f506ea54b40e34f18414ff43392baff9dc754
tar -xJf "$tools/dl/shellcheck.tar.xz" -C "$tools/bin" --strip-components=1 shellcheck-v0.12.0/shellcheck

go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0
go install github.com/zricethezav/gitleaks/v8@v8.30.1
go install golang.org/x/vuln/cmd/govulncheck@v1.11.0

if [[ -f $root/web/package-lock.json ]]; then
	(cd "$root/web" && npm ci --no-audit --no-fund && npx playwright install chromium)
fi
