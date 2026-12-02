# Working with a scribe content repository

This file is for an LLM (or a person) that is creating pages and templates
for a site built by **scribe**. It says what the formats are, what the traps
are, and how to check the work. Everything here is verified against the code
in this repository, not copied from a wish.

Read `man/scribe-content(5)` for the reference, and `man/scribe-themes(5)`
for themes and templates. This file is the working
guide: the short version, with the mistakes called out.

---

## 1. What a content repository is

It is a git repository holding the whole site. The files on disk and the
editor in the browser are the same thing.

```
content/
├── site.yaml          the settings of the site
├── pages/<slug>.md    the live version of each published page
├── drafts/<slug>.md   the working copy of each page being written
├── assets/<slug>/     uploaded files, one directory per page
├── themes/<name>/     the theme: templates/, static/ and theme.yaml
├── static/            the site's own files, copied over the theme's
└── hooks/             hook programs
```

### Two homes for a page

`pages/` is what the builder reads and the site serves. `drafts/` is what the
editor writes. A page in both has changes that are not published yet — the
site keeps serving the live version until the page is published. The builder
reads `pages/` and nothing else, so a draft can never reach the site by
accident.

### Two things decide whether a page is on the site, and both must agree

| | on the site | not on the site |
|---|---|---|
| the file is in `pages/` | yes | |
| the file is in `drafts/` | | yes |
| `published: true` in the front matter | yes | |
| `published: false`, or no `published` field | | yes |

A page in `pages/` with `published: false` is **silently absent** from the
built site — no error, no warning. The build reads `pages/*.md` and skips the
ones that are not published. And a page in `drafts/` is never built, whatever
its `published` field says.

Publishing moves the file from `drafts/` to `pages/` and sets
`published: true`. The two are kept in step by the publish endpoint; if you
move a file by hand, move it and set the flag.

**If you are editing files by hand, put your work in `drafts/`** and let the
publish endpoint move it.

**`drafts/` does not exist in a fresh repository.** `scribe init` creates
`pages/`, `themes/basic/`, `hooks/`, `assets/` and `static/` — but not
`drafts/`, which is made the first time a draft is written. Writing
`content/drafts/whatever.md` before that fails with "no such file or
directory". Create it first:

```sh
mkdir -p content/drafts
```

---

## 2. A page

A page is one file, `pages/<slug>.md` (or `drafts/<slug>.md`), whose name is
its slug. YAML front matter, then the body in Markdown:

```markdown
---
title: Hello, world
published: true
date: 2026-10-20T14:00:00Z
updated: 2026-10-20T14:30:00Z
id: 0b8f5f8e-3c1a-4d2e-9f00-1a2b3c4d5e6f
description: A one line summary.
author: Your Name
template: page
tags:
  - getting-started
---

The body of the page.
```

### The front matter fields

| Field | Required | What it is |
|---|---|---|
| `title` | yes | The title of the page. The API refuses an empty one. |
| `published` | yes | Whether it is part of the generated site. Omit it and the page is a draft. |
| `date` | yes | The date of the page, RFC 3339 (`2026-10-20T14:00:00Z`). |
| `updated` | yes | When it was last saved. |
| `id` | no | The page's own ID, a lowercase version 4 UUID. **Scribe writes it; never write or change it yourself.** See below. |
| `description` | no | One line summary, used in the index and the feed. |
| `author` | no | The author of the page. |
| `template` | no | The page type: which of the theme's templates renders it. Defaults to `page`. Must be a type the theme declares. |
| `access` | no | The membership levels the page is for, a list of names from `site.yaml`'s `access` (`[basic]`). Leave it out for a public page; never write `access: []`, which is an error. |
| `tags` | no | Labels. Normalized like slugs: `Web Dev` becomes `web-dev`. A quoted `"#name"` entry is a flag, and is moved to `flags`. |
| `flags` | no | Marks for the theme (`[featured]`), normalized like tags. They make no tag pages or feed categories; a template asks for them (see section 5). Write them here, not as `- #featured` in `tags`: an unquoted `#` starts a YAML comment, and the empty entry is an error. |

**An unknown field is an error.** The parser is strict, so a typo like
`titel:` is reported rather than silently dropped:

```
build: pages/badfield.md: page: front matter: yaml: unmarshal errors:
  line 5: field titel not found in type page.Frontmatter
```

If a page will not parse, look for a misspelled field first.

**What is actually enforced.** The file parser is strict about *unknown*
fields but lenient about *missing* ones — a page with only a `title` parses,
and the missing fields take their zero values. That is not a good idea:
`published` missing means the page is a draft, and a missing `date` is the
zero time, which sorts it last and prints as `0001-01-01`. The API is
stricter: it refuses a save with an empty title, and it fills in `date` and
`updated` itself.

**A date that is not RFC 3339 is accepted and quietly wrong.** `2026-11-01`
parses as midnight UTC, so the page builds and sorts by that date. Write the
full form, as the editor does: `2026-10-20T14:00:00Z`.

The form the editor writes is exactly this, in this order:

```markdown
---
title: Hello There
published: false
date: 2026-11-01T21:31:50.375395742Z
updated: 2026-11-01T21:31:50.375395742Z
id: 6f1c2d3e-4b5a-4c6d-8e7f-001122334455
---
```

A page created through the API is a **draft**: `published: false`, and the
file is written to `drafts/`. It is on the site only after it is published.

The `published` flag and the directory the file is in are kept in step by the
publish endpoint. If you save through the API, the `published` flag in your
request is **ignored** — the server keeps the one the page already had,
because only the publish and unpublish endpoints may change it. The `id` is
**ignored** in the same way: the page keeps its own. A `date` you
omit is kept from the page as it was, rather than being reset.

### The page ID

`id` is the page's stable identity. Scribe gives it when the page is
created through the API, or when a page that has none is first published.
After that it never changes: a save keeps it whatever the request sends,
and it survives a rename, a restore, unpublishing and publishing again.
Add-ons such as a comment engine key on it, so what they keep for a page
follows the page.

- **Do not write an `id`** into a page you create by hand, and do not copy
  one from another page. Leave it out; scribe gives one at publish, or
  `scribe page-ids` gives every page that lacks one.
- **Copying a page file copies its ID.** A copied page is refused at
  publish with `409`, and two live pages with one ID fail the build:

  ```
  build: pages/a.md and pages/b.md have the same id 0b8f…; give one of them a new id by hand
  ```

  Delete the `id:` line from the copy, and it gets its own at publish.
- **Anything but a lowercase version 4 UUID is an error**, and the page
  cannot be opened until the line is fixed or removed.
- **Scribe older than 0.18.0 cannot read pages with an `id`**, because
  the parser refuses unknown fields.

### The slug

`^[a-z0-9][a-z0-9-]{0,63}$` — lowercase letters, digits and dashes, at most
64 characters, and it cannot start with a dash. The slug is the URL and the
file name, so it is permanent unless the page is deliberately renamed.

When a slug is derived from a title, it is lowercased, every run of other
characters becomes one dash, and it is cut to 55 characters — leaving room
for a `-2` suffix when a slug is taken.

---

## 3. The Markdown that is actually supported

CommonMark, plus **tables**, **strikethrough** and **task lists**. That is
the whole list. The editor and the builder are configured to match, so
anything the editor cannot show will not render either.

**What does not work — check for these:**

| You write | You get |
|---|---|
| Raw HTML (`<div>`, `<b>`, `<script>`) | Omitted, shown as `<!-- raw HTML omitted -->`. The text inside is left behind as plain text. |
| Footnotes (`[^1]`) | Not rendered. The marker and the definition appear as literal text. |
| Definition lists (`Term` / `: definition`) | Not rendered. Two plain paragraphs. |

Raw HTML is the trap that bites hardest, because it looks like it works in
the source. `<b>bold</b>` in a page renders as the literal text `bold` with
the tags stripped and a comment left behind. If a page needs something the
Markdown does not have, it needs a **template** that produces it, not HTML in
the body.

**A page body is never a template either.** `{{.Membership.Login}}`,
`{{.Site.Title}}` or any other `{{...}}` in a page is printed as it is
written: the body is Markdown only. A link that depends on `site.yaml`
(the sign-in page's link to signet, say) belongs in the theme's
template, which has the data; the page holds words.

**What does work:**

```markdown
**bold**  *italic*  ~~strikethrough~~  `code`

- a list
  - nested
- [ ] an open task
- [x] a closed task

| A | B |
|---|---|
| 1 | 2 |

> a quote

```go
func main() {}
```

[link](/hello.html) and an image: ![alt](/assets/hello/abc12345-photo.jpg)
```

Headings get an automatic `id` from their text, so `## Getting started`
becomes `#getting-started`.

**A video** is an image whose address is a YouTube or Vimeo video, with its
title as the alt text, alone in its paragraph:

```markdown
![A walk along the quay](https://www.youtube.com/watch?v=dQw4w9WgXcQ)
```

The site shows a button that plays it. In the middle of a sentence it is only
a link. Do not write an `<iframe>`: raw HTML is omitted. A theme shows videos
with `site-video.js` (scribe-themes(5), VIDEOS).

---

## 4. site.yaml

```yaml
title: My Site
base_url: https://example.com
author: Your Name
language: en
theme: basic
output_dir: ../site-out
nav:
  - hello
  - about
```

| Field | Required | What it is |
|---|---|---|
| `title` | yes | The name of the site. |
| `base_url` | yes | The address the site is served from. Used for the links in the feed and the sitemap. |
| `author` | no | The default author. |
| `language` | no | The language of the site. Defaults to `en`. |
| `theme` | yes | The theme: a directory in `themes/`. `scribe init` sets `basic`. |
| `output_dir` | no | Where the generated site is written. Relative paths resolve against the content repository, so `../site-out` keeps the site outside the repository and out of git. |
| `nav` | no | The pages shown in the navigation, in order, by slug. |
| `video` | no | The providers whose videos a page may show: `[youtube, vimeo]` when not given; `[]` for none. |
| `images.sizes` | no | How wide the theme shows an image, as an HTML `sizes` attribute (`"(max-width: 760px) 100vw, 760px"`); the browser reads it to pick one of an image's sizes. Defaults to `100vw`. |
| `access` | no | The membership levels, each with `name`, and optionally `label`, `includes` and `paid`. A level has no `dir` (an error since 0.28.0): every page for members is in one directory, `membership: dir`, `members` by default. Needs `membership`. |
| `membership` | with `access` | `enabled: true` builds the pages for members; `false` builds them nowhere. Also names, by slug, the pages members are sent to: `signin`, `signout`, `manage` (default `account`), `subscribe`, and an optional `license`; whether readers may create their own account at signet (`register`, default `true`); where the members' signet is (`signet`, default `/account`), and
the add-ons whose settings the member's page shows (`addons`: `name`,
`label`, `settings`), and which page types are mailed to the members
when first published (`mail: types: [page]`, by the type's name in
`theme.yaml`, not its label; none: nothing is mailed; a page with the
flag `nomail` is not). See `man/scribe-membership(7)`. |

**The `membership` pages are built in, except the license.** While
membership is on, scribe writes the sign-in, sign-out, account and
subscribe pages itself, with its own words, unless `pages/` has a
published page of that slug: then that page gives the title,
description and text. A page there must have no `access`. The license
has no built-in words: when `license` is set, its page must be in
`pages/`, published, or the build fails:

```
build: site.yaml membership: license names "terms", which has no page: write it, or name another (scribe-membership(7))
```

Write them as ordinary pages, short, and only to change the words: the
theme's `membership.html` adds the links to signet, and its script the
forms and buttons, after their text. `examples/membership/pages` has
one of each to start from. Never put a top-level `subscribe:` key in
`site.yaml`: since scribe 0.26.0 it is `membership: subscribe:`, and the
old key is an error.

**`nav` holds slugs, not titles** — and this is the most common reason a
build fails.

A slug in `nav` must name a page that exists in `pages/`. A slug that names
nothing fails the build:

```
build: nav slug "getting-started" has no page
```

**This catches drafts.** A page you have written in `drafts/` and not yet
published cannot be named in `nav` — the build fails, because the nav is
checked against the pages that exist in `pages/`. A page in `nav` that is in
`pages/` but not published is left out of the navigation, not an error.

A page that is renamed takes its place in the navigation with it, so a nav
entry does not have to be edited by hand.

---

## 5. Themes and templates

How the site looks is its **theme's**: a directory in `themes/`, named by
`theme:` in `site.yaml`. The builder turns the Markdown into HTML and runs
the template of the page's type; everything else is the theme. To use
another theme, copy its directory into `themes/` and set `theme:`. The
themes that ship are `basic` (from `scribe init`), and `blog`, `news` and
`docs` in `examples/themes/`. `man/scribe-themes(5)` is the full reference.

```
themes/<name>/
├── theme.yaml       its name and its page types
├── templates/       page.html, index.html, feed.xml.tmpl, sitemap.xml.tmpl
│                    (required), tags.html and membership.html
│                    (optional), one file per other
│                    page type, and files of shared {{define}} pieces
└── static/          css, js, images: copied to the root of the site
```

| File | Kind | Must exist |
|---|---|---|
| `theme.yaml` | the page types | yes |
| `templates/page.html` | HTML, renders a page | yes |
| `templates/index.html` | HTML, lists the pages | yes |
| `templates/tags.html` | HTML, one page per tag | no — without it, no tag pages are written |
| `templates/membership.html` | HTML, the membership pages (sign in, sign out, account, subscribe, license) | no — without it, they use the page's type; it gets `.Membership.Page`, `.Login`, `.Register`, `.Logout`, `.Account` and `.Page.Builtin` |
| `templates/feed.xml.tmpl` | text, the RSS feed | yes |
| `templates/sitemap.xml.tmpl` | text, the sitemap | yes |

```yaml
# theme.yaml
name: News
description: A front page of stories, with sections by tag.
types:
  - name: page
    label: Story
    description: A story; its first image is set as the lead.
  - name: brief
    label: Brief
```

**A page type is declared in `theme.yaml`, and its template is
`templates/<name>.html`.** A page picks one with `template:` in its front
matter. A type that the theme does not declare fails the build — even when
a template file of that name exists, because an undeclared file is one of
the theme's shared pieces:

```
build: page "hello": theme news has no page type "post"
```

So before you set `template:` on a page, read the theme's `theme.yaml`.
When you add a type to a theme, declare it there **and** write its file.

The site's own `static/` is copied over the theme's, so a site keeps
`robots.txt` or a favicon there without touching the theme. A root
`templates/` is no longer read; if one is there the build fails and says
where to move it.

Files ending in `.html` are rendered with Go's `html/template`, which escapes
values according to where they appear — a title in an attribute is escaped
for an attribute. Files ending in `.tmpl` are rendered with Go's
`text/template`, which does **no escaping at all**; that is why the feed
uses the `esc` and `cdata` functions.

### Templates cope with what a page lacks

A page may have no title, no date, no description, no author and no tags,
and it is still built. The template decides what that looks like, and
should not look broken:

- no title: `{{if .Title}}{{.Title}}{{else}}{{.Slug}}{{end}}` for a name,
  and `{{with .Page.Title}}<h1>{{.}}</h1>{{end}}` for the heading;
- no date: it is the zero time and prints `0001-01-01`, so ask
  `{{if not .Page.Date.IsZero}}`;
- no description, author or tags: `{{with}}`, and leave any separator out
  with the part;
- `index` on an empty list is an error: `{{with .Tags}}{{index . 0}}{{end}}`;
- an empty list: `{{range .Pages}}...{{else}}Nothing yet.{{end}}`.

The builder gives the templates nothing more than the fields below; what a
template cannot work out, a stylesheet or a script in `static/` may.

### The data each template receives

Each template is given a **different set of values**. Using a value a
template does not receive is an error at build time, and the message says
which template and which value:

```
build: execute index: template: index:3:11: executing "index" at <.Page.Title>:
  can't evaluate field Page in type struct { Site config.Site; Pages []build.PageView; ... }
```

| Template | Receives |
|---|---|
| `index` | `.Site` `.Pages` `.Nav` `.Tags` |
| `page` | `.Site` `.Page` `.Nav` `.Tags` |
| `tags` | `.Site` `.Tag` `.Pages` `.Tags` `.Nav` |
| `feed.xml.tmpl` | `.Site` `.Items` |
| `sitemap.xml.tmpl` | `.Site` `.Pages` `.Nav` `.Tags` |

The site: `.Site.Title` `.Site.BaseURL` `.Site.Author` `.Site.Language`
`.Site.Theme` `.Site.OutputDir` `.Site.Nav`.

A page — and every entry in `.Pages`, `.Nav` and `.Items` — has:

`.Title` `.Slug` `.Published` `.Date` `.Updated` `.ID` `.Description`
`.Author` `.Template` `.Tags` `.Content`

`.ID` is empty for a page that has no ID yet, so an add-on's markup is
wrapped in a test for it. Each add-on documents its own snippet; the shape
is:

```html
{{if .Page.ID}}
<section id="comments" data-id="{{.Page.ID}}"></section>
{{end}}
```

`.Content` is the body, already rendered from Markdown to HTML, and is
inserted as it is. It is the one value that is **not** escaped, so
`{{.Page.Content}}` goes in the body of the document and nowhere else.

`.Items` is the twenty most recent published pages — the feed is capped at
twenty.

### Template actions and functions

The usual Go actions: `{{if}}` `{{else}}` `{{range}}` `{{with}}`
`{{template}}` `{{define}}` `{{block}}` `{{end}}`, variables `{{$name := ...}}`,
comments `{{/* ... */}}`. Values can be piped: `{{.Title | printf "%s"}}`.

Whitespace is trimmed with a minus sign: `{{- if .Description}}` removes the
whitespace before the action, `{{end -}}` the whitespace after it. That is
how a template keeps its output tidy.

Besides the Go template functions, these are available:

| Function | What it does | Where |
|---|---|---|
| `date` | A date as `YYYY-MM-DD` | all |
| `rfc822` | A date as `Mon, 02 Jan 2006 15:04:05 GMT` | text templates only |
| `esc` | A string escaped for XML | text templates only |
| `cdata` | A string wrapped in a CDATA section | text templates only |
| `url` | A page's address in the tree being written: `{{url .}}` | all |
| `tagurl` | A tag's page in the tree being written | HTML templates only |
| `withflag` | The pages of a list that have a flag: `{{range withflag .Pages "featured"}}` | all |
| `withoutflag` | The pages of a list that do not: `{{range withoutflag .Items "nofeed"}}` | all |

A page's flags are `.Flags` (`.Page.Flags` in a page template), and
`{{if .Page.HasFlag "featured"}}` asks for one. Case and a leading `#` do
not matter to either.

A worked example, from the `basic` theme's list of pages:

```html
<ul class="pages">
{{range .}}<li>
  <a href="/{{.Slug}}.html">{{if .Title}}{{.Title}}{{else}}{{.Slug}}{{end}}</a>
  {{if not .Date.IsZero}}<time datetime="{{date .Date}}">{{date .Date}}</time>{{end}}
  {{with .Description}}<p>{{.}}</p>{{end}}
</li>
{{else}}<li class="empty">Nothing is published yet.</li>
{{end}}</ul>
```

And from its `feed.xml.tmpl` — note the `esc` on every value that is not a
URL, because a text template escapes nothing, and that an element with
nothing to say is left out rather than written empty:

```xml
{{range .Items}}<item>
<title>{{if .Title}}{{esc .Title}}{{else}}{{.Slug}}{{end}}</title>
<link>{{$.Site.BaseURL}}/{{.Slug}}.html</link>
{{if not .Date.IsZero}}<pubDate>{{rfc822 .Date}}</pubDate>
{{end}}{{with .Description}}<description>{{esc .}}</description>
{{end}}{{range .Tags}}<category>{{esc .}}</category>
{{end}}<content:encoded>{{cdata .Content}}</content:encoded>
</item>
{{end}}
```

`{{$}}` is the data the range started with, so `{{$.Site.BaseURL}}` reaches
the site from inside a `{{range}}`.

---

## 6. Assets

An uploaded file lives in `assets/<slug>/`, and its name carries a hash:

```
assets/hello/9f1f0114-pic.png
```

The hash is in the name so a file never changes under a name — a new upload
is a new file, and the old link keeps working.

In Markdown, refer to an asset by its path from the root of the site:

```markdown
![a photo](/assets/hello/9f1f0114-pic.png)
```

Only the assets that the **published** pages refer to are copied to the
generated site. An asset belonging to a draft is not published with it.

---

## 7. Hooks

A hook is an executable program in `hooks/`, named after the event it
answers to. The server runs it when the event happens, if it is there.

| Hook | Fires when | May refuse |
|---|---|---|
| `pre-publish` | A page is about to be published. | yes |
| `pre-unpublish` | A page is about to be taken off the site. | yes |
| `post-save` | A page was saved. | no |
| `post-asset-upload` | A file was uploaded. | no |
| `post-publish` | A page was published and the site was rebuilt. | no |
| `post-unpublish` | A page was unpublished and the site was rebuilt. | no |
| `post-build` | The site was built. This one also fires from `scribe build`. | no |

The program runs with the content repository as its working directory, and
with these in the environment (one with no value is not set):

| Variable | What it is |
|---|---|
| `SCRIBE_EVENT` | The event. |
| `SCRIBE_SLUG` | The page. For `post-build`, the page whose change caused the build; empty for `scribe build`. |
| `SCRIBE_USER`, `SCRIBE_ROLE` | Who, and their role: `publisher`, `editor`, `contributor`. |
| `SCRIBE_CONTENT`, `SCRIBE_OUT` | The content repository and the generated site. |
| `SCRIBE_PAGE` | The page's file, relative: `drafts/<slug>.md`, or `pages/<slug>.md` when there is no draft. For `pre-publish`, what will go live. |
| `SCRIBE_PAGE_ID` | The page's `id`. Not set when it has none (a `pre-publish` for a page from before IDs), nor for `post-build`. |
| `SCRIBE_TITLE`, `SCRIBE_DESCRIPTION`, `SCRIBE_URL` | The page's title, description, and address on the site. A members page's is in the members' directory: `<base_url>/members/<slug>.html`. |
| `SCRIBE_URLS` | The same address, as a list of one. |
| `SCRIBE_ACCESS` | A members page's levels as its `access` says them, separated by spaces. Not set for a public page. |
| `SCRIBE_REACH` | Every level whose members may read a members page (its own, and each that includes one), in `site.yaml`'s order. Not set for a public page. |
| `SCRIBE_LEVELS` | `post-build`: the names of the site's levels, separated by spaces. Not set without levels, or while membership is off. |
| `SCRIBE_MEMBERS` | The members' directory (`membership: dir`) under `SCRIBE_OUT`. Not set while membership is off. |
| `SCRIBE_WAS` | Publish and unpublish: the state before — `draft` for a first publish. |
| `SCRIBE_ASSET` | `post-asset-upload`: the uploaded file, relative. |

The hook's output and errors go to the server log.

**A `pre-*` hook decides.** Exit 0 and the operation goes on. Anything else
refuses it, and what the hook printed is the error the editor shows. A hook
that is there but is not executable, cannot run or takes longer than
`hooks.pre_timeout` (a minute) refuses too.

**A `post-*` hook cannot undo anything.** If it fails, exits non-zero or
hangs (five minutes), the operation stands, the failure is logged, and the
editor tells the user.

What a `pre-*` hook or `post-asset-upload` writes under `assets/<slug>/` is
committed after it. That is how image sizes get into the repository.

```sh
#!/bin/sh
# hooks/pre-publish: every page needs a description.
if [ -z "$SCRIBE_DESCRIPTION" ]; then
	echo "the page needs a description"
	exit 1
fi
```

One file answers an event. To run several, copy the sample `run-parts` to
the event's name and put the hooks in `hooks/<event>.d/`. The samples, in
`examples/hooks/` (installed in `/usr/local/share/examples/scribe/hooks/`), are a
pre-publish check, image sizes with ImageMagick, mail on publish, a search
index for the site with `site-search.js`, and Pagefind.  On a site with
levels the search index lists the members' pages by their title and
description, never their text, Pagefind indexes the public pages only, and mail on
publish, with membership on, goes to the members who can read the page,
from the member database (`scribe-members mail-publish`); with
membership off, to nobody. `SCRIBE_MEMBERSHIP` (`on`, `off`, or unset)
tells a hook which.

A hook is given scribe's environment less any `SCRIBE_*` variable, so a
variable not in the table above is not set.

**Image sizes.** Beside `assets/<slug>/<name>.<ext>`, files named
`<name>-<width>w.<ext>` are its sizes. The builder gives the image a
`srcset` listing them and `sizes` from `images.sizes`, so the browser
fetches the one it needs. Do not link to a size: link to the original, as
the upload returned it.

Remember `chmod +x` — a file that is not executable is not a hook, and as a
`pre-*` hook it refuses everything.

---

## 8. Working with the editor's API

The editor talks to the server over a small JSON API. Use it when you want
to create or change pages programmatically instead of writing files.

**Every request must say who it is from.** When the server checks sessions
(`auth.validate_url` in `scribe.yaml`, signet's `/api/v1/validate`, called
with the server's own API key), the browser's session cookie names
the user, and an `X-Forwarded-User` header, if one is sent, must name the
same user. Without a session check, the `X-Forwarded-User` header alone names
the user — that is the case the examples below assume, with the server on
the loopback. A request with no identity is answered `401 Unauthorized`.
The user becomes the author of the git commit.

| Method | Path | Body | Answer |
|---|---|---|---|
| `GET` | `/api/me` | | `{"user":"alice","role":"publisher","may":{...}}` |
| `GET` | `/api/pages` | | the list of pages |
| `POST` | `/api/pages` | `{"title":"...","slug":"..."}` | the created page |
| `GET` | `/api/pages/<slug>` | | `{"slug","frontmatter","body","etag","state"}` |
| `PUT` | `/api/pages/<slug>` | `{"frontmatter":{...},"body":"...","slug":"...","commit":true}` | the saved page |
| `DELETE` | `/api/pages/<slug>` | | `{"ok":true}`, plus `"warning"` if the site rebuild failed |
| `POST` | `/api/pages/<slug>/publish` | | `{"slug","published","etag","state"}`, plus `"warning"` if the site rebuild failed |
| `POST` | `/api/pages/<slug>/unpublish` | | the same as publish |
| `POST` | `/api/assets?slug=<slug>` | multipart, field `file` | `{"path":"/assets/<slug>/<hash>-<name>"}` |

`state` is `draft`, `published` or `modified` — a page that is live and also
has changes waiting to be published is `modified`.

**The user's role limits what they may do.** signet's `claims.role` names
it: `publisher` (everything), `editor` (not publish or unpublish, and not
rename or delete a live page) or `contributor` (create, save, restore,
upload; not rename, delete or publish). No role claim, and no signet, is
a publisher; an unknown value is a contributor. `/api/me` answers the role
and `may` — `publish`, `rename`, `delete`, `rename_live`, `delete_live` —
so check it before acting. A refused operation is `403` with
`{"error","role"}`; it changes nothing, and asking again will not help.

**A save needs the current `etag`.** It is the concurrency check: send it as
`If-Match`, and the server refuses a stale one with `412`, a missing one with
`428`. This is how two people editing the same page do not overwrite each
other.

```sh
# create — the slug is derived from the title: "Hello, world" -> "hello-world"
curl -sf -X POST -H "X-Forwarded-User: alice" \
  -H "Content-Type: application/json" \
  -d '{"title":"Hello, world"}' \
  http://127.0.0.1:8080/api/pages

# read, and keep the etag and the front matter
curl -sf -H "X-Forwarded-User: alice" \
  http://127.0.0.1:8080/api/pages/hello-world

# save: send the WHOLE front matter you read, with your change in it
curl -sf -X PUT -H "X-Forwarded-User: alice" \
  -H "If-Match: <etag>" -H "Content-Type: application/json" \
  -d '{"frontmatter":{"title":"Hello, world","description":"...","tags":["..."]},"body":"The body.\n"}' \
  http://127.0.0.1:8080/api/pages/hello-world

# publish
curl -sf -X POST -H "X-Forwarded-User: alice" \
  http://127.0.0.1:8080/api/pages/hello-world/publish
```

Give `"slug"` in the create to choose the slug yourself, and the title alone
is not enough to guess it: read the slug back from the answer.

**Creating a page does not put it on the site.** `POST /api/pages` writes a
draft; the page is on the site only after `POST /api/pages/<slug>/publish`,
which moves it to `pages/` and sets `published: true`.

`commit` is true by default. An autosave sends `false`, so that typing does
not fill the history with commits — use it for bulk edits that are saved but
not worth a commit each.

**A save replaces the whole front matter.** A field left out of the save is
cleared, not kept: to change one field, read the page and send every field
back. Only `published` is protected — it changes through publish and
unpublish alone.

**After a publish, use the etag in its answer.** Publishing changes the
page's etag; a save with the etag from before the publish is a `412`.

A save writes the **working copy**; the live version only changes when the
page is published. A `slug` in the save renames the page and moves its
assets with it, so the references to them follow.

---

## 9. Checking the work

**Always build the site and look at the result.** A template that compiles
can still render the wrong thing.

```sh
scribe build --content content --out /tmp/site-out
```

Then read the output. `index.html`, `<slug>.html`, `feed.xml`,
`sitemap.xml`, `tags/<tag>.html`.

The build fails loudly on the things that matter: a nav slug that names no
page, a front matter field that is unknown, a template that refers to a value
it does not receive, a page whose type the theme does not declare, a theme
that is missing or lacks a template it needs.
**Read the error message — it names the file and the field.**

The build succeeds silently on the things that are easy to miss: a page that
is not published, an asset that nothing refers to, a template that renders an
empty list. Compare what you expected to be on the site with what is in the
output directory.

For a page you have written, the fastest check is the round trip through the
editor's own parser: the body is Markdown in the file, and the editor shows
the same Markdown. If the editor shows something the build does not, one of
them is not using the subset above.

---

## 10. The rules that catch people out

1. **Write to `drafts/`, not `pages/`,** unless you are publishing. The
   builder reads `pages/` only, so a draft is never on the site by accident.
   Create `drafts/` first — `scribe init` does not.
2. **A page needs both**: to be in `pages/` **and** to have
   `published: true`. Either one alone leaves it off the site, silently.
3. **The front matter is strict about unknown fields.** A typo fails the
   page. Spell the field names as in the table above.
4. **Raw HTML does not render.** It is omitted, and the text inside it is
   left behind. Use a template for anything Markdown cannot do.
5. **Footnotes do not work.** Neither do definition lists.
6. **`nav` holds slugs, not titles** — and every slug in it must name a page
   that exists in `pages/`, or the build fails.
7. **A template's data is fixed.** `.Page` is not available in `index`;
   `.Items` is not available in `page`. Check the table above.
8. **`{{.Content}}` is already HTML** and is not escaped. It goes in the body
   of the document, and only there.
9. **Text templates escape nothing.** In `feed.xml.tmpl` and
   `sitemap.xml.tmpl`, use `esc` on every value that is not a URL.
10. **A hook must be executable.** Only a `pre-*` hook can stop an
    operation; a `pre-*` hook that is not executable refuses everything.
11. **A slug cannot start with a dash**, cannot be longer than 64 characters,
    and cannot contain anything but lowercase letters, digits and dashes.
12. **An asset's path is fixed by the upload** — the hash is in the name.
    Reference the path the API returned; do not invent one.
13. **`base_url` must include the scheme**, because it is joined to every path
    in the feed and the sitemap. A trailing slash is trimmed for you.
14. **Never write or copy an `id`.** Scribe gives it; a copied one is
    refused at publish and fails the build.
15. **A page type must be declared in the theme's `theme.yaml`.** A template
    file alone is not a type. Changing the theme means every page's
    `template:` must be a type the new theme has.
16. **Templates must cope with missing values.** Test a theme against a
    page with no title, no date and no description; `0001-01-01` or an
    empty `<h1>` in the output is a bug in the template.
17. **A flag in `tags` must be quoted** (`"#featured"`), or written in
    `flags:` instead. `- #featured` is a YAML comment; the empty entry it
    leaves is an error.

---

## 11. A worked example: adding a page

**1. Write the working copy.** The `drafts/` directory may not exist yet:

```sh
mkdir -p content/drafts
```

Then write `content/drafts/getting-started.md`:

```markdown
---
title: Getting started
published: false
date: 2026-11-01T10:00:00Z
updated: 2026-11-01T10:00:00Z
description: How to write a page.
author: Your Name
template: page
tags:
  - guides
---

This is the **body** of the page.

- a list
- [x] a task
```

It is a draft, so it is not on the site and it is not in `nav` yet.

**2. Publish it.** Through the API, which moves the file to `pages/` and sets
`published: true`:

```sh
curl -sf -X POST -H "X-Forwarded-User: alice" \
  http://127.0.0.1:8080/api/pages/getting-started/publish
```

If you are working with files only, move `drafts/getting-started.md` to
`pages/getting-started.md` **and** change `published: false` to
`published: true`. Do both, or the page stays off the site — silently.

**3. Add the slug to `nav`** in `content/site.yaml`:

```yaml
nav:
  - hello
  - getting-started
```

Do this **after** the page is in `pages/`. A nav slug that names a page
which is not there yet fails the build:

```
build: nav slug "getting-started" has no page
```

**4. Build and check:**

```sh
scribe build --content content --out /tmp/site-out
```

**5. Look at the result.** `/tmp/site-out/getting-started.html` should have
the title, the tags and the body. If it is wrong, the build error or the
output will say why.

<!-- Copyright (c) 2026 Obtuse Networking LLC
     SPDX-License-Identifier: MIT -->
