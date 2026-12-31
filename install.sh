#!/usr/bin/env bash
# Installs Rozaneh on Ubuntu 22.04, 24.04 or 26.04, or Debian 12.
#
#   bash <(curl -fsSL https://raw.githubusercontent.com/kazempour-dev/rozaneh/main/install.sh)
#
# Inside an unpacked offline bundle, the same script installs without internet.
# Options of its own: --version X, --mirror URL with --mirror-key FILE.
# All other options go to "rozaneh install"; see "rozaneh install -help".
set -euo pipefail

repository=kazempour-dev/rozaneh
cosign_url=https://github.com/sigstore/cosign/releases/download/v3.1.7/cosign-linux-
declare -A cosign_sum=(
	[amd64]=51c91de4d1a42872db0067b48518175e8cb08f6c1d53c21bdc8cb1c552f53afe
	[arm64]=c84ae4e7cf6e53144927a255cc74f160d737d916332d2e78eec681ec33b90977
)

say() { printf '%s\n%s\n' "$1" "$2"; }
fail() {
	say "$1" "$2" >&2
	exit 1
}
fetch() { curl -fsSL --retry 3 --proto '=https,http' -o "$2" "$1"; }

need_root() {
	[[ $EUID -eq 0 ]] || fail "این دستور به دسترسی root نیاز دارد. اول sudo -i را اجرا کنید." \
		"This needs root. Run sudo -i first."
}

# In the two checks, every step ends the check itself: bash ignores "set -e" inside a
# function whose result is tested.

# check_signature FOLDER VERSION ARCH: SHA256SUMS must come from the release workflow of the project.
check_signature() {
	fetch "$base/SHA256SUMS.sigstore.json" "$1/bundle.json" || return 1
	fetch "$cosign_url$3" "$1/cosign" || return 1
	echo "${cosign_sum[$3]}  $1/cosign" | sha256sum --check --quiet || return 1
	chmod 700 "$1/cosign" || return 1
	HOME=$1 "$1/cosign" verify-blob --bundle "$1/bundle.json" \
		--certificate-identity "https://github.com/$repository/.github/workflows/release.yml@refs/tags/v$2" \
		--certificate-oidc-issuer https://token.actions.githubusercontent.com \
		"$1/SHA256SUMS" >/dev/null 2>&1
}

# check_mirror FOLDER KEY: an own mirror signs with its own key.
check_mirror() {
	fetch "$base/SHA256SUMS.sig" "$1/sums.sig" || return 1
	base64 -d "$1/sums.sig" >"$1/sums.der" || return 1
	openssl dgst -sha256 -verify "$2" -signature "$1/sums.der" "$1/SHA256SUMS" >/dev/null
}

main() {
	need_root
	local here version="" mirror="" key="" arch options=()
	here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
	if [[ -f $here/manifest.json && -x $here/rozaneh ]]; then
		exec "$here/rozaneh" install "$@"
	fi
	while [[ $# -gt 0 ]]; do
		case $1 in
		--version) version=${2:?} && shift 2 ;;
		--mirror) mirror=${2:?} && shift 2 ;;
		--mirror-key) key=$(realpath "${2:?}") && shift 2 ;;
		*) options+=("$1") && shift ;;
		esac
	done
	case "$(uname -m)" in
	x86_64) arch=amd64 ;;
	aarch64) arch=arm64 ;;
	*) fail "این پردازنده پشتیبانی نمی‌شود: $(uname -m)" "This processor is not supported: $(uname -m)" ;;
	esac

	folder="$(mktemp -d)"
	trap 'rm -rf "$folder"' EXIT
	if [[ -z $version ]]; then
		fetch "${mirror:-https://raw.githubusercontent.com/$repository/main}/VERSION" "$folder/VERSION"
		version=$(tr -d '[:space:]' <"$folder/VERSION")
	fi
	[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[a-z0-9.]+)?$ ]] || fail "شمارهٔ نسخه درست نیست." "The version number is not valid."
	base=https://github.com/$repository/releases/download/v$version
	if [[ -n $mirror ]]; then
		base=$mirror/v$version
		options+=(--mirror "$mirror" --mirror-key "$key")
	fi

	say "در حال دریافت نسخهٔ $version و بررسی امضای آن..." "Downloading version $version and checking its signature..."
	local archive=rozaneh-$version-linux-$arch.tar.gz
	fetch "$base/SHA256SUMS" "$folder/SHA256SUMS"
	if [[ -n $mirror ]]; then
		check_mirror "$folder" "$key" || fail "امضای این نسخه درست نیست. چیزی نصب نشد." "The signature is not valid. Nothing was installed."
	else
		check_signature "$folder" "$version" "$arch" || fail "امضای این نسخه درست نیست. چیزی نصب نشد." "The signature is not valid. Nothing was installed."
	fi
	fetch "$base/$archive" "$folder/$archive"
	(cd "$folder" && grep -F "  $archive" SHA256SUMS | sha256sum --check --quiet) ||
		fail "بستهٔ دریافت‌شده خراب است. چیزی نصب نشد." "The download is damaged. Nothing was installed."
	mkdir "$folder/release"
	tar -xzf "$folder/$archive" -C "$folder/release" --strip-components=1 --no-same-owner
	"$folder/release/rozaneh" install "${options[@]}"
}

main "$@"
