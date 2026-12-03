# Contributing to scribe

Pull requests and issues are welcome.  Contributions are accepted under
the MIT license (`LICENSE`), as the rest of scribe is.  No sign-off or
agreement is needed.

Report a security problem privately, as `docs/SECURITY.md` describes,
not in an issue or pull request.

## Before a pull request

1. **Open an issue first for anything large:** a new feature, setting,
   dependency or change of behaviour.  Agreeing the design first saves
   rewriting.  `docs/DESIGN.md` says how scribe works and why.
2. **Build and test:**

   ```sh
   make all        # client typecheck and tests, client bundle, binary, Go tests
   make vet        # go vet
   make e2e        # the whole life of a page against the real binary
   ```

   `make test` (Go tests, the example hooks, the license headers and the
   bill of materials) and `make e2e` must pass.  Add a test for what you
   change.  A change to a shipped theme also needs `make themes-check`
   (node and Playwright).  If you touch a package and have the tools,
   run its target (`packaging/<system>/README.md`).
3. **Update the documentation in the same change:**
   - the manual page in `man/` for commands, settings, the API, hooks,
     the content repository or themes;
   - `README.md` for what a user sees.  Its configuration tables repeat
     `scribe-serve(8)` and `scribe-content(5)` on purpose, so an
     administrator finds a setting in either place: a setting added,
     removed or changed in a manual page is changed in the README too;
   - `docs/DESIGN.md` when a rule or a reason changes;
   - `docs/AGENTS-content.md` when writing pages, templates or hooks
     changes.
4. **A change to `web/` rebuilds the bundle:** `make web-build`
   rewrites `internal/webui/dist`, which is committed, and the bill of
   materials.  Commit them with the change.
5. **One topic per pull request,** with a description of what changes,
   why, and how you tested it.

## Working on scribe

### Layout

`AGENTS.md` maps the source tree: the command, the internal packages,
the client in `web/`, the examples, the packaging and the manual pages.

### Building

```sh
make build      # bin/scribe; needs Go 1.24 or newer, not node
make test       # Go tests, example hooks, license headers, the SBOM
make vet
make all        # client typecheck and tests, client bundle, binary, tests
```

The built client is committed in `internal/webui/dist` and embedded with
`go:embed`, so `make build` needs no node.  After changing anything in
`web/`, run `make web-build`, which rebuilds the bundle and the bill of
materials, then `make build` to embed it.

To work on the client with hot reload:

```sh
make web-install                 # npm ci
cd web && npm run dev            # Vite on :5173, proxying /api
```

Vite's proxy sends `X-Forwarded-User: dev` with the API calls.  Run the
server beside it with `--dev-user dev`:

```sh
./bin/scribe init /tmp/content
./bin/scribe serve --content /tmp/content --out /tmp/site-out --dev-user dev
```

### Tests

```sh
make test           # go test ./..., the example hooks, licenses, SBOM
make e2e            # the real binary: init, serve, create, save,
                    # conflict, publish and build, upload, delete, hooks
cd web && npm test  # the client's Markdown contract
make themes-check   # every shipped theme in a headless browser
```

`make e2e` builds the binary first, works in a temporary directory on a
free port, and cleans up after itself.

`make themes-check` builds a sample site with each shipped theme, and
again with the members' add-on (`<theme>-levels`, where the harbour
survey is a page for basic members), and opens every page at a phone's,
a tablet's and a desktop's width, light and dark.  It fails on sideways scrolling, a request to another site,
low contrast, a broken colour scheme toggle, or a page that needs
JavaScript to be read.  It needs node and Playwright, which scribe does
not depend on: set `PLAYWRIGHT` to Playwright's `index.mjs`.
`SHOTS=dir` keeps the screenshots.

### The web server examples

```sh
make web-servers-check            # all three systems
make web-servers-check-openbsd    # OBSDBOX: Caddy, nginx and httpd
make web-servers-check-freebsd    # FBSDBOX: Caddy and nginx
make web-servers-check-debian     # a Debian 13 container: Caddy and nginx
```

Each runs `examples/web-servers/` against scribe built from the tree
(`scripts/web-servers-box.sh`, then `scripts/web-servers-check.sh` as
root on the system).  Every web server runs from its shipped example,
with only the paths, scribe's port and the password hashes put in, on
the example's own ports, with its own scribe: over HTTP behind Caddy,
over FastCGI behind nginx and httpd.  For each, the editor needs the
password, a publish through it is committed as the user who logged in
even when the client sends its own `X-Forwarded-User`, the site serves
it, and the uploads get the sandbox and `nosniff`.

The members' examples (`Caddyfile-levels`, `nginx-levels.conf`,
`httpd-levels.conf`) are checked against a real `scribe-members` from
this tree and a real signet, built from a signet checkout (`SIGNET_SRC`,
`../signet` by default, 0.16.0 or later): no session goes to sign in,
the wrong level or no membership to the subscribe page, the right one
or a higher one opens, a page published for a level is mailed to its
members (into a directory: no mail leaves), and with the member service
or signet down nothing opens.  Both need cgo, so they are built here
for the Debian container and on the box for OpenBSD and FreeBSD, which
then needs Go; without it the check says it skipped the levels.  Nothing in `/etc`
is touched, and everything is removed at the end.  The boxes need
Caddy, nginx, curl and git installed; httpd needs OpenBSD 8.0 or later.
The Debian container installs its own from Debian's packages, so it
needs the network.  Run it after changing an example, the listener, or
how the user is taken from a request.

`docs/manual-test-editor.md` is the checklist for testing the editor in
a browser by hand.

`make test-go-current` runs vet and the race-enabled tests with the
newest Go, pinned by digest, in Docker; `make vuln` and
`make vuln-current` run govulncheck on the binaries.

### Packages

The package targets build from the distfile in `dist/` (`make
distfile`), and `packaging/<system>/README.md` describes each.  The
OpenBSD and FreeBSD ones build on a remote box, given as `OBSDBOX` or
`FBSDBOX` on the make line or in an untracked `local.mk`;
`make deploy-box TESTBOX=user@host` installs the OpenBSD package on a
test box and restarts its services.

A test package of unreleased work is built from `scripts/predist.sh
<version>`, with `VERSION=<version>` on the make line.  Use a version
that sorts before the release, such as `0.20.0beta1`.  Nothing is
committed for it.

The packages are checked on real systems: OpenBSD 7.9 and 8.0 and
FreeBSD 15 on real hosts, Debian with `make debian-check` (the `.deb`
in a trixie container running systemd: the service, an instance, the
FastCGI socket, the unit's hardening, remove and purge), and Docker
with `make docker-check` (the compose example: the editor's password,
the published site, the non-root user, the uploads' headers).

### Releasing

A release is one command, from a clean `main` with the features
committed:

```sh
make release VERSION=0.20.0     # SKIP_PUSH=1 to stop before the push
```

It runs `make all`, `vet` and `e2e` (and `vuln`, which only warns),
commits the version, makes `dist/scribe-<version>.tar.gz` and
`dist/scribe-<version>.spdx.json` once from that commit, commits the
ports' checksums of the tarball, checks `dist/` against them
(`make check-dist`), tags `v<version>` and pushes `main` and the tag.
The packages are then built from those same files, and the tarball and
the SBOM are attached to the GitHub release.  `make distfile` never
replaces a different tarball in `dist/`, because the ports fetch the
published one and check it against the committed checksums.

### Licenses and the bill of materials

Every file of ours starts with the license line (see "Style");
`scripts/licensecheck.sh`, run by `make test`, fails on a file that
does not.  Other projects' code keeps its own license and never gets
our header: the vendored Go modules in `vendor/`, and the npm packages
built into the client.

`sbom.spdx.json` (SPDX 2.3) lists every such component in the binary,
with its version, license and source, and `THIRD-PARTY-NOTICES` carries
their license texts and copyright lines, as their licenses require.
`make sbom` writes both; `make web-build` runs it, because the client's
packages come from the bundle (`web/bundle-packages.json`).

`go test` fails when:
- the files are out of date (a module or package added, removed or
  moved to another version);
- they name another scribe version;
- a component's license is not MIT, BSD, ISC, Apache-2.0, or MPL-2.0
  offered with Apache-2.0.

A license outside that list needs a decision first.  git, which scribe
runs as a separate program, is a dependency and not a component.

## Design rules

- **Expose facts, and let configuration decide policy.**  Prefer a
  setting with a documented default over automatic behaviour.  Be
  consistent rather than clever.
- **The server never converts content.**  The client writes Markdown;
  the server stores it as it came.
- **git is the store.**  No database, and no rewriting of history.
- **Small dependency set.**  The standard library first.  A new Go
  dependency needs a reason and an MIT, BSD or Apache license by
  preference, and is vendored (`go mod vendor`): scribe builds with no
  network.  `make sbom` records it; `go test` fails until it is run.
- **Real status codes.**  Each API failure has a status that describes
  it and a JSON body that says what went wrong.
- **The server's check is the rule.**  The client may hide what a role
  cannot do, but the server refuses it.

## Style

- Go: `gofmt`.  Comments say why rather than what.  Errors are wrapped
  with `%w` and name what failed.
- TypeScript: the project's `tsconfig` and `npm run typecheck`.
- Shell: POSIX `sh` unless a script already uses bash.
- Every file we write starts with:

  ```
  Copyright (c) 2026 Obtuse Networking LLC
  SPDX-License-Identifier: MIT
  ```

  in the file's comment syntax.  `make test` checks it.  Other
  projects' files keep their own license and never get this header.
- Man pages: mdoc, one sentence per line.
- Documentation: plain, short sentences in present tense.  Name the
  setting, path or command exactly.  New documents go in `docs/`, not
  the repository root.
- Commit messages: a short summary line, a blank line, then what
  changed and why.

## AI-assisted contributions

Scribe itself was written with an AI model (see `README.md`), and
contributions made with AI tools are welcome on the same terms as any
other.  You are responsible for what you submit: understand it, test it
and describe it accurately.  `AGENTS.md` gives an AI agent the same
rules as this file.

<!-- Copyright (c) 2026 Obtuse Networking LLC
     SPDX-License-Identifier: MIT -->
