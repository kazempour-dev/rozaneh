# Progress

Updated on 2026-12-30. The items of the release are in `docs/ACCEPTANCE.md`; the open ones say what is missing.

## Done

- The program, the panel, the guides in both languages, both READMEs, the licence list and the security review.
- The complete end-to-end run passed on a build from before the last repairs to sign-in, the installer and the panel. It is being repeated on `7d9fdff`; `TestHiding` failed there when the computer went to sleep, and has to run again.

## Not finished

- CI has not reported since `4069439`. The page *Actions* of the repository shows why; it cannot be read from here.
- `release.yml` has never run. It needs CI to work.

## Next

1. Get CI to run, and repair what it finds.
2. Finish the end-to-end run on the last commit.
3. Search the history as before, push the tag `v0.1.0`, read `release.txt` on the branch `ci-status`.
4. Install the signed files on a clean machine, fill `docs/ACCEPTANCE.md`, write the final report.
