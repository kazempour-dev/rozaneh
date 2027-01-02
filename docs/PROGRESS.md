# Progress

Updated on 2027-01-02. The evidence for 0.1.0 is in `docs/ACCEPTANCE.md`.

`v0.1.0` is published as a pre-release from commit `3222e09`.

## Version 0.4.0

A new design of the panel, when each user was last online, and which devices are connected.

- `make check` and `make web-test` (162 tests): PASS
- All 17 tests of `make bench`: PASS in one run. After it was started, only colours and distances in the panel and the pictures of the guides changed
- `TestServices` opened the personal link with the headers of apps and checked that the panel names the device of a connection, how it is connected, and when the user was last online. `TestPrivacy` passed with these new values
- After the release, in virtual machines with Ubuntu 24.04: the published 0.4.0 was installed on an empty system. A server abroad of the published 0.3.0 was updated to it, and then its server in Iran with the button in the panel, which checked the real signature. They stayed connected, and all five tunnels between them passed the test
- **Not tested:** the names of devices with real apps on real phones, and this version on real servers or from inside Iran

## Version 0.3.0

The server in Iran is updated from the panel, and all tunnels are tested with one button.

- `make check` and `make web-test` (138 tests): PASS
- All tests of `make bench`: PASS, in several runs. In the full run, `TestOnlineEdge/devices` failed in its cleaning up: it stopped a connection that had already ended with the access of the user, as it should. The test was corrected and passed when it was repeated
- The bench found one real fault, which older versions have too: on a server in Iran whose network closes UDP, every new version was called unhealthy, and the update returned to the old one. Tunnels that do not run no longer count, unless none is left. `TestOfflineEdge` updates such a server now
- The race detector found another: a server in Iran read its configuration while a new one was being written
- `TestEdgeOrders` updated a server in Iran over a slow way that broke in the middle of the download, refused an archive that had been changed, and tested all six tunnels in 51 seconds
- The check of signatures inside Rozaneh has tests with the published files of 0.2.0
- After the release, in virtual machines with Ubuntu 24.04: the published 0.3.0 was installed on an empty system. A server abroad and a server in Iran of the published 0.2.0 were updated one after the other, the second with a new command; they stayed connected at every step, and the button tested the five tunnels between them
- **Not tested:** the button with a published release, which is possible only from the release after 0.3.0, because its bench uses a test key; and this version on real servers, on real slow networks or from inside Iran

## Version 0.2.0

A proxy for Telegram, a bot for the owner with alerts and backups, Iranian sites without the VPN, filters for torrents and names, plans, and several users at once.

- `make check` and `make web-test` (130 tests): PASS
- All tests of `make bench`: PASS. In the full run, `TestBot` failed because its search for the token found its own command; the pattern was corrected and the test passed when it was repeated. Before the full run, `TestTelegram` failed because it tried a user who had not reached the proxy yet; the test now waits for them
- `TestTelegram` uses an app and a data centre of the bench, not the real ones. It moved data directly, inside AmneziaWG, through the server in Iran, and through it with only DNS left. It paused a user, renewed a secret, counted the devices, and visited the port as a stranger, who saw the real site
- `TestBot` talks to an imitation of the interface for bots
- After the release, in virtual machines with Ubuntu 24.04: the published 0.2.0 was installed on an empty system, and the published 0.1.6 was updated to it. Through the proxy of the new installation, the first question of the Telegram protocol reached all five real data centres, and each gave the right answer
- **Not tested:** the proxy with the real Telegram app, the bot with the real Telegram, and this version on real servers or from inside Iran

## Version 0.1.6

Names on the links, chosen usernames and passwords, configurations and tunnels by hand, Shadowsocks, BackPack, and a phone view with the same pictures as a computer.

- `make check` and `make web-test` (110 tests): PASS
- All tests of `make bench`: PASS, in several runs. The bench found one real fault: the server abroad did not open its end of BackPack after the edge had told that it knows it. A review found another: a configuration could take the port of a tunnel. Both are fixed and have unit tests
- In the first run, tests with a server in Iran failed because the computer went to sleep; they passed when they were repeated. `TestHiddenEdge` did not know the port of BackPack, `TestChosenTunnels` looked before a change had arrived, and `TestLifecycle` signed in to the moved server with a name from after the backup. The tests were corrected and repeated, `TestLifecycle` on Ubuntu 24.04 only; on the other three systems it had passed up to this last step
- `TestOwnConfigs` moved data with eleven own configurations, each directly and through the server in Iran. `TestChosenTunnels` did it with every look of BackPack, blocked the first tunnel of a manual order, and tried to leave the cage of BackPack
- By hand in a virtual machine: a server abroad and a server in Iran of 0.1.4, updated one after the other to 0.1.6, and back. The old link worked at every step
- After the release, in a virtual machine with Ubuntu 24.04: the published 0.1.5 was updated to the published 0.1.6, and its services ran. This version was not tried on real servers

## Version 0.1.5

An app that opens the personal link gets the links instead of the web page. The owner of a real server found the fault with v2rayN.

- `make check` and `make web-test`: PASS
- `make bench` was not repeated for this change
- On real servers, after the public update: the personal links were fetched with the headers of v2rayN, v2rayNG and Hiddify, and each link moved data with Xray 26.12.22. The apps themselves were not run

## Version 0.1.4

Links lead only through the server in Iran by default, with exceptions, and the guide explains which apps are too old.

- `make check` and `make web-test`: PASS
- `make bench`, the tests with a server in Iran, `TestPrivacy` and `TestPostgreSQL`: PASS. In the first run, `TestOnlineEdge/devices` failed because the test connected in the moment between the decision of the panel and its arrival at the cores; the test now allows 15 seconds, checks that the user stays out, and passed when it was repeated. `TestPostgreSQL` failed once because the virtual machine was shut down during the test, and passed when it was repeated
- On real servers, the real links were tried with nine versions of Xray from 1.8.4 to 26.3.27; the result is in the guide

## Version 0.1.3

The links show only the domain of the server in Iran, and signatures are checked without the server of Sigstore. Both were found on real servers.

- `make check` and `make web-test`: PASS
- `make bench`, only the tests of what has changed: `TestHiding`, `TestHiddenEdge` and `TestOfflineInstallation` on Ubuntu 24.04: PASS
- On real servers with the real Cloudflare: the public update from 0.1.1 to 0.1.2, then a test build of this version. VLESS REALITY, VLESS XHTTP and Trojan moved data over each of their ways, directly, through the tunnels and through the CDN. The device limit, the other services and a client inside Iran were not tried there

## Version 0.1.2

Devices behind the server in Iran are counted and limited, open connections end with the access, updates are safe on a full disk, and a third review ([REVIEW.md](REVIEW.md)).

- `make check` and `make web-test`: PASS
- All tests of `make bench`: PASS. In the full run, `TestOnlineEdge/devices` failed because the test read a count from before its beginning; the test now waits for a new one and passed when it was repeated together with the step before it
- By hand in a virtual machine: the published 0.1.0 with a database of 150 MB. On a nearly full disk the installation of 0.1.2 was refused and 0.1.0 went on with all users; with free space it was updated, and the database was intact
- By hand: an edge of 0.1.1 with an exit of 0.1.2, both updated, and an edge of 0.1.2 with an exit of 0.1.1. All carry traffic, and the devices are counted once both are updated. The first try found that an updated edge missed new settings; this was fixed before the release

## Version 0.1.1

A domain for the server in Iran, Ubuntu 26.04, BBR between the servers, a menu on the server, and a second review ([REVIEW.md](REVIEW.md)).

- `make check` and `make web-test` (82 tests): PASS
- All tests of `make bench`: PASS. In the full run, `TestHiddenEdge` failed because its search opened a socket as a file; the test was corrected and passed when it was repeated alone
- `TestServices` ran on Ubuntu 24.04 and 26.04, `TestLifecycle` and `TestOfflineInstallation` on all four systems
- By hand in virtual machines with the cloud images: installation on Ubuntu 26.04, and on Ubuntu 24.04 the update from the published 0.1.0, going back, and uninstalling

## Not tested in real conditions

- With a client inside Iran, and with real phones. The README lists the known limitations.

## Next

- Try the release by hand on real servers and phones, and collect what fails.
- Further ideas for the tunnels to the server in Iran have been compared, and none has been chosen yet.
