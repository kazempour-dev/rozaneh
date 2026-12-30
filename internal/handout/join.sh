#!/usr/bin/env bash
# Joins this server to a server abroad. Everything comes from that server.
set -euo pipefail

say() { printf '%s\n%s\n' "$1" "$2"; }

main() {
	if [[ $# -lt 1 ]]; then
		say "کد نیست. همهٔ دستور را از پنل کپی کنید." "The code is missing. Copy the whole command from the panel." >&2
		exit 1
	fi
	if [[ $EUID -ne 0 ]]; then
		say "این کار به دسترسی root نیاز دارد. sudo را پیش از bash بگذارید." "This needs root. Put sudo before bash." >&2
		exit 1
	fi
	local arch folder
	case "$(uname -m)" in
	x86_64) arch=amd64 ;;
	aarch64) arch=arm64 ;;
	*)
		say "این پردازنده پشتیبانی نمی‌شود: $(uname -m)" "This processor is not supported: $(uname -m)" >&2
		exit 1
		;;
	esac
	folder="$(mktemp -d)"
	# shellcheck disable=SC2064 # The folder is known now and does not change.
	trap "rm -rf '$folder'" EXIT
	cat >"$folder/invitation.json" <<<'{{.Invitation}}'
	# Without a public certificate, the panel sends its own one here.
	local certificate='{{.Certificate}}' trust=()
	if [[ -n $certificate ]]; then
		printf '%s\n' "$certificate" >"$folder/ca.pem"
		trust=(--cacert "$folder/ca.pem")
	fi
	say "در حال دریافت برنامه از سرور خارج..." "Downloading the program from the server abroad..."
	curl -fsSL --retry 3 "${trust[@]}" -o "$folder/archive.tar.gz" "{{.Base}}/files/$arch"
	tar -xzf "$folder/archive.tar.gz" -C "$folder" --strip-components=1 --no-same-owner
	"$folder/rozaneh" join --invitation "$folder/invitation.json" --code "$@"
}

main "$@"
