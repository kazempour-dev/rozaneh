# Users, bundles and the connect page

## Add a user

1. Open *Users* and press *Add a user*.

![The page for a new user](../images/en-user-new.png)

2. **Nickname:** never a real name. If someone gets hold of your server, they see these names. *Suggest one* gives you a neutral word.
3. **Username and password:** apps for OpenConnect and OpenVPN ask for them. Choose your own, or leave both empty to get random ones.
4. **Bundle:** what the person needs. If you are not sure, keep *Everyday*.
5. **Data, duration and devices:** for a family, *No limit* is fine.
6. Press *Create and get the link*.

## Ready-made plans, and several users at once

If you always give the same data and time, write it down once as a **plan**: *Users*, *Ready-made plans*. Three plans are there from the start; change or delete them as you like. When you make a user, one tap on a plan fills in the form. Changing a plan does not change earlier users.

![Ready-made plans](../images/en-plans.png)

- **Time from the first connection:** with this choice, the days do not run until the user has connected for the first time. You can make links now and hand them out later.
- **Number of users:** with more than 1 (up to 100), several users are made with the same settings: “Friend 1”, “Friend 2” and so on. At the end you see all links and copy them in one go.

## Bundles

You choose what somebody wants to do, and Rozaneh chooses the services.

| Bundle | Good for |
|---|---|
| Everyday | Web, social media and video |
| Calls and games | Less delay for video calls |
| Hard days | The most resistant ways and the DNS path |
| Everything | Every service that is on |

In *Users*, *Bundles*, you can change them or make your own. All users of a bundle follow it, and their links stay the same.

## Iranian sites, torrents and advertising

Open *Services*, then *Traffic*.

![Iranian sites, torrents and advertising](../images/en-traffic.png)

| Setting | At first | What it does |
|---|---|---|
| Iranian sites without the VPN | on | Banks and other sites in Iran open directly over the user's own internet, because many of them refuse visitors from abroad. |
| Block torrents | on | Stops most torrents, so that no complaint reaches the company of the server. Some encrypted transfers still pass. |
| Block advertising and harmful sites | off | The names of such sites get no answer. Advertising inside YouTube and in apps with a DNS of their own stays. |

**Iranian sites in each app:**

- In sing-box and the Clash family, there is nothing to do. Users who have the personal link already update it once in the app.
- In Hiddify, the user opens the settings of the app and sets *Region* to *Iran*.
- In v2rayNG, the user does this once: menu → *Routing Settings* → the three dots → *Import predefined rulesets* → the choice with *Iran*. Then connect again.
- With AmneziaWG, OpenConnect and OpenVPN, everything passes through the server. Disconnect them for a few minutes to visit a bank.

The list of addresses in Iran comes from the public statistics of RIPE, and every version of Rozaneh brings a fresh one. An Iranian site whose name does not end in `.ir` and that runs on a server abroad passes through the server like any other site.

## Give the link to the person

![The page of a user](../images/en-user.png)

Send the **personal link**, or let the person scan the QR code. Whoever has the link can connect, so send it in a private and encrypted message, not in a group.

The link opens the **connect page** of this person. It recognises the device, shows the right app and connects with one tap:

![The connect page on a phone](../images/en-connect.png)

Ask everyone to save the **shutdown kit** from that page now. When the internet is cut, the page itself does not open any more: see [Prepare for a shutdown](07-shutdown.md).

## Your own username and password for OpenConnect

Open *Services*, *OpenConnect*. Under *Usernames and passwords* you see every user with their username; *Change* leads to the form. OpenVPN has the same list.

- The username has 1 to 32 lower-case English letters and digits. Do not use a real name.
- The password has 8 to 64 English letters, digits and the signs `_ . @ ! + = -`. Anybody can try to guess it, so make it long.
- The password is also part of the Trojan, Hysteria 2 and Shadowsocks links. After a change, the user opens the personal page and connects once more.

## Your name on the links

Open *Services*, *Names and configurations*. Write your name or channel, and the address of your website. The name then stands in front of every link, and the personal page and many apps show the address.

![Your name on the links](../images/en-names.png)

**Nobody can lock the name inside a link,** in no panel: whoever has a copy can rename it on their own device. But apps take your names again whenever they update the personal link. Against selling on, limit the number of devices, and replace a link that got around.

The name also tells everybody who runs the server. Leave it empty if nobody should know.

## Automatic and manual configurations

On the same page you choose who puts the VLESS, Trojan and Shadowsocks configurations together:

| Mode | What users get |
|---|---|
| Automatic (recommended) | The ready-made ones of Rozaneh with tested settings, the strongest first. Links through the server in Iran whose tunnel works come first. |
| Both | Yours first, then the ready-made ones |
| Manual | Only yours, in place of VLESS, Trojan, Hysteria 2 and Shadowsocks. AmneziaWG, OpenConnect, OpenVPN and the DNS path stay. |

Press *Add a configuration*, and choose the protocol, the port, the transport and the security:

![A configuration of your own](../images/en-own.png)

- Every setting has an explanation and a recommended value. Settings that do not work together are not offered, and neither are any without encryption.
- All users get a new configuration at once, also through the server in Iran. They only update the personal link in their app.
- *Undo* brings the earlier settings back.

If you are not sure, stay with *Automatic*.

## Afterwards

On the page of a user:

| Button | What it does |
|---|---|
| Edit | Another username or password, another bundle, other limits |
| Pause, Resume | Stops the connection and opens it again. Nothing is deleted. |
| Renew | Adds 30 days and starts the data count from zero |
| Reset usage | Starts the data count from zero |
| Replace the link | The old link and all its settings stop working. Use this when a link fell into the wrong hands. |
| Delete | Deletes the user for good |

To change many users at once, select them in the list.

## Data and devices

- Rozaneh counts how much each user has used, never what they opened. It does not store the addresses of users.
- When the data is used up or the end date has come, open connections end too, and the page of the user says so. Only a connection behind a domain can go on until the app opens the next one.
- Next to each user you see whether they are online, or when they last were. Rozaneh keeps only this one moment for each user, no history. Who was connected only before version 0.4.0 has none until the next time.
- The page of a user, and their own personal page, show the **connected devices**, for example *2 of 3*. Next to each device you see its service, whether it comes directly or through the server in Iran, and since when.
- The name of the app and the kind of device appear only if that app has fetched the personal link from the same internet connection in the last two days. Otherwise it says *Unknown device*. The model of a phone is never known.
- The number of devices limits how many are connected at the same time. Whoever stays above it for about two minutes is held back for five minutes.
- Devices that come through a server in Iran count too, and the panel shows how many they are. For this, the server in Iran needs version 0.1.2 or newer.
- Several devices behind one home router or mobile gateway count as one. So do all devices of a user on the DNS path.

## Bring users from 3x-ui

In *Settings*, *Backup*, *Bring users from 3x-ui*, choose the file `x-ui.db` of your old server (`/etc/x-ui/x-ui.db`). Names, credentials, data limits, usage and end dates are taken over; nothing else is. The old links do not work here, so send everyone the new personal link.
