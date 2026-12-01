#!/bin/sh
# Copyright (c) 2026 Obtuse Networking LLC
# SPDX-License-Identifier: MIT
#
# Run the image with the example compose file and check it:
#
#   ./scripts/docker-check.sh [version]      # scribe:<version>, built by make docker
#
# It runs a scratch compose project with its own volumes and ports, and
# removes them at the end whatever happens.  Checked:
#
#   - init makes the content repository in the volume;
#   - scribe runs as _scribe (620), not root, and is healthy;
#   - the editor needs Caddy's password, and a client's own
#     X-Forwarded-User does not get past it;
#   - scribe's port is not published;
#   - with the password the editor answers, and a publish is served by
#     Caddy from the site volume;
#   - Caddy serves an SVG under /assets/ with the sandbox CSP and nosniff;
#   - the image's scribe-members runs: its version, and its sample
#     configuration loads.
set -eu
cd "$(dirname "$0")/.."
RELEASE=$(sed -n 's/^var Version = "\(.*\)"$/\1/p' internal/version/version.go)
V=${1:-$RELEASE}
docker image inspect "scribe:$V" >/dev/null 2>&1 || { echo "scribe:$V is missing: make docker" >&2; exit 1; }
dir=$(mktemp -d)
P=scribecheck$$
export SCRIBE_VERSION=$V SITE_PORT=18080 EDITOR_PORT=18081
dc() { docker compose -p "$P" --project-directory "$dir" -f "$dir/compose.yaml" "$@"; }
cleanup() { dc down -v >/dev/null 2>&1 || true; rm -rf "$dir"; }
trap cleanup EXIT
cp packaging/docker/compose.yaml packaging/docker/Caddyfile.compose "$dir/"
PASS=check-$$
HASH=$(docker run --rm caddy:2 caddy hash-password --plaintext "$PASS")
printf 'tester %s\n' "$HASH" > "$dir/editors"

fails=0
ok() { echo "  ok  $1"; }
no() { echo "  FAIL $1"; fails=$((fails + 1)); }
code() { curl -s -o /dev/null -w '%{http_code}' "$@"; }
is() { if [ "$2" = "$3" ]; then ok "$1"; else no "$1 (got $2, want $3)"; fi; }

dc run --rm scribe init /srv/scribe/content >/dev/null && ok "init makes the content repository" || no "init"
dc up -d >/dev/null 2>&1
for i in $(seq 30); do
	[ "$(code -u "tester:$PASS" "http://127.0.0.1:$EDITOR_PORT/api/pages")" = 200 ] && break
	sleep 1
done
c=$(dc ps -q scribe)
is "scribe runs as _scribe" "$(docker exec "$c" id -u):$(docker exec "$c" id -un)" "620:_scribe"
is "the editor needs the password" "$(code "http://127.0.0.1:$EDITOR_PORT/api/pages")" 401
is "a client's X-Forwarded-User does not get in" "$(code -H 'X-Forwarded-User: tester' "http://127.0.0.1:$EDITOR_PORT/api/pages")" 401
is "scribe's port is not published" "$(docker port "$c" | wc -l | tr -d ' ')" 0
is "the editor answers with the password" "$(code -u "tester:$PASS" "http://127.0.0.1:$EDITOR_PORT/api/pages")" 200
curl -s -u "tester:$PASS" -X POST -H 'Content-Type: application/json' \
	"http://127.0.0.1:$EDITOR_PORT/api/pages/hello/publish" >/dev/null
is "Caddy serves the published page" "$(code "http://127.0.0.1:$SITE_PORT/hello.html")" 200
docker exec "$c" sh -c 'mkdir -p /srv/scribe/public/site/assets/hello && echo "<svg xmlns=\"http://www.w3.org/2000/svg\"/>" > /srv/scribe/public/site/assets/hello/x.svg'
hdr=$(curl -sI "http://127.0.0.1:$SITE_PORT/assets/hello/x.svg" | tr -d '\r')
case $hdr in *"Content-Security-Policy: sandbox;"*) ok "an uploaded SVG is sandboxed" ;; *) no "an uploaded SVG is sandboxed" ;; esac
case $hdr in *"X-Content-Type-Options: nosniff"*) ok "an upload is nosniff" ;; *) no "an upload is nosniff" ;; esac
author=$(docker exec "$c" git -C /srv/scribe/content log -1 --format=%an)
is "the publish is committed as the editor" "$author" tester
for i in $(seq 40); do
	h=$(docker inspect -f '{{.State.Health.Status}}' "$c")
	[ "$h" = healthy ] && break
	sleep 1
done
is "the container is healthy" "$h" healthy
is "the image's scribe-members runs" "$(docker run --rm --entrypoint scribe-members "scribe:$V" version)" "scribe-members $V"
case $(docker run --rm --entrypoint scribe-members "scribe:$V" check 2>&1) in
# Past its configuration: it stops at the site (no content volume here)
# or the signet key, never at members.yaml itself.
*"/srv/scribe/content/site.yaml"*|*"members-signet.key"*) ok "and reads its sample configuration" ;;
*) no "and reads its sample configuration: $(docker run --rm --entrypoint scribe-members "scribe:$V" check 2>&1)" ;;
esac
echo "  ..  image scribe:$V is $(docker image inspect -f '{{.Size}}' "scribe:$V" | awk '{printf "%.1f MB", $1/1e6}')"

[ "$fails" = 0 ] && echo "docker-check: ok" || { echo "docker-check: $fails failures"; dc logs --tail 20; exit 1; }
