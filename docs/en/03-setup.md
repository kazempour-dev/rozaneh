# First setup and signing in

## The first time

1. Open the address that the installation showed. It looks like `https://203.0.113.10:41533/k3v9example2/`.
2. Type the username and the password, and press *Sign in*.

![The sign-in page](../images/en-sign-in.png)

3. Answer three questions. If you are not sure, leave the answers as they are.

![The three questions](../images/en-setup.png)

| Question | What it changes |
|---|---|
| Who is this service for? | "Me and my family" sets no limits. "A larger group" starts with a data limit and an end date for new users. |
| Do you have a domain? | Only shows you the next step. You can start without one. |
| Do you also have a server in Iran? | Only shows you the next step. See [Join a server in Iran](05-iran-server.md). |

4. Press *Build the service*. In less than a minute, the first user is ready with a personal link and a QR code. Open the link on your own phone and try it: [Connect a device](08-connect.md).

## The home page

![The home page with its windows](../images/en-overview.png)

Every window is one way out:

- **Bright yellow:** traffic flows through it now.
- **Teal:** healthy and ready to take over.
- **Red frame:** weak or closed.
- **Dark:** waits for days of a shutdown.

You need not do anything here. When a path becomes weak, traffic moves to another one by itself.

## Sign in without a password: passkeys

With a passkey, you sign in with the fingerprint, face or PIN of your phone or computer. Nobody can guess it, and a false site cannot steal it. Browsers allow passkeys only on a domain, so the panel needs one:

1. Buy a domain, or use a name below one that you own, such as `home.example.com`.
2. Where you manage the domain, create an **A record** for this name with the IP address of your server. If there is a proxy or an orange cloud, keep it off for this name.
3. In *Settings*, *Sign-in and security*, *Address of the panel*, type the name and press *Get a certificate and change the address*. Port 80 must be open.
4. The panel moves to the new address. Save it, and sign in there. The personal links of your users change too, so send them again.
5. In *Settings*, *Sign-in and security*, under *passkey*, press *Add a passkey* and follow your device.

Add passkeys on two devices, so that losing one does not matter.

## One-time codes

Without a passkey, turn on one-time codes: a thief then needs your password *and* your phone.

1. In *Settings*, *Sign-in and security*, next to *authenticator app*, press *Set up*.
2. Scan the QR code with an app such as Aegis, 2FAS or Google Authenticator.
3. Type the 6-digit code that the app shows.
4. **Save the recovery codes** that appear. Each of them lets you in once if your phone is lost. Keep them outside the phone and the server.

## Change your username and password

Both are in *Settings*, *Sign-in and security*. The username needs 3 to 40 characters without spaces, the password at least 12 characters. Changing it asks for the current password.

![The settings](../images/en-settings.png)

## I cannot get in

| What is lost | What to do |
|---|---|
| The password, or the phone with the codes | On the sign-in page, choose *Sign in with a recovery code*. |
| The password | Connect to the server and run `rozaneh reset-password`. The username stays the same; all other sign-ins, passkeys and codes end. |
| Everything | Connect to the server and run `rozaneh reset-admin`. It asks for a new username and password, or makes random ones, and ends all other sign-ins, passkeys and codes. Your users are not affected. |
| The address of the panel | Connect to the server and run `rozaneh status`. The last two lines show the address and your username. |

After several wrong passwords, the panel makes you wait for a few minutes.

Next: [Users, bundles and the connect page](04-users.md)
