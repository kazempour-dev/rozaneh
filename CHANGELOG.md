# Changelog

## 0.1.1

- A server in Iran can have a domain behind a CDN too, so that links do not show its address. With "Hidden only", every other way through that server closes
- Ubuntu 26.04
- The command `rozaneh` opens a menu on the server: status with address and username, a new password, backup, update, going back, and uninstalling. `rozaneh reset-password` is new
- Uninstalling also works after an installation that stopped halfway
- Between the servers, BBR keeps the speed when data gets lost. Uninstalling brings the earlier setting back
- A short disturbance of a path no longer cuts connections that still work
- If the database cannot be copied before an update, for example on a full disk, the update stops and the database stays as it is. Before, half a copy could replace it
- The DNS path could stop for a moment when a new user connected in the instant of being added
- Certificates renew independently, and the overview shows a failed renewal

Update the server abroad first, then the server in Iran.

## 0.1.0

The first release, for testing. Do not rely on it alone.

- Installation with one command or from an offline bundle, on Ubuntu 22.04, Ubuntu 24.04 and Debian 12, for amd64 and arm64
- Services: VLESS REALITY, VLESS XHTTP, Trojan, Hysteria 2, AmneziaWG, OpenConnect, OpenVPN, and a DNS path with VayDNS and DNSTT
- A panel in Persian and English: users, bundles, limits, health, backup and guides
- A personal page for each user that connects with one tap, and a shutdown kit that opens without internet
- Joining a server in Iran in both directions, online and offline, with several tunnels and automatic switching
- Hiding selected services behind a domain
- Shutdown mode
- Encrypted backup, moving to another server, import of users from 3x-ui
- Signed updates that go back by themselves when the new version is not healthy
- Sign-in with a password, one-time codes, passkeys and recovery codes

Not tested yet: from inside Iran, with the real Cloudflare, and with real phones. The README lists the known limitations.
