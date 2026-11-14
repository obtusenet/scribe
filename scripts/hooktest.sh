#!/usr/bin/env bash
# Copyright (c) 2026 Obtuse Networking LLC
# SPDX-License-Identifier: MIT
#
# The hooks with the real binary: a publish through the API builds the
# site and runs a real post-publish hook, with its environment, after the
# page is live; the hook's output reaches the server log; and a failing
# post-save hook is logged but does not fail the save.  The Go tests
# check each part in-process with a stand-in build; this is the only
# test of serve wiring them together.  make e2e runs it.
set -euo pipefail
cd "$(dirname "$0")/.."
BIN=${BIN:-bin/scribe}
PORT=${PORT:-18099}
ROOT=$(mktemp -d)
CONTENT=$ROOT/content
OUT=$ROOT/site

mkdir -p "$CONTENT/pages" "$CONTENT/themes" "$CONTENT/hooks" "$CONTENT/assets"
git -C "$CONTENT" init -qb main
printf 'title: Hook Site\nbase_url: https://hooks.test\ntheme: test\n' > "$CONTENT/site.yaml"
cp -R internal/build/testdata/site/themes/test "$CONTENT/themes/"

cat > "$CONTENT/hooks/post-publish" <<EOF
#!/bin/sh
{ echo "event=\$SCRIBE_EVENT slug=\$SCRIBE_SLUG user=\$SCRIBE_USER out=\$SCRIBE_OUT";
  head -6 "pages/\$SCRIBE_SLUG.md"; } >> "$ROOT/hooks.log"
echo hello-from-hook
EOF
printf '#!/bin/sh\nexit 3\n' > "$CONTENT/hooks/post-save"
chmod +x "$CONTENT/hooks/post-save" "$CONTENT/hooks/post-publish"

"$BIN" serve --content "$CONTENT" --out "$OUT" --listen "127.0.0.1:$PORT" >"$ROOT/serve.log" 2>&1 &
PID=$!
trap 'kill "$PID" 2>/dev/null || true; rm -rf "$ROOT"' EXIT
for _ in $(seq 50); do
	if curl -sf -o /dev/null -H 'X-Forwarded-User: probe' "http://127.0.0.1:$PORT/api/pages"; then break; fi
	sleep 0.1
done

API="http://127.0.0.1:$PORT/api"
UH='X-Forwarded-User: alice'
JH='Content-Type: application/json'

curl -sf -X POST -H "$UH" -H "$JH" -d '{"title":"Hooked Page"}' "$API/pages" > /dev/null

ETAG=$(curl -sf -H "$UH" "$API/pages/hooked-page" | sed -n 's/.*"etag":"\([^"]*\)".*/\1/p')
# save must succeed (200) even though the post-save hook exits 3 (advisory)
curl -sf -X PUT -H "$UH" -H "If-Match: $ETAG" \
	-H "$JH" -d '{"frontmatter":{"title":"Hooked Page"},"body":"The body.\n"}' \
	"$API/pages/hooked-page" > /dev/null
echo "ok: save succeeded despite failing hook"

fail() { echo "FAIL: $*"; echo "--- server log:"; cat "$ROOT/serve.log"; exit 1; }
# has FILE PATTERN WHAT: the file holds the pattern, or the test fails.
has() { grep -q -- "$2" "$1" 2>/dev/null || fail "$3"; }

curl -sf -X POST -H "$UH" "$API/pages/hooked-page/publish" | grep -q '"published":true' ||
	fail "publish did not answer published"

[ -f "$OUT/hooked-page.html" ] || fail "publish did not build the page"
[ -f "$OUT/feed.xml" ] || fail "publish did not build the feed"
has "$ROOT/hooks.log" "event=post-publish slug=hooked-page user=alice out=$OUT" \
	"post-publish did not run with its environment"
has "$ROOT/hooks.log" 'published: true' "post-publish ran before the page was live"
has "$ROOT/serve.log" 'hello-from-hook' "the hook's output is not in the server log"
has "$ROOT/serve.log" 'post-save failed (the operation went on)' \
	"the failing post-save hook was not logged"
echo "ok: hook env, built site, failing hook logged"

git -C "$CONTENT" log --oneline | grep -q 'hooked-page: publish by alice' ||
	fail "no commit 'hooked-page: publish by alice'"
echo "PASS: hooktest"
