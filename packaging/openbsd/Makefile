# Copyright (c) 2026 Obtuse Networking LLC
# SPDX-License-Identifier: MIT

COMMENT =	WYSIWYG editor and static site generator

# The source is the tarball each GitHub release carries (SITES),
# made by scripts/mkdistfile.sh; make fetch downloads it.  A version not
# released yet builds from a tarball dropped into the distfiles directory
# instead, which is what scripts/pkg-openbsd.sh does:
#
#	make distfile
#	cp dist/scribe-<version>.tar.gz /usr/ports/distfiles/
#	cd /usr/ports/www/scribe && make install
#
# The Go dependencies are vendored in the repository and the built client
# bundle is committed with it, so the port builds without network access.

DISTNAME =	scribe-0.30.0
PKGNAME =	${DISTNAME}

# No REVISION yet.  A REVISION is for a change to the CONTENTS of a
# package whose version stays the same: the ports framework refuses to
# replace a package whose file list differs otherwise, and answers
# "Error: change in plist" and stops.
#
# The file list does change between releases here — 0.11.0 installed a
# document that 0.10.1 did not — but the version goes up with it, which
# gives a new package name, and that is what makes the change
# installable.  A REVISION belongs to the day a release is rebuilt
# without its version changing.

CATEGORIES =	www devel
HOMEPAGE =	https://github.com/obtusenet/scribe/

# The person responsible for the port.
MAINTAINER =	Code <code@obtusenet.com>

# MIT (LICENSE); what it contains from other projects is MIT, BSD or
# Apache (THIRD-PARTY-NOTICES, sbom.spdx.json).
PERMIT_PACKAGE =	Yes

WANTLIB =	c pthread

# scribe runs the git program for every change it makes.
RUN_DEPENDS =	devel/git

# The Go toolchain. Building Go from the ports takes a while; an
# installed package is faster: pkg_add go.
MODULES =	lang/go
MODGO_VERSION =	0.30.0
# The module path, kept here because the -X flag needs it and the line
# would otherwise be too long for the ports tree.
MODNAME =	github.com/obtusenet/scribe
MODGO_LDFLAGS =	-X ${MODNAME}/internal/version.Version=${MODGO_VERSION}

# The source is the release's tarball (make distfile), with the Go
# modules vendored, not fetched through the module proxy.  It is unpacked into the Go workspace
# the framework sets up, so the build finds the vendored dependencies.
# MODGO_SUBDIR is left at its default, which is the directory the tarball
# unpacks into.
ALL_TARGET =	scribe
SITES =		https://github.com/obtusenet/scribe/releases/download/v${MODGO_VERSION}/
DISTFILES =	${DISTNAME}.tar.gz

# The Go toolchain on OpenBSD is trimmed: it needs GOROOT in the
# environment, and it can only work that out when it is started with its
# full path.  The ports framework builds with a cleared environment, so
# GOROOT is resolved here, where the environment is still intact.
GOROOT_LOCAL !=	go env GOROOT

# GO111MODULE=on is not optional.  The framework's MAKE_ENV sets
# GO111MODULE=off, which puts the build in GOPATH mode; there go.mod is
# ignored, and with it the ServeMux's method patterns ("GET /api/pages")
# stop matching -- every API route then answers 404 while the editor
# still loads.  The test run below catches exactly that.
GOENV =	${SETENV} ${MAKE_ENV} PATH=${PATH} GOROOT=${GOROOT_LOCAL} \
	GO111MODULE=on GOFLAGS=-mod=vendor GOPROXY=off

# The tests run as part of the build: they are what catches a build that
# compiles but does not work.  The framework's own test phase is not
# wired up to the modgo targets, so they are run here instead.
do-build:
	cd ${WRKSRC} && ${GOENV} CGO_ENABLED=1 go test ./...
	cd ${WRKSRC} && ${GOENV} go build -o ${WRKBUILD}/scribe \
		-ldflags "${MODGO_LDFLAGS}" ./cmd/scribe
	# The member service keeps its members in SQLite (go-sqlite3),
	# which is C: it needs cgo, and the base system's cc.
	cd ${WRKSRC} && ${GOENV} CGO_ENABLED=1 go build \
		-o ${WRKBUILD}/scribe-members \
		-ldflags "${MODGO_LDFLAGS}" ./cmd/scribe-members
	sh ${WRKSRC}/scripts/sample-members-config.sh \
		${LOCALSTATEDIR}/www/run/scribe/members.sock \
		${LOCALSTATEDIR}/www/scribe/content \
		${LOCALSTATEDIR}/www/scribe/db/members.db \
		${SYSCONFDIR}/scribe > ${WRKBUILD}/members.yaml
	# The sample configuration: the one scribe init writes, with this
	# system's paths in it.
	sh ${WRKSRC}/scripts/sample-config.sh 127.0.0.1:8080 \
		${LOCALSTATEDIR}/www/scribe/content \
		${LOCALSTATEDIR}/www/scribe/site-out > ${WRKBUILD}/scribe.yaml

do-test:
	cd ${WRKSRC} && ${GOENV} CGO_ENABLED=1 go test ./...

# The user.  pkg_create refuses the PLIST's @newuser and @newgroup unless
# _scribe is in the ports tree's user.list, and it is not upstream, so
# its line is added here when it is missing; an update of the ports tree
# takes it out again.  The framework does not let a port define
# pre-package, so this is pre-fake, which runs as root before the fake
# install and the package.  It refuses if 620 or _scribe is already
# someone else's.
SCRIBE_ID =	620
USER_LIST =	${PORTSDIR}/infrastructure/db/user.list
# Ours, and anything that would clash with it.
SCRIBE_SP =	[[:space:]]
USER_OURS =	^${SCRIBE_ID}${SCRIBE_SP}+_scribe${SCRIBE_SP}+_scribe${SCRIBE_SP}
USER_CLASH =	^${SCRIBE_ID}${SCRIBE_SP}|${SCRIBE_SP}_scribe${SCRIBE_SP}

pre-fake:
	@u=${USER_LIST}; \
	if grep -Eq '${USER_OURS}' $$u; then \
		:; \
	elif grep -Eq '${USER_CLASH}' $$u; then \
		echo >&2 "Error: ${SCRIBE_ID} or _scribe is taken in $$u:"; \
		grep -E '${USER_CLASH}' $$u >&2; \
		exit 1; \
	else \
		printf '%s\t_scribe\t\t_scribe\t\t%s\n' \
		    ${SCRIBE_ID} ${PKGPATH} >>$$u; \
		echo "===>  Registered _scribe (${SCRIBE_ID}) in $$u"; \
	fi

# Where the documents are installed.  The variable keeps the install
# lines short: the tree's own checker complains about a line over 80
# characters, and the paths are long.
DOCDIR =	${PREFIX}/share/doc/scribe
EXDIR =		${PREFIX}/share/examples/scribe

do-install:
	${INSTALL_PROGRAM} ${WRKBUILD}/scribe ${PREFIX}/sbin/scribe
	${INSTALL_PROGRAM} ${WRKBUILD}/scribe-members ${PREFIX}/sbin/scribe-members
	${INSTALL_DATA_DIR} ${DOCDIR}
	${INSTALL_DATA} ${WRKSRC}/README.md ${DOCDIR}/README.md
	${INSTALL_DATA} ${WRKSRC}/docs/AGENTS-content.md ${DOCDIR}/AGENTS-content.md
	${INSTALL_DATA} ${WRKSRC}/LICENSE ${DOCDIR}/LICENSE
	${INSTALL_DATA} ${WRKSRC}/THIRD-PARTY-NOTICES ${DOCDIR}/THIRD-PARTY-NOTICES
	${INSTALL_DATA} ${WRKSRC}/sbom.spdx.json ${DOCDIR}/sbom.spdx.json
	# Examples: for the administrator to copy, if they want one.  None is
	# installed into a site or a configuration.
	${INSTALL_DATA_DIR} ${EXDIR} ${EXDIR}/hooks ${EXDIR}/signet ${EXDIR}/web-servers \
	    ${EXDIR}/mail
	${INSTALL_DATA} ${WRKSRC}/examples/web-servers/Caddyfile ${EXDIR}/web-servers/Caddyfile
	${INSTALL_DATA} ${WRKSRC}/examples/web-servers/Caddyfile-levels ${EXDIR}/web-servers/Caddyfile-levels
	${INSTALL_DATA} ${WRKSRC}/examples/web-servers/nginx-levels.conf ${EXDIR}/web-servers/nginx-levels.conf
	${INSTALL_DATA} ${WRKSRC}/examples/web-servers/httpd-levels.conf ${EXDIR}/web-servers/httpd-levels.conf
	${INSTALL_DATA} ${WRKSRC}/examples/web-servers/nginx.conf ${EXDIR}/web-servers/nginx.conf
	${INSTALL_DATA} ${WRKSRC}/examples/web-servers/httpd.conf ${EXDIR}/web-servers/httpd.conf
	# The sample configuration; @sample copies it to ${SYSCONFDIR}.
	${INSTALL_DATA} ${WRKBUILD}/scribe.yaml ${EXDIR}/scribe.yaml
	${INSTALL_DATA} ${WRKBUILD}/members.yaml ${EXDIR}/members.yaml
	# The hooks keep their execute bit, so a copy of one is a hook.
	cd ${WRKSRC}/examples/hooks && ${INSTALL_SCRIPT} run-parts \
	    pre-publish-check pre-publish-image-sizes post-publish-notify \
	    post-build-search-index post-build-pagefind ${EXDIR}/hooks/
	${INSTALL_DATA} ${WRKSRC}/examples/hooks/site-search.js ${EXDIR}/hooks/
	${INSTALL_SCRIPT} ${WRKSRC}/examples/mail/mail-check ${EXDIR}/mail/
	${INSTALL_DATA} ${WRKSRC}/examples/mail/README ${EXDIR}/mail/
	${INSTALL_SCRIPT} ${WRKSRC}/examples/signet/signet-claims-roles.sh \
	    ${WRKSRC}/examples/signet/signet-theme.sh ${EXDIR}/signet/
	${INSTALL_DATA} ${WRKSRC}/examples/signet/scribe-roles.csv \
	    ${WRKSRC}/examples/signet/signet-members.yaml ${EXDIR}/signet/
	cd ${WRKSRC}/examples && \
	    find apps themes membership -type d -exec ${INSTALL_DATA_DIR} ${EXDIR}/{} \; && \
	    find apps themes membership -type f -exec ${INSTALL_DATA} {} ${EXDIR}/{} \;
	${INSTALL_SCRIPT} ${WRKSRC}/examples/membership/hooks/populi-levels \
	    ${WRKSRC}/examples/membership/hooks/populi-mail ${EXDIR}/membership/hooks/
	${INSTALL_MAN} ${WRKSRC}/man/scribe.1 ${PREFIX}/man/man1
	${INSTALL_MAN} ${WRKSRC}/man/scribe-content.5 ${PREFIX}/man/man5
	${INSTALL_MAN} ${WRKSRC}/man/scribe-themes.5 ${PREFIX}/man/man5
	${INSTALL_MAN} ${WRKSRC}/man/scribe-addons.5 ${PREFIX}/man/man5
	${INSTALL_MAN_DIR} ${PREFIX}/man/man7
	${INSTALL_MAN} ${WRKSRC}/man/scribe-membership.7 ${PREFIX}/man/man7
	${INSTALL_MAN} ${WRKSRC}/man/scribe-api.8 ${PREFIX}/man/man8
	${INSTALL_MAN} ${WRKSRC}/man/scribe-build.8 ${PREFIX}/man/man8
	${INSTALL_MAN} ${WRKSRC}/man/scribe-hooks.8 ${PREFIX}/man/man8
	${INSTALL_MAN} ${WRKSRC}/man/scribe-init.8 ${PREFIX}/man/man8
	${INSTALL_MAN} ${WRKSRC}/man/scribe-members.8 ${PREFIX}/man/man8
	${INSTALL_MAN} ${WRKSRC}/man/scribe-page-ids.8 ${PREFIX}/man/man8
	${INSTALL_MAN} ${WRKSRC}/man/scribe-serve.8 ${PREFIX}/man/man8

.include "modules.inc"
.include <bsd.port.mk>
