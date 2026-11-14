#!/bin/sh
# Copyright (c) 2026 Obtuse Networking LLC
# SPDX-License-Identifier: MIT
# Copy a built release and its OpenBSD port to a test box, install the
# package there, and restart the services.
#
#   ./scripts/deploy-box.sh code@host
#   SERVICES="scribe scribe2" ./scripts/deploy-box.sh code@host
#
# The release must already be tagged and the distfile made, because the
# port builds from the tarball, not from this working tree:
#
#   make distfile          # writes dist/scribe-<version>.tar.gz
#   make deploy-box BOX=code@host
#
# The box's port directory is a COPY of packaging/openbsd/, not a
# checkout: this script is what keeps the two the same.  It uses doas on
# the box, which the box's user must be allowed to run without a
# password.
set -eu
cd "$(dirname "$0")/.."

BOX=${1:-${BOX:-}}
if [ -z "$BOX" ]; then
	echo "usage: $0 user@host" >&2
	exit 2
fi

VERSION=$(sed -n 's/^var Version = "\(.*\)"$/\1/p' internal/version/version.go)
if [ -z "$VERSION" ]; then
	echo "the version could not be read from internal/version/version.go" >&2
	exit 1
fi

TARBALL="dist/scribe-$VERSION.tar.gz"
if [ ! -f "$TARBALL" ]; then
	echo "$TARBALL is missing; run make distfile first" >&2
	exit 1
fi

for f in Makefile distinfo modules.inc pkg/DESCR pkg/PLIST pkg/README pkg/scribe.rc; do
	if [ ! -f "packaging/openbsd/$f" ]; then
		echo "packaging/openbsd/$f is missing" >&2
		exit 1
	fi
done

SERVICES=${SERVICES:-scribe}

STAGE=/tmp/scribe-port-$VERSION
ssh "$BOX" "rm -rf $STAGE && mkdir -p $STAGE/pkg"
scp -q "$TARBALL" "$BOX:/tmp/scribe-$VERSION.tar.gz"
scp -q packaging/openbsd/Makefile packaging/openbsd/distinfo \
	packaging/openbsd/modules.inc "$BOX:$STAGE/"
scp -q packaging/openbsd/pkg/DESCR packaging/openbsd/pkg/PLIST \
	packaging/openbsd/pkg/README packaging/openbsd/pkg/scribe.rc \
	"$BOX:$STAGE/pkg/"

ssh "$BOX" "doas install -m 0644 /tmp/scribe-$VERSION.tar.gz /usr/ports/distfiles/ && \
	doas install -m 0644 $STAGE/Makefile /usr/ports/www/scribe/Makefile && \
	doas install -m 0644 $STAGE/distinfo /usr/ports/www/scribe/distinfo && \
	doas install -m 0644 $STAGE/modules.inc /usr/ports/www/scribe/modules.inc && \
	doas install -m 0644 $STAGE/pkg/DESCR /usr/ports/www/scribe/pkg/DESCR && \
	doas install -m 0644 $STAGE/pkg/PLIST /usr/ports/www/scribe/pkg/PLIST && \
	doas install -m 0644 $STAGE/pkg/README /usr/ports/www/scribe/pkg/README && \
	doas install -m 0644 $STAGE/pkg/scribe.rc /usr/ports/www/scribe/pkg/scribe.rc"

# The port runs the tests as part of the build, so this is where a
# broken release stops.
ssh -t "$BOX" "cd /usr/ports/www/scribe && doas make install"

# Installing the package replaces the binary, but a running process
# keeps the old one.  rcctl restart does not start a stopped service, so
# each one is started and then checked.
for svc in $SERVICES; do
	ssh -t "$BOX" "doas rcctl restart $svc || doas rcctl start $svc; doas rcctl check $svc"
done

ssh "$BOX" "/usr/local/sbin/scribe version"
