# Acceptance for v0.1.0

Every line needs evidence: the command and its result. An open box means that the evidence is missing.

End-to-end tests run with `make bench` in a virtual machine with 4 processors. The run below was on commit
`7d9fdff`; since then only documents and the files of CI have changed. All tests passed except `TestHiding`: the
computer went to sleep during it. It passed when it was repeated alone.

- [ ] CI is green on the released commit, and all tests in section 13 pass
  - Local, `make check`: exit 0. No finding of the linters, `govulncheck` or `gitleaks`; 846 texts and 11 guides complete in both languages
  - Local, `make web-test`: 78 passed
  - Local, `go test -fuzz` for 40 seconds each: `backup:FuzzParse`, `importer:FuzzRead`, `code:FuzzParsePairing`, `code:FuzzParseReply`, `release:FuzzUnpack`: all PASS
  - CI on `24dc49a`: "ci: success"
  - Open: the same on the released commit
- [ ] Release files install on a clean system for every target OS
  - `bench/release.sh`, offline part, with locally built amd64 files: installed in 28 s (Ubuntu 22.04), 29 s (Ubuntu 24.04) and 26 s (Debian 12), and the administrator signed in
  - `bench/release.sh` with the signature from GitHub, on amd64: installed online and offline on all three systems, a wrong signature and a changed cosign refused
  - Open: in the release workflow, the installation without internet fails on Ubuntu 22.04. See [PROGRESS.md](PROGRESS.md)
- [x] From a clean server to a first connected test client: one command, three
      answers, one link
  - `bench/run.sh TestServices`: PASS (278.75s). It runs the install command, sends the three answers of the first page, and the first user's link connects with Xray
- [x] Every `v0.1.0` service moves data with a real client
  - `bench/run.sh TestServices`: PASS (278.75s). VLESS REALITY, VLESS XHTTP and Trojan with Xray; REALITY, Trojan and Hysteria 2 with sing-box; REALITY and Hysteria 2 with mihomo; AmneziaWG; OpenVPN over UDP and TCP; OpenConnect; both DNS methods. The clients reach no private address
  - `bench/run.sh TestPostgreSQL`: PASS (86.94s)
- [x] Two servers join in both directions, online and offline
  - `bench/run.sh TestOnlineEdge`: PASS (650.82s)
  - `bench/run.sh TestOfflineEdge`: PASS (111.70s). A file one way, a typed reply code the other way
- [x] Failover works in every simulated condition that leaves a working path
  - `bench/run.sh TestOnlineEdge`, part `conditions`: PASS for all 11: 5, 15 and 30 % loss, 300 ms delay, jitter, UDP dropped, UDP slowed down, TLS reset by name, TCP without data, exit address blocked, only DNS resolvers
- [x] The DNS-only test passes with a generated SlipNet profile
  - `bench/run.sh TestOnlyDNS`: PASS (72.41s)
- [x] The shutdown kit opens and is usable with no network
  - `npx playwright test connect`: "the shutdown kit opens offline" with and without a password passes in 4 projects (both languages, both themes, desktop and phone). The browser is offline, no request leaves the file, and its QR code is read from the screen
- [x] Hidden mode blocks direct access to the origin
  - `bench/run.sh TestHiding`: PASS (109.45s): "hidden after 18s"; strangers find only the panel and the pairing port open
  - The CDN in this test is a simulated Cloudflare
- [x] Update, rollback, backup, restore and uninstall pass
  - `bench/run.sh TestLifecycle`: PASS (747.79s) on Ubuntu 22.04, Ubuntu 24.04 and Debian 12. Includes a broken update that returns by itself, moving to another server, and no trace after uninstalling
- [x] The privacy test passes
  - `bench/run.sh TestPrivacy`: PASS (139.45s)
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
- [ ] `v0.1.0` pre-release is published
