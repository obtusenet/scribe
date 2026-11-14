# The FreeBSD port for scribe

`www/scribe` for FreeBSD 15, built with `USES=go:1.24+,modules` from
the tarball `make distfile` writes.  The Go modules are vendored
(`-mod=vendor`, `GOPROXY=off`), so the build needs no network.
`make distfile` writes `distinfo` here as well, and refuses to run
when `DISTVERSION` names another version than
`internal/version/version.go`.

## Building

```
make distfile
make pkg-freebsd FBSDBOX=user@host
```

`scripts/pkg-freebsd.sh` builds in an overlay, `~/scribe-port` on the
box, as the box's user, and never changes `/usr/ports`.  The overlay
has its own distfiles, work, packages and options directories.  It also
has its own `UIDs` and `GIDs` files with `_scribe` (620), which
`UID_FILES` and `GID_FILES` add to the tree's.  The script:
- runs `portlint -AC`;
- builds the package with `DEVELOPER=yes`, which runs stage-qa;
- runs the tests in `pre-build`;
- brings the package back to `dist/freebsd-<release>/`.

To use the overlay by hand: `. ~/scribe-port/env.sh`, then
`cd ~/scribe-port/www/scribe && make ...`.

A test of unreleased work: `./scripts/predist.sh 0.20.0beta1`, then
`make pkg-freebsd BOX=... VERSION=0.20.0beta1`.  The overlay's copy of
the Makefile is given that `DISTVERSION`, and FreeBSD makes it
`0.20.0.b1`, which sorts before `0.20.0`.

## What gets installed

```
/usr/local/sbin/scribe
/usr/local/etc/rc.d/scribe               the rc script (files/scribe.in)
/usr/local/etc/scribe/scribe.yaml         from scribe.yaml.sample; root:_scribe 0640
/usr/local/www/scribe/                    the sites' directory, _scribe's
/usr/local/share/man/man{1,5,8}/scribe*
/usr/local/share/doc/scribe/              (DOCS) README, AGENTS-content, LICENSE,
                                          THIRD-PARTY-NOTICES, sbom.spdx.json
/usr/local/share/examples/scribe/         (EXAMPLES) the sample, proxies, hooks, themes
```

It depends on `devel/git`.

## The rc script

- `scribe_enable`, `scribe_config`, and `scribe_profiles` for more
  instances.  Each profile reads `/usr/local/etc/scribe/<name>.yaml`
  and has its own `scribe_<name>_enable` and `scribe_<name>_config`.
- It runs as `_scribe` under `daemon(8)`, with a pid file per
  instance in `/var/run/scribe`.
- Its output goes to syslog, `daemon.info`, which is
  `/var/log/daemon.log`.
- Its PATH includes `/usr/local/bin` (`scribe_env`).  rc's own PATH
  does not, and without it scribe could not find git: a publish failed
  with "write failed" the first time this was tried.

## Checks

On FreeBSD 15.1 (2026-11-13):
- `portlint` gives no warnings but its advice to set DEVELOPER;
  stage-qa is clean;
- `pkg add` makes the user, the configuration and the directory;
- `scribe init` as `_scribe`, then `service scribe start`: it runs
  as `_scribe`, the editor answers, and a publish builds the site;
- a second instance from `scribe_profiles`;
- `pkg delete` keeps an edited configuration and the sites.

What the test made was removed from the box afterwards: the user, the
configuration and `rc.conf` lines.  The overlay stays.

<!-- Copyright (c) 2026 Obtuse Networking LLC
     SPDX-License-Identifier: MIT -->
