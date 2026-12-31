# Hide the server behind a domain

A CDN is a company that stands between visitors and a server. When your services run behind one, people and censors see only the address of the CDN, and not the IP address of your server.

## Know this first

- The CDN sees the addresses of your users. Rozaneh encrypts the content of VLESS XHTTP once more, so that the CDN cannot read it. Trojan does not have this protection.
- The terms of some companies restrict VPN traffic. Read them. Your account can be closed.
- An address that was used openly before may be known already. To be truly hidden, start with a new server.

| Can be hidden | Always shows the IP address |
|---|---|
| VLESS XHTTP, Trojan | VLESS REALITY, Hysteria 2, AmneziaWG, OpenConnect, OpenVPN, the DNS path |

## With Cloudflare

1. Buy a domain and add it to a free account at [Cloudflare](https://dash.cloudflare.com). Their site shows how to change the name servers. Wait until the domain is *Active* there.
2. Make a token: open [API tokens](https://dash.cloudflare.com/profile/api-tokens), press *Create Token*, then *Use template* next to *Edit zone DNS*. Under *Zone Resources*, choose only this one domain. Copy the token; it is shown only once.
3. In Cloudflare, open the domain, then *SSL/TLS*, *Overview*, and choose **Full (strict)**. With *Flexible*, the hidden way does not open.
4. In the panel, open *Services*, *Hiding the server*.

![The page for hiding](../images/en-hide.png)

5. Type a name below your domain that is not used yet, such as `cdn.example.com`, paste the token and press the button.

Rozaneh creates the record, gets the certificate, starts the hidden services and tests the whole way. This takes up to three minutes. When it says *The hidden way is open*, the links of your users are up to date; people only need to open their page again.

In Cloudflare, *Network*, *WebSockets* must be on. It is on in a new account.

## Hide the server in Iran too

A [server in Iran](05-iran-server.md) can have a domain of its own. Then the links of your users show that domain instead of its IP address:

```text
user → CDN → server in Iran → tunnel → server abroad → internet
```

1. In *Tunnels*, press *Hide the server in Iran behind a domain* next to the server.
2. Type a new name, such as `ir.example.com`. Do not use the name of the server abroad. If that one already has a Cloudflare token for the same domain, leave the token empty.
3. When it says *The hidden way is open*, let one user open the personal page again and connect with the way that has *Iran* and *CDN* in its name.
4. If it works, turn on *Hidden only*. From then on, no link shows the IP address of the server in Iran.

Know this before you start:

- The CDN must be able to reach the server in Iran from its own network. The test at the end shows whether it can.
- When the international internet is cut, a CDN outside Iran cannot be reached, and this way closes. A company inside Iran may stay open, but it knows you by name and must answer to the authorities. Keep the other ways and the [shutdown kit](07-shutdown.md).
- The certificate and its key stay on the server abroad. The server in Iran only passes encrypted data on.
- The hosting company still sees that the server exchanges data with a CDN and with a server abroad.
- If the server in Iran joined before version 0.1.1, the panel says that it runs an older version: [update it first](09-care.md).

## With another company

Choose *Another company*. The panel lists the steps that you do yourself: a record with the proxy on, HTTPS to the server, WebSocket on, caching off, and the list of address ranges of the company. Only these ranges can reach the hidden services.

## Close everything else

As long as one open service runs on the same IP address, the server can be found. The switch *Hidden only* closes them all. Turn it on only when you have a second server for the open services and the DNS path, because your users then have fewer ways left.

*Look for leaks* checks whether another record of your domain still shows the address.

Being hidden makes blocking harder, not impossible: a censor can block the domain or the whole CDN.
