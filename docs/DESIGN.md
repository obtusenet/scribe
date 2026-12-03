# How scribe works, and why

This is the design of scribe: what it is made of, the rules each part
keeps, and the reasons for them.  The manual pages are the reference for
using it (`scribe(1)` and the pages it names); this document is for
someone changing it.

## The shape

```
 browser: the editor (Milkdown), served by scribe
        |  HTTPS
        v
 proxy: TLS, sign-in (basic auth, or a Signet cookie), serves the site
        |  HTTP on the loopback, or FastCGI on a Unix socket
        v
 scribe serve: the editor's files and the API under /api
        |
        +-- git (the program) --> the content repository
        |
        +-- the builder: goldmark and html/template --> the site, on disk
        |
        +-- hooks: programs in hooks/, run around saves and publishes
```

One binary has the subcommands `serve`, `build`, `init`, `page-ids` and
`version`.  The editor's client is built with Vite and embedded with
`go:embed`, so a server needs the binary, git and a content repository,
and nothing from npm.

There are two repositories.  The application's (this one) holds code.
A site's content repository holds its pages, assets, theme, hooks and
`site.yaml`.  Scribe writes to the content repository; it never pushes
it anywhere.  Backing it up is the administrator's (a clone, a bundle,
rsync).

## Choices, and what they were chosen over

| Question | Chosen | Instead of, and why not |
|---|---|---|
| Server language | Go: one static binary that embeds the client, with the standard library's HTTP server | Python: an interpreter and packages to keep on the server |
| Editor | Milkdown: its document model is Markdown, so Markdown goes in and comes out | Block editors such as Editor.js: a lossy converter between blocks and Markdown |
| Site builder | Its own, in the same binary, on goldmark | 11ty and other generators: a Node runtime on the server.  One can still run as a hook |
| Extending it | Hooks: programs in `hooks/`, in any language | Go plugins (fragile across builds), or an embedded language |
| Storage | git: the repository is the store, and its history is the undo | A database: a second store to back up, and history to build by hand |
| Two people, one page | An ETag and `If-Match`; a stale save gets 412 and a dialog | CRDTs: too much for a few writers.  Last write wins blindly: data loss |
| Signing in | The proxy's, or a Signet session checked by scribe | Its own accounts: one more password store for a few people |
| FastCGI | `net/http/fcgi`, chosen by the shape of the one `listen` address | A second setting that could disagree with `listen`, or a second binary |

**The server never converts content.**  The Markdown body is produced
only by the client and written to the file as it arrives; the server
writes the front matter around it.  The builder renders the same bytes.

## The content repository

```
site.yaml         the site's settings
pages/<slug>.md   the live version of each published page
drafts/<slug>.md  the working copy of each page being written
assets/<slug>/    uploaded files, one directory per page
themes/<name>/    templates and static files
static/           the site's own files, copied over the theme's
hooks/            hook programs
```

`scribe-content(5)` describes every file and field.

- **The slug is the file name**: lowercase letters, digits and dashes,
  at most 64 characters, checked on every request, with the resolved
  path checked to be inside the repository.  A rename moves the files
  and the assets in one commit, and fixes `nav` in `site.yaml`.
- **Two homes for a page.**  The editor writes `drafts/`; the builder
  reads only `pages/`.  Publishing copies the draft to `pages/`.  A
  draft can never reach the site by accident, and unpublishing keeps
  the work.  A page is *draft* (never published), *published* (live,
  nothing waiting) or *modified* (live, with changes not on the site).
- **Autosave writes the working copy without a commit**, so typing does
  not fill the history.  Save commits; publish commits the live version
  and moves the tag `published/<slug>` to it, as a record.
- **The page ID**: a lowercase version 4 UUID, given once, when the page
  is created or first published.  A save keeps it whatever the client
  sends, and it survives a rename, a restore and unpublishing.  Add-ons
  such as a comment service key on it.  Two published pages with one ID
  fail the build.
- **An unknown front-matter field is an error**, so a typo in a file
  edited by hand is reported, not dropped.

## Git

- Each commit names exactly the paths it staged.  A file staged by hand
  is never swept in, and nothing staged means no commit.
- Messages are `<slug>: <action> by <user>`, with the action one of
  create, save, delete, publish, unpublish or restore; a rename is
  `<old> -> <new>: save by <user>`.  The author is the user signed in.
- History is never rewritten.  A restore puts an old version into the
  working copy, as an edit to look at and publish.
- One mutex is held around git operations.  Scribe is for a handful of
  writers, so nothing cleverer is needed.

## The Markdown subset

The editor and the builder agree on one subset: CommonMark with GFM
tables, strikethrough and task lists.  Footnotes and raw HTML are not
part of it.  goldmark runs without raw HTML, so HTML typed into a page
is kept as inert text and left out of the output.

The formatted editor writes a canonical form (`*` bullets, `***`
rules, `| --- |` table delimiters).  Markdown written by hand is
rewritten to it on the first save from there; the rewrite is
idempotent, and `internal/build/canonical_test.go` checks that the
canonical and the hand-written forms render to the same HTML.

The client's Markdown view (`web/src/source.ts`) edits the body as
plain text and saves it word for word.  It changes nothing on the
server's side: the body is still the client's, and the server still
writes it as it arrives.  Switching from it back to the formatted
editor loads the text as a load, not an edit, so the canonical form is
only written once the page is edited there.

### Videos

A video is an image whose address is a YouTube or Vimeo video, so the
Markdown stays Markdown (other programs show a broken image, which was
accepted) and the editor needs no new node.  The builder reads the
address, checks the ID and writes every address on the page from it, so
nothing the writer typed reaches a player's `src`.  It writes facts, a
link in `<figure class="video">` with the player's address in
`data-video-embed`, and the theme's `site-video.js` decides what a
reader sees: the shipped themes load the player on a click, so a page
fetches nothing from the provider until the reader asks.  The choice
over a `video` template per theme was that a theme without one still
shows a working link, and a feed reader gets one.  The editor shows a
card, never the player, for the same reason.  `site.yaml` `video` names
the providers a site allows.

## Who is asking

Every API request needs an identity, or it gets 401.  There are two
sources, and when both are present they must name the same person:

- **A session cookie**, checked with Signet's `POST /api/v1/validate`,
  as a client registered with an API key.  A good answer is cached for
  `cache` (a minute by default).  The page list and publishing are
  checked again without the cache, so a revoked session cannot publish.
- **The proxy's name for the user**, after its own sign-in:
  `X-Forwarded-User` over HTTP, `REMOTE_USER` over FastCGI.  Scribe
  trusts it completely, which is why a TCP listener must stay on the
  loopback, or the socket be reachable only by the proxy.  Over FastCGI
  the `HTTP_*` parameters are the client's own headers (OpenBSD httpd
  passes them all on, and cannot set one of its own), so an
  `X-Forwarded-User` there is dropped, and `REMOTE_USER`, which the web
  server sends only for a request it authenticated (RFC 3875 §4.1.11),
  takes its place.  The FastCGI listener does this before the request
  reaches the API, so the rest of the server sees one header either way.

`--dev-user` skips both, for development only, and logs a warning.

### Roles

A role comes from Signet's `claims.role`: `"publisher"`, `"editor"` or
`"contributor"`.  No role claim, or no Signet at all, means publisher:
nothing was said, so nothing is taken away.  Any other value means
contributor, and is logged: a role was meant, so the least is given.

| Operation | publisher | editor | contributor |
|---|---|---|---|
| list, open, search, history | ✓ | ✓ | ✓ |
| create, save, autosave, restore into the draft | ✓ | ✓ | ✓ |
| upload an image | ✓ | ✓ | ✓ |
| rename or delete a page that is not live | ✓ | ✓ | ✗ |
| rename or delete a live page | ✓ | ✗ | ✗ |
| publish, unpublish | ✓ | ✗ | ✗ |

The table is one place in the code (`internal/api/permissions.go`);
`internal/api/roles_test.go` checks every cell for every role.  A
refusal is 403 with the role.  `/api/me` tells the client what the role
may do, so the client hides what it cannot use; the server's 403 is the
rule.

## Hooks

Hooks are executables in the content repository's `hooks/`, named after
their event.  `scribe-hooks(8)` is the contract.

- `pre-*` hooks run before an operation and may refuse it: the operation
  does not happen, and the user sees the hook's message.
- `post-*` hooks run after the operation succeeded.  A failure is
  logged and reported to the user, and the operation stands: hooks
  never roll back a commit.
- On publish: the commit, the build, `post-build`, then `post-publish`.
  A failed build does not fail the request; the answer carries a
  warning.
- Each hook runs in the content repository with `SCRIBE_EVENT`,
  `SCRIBE_SLUG`, `SCRIBE_USER`, `SCRIBE_CONTENT` and `SCRIBE_OUT`, and
  is bounded by a timeout.

## The builder and themes

`scribe build`, and every publish, renders `pages/` with the theme named
in `site.yaml` into the output directory.  The theme declares its page
types; a page whose `template` names a type the theme does not declare
fails the build.  `scribe-themes(5)` is the contract.

The build writes a new directory beside the output and swaps it in by
renaming, so the site is never half written.  For that reason the
output directory cannot itself be a mount point.  The previous site
goes to `<output>.old` and is deleted once the new one is in place.
A file the builder may not delete (one another user put there) does not
fail the build: the site is already in place, so it is a warning, and
the next build renames what is left of `.old` (or of a stuck `.tmp`)
to `.stale-…` beside it, names it in a warning, and carries on.
Deleting it is left to the administrator.

Every file of the site is written on every build, but a file the live
site already has unchanged (the same size and modification time as its
source) is hard-linked from it rather than copied: a site's images are
most of its bytes, and copying them again made each publish of a site
with a few hundred megabytes of them take a minute.  A copy is given
its source's time so that the next build finds it.  The links are only
between the live site and the new one, never into the content
repository, so nothing done to the site's files changes the
repository's; and the builder replaces a file in the new tree, never
writes into it, since it may be linked to the site being served.

The site is served from disk by the proxy, never by scribe.
The editor serves uploads with a sandbox `Content-Security-Policy`,
because an SVG can carry script; the proxy examples give the site's
copies under `/assets/` the same header, which matters most when the
editor shares the site's host.

## Members pages

A site with the members' add-on (`addons/populi`, see Add-ons) has
membership levels, and a page can name the levels that may read it.
The build writes such a page once, into the add-on's restricted
directory, and the web server guards the directory by asking the
member service, page by page, whether the session's level reaches it.

- **One site, not a copy per level.**  Until 0.28.0 a page was copied
  into a directory per level that could read it, so that the web
  server's rule was a path prefix per level.  But which copy a reader
  saw followed the address, not the session: a signed-in member who
  clicked the masthead, or opened `/`, was on the public site, without
  their pages.  Now every page is written once, the members' pages in
  `/members/` whatever their levels, and every list shows them, marked,
  without their text (as Ghost did for the site this was made for).
  The address of a page no longer depends on the levels, so levels
  come and go in the add-on's `populi.yaml` alone.
- **The build says, the member service decides.**  The build writes
  `/members/.access.json`, each page's levels, swapped in with the
  site, so the member service decides from the site being served, not
  from pages that may not be built yet.  A dotfile: never served.
- **A picture in public.**  A list that shows a picture of each page
  would show a broken one for a members page; the page's first image is
  written public as well.  Its other files stay with it.
- **The web server enforces, the member service decides.**  Scribe
  does not serve the site, and nothing about who may read a page
  depends on the editor running.  The site stays files; scribe-members
  answers the question from its database (signet saying who the session
  is), and the web server enforces it, by forward-auth, or for httpd by
  handing the members' directory to it.  With either down, nothing
  opens.
- **A redirect to the subscribe page.**  A reader without the level is
  sent to a page the site publishes, which can say how to join.  The
  web server sends it, since only it knows the answer.
- **The add-on's directory is the switch.**  Until 0.31.0 it was
  `site.yaml`'s `membership: enabled`.  A page with `access` on a site
  without the add-on is refused and stops the build, rather than going
  anywhere by default, so removing members can never put their pages on
  the public site.
- **The pages members are sent to have the add-on's words, and the
  site's win** (sign in, sign out, their account, subscribe).  Until
  0.27.0 the site had to write each; a site that does not care what
  they say should not have to.  A published page of the slug gives the
  words; the license alone has none of the add-on's, since its words
  are the agreement.  The theme writes them with links that work
  without JavaScript.
- **A member service apart from the editor.**  Members are kept by
  `scribe-members`, its own program and process, so the editor's server
  never answers a member and a member's account can never reach it.
  Signet only authenticates; the service decides access from its
  database, read on every request, so a change of level, a declined
  license or a request to be deleted counts at once rather than at the
  next sign-in, as a claim fixed at sign-in would.  It is a second
  binary because SQLite (through mattn/go-sqlite3, as signet uses) needs
  cgo; scribe stays without.
- **One database, shared with add-ons.**  Comments and other add-ons
  keep their own tables in the same file and read the members table;
  only the service writes it.  SQLite cannot enforce that, so it is a
  rule, and add-ons are trusted to keep it.
- **The members are managed by editors, not members.**  The panel is
  the member service's, apart from the editor, and its users come from
  the editors' signet with a claim of their own (`members: admin`), not
  a fourth role: a role is one value, and an unknown one is a
  contributor, so managing members is not tied to publishing.
- **Unsubscribing takes a button, not a link.**  Mail scanners open
  links; a page with a POST button, and the RFC 8058 one-click POST,
  are what unsubscribe.
- **The feed lists the members' pages, the sitemap does not.**  A feed
  reader cannot sign in, but its reader can, from the link; a crawler
  would only be sent to sign in.
- **Facts, not policy, for add-ons.**  Hooks are told a page's
  `access` and its address; what the names mean (who can read it, who
  is mailed) is the members' add-on's, and its own hooks act on them.

### Mail to the members

- **Opt-in by page type.**  Mail goes out on a first publish only for
  the types `populi.yaml`'s `mail: types` names, and not for a page with
  `#nomail`.  Until 0.29.0 every first publish was mailed; a site that
  turns membership on should not start mailing its static pages.  A
  type is named as `theme.yaml` has it (until 0.31.0 the build refused
  a name the theme lacked; the build no longer reads the add-on's
  settings, and the editor's i beside the tags says what is mailed).
- **Providers compiled in, chosen in `members.yaml`.**  Go's plugin
  package is not on OpenBSD and is fragile elsewhere; a provider is one
  file implementing an interface and registering itself, so adding one
  changes nothing else.  The message is built by scribe-members and
  handed over whole (Mailgun's `messages.mime`), so its unsubscribe
  link and headers are the same whoever delivers it.
- **The database is the authority.**  Mail on or off, the unsubscribe
  key and an address's state (bounced, complained) are the member
  database's; a provider's own lists are read into it and cleared from
  it, never the other way round, so changing providers loses nothing.
- **A queue, keyed on the publish.**  The hook queues a message per
  member under the page and its published text, so a hook run twice
  mails nobody twice; the service sends what is due and retries, for a
  day, what may pass.
- **A bounce address per message.**  With the system's mail service,
  each message goes out from `local+<token>@domain`; the bounce says
  which message, and whose, without reading anything else in it, which
  matters because bounce formats vary (OpenSMTPD's is not even a
  `multipart/report`).
- **Events are read, not received.**  Mailgun's event log is polled,
  re-reading the last half hour as Mailgun advises; webhooks would need
  a public address a test site may not have, and can come later.
- **Checks, not guesses, for deliverability.**  The first real send went
  to spam because the From domain's DMARC policy did not align with the
  sending domain; `scribe-members check` warns of that, and
  `examples/mail/mail-check` works out SPF, DKIM and DMARC as a
  receiver would, as a script the administrator runs, outside the
  service.

## Add-ons

Scribe is a static site generator and its editor, and stays that: a
site that wants only that gets only that.  Members, comments and what
no one has thought of yet are add-ons (`scribe-addons(5)`).

- **An add-on is files, hooks and its own program.**  Files in the
  content repository (`addons/<name>/addon.yaml`) declare what it adds;
  its hooks do its work at a publish or a build; its program answers
  the site's forms and the editor.  No add-on code runs in scribe: Go
  plugins are not on OpenBSD, and a function compiled into scribe for
  one add-on is the coupling over again.  The contract is files and
  addresses, versioned, so an add-on can be written in any language.
- **Scribe keeps where text is written.**  A page with `access:` is
  restricted: the builder writes it where only the add-on's check lets
  it be read, whatever the add-on does.  The names are the add-on's.
  It fails closed: with no add-on to serve restricted pages, such a
  page is refused; a name the add-on does not know is a page nobody
  reads.  This is the one decision that must not fail, so it is the
  one scribe does not hand over.
- **Strict front matter, extended by declaration.**  An unknown key is
  still an error, because a misspelt `acess:` would otherwise publish
  a members' page; an add-on declares the keys of its own block, and
  the editor keeps the block as it read it.
- **The site's look is the theme's.**  An add-on's pages (signing in,
  an account) are built by scribe in the theme, from the site's words
  or the add-on's; an add-on lends the theme templates, which the
  theme may replace.  A template asks whether the site has an add-on
  (`.Addons.<name>`), so one theme serves sites with and without it.
  "Has" means the content repository has it: a build runs anywhere and
  asks no server.
- **Said once.**  The members' directory and the pages' slugs are in
  `addon.yaml`, where scribe reads them; the member service reads the
  same file rather than repeating them, and a theme links an add-on's
  page by its role (`addonurl "populi" "manage"`), not its slug.  The
  members' script is the member service's to serve, not a copy in
  every theme.
- **Hooks before new machinery.**  A check before a publish, mail after
  it: the hooks already do that, so an add-on uses them rather than
  scribe calling it.
- **The editor asks, the hooks decide.**  An add-on's fields in the page
  details take their choices and their advice from the add-on's
  program; what must be refused is refused by its hooks on the server.

## Transports

`listen` is one address.  A path starting with `/` is a Unix socket
answering FastCGI, created 0660; anything else is a TCP address for the
HTTP server.  The editor can be served under a path prefix
(`base_path`), which the proxy forwards unchanged and scribe strips.

## What is out of scope

Comments and other dynamic pages are not part of scribe; a separate
service can add them, keyed on the page ID.  Members pages are static:
scribe writes them, and the web server and signet decide who reads them.  So are syntax
highlighting (a hook can add it) and multi-tenant hosting.

<!-- Copyright (c) 2026 Obtuse Networking LLC
     SPDX-License-Identifier: MIT -->
