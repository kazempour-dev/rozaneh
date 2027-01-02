# Backup, moving, updating and uninstalling

## Backup

A backup holds all users, links and settings in one encrypted file. When your server gets blocked, it brings you to a new one within minutes.

![The page for backups](../images/en-backup.png)

1. Open *Settings*, *Backup*, type a password with at least 12 characters and press *Make a backup*.
2. **Download the file and keep it outside the server**, together with the password. Nobody can open it without the password, not even we.
3. Turn on *Make a backup every day*. These files stay on the server, so download one from time to time, or let the [Telegram bot](12-bot.md) send you each of them, encrypted.

In the terminal:

```bash
rozaneh backup
```

```text
Password of the backup (at least 12 characters):
The backup is in this file: /root/rozaneh-2026-12-30-1610.backup
```

## Move to a new server

1. Get a new, clean server and [connect to it](01-server.md).
2. Copy the backup there, from your own computer:

   ```bash
   scp rozaneh-2026-12-30-1610.backup root@203.0.113.20:/root/rozaneh.backup
   ```

3. On the new server:

   ```bash
   bash <(curl -fsSL https://raw.githubusercontent.com/kazempour-dev/rozaneh/main/install.sh) --restore /root/rozaneh.backup
   ```

   It asks for the password of the backup. Without internet, use the [offline bundle](02-install.md) and add the same option to its `install.sh`.

4. Open the address that it shows. Username and password are the old ones. The home page lists what remains to do:
   - change the A records of your domains to the new address
   - [join the server in Iran](05-iran-server.md) again
   - send each user the new personal link, unless they use only a domain whose record you have changed
5. When everything works, uninstall the old server.

## Go back on the same server

In *Settings*, *Backup*, *Restore on this server*, or in the terminal:

```bash
rozaneh restore --from /root/rozaneh-2026-12-30-1610.backup
```

Everything that you changed after that backup is lost.

## Update

The panel tells you when there is a new version. Press *Update* in *Settings*, or run:

```bash
rozaneh update
```

```text
Version 0.1.2 runs now.
```

The signature is checked first. The services stop for a few seconds. If the new version does not run well, the old one comes back by itself. Your data is copied before the change. If the disk has less than 600 MB of free space, nothing changes and the command says so.

**From version 0.1.0,** do not use *Update* or `rozaneh update`, because on a full disk that version can damage its data. Run the [installation command](02-install.md) again instead. It does the same update with the new, repaired program, and keeps all settings.

To go back by hand:

```bash
rozaneh rollback
```

Without internet, copy the new archive `rozaneh-<version>-linux-amd64.tar.gz` to the server, compare its checksum as in [Install](02-install.md), and run `rozaneh update --file` with its path.

**The server in Iran does not update by itself.** After the server abroad, press [*Update this server*](05-iran-server.md#update-the-server-in-iran) in *Tunnels*. Until then, new features of the tunnels are missing on that server.

Rozaneh looks at GitHub for a new version every 12 hours. It sends nothing about you, and you can turn it off in *Settings*. Install the updates of the system too: `apt-get update && apt-get -y upgrade`.

## Uninstall

Run this on the server, or choose *Uninstall Rozaneh* in the menu that `rozaneh` opens. It also works on a server in Iran, and after an installation that did not finish.

```bash
rozaneh uninstall
```

```text
This deletes Rozaneh, all users and all settings. Type yes to go on:
Rozaneh and all its data are gone from this server.
These packages were installed for Rozaneh and stay on the server. To remove them: apt-get remove nftables openvpn ocserv
```

Backups that you made in other folders stay. A deleted file can sometimes be recovered from a disk; if that matters to you, delete the server at the company as well.
