# Copyright (c) 2026 Obtuse Networking LLC
# SPDX-License-Identifier: MIT
#
# The FreeBSD port of scribe.  It builds from the tarball make distfile
# writes, which each GitHub release carries; scripts/pkg-freebsd.sh puts
# it in DISTDIR, so an unpublished version builds too.  The Go modules are vendored and the
# client is built, so the build needs no network.  The tests run before
# the build, as in the other packages.

PORTNAME=	scribe
DISTVERSION=	0.30.0
CATEGORIES=	www
# The release's tarball, the same file distinfo was made from.
MASTER_SITES=	https://github.com/obtusenet/scribe/releases/download/v${DISTVERSION}/

MAINTAINER=	code@obtusenet.com
COMMENT=	WYSIWYG editor and static site generator
WWW=		https://github.com/obtusenet/scribe/

LICENSE=	MIT
LICENSE_FILE=	${WRKSRC}/LICENSE

# scribe runs the git program for every change it makes.
RUN_DEPENDS=	git:devel/git
# The tests run git and the hooks' sh.
BUILD_DEPENDS=	git:devel/git

USES=		go:1.24+,modules
USE_RC_SUBR=	scribe scribe_members

# scribe-members keeps its members in SQLite (go-sqlite3, C): it is
# built with cgo, which the go framework has on.
GO_TARGET=	./cmd/scribe:${PREFIX}/sbin/scribe \
		./cmd/scribe-members:${PREFIX}/sbin/scribe-members
GO_BUILDFLAGS=	-mod=vendor \
		-ldflags "-X github.com/obtusenet/scribe/internal/version.Version=${DISTVERSION}"
GO_TESTFLAGS=	-mod=vendor

USERS=		_scribe
GROUPS=		_scribe

SUB_FILES=	pkg-message
SUB_LIST=	SCRIBE_USER=${USERS}

PORTDOCS=	AGENTS-content.md LICENSE README.md THIRD-PARTY-NOTICES \
		sbom.spdx.json
PORTEXAMPLES=	*

OPTIONS_DEFINE=	DOCS EXAMPLES

# The Go cache is in the work directory: the build may run as an
# ordinary user, whose home the framework does not let it write to.
MAKE_ENV+=	GOPROXY=off GOTOOLCHAIN=local GOFLAGS=-mod=vendor

# The tests are part of the build: a build that compiles but does not
# work is never packaged.
pre-build:
	cd ${WRKSRC} && ${SETENV} ${MAKE_ENV} ${GO_ENV} ${GO_CMD} test ${GO_TESTFLAGS} ./...

post-build:
	${SH} ${WRKSRC}/scripts/sample-config.sh 127.0.0.1:8080 \
		${PREFIX}/www/scribe/content ${PREFIX}/www/scribe/site-out \
		> ${WRKDIR}/scribe.yaml
	${SH} ${WRKSRC}/scripts/sample-members-config.sh 127.0.0.1:9095 \
		${PREFIX}/www/scribe/content ${PREFIX}/www/scribe/db/members.db \
		${PREFIX}/etc/scribe > ${WRKDIR}/members.yaml

post-install:
	${MKDIR} ${STAGEDIR}${PREFIX}/etc/scribe ${STAGEDIR}${PREFIX}/www/scribe
	${INSTALL_DATA} ${WRKDIR}/scribe.yaml ${STAGEDIR}${PREFIX}/etc/scribe/scribe.yaml.sample
	${INSTALL_DATA} ${WRKDIR}/members.yaml ${STAGEDIR}${PREFIX}/etc/scribe/members.yaml.sample
.for m in scribe.1 scribe-content.5 scribe-themes.5 scribe-addons.5 scribe-membership.7 scribe-api.8 \
	scribe-build.8 scribe-hooks.8 scribe-init.8 scribe-members.8 scribe-page-ids.8 \
	scribe-serve.8
	${INSTALL_MAN} ${WRKSRC}/man/${m} ${STAGEDIR}${PREFIX}/share/man/man${m:E}
.endfor

post-install-DOCS-on:
	${MKDIR} ${STAGEDIR}${DOCSDIR}
	cd ${WRKSRC} && ${INSTALL_DATA} README.md LICENSE THIRD-PARTY-NOTICES \
		sbom.spdx.json docs/AGENTS-content.md ${STAGEDIR}${DOCSDIR}

post-install-EXAMPLES-on:
	${MKDIR} ${STAGEDIR}${EXAMPLESDIR}/hooks ${STAGEDIR}${EXAMPLESDIR}/signet \
		${STAGEDIR}${EXAMPLESDIR}/web-servers ${STAGEDIR}${EXAMPLESDIR}/mail
	${INSTALL_DATA} ${WRKDIR}/scribe.yaml ${STAGEDIR}${EXAMPLESDIR}
	${INSTALL_DATA} ${WRKSRC}/examples/web-servers/Caddyfile \
		${WRKSRC}/examples/web-servers/Caddyfile-levels \
		${WRKSRC}/examples/web-servers/nginx.conf \
		${WRKSRC}/examples/web-servers/nginx-levels.conf \
		${WRKSRC}/examples/web-servers/httpd-levels.conf ${STAGEDIR}${EXAMPLESDIR}/web-servers
	cd ${WRKSRC}/examples/hooks && ${INSTALL_SCRIPT} run-parts \
		pre-publish-check pre-publish-image-sizes post-publish-notify \
		post-build-search-index post-build-pagefind ${STAGEDIR}${EXAMPLESDIR}/hooks
	${INSTALL_DATA} ${WRKSRC}/examples/hooks/site-search.js ${STAGEDIR}${EXAMPLESDIR}/hooks
	${INSTALL_SCRIPT} ${WRKSRC}/examples/mail/mail-check ${STAGEDIR}${EXAMPLESDIR}/mail
	${INSTALL_DATA} ${WRKSRC}/examples/mail/README ${STAGEDIR}${EXAMPLESDIR}/mail
	${INSTALL_SCRIPT} ${WRKSRC}/examples/signet/signet-claims-roles.sh \
		${WRKSRC}/examples/signet/signet-theme.sh ${STAGEDIR}${EXAMPLESDIR}/signet
	${INSTALL_DATA} ${WRKSRC}/examples/signet/scribe-roles.csv \
		${WRKSRC}/examples/signet/signet-members.yaml ${STAGEDIR}${EXAMPLESDIR}/signet
	cd ${WRKSRC}/examples && ${COPYTREE_SHARE} "apps themes membership" ${STAGEDIR}${EXAMPLESDIR}
	${INSTALL_SCRIPT} ${WRKSRC}/examples/membership/hooks/populi-levels \
		${WRKSRC}/examples/membership/hooks/populi-mail ${STAGEDIR}${EXAMPLESDIR}/membership/hooks

.include <bsd.port.mk>
