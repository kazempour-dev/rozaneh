# Threat model

## Who is protected, and from whom

| Asset | Threat | What Rozaneh does | What remains |
|---|---|---|---|
| Users' identity | Server seized or broken into | No client addresses, destinations or DNS queries are stored or logged; nicknames only; devices are counted and described with salted hashes in memory | Nicknames, traffic totals, expiry dates and the minute in which each user was last connected exist. While the server runs, its memory also holds which apps opened a personal link, for two days. Someone who controls the running server can watch live connections |
| Users' identity | Edge in Iran seized | The edge holds no names, user list or links, and relays ciphertext. For counting devices it sends the exit a random-looking number, never the address | Its memory shows current client addresses. The person who rented it can be traced |
| Owner's identity | The name on the links | Empty unless the owner writes one; the panel and the guide say that everybody who has a link can read it | A channel or website on the links leads to the owner |
| Users' traffic | Censor watching the line | Mature encrypted protocols, no own cryptography | Timing and volume can reveal that a tunnel is used |
| Server address | Active probing | REALITY, the real site behind the Telegram proxy for whoever has no secret or repeats a recorded message, fallback site for unknown paths, hosts and passwords; random ports | A determined observer can still classify and block an address |
| Origin address, abroad and in Iran | Lookup behind a CDN | "Hidden only" mode for each server, firewall for the CDN's ranges, leak check | An address used openly before may be known. The CDN sees users' addresses, and a CDN outside Iran closes when the international internet is cut. The host still sees where the server connects |
| Users' identity | The owner's Telegram bot | Off until the owner connects one. It answers linked accounts only, over links that work once; strangers get no answer. Previews of links are off. Nothing about destinations or addresses exists to be sent | The company Telegram, and whoever holds the owner's Telegram account, can read nicknames, personal links and the state of the server |
| Users' identity | The Telegram proxy | Each user has an own secret. Addresses stay in memory to count devices and are never written; messages are encrypted between the app and Telegram | The company Telegram sees the address of the server instead of the user's, and knows the account as always |
| Panel | Password guessing, stolen session, cross-site requests | Argon2id, rate limits, TOTP, passkeys, strict cookies, CSRF check, strict CSP, secret path | An administrator's infected computer |
| Server | Malicious VPN user | No access to localhost, private networks, metadata or other clients; no SMTP. Torrents are blocked by handshake, usual ports and tracker messages, unless the owner allows them | Encrypted torrent transfers can pass. The server's address is responsible for what users do |
| Server, other servers | Edge in Iran seized, attacking through a tunnel | The edge reaches only the ingress. BackPack lets its other end name the address that is opened, so its program runs as a user of its own, whom the firewall lets reach the edge and the ingress only | The ingress itself |
| Users' access | A weak password that the owner chose | At least 8 characters, no password twice; random ones unless the owner chooses | Trojan, Hysteria 2, Shadowsocks, OpenConnect and OpenVPN accept this password from anywhere |
| Server | Bug in the panel | The panel has no root; the agent accepts typed operations and validates them again | A bug in the agent itself, or a kernel bug |
| Installation | Changed downloads | Signed checksums, pinned SHA-256 for each core, TLS always verified | Compromise of GitHub or an upstream project before we pinned it |
| Pairing | Stolen or guessed code | Single use, 15 minutes, limited tries, bound to both keys | Whoever reads the command first within its lifetime can join in place of the owner; the panel shows the joined server |
| Phone of a user | Search at a checkpoint | Neutral file name, no names inside, optional password | The app and the file are evidence by themselves |

Before each release, the project reviews itself against this table: see [REVIEW.md](REVIEW.md).

## Trust boundaries

1. Internet to panel: everything is hostile. Input is typed, limited in size, and rate limited.
2. Panel to agent: typed and validated again. The agent never runs text from the panel.
3. Edge to exit: mutual TLS with pinned keys. An edge can reach only the ingress. The exit treats reports from an edge as claims: they affect only what the panel shows about this edge. The edge treats the exit the same way where it matters most: a new version from there is installed only with the signature of the release.
4. Imports and backups: hostile files. Only a few fields are read from an import; a backup is authenticated before it is parsed.
5. CDN to origin: the CDN can read plain HTTP headers. VLESS Encryption keeps the content of the main CDN service closed to it. Trojan behind a CDN does not have this protection, and the panel says so.

## Out of scope

An attacker with root on the exit, a global observer who correlates traffic, and a total shutdown with no route at all, including DNS.
