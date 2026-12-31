# Security review before 0.1.2

A third review by the project itself, on 2026-12-31. Nobody from outside has looked at the code yet. It followed users through every service: how they are counted, how their limits hold, and what a full disk does.

| Severity | Problem | Repair |
|---|---|---|
| High | A user without access stayed connected over a connection that was already open: Hysteria 2 without an end, OpenConnect for up to two days, OpenVPN for up to an hour, others until the app closed it | The agent ends these connections. `TestServices` pauses a user in the middle of a download over every service |
| High | Users who came through a server in Iran counted as no device, so their limit had no effect | The edge sends a keyed number for each device. `TestOnlineEdge` counts two devices and holds the user back |
| High | The traffic and the devices of OpenVPN were never counted, because the agent left before OpenVPN had answered. A data limit had no effect there | The agent waits for each answer. `TestServices` compares the traffic of every service |
| High | An edge that was updated kept the configuration as its earlier version had stored it, without the parts that version did not know. The exit believed that it was complete, so the devices were not counted | At its start, the edge compares the stored configuration with its revision and asks again. `TestUpdatedEdgeAsksAgain` |
| High | The updater of 0.1.0 can replace the database with half a copy. It was repaired in 0.1.1, but the old updater still does the work when 0.1.0 is updated | The installation command does the update with the new program |
| Medium | Behind a CDN, the servers of the CDN counted as devices, so one user could be held back without a reason | Xray takes the address from the CDN, which alone can reach these ports |
| Medium | Going back after an update deleted the database before the copy was complete | The new files replace the old ones only when they are complete on the disk |
| Low | A daily backup on a full disk left half a file that looked like the newest backup | A file gets its name only when it is complete |
| Low | Traffic that could not be stored was lost | It waits for the next time, and the overview shows the problem |
| Low | Each device count started one program for every connected user | One question covers all users |

Accepted: a user behind a CDN can send a false address with an own app and so hide a second device.

# Security review before 0.1.1

A second review by the project itself, on 2026-12-31. Nobody from outside has looked at the code yet. It covered the code that 0.1.1 adds and, again, all packages of 0.1.0.

| Severity | Problem | Repair |
|---|---|---|
| High | An update copies the database first. If that copy failed, for example on a full disk, going back put the incomplete copy in place of the good database | The update stops before anything changes, and the database is not touched. A test covers it |
| Medium | A failed connection cut all running connections of a path between the servers | They stay until a probe confirms the failure |
| Low | In the instant when a user was added, that user's sign-in could stop the proxy of the DNS path | The account exists before the sign-in is allowed. A test covers it |
| Low | One failed certificate renewal kept the others from running | Each renews by itself, and the overview shows the failure |

Accepted: an edge handles 16 pairing attempts at a time, so strangers can delay a pairing. An owner who enters the ranges of a CDN by hand can enter ones that are too wide.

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
