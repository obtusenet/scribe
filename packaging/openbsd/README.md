# The OpenBSD port for scribe

This directory is an OpenBSD ports-tree port for
[scribe](../../README.md), the WYSIWYG editor and static site generator.
It is built for OpenBSD 7.9 and 8.0 from the same files.

## Why it builds from a tarball

The port builds from a tarball that the repository produces, and that
each GitHub release carries (`SITES` points there), rather than
from the module proxy the way most Go ports do:

```
make distfile          # writes dist/scribe-<version>.tar.gz and distinfo
```

The tarball contains exactly the tracked files, which is what a release
tarball should contain: the vendored Go dependencies and the built client
bundle are in it, so the port builds without network access, as the ports
framework requires.  `make distfile` refuses to run when the port's
`DISTNAME` or `MODGO_VERSION` names another version than
`internal/version/version.go`.

## Building

```
make distfile
make pkg-openbsd OBSDBOX=user@host       # an OpenBSD 7.9 or 8.0 box
```

`scripts/pkg-openbsd.sh` copies the tarball and this directory to the box
(`/usr/ports/www/scribe`), builds the package there with the tests, runs
`port-lib-depends-check`, and brings the package back to
`dist/openbsd-<release>/`.  It installs nothing.  The box's user needs
`doas` without a password.

A test of unreleased work:

```
./scripts/predist.sh 0.20.0beta1
make pkg-openbsd OBSDBOX=user@host VERSION=0.20.0beta1
```

The test version is set in the box's copy of the Makefile, never on
make's command line.  A variable given there is passed to the make of
every dependency too, and the git dependency then took the name scribe.

`make deploy-box TESTBOX=user@host` builds and installs the release on
a test box, and restarts its services.

## The user

The package makes `_scribe`, uid and gid 620, as `@newuser` and
`@newgroup`.  `pkg_create` refuses a user that is not in the ports
tree's `infrastructure/db/user.list`.  `_scribe` is not upstream, so the
port's `pre-fake` target adds its line to the tree's copy when it is
missing, before the fake install and the package (the framework does not
let a port define `pre-package`), and stops if 620 or `_scribe` is
already someone else's.  An update of the ports tree takes the line out
again; the next build puts it back.  The line, with the port's own
`PKGPATH`:

```
620	_scribe		_scribe		www/scribe
```

620 was free in both OpenBSD's and FreeBSD's lists on 2026-11-13.

## The build runs the tests

`do-build` runs `go test ./...` before it builds the binary, and the port
fails if they do not pass.  That is not decoration: the ports framework
sets `GO111MODULE=off` in the build environment, which puts the build in
GOPATH mode, where `go.mod` is ignored -- and with it the ServeMux's
method patterns (`GET /api/pages`) stop matching.  Every API route then
answers 404 while the editor shell still loads, which looks like a
working site with a broken editor.  The port therefore sets
`GO111MODULE=on` explicitly, and the test run is what would catch it if
that were ever lost.

## What gets installed

```
/usr/local/sbin/scribe                  the server, builder and scaffolder
/etc/rc.d/scribe                        the rc script (pkg/scribe.rc)
/etc/scribe.yaml                        the configuration, from the sample;
                                        root:_scribe 0640, kept when edited
/var/www/scribe/                        the sites' directory, _scribe's
/usr/local/man/man{1,5,8}/scribe*       the manual pages
/usr/local/share/doc/scribe/            README.md, AGENTS-content.md, LICENSE,
                                        THIRD-PARTY-NOTICES, sbom.spdx.json
/usr/local/share/doc/pkg-readmes/scribe what to do after installing (pkg/README)
/usr/local/share/examples/scribe/       for the administrator to copy:
  scribe.yaml                           the sample configuration
  hooks/, signet/, themes/              hooks, a signet claims hook, themes
  web-servers/                          Caddy, nginx and httpd configurations
```

It depends on `devel/git`: scribe runs git for every change.

## The rc script

Each instance reads the configuration file named after it.  `scribe`
reads `/etc/scribe.yaml`.  A second instance is a link,
`ln -s scribe /etc/rc.d/scribefcgi`, which reads `/etc/scribefcgi.yaml`.
The flags differ, so rc.subr tells the processes apart.  The name comes
from `$0`, or from rcctl's `_svc` when rcctl sources the script to read
its defaults.  The output goes to syslog, `daemon.info`, which is
`/var/log/daemon`.

A site set up before the package, with its own user, keeps that user
with `rcctl set <name> user <user>`; the pkg-readme says how.

## Checks

On OpenBSD 8.0 (2026-11-13):
- `portcheck` and `port-lib-depends-check` are clean;
- `pkg_add` on a box with no scribe makes the user, the rc script, the
  configuration and the directory;
- `scribe init` as `_scribe`, `rcctl enable` and `start`: it runs as
  `_scribe`, the editor answers, and a publish builds the site;
- a second instance by a link;
- `pkg_delete` keeps an edited configuration and the sites;
- a reinstall starts again.

OpenBSD 7.9 builds the same package.

## Changing the package

The file list of the package is `pkg/PLIST`.  When the installed files
change:

```
make update-plist      # on the box: regenerate pkg/PLIST
rm pkg/PLIST.orig      # acknowledge the change
```

and copy the result back here.  A change of contents without a change
of version needs `REVISION`: the framework refuses to replace a package
whose file list differs otherwise.

## Publishing it upstream

To turn this into a port in the OpenBSD ports tree, the changes needed:
- use the module proxy: set `MODGO_MODNAME` to `github.com/obtusenet/scribe`,
  drop `ALL_TARGET`, `MODGO_SUBDIR`, `SITES` and `DISTFILES`, and
  generate `modules.inc` with `make modgo-gen-modules`;
- register `_scribe` in `user.list` upstream, which gives it another
  uid;
- update `distinfo` with `make makesum`.

Until then the tarball route above is the supported one.

<!-- Copyright (c) 2026 Obtuse Networking LLC
     SPDX-License-Identifier: MIT -->
