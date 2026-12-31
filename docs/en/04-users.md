# Users, bundles and the connect page

## Add a user

1. Open *Users* and press *Add a user*.

![The page for a new user](../images/en-user-new.png)

2. **Nickname:** never a real name. If someone gets hold of your server, they see these names. *Suggest one* gives you a neutral word.
3. **Bundle:** what the person needs. If you are not sure, keep *Everyday*.
4. **Data, duration and devices:** for a family, *No limit* is fine.
5. Press *Create and get the link*.

## Bundles

You choose what somebody wants to do, and Rozaneh chooses the services.

| Bundle | Good for |
|---|---|
| Everyday | Web, social media and video |
| Calls and games | Less delay for video calls |
| Hard days | The most resistant ways and the DNS path |
| Everything | Every service that is on |

In *Users*, *See and change the bundles*, you can change them or make your own. All users of a bundle follow it, and their links stay the same.

## Give the link to the person

![The page of a user](../images/en-user.png)

Send the **personal link**, or let the person scan the QR code. Whoever has the link can connect, so send it in a private and encrypted message, not in a group.

The link opens the **connect page** of this person. It recognises the device, shows the right app and connects with one tap:

![The connect page on a phone](../images/en-connect.png)

Ask everyone to save the **shutdown kit** from that page now. When the internet is cut, the page itself does not open any more: see [Prepare for a shutdown](07-shutdown.md).

## Afterwards

On the page of a user:

| Button | What it does |
|---|---|
| Edit | Another bundle, other limits |
| Pause, Resume | Stops the connection and opens it again. Nothing is deleted. |
| Renew | Adds 30 days and starts the data count from zero |
| Reset usage | Starts the data count from zero |
| Replace the link | The old link and all its settings stop working. Use this when a link fell into the wrong hands. |
| Delete | Deletes the user for good |

To change many users at once, select them in the list.

## Data and devices

- Rozaneh counts how much each user has used, never what they opened. It does not store the addresses of users.
- When the data is used up or the end date has come, open connections end too, and the page of the user says so. Only a connection behind a domain can go on until the app opens the next one.
- The number of devices limits how many are connected at the same time. Whoever stays above it for about two minutes is held back for five minutes.
- Devices that come through a server in Iran count too, and the panel shows how many they are. For this, the server in Iran needs version 0.1.2 or newer.
- Several devices behind one home router or mobile gateway count as one. So do all devices of a user on the DNS path.

## Bring users from 3x-ui

In *Backup*, *Bring users from 3x-ui*, choose the file `x-ui.db` of your old server (`/etc/x-ui/x-ui.db`). Names, credentials, data limits, usage and end dates are taken over; nothing else is. The old links do not work here, so send everyone the new personal link.
