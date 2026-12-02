# Copyright (c) 2026 Obtuse Networking LLC
# SPDX-License-Identifier: MIT

BIN := bin/scribe
WEB := web

# The boxes the box targets build and test on, as user@host: TESTBOX
# (deploy-box), OBSDBOX (pkg-openbsd) and FBSDBOX (pkg-freebsd).  Give
# them on the command line or in local.mk, which is not tracked.  BOX=
# still overrides the box of any of these targets.
-include local.mk
TESTBOX ?=
OBSDBOX ?=
FBSDBOX ?=
need = @test -n "$(1)" || { echo "$(2) is not set: give $(2)=user@host or set it in local.mk" >&2; exit 1; }

.PHONY: build members members-check test vet e2e themes-check openbsd sbom vuln test-go-current build-current vuln-current web-build web-test web-install all clean distfile check-dist release deploy-box \
	web-servers-check web-servers-check-openbsd web-servers-check-freebsd web-servers-check-debian \
	pkg-openbsd pkg-freebsd pkg-debian debian-check docker docker-check

# The Go build needs no node: the client bundle is vendored in
# internal/webui/dist and embedded with go:embed. On a server you only
# ever run this target.
build:
	go build -o $(BIN) ./cmd/scribe

# The member service (scribe-members(8)).  It keeps its members in
# SQLite through mattn/go-sqlite3, as signet does, so it needs cgo and a
# C compiler; scribe itself does not.
members:
	CGO_ENABLED=1 go build -o bin/scribe-members ./cmd/scribe-members

# The members' administration panel in a headless browser, against the
# real scribe-members and two stub signets (Playwright, as themes-check).
members-check: members
	node scripts/members-check.mjs bin/scribe-members

test:
	go test ./...
	sh scripts/claimstest.sh
	sh scripts/hooksamplestest.sh
	sh scripts/signetthemetest.sh
	sh scripts/mailchecktest.sh
	sh scripts/licensecheck.sh

vet:
	go vet ./...

e2e: build
	./scripts/e2e.sh
	./scripts/hooktest.sh

# Known vulnerabilities in what the binary actually reaches, standard
# library included.  It reads the binary (govulncheck -mode=binary) and
# contacts vuln.go.dev, so it is not part of make test.
vuln: build
	go version $(BIN)
	govulncheck -mode=binary $(BIN)

# "Current Go": the newest Go release, pinned by digest, so a test or a
# scan with it gives the same answer every time.  go.mod's go line stays
# the oldest Go a supported platform has, and make test runs on this
# host's Go; these run the same code on the newest, in Docker, offline.
# The Docker image builds with the same release.  Moving the pin is a
# commit of its own, made when Go publishes a security release.
GO_IMAGE = golang:1.27.4-trixie@sha256:b54b2639de8c1bfe538ec5ffc45f29b1932235ac5f6d63c059853646677112d9
GO_RUN = docker run --rm --network none -u $$(id -u):$$(id -g) -e HOME=/tmp \
	-e GOFLAGS=-mod=vendor -e GOPROXY=off -e GOTOOLCHAIN=local -e GOCACHE=/src/bin/gocache-current \
	-v "$(CURDIR)":/src -w /src $(GO_IMAGE)

test-go-current:
	mkdir -p bin
	$(GO_RUN) sh -c 'go version && go vet ./... && go test -race ./...'

build-current:
	mkdir -p bin
	$(GO_RUN) go build -o bin/scribe.current ./cmd/scribe

vuln-current: build-current
	go version bin/scribe.current
	govulncheck -mode=binary bin/scribe.current

# The shipped themes, in a headless browser.  Needs node and Playwright
# (PLAYWRIGHT=/path/to/playwright/index.mjs); not part of all.
themes-check:
	./scripts/themes-check.sh

openbsd:
	GOOS=openbsd GOARCH=amd64 go build -o dist/scribe-openbsd ./cmd/scribe

# The release files, from the committed tree: dist/scribe-<version>.tar.gz,
# which the ports build from, and dist/scribe-<version>.spdx.json, its
# bill of materials.  It writes the ports' distinfo files too, so the
# checksums and the tarball cannot disagree, and it never replaces a
# different tarball already in dist/.  check-dist checks dist/ against
# the distinfo files.
distfile:
	./scripts/mkdistfile.sh

check-dist:
	./scripts/check-dist.sh $(VERSION)

# The whole release, from a clean main with the features committed:
# tests, the version commit, the release files made once from it, the
# checksum commit, check-dist, the tag, and the push to origin.  See
# scripts/release.sh.
#
#	make release VERSION=0.20.0 [SKIP_PUSH=1]
release:
	SKIP_PUSH="$(SKIP_PUSH)" ./scripts/release.sh $(VERSION)

# Copy the built tarball and the port to a test box, install it there,
# and restart the services.  The distfile must already exist (make
# distfile), and the box's user must have passwordless doas:
#
#	make deploy-box TESTBOX=code@host
#	make deploy-box TESTBOX=code@host SERVICES="scribe scribe2"
deploy-box:
	$(call need,$(or $(BOX),$(TESTBOX)),TESTBOX)
	BOX="$(or $(BOX),$(TESTBOX))" SERVICES="$(SERVICES)" ./scripts/deploy-box.sh

# Run the web server examples against scribe built from the tree: Caddy,
# nginx and httpd on OBSDBOX, Caddy and nginx on FBSDBOX and in a
# Debian 13 container (docs/CONTRIBUTING.md).  The boxes need the web
# servers installed, and doas.
web-servers-check: web-servers-check-openbsd web-servers-check-freebsd web-servers-check-debian

web-servers-check-openbsd:
	$(call need,$(or $(BOX),$(OBSDBOX)),OBSDBOX)
	./scripts/web-servers-box.sh "$(or $(BOX),$(OBSDBOX))"

web-servers-check-freebsd:
	$(call need,$(or $(BOX),$(FBSDBOX)),FBSDBOX)
	./scripts/web-servers-box.sh "$(or $(BOX),$(FBSDBOX))"

web-servers-check-debian:
	./scripts/web-servers-box.sh debian

# --- packages ---
#
# Each builds from the distfile in dist/ (make distfile), and leaves its
# package in dist/<system>/.  VERSION=<v> builds a test version instead,
# from scripts/predist.sh <v>; nothing is committed for it.
#
#	make pkg-openbsd OBSDBOX=user@host   on an OpenBSD box (7.9 or 8.0)
#	make pkg-freebsd FBSDBOX=user@host   on a FreeBSD 15 box
#	make pkg-debian                             Debian 13, in a container here
#	make debian-check                           the .deb under systemd, in a container
#	make docker                                 the image, saved to dist/docker/
#	make docker-check                           the image with the compose example
pkg-openbsd:
	$(call need,$(or $(BOX),$(OBSDBOX)),OBSDBOX)
	./scripts/pkg-openbsd.sh "$(or $(BOX),$(OBSDBOX))" $(VERSION)

pkg-freebsd:
	$(call need,$(or $(BOX),$(FBSDBOX)),FBSDBOX)
	./scripts/pkg-freebsd.sh "$(or $(BOX),$(FBSDBOX))" $(VERSION)

pkg-debian:
	./scripts/pkg-debian.sh $(VERSION)

debian-check:
	./scripts/debian-systemd-check.sh $(VERSION)

docker:
	./scripts/docker-build.sh $(VERSION)

docker-check:
	./scripts/docker-check.sh $(VERSION)

# --- web client (development-time only) ---

web-install:
	cd $(WEB) && npm ci

# Rebuild the client bundle. Run this after changing anything in web/,
# then `make build` to embed it.
web-build:
	cd $(WEB) && npm run build
	node scripts/sbom.mjs

# The bill of materials: sbom.spdx.json and THIRD-PARTY-NOTICES, from the
# vendored Go modules and the packages in the client bundle.  Run it after
# a dependency or the version changes; go test fails until it is run.
sbom:
	node scripts/sbom.mjs

web-test:
	cd $(WEB) && npm run typecheck && npm run test

# Everything, in the order a developer should run it.
all: web-test web-build build members test

clean:
	rm -rf bin dist
