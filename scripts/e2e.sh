#!/usr/bin/env bash
# Copyright (c) 2026 Obtuse Networking LLC
# SPDX-License-Identifier: MIT
# End-to-end test: the real binary, a real content repo, a real server.
#
#   init -> serve -> create -> get -> save -> conflict -> publish -> build
#        -> asset upload -> delete
#
# Run with: make e2e
set -euo pipefail
cd "$(dirname "$0")/.."

BIN=${BIN:-bin/scribe}
PORT=${PORT:-18077}
ROOT=$(mktemp -d)
CONTENT=$ROOT/content
OUT=$ROOT/site-out
API="http://127.0.0.1:$PORT/api"
UH='X-Forwarded-User: e2e'
JH='Content-Type: application/json'

pass() { printf '  ok  %s\n' "$1"; }
fail() {
	printf 'FAIL  %s\n' "$1" >&2
	if [ -f "$ROOT/serve.log" ]; then
		printf -- '--- the server said ---\n' >&2
		cat "$ROOT/serve.log" >&2
		printf -- '--- the work is in %s ---\n' "$ROOT" >&2
	fi
	exit 1
}

cleanup() {
	[ -n "${PID:-}" ] && kill "$PID" 2>/dev/null || true
	# The work is kept when a test failed, so that it can be looked at.
	if [ "${KEEP:-0}" = 1 ]; then
		printf 'the work is in %s\n' "$ROOT" >&2
	else
		rm -rf "$ROOT"
	fi
}
trap cleanup EXIT

# --- setup -----------------------------------------------------------------
"$BIN" init "$CONTENT" >/dev/null
mkdir -p "$ROOT/site-out"
# The site is built with the theme init installs, as a new site would be.

"$BIN" serve --content "$CONTENT" --out "$OUT" --listen "127.0.0.1:$PORT" >"$ROOT/serve.log" 2>&1 &
PID=$!
for _ in $(seq 50); do
	curl -sf -o /dev/null -H "$UH" "$API/pages" && break
	sleep 0.1
done
curl -sf -o /dev/null -H "$UH" "$API/pages" || fail "server did not start"

echo "e2e:"

# --- the content directory can be named with a flag --------------------------
# The flag and the one argument are the same thing, and the repository
# has to land where it was asked for.
"$BIN" init --content "$ROOT/named" >/dev/null
[ -f "$ROOT/named/site.yaml" ] || fail "--content did not name the content directory"
[ ! -d "$CONTENT/named" ] || fail "--content created the directory in the wrong place"
pass "init names the content directory with --content"

# --- the theme init installs --------------------------------------------------
"$BIN" init "$ROOT/themed" | grep -q 'the theme "basic" was installed' || fail "init does not say which theme it installed"
grep -q '^theme: basic' "$ROOT/themed/site.yaml" || fail "init does not set theme: basic"
theme=$(curl -sf -H "$UH" "$API/theme")
echo "$theme" | grep -q '"dir":"basic"' || fail "the editor is not told the theme: $theme"
echo "$theme" | grep -q '"name":"page"' || fail "the theme has no page type: $theme"
pass "init installs the basic theme, and the editor is told its page types"

# --- authentication --------------------------------------------------------
code=$(curl -s -o /dev/null -w '%{http_code}' "$API/pages")
[ "$code" = "401" ] || fail "api without identity should be 401, got $code"
pass "api requires the identity header"

# --- create ----------------------------------------------------------------
create=$(curl -sf -X POST -H "$UH" -H "$JH" -d '{"title":"E2E Page"}' "$API/pages")
slug=$(printf '%s' "$create" | sed -n 's/.*"slug":"\([^"]*\)".*/\1/p')
[ "$slug" = "e2e-page" ] || fail "expected slug e2e-page, got '$slug'"
etag=$(printf '%s' "$create" | sed -n 's/.*"etag":"\([^"]*\)".*/\1/p')
[ -n "$etag" ] || fail "no etag in create response"
pass "create page (slug $slug)"

# The page is given its ID at creation.
page_id=$(printf '%s' "$create" | sed -n 's/.*"id":"\([^"]*\)".*/\1/p')
printf '%s' "$page_id" | grep -Eq '^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$' ||
	fail "create gave no page ID: '$page_id'"
pass "create gives the page an ID"

# --- read ------------------------------------------------------------------
body=$(curl -sf -H "$UH" "$API/pages/$slug")
printf '%s' "$body" | grep -q '"title":"E2E Page"' || fail "get did not return the page"
pass "read page"

# --- list ------------------------------------------------------------------
curl -sf -H "$UH" "$API/pages" | grep -q 'e2e-page' || fail "list does not contain the page"
pass "list pages"

# --- save ------------------------------------------------------------------
saved=$(curl -sf -X PUT -H "$UH" -H "If-Match: $etag" \
	-H "$JH" -d '{"frontmatter":{"title":"E2E Page"},"body":"E2E body text.\n"}' \
	"$API/pages/$slug")
etag2=$(printf '%s' "$saved" | sed -n 's/.*"etag":"\([^"]*\)".*/\1/p')
[ "$etag2" != "$etag" ] || fail "etag did not change after save"
grep -q "E2E body text" "$CONTENT/drafts/$slug.md" || fail "body not written to the working copy"
pass "save page (etag changed, file written)"

# --- concurrency -----------------------------------------------------------
code=$(curl -s -o /dev/null -w '%{http_code}' -X PUT -H "$UH" -H "If-Match: $etag" \
	-H "$JH" -d '{"frontmatter":{"title":"stale"},"body":"x\n"}' "$API/pages/$slug")
[ "$code" = "412" ] || fail "stale etag should be 412, got $code"
pass "stale etag rejected with 412"

code=$(curl -s -o /dev/null -w '%{http_code}' -X PUT -H "$UH" \
	-H "$JH" -d '{"frontmatter":{"title":"no etag"},"body":"x\n"}' "$API/pages/$slug")
[ "$code" = "428" ] || fail "missing If-Match should be 428, got $code"
pass "missing If-Match rejected with 428"

# --- unknown slug / traversal ---------------------------------------------
code=$(curl -s -o /dev/null -w '%{http_code}' -H "$UH" "$API/pages/BAD_SLUG")
[ "$code" = "400" ] || fail "invalid slug should be 400, got $code"
pass "invalid slug rejected"

# --- tags ------------------------------------------------------------------
ETAG=$(curl -sf -H "$UH" "$API/pages/$slug" | sed -n 's/.*"etag":"\([^"]*\)".*/\1/p')
tagged=$(curl -sf -X PUT -H "$UH" -H "If-Match: $ETAG" \
	-H "$JH" -d '{"frontmatter":{"title":"E2E Page","tags":["Web Dev","news"]},"body":"E2E body text.\n"}' \
	"$API/pages/$slug")
ETAG=$(printf '%s' "$tagged" | sed -n 's/.*"etag":"\([^"]*\)".*/\1/p')
printf '%s' "$tagged" | grep -q '"tags":\["web-dev","news"\]' ||
	fail "tags not normalized in the response: $tagged"
grep -q "tags:" "$CONTENT/drafts/$slug.md" || fail "tags not written to the working copy"
pass "tags are saved and normalized"

# --- rename ----------------------------------------------------------------
renamed=$(curl -sf -X PUT -H "$UH" -H "If-Match: $ETAG" \
	-H "$JH" -d '{"frontmatter":{"title":"E2E Page","tags":["web-dev","news"]},"body":"E2E body text.\n","slug":"e2e-renamed"}' \
	"$API/pages/$slug")
printf '%s' "$renamed" | grep -q '"slug":"e2e-renamed"' || fail "rename not applied: $renamed"
[ -f "$CONTENT/drafts/e2e-renamed.md" ] || fail "renamed working copy missing"
[ ! -f "$CONTENT/drafts/$slug.md" ] || fail "old working copy still present"
slug=e2e-renamed
ETAG=$(printf '%s' "$renamed" | sed -n 's/.*"etag":"\([^"]*\)".*/\1/p')
pass "slug change renames the page"

# --- rename onto an existing slug is a conflict -----------------------------
code=$(curl -s -o /dev/null -w '%{http_code}' -X PUT -H "$UH" -H "If-Match: $ETAG" \
	-H "$JH" -d '{"frontmatter":{"title":"E2E Page"},"body":"x\n","slug":"hello"}' "$API/pages/$slug")
[ "$code" = "409" ] || fail "renaming onto a taken slug should be 409, got $code"
pass "rename onto an existing slug is rejected"

# --- renaming a page that is in the nav updates site.yaml ------------------
# site.yaml refers to pages by slug, so a rename has to carry the nav with
# it: a stale entry would break the whole build.
hello_etag=$(curl -sf -H "$UH" "$API/pages/hello" | sed -n 's/.*"etag":"\([^"]*\)".*/\1/p')
curl -sf -X PUT -H "$UH" -H "If-Match: $hello_etag" \
	-H "$JH" -d '{"frontmatter":{"title":"Hello, world"},"body":"Hello body.\n","slug":"greeting"}' \
	"$API/pages/hello" >/dev/null
grep -q -e "- greeting" "$CONTENT/site.yaml" || fail "site.yaml nav not updated by the rename"
grep -q -e "- hello" "$CONTENT/site.yaml" && fail "stale nav entry remains"
pass "renaming a page in the nav updates site.yaml"

# --- autosave: a write without a commit -------------------------------------
ETAG=$(curl -sf -H "$UH" "$API/pages/$slug" | sed -n 's/.*"etag":"\([^"]*\)".*/\1/p')
before=$(git -C "$CONTENT" rev-list --count HEAD)
curl -sf -X PUT -H "$UH" -H "If-Match: $ETAG" \
	-H "$JH" -d '{"frontmatter":{"title":"E2E Page autosaved","tags":["web-dev","news"]},"body":"E2E body text\n","commit":false}' \
	"$API/pages/$slug" >/dev/null
after=$(git -C "$CONTENT" rev-list --count HEAD)
[ "$before" = "$after" ] || fail "an autosave made a commit"
grep -q "E2E Page autosaved" "$CONTENT/drafts/$slug.md" || fail "the autosave was not written"
pass "an autosave writes the working copy without committing"

# --- publish + build -------------------------------------------------------
curl -sf -X POST -H "$UH" "$API/pages/$slug/publish" | grep -q '"published":true' ||
	fail "publish did not report published"
[ -f "$CONTENT/pages/$slug.md" ] || fail "publish did not write the live file"
[ ! -f "$CONTENT/drafts/$slug.md" ] || fail "publish left the working copy behind"
[ -f "$OUT/$slug.html" ] || fail "publish did not build the page"
grep -q "E2E body text" "$OUT/$slug.html" || fail "built page is missing the body"
[ -f "$OUT/feed.xml" ] || fail "no feed.xml"
grep -q "E2E Page" "$OUT/feed.xml" || fail "feed does not contain the page"
[ -f "$OUT/index.html" ] || fail "no index.html"
grep -q "$slug.html" "$OUT/index.html" || fail "index does not link the page"
[ -f "$OUT/tags/web-dev.html" ] || fail "no tag page for web-dev"
grep -q "$slug.html" "$OUT/tags/web-dev.html" || fail "tag page does not list the page"
grep -q "<category>web-dev</category>" "$OUT/feed.xml" || fail "feed has no tag category"
[ -f "$OUT/basic.css" ] || fail "the theme's static files are not in the site"
pass "publish builds the site (html, feed, index, tag pages)"

# The ID survived the saves and the rename, and went live with the page.
grep -qx "id: $page_id" "$CONTENT/pages/$slug.md" || fail "the live file does not carry the page ID $page_id"
pass "the page ID survives saves, a rename and the publish"

# --- unpublish -------------------------------------------------------------
curl -sf -X POST -H "$UH" "$API/pages/$slug/unpublish" | grep -q '"published":false' ||
	fail "unpublish did not report unpublished"
[ ! -f "$OUT/$slug.html" ] || fail "unpublished page is still built"
[ -f "$CONTENT/drafts/$slug.md" ] || fail "unpublish lost the work"
pass "unpublish removes the page from the site and keeps the work"

# --- asset upload ----------------------------------------------------------
printf '\x89PNG\r\n\x1a\nFAKE' > "$ROOT/pic.png"
asset=$(curl -sf -X POST -H "$UH" -F "file=@$ROOT/pic.png" "$API/assets?slug=$slug")
path=$(printf '%s' "$asset" | sed -n 's/.*"path":"\([^"]*\)".*/\1/p')
case "$path" in
/assets/$slug/*) pass "asset upload ($path)" ;;
*) fail "unexpected asset path: $path" ;;
esac
[ -f "$CONTENT/assets/$slug/$(basename "$path")" ] || fail "asset not stored on disk"

# --- history and restore ---------------------------------------------------
hist=$(curl -sf -H "$UH" "$API/pages/$slug/history")
printf '%s' "$hist" | grep -q '"hash"' || fail "the history has no hash"
printf '%s' "$hist" | grep -q '"author"' || fail "the history has no author"
old=$(printf '%s' "$hist" | grep -o '"hash":"[0-9a-f]*"' | head -1 | sed 's/.*"hash":"\([0-9a-f]*\)".*/\1/')
[ -n "$old" ] || fail "no hash in the history"
code=$(curl -s -o /dev/null -w '%{http_code}' -H "$UH" -X POST -H "$JH" -d "{\"hash\":\"$old\"}" "$API/pages/$slug/restore")
[ "$code" = 200 ] || fail "the restore failed ($code)"
grep -q "E2E body text" "$CONTENT/drafts/$slug.md" || fail "the restore did not reach the working copy"
pass "an earlier version can be restored into the working copy"

code=$(curl -s -o /dev/null -w '%{http_code}' -H "$UH" -X POST -H "$JH" -d '{"hash":".."}' "$API/pages/$slug/restore")
[ "$code" != 200 ] || fail "a bad hash was accepted"
pass "a bad commit hash is rejected"

# --- git history -----------------------------------------------------------
log=$(git -C "$CONTENT" log --format='%s')
# A rename is a single commit: "old -> new: save by user".
for expected in "e2e-page: create by e2e" "e2e-page -> e2e-renamed: save by e2e" "$slug: publish by e2e" "$slug: unpublish by e2e" "$slug: asset by e2e"; do
	printf '%s' "$log" | grep -qF "$expected" || fail "missing commit: $expected"
done
pass "git history records every action"

# --- members pages -----------------------------------------------------------
# The members' add-on, as populi init writes it (internal/build/testdata/populi): two levels, vip
# including basic.  A page for members is in members/, whatever its
# levels, listed for everyone without its text, and at the root once
# public.  Of the add-on's pages, the site has its own subscribe page;
# the others are written with the add-on's words.
curl -sf -X POST -H "$UH" -H "$JH" -d '{"title":"Join us"}' "$API/pages" >/dev/null ||
	fail "creating the subscribe page"
curl -sf -X POST -H "$UH" "$API/pages/join-us/publish" | grep -q '"published":true' ||
	fail "publishing the subscribe page"
git -C "$CONTENT" mv pages/join-us.md pages/subscribe.md 2>/dev/null ||
	fail "naming the subscribe page"
mkdir -p "$CONTENT/addons"
cp -R internal/build/testdata/populi "$CONTENT/addons/populi"
cat > "$CONTENT/addons/populi/membership.yaml" <<'YAML'
levels:
  - name: basic
    label: Basic
  - name: vip
    includes: [basic]
YAML
git -C "$CONTENT" add addons
git -C "$CONTENT" -c user.name=e2e -c user.email=e2e@example.test commit -qm "subscribe page, the members' add-on" ||
	fail "committing the subscribe page and the add-on"
etag=$(curl -sf -X POST -H "$UH" -H "$JH" -d '{"title":"Members E2E"}' "$API/pages" |
	sed -n 's/.*"etag":"\([0-9a-f]*\)".*/\1/p')
# save_access level-json: save members-e2e with that access ("null": none).
save_access() {
	local fm
	if [ "$1" = null ]; then fm='{"title":"Members E2E"}'
	else fm="{\"title\":\"Members E2E\",\"access\":$1}"
	fi
	etag=$(curl -sf -X PUT -H "$UH" -H "$JH" -H "If-Match: $etag" \
		-d "{\"frontmatter\":$fm,\"body\":\"Members only text.\\n\"}" "$API/pages/members-e2e" |
		sed -n 's/.*"etag":"\([0-9a-f]*\)".*/\1/p')
	[ -n "$etag" ] || fail "saving members-e2e with access $1"
}
publish_members() {
	curl -sf -X POST -H "$UH" "$API/pages/members-e2e/publish" | grep -q '"published":true' ||
		fail "publishing members-e2e"
	etag=$(curl -sf -H "$UH" "$API/pages/members-e2e" | sed -n 's/.*"etag":"\([0-9a-f]*\)".*/\1/p')
}
curl -sf -H "$UH" "$API/addons" | grep -q '"restricted":"populi"' || fail "/api/addons does not name the members' add-on"
save_access '["basic"]'
publish_members
[ -f "$OUT/members/members-e2e.html" ] || fail "a basic page is not in members/"
[ ! -f "$OUT/members-e2e.html" ] || fail "a basic page is on the public site"
[ ! -e "$OUT/basic" ] && [ ! -e "$OUT/vip" ] || fail "a level has a directory: $(ls "$OUT")"
grep -q '"members-e2e":\["basic"\]' "$OUT/members/.access.json" || fail "the access file: $(cat "$OUT/members/.access.json")"
grep -q '/members/members-e2e.html' "$OUT/index.html" && grep -q '/members/members-e2e.html' "$OUT/feed.xml" ||
	fail "the public index and feed do not list the members page"
! grep -q 'members-e2e' "$OUT/sitemap.xml" || fail "the sitemap names a members page"
! grep -q 'Members only text' "$OUT/index.html" "$OUT/feed.xml" || fail "a list has a members page's text"
grep -q 'For members: Basic' "$OUT/members/members-e2e.html" || fail "the members page does not name its level"
[ -f "$OUT/subscribe.html" ] || fail "no subscribe page"
grep -q '<title>Join us' "$OUT/subscribe.html" || fail "the site's subscribe page is not the one written"
grep -q '<title>Sign in' "$OUT/signin.html" || fail "the sign-in page does not have the add-on's words"
grep -q 'src="/membership/members.js"' "$OUT/signin.html" || fail "the sign-in page does not load the members' script"
[ -f "$OUT/signout.html" ] && [ -f "$OUT/account.html" ] || fail "the add-on's pages the site lacks are not written"
! grep -q 'signin.html' "$OUT/sitemap.xml" "$OUT/feed.xml" || fail "the feed or sitemap names an add-on's page"
pass "a members page is in members/, listed without its text, out of the sitemap; the add-on's pages are written"
save_access '["vip"]'
publish_members
[ -f "$OUT/members/members-e2e.html" ] || fail "a vip page is not in members/"
grep -q '"members-e2e":\["vip"\]' "$OUT/members/.access.json" || fail "the access file did not follow"
pass "moved to another level, its address stays and the access file follows"
save_access null
publish_members
[ -f "$OUT/members-e2e.html" ] || fail "made public, the page is not at the root"
[ ! -f "$OUT/members/members-e2e.html" ] || fail "made public, the page is still in members/"
pass "made public, it is at the root only"
code=$(curl -s -o /dev/null -w '%{http_code}' -X POST -H "$UH" "$API/pages/subscribe/unpublish")
[ "$code" = 200 ] || fail "unpublishing the subscribe page: $code, want 200"
grep -q '<title>Members only' "$OUT/subscribe.html" || fail "unpublished, the subscribe page does not have the add-on's words"
pass "the site's subscribe page unpublished, the add-on's words are written"
# Without the add-on, a page for members is refused, and the site left
# alone.
git -C "$CONTENT" rm -rq addons
git -C "$CONTENT" -c user.name=e2e -c user.email=e2e@example.test commit -qm "no add-on" || fail "removing the add-on"
save_access '["basic"]'
code=$(curl -s -o /dev/null -w '%{http_code}' -X POST -H "$UH" "$API/pages/members-e2e/publish")
[ "$code" = 400 ] || fail "publishing a members page with no add-on: $code, want 400"
[ -f "$OUT/members-e2e.html" ] || fail "a refused publish changed the site"
pass "without the add-on, a page for members is refused, and the site is left alone"
save_access null

# --- flags -----------------------------------------------------------------
# A "#name" in tags is a flag: it is saved under flags, normalized, and
# the page list carries it.  It makes no tag page.
etag=$(curl -sf -H "$UH" "$API/pages/members-e2e" | sed -n 's/.*"etag":"\([0-9a-f]*\)".*/\1/p')
etag=$(curl -sf -X PUT -H "$UH" -H "$JH" -H "If-Match: $etag" \
	-d '{"frontmatter":{"title":"Members E2E","tags":["Harbour","#Featured"],"flags":["pinned"]},"body":"Flagged.\n"}' \
	"$API/pages/members-e2e" | sed -n 's/.*"etag":"\([0-9a-f]*\)".*/\1/p')
[ -n "$etag" ] || fail "saving a page with a flag"
grep -q '^tags:$' "$CONTENT/drafts/members-e2e.md" && grep -A3 '^flags:$' "$CONTENT/drafts/members-e2e.md" | grep -q -- '- featured' ||
	fail "the flag is not under flags: $(cat "$CONTENT/drafts/members-e2e.md")"
grep -q '"flags":\["pinned","featured"\]' <<EOF2 || fail "the page list does not carry the flags"
$(curl -sf -H "$UH" "$API/pages")
EOF2
publish_members
[ -f "$OUT/tags/harbour.html" ] || fail "the tag made no tag page"
[ ! -f "$OUT/tags/featured.html" ] && [ ! -f "$OUT/tags/pinned.html" ] || fail "a flag made a tag page"
pass "a #name in tags is saved as a flag, listed, and makes no tag page"

# --- delete ----------------------------------------------------------------
curl -sf -X DELETE -H "$UH" "$API/pages/$slug" >/dev/null || fail "delete failed"
code=$(curl -s -o /dev/null -w '%{http_code}' -H "$UH" "$API/pages/$slug")
[ "$code" = "404" ] || fail "deleted page should be 404, got $code"
[ ! -d "$CONTENT/assets/$slug" ] || fail "deleted page's assets remain"
pass "delete page and its assets"

echo "PASS: e2e"
