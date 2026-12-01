# The Docker image for scribe

`scribe:<version>`, built from the tarball `make distfile` writes:

```
make distfile
make docker              # the image, and dist/docker/scribe-<v>-docker.tar.gz
make docker-check        # run it with compose.yaml and check it
```

Nothing is pushed anywhere.  On another host:
`docker load < scribe-<v>-docker.tar.gz`.

## The image

- **The build stage** is the pinned `golang` Alpine image, with `gcc`
  and `musl-dev` for the member service's SQLite.  It runs:
  - `go test`, with cgo;
  - the example hooks' tests under BusyBox `sh`, the shell the hooks
    get in the image.

  Then it builds two static binaries: `scribe` without cgo, and
  `scribe-members` with it, linked statically against musl.
- **It runs** on `alpine:3.24`, with `git` and `ca-certificates`,
  as `_scribe` (uid and gid 620), never root.  It is about 39 MB.
- **What is in it:**
  - `/usr/local/bin/scribe`, `/usr/local/bin/scribe-members` and the
    manual pages;
  - `/usr/share/doc/scribe`: LICENSE, THIRD-PARTY-NOTICES,
    sbom.spdx.json and the documents;
  - `/usr/share/scribe/examples`: themes, hooks, the proxy
    configurations, the compose example, and the sample configuration.
- **The configuration** is `/etc/scribe/scribe.yaml`.  The image has
  the sample; mount your own over it, read-only.
- **The member service** of a site with members is the same image run
  as a second container: `--entrypoint scribe-members`, with the command
  `serve --config /etc/scribe/members.yaml` (the image has the sample,
  listening on 0.0.0.0:9095), the content volume, a volume for its
  database at `/srv/scribe/db` (`/srv/scribe/db/members.db` by default;
  the image makes the directory 770, and a directory others may enter is refused), and the members'
  signet's key mounted where the configuration names it.  See
  `scribe-membership(7)`.
- **The entrypoint** is `scribe`, and the command is
  `serve --config /etc/scribe/scribe.yaml`.  Any other scribe command
  runs the same way:
  `docker run --rm -v content:/srv/scribe/content scribe:<v> init /srv/scribe/content`.
- **An empty content volume is not set up by itself.**  Run `init`
  once.
- **`HEALTHCHECK`** is `scribe version`.

## Volumes

```
/srv/scribe/content     the content repository (git)
/srv/scribe/public      the built site is written to public/site
```

The site is built into a directory *inside* the volume, not into the
volume itself.  A build swaps the old site for the new by renaming the
directory, and the mount point of a volume cannot be renamed ("device or
resource busy").  The proxy mounts `public` read-only and serves
`public/site`.

Secrets, such as the signet API key, are mounted as files and named in
the configuration (`auth.api_key_file`).  They are never passed in
the environment.

## Listening

scribe takes `X-Forwarded-User` from whoever reaches it when it has no
signet.  So it must be reached only by the proxy.  In a container it
listens on `0.0.0.0:8080` to be reached at all.  So:

- don't publish its port.  The compose example keeps it on the project's
  own network, where only Caddy reaches it;
- if you publish it, publish it on the loopback only
  (`127.0.0.1:8080:8080`), for a proxy on the host.

FastCGI on a Unix socket works through a volume shared with the proxy.

## compose.yaml

scribe and Caddy.  `Caddyfile.compose` serves the built site on
`:8080`, and the editor on `:8081` behind a password.  Caddy sets
`X-Forwarded-User` from the user it checked, replacing any the client
sent.  Both ports are published on `127.0.0.1` only.

```
docker run --rm caddy:2 caddy hash-password --plaintext 'secret'
echo "alice <hash>" > editors
docker compose run --rm scribe init /srv/scribe/content
docker compose up -d
```

For TLS, give Caddy the hostnames in `Caddyfile.compose`.

`make docker-check` runs this with scratch volumes and ports, and
checks:
- that `init` works;
- the non-root user;
- that the editor refuses a request without the password, including
  one that sends its own `X-Forwarded-User`;
- that scribe's port is not published;
- that a publish shows on the site and is committed as the editor;
- the health status.

<!-- Copyright (c) 2026 Obtuse Networking LLC
     SPDX-License-Identifier: MIT -->
