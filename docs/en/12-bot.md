# A Telegram bot for the owner

With a bot of your own, you make users, see the state of the server and hear when something breaks, all inside Telegram. There is no bot until you connect one.

![The page of the Telegram bot](../images/en-bot.png)

## Before you connect it

Chats with bots have no end-to-end encryption. **The company Telegram can see nicknames, personal links and the state of your server.** The password of the panel and unencrypted backups never go to Telegram. If you cannot accept this, do not connect a bot; the panel can do everything too.

Whoever gets into your Telegram account also holds the bot. Switch on *Two-step verification* in Telegram.

## Make and connect a bot

1. Open [BotFather](https://t.me/BotFather) in Telegram and send `/newbot`.
2. Write a name, then a username that ends in `bot`. Say nothing about the server or yourself in this name.
3. BotFather gives you a token. Copy it and show it to nobody.
4. In the panel, open *Settings*, *Telegram bot*, paste the token and press *Connect*.
5. Press *Link for a new admin* and open this link in your own Telegram. Then press Start. The link works once, for 15 minutes.

From now on, the bot answers only you. You can make another link for a colleague, who can then do everything that you can do there.

## What the bot does

| Button | What it does |
|---|---|
| New user | You pick one of the [ready-made plans](04-users.md) and write a nickname. The personal link comes with its QR code. |
| Users | The list of users. Tap a name for the link, pause, renewal for 30 days, resetting the usage, a new link, and deletion. |
| Status of the server | The services, the servers in Iran with the tunnel that works now, the connected devices and the disk space |

To find a user, write a part of the nickname. The bot asks before it deletes and before it makes a new link. The password of the panel, updates and uninstalling stay in the panel.

## Alerts

The bot tells you when:

- a server in Iran has not answered for some minutes, or no tunnel to it is open
- a service fails
- the disk of the server is almost full
- a user runs out of time or data
- somebody signs in to the panel
- a new version is there

It also tells you when the problem is over. If the server abroad itself is down, the bot is down too and cannot tell you.

## Backups in Telegram

Switch on *Send the backups*, and under *Settings*, *Backup* also *Make a backup every day*. From then on, every new backup comes to your chat. The file is encrypted, and **without the password of the backup nobody can open it, not even you**. Keep the password outside Telegram.

If the server is lost, download the last file from the chat and [move to a new server](09-care.md).

## If it does not work

| You see | What to do |
|---|---|
| *Telegram does not know this token* | Copy the token from BotFather again. |
| *Another program uses the same bot* | Rozaneh still runs on your old server, or you use the bot for something else too. Switch one of them off. |
| *The server cannot reach Telegram* | Wait a little. Rozaneh keeps trying. |
| Somebody else has the token | Send `/revoke` to BotFather and use the new token in the panel: first *Disconnect the bot*, then connect it again. |
