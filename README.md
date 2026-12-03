# scribe

Scribe lets a few people write a website in the browser and publish it as
static files.  Each page is a Markdown file in a git repository; the
editor shows it as formatted text, and publishing a page rebuilds the
site into plain HTML that any web server can serve.

It is one Go binary that is three things:
- **an editor** in the browser (Milkdown), which reads and writes
  Markdown directly, so nothing is lost converting between the two;
- **a small HTTP API** over a git repository: every save, publish and
  undo is a commit, by the person who made it;
- **a static site builder** (goldmark and Go templates), with themes.

Why: a static site is cheap, fast and safe to serve, but writing one
usually means a text editor, a terminal and git.  A full CMS takes that
away, but brings a database, a runtime and a login system to keep up.
Scribe keeps the static site and git, and adds only the editor.  It has
no database: the git repository is the store, and its history is the
undo.

## What it does

- **Writing:** drafts kept apart from the published page, autosave,
  conflict detection between two editors, images, tags, page types from
  the theme, undo from git and a history picker for each page.
- **Publishing:** a page goes live when it is published; the site is
  rebuilt on the spot.  Hooks (programs you write) can check a page
  before it is published, or run after the build: a search index, a
  notification, image sizes.
- **People:** the proxy in front of scribe signs people in.  Scribe
  takes the user from a header the proxy sets, or asks a
  [Signet](https://github.com/obtusenet/signet) sign-in service, which
  can also give each person a role: publisher, editor or contributor.
- **Members:** pages for members in levels, readers who sign up and
  manage their own membership, mail to them on publish with an
  unsubscribe link, and a panel for the administrator, from a member
  service apart from the editor (`scribe-members`).
- **Deployment:** HTTP on a port, or FastCGI on a Unix socket, behind
  Caddy, nginx or OpenBSD's httpd.  The editor can live under a path
  prefix.  Several sites are several instances of one binary.
- **Packaging:** OpenBSD and FreeBSD ports, a Debian 13 package and a
  Docker image with a compose example.

**What it is not:** a multi-tenant hosted CMS, or a site with comments
or anything else dynamic.  The site is files on disk; even
[members pages](#members-pages) are files, in a directory per level that
the web server guards, and what is dynamic about members (who they are,
what they chose) is the member service's, a program of its own.

Scribe runs the `git` program.  It is built from the Go standard
library, goldmark and yaml.v3, with the editor's client embedded;
`scribe-members` adds go-sqlite3 (cgo).

## Install from source

You need:
- Go 1.24 or later;
- `git`, which scribe runs for every change;
- `make`.

Node is needed only to work on the editor's client: the built client is
in the source tree.  So are the Go dependencies, in `vendor/`, so
building needs no network.

```sh
git clone https://github.com/obtusenet/scribe.git
cd scribe
make build      # bin/scribe
make test
```

Try it with a scratch site:

```sh
./bin/scribe init /tmp/try/content
./bin/scribe serve --content /tmp/try/content --dev-user you
```

Open `http://127.0.0.1:8080/`, write a page and publish it.  The site
is built into `/tmp/try/site-out`.  `--dev-user` makes every request
`you`, with no sign-in at all: it is for a trial on your own machine
only, and the server logs a warning when it is set.

For real use:

1. **Make the site:** `scribe init <dir>` makes the content repository,
   with the `basic` theme and a `scribe.yaml.sample`.
2. **Put a proxy in front,** over HTTPS, that signs the editors in and
   serves the built site (see "The proxy").
3. **Choose how people sign in:** the proxy's own login, or Signet (see
   "Signing in").
4. **Install it as a service,** from the package for your system (see
   "Installing").

## Installing

There are packages for OpenBSD (7.9 and 8.0), FreeBSD 15, Debian 13
(amd64) and an image for Docker.  Each is built from the same tarball,
runs the tests as part of its build, and installs the same things:
- the programs: `scribe`, and `scribe-members`, the member service of a
  site with members;
- the manual pages;
- the documents and the examples (themes, hooks, proxy configurations);
- `LICENSE`, `THIRD-PARTY-NOTICES` and `sbom.spdx.json`;
- sample configurations (scribe's, and the member service's) where
  the system keeps packages' configurations;
- a service for the system's init, and one for the member service;
- the service user `_scribe` (uid and gid 620).

None makes a site, enables the service or touches a proxy.  That is
the administrator's.

| System | Build | Configuration | Sites | Service, and more instances |
|---|---|---|---|---|
| OpenBSD | `make pkg-openbsd OBSDBOX=…` | `/etc/scribe.yaml` | `/var/www/scribe` | `rcctl enable scribe`; a link `/etc/rc.d/<name>` → `scribe` reads `/etc/<name>.yaml` |
| FreeBSD | `make pkg-freebsd FBSDBOX=…` | `/usr/local/etc/scribe/scribe.yaml` | `/usr/local/www/scribe` | `sysrc scribe_enable=YES`; `scribe_profiles` |
| Debian | `make pkg-debian` | `/etc/scribe/scribe.yaml` | `/var/lib/scribe` | `systemctl enable --now scribe`; `scribe@<name>` reads `/etc/scribe/<name>.yaml` |
| Docker | `make docker` | `/etc/scribe/scribe.yaml` in the image | volumes at `/srv/scribe` | one compose service per instance |

The member service's configuration is `members.yaml` beside scribe's
directory of configurations (`/etc/scribe/members.yaml` on OpenBSD and
Debian, `/usr/local/etc/scribe/members.yaml` on FreeBSD), and its
service is `scribe_members` (OpenBSD, FreeBSD) or `scribe-members`
(Debian); in Docker it is the same image with the entrypoint
`scribe-members`.  It is built with cgo, so the packages' builds need a
C compiler, which each system's build tools have.

What to do after installing is in each package's notes:
- OpenBSD: `/usr/local/share/doc/pkg-readmes/scribe`;
- FreeBSD: the pkg message;
- Debian: `/usr/share/doc/scribe/README.Debian`;
- Docker: `packaging/docker/README.md`.

How each is built is in `packaging/<system>/README.md`.

## Configuration

Two files configure scribe:
- **`scribe.yaml`** is the server's: where it listens, where the content
  is, and how it decides who a request is from.  Only `scribe serve`
  reads it.
- **`site.yaml`**, in the content repository, is the site's: its title,
  address and theme.  The builder reads it.

`scribe serve` looks for `scribe.yaml` in the current directory, in the
content repository, and at `--config <file>`.  A path in the file that
is not absolute is relative to the file itself, so a configuration and
what it names can move together.  A key the server does not know is an
error, so a misspelt setting is reported at startup.  A setting you
leave out takes the default shown here.  `scribe-serve(8)` and
`scribe-content(5)` are the full reference.

### scribe.yaml

| Setting | Default | Meaning |
|---|---|---|
| `listen` | `127.0.0.1:8080` | A TCP address answers HTTP; a path that starts with `/` is a Unix socket answering FastCGI, created 0660.  Keep a TCP address on the loopback |
| `base_path` | none | Serve the editor under this URL path, like `/scribe` (see below) |
| `content` | `content` | The content repository |
| `out` | `site.yaml`'s `output_dir` | Where the site is built |
| `dev_user` | none | Every request is this user, with no sign-in.  For development only; the server warns |
| `auth.redirect` | none | Where a request with no identity is sent to sign in.  An absolute `http` or `https` URL; the address asked for is added as `referrer` |
| `auth.cookie` | none | Signet's session cookie, like `signetid` |
| `auth.validate_url` | none | Signet's `/api/v1/validate`, on its own address, not the public proxy |
| `auth.api_key_file` | none | The file holding the key `signet client-add` printed.  Not readable by others, or the server refuses to start |
| `auth.validate_timeout` | `5s` | How long to wait for signet |
| `auth.cache` | `1m` | How long a good answer is trusted; `0s` asks signet on every request |
| `auth.verify_tls` | `yes` | Check the certificate of an `https` signet.  `no` accepts any, for a self-signed one |
| `auth.logout` | `/logout` | Where the editor posts to sign out, on the editor's own host |
| `auth.account` | `/account` | Signet's account page, which the user's name links to |
| `search.enabled` | `true` | The editor's page search |
| `hooks.pre_timeout` | `1m` | How long a `pre-publish` or `pre-unpublish` hook may run before it is killed, which refuses the operation |
| `apps` | `/etc/scribe/apps.d` | The apps bar's directory: one file per app ([The apps bar](#the-apps-bar)) |

`auth.cookie`, `auth.validate_url` and `auth.api_key_file` go together:
the server refuses to start with only some of them.

The command line overrides the file: `--content`, `--out`, `--listen`,
`--auth-redirect` and `--dev-user` set the settings of the same name,
and `--config` names the file.  `scribe init` writes a
`scribe.yaml.sample` with every setting commented out.

### site.yaml

| Setting | Default | Meaning |
|---|---|---|
| `title` | none, required | The name of the site |
| `base_url` | none, required | The address the site is served from, for the feed and the sitemap |
| `theme` | none, required | A directory in `themes/`; `scribe init` installs `basic` and sets it |
| `author` | none | The default author |
| `language` | `en` | The language of the site |
| `output_dir` | none | Where the site is built; relative to the content repository, so `../site-out` keeps it out of git |
| `nav` | none | The pages in the navigation, in order, by slug.  An unpublished page is left out; a slug that names no page is an error |
| `images.sizes` | `100vw` | The `sizes` of an image that has several sizes, like `"(max-width: 760px) 100vw, 760px"` |
| `access` | none | The membership levels, in the order the editor offers them.  A page for a level is written into the members' directory (`membership.dir`), and the member service decides, page by page, who may open it.  None: every page is public |
| `access[].name` | none, required | What a page names: lowercase letters, digits and dashes |
| `access[].label` | the name | What the editor shows |
| `access[].includes` | none | The levels whose pages this level gets as well, followed through: `vip` including `advanced` including `basic` gets the `basic` pages too |
| `access[].paid` | `no` | Whether a member pays for the level.  Not acted on yet |
| `membership` | none | Needed when `access` declares levels (`scribe-membership(7)`) |
| `membership.enabled` | off | `true` builds the pages for members; `false`, or not given, builds them nowhere |
| `membership.dir` | `members` | The directory every page for members is written into, whatever its levels; not `tags` or `assets`, and not a name the theme's or the site's `static/` uses |
| `membership.service` | `/membership` | Where the pages' script finds the member service: a path on the site's host |
| `membership.signet` | `/account` | Where the members' signet is on the site's host (its `base_path`): sign in, create an account, sign out |
| `membership.signin` | `signin` | The page to sign in, or create an account |
| `membership.signout` | `signout` | The page to sign out |
| `membership.manage` | `account` | The member's own page: level, mail, add-ons' settings |
| `membership.subscribe` | `subscribe` | The page the web server sends a reader without the level to |
| `membership.license` | none | The agreement a member accepts; none when not given |
| `membership.register` | `true` | Whether readers may create their own account at the members' signet; `false` and nothing offers it |
| `membership.mail.types` | none | The page types, by name (not the editor's label), whose first publish is mailed to the members; a page with the flag `nomail` is not.  None: nothing is mailed |
| `membership.addons` | none | Add-ons whose settings the member's page shows, a section each: `name`, `label`, `settings` (a path on the site's host) |
| `video` | `[youtube, vimeo]` | The providers whose videos a page may show.  `[]` turns videos off |

A key `site.yaml` does not have, at the top or inside a level, is
ignored, and every build says so: `scribe build` on its standard error,
`scribe serve` in its log, when it starts and on every build.

The `membership` pages are slugs.  While membership is on, the build
writes the sign-in, sign-out, account and subscribe pages from the
site's page of the slug, published, or with scribe's own words when
there is none; the license must be a published page of the site, and
the editor refuses to unpublish or delete it.  A page of the site
among them must be public.  Renaming one changes its line in
`site.yaml`.

### The editor under a path

By default the editor has its own host: its assets are at `/assets` and
its API at `/api`.  To share a host, set `base_path: /scribe`.  The
editor's links and API calls follow the prefix, and the server strips
it, so the proxy forwards it unchanged.  A request outside the prefix
is 404, and the bare prefix redirects to the prefix with a slash.

The prefix cannot start with `/api`, `/assets`, or one of signet's paths
(`/login`, `/logout`, `/session`, `/recover`, `/register`, `/account`,
`/health`, `/webauthn`, `/email-pin`, `/static`).  Pages keep site paths
(`/assets/<slug>/<file>`) whatever the prefix, so the same page
publishes at the site's root.

The editor then shares the site's origin, so the site's uploads need
the sandbox described in "The proxy".  Give the editor its own hostname
when you can.

## The proxy

Scribe does no TLS and no rate limiting, and does not check passwords.
The proxy is the only thing that may reach it, and it must:
- terminate TLS;
- sign the editors in;
- pass the signed-in user in `X-Forwarded-User` over HTTP, or in
  `REMOTE_USER` over FastCGI, or forward Signet's session cookie (see
  "Signing in").

Scribe trusts `X-Forwarded-User` completely: it becomes the author of
the git commit.  Anyone who can reach the server directly can write as
any user they name, so it listens on the loopback or a socket only the
proxy can open.

The proxy also serves the built site from disk.  It should send the
uploads a page publishes (under `/assets/`) the way the editor does:
an SVG with a sandbox `Content-Security-Policy`, so a script in it never
runs when the file is opened on its own, and every upload with
`X-Content-Type-Options: nosniff`.  An `<img>` still shows the SVG.
A site with membership levels also needs the proxy to guard the
members' directory, with the member service; see [Members pages](#members-pages).

With Caddy 2.8 or later (`examples/web-servers/Caddyfile` is the full
example):

```
(uploads) {
	header /assets/* X-Content-Type-Options nosniff
	@upload_svg path_regexp (?i)^/assets/.+\.svg$
	header @upload_svg Content-Security-Policy "sandbox; default-src 'none'; img-src 'self' data:; style-src 'unsafe-inline'; frame-ancestors 'none'"
}

example.com {
	import uploads
	root * /var/www/site
	file_server
}

edit.example.com {
	basic_auth {
		alice $2a$14$...   # caddy hash-password
	}
	reverse_proxy 127.0.0.1:8080 {
		header_up X-Forwarded-User {http.auth.user.id}
	}
}
```

With nginx or OpenBSD's httpd, scribe answers FastCGI on a Unix
socket: give `listen` a path, and point the web server at it.  Over
FastCGI the user is the web server's `REMOTE_USER`, the name it checked
the password for.  An `X-Forwarded-User` that arrives over FastCGI is
the client's own header (httpd passes them all on), so scribe drops it.
`examples/web-servers/nginx.conf` and `examples/web-servers/httpd.conf`
(OpenBSD 8.0 or later) are the full examples, with the public site and
the uploads' headers.  `docs/deploy-nginx-fastcgi.md` is the recipe
for OpenBSD, where both are chrooted to `/var/www`.

The three examples use their own ports, so they can run side by side:
Caddy serves the site on 8180 and the editor on 8181, nginx on 8280
and 8281, httpd on 8380 and 8381.  `make web-servers-check` runs each
of them against scribe on OpenBSD, FreeBSD and Debian.

## Signing in

Scribe takes the user from one of two places, and when both are given
they have to agree.

**The proxy's own login.**  The proxy checks the password and sets
`X-Forwarded-User` (over FastCGI, `REMOTE_USER`), as in the examples
above.  Every user is a
publisher.

**Signet.**  The browser holds Signet's session cookie, and scribe asks
Signet whose it is, as a registered client of its validation API
(`POST /api/v1/validate`).  Register scribe once, on the machine Signet
runs on, and keep the key it prints: it is shown only once.

```sh
doas -u _signet signet client-add --config /etc/signet/config.yaml scribe
# API key (shown once, store it now): sk_...
doas install -d -o root -g _scribe -m 0750 /etc/scribe
printf '%s\n' 'sk_...' | doas tee /etc/scribe/signet.key >/dev/null
doas chown root:_scribe /etc/scribe/signet.key
doas chmod 0640 /etc/scribe/signet.key
```

```yaml
auth:
  cookie: signetid
  validate_url: http://127.0.0.1:9090/api/v1/validate
  api_key_file: /etc/scribe/signet.key
  redirect: https://edit.example.com/login
```

The key is in its own file because `scribe.yaml` is usually readable by
others.  A Signet with a `base_path` has the API under it.

- A request with no session is sent to sign in if it asked for a page.
  An API request gets 401, with the login page in the answer, and the
  editor sends the browser there.
- A session Signet refuses is sent to sign in again.  A key Signet
  refuses, or a Signet that cannot be reached or is rate-limiting
  scribe, is 503: signing in again cannot fix it.
- Signet's answer is trusted for `auth.cache`.  The page list and
  publishing always ask again, so a revoked session cannot publish.
- Signet's own pages (`/login`, `/logout`, `/session`, `/recover`,
  `/register`, `/account`, `/webauthn/*`, `/email-pin/*`,
  `/static/js/webauthn.js`) are served on the editor's host, by the
  proxy: Signet only sends a visitor back to its own host, and refuses
  a sign-out posted from another.  The proxy passes `Host` unchanged.

### Roles

What a user may do comes from a role signet sends with the session, in
`claims.role` — set by signet's claims hook (`claims_hook` in signet's
configuration) when the user signs in. It is one string:

| | publisher | editor | contributor |
|---|---|---|---|
| open, search, history; create, save, reload; restore from the history; upload images | yes | yes | yes |
| rename or delete a page that is not on the site | yes | yes | no |
| rename or delete a page that is on the site | yes | no | no |
| publish, unpublish | yes | no | no |

- No `role` claim at all, or `null` — including a signet with no claims
  hook — is a **publisher**: nothing said, nothing taken away. So is a
  user named only by `X-Forwarded-User`, with no signet.
- Anything else that is not exactly `publisher`, `editor` or
  `contributor` (another case, a misspelling, a list) is a
  **contributor**. The key is the singular `role`, as in signet's own
  hook example; a hook that sends `roles` says nothing, so publisher.
- A refused operation answers **403** with `{"error", "role"}`. The
  editor asks `/api/me` for the role and hides what it may not do; the
  403 is the rule.
- The role is logged each time signet is asked, with the user:
  `auth: ed@example.com: role editor`, `...: no role claim: publisher`,
  `...: unknown role "x": contributor`.
- signet works the claims out at sign-in and keeps them with the
  session, so a changed role applies from the user's next sign-in.
- With `on_failure: fail-open` in signet's `claims_hook`, a hook that
  fails signs the user in with no claims, which is a publisher.
  `fail-closed` refuses the sign-in instead.

`examples/signet/signet-claims-roles.sh` is a claims hook that reads the roles
from a file, one `email,role` line per user
(`/etc/signet/scribe-roles.csv`, or `SCRIBE_ROLES`). A `*` line is the
role of everyone not listed; without one, an address not listed gets no
claim and is a publisher. A third field `admin` (`alice@example.com,publisher,admin`)
also gives the claim `members: admin`, for the members' administration
panel of `scribe-members(8)`. The sample `examples/signet/scribe-roles.csv` makes
everyone else a contributor. The port puts both in
`/usr/local/share/examples/scribe/signet/`; install them where signet can use them:

```sh
install -m 0755 signet-claims-roles.sh /usr/local/libexec/
install -m 0644 scribe-roles.csv /etc/signet/
```

```yaml
# signet's configuration
claims_hook:
  enabled: true
  program: "/usr/local/libexec/signet-claims-roles.sh"
  timeout_seconds: 5
  on_failure: "fail-closed"
```

The file must be readable by the user signet runs as (`_signet`), so it
lives with signet's configuration, not in `/etc/scribe`. A missing file
fails the hook, and `on_failure` decides.

## Using scribe

### Drafts, publishing and autosave

A page has two files.  `pages/<slug>.md` is the **live** version, which
the builder reads.  `drafts/<slug>.md` is the **working copy**, which
the editor writes.  Editing a published page does not change the site
until you publish it again, and a draft can never be published by
accident.  Unpublishing keeps the working copy.

Publishing rebuilds the whole site and runs the hooks, which can take a
while.  Until it is done the **Publish** button says *Publishing…* and a
notice under the top bar says what is happening.  Then the notice says
it is done and goes away by itself, or it says why the page was not
published (a `pre-publish` hook's refusal, for one) or what went wrong
after it was (the site could not be rebuilt), and stays until you
dismiss it.

The editor **saves by itself** a couple of seconds after you stop
typing.  An autosave writes the working copy without a commit, so
typing does not fill the history; the **Save** button commits, and so
does publishing.

| State | |
|---|---|
| **draft** | never published; not on the site |
| **published** | live, nothing waiting |
| **modified** | live, with changes that are not on the site yet |

Publishing moves a git tag, `published/<slug>`, to the commit that holds
the live version: a record of what was live and when.

### History and undo

Every commit that touched a page is its history.  **History** lists
them, with who made each and when, and shows what each version said.
**Restore this version** puts it back into the working copy, not onto
the site: you look at it, and publish it when you are happy.  The
history itself is never rewritten.  `git log -- pages/<slug>.md
drafts/<slug>.md` shows the same commits.

### Slugs and tags

**The slug is the file name.**  It follows the title until you type in
the slug field yourself.  Changing it renames the page in one commit:
the file moves, its assets move with it, the references to them in the
body are rewritten, and `site.yaml`'s `nav` and `membership` pages
follow.

**Tags** are labels on a page, normalized like slugs (`Web Dev` becomes
`web-dev`).  Each tag gets a page at `/tags/<tag>.html` when the theme
has a `tags.html` template, which every shipped theme has, and each
feed item lists its tags.

**Flags** mark a page for the theme to act on, such as `featured`.  Type
them in the Tags field as `#featured`: the page keeps them apart, under
`flags:` in its front matter, normalized like tags.  A flag makes no tag
page, link or feed category; a template asks for one with
`{{if .Page.HasFlag "featured"}}` and lists pages with `withflag` and
`withoutflag` (`scribe-themes(5)`).  The editor's tag filter lists the
flags after the tags.

### The page ID

Every page has an `id` in its front matter: a lowercase version 4 UUID,
given when the page is created or first published.  It never changes:
it survives a rename, a restore, unpublishing and publishing again.
Add-ons such as a comment engine key on it.  Templates see it as
`.Page.ID`, hooks as `SCRIBE_PAGE_ID`, and the editor shows it with a
copy button.  Two published pages with the same ID (a file copied by
hand) fail the build.

### Members pages

A site can keep pages for members.  `site.yaml` declares the levels
(`access`, above), each with a directory, and a level may include
others: `vip` including `basic` gets the `basic` pages too.  A page
whose `access` names a level is a members page; a page without one is
public.  In the editor, **Access** in the page details sets it.

`membership` in `site.yaml` is the switch: with `enabled: true` the
members pages are built; off, they are built nowhere, and the editor
says so beside **Access**.  It also names the pages members are sent
to (sign in, sign out, their account, subscribe, and an optional
license), which are pages of the site like any other.
`scribe-membership(7)` describes the whole of it, and its SETTING UP
lists the steps; `examples/membership/members.yaml` and
`examples/signet/signet-members.yaml` start the two configurations.

**The member service**, `scribe-members(8)`, keeps the members in a
SQLite database of its own: name, level, the license they accepted,
mail on or off, and a request to be deleted.  Signet authenticates; a
member is the signet account of the same address.  It answers the web
server's question (may this session open this page?) for Caddy and
nginx, and serves the members' files itself for OpenBSD's httpd, which
cannot ask (`examples/web-servers/*-levels*`).  The site's pages use its API to sign up,
accept the license, turn mail on or off, and ask to be deleted; a
mail's unsubscribe link needs no sign-in.  It runs as scribe's user and
builds with `make members` (it needs cgo, for SQLite; scribe itself does
not).  Its packages come in a later release.

**The membership pages** are scribe's own until the site publishes a
page of the slug to give its words (the license is always the site's).
The theme's `membership.html` writes them, with links to signet that
work without JavaScript, and the shipped themes' `site-members.js`
puts in their place what each is for: signing in and becoming a
member, signing out, the member's settings and leaving, why a page did
not open, and the license.  Scribe's pages are in no list, feed or
sitemap.  `examples/membership/pages` has one of each to copy and
reword, and `examples/signet/signet-theme.sh` gives signet's own pages
the site's name and colours.

**Add-ons** (a comment service, say) build on the member service rather
than keeping members of their own: signet says who the reader is,
`scribe-members`' check says whether they may read a page, they keep
their own tables in the member database, and each can have a section of
settings on the member's page (`membership.addons`).
`scribe-membership(7)`, ADD-ONS, is the contract.

**The members' administration** is a panel of `scribe-members` at
`/membership/admin/`, apart from the editor: the members and their
levels, adding one, the accounts that asked to be deleted (lock each in
the members' signet, then mark it), and removing a record.  Its users
are editors, signed in to the editors' signet, whose session has the
claim `members: admin` (a third field `admin` in the roles file).  Set
`admin:` in `members.yaml` to have it; `make members-check` tries it in
a browser.

The build writes the site once: a public page at the root, and a page
for members in the members' directory (`membership.dir`, `members` by
default), whatever its levels:

```
site-out/
├── index.html, feed.xml, tags/                every page, the members' marked
├── sitemap.xml                                public pages only
├── <slug>.html, assets/<slug>/                a public page; a members page's picture
├── subscribe.html, signin.html, …             the membership pages, public
└── members/                                   the members' pages and their files,
    └── .access.json                           and each one's levels
```

**Every list shows the members' pages** (the front page, the tag pages,
the feed), by their title, description and picture, never their text,
marked "Members"; a page's first image is public for that, its other
files are not.  The sitemap leaves them out.  A reader who opens one is
sent to sign in, or to the subscribe page; a member reads it.  Levels
come and go in `site.yaml` without a page's address changing.

**Who may open a page is the web server's to enforce**, asking the
member service, since scribe does not serve the site.  The examples
`Caddyfile-levels` and `nginx-levels.conf` ask `scribe-members` by
forward-auth, and `httpd-levels.conf` hands the members' directory to
it over FastCGI, one rule for every level: a visitor who is not signed
in goes to the sign-in page and comes back, and one without the level
goes to the subscribe page.  `scribe-members` decides from the
`.access.json` the build writes.  `scribe-serve(8)` says what the web
server must do.

Hooks are told a page's levels and address; the search index sample
lists the members' pages by title and description, and mail on publish
mails the members who turned mail on and can read the page, through
`scribe-members mail-publish`, each message with its own unsubscribe
link ([Hooks](#hooks)).

**Mail** goes out on a page's first publish, only for the page types
`membership: mail: types` names (none: nothing is mailed), and not for
a page with the flag `#nomail`; the page details say which it is.  The
messages are queued in the member database and sent through
`mail.provider`: the system's `sendmail`, or Mailgun's API.  Bounces
come back to an address of each message's own (`mail.bounces`, handed
to `scribe-members bounce` by the mail service) or from Mailgun's event
log; an address that bounced, or whose member reported the mail as
spam, is mailed no more until the member, or the administrator in the
panel, says it works again.  The panel's Mail section shows what was
sent and what bounced.  `examples/mail/mail-check` checks the domain's
records (SPF, as a receiver works it out; DKIM; DMARC and whether the
mail aligns with it), and `scribe-members check` warns of a From
address DMARC would fail.

### The page details

The title, date, tags and the rest of the front matter are edited in
the page details, above the page.  The chevron in their header hides
them, down to the header, to give the page the room, and brings them
back; so does a click anywhere on the hidden header.  The other button
moves them to a column on the right of the page, and back to the top;
they hide there the same way, down to a narrow strip.  A window too
narrow for the column keeps them on top.  When a detail needs attention
while they are hidden (a page type the theme no longer has, or a level
`site.yaml` does not have), a red `!` shows in the header.  The browser
remembers where they are and whether they are shown.  On a site that
mails its members, the `i` beside the tags says whether publishing the
page will mail them.  A site's add-ons (`scribe-addons(5)`) add fields
of their own to the details, and their own `i` text; when an add-on
does not answer, the field says so, and the page can still be saved.

The theme describes each **Page type**; the `i` beside the menu shows
the chosen type's description.  A page type the theme does not have is
said under the menu, in red.

On a site whose `site.yaml` declares membership levels, **Access** has a
box per level.  None ticked is a public page.  A ticked level reaches the
levels that include it too, and the `i` beside the boxes says who can
read the page.  Publishing refuses a level the site does not have, and
says so under the boxes, in red.

### Search and the page list

The search field finds the pages whose title or text hold every word
asked for, drafts included.  The page list is last edited first, and
filters narrow it: the state, the author, the tag, and, once a page
names a level, who it is for.  A page for members has a lock beside it.
The browser remembers the filters.

### Markdown

The editor and the builder agree on CommonMark with GFM tables,
strikethrough and task lists.  Raw HTML is kept as inert text and left
out of the site; footnotes are not supported.  The formatted editor
writes one canonical form (`*` bullets, `***` breaks), so hand-written
Markdown is rewritten on its first save there, with the same result on
the site.

**Markdown**, at the end of the toolbar, shows the page as Markdown
instead, in a plain text box, and switches back.  It is the body only:
the title, date, tags and the rest stay in the page details, as they
do in the formatted editor.  What is typed there is saved exactly as
typed, by the autosave and by **Save**, until the page is edited in the
formatted editor again.  Switching is not an edit by itself.  The
formatting buttons are off in the Markdown view; **Image** uploads a
file and writes its Markdown at the cursor.  The browser remembers which
view you used last.

**Image** uploads a picture and asks for its description, the alt text
that a screen reader reads and that shows when the picture cannot.
Click a picture in the page to change it; leave it empty for a picture
that is only decoration.  In the editor a picture is shrunk to the
width of the page; on the site its size is the theme's (the shipped
themes keep it within the page).

**Video** puts a YouTube or Vimeo video in the page: give its address
and a title.  In the Markdown it is an image whose address is the
video's, `![The title](https://youtu.be/…)`; alone in its paragraph it
is a player on the site, and in a sentence a link to it.  The editor
shows it as a card and loads nothing from the provider; click the card
to change the title.  On the site the shipped themes show a button that
loads the player only when a reader presses it, from
`youtube-nocookie.com` or with Vimeo's do-not-track; until then nothing
is fetched from the provider.  Other Markdown programs show it as a
broken image.  `video` in `site.yaml` limits the providers.

**Link** links the selected text to the address you give.  With the
cursor in a link, it shows that link's address to change; an empty
address removes the link.  With nothing selected, the address is put in
as its own link.

### The apps bar

The editor and the add-ons' pages (the members' panel) are a click
apart: a bar of icons at the top of the window or on its right, one for
each app the user may see, the app they are in marked.  The button at
its end moves it, and the browser remembers where.  Each app is a file
in the apps directory (`apps:`, `/etc/scribe/apps.d`), and the bar
follows the files' names: `01-editor.yaml`, `02-members.yaml`.

```yaml
# /etc/scribe/apps.d/02-members.yaml
name: Members
url: /membership/admin/
icon: /etc/scribe/apps.d/members.svg
claim:
  members: admin
```

`roles` and `claim` say who sees the icon; the app still decides who may
use it.  An app adds or removes its own file, and loads the bar on its
pages with `<script src="/editor/apps/bar.js" defer></script>`; the
members' panel does when `members.yaml` has `admin: apps_bar:
/editor/apps/bar.js`.  `examples/apps` has the editor's and the panel's
files and icons.  `scribe-serve(8)`, APPS.

## Themes

How a site looks is up to its theme: a directory in `themes/`, named by
`theme:` in `site.yaml`.  Installing one is copying it there and setting
`theme:`.  A site's copy of a theme is its own: upgrading scribe never
changes it.  The theme declares the page types an author can pick in
the editor.

Four themes ship with scribe, all responsive, light and dark (with a
toggle), and free of any outside font, library or CDN:

| Theme | Where | What | Page types |
|---|---|---|---|
| `basic` | `scribe init` | One column; follows the system's light or dark, no script | page |
| `blog` | `examples/themes/` | A journal: serif column, date in the margin, archive by year | page, wide, plain |
| `news` | `examples/themes/` | A local paper: the newest story leads, the rest in columns, tags as sections | page, brief, feature |
| `docs` | `examples/themes/` | A manual: nav sidebar in order, table of contents, previous and next | page, reference, landing |

The packages install the examples in
`/usr/local/share/examples/scribe/themes/`.  `scribe-themes(5)` is
everything a theme author needs.

## Hooks

A hook is a program in the content repository's `hooks/`, run on an
event.  A `pre-publish` or `pre-unpublish` hook may refuse by exiting
non-zero, and the editor shows what it printed.  A `post-*` hook cannot
undo what was done, but the editor says when one fails.

`examples/hooks/` has a check before publishing, image sizes for
`srcset` with ImageMagick, mail on publish, a search index, Pagefind,
and `run-parts` to run several for one event.  Nothing installs a hook
into a site: that is the administrator's choice.  `scribe-hooks(8)` is
the contract.

On a site with membership levels a hook is told a page's levels, the
levels it reaches and its address (`SCRIBE_ACCESS`, `SCRIBE_REACH`,
`SCRIBE_URL`), and `post-build` the levels (`SCRIBE_LEVELS`); every hook
is told whether membership is on (`SCRIBE_MEMBERSHIP`) and the members'
directory (`SCRIBE_MEMBERS`).  The search index sample lists the
members' pages by title and description, Pagefind indexes the public
pages only,
and mail on publish, with membership on, mails the members through
`scribe-members mail-publish`, and with it off mails nobody.

## The content repository

```
content/
├── site.yaml      the site's settings
├── pages/*.md     the live version of each published page
├── drafts/*.md    the working copy of each page being written
├── assets/<slug>/ uploaded files, named <sha8>-<name>.<ext>
├── themes/<name>/ the theme: theme.yaml, templates/, static/
├── static/        the site's own files, copied over the theme's
└── hooks/         pre-publish, pre-unpublish, post-publish, post-build, ...
```

Pages are Markdown with YAML front matter.  Every save, publish and
unpublish is one git commit, by the user who made it.
`docs/AGENTS-content.md` is the guide to writing pages, templates and
hooks, written to be handed to an LLM.

The repository belongs to the user scribe runs as (`_scribe` in the
packages): its top directory, `.git` and everything in it.  git refuses
to work in a repository that belongs to someone else ("detected dubious
ownership"), so if it does not, every save writes the file and then
fails at the commit: the editor reports "write failed", while the
change is there after a reload.  To hand a repository to the service
(the path is OpenBSD's; use the system's from the table above):

```sh
chown -R _scribe:_scribe /var/www/scribe/content
```

Run git in it as that user from then on (`doas -u _scribe git ...` or
`sudo -H -u _scribe git ...`): a git command run as root can leave files in
`.git` that the service cannot write.  To keep another owner instead,
trust the directory in the service user's own git configuration (its
home has to exist and belong to it), and restart the service:

```sh
doas -u _scribe git config --global --add safe.directory /var/www/scribe/content
```

A `git config --global` run as yourself or as root does not help: it
writes your configuration, not the service's.  The reason for a failed
commit is in the service's log, as `api: <action> <slug>: ...`:
`/var/log/daemon` on OpenBSD, `/var/log/daemon.log` on FreeBSD,
`journalctl -u scribe` (or `scribe@<name>`) on Debian, and
`docker logs` for the image.

## Upgrading

- **To 0.30.0 (the apps bar):** nothing to change.  The editor shows a
  bar of icons for the apps in `/etc/scribe/apps.d` (scribe.yaml
  `apps:`), one file per app; with no directory there is no bar.  Copy
  `examples/apps` there to put the editor and the members' panel a click
  apart, and add `apps_bar: /editor/apps/bar.js` (the editor's
  `base_path`, then `/apps/bar.js`) under `admin:` in `members.yaml` for
  the panel to show the bar too ([The apps bar](#the-apps-bar)).
- **To 0.29.0 (mail providers):** mail on publish is opt-in: only a
  page whose type `membership: mail: types:` names is mailed (by the
  type's name in the theme, not its label), on its first publish, and
  not one with the flag `nomail`.  A site that mailed every new page
  adds `mail: types: [...]` to its `membership` section; without it,
  nobody is mailed.  The member database moves to schema 2 when
  `scribe-members` first opens it (the address's mail state, the mail
  queue, bounces), so 0.28.0 cannot open it after.  `mail-publish`
  queues the messages and sends them; `scribe-members serve` sends what
  is left, and sends again what failed for a reason that may pass.
  New in `members.yaml`: `mail.provider` (`sendmail`) and
  `mail.bounces`, which sends each message from an address of its own;
  the mail service hands the bounces to `scribe-members bounce`
  (`examples/membership/smtpd-bounces.conf` for OpenBSD's smtpd), and
  an address that bounced, or whose member complained, is mailed no
  more until the member turns mail on again.  `mail.provider: mailgun`
  (`mail.mailgun`: domain, region, API key file) sends through
  Mailgun's API instead, and reads its event log for bounces and
  complaints (`scribe-members(8)`, MAILGUN).
  `examples/mail/mail-check <domain>` checks the domain's mail
  records (MX, SPF, DKIM, DMARC, reverse DNS) for the administrator.
- **To 0.28.0 (one site, the members' pages under `/members/`):** the
  site is no longer written once per level.  Every page for members is
  at `/members/<slug>.html` (`membership: dir`), whatever its levels,
  and every list shows it, marked, without its text.  Remove `dir:`
  from each level in `site.yaml` (it is an error until then).  Replace
  the web server's rule per level with the one for `/members/` of the
  new `Caddyfile-levels`, `nginx-levels.conf` or `httpd-levels.conf`.
  A theme of one's own: its `{{with .Level}}` code does nothing now
  (`.Level` is always empty, and its home link is `/`); mark the
  members' pages in its lists with `.Members` (the shipped themes'
  `members-mark`, `members-note` and their CSS), take a list's picture
  from `.Picture`, which is public for a members page too, and write
  the feed's links with `url`.  Hooks get `SCRIBE_MEMBERS`;
  `SCRIBE_LEVELS` is the names only, and `SCRIBE_URLS` one address.
  The old addresses (`/basic/<slug>.html`) are gone.
- **To 0.27.0 (built-in membership pages):** nothing needed.  The
  site's sign-in, sign-out, account and subscribe pages keep working,
  and may now be unpublished or deleted to use scribe's own words; the
  license is still the site's page.  A theme of one's own may add
  `templates/membership.html` and the links of the shipped themes'
  `membership-box` (`scribe-themes(5)`, MEMBERSHIP), and give
  `site-members.js` `data-register`; `membership` is no longer a name
  a theme may declare as a page type.  A site whose readers cannot
  create their own account sets `membership: register: false`.
- **To 0.26.0 (membership):** a site with `access` levels needs a
  `membership` section, and the top-level `subscribe` key moves into it;
  both are errors naming the fix until then.  Add

  ```yaml
  membership:
    enabled: true
    subscribe: subscribe      # the old subscribe value
  ```

  and publish public pages for `signin`, `signout`, `account` and
  `subscribe` (or name others in the section): the builder no longer
  writes a subscribe page of its own, and the build stops while one is
  missing.  `enabled: false` keeps the levels' pages off the site.
  `post-publish-notify` no longer reads `hooks/publish-notify.d/`: on a
  site with membership only members get mail, from the member database
  (`scribe-members mail-publish`), and with membership off nobody does;
  `PUBLISH_NOTIFY` is still the list of a site without membership.
  The web server asks `scribe-members` rather than signet's `tier`
  claim: set up the member service (`scribe-members(8)`; its database
  goes in a directory of its own, mode 770, which it makes when it is
  not there and refuses when others may enter it), move the
  members' signet under `/account` (its `base_path`, or name another in
  `membership: signet`), sign the existing members up (or add them in
  the panel), and take the level rules from the new `Caddyfile-levels`,
  `nginx-levels.conf` or `httpd-levels.conf`; the claims hook that gave
  `tier` is no longer used.
- **To 0.25.2:** nothing to do; 0.25.1's test of the change below
  could fail on OpenBSD, and so could its package build.
- **To 0.25.1 (faster builds):** a file the live site already has
  unchanged is hard-linked from it instead of copied, so a publish no
  longer copies every image again.  The first build after the upgrade
  still copies them all.  A `post-build` hook that changes a file of the
  site should write a new file and rename it over, not write into it
  (`scribe-hooks(8)`).
- **To 0.25.0 (videos):** an image whose address is a YouTube or
  Vimeo video is now a video.  A site's own copy of a shipped theme shows
  it as a link until `static/site-video.js` and the theme's
  `figure.video` rules are copied from the new theme, with the
  `<script src="/site-video.js" defer>` in its head
  (`scribe-themes(5)`, VIDEOS).  `video: []` in `site.yaml` keeps such
  images as images.
- **To 0.25.0 (flags):** a tag written `"#name"` was the tag `name`;
  it is now a flag, saved under `flags:`.  An empty entry in `tags` or
  `flags` is now an error: a hand-written `- #name` is a YAML comment,
  and was dropped without a word.  The shipped themes do nothing with
  flags, so a site looks the same until its theme asks for them.
- **To 0.24.0 (membership levels):** nothing changes for a site
  without `access` in `site.yaml`, except:
  - `site.yaml` keys scribe does not know are now logged as warnings at
    each build, so a misspelt key shows.
  - A hook no longer inherits `SCRIBE_*` variables from scribe's own
    environment.
  - `post-build-search-index` lists the pages the build wrote, so run it
    after the build (as `post-build`), not on its own before one.
  - `post-publish-notify` uses `hooks/publish-notify.d/` when that
    directory exists, in place of `PUBLISH_NOTIFY`.
  - A file the build cannot delete beside the output directory no longer
    stops every later build: what is left of `<output>.old` is renamed
    to `<output>.old.stale-*` with a warning, for the administrator to
    delete.

  To add levels: a custom theme should build its links with `url` and
  `tagurl` and its home link with the level's directory
  (`scribe-themes(5)`), and copy the new `site-search.js`; the shipped
  themes do this already.  Then put the level directories behind the web
  server (`Caddyfile-levels`, `nginx-levels.conf`).
- **From before 0.21.0, over FastCGI:** the user's name comes from
  `REMOTE_USER` only, and an `X-Forwarded-User` header is dropped.  In
  nginx, replace `fastcgi_param HTTP_X_FORWARDED_USER $remote_user;`
  with `fastcgi_param REMOTE_USER $remote_user;`.  With Signet alone
  nothing changes.
- **To the packages (0.20.0), from a scribe run as another user:** the
  service runs as `_scribe`, so each content repository has to belong to
  it, or every save ends in "write failed" at the commit; see
  [The content repository](#the-content-repository).  The output goes
  to the system's log (named there), not to a file of its own.
- **From before 0.19.0:** sites kept `templates/` and `static/` at the
  root, which no longer builds.  Move them into `themes/<name>/`, write
  a `theme.yaml` and set `theme:`; `scribe-themes(5)` has the steps.
- **From before 0.18.0:** run `scribe page-ids [--dry-run] <content-dir>`
  once, which gives an ID to every page without one, in one commit,
  before setting up an add-on that relies on the ID.
- **Back to 0.17.0 or earlier:** those versions cannot read a page with
  an `id`, so going back means removing the field.

## Documentation

The manual pages are the reference, and every package installs them:

```
man scribe             # the commands
man scribe-serve       # the server, its configuration and the proxy
man scribe-content     # the content repository and site.yaml
man scribe-themes      # themes: how a site looks, and how to make one
man scribe-membership  # members: the levels, membership and the web server
man scribe-members     # the member service
man scribe-api         # the HTTP API
man scribe-hooks       # the hook contract
```

`man -l man/scribe-serve.8` reads one from the source tree.

The guides in `docs/`:

```
docs/DESIGN.md               how scribe works, and why
docs/AGENTS-content.md       writing pages, templates and hooks; written
                             to be handed to an LLM
docs/deploy-nginx-fastcgi.md nginx in front of the editor over FastCGI
docs/CONTRIBUTING.md         working on scribe, and pull requests
docs/SECURITY.md             reporting a vulnerability
```

And working samples in `examples/`: `themes/`, `hooks/`, `signet/` and
`web-servers/` (Caddy, nginx and OpenBSD httpd).

## Software bill of materials

Each source archive carries `sbom.spdx.json`, an SPDX 2.3 list of
everything compiled into scribe: each Go module and each npm package in
the client, with its version, license and source.  `THIRD-PARTY-NOTICES`
carries their license texts.  Each release attaches the same file,
named like the tarball: `scribe-0.20.0.spdx.json` beside
`scribe-0.20.0.tar.gz`.

## Written by AI

Scribe's code, tests, packaging and documentation were written by an AI
model: Anthropic's Claude, working through Claude Code.  A person
directed the work.  They decided what scribe should do and how it should
behave, reviewed the changes, and used it on real OpenBSD, FreeBSD and
Linux systems with real browsers.

The tests (`make test`, `make e2e`, the client tests and
`make themes-check`) are how the behaviour is checked.  Like any
software, scribe may contain mistakes.  It writes to a git repository
and to a web server's files on behalf of the people signed in, so read
`docs/SECURITY.md`, review it before you rely on it, and report
problems.

## Contributing and security

Pull requests and issues are welcome; `docs/CONTRIBUTING.md` says how.
Report a security problem privately, as `docs/SECURITY.md` describes.

## License

MIT; see `LICENSE`.  Copyright (c) 2026 Obtuse Networking LLC.  Other
projects' code keeps its own license; see `THIRD-PARTY-NOTICES`.

<!-- Copyright (c) 2026 Obtuse Networking LLC
     SPDX-License-Identifier: MIT -->
