#!/bin/sh
# Copyright (c) 2026 Obtuse Networking LLC
# SPDX-License-Identifier: MIT
#
# Build the Docker image from the distfile, and save it:
#
#   ./scripts/docker-build.sh                # the release in version.go
#   ./scripts/docker-build.sh 0.20.0beta1    # a test (scripts/predist.sh)
#
# The image is tagged scribe:<version> and scribe:latest here, and saved
# to dist/docker/scribe-<version>-docker.tar.gz, for "docker load" on
# another host.  Nothing is pushed anywhere.
set -eu
cd "$(dirname "$0")/.."
RELEASE=$(sed -n 's/^var Version = "\(.*\)"$/\1/p' internal/version/version.go)
V=${1:-$RELEASE}
TARBALL="dist/scribe-$V.tar.gz"
[ -f "$TARBALL" ] || { echo "$TARBALL is missing: make distfile, or scripts/predist.sh $V" >&2; exit 1; }
ctx=$(mktemp -d)
trap 'rm -rf "$ctx"' EXIT
cp "$TARBALL" "$ctx/"
# The Dockerfile from the distfile, so the image is the version's.
tar -xzf "$TARBALL" -C "$ctx" "scribe-$V/packaging/docker/Dockerfile"
docker build --build-arg VERSION="$V" -t "scribe:$V" -t scribe:latest \
	-f "$ctx/scribe-$V/packaging/docker/Dockerfile" "$ctx"
mkdir -p dist/docker
docker save "scribe:$V" | gzip > "dist/docker/scribe-$V-docker.tar.gz"
echo "scribe:$V is $(docker image inspect -f '{{.Size}}' "scribe:$V" | awk '{printf "%.1f MB", $1/1e6}')"
echo "wrote dist/docker/scribe-$V-docker.tar.gz"
