# Problems and fixes

## First look

1. Open the home page of the panel. It says in one sentence what is wrong and what to do.
2. If the panel does not open, connect to the server and run:

```bash
rozaneh status
```

Every line should say `running`. The last two lines show the address of the panel and the username. For everything else, such as a new password, run `rozaneh` alone: it opens a menu.

## Installing

| You see | What to do |
|---|---|
| *This needs root* | Run `sudo -i`, then the command again. |
| *The signature is not valid* | Nothing was installed. Try again. If it stays, do not use this download, and tell the project. |
| *The package servers of the system could not be reached* | The internet of the server is slow or closed. Wait and run the command again, or use the [offline bundle](02-install.md). |
| *Rozaneh needs Ubuntu 22.04, 24.04 or 26.04, or Debian 12* | Install one of these systems in the panel of the company. This deletes the server. |
| *The public address of this server could not be found* | Add `--address` and the address. |

## The panel does not open

- Did you copy the whole address, with the last part and the last `/`? Without it you see an ordinary site on purpose.
- Does the company have a firewall? Open the port that is in the address.
- The browser warns about the certificate: compare the [fingerprint](02-install.md).
- A passkey does not appear: passkeys work only at the domain where you added them. Sign in with the password.

## One user cannot connect

1. Open the page of the user. Is the state *Active*? Is data left?
2. Ask the person to open the personal link again and connect again. Settings may have changed.
3. Ask them to try the next way on the page, and another network: mobile data instead of Wi-Fi.
4. Is the clock of the device right? A wrong clock breaks several services.

## No entry of an app connects

Up to version 0.1.4, an app that was given the personal link as a subscription got incomplete entries. In v2rayN, the last name then ends in `</textarea>`, and the column *TLS* is empty for VLESS. Update the server, then update the subscription in the app. If that does not help, delete the entries and add the link once more.

## It works in one app but not in another

Many apps contain the program Xray, but not the same version of it. We tried the links with older versions of Xray:

| Way | Needs Xray in the app |
|---|---|
| Trojan | any version we tried, from 1.8.4 |
| VLESS REALITY, VLESS XHTTP | works from 25.6.8, not up to 25.3.6 |
| VLESS XHTTP with *CDN* in its name | works from 25.9.11, not up to 25.8.3 |

With REALITY, Xray on the server refuses older apps on purpose: their first packet no longer looks like that of a present browser. The way with *CDN* encrypts the content once more, which older apps do not know. So:

1. Update the app, or take the one that the personal page suggests.
2. If that does not help, use *Trojan* in this app.

## Nobody can connect

| In the panel | It means | What to do |
|---|---|---|
| All services work, but nobody connects | The address of the server is probably blocked. | [Move to a new server](09-care.md), or [hide it](06-hiding.md). |
| *The server in Iran does not answer* | It is off, or cut off. | Look at that server. If it takes long, turn off *Only through Iran* in *Tunnels*, so that everybody gets direct links. |
| *No path to the server in Iran is open* | The connection between the servers is cut. | Wait. If it lasts, turn on [shutdown mode](07-shutdown.md). |
| A service *does not run* | It could not start. | Turn it off and on. Look at *Technical details* at the end of the home page. |

*Health and history* shows when it began. Causes such as *UDP is probably blocked* are estimates. Without a server in Iran, the panel cannot see how things look from inside Iran.

![Health and history](../images/en-health.png)

## BackPack or another tunnel is missing in the panel

*Tunnels* lists every tunnel of Rozaneh, and says why one does not run.

| In the panel | What to do |
|---|---|
| *Needs a newer version on the server in Iran* | Update the server abroad first. Then make a new command under *Tunnels* and run it on the server in Iran. |
| *Switched off by you* | Switch it on under *Choice of tunnels*, or choose *Automatic*. |
| *Needs a DNS domain* | Prepare the [DNS path](07-shutdown.md). |

## The site of a bank does not open

Sites of banks usually open only from inside Iran. [This part](04-users.md) tells how each app opens Iranian sites without the VPN. After the server has been updated to 0.2.0, the user updates the personal link in the app once.

## It is slow

- Try another way: AmneziaWG and Hysteria 2 are often faster. Some networks slow UDP down on purpose; then VLESS is better.
- Is *Shutdown mode* still on? It slows heavy traffic down.
- Is the server overloaded? Run `top` and look at the processor.
- The DNS path is always slow.

## The DNS path does not work

Compare the records letter by letter with the table in the panel. There must be no proxy or orange cloud. New records need up to several hours.

## Ports

In *Settings*, *Advanced settings*, *Ports*, you can change the port of a service that got blocked. The links of your users change with it, so they must open their page again. The panel shows a preview before it changes anything, and you can undo it once.

## Ask for help

Write an [issue](https://github.com/kazempour-dev/rozaneh/issues) with the output of `rozaneh version`, the system of the server and what you see. **Remove addresses, links, names and passwords first.** For a security problem, use the private way in [SECURITY.md](https://github.com/kazempour-dev/rozaneh/blob/main/SECURITY.md).
