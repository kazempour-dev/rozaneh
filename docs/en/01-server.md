# Choose a server and connect to it

A server is a computer that you rent by the month. It has no screen: you give it commands from your own computer.

**Before you rent one, read [Safety for you and your users](11-safety.md).** Whoever rents a server is known to the company that rents it out, and is responsible for what its users do. This matters most for a server in Iran.

## 1. What to rent

| | Smallest | Comfortable |
|---|---|---|
| Processors (vCPU) | 1 | 2 |
| Memory (RAM) | 1 GB | 2 to 4 GB |
| Disk | 10 GB | 20 GB |
| System | Ubuntu 26.04, 24.04 or 22.04, or Debian 12 | Ubuntu 24.04 |

- **Country:** outside Iran. Countries nearer to Iran usually answer faster.
- **Kind:** a VPS ("virtual private server"), sometimes called a "cloud server". Not "web hosting".
- **Clean:** use a server with nothing else on it. Rozaneh needs port 443 for itself.
- **Data:** look at how much traffic is included. An hour of video uses 1 to 3 GB, and it counts twice (in and out).
- **Terms:** some companies forbid VPN services. Read their terms first.

You do not need a server in Iran to start. You can [join one later](05-iran-server.md).

After you pay, the company gives you three things: an **IP address** such as `203.0.113.10`, a **username** (usually `root`) and a **password**. Some ask for an SSH key instead of a password; their site explains how to add one.

## 2. Open a terminal

SSH is an encrypted way to type commands on a distant computer. Every system has it already.

- **Windows 10 and 11:** press the Windows key, type `powershell` and press Enter.
- **macOS:** press Command and Space, type `terminal` and press Enter.
- **Linux:** open the program called Terminal.

## 3. Connect

Type this with the address of *your* server, and press Enter:

```bash
ssh root@203.0.113.10
```

The first time, you see something like this:

```text
The authenticity of host '203.0.113.10 (203.0.113.10)' can't be established.
ED25519 key fingerprint is SHA256:...
Are you sure you want to continue connecting (yes/no/[fingerprint])?
```

If your company shows the fingerprint of the server on its site, compare the two. Then type `yes` and press Enter.

Now type the password. **Nothing appears while you type.** This is normal. Press Enter at the end.

You are connected when the line begins with something like this:

```text
root@server:~#
```

From now on, what you type runs on the server. To leave, type `exit`.

If your username is not `root`, type `sudo -i` after you connect. It gives you full rights on your own server.

## 4. Make the server safer

Do these two things on the first day.

Set a long new password of your own:

```bash
passwd
```

Install the security updates of the system:

```bash
apt-get update && apt-get -y upgrade
```

## If it does not work

| You see | What to do |
|---|---|
| `Connection timed out` | Check the address. Is the server switched on in the panel of the company? Try another network. |
| `Connection refused` | The server is still starting. Wait two minutes. |
| `Permission denied` | The password is wrong. Copy it without spaces, or set a new one in the panel of the company. |

Next: [Install Rozaneh](02-install.md)
