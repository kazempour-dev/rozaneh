# Changelog

## 0.4.0

- A new panel: five sections, the same on a phone and on a computer, with new colours. The overview begins with what needs your attention
- A search for every page, setting and user (Ctrl + K)
- *Settings* has a page for the look of the panel: light or dark, three colours, larger text, and short or full explanations
- The list of users has filters and an order, and gives you the link, the QR code and the renewal without leaving it
- Last online: the list and the page of a user show who is online, and when the others last were. Only the last moment is kept, never a history
- Connected devices, for example *2 of 3*, with service, way and time, on the page of the user and on their personal page. The app and the kind of device appear if the app has fetched the personal link from the same connection
- The panel opens faster: it loads a sixth of the data at first, and pages that you have seen appear at once
- The personal page and the shutdown kit have the new colours

**After the update,** some settings have a new place: sign-in, passkeys and the address of the panel under *Settings*, *Sign-in and security*; the bot and backups under *Settings*; bundles and plans under *Users*; names, own configurations and traffic rules under *Services*. Links of users stay the same.

## 0.3.0

- The server in Iran is updated with a button on the page *Tunnels*. The new version travels through the tunnel and goes on where it stopped when the way breaks. The server in Iran checks the signature by itself, and returns to the old version if the new one is not healthy
- A test of all tunnels: delay, loss and speed in both directions, the best tunnel first. One button puts the tunnels in this order
- Updates no longer download the program cosign, which saves 148 MB each time. The signature is checked as before, inside Rozaneh
- An update no longer returns to the old version only because the network blocks one of the tunnels. Until now, a server in Iran whose network closes UDP could not be updated at all
- A server in Iran reads its configuration safely while a new one arrives

**After the update,** versions before 0.3.0 on the server in Iran do not know the button yet. Update the server abroad first, then make a new command on the page *Tunnels* and run it on the server in Iran. This is the last time.

## 0.2.0

- A proxy for Telegram, in Rozaneh itself: messages, photos and videos without a VPN, also through the server in Iran and all of its tunnels. Every user has a secret of their own with the same limits, and a button on the personal page and in the shutdown kit opens Telegram with it. To others it looks like an ordinary secure site. Calls do not pass through a Telegram proxy
- Iranian sites open without the VPN, in the apps that take a whole configuration: sing-box and the Clash family. The guide tells how to do the same in Hiddify and v2rayNG
- Torrents are blocked. *Services*, *Iranian sites, torrents and advertising* allows them again
- Advertising and harmful sites can be blocked for everybody. This is off until you turn it on
- Ready-made plans with data, time and devices, which fill in the form for a new user
- The time of a user can begin with the first connection
- Up to 100 users at once, with all their links on one page
- A Telegram bot of your own: new users with link and QR code, search, pause, renewal and deletion, the status of the server, and alerts when something breaks. It is off until you connect one, and it answers only the accounts that you invite
- Encrypted backups outside the server: the bot sends each new one to your chat
- The page *Tunnels* lists every tunnel. Before, BackPack was missing without a word when the server in Iran ran a version before 0.1.6. Now the page says so and leads to the command that updates it
- The log of the administrator names what was done with users. Before, it said "something else"

**After the update,** the Telegram proxy runs on a new port, and users find its button on the personal page that they already have. If the hosting company has a firewall of its own, open that port there; its number is under *Services*, *Telegram proxy*.

Iranian sites open directly and torrents are blocked, also on servers that ran before. Apps follow when they update the personal link the next time. Both can be changed in the panel.

Update the server abroad first, then the server in Iran with a new command from the page *Tunnels*. Without the second step, BackPack and the choice of tunnels stay unavailable.

## 0.1.6

- Your own name or channel in front of every link, a name for each service, and the address of your website on the personal page and in apps. The name inside a link cannot be locked, in no panel; the page tells why
- Your own username and password: for the panel, during the installation and later in *Settings*, and for every user. The page of OpenConnect lists the users with their usernames
- Configurations: automatic as before, or your own with VLESS, Trojan and Shadowsocks, over TCP, XHTTP, gRPC, WebSocket or HTTPUpgrade, with REALITY or TLS, also through the server in Iran
- Shadowsocks as a service. It is off until you turn it on
- The tunnels to the server in Iran: automatic as before, or by hand with your own order, ports and looks. When one fails, the next takes over
- A new tunnel, [BackPack](https://github.com/AminMGMT/BackPack)
- Phones show the same windows and explanations as computers. The guides have pictures in the size of a phone. Before, the pictures of the panel were hidden on narrow screens

**After the update,** the links stay the same. To choose the tunnels and to use BackPack, the server in Iran needs this version too: update the server abroad first, then the server in Iran.

## 0.1.5

- The personal link works as a subscription in apps such as v2rayN, v2rayNG and Hiddify. Before, an app got the web page, read incomplete links out of it, and none of them connected. A browser still shows the page

**After the update,** users who have added the personal link to an app update the subscription there, or add the link once more.

## 0.1.4

- Once a server in Iran works, the links of all users lead through it. The links called "Direct", which show the IP address of the server abroad, are no longer given out. "Only through Iran" on the page "Tunnels" turns this off for everybody, and "Direct links too" makes an exception for one user
- The panel and the guide tell why a link can work in one app and not in another: VLESS needs a recent Xray inside the app, Trojan does not
- A user whose services cannot pass the server in Iran still gets direct links

**This changes the pages of your users after the update.** Links that somebody has already saved still work. Whoever is outside Iran may need the exception.

## 0.1.3

- When the server in Iran gets a domain, the links show only this domain, as soon as its test succeeds. Before, the links with the IP address stayed until somebody turned on "Hidden only". The choice can be switched off in the form, and the page "Tunnels" says when the address is still visible
- The panel tells how many users get no link with a domain, because their bundle has neither VLESS XHTTP nor Trojan
- Installing and updating work where the server of Sigstore refuses the country, as it does in Iran. Before, the installer said that the signature is not valid, although the file was good. The signature is checked as strictly as before
- The installer tells a failed download apart from a wrong signature
- The unused service that comes with the OpenConnect package no longer shows as failed

**If the server in Iran already has a domain:** open *Tunnels*, *The domain of this server*, and turn on *Hidden only*. Your users must open their personal page again.

## 0.1.2

- Devices that come through a server in Iran are counted, and their limit holds. Before, they counted as none. The panel shows how many people and devices come through Iran. No address leaves the server in Iran
- Behind a CDN, the devices of the users are counted. Before, the servers of the CDN were
- When data or time runs out, or a user is paused, deleted, renewed or held back, open connections end. Before, a connection that was already open could go on, over Hysteria 2 without an end
- The traffic of OpenVPN counts against the data limit. Before, it counted as nothing
- OpenVPN works on several devices of one user at the same time
- A phone that changes from Wi-Fi to mobile data no longer counts twice against the limit
- An update checks the free space first, and the old database stays until the new copy is complete. The installation command now updates in the same safe way
- An update that fails no longer leaves files behind on a full disk
- Half a backup, for example on a full disk, no longer looks like a good one
- A server in Iran takes over all settings again after an update. Before, it could miss the new ones
- Traffic that cannot be stored for a while is no longer lost, and the overview tells about it
- Xray 26.12.31

**From 0.1.0:** run the installation command again instead of `rozaneh update`. The updater of 0.1.0 can damage its data on a full disk. Update the server abroad first, then the server in Iran.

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
