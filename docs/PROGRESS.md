# Progress

Updated on 2026-12-31. The evidence for 0.1.0 is in `docs/ACCEPTANCE.md`.

`v0.1.0` is published as a pre-release from commit `3222e09`.

## Version 0.1.1

A domain for the server in Iran, Ubuntu 26.04, BBR between the servers, a menu on the server, and a second review ([REVIEW.md](REVIEW.md)).

- `make check` and `make web-test` (82 tests): PASS
- All tests of `make bench`: PASS. In the full run, `TestHiddenEdge` failed because its search opened a socket as a file; the test was corrected and passed when it was repeated alone
- `TestServices` ran on Ubuntu 24.04 and 26.04, `TestLifecycle` and `TestOfflineInstallation` on all four systems
- By hand in virtual machines with the cloud images: installation on Ubuntu 26.04, and on Ubuntu 24.04 the update from the published 0.1.0, going back, and uninstalling

## Not tested in real conditions

- From inside Iran, with the real Cloudflare, with real phones. The README lists the known limitations.

## Next

- Try the release by hand on real servers and phones, and collect what fails.
- The items for `v0.2.0` have not been started.
