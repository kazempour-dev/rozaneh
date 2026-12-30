# Progress

Updated on 2026-12-30. The items of the release are in `docs/ACCEPTANCE.md`; the open ones say what is missing.

## Done

- The program, the panel, the guides in both languages, both READMEs, the licence list and the security review.
- CI is green on `0aa417d`, and every end-to-end test has passed on that code.
- The release workflow builds and signs. The signed files install on Ubuntu 22.04 for amd64 and arm64.

## Not finished

- Nothing is published. The tag `v0.1.0` exists on `0aa417d`, but the workflow stopped at the installation without
  internet on Ubuntu 22.04, on both processors.
- Probable cause, not yet proven: the bundle holds only the packages that the Docker image lacks. A server with older or
  fewer libraries needs more. The local tests missed it, because they collect the packages on the system that they
  install on.
- The repair is written but not tested or committed: `tools/packages.sh` collects every dependency as a package source,
  and `internal/agent/reconcile.go` lets apt take what the server lacks.

## Next

1. Prove the cause and test the repair in a virtual machine with Docker: packages from the Docker images, installation in
   the systems of `bench/rootfs.sh` without a network.
2. Let `bench/run.sh` collect packages on a system with updates, so that this mistake is found locally.
3. Run `make check`, `TestOfflineInstallation`, `TestLifecycle` and `TestServices` again; correct the evidence in
   `docs/ACCEPTANCE.md`, commit, wait for CI.
4. Search the history as before, move the tag `v0.1.0`, read `release.txt` on the branch `ci-status`.
5. Fill the last lines of `docs/ACCEPTANCE.md` and write the final report.
