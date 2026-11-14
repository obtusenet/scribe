# The Debian package for scribe

The `debian/` directory for Debian 13 (trixie), amd64.  It is kept here,
not at the root of the source, and `scripts/pkg-debian.sh` copies it into
the unpacked tarball, with a `debian/changelog` written for the version.

## Building

```
make distfile
make pkg-debian          # dist/debian-13/scribe_<v>_amd64.deb
make debian-check        # install it under systemd, in a container, and check it
```

- **The build.**  It runs in a `debian:trixie` container, as an
  ordinary user, with no network.  It uses Debian's own Go
  (`golang-go`, 1.24.4 in trixie, with `GOTOOLCHAIN=local`), so
  **`go.mod` must not ask for a newer Go than trixie has.**
- **The tests** run in `dh_auto_test`.
- **The binary** is PIE, linked with Debian's linker flags (relro,
  now).  `dh_dwz` is skipped: it cannot read Go's compressed DWARF.
- **lintian** runs with `--fail-on error,warning`.  The overrides in
  `scribe.lintian-overrides` say why each tag is wrong here.
- **`debian-systemd-check.sh`** installs the package in a trixie
  container that runs systemd as its init.  The container is privileged
  and is removed afterwards.  The script checks:
  - the user and the configuration's mode;
  - `systemd-analyze verify`;
  - the service, `scribe@`, and the FastCGI drop-in;
  - a publish through the hardening;
  - that a site outside `/var/lib/scribe` is refused;
  - remove and purge.

A test of unreleased work: `./scripts/predist.sh 0.20.0beta1`, then
`make pkg-debian debian-check VERSION=0.20.0beta1`.  The Debian
version is `0.20.0~beta1`, which sorts before `0.20.0`.

## What gets installed

```
/usr/bin/scribe
/etc/scribe/scribe.yaml                   a conffile; root:_scribe 0640 (postinst)
/usr/lib/systemd/system/scribe.service    installed, not enabled or started
/usr/lib/systemd/system/scribe@.service   one more instance per /etc/scribe/<name>.yaml
/usr/share/man/man{1,5,8}/scribe*
/usr/share/doc/scribe/                    README.Debian, README, AGENTS-content, copyright,
                                          THIRD-PARTY-NOTICES, sbom.spdx.json, examples/
```

- **The user.**  `postinst` makes `_scribe` (uid and gid 620, or
  another free system id if 620 is taken), with `/var/lib/scribe` as
  its home, mode 0755 so the proxy can read the built site.
- **purge** removes the user and the configuration, and keeps the sites.
- **`copyright`** is DEP-5.  The vendored Go modules have their own
  stanzas, and the client bundle points at `THIRD-PARTY-NOTICES`.

<!-- Copyright (c) 2026 Obtuse Networking LLC
     SPDX-License-Identifier: MIT -->
