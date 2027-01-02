# Architecture

One Go binary, `rozaneh`, plays every role. Third-party cores run as separate processes.

```
 user's phone                  server in Iran (edge)              server abroad (standalone or exit)
┌────────────┐   service   ┌─────────────────────────┐  tunnels  ┌──────────────────────────────────┐
│ client app │────────────▶│ relay ─▶ path selector ─┼──────────▶│ ingress ─▶ service port          │
└────────────┘             │ (never decrypts)        │           │   Xray, AmneziaWG, ocserv, ...   │
      │                    └─────────────────────────┘           │ panel ─▶ agent (root, typed ops) │
      └───────────────────────── direct services ───────────────▶│ DNS router ─▶ VayDNS, DNSTT      │
                                                                 └──────────────────────────────────┘
```

## Processes

| Unit | User | Job |
|---|---|---|
| `rozaneh-panel` | `rozaneh` | Web panel, API, connect pages, control server for edges |
| `rozaneh-agent` | root, reduced capabilities | Turns desired state into units, files and firewall rules |
| `rozaneh-edge` | `rozaneh` | On an edge: relay, probes, connection to the exit |
| `rozaneh-dns-router`, `rozaneh-dns-proxy` | dynamic | Port 53 by domain; proxy behind the DNS path |
| `rozaneh-xray`, `rozaneh-awg`, ... | one for each core | The services |
| `rozaneh-telegram` | `rozaneh-tg` | Proxy for the Telegram app |
| `rozaneh-tunnel-*` | dynamic; `rozaneh-bp` for BackPack | One for each tunnel |

## Desired state

1. The panel keeps users, services and edges in the database and computes one `Desired` value.
2. It sends this to the agent over a Unix socket. The agent validates it again: the panel is not trusted with root.
3. Each driver renders typed configuration. The agent compares it with what runs, writes changed files atomically, restarts only what changed, and checks health.
4. If a check fails, the agent restores the last good files and reports what happened. The last good state also survives a reboot and a missing panel.

Changes of users go to the running cores without a restart where the core allows it.

## Packages

| Package | Job |
|---|---|
| `internal/model` | Users, bundles, services, quota and expiry. No I/O |
| `internal/code` | Pairing and reply codes |
| `internal/score` | Path scores, switching, cause estimates |
| `internal/driver` | Typed configuration for each core and tunnel |
| `internal/agent` | Reconciler, health checks, rollback, firewall |
| `internal/store`, `internal/secret` | Database, encryption of stored secrets |
| `internal/auth` | Passwords, sessions, TOTP, passkeys, recovery codes |
| `internal/api` | Typed HTTP API |
| `internal/bot`, `internal/telegram` | The bot of the owner with its alerts, and the client of the Bot API |
| `internal/iran` | The names and networks that apps open without the VPN |
| `internal/connect` | Connect page and shutdown kit |
| `internal/links`, `internal/slipnet` | Subscriptions and profiles |
| `internal/relay` | Edge relay, exit ingress, probes |
| `internal/device` | The names of apps and systems, and what is known about a connected device |
| `internal/edge` | Pairing and control between edge and exit |
| `internal/dnspath` | DNS router and proxy |
| `internal/mtproto` | Proxy for the Telegram app, one secret for each user |
| `internal/cdn` | Hiding behind a domain |
| `internal/backup`, `internal/importer`, `internal/release` | Backup and move, 3x-ui import, updates |

## Tunnels

A tunnel offers a TCP entry on the edge's loopback interface that ends at the exit's ingress. The relay sends a short header (version, edge token, service number, device number), waits for one byte of confirmation, and then copies bytes. A path that accepts connections but moves no data therefore fails at once, and the next path is tried. The device number is a keyed hash of the client's address, and its key exists only in the memory of the edge. The ingress turns it into a loopback source address in `127.64.0.0/10`, so every service sees one address for each device and none sees a real one.

By default the edge scores every path by delay and loss and uses the best. The owner can set an order instead: then the first living path wins, and an earlier one returns only after several good rounds. The exit sends this order as a rank with each tunnel, and the edge reports which kinds it knows, so old and new versions work together.

The agent switches both servers to BBR, because the default congestion control nearly stops on a lossy line. Uninstalling restores the earlier setting.

## A domain for the edge

The CDN connects to the edge on ports of its own, and the edge relays them like every other service: TLS still ends at the exit, which also holds the certificate and the token. Services with numbers of their own keep these ways apart from the exit's own domain. The firewall of the edge opens the ports to the ranges of the CDN only. When the agent of the edge cannot set these rules, the edge does not open the ports at all.

## Configurations of the owner

`xray.Shape` describes protocol, transport, security and flow, and refuses combinations that no app can use or that have no encryption. From one list in the settings, the panel makes the inbounds of Xray, the links for every kind of app, the ports and the services of the edges. Each configuration keeps its number, so a change of one never moves another.

## Orders for an edge

Besides its configuration, an edge takes two kinds of orders over the control connection: update, and test all tunnels. The exit keeps an order in memory until the edge has confirmed its number, for two minutes at most.

For an update, the exit gets the signed files of its own version from the release, and the edge fetches them over a connection of its own, through a tunnel if one works. The process of the edge has no rights to install anything. It puts the files into its inbox and asks the agent, which copies them, checks signature and checksum of the copies, and then does what every update does: switch, wait until all is healthy, or go back.

For a test, the edge uses a second built-in service of the ingress next to the probe. It moves random bytes in one direction, limited by size and time. `score.Cost` turns delay, loss and speed into the order that the panel shows.

## Pairing

*Online:* the panel shows a command with a single-use code. The edge fetches the script and binaries from the exit itself, over TLS that is either publicly trusted or pinned by the certificate inside the command. Both sides prove knowledge of the code over each other's key, and pin those keys from then on.

*Offline:* the bundle holds the exit's key and a one-time secret. The edge prints a reply code with its address and key. The exit dials in, and the same control protocol runs over that connection with the roles of the TCP connection reversed.
