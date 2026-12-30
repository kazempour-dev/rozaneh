# Security

## Report a problem

Please do not write about a security problem in a public issue. Use **Report a vulnerability** on the [Security page](https://github.com/kazempour-dev/rozaneh/security) of this repository. Only the maintainers can read it there.

Write what you did, what happened, and the output of `rozaneh version`. Remove addresses, links and names of real users first.

You get an answer as soon as a maintainer has read it. We publish a fix together with a description of the problem, and we name you if you like.

## Supported versions

Only the newest release gets fixes.

## What we want to hear about

Everything that breaks a promise of the [threat model](docs/THREAT_MODEL.md), above all:

- an address, a visited site or a DNS query of a user that is stored or logged
- a VPN user who reaches the server itself, a private network or another user
- access to the panel without signing in, or to more than a token allows
- a way from the panel or a server in Iran to root on the server abroad
- a release, bundle or update that is accepted without a valid signature
- anything that lets an outsider tell from one request that Rozaneh runs on a server

It is known, and not a vulnerability, that a censor can block addresses or recognise that encrypted traffic flows.

## Check a release

Releases are built and signed by the public workflow of this repository, without a key that anybody holds. [The installation guide](docs/en/02-install.md#checking-the-signature-by-hand) shows the check; the installer does it by itself.
