# AGENTS.md: scribe

Instructions for AI agents (and people) working on scribe.  This file
gives the same rules as `docs/CONTRIBUTING.md`, plus what an agent needs
to find its way.

Scribe is a browser editor for Markdown pages kept in git, and the
static site builder that publishes them: one Go binary with the editor's
client embedded.

**To write pages, templates or hooks for a site's content repository**,
read `docs/AGENTS-content.md` instead: it is the guide for that, written
to be handed to an LLM.

## Where things are

| What | Where |
|---|---|
| What scribe is, setting it up, every feature | `README.md` |
| How it works and why: the repository, git, roles, hooks | `docs/DESIGN.md` |
| Commands, settings, proxy requirements | `man/scribe.1`, `man/scribe-serve.8` |
| The content repository and its files | `man/scribe-content.5` |
| Add-ons: what one brings to a site, the contract | `man/scribe-addons.5` |
| Members: the add-on, its levels, the member service | `man/scribe-membership.7`, `man/scribe-members.8` |
| Themes | `man/scribe-themes.5` |
| The HTTP API | `man/scribe-api.8` |
| The hook contract | `man/scribe-hooks.8` |
| Pull requests, design rules, style | `docs/CONTRIBUTING.md` |
| Reporting vulnerabilities | `docs/SECURITY.md` |
| Packages | `packaging/{openbsd,freebsd,debian,docker}/README.md` |
| Signet's API, which scribe is written against | `references/SIGNET-API.md` |

Read `docs/DESIGN.md` and the relevant manual page before changing
behaviour.

## Layout

```
cmd/scribe/            the command: serve, build, init, page-ids, version
cmd/scribe-members/    the member service (cgo, for SQLite): serve, check
internal/
  api/                 the HTTP API, roles (permissions.go), search
  auth/                the Signet session check and roles from claims
  build/               the site builder (goldmark, templates, images)
  config/              scribe.yaml and site.yaml
  gitrepo/             pages, drafts, assets and IDs over the git program
  hooks/               running the hooks
  members/             the member service: its database, access, its API
  page/                front matter and slugs
  scaffold/            scribe init, the basic theme, the sample config
  serve/               HTTP and FastCGI listeners
  theme/               loading and checking a theme
  webui/               the embedded client (dist/ is built, and committed)
  sbom/                the check that the bill of materials is current
  version/             the version, set at link time by the packages
web/                   the client: TypeScript and Milkdown (build time only)
examples/              themes, hooks, a Signet claims hook, Caddy and nginx
packaging/             OpenBSD and FreeBSD ports, Debian, Docker
man/                   manual pages (mdoc)
scripts/               build, test and packaging scripts
vendor/                Go dependencies; scribe builds with no network
```

## Build and test

```sh
make build         # bin/scribe; needs Go, not node
make members       # bin/scribe-members; needs cgo and a C compiler
make test          # Go tests, example hooks, license headers, SBOM; must pass
make vet
make e2e           # the real binary, end to end; must pass
make all           # client typecheck and tests, client bundle, build, test
make web-build     # rebuild internal/webui/dist and the SBOM after web/ changes
make themes-check  # the shipped themes in a headless browser (Playwright)
make members-check # the members' admin panel in a headless browser
```

The package targets (`make pkg-openbsd`, `pkg-freebsd`, `pkg-debian`,
`debian-check`, `docker`, `docker-check`) are described in
`packaging/<system>/README.md`.  The OpenBSD and FreeBSD ones build on a
remote box, given as `OBSDBOX` or `FBSDBOX` on the make line or in an
untracked `local.mk`.

## Rules

- Follow `docs/CONTRIBUTING.md`: the design rules, the license header on
  every file, documentation updated in the same change.
- Never change the Markdown body on the server.  The client writes it.
- Never rewrite git history in a content repository, and never push it.
- The server's permission check is the rule; the client only hides.
- `internal/webui/dist`, `sbom.spdx.json` and `THIRD-PARTY-NOTICES` are
  generated: regenerate them (`make web-build`, `make sbom`), don't edit
  them.
- Don't add a dependency without saying why in the pull request.
- The README's configuration tables repeat `scribe-serve(8)` and
  `scribe-content(5)` on purpose.  A setting changed in a manual page
  is changed in the README in the same commit.

## Behaviour that must not regress

- **Failures:** each API failure has a status that describes it and a
  JSON body with `error`.
- **Saves:** a save needs `If-Match` with the page's etag: 428 without
  one, 412 when it is stale.
- **Content:** the server never rewrites the Markdown body, and a page's
  `id` never changes, whatever the client sends.
- **git:** every commit (Save, publish, unpublish, rename, restore) is
  one commit by the user who made it; an autosave does not commit.
  History is never rewritten, and nothing is pushed.
- **Drafts:** the builder reads `pages/` only, so a working copy is
  never published by accident.  The site is swapped in whole.
- **Identity:** a session and `X-Forwarded-User` that disagree are
  refused.  Over FastCGI the name is `REMOTE_USER` only: a client's
  `X-Forwarded-User` is dropped.  `--dev-user` logs a warning.
  Publishing and the page list ask signet again, with no cache.
- **Roles:** no `role` claim is a publisher; any value that is not
  exactly `publisher`, `editor` or `contributor` is a contributor.  The
  server refuses with 403; the client only hides.
- **Cross-site requests:** a request other than GET, HEAD or OPTIONS
  from another site is refused with 403, and a JSON body must be sent
  as `application/json`.
- **Framing:** every answer carries `X-Frame-Options: DENY` and
  `frame-ancestors 'none'`.
- **Uploads:** served by the editor with the sandbox CSP and `nosniff`,
  and the proxy examples give the site's copies the same headers.
- **Hooks:** a `pre-*` hook may refuse; a failing `post-*` hook is
  logged and the operation stands.  Nothing installs a hook into a site.
- **Configuration:** an unknown key is an error.  A signet key file that
  others can read stops the server.
- **`base_path`:** everything the editor names (assets, API calls, the
  login redirect) carries it.

<!-- Copyright (c) 2026 Obtuse Networking LLC
     SPDX-License-Identifier: MIT -->
