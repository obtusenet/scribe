# Manual editor test checklist

Everything below was exercised in a real browser (Chromium via CDP) against
`scribe serve` with a scaffolded content repo. Re-run it after changing the
client or the API.

## Setup

```
make build
./bin/scribe init /tmp/mt/content
./bin/scribe serve --content /tmp/mt/content --out /tmp/mt/out --listen 127.0.0.1:18080 --dev-user dev
```

Open http://127.0.0.1:18080/ .

## Checklist

| # | Step | Expected |
|---|---|---|
| 1 | Load the editor | Sidebar lists the sample page; the form is filled (title, slug, date, description); the body renders as rich text (headings, lists, table, code), not raw markdown |
| 2 | Status bar on load | Empty — a freshly loaded page is not "dirty" |
| 3 | Type in the body | Status becomes "unsaved changes"; the sidebar title stays until saved |
| 4 | Save | Status becomes "saved"; `git -C content log` shows `<slug>: save by <user>`; the file on disk contains the text |
| 5 | Bold button with text selected | Selection becomes bold; the saved markdown contains `**text**` |
| 6 | Publish | Site rebuilds; the page appears in the output dir and is linked from index.html; `<slug>: publish by <user>` is committed |
| 7 | Unpublish | Page disappears from the output dir; `<slug>: unpublish by <user>` is committed |
| 8 | New page | Modal asks for a title; a page is created with a generated slug (`My Second Page` → `my-second-page`), unpublished, and the sidebar updates |
| 9 | Concurrent edit | Edit the file on disk in another terminal, then Save in the browser → the conflict modal appears (not a native confirm) |
| 10 | Conflict → "Overwrite with mine" | Save succeeds; the file contains the browser's text and the other editor's change is gone; both changes are in git history |
| 11 | Conflict → "Reload their version" | The editor shows the server's text; your unsaved edits are discarded |
| 12 | Image upload | The image button uploads the file; the server returns `/assets/<slug>/<sha8>-<name>.<ext>`; the image is inserted and committed as `<slug>: asset by <user>` |
| 13 | Switch pages with unsaved edits | A modal asks whether to discard; "Keep editing" leaves the document alone |
| 14 | Delete | A modal asks for confirmation; the page and its assets are removed; the change is committed |
| 15 | Open a page that has text | The Author field shows the page's own author; the author of the signed-in user is *not* shown over it |
| 16 | Open a page that names no author | The Author field shows the name of the signed-in user, as a default that is not saved until the page is saved |
| 17 | Type a different name in the Author field, then reload the page | The name you typed stays — the signed-in user's name does not come back over it |
| 18 | Type a different name in the Author field, then "Discard and switch" | The typed name goes with the other unsaved changes |
| 19 | New page | The caret is at the start of the empty page, and the page can be typed at once |
| 20 | An empty page | The placeholder "Write something…" is shown where the text will go; it disappears as soon as there is text, and comes back when the text is taken away |
| 21 | Click in the empty area below the text | The editor takes the focus and the caret goes to the end of the page — the empty area belongs to the page, not to the text |
| 22 | Drag the divider between the page list and the editor | The page list follows the divider; the width is remembered when the editor is opened again |
| 23 | Click the divider, then the arrow keys | The page list gets narrower and wider; double-click puts it back to its default width |
| 24 | Zoom in with the + button | The text of the page grows and the page takes more of the width it has; the toolbar and the page list stay the size they are; the zoom is remembered when the editor is opened again |
| 25 | On a site whose `site.yaml` declares levels, open a page | The page details show Access, a box per level with its label, none ticked; its `i` says "Public: anyone can read this page." |
| 26 | Tick a level that another level includes | Access's `i` names the levels that also read it ("Also readable by: VIP."); Save writes `access:` with the ticked level only |
| 27 | Reload the editor | The page list shows a lock beside the page, naming who it is for; the filters offer the levels, and Public |
| 28 | Publish the page | It is in the site's `members/` directory, not at the root; the front page lists it, marked "Members", without its text |
| 29 | Untick every box and save | The file has no `access:` line: the page is public again from its next publish |
| 30 | Give the page a level `site.yaml` lacks (by hand or the API), and open it | The level shows ticked, in red, with why; the details' header shows `!` when they are hidden; Publish is refused, naming the level |
| 31 | On a site with `membership: mail: types: [page]`, open a page of type page | The `i` beside the tags: "Mailed to the members who can read it, when it is first published." |
| 32 | Add `#nomail` to its tags; then pick another page type | The `i` says the flag keeps it from being mailed; then that only the mailed types' pages are, by their labels |

## Notes

- The client needs the `X-Forwarded-User` header. In production the proxy
  injects it; locally `--dev-user` supplies a fallback.
- The editor rewrites markdown into a canonical form on save (`-` → `*`,
  `---` → `***`, `|---|---|` → `| --- |`). That is expected; see
  `internal/build/canonical_test.go`.
- Raw HTML pasted into the body is kept as inert text and is not rendered
  on the published page.
- The width of the page list and the zoom of the page are remembered in
  the browser, not on the server: they are how this person likes their
  editor, not part of the content. Clearing the browser's storage for
  `scribe.sidebarWidth` and `scribe.zoom` puts them back to the defaults.
- The Author field fills in the name of the signed-in user when the page
  names nobody. It is a default, not a claim: the name is only written
  to the file when the page is saved.
- Rows 15 to 24 were exercised in Chromium through Browser Use, against
  `scribe serve --dev-user alice`.
- Rows 25 to 30 were exercised in Chromium through Playwright, against
  `scribe serve --dev-user alice` on a `scribe init` site with two levels
  (2026-11-30).

<!-- Copyright (c) 2026 Obtuse Networking LLC
     SPDX-License-Identifier: MIT -->
