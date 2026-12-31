# Decisions

Short records of choices that the brief left open, newest last.

1. **Test bench in virtual machines.** `bench/vm.sh` boots a cloud image with KVM as an ordinary user. Inside it, systemd containers play client, edge, exit, resolver and CDN. The computer's own network, firewall and services stay untouched, and the kernel features needed by netem, nftables and VPN interfaces are really there. They run on the computer of the developer, not on GitHub: one run takes about an hour.
2. **A root agent and an unprivileged panel.** The panel runs as the user `rozaneh`. A small root agent listens on a Unix socket and accepts typed operations only. The same agent serves the edge.
3. **systemd credentials for secrets.** Core configurations belong to root and reach a core through `LoadCredential`, so no other service can read them.
4. **Go types are the API schema.** Handlers are typed with huma, which writes OpenAPI 3.1; the TypeScript client is generated from it. One source, checked in CI.
5. **One archive for each architecture.** A release archive holds Rozaneh and every core. A new server downloads one signed file, and the pinned SHA-256 of each core is checked again at installation. The offline bundle adds the distribution packages.
6. **OpenVPN and ocserv come from the distribution.** They then get security updates with the system. The other cores are pinned by us.
7. **Tunnels carry one TCP stream type.** Each tunnel driver only has to offer a local TCP entry on the edge that ends at the exit's ingress. A short header names the service, so adding a service never changes a tunnel. UDP services travel in length-prefixed frames inside a stream of their own. This costs some latency under loss, and it makes every tunnel able to carry every service.
8. **rathole always dials from the exit to the edge.** Its design exposes the services of the dialling side, so that is the only direction that fits. GOST works in both directions; Hysteria 2 and the DNS path dial from the edge.
9. **Own proxy behind the DNS path.** A small SOCKS5 server refuses private destinations after name resolution, counts traffic for each user, and shapes heavy flows in shutdown mode. No upstream core does all three.
10. **DNSTT is built from the author's source release**, because no official binaries exist. VayDNS's compatibility flag is deprecated. A small DNS router on port 53 sends each domain to the right server.
11. **AmneziaWG in user space.** `amneziawg-go` needs no kernel module and works on every target. The agent configures it through its control socket.
12. **CI reports through a branch.** The repository is private and no API token is available here, so the workflow writes its result to the branch `ci-status`, which can be read over SSH.
13. **Pairing codes have 12 characters**, not the 8 of the mockup: one for the version, two for the checksum and nine random ones (45 bits). They are pasted, not typed, and wrong tries are limited.
14. **Lasting certificate for services.** Trojan, Hysteria 2 and OpenConnect use a self-signed certificate with a random neutral name, which generated links pin. When the panel has a domain with a trusted certificate, they use that one.
15. **The reply code carries the edge's public key**, not only its hash. The exit then verifies the edge with ordinary TLS validation against exactly this key, without any switched-off check.
16. **One long request keeps edges up to date.** An edge asks for its configuration over mutual TLS and the exit holds the answer until something changes. When the exit dials, the same protocol runs over the reversed connection. Every edge also listens, so an exit that has moved can call its edges.
17. **Connect pages are not offered under the address of an edge**, because the certificate would not match and the edge would see the page address.
18. **Backup format.** The database tables stay sealed, and age encrypts them together with the master key under a password. The same file fits SQLite and PostgreSQL.
19. **The newest version is read from the file `VERSION` on the main branch**, because GitHub's "latest" ignores pre-releases.
20. **Own mirrors sign with their own ECDSA key.** Official releases are checked with cosign against the identity of the release workflow. An owner of a mirror cannot have that identity, so the installer takes the mirror's public key.
21. **Terminal messages have both languages**, one below the other, in `internal/console/text`. A terminal cannot be asked for its language reliably.
22. **One VayDNS process for each domain.** The released server takes one domain. Each process has a loopback address of its own.
23. **The agent keeps write access to the system**, because it installs packages and units. It still loses the capabilities that it does not need, and it accepts typed operations only.
24. **Core services cannot reach the system log.** ocserv writes client addresses to syslog even at log level 0; the privacy test found it. The units of all cores hide the sockets of the journal, so no setting or later version of a core can bring addresses into the log. The price: problems of a core show only as "does not run" in the panel.
25. **The licence list is generated.** `make generate` writes `THIRD_PARTY.md` with the texts of everything inside the program, and CI refuses an old one.
26. **Pictures come from the demo.** `make pictures` runs the real panel with invented users, so pictures never show a real server and can be renewed at any time.
27. **A release is installed before it is published.** The release workflow installs its own files on clean systems of every kind, for both processors, and publishes only when that works.
28. **The offline bundle is a package source with every dependency.** At first it held only the packages that the system of the build lacked, and the first run of the release workflow failed: a server with older libraries needs more. Now apt takes from the bundle what the server lacks. It costs about 15 MB for each distribution.
29. **The edge's domain is served by the exit.** Token, certificate and key stay abroad, and the edge relays ciphertext as before. A seized edge gives away the name of the domain, but no key. This also relaxes decision 17: a personal page can pass through an edge behind its own domain, because the certificate then matches and the edge cannot read the page address.
30. **BBR on both servers.** In a virtual machine with 100 ms of delay and 3 % loss, one connection moved 1 Mbit/s with cubic and 58 Mbit/s with BBR. It is part of the kernels of all supported systems and needs no other program.
31. **A failed connection raises a doubt, not an alarm.** New connections leave the path at once; running ones are cut only when an immediate probe confirms the failure.
32. **A menu instead of more commands.** `rozaneh` alone opens it at a terminal. The password itself cannot be shown again, because only its Argon2id hash is stored, so the menu makes a new one.
