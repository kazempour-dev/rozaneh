# Join a server in Iran

This is optional. A server in Iran passes encrypted traffic on to your server abroad. It helps when connections from homes to foreign addresses are blocked or slow, while data centres in Iran still reach abroad.

**Read this first:** the server in Iran is rented in somebody's name, with a real identity. If the authorities find out what it does, that person can be in danger. Rozaneh keeps no names, user lists or links on it, but it cannot hide who rents it. See [Safety](11-safety.md).

## What you need

- your server abroad with Rozaneh
- a second server in Iran, clean, with Ubuntu 22.04, 24.04 or 26.04, or Debian 12, that does nothing else

## Join it

1. In the panel, open *Tunnels* and press *Join a server in Iran*, then *Make the command*.

![The page for joining](../images/en-join.png)

2. Copy the whole command.
3. [Connect to the server in Iran](01-server.md) with SSH, paste the command and press Enter. The code in it works once and for 15 minutes.

You see this:

```text
Downloading the program from the server abroad...
Installing version 0.1.1...
This server has joined. Return to the panel; the paths appear there within a minute.
```

The server in Iran takes everything from your server abroad. It does not need GitHub.

4. Go back to the panel. The four steps there turn to *Done* by themselves. In our tests this took about half a minute.

The personal links of your users now contain the ways through Iran as well. You need not send them again, but people should open their page once more and connect again.

## When the server in Iran cannot reach abroad

1. On the same page, open *The server in Iran cannot reach abroad?* and download the offline bundle.
2. Copy it to the server in Iran, for example with [WinSCP](https://winscp.net) on Windows, or with `scp` as in [Install](02-install.md).
3. Run the command that the panel shows. At the end, the server prints a **reply code**:

```text
Almost done. Copy this reply code into the panel:
...
The server abroad calls this server on TCP port 23456. If your provider has a firewall, open this port there.
```

4. Paste the reply code into the panel and press *Connect*. Your server abroad now calls the one in Iran every few seconds until it answers.

The file contains no packages of the operating system. The server in Iran needs only the package `nftables`. Many images have it already; `nft --version` tells you. If it is missing, it comes from the package source of its own system, so that source must be reachable from inside Iran.

## Which path is used?

![The tunnels and their paths](../images/en-tunnels.png)

Several tunnels are open at the same time. Rozaneh tests each with real data, chooses the best and switches when it becomes weak or dies. In our tests, pages opened again within 30 seconds after every kind of failure that left one path open.

| Tunnel | Direction | Good to know |
|---|---|---|
| GOST | from Iran to abroad, or back | encrypted, ordinary TLS |
| GOST over WebSocket | the same | looks like a web page that stays open |
| rathole | from abroad to Iran | works when Iran cannot call abroad |
| BackPack | from abroad to Iran | a tunnel with many users in Iran; can look like noise, an upload or a secure site |
| Hysteria 2 | from Iran to abroad | needs UDP; good when data gets lost |
| DNS path | from Iran to abroad | very slow; for a shutdown |

The causes that the panel shows, such as *UDP is probably blocked*, are estimates.

Loss on the way matters most for speed. Both servers send with BBR, a method of the Linux kernel that stays fast when packets get lost. In our simulated network with 100 ms delay and 3 % loss, one connection carried 58 Mbit/s with it and 1 Mbit/s without it.

### Test the tunnels

In *Tunnels*, open *Test of the tunnels* below the server and press *Test all tunnels*. The panel measures every tunnel that is switched on by itself: whether it is open, its delay, its loss, and its speed in both directions. This takes about a minute, longer when a tunnel is slow or closed, and uses up to 100 MB of traffic on both servers.

![The result of a test](../images/en-tunnel-test.png)

The best tunnel is at the top. *Use this order* makes the choice manual, in this order. The speed is the one between the two servers, not on the phone of a user, and it changes in busy hours.

### Choose the tunnels yourself

In *Tunnels*, open *Choice of tunnels* below the server.

- **Automatic (recommended):** Rozaneh runs all tunnels, measures them all the time and uses the best one.
- **Manual:** you switch tunnels on and off and set their order, ports and looks. The first one that works carries the traffic. If it fails, the next one takes over, and the first one returns when it has been stable again for a while.

![The choice of tunnels](../images/en-tunnel-choice.png)

Use *Manual* when you know that one tunnel works better in your network. Leave two or three switched on: with a single one, everybody is cut off when it gets blocked. Saving interrupts the connections through this server for a few seconds.

BackPack is a project of its own by Amin Mohammadi: [github.com/AminMGMT/BackPack](https://github.com/AminMGMT/BackPack). Rozaneh runs its program without changes, and the firewall lets it reach nothing but the other server.

## Update the server in Iran

When the server in Iran runs an older version than the server abroad, the panel says so in *Tunnels* and shows the button *Update this server*. The file travels from the server abroad through the tunnel, so the server in Iran does not need GitHub. If the way breaks, the download goes on where it stopped.

The server in Iran checks the signature by itself and installs nothing that this project has not signed. If the new version does not run well, the old one comes back by itself. If the disk has too little space, nothing changes.

**Versions before 0.3.0 do not have this button.** Make a new command for them once and run it on the server in Iran.

## Only through Iran

Once a server in Iran works, the links of your users lead through it, and nobody gets the links called *Direct*, which go straight to the server abroad. So its IP address does not show in the links. The ways behind a CDN and the DNS path stay.

- For one person, for example outside Iran: open that user, change the settings and turn on *Direct links too*.
- For everybody: turn off *Only through Iran* in *Tunnels*. Do this when the server in Iran fails for some time.

A user whose services cannot pass the server in Iran gets direct links, so that nobody is left without a way. Links that somebody has already saved still work: the services on the server abroad stay open.

## Hide its address

The links through Iran show the IP address of that server. To show a domain instead, press *Hide the server in Iran behind a domain*: see [Hide the server](06-hiding.md#hide-the-server-in-iran-too).

## Remove it

In *Tunnels*, press *Disconnect*. Then clean the server in Iran:

```bash
rozaneh uninstall
```
