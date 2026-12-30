# Security review before 0.1.0

A review by the project itself, on 2026-12-30. Nobody from outside has looked at the code yet.

## What was looked at

- Every way in: the panel and its API, personal pages, invitations for servers in Iran, the control connection between servers, the socket of the agent, the end of the tunnels, DNS on port 53
- Every file from outside: backups, `x-ui.db`, releases, pairing and reply codes. Each parser has a fuzz test
- Rights of tokens, sessions and cookies; limits for guessing; storage of secrets
- The firewall rules for VPN clients and for the services themselves
- The installer, updates and signatures
- What lands in logs and in the database: `TestPrivacy` searches every file and the journal after real use
- `govulncheck`, `npm audit`, `gitleaks` over the whole history, `golangci-lint` with its security rules

## What was found and repaired

| Severity | Problem | Repair |
|---|---|---|
| High | In the installer, a false checksum of the program that checks signatures did not stop the installation, because bash ignores `set -e` in a function whose result is tested. Whoever could change that one download could have installed a false release | Every step ends the check itself. The release test tries it with a false program |
| Medium | Wrong passwords were counted after the check, so many attempts at the same moment passed the limit, and each took 64 MB of memory | Attempts are counted before the check, and two hashes run at once |
| Medium | ocserv wrote addresses of clients to the system log, even with logging off | The services cannot reach the log at all |
| Low | Recovery codes could not be used without the password, although the panel said so | The sign-in page leads to them directly |

No finding of high or critical severity is open.

## What remains

- The agent runs as root, because it installs packages and services. A mistake in it would be serious. It accepts typed operations only and checks them again.
- Edges that belong to the owner are trusted to report honestly about themselves. A false report changes only what the panel shows.
- The authors of the other programs are trusted at the pinned versions.
