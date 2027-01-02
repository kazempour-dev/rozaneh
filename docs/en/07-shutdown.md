# Prepare for a shutdown

In a shutdown, almost everything is closed. Sometimes one thing still works: DNS, the service that turns names into addresses. Rozaneh can carry text messages inside it. It is very slow, and it is not a guarantee: **when every way is closed, even DNS, nothing works.**

Do the first two parts today. In a shutdown it is too late.

## 1. Prepare the DNS path

You need a separate domain, with a neutral name that points neither to you nor to a VPN. Cheap endings are fine. Do not use it for anything else.

1. In the panel, open *Services*, *DNS path*, type the domain and press *Get the records*.

![The page of the DNS path](../images/en-dns.png)

2. The panel shows one A record and two NS records. Create exactly these where you bought the domain. If there is a proxy or an orange cloud, keep it off.
3. Wait. It can take from a few minutes to several hours until the records are visible everywhere.
4. Press *Test from the internet*. When data passes, the path works.

With two or three domains, losing one does not cut everyone off. Rozaneh spreads the users across them.

## 2. Every user saves the shutdown kit

The kit is one file that opens without internet. It holds all ways of this person, QR codes and short steps.

1. Each person opens their personal link and presses *Save on this phone*.

![The page of the shutdown kit](../images/en-kit.png)

2. They read the warning. **The file is evidence that its owner uses a way around censorship.** Its name (`notes.html`) and its text contain no name of a person. With a password, nobody can read it, but one can still see that it exists. A forgotten password cannot be recovered.
3. They save it, and open it once with airplane mode on, to be sure.
4. They install the apps now: the ordinary one and, on Android, [SlipNet](https://github.com/anonvector/SlipNet) for the DNS path. In a shutdown nobody can download them. The kit shows the version and the checksum of SlipNet, in case somebody gets it from a friend.

When you change the domains of the DNS path or replace a link, the person needs a new kit.

There is no app for the DNS path on the iPhone. Computers use the command-line program of SlipNet.

## Prepare the Telegram proxy too

For a family that only wants Telegram, the [Telegram proxy](13-telegram.md) is the simplest way. Its links are on the personal page and in this kit. When the internet abroad is closed, only the link through the server in Iran works.

## 3. When it happens

1. If you can reach the panel, turn on *Shutdown mode* on the home page. Messaging gets priority, heavy traffic is slowed down for everyone, and the DNS path stays open.
2. People try the ways in the kit from the first to the last. The DNS path is the last one.
3. On the DNS path, use text messages only. No pictures, no video, no calls. Loading one page can take a minute.

If you cannot reach the panel, the DNS path works all the same once it is prepared. Shutdown mode only makes better use of it.

When it is over, turn shutdown mode off. It never turns off by itself.
