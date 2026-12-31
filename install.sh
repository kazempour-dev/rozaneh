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

# The public keys of Sigstore, as in internal/release/trusted_root.json. Its own
# server refuses some countries, Iran among them.
trusted_root='{"mediaType":"application/vnd.dev.sigstore.trustedroot+json;version=0.1","tlogs":[{"baseUrl":"https://rekor.sigstore.dev","hashAlgorithm":"SHA2_256","publicKey":{"rawBytes":"MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAE2G2Y+2tabdTV5BcGiBIx0a9fAFwrkBbmLSGtks4L3qX6yYY0zufBnhC8Ur/iy55GhWP/9A/bY2LhC30M9+RYtw==","keyDetails":"PKIX_ECDSA_P256_SHA_256","validFor":{"start":"2021-01-12T11:53:27Z"}},"logId":{"keyId":"wNI9atQGlz+VWfO6LRygH4QUfY/8W4RFwiT5i5WRgB0="}},{"baseUrl":"https://log2025-1.rekor.sigstore.dev","hashAlgorithm":"SHA2_256","publicKey":{"rawBytes":"MCowBQYDK2VwAyEAt8rlp1knGwjfbcXAYPYAkn0XiLz1x8O4t0YkEhie244=","keyDetails":"PKIX_ED25519","validFor":{"start":"2025-09-23T00:00:00Z"}},"logId":{"keyId":"zxGZFVvd0FEmjR8WrFwMdcAJ9vtaY/QXf44Y1wUeP6A="}}],"certificateAuthorities":[{"subject":{"organization":"sigstore.dev","commonName":"sigstore"},"uri":"https://fulcio.sigstore.dev","certChain":{"certificates":[{"rawBytes":"MIIB+DCCAX6gAwIBAgITNVkDZoCiofPDsy7dfm6geLbuhzAKBggqhkjOPQQDAzAqMRUwEwYDVQQKEwxzaWdzdG9yZS5kZXYxETAPBgNVBAMTCHNpZ3N0b3JlMB4XDTIxMDMwNzAzMjAyOVoXDTMxMDIyMzAzMjAyOVowKjEVMBMGA1UEChMMc2lnc3RvcmUuZGV2MREwDwYDVQQDEwhzaWdzdG9yZTB2MBAGByqGSM49AgEGBSuBBAAiA2IABLSyA7Ii5k+pNO8ZEWY0ylemWDowOkNa3kL+GZE5Z5GWehL9/A9bRNA3RbrsZ5i0JcastaRL7Sp5fp/jD5dxqc/UdTVnlvS16an+2Yfswe/QuLolRUCrcOE2+2iA5+tzd6NmMGQwDgYDVR0PAQH/BAQDAgEGMBIGA1UdEwEB/wQIMAYBAf8CAQEwHQYDVR0OBBYEFMjFHQBBmiQpMlEk6w2uSu1KBtPsMB8GA1UdIwQYMBaAFMjFHQBBmiQpMlEk6w2uSu1KBtPsMAoGCCqGSM49BAMDA2gAMGUCMH8liWJfMui6vXXBhjDgY4MwslmN/TJxVe/83WrFomwmNf056y1X48F9c4m3a3ozXAIxAKjRay5/aj/jsKKGIkmQatjI8uupHr/+CxFvaJWmpYqNkLDGRU+9orzh5hI2RrcuaQ=="}]},"validFor":{"start":"2021-03-07T03:20:29Z","end":"2022-12-31T23:59:59.999Z"}},{"subject":{"organization":"sigstore.dev","commonName":"sigstore"},"uri":"https://fulcio.sigstore.dev","certChain":{"certificates":[{"rawBytes":"MIICGjCCAaGgAwIBAgIUALnViVfnU0brJasmRkHrn/UnfaQwCgYIKoZIzj0EAwMwKjEVMBMGA1UEChMMc2lnc3RvcmUuZGV2MREwDwYDVQQDEwhzaWdzdG9yZTAeFw0yMjA0MTMyMDA2MTVaFw0zMTEwMDUxMzU2NThaMDcxFTATBgNVBAoTDHNpZ3N0b3JlLmRldjEeMBwGA1UEAxMVc2lnc3RvcmUtaW50ZXJtZWRpYXRlMHYwEAYHKoZIzj0CAQYFK4EEACIDYgAE8RVS/ysH+NOvuDZyPIZtilgUF9NlarYpAd9HP1vBBH1U5CV77LSS7s0ZiH4nE7Hv7ptS6LvvR/STk798LVgMzLlJ4HeIfF3tHSaexLcYpSASr1kS0N/RgBJz/9jWCiXno3sweTAOBgNVHQ8BAf8EBAMCAQYwEwYDVR0lBAwwCgYIKwYBBQUHAwMwEgYDVR0TAQH/BAgwBgEB/wIBADAdBgNVHQ4EFgQU39Ppz1YkEZb5qNjpKFWixi4YZD8wHwYDVR0jBBgwFoAUWMAeX5FFpWapesyQoZMi0CrFxfowCgYIKoZIzj0EAwMDZwAwZAIwPCsQK4DYiZYDPIaDi5HFKnfxXx6ASSVmERfsynYBiX2X6SJRnZU84/9DZdnFvvxmAjBOt6QpBlc4J/0DxvkTCqpclvziL6BCCPnjdlIB3Pu3BxsPmygUY7Ii2zbdCdliiow="},{"rawBytes":"MIIB9zCCAXygAwIBAgIUALZNAPFdxHPwjeDloDwyYChAO/4wCgYIKoZIzj0EAwMwKjEVMBMGA1UEChMMc2lnc3RvcmUuZGV2MREwDwYDVQQDEwhzaWdzdG9yZTAeFw0yMTEwMDcxMzU2NTlaFw0zMTEwMDUxMzU2NThaMCoxFTATBgNVBAoTDHNpZ3N0b3JlLmRldjERMA8GA1UEAxMIc2lnc3RvcmUwdjAQBgcqhkjOPQIBBgUrgQQAIgNiAAT7XeFT4rb3PQGwS4IajtLk3/OlnpgangaBclYpsYBr5i+4ynB07ceb3LP0OIOZdxexX69c5iVuyJRQ+Hz05yi+UF3uBWAlHpiS5sh0+H2GHE7SXrk1EC5m1Tr19L9gg92jYzBhMA4GA1UdDwEB/wQEAwIBBjAPBgNVHRMBAf8EBTADAQH/MB0GA1UdDgQWBBRYwB5fkUWlZql6zJChkyLQKsXF+jAfBgNVHSMEGDAWgBRYwB5fkUWlZql6zJChkyLQKsXF+jAKBggqhkjOPQQDAwNpADBmAjEAj1nHeXZp+13NWBNa+EDsDP8G1WWg1tCMWP/WHPqpaVo0jhsweNFZgSs0eE7wYI4qAjEA2WB9ot98sIkoF3vZYdd3/VtWB5b9TNMea7Ix/stJ5TfcLLeABLE4BNJOsQ4vnBHJ"}]},"validFor":{"start":"2022-04-13T20:06:15Z"}}],"ctlogs":[{"baseUrl":"https://ctfe.sigstore.dev/test","hashAlgorithm":"SHA2_256","publicKey":{"rawBytes":"MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAEbfwR+RJudXscgRBRpKX1XFDy3PyudDxz/SfnRi1fT8ekpfBd2O1uoz7jr3Z8nKzxA69EUQ+eFCFI3zeubPWU7w==","keyDetails":"PKIX_ECDSA_P256_SHA_256","validFor":{"start":"2021-03-14T00:00:00Z","end":"2022-10-31T23:59:59.999Z"}},"logId":{"keyId":"CGCS8ChS/2hF0dFrJ4ScRWcYrBY9wzjSbea8IgY2b3I="}},{"baseUrl":"https://ctfe.sigstore.dev/2022","hashAlgorithm":"SHA2_256","publicKey":{"rawBytes":"MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAEiPSlFi0CmFTfEjCUqF9HuCEcYXNKAaYalIJmBZ8yyezPjTqhxrKBpMnaocVtLJBI1eM3uXnQzQGAJdJ4gs9Fyw==","keyDetails":"PKIX_ECDSA_P256_SHA_256","validFor":{"start":"2022-10-20T00:00:00Z"}},"logId":{"keyId":"3T0wasbHETJjGR4cmWc3AqJKXrjePK3/h4pygC8p7o4="}}],"timestampAuthorities":[{"subject":{"organization":"sigstore.dev","commonName":"sigstore-tsa-selfsigned"},"uri":"https://timestamp.sigstore.dev/api/v1/timestamp","certChain":{"certificates":[{"rawBytes":"MIICEDCCAZagAwIBAgIUOhNULwyQYe68wUMvy4qOiyojiwwwCgYIKoZIzj0EAwMwOTEVMBMGA1UEChMMc2lnc3RvcmUuZGV2MSAwHgYDVQQDExdzaWdzdG9yZS10c2Etc2VsZnNpZ25lZDAeFw0yNTA0MDgwNjU5NDNaFw0zNTA0MDYwNjU5NDNaMC4xFTATBgNVBAoTDHNpZ3N0b3JlLmRldjEVMBMGA1UEAxMMc2lnc3RvcmUtdHNhMHYwEAYHKoZIzj0CAQYFK4EEACIDYgAE4ra2Z8hKNig2T9kFjCAToGG30jky+WQv3BzL+mKvh1SKNR/UwuwsfNCg4sryoYAd8E6isovVA3M4aoNdm9QDi50Z8nTEyvqgfDPtTIwXItfiW/AFf1V7uwkbkAoj0xxco2owaDAOBgNVHQ8BAf8EBAMCB4AwHQYDVR0OBBYEFIn9eUOHz9BlRsMCRscsc1t9tOsDMB8GA1UdIwQYMBaAFJjsAe9/u1H/1JUeb4qImFMHic6/MBYGA1UdJQEB/wQMMAoGCCsGAQUFBwMIMAoGCCqGSM49BAMDA2gAMGUCMDtpsV/6KaO0qyF/UMsX2aSUXKQFdoGTptQGc0ftq1csulHPGG6dsmyMNd3JB+G3EQIxAOajvBcjpJmKb4Nv+2Taoj8Uc5+b6ih6FXCCKraSqupe07zqswMcXJTe1cExvHvvlw=="},{"rawBytes":"MIIB9zCCAXygAwIBAgIUV7f0GLDOoEzIh8LXSW80OJiUp14wCgYIKoZIzj0EAwMwOTEVMBMGA1UEChMMc2lnc3RvcmUuZGV2MSAwHgYDVQQDExdzaWdzdG9yZS10c2Etc2VsZnNpZ25lZDAeFw0yNTA0MDgwNjU5NDNaFw0zNTA0MDYwNjU5NDNaMDkxFTATBgNVBAoTDHNpZ3N0b3JlLmRldjEgMB4GA1UEAxMXc2lnc3RvcmUtdHNhLXNlbGZzaWduZWQwdjAQBgcqhkjOPQIBBgUrgQQAIgNiAAQUQNtfRT/ou3YATa6wB/kKTe70cfJwyRIBovMnt8RcJph/COE82uyS6FmppLLL1VBPGcPfpQPYJNXzWwi8icwhKQ6W/Qe2h3oebBb2FHpwNJDqo+TMaC/tdfkv/ElJB72jRTBDMA4GA1UdDwEB/wQEAwIBBjASBgNVHRMBAf8ECDAGAQH/AgEAMB0GA1UdDgQWBBSY7AHvf7tR/9SVHm+KiJhTB4nOvzAKBggqhkjOPQQDAwNpADBmAjEAwGEGrfGZR1cen1R8/DTVMI943LssZmJRtDp/i7SfGHmGRP6gRbuj9vOK3b67Z0QQAjEAuT2H673LQEaHTcyQSZrkp4mX7WwkmF+sVbkYY5mXN+RMH13KUEHHOqASaemYWK/E"}]},"validFor":{"start":"2025-07-04T00:00:00Z"}}]}'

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
	echo "${cosign_sum[$3]}  $1/cosign" | sha256sum --check --quiet || return 1
	chmod 700 "$1/cosign" || return 1
	printf '%s\n' "$trusted_root" >"$1/trusted_root.json" || return 1
	# Only a release that is signed with newer keys needs the server of Sigstore.
	run_cosign "$1" "$2" --trusted-root "$1/trusted_root.json" || run_cosign "$1" "$2"
}

run_cosign() {
	HOME=$1 "$1/cosign" verify-blob --bundle "$1/bundle.json" "${@:3}" \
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
		{ fetch "$base/SHA256SUMS.sigstore.json" "$folder/bundle.json" && fetch "$cosign_url$arch" "$folder/cosign"; } ||
			fail "این سرور نتوانست فایل‌های لازم برای بررسی امضا را از GitHub بگیرد. چیزی نصب نشد. دوباره امتحان کنید یا بستهٔ آفلاین را به کار ببرید." \
				"This server could not get the files for checking the signature from GitHub. Nothing was installed. Try again, or use the offline bundle."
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
