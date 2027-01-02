# Install Rozaneh

You need a clean server abroad with Ubuntu 22.04, 24.04 or 26.04, or Debian 12, and you are connected to it: see [Choose a server](01-server.md).

## With internet

Copy this line, paste it on the server and press Enter. In most terminals you paste with the right mouse button, or with Ctrl + Shift + V.

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/kazempour-dev/rozaneh/main/install.sh)
```

If the server says `curl: command not found`, first run `apt-get update && apt-get install -y curl`.

The script downloads the release, checks its signature and the checksum of every file, and installs it. If the signature is wrong, it stops and installs nothing. On a server with 2 processors and 4 GB of memory, the installation took **12 seconds** in our test. Before that it downloads about 215 MB, which takes some 20 seconds at 100 Mbit/s. Asking for the certificate can add up to a minute and a half when port 80 is closed.

First it asks for the **username** and the **password** with which you want to open the panel. The password needs at least 12 characters and stays hidden while you type. If you only press Enter, you get a random one.

Every message is shown in Persian and in English. At the end you see this, with your own values, and a QR code of the address:

```text
Downloading version 0.1.1 and checking its signature...
Installing version 0.1.1...
Asking for a trusted certificate for the address of this server...
  Address: https://203.0.113.10:41533/k3v9example2/
  Username: ••••••••
  Password: ••••••••••••••••••••
Rozaneh is ready. Open this address in your browser. This password is shown only once, so save it now.
```

A password that you chose yourself is not printed.

**Save the address, the username and the password now**, best in a password manager. The address is part of the secret: without its last part, visitors see an ordinary site.

### Later, on the server

This one command opens a small menu in the terminal:

```bash
rozaneh
```

```text
Rozaneh: type a number and press Enter
  1) Status, address of the panel and username
  2) New password
  3) New username and password
  4) Make a backup
  5) Update
  6) Return to the earlier version
  7) Uninstall Rozaneh
  0) Leave
```

If you are not root, put `sudo` before it. The password is stored only as a hash, so nobody can show it again, not even this menu. It sets a new one instead, yours or a random one, and your users and settings stay as they are.

### If a fingerprint is shown

To get a trusted certificate, port 80 of the server must be reachable. If it is not, you also see a line with a **certificate fingerprint**, and your browser will warn you about the address. This is the way to make sure that nobody is in between:

1. In the warning of the browser, open the details of the certificate and look for SHA-256.
2. Compare it with the fingerprint in the terminal.
3. If they are the same, continue. If not, stop: somebody may be in between.

You can get a trusted certificate later, in *Settings*, *Sign-in and security*.

If your company has a firewall in front of the server, open the port in the address of the panel, port 443 (TCP) and port 80 (TCP) there. The other services use random ports: you see them in *Settings*, *Advanced settings*, *Ports*.

Next: [First setup and signing in](03-setup.md)

## Without internet on the server

When the server cannot reach GitHub, use the offline bundle. It is one file with everything inside.

1. On a computer with internet, open the [releases page](https://github.com/kazempour-dev/rozaneh/releases) and download two files: `rozaneh-0.1.1-offline-linux-amd64.tar.gz` and `SHA256SUMS`. If the server has an ARM processor (`uname -m` prints `aarch64`), take `arm64` instead of `amd64`.
2. Compare the checksum of the file with its line in `SHA256SUMS`. They must be the same.

   Windows (PowerShell):

   ```powershell
   Get-FileHash rozaneh-0.1.1-offline-linux-amd64.tar.gz
   ```

   macOS and Linux:

   ```bash
   shasum -a 256 rozaneh-0.1.1-offline-linux-amd64.tar.gz
   ```

3. Copy the file to the server, from your own computer:

   ```bash
   scp rozaneh-0.1.1-offline-linux-amd64.tar.gz root@203.0.113.10:/root/
   ```

4. On the server, unpack it and start the installation:

   ```bash
   mkdir -p /root/rozaneh-setup
   tar -xzf /root/rozaneh-0.1.1-offline-linux-amd64.tar.gz -C /root/rozaneh-setup --strip-components=1
   bash /root/rozaneh-setup/install.sh
   ```

If the server cannot find its own public address, it says so. Then add it: `bash /root/rozaneh-setup/install.sh --address 203.0.113.10`.

### Checking the signature by hand

The checksum shows that the file is not damaged. The signature shows that it really comes from this project. If you have the program [cosign](https://docs.sigstore.dev/cosign/system_config/installation/), download `SHA256SUMS.sigstore.json` too and run:

```bash
cosign verify-blob --bundle SHA256SUMS.sigstore.json \
  --certificate-identity https://github.com/kazempour-dev/rozaneh/.github/workflows/release.yml@refs/tags/v0.1.1 \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  SHA256SUMS
```

It must print `Verified OK`.

## Options

Most people need none. Add them at the end of the command:

| Option | Meaning |
|---|---|
| `--address 203.0.113.10` | the public address, if it is not found |
| `--port 8444` | the port of the panel (otherwise random) |
| `--username NAME` | your username (otherwise the installation asks) |
| `--self-signed` | do not ask for a trusted certificate |
| `--database postgres://...` | PostgreSQL instead of the built-in SQLite |
| `--restore FILE` | bring back a backup: see [Care](09-care.md) |

Running the installation a second time repairs an installation. It keeps your users and settings.
