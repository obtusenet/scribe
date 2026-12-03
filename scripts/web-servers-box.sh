#!/bin/sh
# Copyright (c) 2026 Obtuse Networking LLC
# SPDX-License-Identifier: MIT
#
# Run the web server check (scripts/web-servers-check.sh) with scribe
# built from this tree:
#
#   ./scripts/web-servers-box.sh user@host [server ...]   # an OpenBSD or FreeBSD box
#   ./scripts/web-servers-box.sh debian [server ...]      # a Debian 13 container
#
# A box needs the web servers installed (caddy and nginx; httpd is
# OpenBSD's own), curl and git, and doas for the box's user.  The
# container installs them from Debian's packages each time, so it
# needs the network.  Nothing is left behind on either.
#
# The members' examples are checked against a real signet, built from a
# signet checkout (SIGNET_SRC, ../signet by default, at 0.16.0 or
# later), and a real scribe-members from this tree.  Both need cgo
# (SQLite), so they are not cross-built: for the container they are
# built here, which must be Linux on amd64; for a box, signet's
# committed tree and this tree's sources are sent and built there, which
# needs Go on the box.  Without a checkout, or without Go on the box,
# the check says it skipped the levels.
set -eu
cd "$(dirname "$0")/.."
TARGET=${1:?usage: web-servers-box.sh user@host|debian [server ...]}
shift

stage=$(mktemp -d)
trap 'rm -r "$stage"' EXIT
cp examples/web-servers/Caddyfile examples/web-servers/nginx.conf \
	examples/web-servers/httpd.conf examples/web-servers/Caddyfile-levels \
	examples/web-servers/nginx-levels.conf examples/web-servers/httpd-levels.conf \
	examples/membership/hooks/populi-mail scripts/web-servers-check.sh "$stage/"
SIGNET_SRC=${SIGNET_SRC:-../signet}

build() {
	CGO_ENABLED=0 GOOS=$1 GOARCH=$2 go build -trimpath -o "$stage/scribe" ./cmd/scribe
}

# signet_here: signet built on this host, for the container.
signet_here() {
	have_signet || return 0
	(cd "$SIGNET_SRC" && CGO_ENABLED=1 go build -trimpath -o "$stage/signet" ./cmd/signet)
	cp -R "$SIGNET_SRC/web" "$stage/signet-web"
	CGO_ENABLED=1 go build -trimpath -o "$stage/scribe-members" ./cmd/scribe-members
}

have_signet() {
	if [ -d "$SIGNET_SRC/cmd/signet" ]; then
		echo "signet: $(git -C "$SIGNET_SRC" describe --tags --always 2>/dev/null)"
		return 0
	fi
	echo "web-servers-box: no signet checkout at $SIGNET_SRC: the levels are not checked" >&2
	return 1
}

if [ "$TARGET" = debian ]; then
	build linux amd64
	signet_here
	# Debian 13 packages Caddy 2.6, older than the example's basic_auth
	# (Caddy 2.8), so Caddy comes from Caddy's own Debian repository, as
	# packaging/debian/README.Debian tells an administrator to.
	docker run --rm -v "$stage:/check:ro" debian:13 sh -c '
		set -e
		export DEBIAN_FRONTEND=noninteractive
		apt-get update -qq >/dev/null
		apt-get install -y -qq --no-install-recommends \
			nginx git curl openssl ca-certificates gnupg >/dev/null
		curl -1sLf https://dl.cloudsmith.io/public/caddy/stable/gpg.key |
			gpg --dearmor -o /usr/share/keyrings/caddy-stable-archive-keyring.gpg
		curl -1sLf https://dl.cloudsmith.io/public/caddy/stable/debian.deb.txt \
			> /etc/apt/sources.list.d/caddy-stable.list
		apt-get update -qq >/dev/null
		apt-get install -y -qq --no-install-recommends caddy >/dev/null
		echo "caddy $(caddy version), $(nginx -v 2>&1)"
		sh /check/web-servers-check.sh /check '"$*"
	exit
fi

os=$(ssh -q "$TARGET" uname -s)
arch=$(ssh -q "$TARGET" uname -m)
case $os in OpenBSD) goos=openbsd ;; FreeBSD) goos=freebsd ;; *) echo "$os is not supported" >&2; exit 1 ;; esac
case $arch in amd64|x86_64) goarch=amd64 ;; arm64|aarch64) goarch=arm64 ;; *) echo "$arch is not supported" >&2; exit 1 ;; esac
build "$goos" "$goarch"
remote=/tmp/scribe-web-servers.$$
ssh -q "$TARGET" "mkdir -m 0755 $remote"
scp -qr "$stage"/* "$TARGET:$remote/"
if have_signet; then
	if ssh -q "$TARGET" 'command -v go' >/dev/null; then
		git -C "$SIGNET_SRC" archive --prefix=signet-src/ HEAD | ssh -q "$TARGET" "cd $remote && tar -xf - &&
			cd signet-src && go build -trimpath -mod=vendor -o ../signet ./cmd/signet && mv web ../signet-web" ||
			echo "web-servers-box: signet did not build on $TARGET" >&2
		# scribe-members from this tree as it is, its Go sources only.
		tar -cf - go.mod go.sum cmd/scribe-members internal vendor | ssh -q "$TARGET" "mkdir $remote/members-src &&
			cd $remote/members-src && tar -xf - && go build -trimpath -mod=vendor -o ../scribe-members ./cmd/scribe-members" ||
			echo "web-servers-box: scribe-members did not build on $TARGET" >&2
	else
		echo "web-servers-box: no Go on $TARGET to build signet: the levels are not checked" >&2
	fi
fi
status=0
ssh -q "$TARGET" "echo \"caddy \$(caddy version 2>/dev/null), \$(nginx -v 2>&1)\"; doas sh $remote/web-servers-check.sh $remote $*" || status=$?
ssh -q "$TARGET" "rm -r $remote"
exit $status
