# Progress

Updated on 2026-12-30. The items of the release are in `docs/ACCEPTANCE.md`; none is checked yet.

## Done

- The program, all services, joining in both directions, hiding, backup, updates and the installer.
- The panel in Persian and English, with browser tests. They now cover the connect page and the shutdown kit, opened without a network, with and without a password.
- The workflows for checks (`ci.yml`) and signed releases (`release.yml`). Results are written to the branch `ci-status`.

## Not finished

- The complete end-to-end run with the new panel was stopped during `TestOnlineEdge` (30 % packet loss). Nothing had failed. It must run again from the start: `make bench`.
- The first run of `ci.yml` has not been read. `release.yml` and `bench/release.sh` have never run.

## Next

1. Read the result of CI, run `make bench`, repair what fails.
2. Run `bench/release.sh` with local archives in a virtual machine.
3. Measure the installation on 2 vCPU and 4 GB.
4. Write both READMEs, the guides in both languages with pictures, `SECURITY.md`, `THIRD_PARTY.md`, `CHANGELOG.md` and the known limitations.
5. Review the security, run `govulncheck` and `npm audit`.
6. Search the history as before, publish `v0.1.0` as a pre-release and fill `docs/ACCEPTANCE.md`.
