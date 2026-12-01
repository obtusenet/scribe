#!/bin/sh
# Copyright (c) 2026 Obtuse Networking LLC
# SPDX-License-Identifier: MIT
#
# Install the Debian package in a debian:trixie container that runs
# systemd as its init, and check that the service works:
#
#   ./scripts/debian-systemd-check.sh                # the release in version.go
#   ./scripts/debian-systemd-check.sh 0.20.0beta1    # a test version
#   ./scripts/debian-systemd-check.sh path/to/scribe_<v>_amd64.deb
#
# A version is looked for in dist/debian-13/, where make pkg-debian puts
# it.
#
# The container is privileged, because systemd needs the cgroups, and
# it is removed at the end whatever happens.  Checked:
#
#   - the package installs; the user, the configuration's owner and mode;
#   - the units pass systemd-analyze verify, and are installed but
#     neither enabled nor started;
#   - scribe@.service and the FastCGI drop-in in README.Debian;
#   - the service runs as _scribe, the editor answers, and a publish
#     writes the built site through the unit's hardening;
#   - scribe-members' unit and configuration: it starts as _scribe,
#     reads its configuration, makes its database, and answers;
#   - the hardening holds: a site outside /var/lib/scribe is not written;
#   - remove keeps the configuration; purge removes it and the user,
#     and keeps the sites.
set -eu
cd "$(dirname "$0")/.."
case "${1:-}" in
*.deb)	DEB=$1 ;;
*)	V=${1:-$(sed -n 's/^var Version = "\(.*\)"$/\1/p' internal/version/version.go)}
	# Debian's version: ~ sorts before anything, so 0.20.0~beta1 < 0.20.0.
	DV=$(printf '%s' "$V" | sed -E 's/(alpha|beta|rc|pre)/~\1/')
	DEB="dist/debian-13/scribe_${DV}_amd64.deb" ;;
esac
[ -f "$DEB" ] || { echo "$DEB is missing: make pkg-debian" >&2; exit 1; }
IMAGE=scribe-debian-systemd:trixie
NAME=scribe-systemd-check-$$

if ! docker image inspect "$IMAGE" >/dev/null 2>&1; then
	docker build -q -t "$IMAGE" - <<'DOCKERFILE'
FROM debian:trixie
RUN apt-get update && apt-get install -y --no-install-recommends \
	systemd systemd-sysv git adduser curl ca-certificates && \
	rm -rf /var/lib/apt/lists/*
STOPSIGNAL SIGRTMIN+3
CMD ["/lib/systemd/systemd"]
DOCKERFILE
fi

docker run -d --name "$NAME" --privileged --cgroupns=host \
	-v /sys/fs/cgroup:/sys/fs/cgroup:rw --tmpfs /run --tmpfs /run/lock \
	"$IMAGE" >/dev/null
trap 'docker rm -f "$NAME" >/dev/null 2>&1' EXIT
docker cp "$DEB" "$NAME:/root/scribe.deb"

docker exec -i "$NAME" sh -eu <<'CHECK'
fails=0
ok() { echo "  ok  $1"; }
no() { echo "  FAIL $1"; fails=$((fails + 1)); }
check() { d=$1; shift; if "$@" >/dev/null 2>&1; then ok "$d"; else no "$d"; fi; }
H="X-Forwarded-User: tester"

# systemd as PID 1, up.
for i in $(seq 30); do
	s=$(systemctl is-system-running 2>/dev/null || true)
	[ "$s" = running ] || [ "$s" = degraded ] && break
	sleep 1
done

apt-get install -y /root/scribe.deb >/tmp/apt.log 2>&1 || { cat /tmp/apt.log; exit 1; }
ok "the package installs"
check "_scribe is uid 620" sh -c '[ "$(id -u _scribe)" = 620 ]'
check "the configuration is root:_scribe 0640" sh -c '[ "$(stat -c %U:%G:%a /etc/scribe/scribe.yaml)" = root:_scribe:640 ]'
# --man=no: the image has no man(1) to look the Documentation= page up.
check "the units verify" systemd-analyze verify --man=no /usr/lib/systemd/system/scribe.service /usr/lib/systemd/system/scribe@.service \
	/usr/lib/systemd/system/scribe-members.service
check "the members' configuration is root:_scribe 0640" sh -c '[ "$(stat -c %U:%G:%a /etc/scribe/members.yaml)" = root:_scribe:640 ]'
check "scribe-members is not enabled" sh -c '! systemctl is-enabled scribe-members'
check "the unit is not enabled" sh -c '! systemctl is-enabled scribe'
check "the unit is not started" sh -c '! systemctl is-active scribe'

runuser -u _scribe -- scribe init /var/lib/scribe/content >/dev/null
systemctl enable --now scribe >/dev/null 2>&1
sleep 2
check "the service is active" systemctl is-active scribe
check "it runs as _scribe" sh -c '[ "$(stat -c %U /proc/$(systemctl show -p MainPID --value scribe))" = _scribe ]'
check "the editor answers" sh -c '[ "$(curl -s -o /dev/null -w %{http_code} -H "'"$H"'" http://127.0.0.1:8080/api/pages)" = 200 ]'
curl -s -X POST -H "$H" -H "Content-Type: application/json" http://127.0.0.1:8080/api/pages/hello/publish >/dev/null
check "a publish writes the built site" test -f /var/lib/scribe/site-out/hello.html

# The member service, with its sample configuration and keys of its own
# (signet is not asked: the site has membership off).
for k in members-signet members-admin; do
	echo sk_test > /etc/scribe/$k.key
	chown root:_scribe /etc/scribe/$k.key && chmod 0640 /etc/scribe/$k.key
done
check "scribe-members check reads it all" runuser -u _scribe -- scribe-members check
systemctl enable --now scribe-members >/dev/null 2>&1
sleep 2
check "scribe-members is active" systemctl is-active scribe-members
check "it runs as _scribe" sh -c '[ "$(stat -c %U /proc/$(systemctl show -p MainPID --value scribe-members))" = _scribe ]'
check "it keeps its database in /var/lib/scribe/db" sh -c '[ "$(stat -c %U /var/lib/scribe/db/members.db)" = _scribe ]'
check "the database's directory is 770" sh -c '[ "$(stat -c %a /var/lib/scribe/db)" = 770 ]'
check "it answers, with membership off" sh -c 'curl -s http://127.0.0.1:9095/membership/api/me | grep -q "membership is off"'

# One more instance, scribe@blog, from the template.
sed -e 's/127.0.0.1:8080/127.0.0.1:8081/' -e 's#/var/lib/scribe/#/var/lib/scribe/blog-#' \
	/etc/scribe/scribe.yaml > /etc/scribe/blog.yaml
chown root:_scribe /etc/scribe/blog.yaml && chmod 0640 /etc/scribe/blog.yaml
runuser -u _scribe -- scribe init /var/lib/scribe/blog-content >/dev/null
systemctl enable --now scribe@blog >/dev/null 2>&1
sleep 2
check "scribe@blog is active" systemctl is-active scribe@blog
check "scribe@blog answers" sh -c '[ "$(curl -s -o /dev/null -w %{http_code} -H "'"$H"'" http://127.0.0.1:8081/api/pages)" = 200 ]'

# The FastCGI drop-in, as README.Debian gives it.
usermod -aG _scribe www-data
sed -e 's#^listen: .*#listen: /run/scribe-fcgi/fcgi.sock#' -e 's#/var/lib/scribe/#/var/lib/scribe/fcgi-#' \
	/etc/scribe/scribe.yaml > /etc/scribe/fcgi.yaml
chown root:_scribe /etc/scribe/fcgi.yaml && chmod 0640 /etc/scribe/fcgi.yaml
runuser -u _scribe -- scribe init /var/lib/scribe/fcgi-content >/dev/null
mkdir -p /etc/systemd/system/scribe@fcgi.service.d
printf '[Service]\nRuntimeDirectory=scribe-fcgi\nRuntimeDirectoryMode=0750\n' \
	> /etc/systemd/system/scribe@fcgi.service.d/override.conf
systemctl daemon-reload
systemctl start scribe@fcgi
sleep 2
check "scribe@fcgi is active" systemctl is-active scribe@fcgi
check "its socket is 0660, group _scribe" sh -c '[ "$(stat -c %a:%G /run/scribe-fcgi/fcgi.sock)" = 660:_scribe ]'
check "www-data can reach the socket" runuser -u www-data -- test -r /run/scribe-fcgi/fcgi.sock -a -w /run/scribe-fcgi/fcgi.sock

# The hardening: a site outside /var/lib/scribe, with no drop-in, is
# not written to.
mkdir -p /srv && chown _scribe:_scribe /srv
sed -e 's/127.0.0.1:8080/127.0.0.1:8082/' -e 's#^out: .*#out: /srv/site-out#' \
	-e 's#^content: .*#content: /var/lib/scribe/ro-content#' /etc/scribe/scribe.yaml > /etc/scribe/ro.yaml
chown root:_scribe /etc/scribe/ro.yaml && chmod 0640 /etc/scribe/ro.yaml
runuser -u _scribe -- scribe init /var/lib/scribe/ro-content >/dev/null
systemctl start scribe@ro || true
sleep 2
curl -s -X POST -H "$H" -H "Content-Type: application/json" http://127.0.0.1:8082/api/pages/hello/publish >/dev/null || true
check "the hardening keeps it out of /srv" test ! -e /srv/site-out/hello.html
systemctl stop scribe@ro || true

systemctl stop scribe scribe@blog scribe@fcgi scribe-members
apt-get remove -y scribe >/dev/null 2>&1
check "remove keeps the configuration" test -f /etc/scribe/scribe.yaml
apt-get purge -y scribe >/dev/null 2>&1
check "purge removes the configuration" test ! -e /etc/scribe/scribe.yaml
check "purge removes the user" sh -c '! id _scribe'
check "purge keeps the sites" test -d /var/lib/scribe/content/.git

[ "$fails" = 0 ] && echo "debian-systemd-check: ok" || { echo "debian-systemd-check: $fails failures"; exit 1; }
CHECK
