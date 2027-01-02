# Telegram proxy

Whoever needs Telegram only needs no VPN. The Telegram app itself has a place for a proxy, and Rozaneh runs that proxy on your server. Messages, photos, videos and files pass through it. **Voice and video calls of Telegram do not pass through a proxy**; calls need a VPN.

The proxy is on from the start and has a separate secret for every user. The data limit, time, number of devices and pause of a user count here too.

## Giving the proxy to your family

1. In the panel, open *Users* and the name of the person. If they are not there yet, choose *Add a user*.
2. Send them the personal link. On that page, the part *Telegram only* has the button *Connect Telegram*.
3. Or send the link itself or its QR code, from the card *Telegram proxy* on the page of the user. This link begins with `tg://proxy`.

![The card of the Telegram proxy on the page of a user](../images/en-telegram.png)

4. They tap the link, Telegram opens and asks. They tap *Connect Proxy*. Done.

If you have servers in Iran, each of them has a link of its own, and users get only these. To give somebody the direct link too, turn on *Direct links too* for that user. Then there is a second way when the server in Iran is the one that fails. **Hand over all links.** On Android, the user can turn on *Auto-Switch Proxies* under *Settings*, *Data and Storage*, *Proxy*, and Telegram looks for a link that works by itself.

The [Telegram bot](12-bot.md) can do it too: tap the name of the user, then *Telegram proxy*.

## During a shutdown

| What is closed | What works |
|---|---|
| Only Telegram and VPNs | The direct link, and the links through a server in Iran |
| The internet abroad, but the server in Iran still has some way out | The links marked "Iran" |
| Every way abroad, even DNS | Nothing |

So for a shutdown, [a server in Iran](05-iran-server.md) matters most. The proxy passes all of its tunnels, even the DNS path; but the DNS path is fast enough for text messages only.

Do this today:

1. Every user adds all of their proxy links to Telegram and tries them once.
2. Every user saves the [shutdown kit](07-shutdown.md). The proxy links are in it too.

## What does it look like?

From outside, the proxy looks like a visit to a secure site, the same one that REALITY looks like. Whoever comes without a secret, or with a recorded message, sees that very site. Still, nothing is impossible to block: the address of the server or this kind of traffic may be closed. So keep the other ways next to it.

Rozaneh puts no advertising channel above the chats, and writes down neither the addresses of users nor whom they talk to. It cannot read messages either.

## Changing the settings

*Services*, *Telegram proxy*:

- **Off and on** for everybody.
- **Port:** change it when it gets blocked.
- **The site that the server looks like:** shared with REALITY.

After a change of the port or the site, old links stop working and you need to send new ones. To give the proxy to some people only, change their [bundle](04-users.md).

## If it does not work

| What you see | What to do |
|---|---|
| *Connecting…* and then nothing | Set the clock of the phone to automatic. A clock that is wrong by more than 10 minutes is not accepted. |
| It works on one network and not on another | Try the other link, then change the port. |
| *Proxy unavailable* | Look at the firewall of the hosting company; the port of the proxy must be open there. Its number is on the page of this service. |
| The Telegram app is old | Update it. Old versions are easier to recognise. |
| No proxy card on the page of the user | The service is off, or the bundle of the user lacks it. |
