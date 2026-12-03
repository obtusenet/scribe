# Copyright (c) 2026 Obtuse Networking LLC
# SPDX-License-Identifier: MIT
#
# The scribe image.  It is built from the distfile, as the
# packages are; scripts/docker-build.sh (make docker) gives it one:
#
#   docker build --build-arg VERSION=<v> -t scribe:<v> <dir with the tarball>
#
# The build runs the tests, then builds two static binaries: scribe,
# without cgo, and scribe-members, the member service, with it (SQLite
# through go-sqlite3), linked statically against musl.  The image runs
# them as _scribe (uid 620) on Alpine, with git, which scribe runs for
# every change.  See packaging/docker/README.md.

# The Go release make test-go-current pins (GO_IMAGE in the Makefile).
FROM golang:1.27.4-alpine@sha256:0a5f7fe796599ff487605987432e7619ae45beeb2fba4c2ce0b907879932aebf AS build
ARG VERSION
# gcc and musl-dev: the member service's SQLite is C (cgo).
RUN apk add --no-cache git gcc musl-dev
# ADD unpacks a local tarball.
ADD scribe-${VERSION}.tar.gz /src/
WORKDIR /src/scribe-${VERSION}
ENV GOFLAGS=-mod=vendor GOPROXY=off GOTOOLCHAIN=local
# The tests (with cgo, for the member service's), and the example hooks
# under BusyBox's sh, which is what they run under in this image.
RUN CGO_ENABLED=1 go test ./... && sh scripts/hooksamplestest.sh && sh scripts/claimstest.sh
RUN CGO_ENABLED=0 go build -trimpath -o /out/scribe \
	-ldflags "-X github.com/obtusenet/scribe/internal/version.Version=${VERSION}" ./cmd/scribe
RUN CGO_ENABLED=1 go build -trimpath -o /out/scribe-members \
	-ldflags "-X github.com/obtusenet/scribe/internal/version.Version=${VERSION} -linkmode external -extldflags -static" \
	./cmd/scribe-members
RUN sh scripts/sample-members-config.sh 0.0.0.0:9095 /srv/scribe/content /srv/scribe/db/members.db /etc/scribe > /out/members.yaml
# In a container scribe has to listen beyond the loopback to be reached
# at all; only the proxy may reach it (README.md, "The proxy").
# The built site is a directory inside the public volume, not the volume
# itself: a build swaps the old site for the new by renaming the
# directory, and a mount point cannot be renamed.
RUN sh scripts/sample-config.sh 0.0.0.0:8080 /srv/scribe/content /srv/scribe/public/site > /out/scribe.yaml
RUN mkdir -p /out/doc /out/examples /out/man/man1 /out/man/man5 /out/man/man7 /out/man/man8 && \
	cp LICENSE THIRD-PARTY-NOTICES sbom.spdx.json README.md docs/AGENTS-content.md /out/doc/ && \
	cp -r examples/apps examples/themes examples/hooks examples/signet examples/web-servers examples/membership examples/mail \
		packaging/docker/compose.yaml packaging/docker/Caddyfile.compose /out/examples/ && \
	cp /out/scribe.yaml /out/members.yaml /out/examples/ && \
	cp man/*.1 /out/man/man1/ && cp man/*.5 /out/man/man5/ && cp man/*.7 /out/man/man7/ && \
	cp man/*.8 /out/man/man8/

FROM alpine:3.24
ARG VERSION
LABEL org.opencontainers.image.title="scribe" \
	org.opencontainers.image.description="WYSIWYG editor and static site generator" \
	org.opencontainers.image.version="${VERSION}" \
	org.opencontainers.image.licenses="MIT" \
	org.opencontainers.image.source="https://github.com/obtusenet/scribe" \
	org.opencontainers.image.vendor="Obtuse Networking LLC"
RUN apk add --no-cache git ca-certificates && \
	addgroup -S -g 620 _scribe && \
	adduser -S -D -H -u 620 -G _scribe -h /srv/scribe -s /sbin/nologin -g scribe _scribe && \
	install -d -o _scribe -g _scribe /srv/scribe /srv/scribe/content /srv/scribe/public && \
	install -d -o _scribe -g _scribe -m 0770 /srv/scribe/db
COPY --from=build /out/scribe /usr/local/bin/scribe
COPY --from=build /out/scribe-members /usr/local/bin/scribe-members
COPY --from=build /out/scribe.yaml /etc/scribe/scribe.yaml
COPY --from=build /out/members.yaml /etc/scribe/members.yaml
COPY --from=build /out/doc/ /usr/share/doc/scribe/
COPY --from=build /out/examples/ /usr/share/scribe/examples/
COPY --from=build /out/man/ /usr/share/man/
USER _scribe
WORKDIR /srv/scribe
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s CMD ["scribe", "version"]
ENTRYPOINT ["scribe"]
CMD ["serve", "--config", "/etc/scribe/scribe.yaml"]
