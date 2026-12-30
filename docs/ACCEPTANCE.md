# Acceptance for v0.1.0

Every line needs evidence: the command and its result. Everything was tested in a laboratory: nothing from inside Iran, with the real Cloudflare or with a real phone.

End-to-end tests run with `make bench` in a virtual machine with 4 processors. The run below was on commit `70206ae`,
the last one that changed the program; after it only guides and one test changed. Two things in that run went wrong, and
neither is hidden here:

- `TestOnlineEdge` failed at 30 % loss: 7 of 10 pages opened. The test also damaged the internet of the server abroad:
  11 of its 40 DNS queries were lost, although they never cross the border. Now the test damages only the way between the
  countries, still 30 % in both directions, and still wants 9 of 10 pages. Then 60 of 60 pages opened in six rounds, and
  the whole test passed.
- `TestServices` was disturbed by a second test in the same machine. It passed when it was repeated alone.

- [x] CI is green on the released commit, and all tests in section 13 pass
  - CI on `3222e09`, the commit of the tag: "ci: success" with `make check`, `make web-test` (78 passed) and `npm audit`
  - `make check` on a developer's computer: exit 0. No finding of the linters, `govulncheck` or `gitleaks`; 846 texts and 11 guides complete in both languages
  - `go test -fuzz` for 40 seconds each on the released code: `backup:FuzzParse`, `importer:FuzzRead`, `code:FuzzParsePairing`, `code:FuzzParseReply`, `release:FuzzUnpack`: all PASS
  - End-to-end tests: see the lines below
- [x] Release files install on a clean system for every target OS
  - `bench/release.sh` in the release workflow, with the signed files, on Ubuntu 22.04, Ubuntu 24.04 and Debian 12, for amd64 and arm64: installed online in 11 to 17 s and offline in 7 to 9 s; the administrator signed in; a wrong signature and a changed cosign were refused
  - The first two runs of the workflow stopped before publishing. One mistake was in the test. The other was real: the offline bundle lacked packages for servers with older libraries. It is repaired
- [x] From a clean server to a first connected test client: one command, three
      answers, one link
  - `bench/run.sh TestServices`: PASS (252.07s). It runs the install command, sends the three answers of the first page, and the first user's link connects with Xray
- [x] Every `v0.1.0` service moves data with a real client
  - `bench/run.sh TestServices`: PASS (252.07s). VLESS REALITY, VLESS XHTTP and Trojan with Xray; REALITY, Trojan and Hysteria 2 with sing-box; REALITY and Hysteria 2 with mihomo; AmneziaWG; OpenVPN over UDP and TCP; OpenConnect; both DNS methods. The clients reach no private address
  - `bench/run.sh TestPostgreSQL`: PASS (49.33s)
- [x] Two servers join in both directions, online and offline
  - `bench/run.sh TestOnlineEdge`: PASS (388.64s)
  - `bench/run.sh TestOfflineEdge`: PASS (90.43s). A file one way, a typed reply code the other way
- [x] Failover works in every simulated condition that leaves a working path
  - `bench/run.sh TestOnlineEdge`, part `conditions`: PASS for all 11: 5, 15 and 30 % loss, 300 ms delay, jitter, UDP dropped, UDP slowed down, TLS reset by name, TCP without data, exit address blocked, only DNS resolvers
- [x] The DNS-only test passes with a generated SlipNet profile
  - `bench/run.sh TestOnlyDNS`: PASS (51.66s)
- [x] The shutdown kit opens and is usable with no network
  - `npx playwright test connect`: "the shutdown kit opens offline" with and without a password passes in 4 projects (both languages, both themes, desktop and phone). The browser is offline, no request leaves the file, and its QR code is read from the screen
- [x] Hidden mode blocks direct access to the origin
  - `bench/run.sh TestHiding`: PASS (75.74s); strangers find only the panel and the pairing port open
  - The CDN in this test is a simulated Cloudflare
- [x] Update, rollback, backup, restore and uninstall pass
  - `bench/run.sh TestLifecycle`: PASS (654.94s) on Ubuntu 22.04, Ubuntu 24.04 and Debian 12. Includes a broken update that returns by itself, moving to another server, and no trace after uninstalling
- [x] The privacy test passes
  - `bench/run.sh TestPrivacy`: PASS (136.36s)
- [x] No open high or critical finding from scans or your own review
  - `govulncheck ./...`: "No vulnerabilities found."; `npm audit`: "found 0 vulnerabilities"; `gitleaks git`: "no leaks found"
  - Own review: [REVIEW.md](REVIEW.md). One high finding, in the installer, was found and repaired
- [x] Password, TOTP, passkey and recovery sign-in pass
  - `npx playwright test sign-in`: "one-time codes and recovery codes" and "a passkey is added, used, renamed and removed" (virtual authenticator) pass
- [x] Every page works in both languages, both themes and phone width, and
      matches its mockup
  - `make web-test`: 78 passed. Every page: no accessibility finding (WCAG 2.2 AA), no sideways scrolling, no text under 14 px, no error in the console. Compared with the mockups by eye
- [x] Every setting has inline help in both languages, every service page starts
      with its three-line guide, defaults are labelled and can be restored, and
      the measured install time (2 vCPU / 4 GB) is in both READMEs
  - `npm run check`: "846 texts in two languages are complete."
  - Clean Ubuntu 24.04 machine, 2 vCPU, 4 GB: "installation took 11.494315954 s", without the download from the internet
- [x] All guides exist in both languages and match real behaviour
  - `node web/scripts/check-guides.mjs`: "11 guides in two languages are complete." (same commands in both, every link and picture exists)
  - The commands of the guides for installing offline, backup, restore, a new password and uninstalling were run as written on a clean machine
- [x] `v0.1.0` pre-release is published
  - `gh release view v0.1.0` in the release workflow: "prerelease: true", <https://github.com/kazempour-dev/rozaneh/releases/tag/v0.1.0>, with four archives, `SHA256SUMS` and `SHA256SUMS.sigstore.json`
  - `make release` on another computer gives the same SHA-256 for both online archives
