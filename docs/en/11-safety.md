# Safety for you and your users

Rozaneh lowers some risks. It cannot remove them. Read this before you give anyone a link.

## If you run a server

- **The company that rents you the server knows you**: your name, your payment and the address from which you connect. What your users do on the internet looks as if you did it.
- **A server in Iran is the most dangerous part.** It is rented with a real identity and lies within reach of the authorities. Never rent one in your own name if you or your family live in Iran or travel there, unless you accept this risk. Never ask somebody else to do it without explaining it to them.
- Laws differ between countries. Find out what applies to you.
- Use the server for nothing else. No own site, no e-mail, no other domain that leads to you.
- The name of your channel or website on the links tells everybody who sees a link who runs the server. Leave it empty if you are in danger.
- If you connect the [Telegram bot](12-bot.md), the company Telegram can see the nicknames and personal links that you see there.
- Do not talk about your server in public groups, and do not publish links.
- Turn on [passkeys or one-time codes](03-setup.md). Install updates.
- Keep a [backup](09-care.md) outside the server, and its password somewhere else.

### What can be found on the server

| Stored | Never stored |
|---|---|
| nicknames, keys, limits, end dates and how much data each used | addresses of users |
| the address of a server in Iran | visited sites and DNS queries |
| your username, when settings were changed | your address when you sign in |

Someone who controls the running server can still watch live connections. If you believe that this has happened, delete the server, install a new one, and *replace the link* of every user.

A server in Iran holds no names, user list or links. Someone who controls it sees the addresses that are connected at that moment.

## If you connect

- Using a way around censorship can be punished where you live. Decide for yourself.
- **The app and the shutdown kit on your phone are evidence.** Use a screen lock with a long code instead of your face or finger, and give the kit a password. Delete both before a situation in which your phone may be searched.
- Your provider sees that you exchange encrypted data with a foreign address. It does not see the content.
- You are not anonymous. For that, use [Tor Browser](https://www.torproject.org).
- The person who runs the server could look at where you connect to. Use only links from people you trust.
- Do not pass your link on. Ask for one of your own.

## What Rozaneh does not promise

- No way is unblockable. Every service can be recognised and closed one day; several ways only make it less likely that all of them close at once.
- When everything is closed, even DNS, nothing works.
- The labels *high*, *medium* and *low* for resistance are the opinion of the authors, not a measurement.
- Rozaneh was tested in a laboratory, not from inside Iran.

The technical details are in the [threat model](https://github.com/kazempour-dev/rozaneh/blob/main/docs/THREAT_MODEL.md).
