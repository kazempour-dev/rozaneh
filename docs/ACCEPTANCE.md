# Acceptance for v0.1.0

Every line needs evidence: the command and its result.

- [ ] CI is green on the released commit, and all tests in section 13 pass
- [ ] Release files install on a clean system for every target OS
- [ ] From a clean server to a first connected test client: one command, three
      answers, one link
- [ ] Every `v0.1.0` service moves data with a real client
- [ ] Two servers join in both directions, online and offline
- [ ] Failover works in every simulated condition that leaves a working path
- [ ] The DNS-only test passes with a generated SlipNet profile
- [ ] The shutdown kit opens and is usable with no network
- [ ] Hidden mode blocks direct access to the origin
- [ ] Update, rollback, backup, restore and uninstall pass
- [ ] The privacy test passes
- [ ] No open high or critical finding from scans or your own review
- [ ] Password, TOTP, passkey and recovery sign-in pass
- [ ] Every page works in both languages, both themes and phone width, and
      matches its mockup
- [ ] Every setting has inline help in both languages, every service page starts
      with its three-line guide, defaults are labelled and can be restored, and
      the measured install time (2 vCPU / 4 GB) is in both READMEs
- [ ] All guides exist in both languages and match real behaviour
- [ ] `v0.1.0` pre-release is published
