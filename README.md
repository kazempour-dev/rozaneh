<div align="center">

<img src="web/public/icon.svg" width="88" alt="">

# Rozaneh

**Every wall has a window.**

Turns a server of your own into several ways to the open internet, for people who live behind censorship.

[فارسی](README.fa.md) · [Guides](docs/en/01-server.md) · [Releases](https://github.com/kazempour-dev/rozaneh/releases)

</div>

## Install

On a clean server abroad with Ubuntu 22.04, 24.04 or 26.04, or Debian 12, as root:

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/kazempour-dev/rozaneh/main/install.sh)
```

It checks the signature of the release and prints the address, username and password of the panel. On a clean server with 2 vCPU and 4 GB of memory, the installation took **12 seconds** in our test. Before that it downloads about 215 MB, which takes some 20 seconds at 100 Mbit/s.

Never used a server? Start with [Choose a server](docs/en/01-server.md). No internet on the server? Use the [offline bundle](docs/en/02-install.md#without-internet-on-the-server).

## What it does

- **Three questions, one link.** Answer them, and the first personal link is ready. Whoever opens it sees the right app for their device and connects with one tap.
- **Several ways at once.** When one is closed, traffic moves to another by itself. Each way is tested with real data, not only with an open port.
- **A second server in Iran, if you want.** Joined with one pasted command, even when it cannot reach abroad. Rozaneh chooses the tunnel, or you do.
- **Automatic or by hand.** Rozaneh makes tested configurations, or you build your own with VLESS, Trojan and Shadowsocks. Your name or channel can stand on every link.
- **A proxy for Telegram.** Whoever needs Telegram only connects it with one tap and no VPN, also through the server in Iran.
- **Ready for a shutdown.** A slow path inside DNS for text messages, and a file for every user that opens without internet.
- **Hidden behind a domain.** Selected services can run behind a CDN, on the server abroad and on the one in Iran.
- **Easy to manage, easy to remove.** The command `rozaneh` on the server opens a short menu: the address and username, a new password, backup, update, and uninstalling.
- **Iranian sites without the VPN.** Banks and other sites in Iran open directly. Torrents are blocked, and advertising and harmful sites too if you want.
- **Ready-made plans.** Your usual data and time with one tap, days that begin with the first connection, and several users at once.
- **A Telegram bot of your own, if you want.** It makes users, shows the status, sends alerts and keeps encrypted backups outside the server.
- **Persian and English**, light and dark, on phones and computers, with a passkey instead of a password.

![The home page: every window is a way out](docs/images/en-overview.png)

| The page that your user sees | A new user |
|---|---|
| <img src="docs/images/en-connect.png" width="280" alt="The connect page on a phone"> | ![The page for a new user](docs/images/en-user-new.png) |

## Safety first

> **Using or running this can be dangerous.** In some countries, people are punished for it. The app and the shutdown kit on a phone are evidence.
>
> **Whoever rents a server in Iran does it with a real identity, within reach of the authorities.** Do not rent one in your own name unless you accept this risk, and never ask somebody else without explaining it.

Rozaneh stores no addresses of users, no visited sites and no DNS queries, and it sends no telemetry. It cannot make anybody anonymous, and **no way is unblockable**. Read [Safety for you and your users](docs/en/11-safety.md) and the [threat model](docs/THREAT_MODEL.md).

## Services

| Service | Good for | Resistance* | Works behind a CDN |
|---|---|---|---|
| VLESS REALITY | The main way: it looks like a visit to an ordinary site | high | no |
| VLESS XHTTP | It looks like opening web pages | high | yes |
| Trojan | It looks like an ordinary secure site | high | yes |
| Hysteria 2 | Good for a connection that comes and goes | medium | no |
| AmneziaWG | Fast, and good for calls | medium | no |
| Telegram proxy | Telegram without a VPN, except calls | medium | no |
| OpenConnect | Works with well-known company apps | medium | no |
| Shadowsocks | For old apps; off until you turn it on | low | no |
| OpenVPN | Available everywhere, but easy to block | low | no |
| DNS path | Slow, and for text messages only | high | no |

\* The opinion of the authors, not a measurement.

Between your servers: GOST (TLS and WebSocket), rathole, BackPack, Hysteria 2 and the DNS path.

## Guides

1. [Choose a server and connect to it](docs/en/01-server.md)
2. [Install Rozaneh](docs/en/02-install.md)
3. [First setup and signing in](docs/en/03-setup.md)
4. [Users, bundles and the connect page](docs/en/04-users.md)
5. [Join a server in Iran](docs/en/05-iran-server.md)
6. [Hide the server behind a domain](docs/en/06-hiding.md)
7. [Prepare for a shutdown](docs/en/07-shutdown.md)
8. [Connect a phone or a computer](docs/en/08-connect.md)
9. [Backup, moving, updating and uninstalling](docs/en/09-care.md)
10. [Problems and fixes](docs/en/10-problems.md)
11. [Safety for you and your users](docs/en/11-safety.md)
12. [A Telegram bot for the owner](docs/en/12-bot.md)
13. [Telegram proxy](docs/en/13-telegram.md)

The panel contains the same guides, so they open without GitHub too.

## Known limitations

- This is an early release. It was tested in a laboratory with simulated networks, and briefly on real servers with the real Cloudflare: **not with a client inside Iran and not with real phones.**
- When every way is closed, even DNS, nothing works. The DNS path is only for text.
- Personal pages do not open through the IP address of the server in Iran, only directly or behind a domain.
- Devices are told apart by their network address. Several devices behind one home router or mobile gateway count as one, and all devices of a user on the DNS path count as one.
- AmneziaWG gives each user one key, so it works on one device at a time. The other services work on several.
- Nobody can lock the name inside a link. Whoever has a copy can rename it on their own device.
- Iranian sites open without the VPN by themselves in sing-box and the Clash family. In Hiddify and v2rayNG the user switches it on once, and with AmneziaWG, OpenConnect and OpenVPN it is not possible.
- Some encrypted torrent transfers pass although torrents are blocked.
- Chats with the Telegram bot have no end-to-end encryption; the company Telegram can see the nicknames and links in them.
- On the iPhone there is no connection with one tap, and no app for the DNS path.
- OpenVPN is not in the shutdown kit, because it is easy to block.
- DNSTT runs on the first DNS domain only; VayDNS runs on all.
- A server in Iran that joins offline needs the package `nftables`. If its system does not have it yet, its own package source must be reachable.
- A core that fails shows only that it does not run. Its own messages are kept out of the log on purpose, because some cores write addresses of users there.
- After you move to another server, the server in Iran must join again.

## For developers

```bash
make tools      # project-local Go, Node and browser, nothing system-wide
make build      # the panel, then the program in dist/
make check      # linters, translations, generated files and unit tests
make web-test   # browser tests
make bench      # end-to-end tests with real clients in a virtual machine (needs KVM)
```

[Architecture](docs/ARCHITECTURE.md) · [Decisions](docs/DECISIONS.md) · [Changelog](CHANGELOG.md) · [Security](SECURITY.md)

## Licence

[AGPL-3.0](LICENSE). Rozaneh stands on the work of others: see [THIRD_PARTY.md](THIRD_PARTY.md).

One of the tunnels is BackPack, whose program runs unchanged:
Based on BackPack by Amin Mohammadi (AminMGMT)
https://github.com/AminMGMT/BackPack
