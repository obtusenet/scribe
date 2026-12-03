#!/bin/sh
# Copyright (c) 2026 Obtuse Networking LLC
# SPDX-License-Identifier: MIT
# Tests the sample hooks in examples/hooks: each is run as scribe runs it,
# in a content repository, with the SCRIBE_* environment.  The image
# sizes need ImageMagick; without it that part is skipped, and says so.
set -u
cd "$(dirname "$0")/.."
H=$PWD/examples/hooks
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
fail=0
ok() { :; }
no() { echo "FAIL: $*"; fail=1; }

C=$T/content
mkdir -p "$C/hooks" "$C/pages" "$C/drafts" "$C/assets/p" "$T/bin"
cd "$C"
export SCRIBE_SLUG=p SCRIBE_USER=alice SCRIBE_ROLE=publisher SCRIBE_CONTENT=$C SCRIBE_OUT=$T/out

# ---- run-parts
mkdir -p hooks/pre-publish.d hooks/post-build.d
printf '#!/bin/sh\necho one >> %s/ran\n' "$T" > hooks/pre-publish.d/10-one
printf '#!/bin/sh\necho no; exit 3\n' > hooks/pre-publish.d/20-no
printf '#!/bin/sh\necho three >> %s/ran\n' "$T" > hooks/pre-publish.d/30-three
printf '#!/bin/sh\necho backup >> %s/ran\n' "$T" > hooks/pre-publish.d/10-one.orig
printf '#!/bin/sh\necho off >> %s/ran\n' "$T" > hooks/pre-publish.d/15-off
chmod +x hooks/pre-publish.d/10-one hooks/pre-publish.d/20-no hooks/pre-publish.d/30-three hooks/pre-publish.d/10-one.orig
out=$(SCRIBE_EVENT=pre-publish sh "$H/run-parts"); rc=$?
[ $rc = 3 ] && [ "$out" = no ] || no "run-parts pre-*: rc $rc, said $out"
[ "$(cat "$T/ran")" = one ] || no "run-parts pre-*: ran $(cat "$T/ran" | tr '\n' ' ')"
rm -f "$T/ran"
printf '#!/bin/sh\nexit 1\n' > hooks/post-build.d/10-fails
printf '#!/bin/sh\necho after >> %s/ran\n' "$T" > hooks/post-build.d/20-after
chmod +x hooks/post-build.d/*
SCRIBE_EVENT=post-build sh "$H/run-parts" 2>/dev/null && no "run-parts post-*: a failure was not told"
[ "$(cat "$T/ran" 2>/dev/null)" = after ] || no "run-parts post-*: did not run them all"
SCRIBE_EVENT=post-save sh "$H/run-parts" || no "run-parts: no directory is a success"

# ---- pre-publish-check
check() { SCRIBE_EVENT=pre-publish SCRIBE_PAGE=drafts/p.md SCRIBE_TITLE=$1 sh "$H/pre-publish-check"; }
printf -- '---\ntitle: P\n---\n![a](/assets/p/ab12-a.png) ![b](/assets/p/ab12-b.png)\n' > drafts/p.md
: > assets/p/ab12-a.png
out=$(check P); [ $? = 1 ] && [ "$out" = "the page links to files that are not there: ab12-b.png" ] || no "check missing: $out"
out=$(check ''); [ $? = 1 ] && [ "$out" = "the page has no title" ] || no "check title: $out"
: > assets/p/ab12-b.png
out=$(check P) || no "check ok: refused: $out"

# ---- post-publish-notify, with a mail(1) that writes files
cat > "$T/bin/mail" <<MAIL
#!/bin/sh
# mail -s subject [-r from] to
subject=\$2; shift 2
from=; if [ "\$1" = -r ]; then from=\$2; shift 2; fi
{ echo "to=\$1 subject=\$subject from=\$from"; cat; } > "$T/mail.\$1"
MAIL
printf '#!/bin/sh\n' > "$T/bin/logger"
chmod +x "$T/bin/mail" "$T/bin/logger"
notify() {
	rm -f "$T"/mail.*
	PATH=$T/bin:$PATH SCRIBE_EVENT=post-publish SCRIBE_PAGE=pages/p.md SCRIBE_TITLE="Hello" \
	    SCRIBE_DESCRIPTION="A first page" SCRIBE_URL=https://site.test/p.html "$@" sh "$H/post-publish-notify"
	rc=$?
	[ $rc = 0 ] || return $rc
	# It mails in the background.
	i=0; while [ $i -lt 20 ] && ! ls "$T"/mail.* >/dev/null 2>&1; do sleep 0.1; i=$((i+1)); done
	sleep 0.2
}
printf '# readers\nann@example.com\n\n  bob@example.com  # a comment\nnot-an-address\n' > hooks/publish-notify.list
notify env SCRIBE_WAS=draft >/dev/null
[ -f "$T/mail.ann@example.com" ] && [ -f "$T/mail.bob@example.com" ] || no "notify file: sent $(ls "$T" | grep mail.)"
[ "$(ls "$T" | grep -c '^mail\.')" = 2 ] || no "notify file: not one each: $(ls "$T" | grep mail.)"
grep -q '^to=ann@example.com subject=Hello from=$' "$T/mail.ann@example.com" || no "notify header: $(head -1 "$T/mail.ann@example.com")"
for want in Hello "A first page" https://site.test/p.html "Published by alice."; do
	grep -qF "$want" "$T/mail.ann@example.com" || no "notify body lacks $want"
done
notify env SCRIBE_WAS=published >/dev/null
ls "$T"/mail.* >/dev/null 2>&1 && no "notify mailed a republish"
notify env SCRIBE_WAS=published ON_REPUBLISH=yes >/dev/null
[ -f "$T/mail.ann@example.com" ] || no "notify ON_REPUBLISH=yes did not mail"
printf '#!/bin/sh\necho "from-program@example.com"\n' > "$T/list-prog"; chmod +x "$T/list-prog"
notify env SCRIBE_WAS=draft PUBLISH_NOTIFY="$T/list-prog" FROM=news@example.com >/dev/null
grep -q 'from=news@example.com' "$T/mail.from-program@example.com" 2>/dev/null || no "notify program/FROM"
notify env SCRIBE_WAS=draft PUBLISH_NOTIFY=readers@lists.example.com >/dev/null
[ -f "$T/mail.readers@lists.example.com" ] || no "notify single address"
notify env SCRIBE_WAS=draft PUBLISH_NOTIFY=nowhere >/dev/null 2>&1 && no "notify: a bad PUBLISH_NOTIFY did not fail"
notify env SCRIBE_WAS=draft PUBLISH_NOTIFY=/no/such/list@x >/dev/null 2>&1 && no "notify: a missing list file was taken for an address"
printf '#!/bin/sh\nexit 2\n' > "$T/bad-prog"; chmod +x "$T/bad-prog"
notify env SCRIBE_WAS=draft PUBLISH_NOTIFY="$T/bad-prog" >/dev/null 2>&1 && no "notify: a failing program did not fail"
printf '# nobody yet\n' > hooks/publish-notify.list
out=$(notify env SCRIBE_WAS=draft) || no "notify: an empty list failed"
case $out in *"nobody to tell"*) ;; *) no "notify empty list said: $out" ;; esac

# ---- the members' hooks (examples/membership/hooks), with a
# scribe-members that says how it was run.
M=$H/../membership/hooks
cat > "$T/bin/fake-members" <<FAKE
#!/bin/sh
echo "\$* \$SCRIBE_SLUG \${SCRIBE_ACCESS:-}" > "$T/members.ran"
[ "\${SCRIBE_ACCESS:-}" != nope ] || { echo "access names nope"; exit 1; }
FAKE
chmod +x "$T/bin/fake-members"
rm -f "$T/members.ran"
SCRIBE_EVENT=pre-publish MEMBERS_COMMAND="$T/bin/fake-members" sh "$M/populi-levels" || no "populi-levels: a public page refused"
[ ! -f "$T/members.ran" ] || no "populi-levels: asked for a public page"
SCRIBE_EVENT=pre-publish SCRIBE_ACCESS="basic vip" MEMBERS_COMMAND="$T/bin/fake-members" MEMBERS_CONFIG=/etc/scribe/m.yaml \
	sh "$M/populi-levels" || no "populi-levels: refused basic vip"
[ "$(cat "$T/members.ran" 2>/dev/null)" = "hook pre-publish --config /etc/scribe/m.yaml p basic vip" ] ||
	no "populi-levels ran: $(cat "$T/members.ran" 2>/dev/null)"
out=$(SCRIBE_EVENT=pre-publish SCRIBE_ACCESS=nope MEMBERS_COMMAND="$T/bin/fake-members" sh "$M/populi-levels") &&
	no "populi-levels: did not refuse"
[ "$out" = "access names nope" ] || no "populi-levels said: $out"
rm -f "$T/members.ran"
SCRIBE_EVENT=post-publish SCRIBE_WAS=draft SCRIBE_ACCESS=basic MEMBERS_COMMAND="$T/bin/fake-members" \
	MEMBERS_CONFIG=/etc/scribe/m.yaml PATH=$T/bin:$PATH sh "$M/populi-mail" >/dev/null || no "populi-mail failed"
i=0; while [ $i -lt 20 ] && [ ! -f "$T/members.ran" ]; do sleep 0.1; i=$((i+1)); done
[ "$(cat "$T/members.ran" 2>/dev/null)" = "mail-publish --config /etc/scribe/m.yaml p basic" ] ||
	no "populi-mail ran: $(cat "$T/members.ran" 2>/dev/null)"
rm -f "$T/members.ran"
SCRIBE_EVENT=post-publish SCRIBE_WAS=published MEMBERS_COMMAND="$T/bin/fake-members" PATH=$T/bin:$PATH sh "$M/populi-mail" >/dev/null
sleep 0.3
[ ! -f "$T/members.ran" ] || no "populi-mail mailed a republish"

# ---- post-build-search-index
printf -- '---\ntitle: "Live \\"one\\""\npublished: true\n---\nSome *text*.\n' > pages/live.md
printf -- "---\ntitle: 'It''s'\npublished: true\n---\nx\n" > pages/quote.md
printf -- '---\ntitle: Hidden\npublished: false\n---\nsecret\n' > pages/hidden.md
# The index lists what the build wrote.
mkdir -p "$T/out"
: > "$T/out/live.html"; : > "$T/out/quote.html"
SCRIBE_EVENT=post-build sh "$H/post-build-search-index" >/dev/null || no "search index failed"
idx=$(cat "$T/out/search-index.json" 2>/dev/null)
case $idx in
'[{"url":"/live.html","title":"Live \"one\"","text":"Some text ."},{"url":"/quote.html","title":"It'"'"'s","text":"x"}]') ;;
*) no "search index: $idx" ;;
esac
# With members: a members page is in the index by its title and its
# description, never its text, and marked.
printf -- '---\ntitle: Gold\npublished: true\ndescription: "For the \\"gold\\" few"\naccess: [vip]\n---\nsecret gold\n' > pages/gold.md
printf -- '---\ntitle: Club\npublished: true\naccess: [basic]\n---\nsecret club\n' > pages/club.md
mkdir -p "$T/out/members"
: > "$T/out/members/club.html"; : > "$T/out/members/gold.html"
SCRIBE_RESTRICTED=members SCRIBE_EVENT=post-build sh "$H/post-build-search-index" >/dev/null || no "search index with members failed"
idx=$(cat "$T/out/search-index.json" 2>/dev/null)
case $idx in
'[{"url":"/members/club.html","title":"Club","text":"","members":true},{"url":"/members/gold.html","title":"Gold","text":"For the \"gold\" few","members":true},{"url":"/live.html","title":"Live \"one\"","text":"Some text ."},{"url":"/quote.html","title":"It'"'"'s","text":"x"}]') ;;
*) no "search index with members: $idx" ;;
esac
case $idx in *secret*) no "the index has a members page's text: $idx" ;; esac
[ ! -e "$T/out/members/search-index.json" ] || no "a second index in members/"
rm -f pages/gold.md pages/club.md

# ---- post-build-pagefind, with a pagefind that says what it was asked
printf '#!/bin/sh\necho "$@" > %s/pagefind.args\n' "$T" > "$T/bin/pagefind"; chmod +x "$T/bin/pagefind"
PATH=$T/bin:$PATH SCRIBE_EVENT=post-build sh "$H/post-build-pagefind" || no "pagefind failed"
[ "$(cat "$T/pagefind.args")" = "--site $T/out" ] || no "pagefind args: $(cat "$T/pagefind.args")"
PATH=$T/bin:$PATH SCRIBE_RESTRICTED=members SCRIBE_EVENT=post-build sh "$H/post-build-pagefind" || no "pagefind with members failed"
[ "$(cat "$T/pagefind.args")" = "--site $T/out --glob {*.html,tags/*.html}" ] || no "pagefind with levels args: $(cat "$T/pagefind.args")"
PAGEFIND=/nonexistent/pagefind SCRIBE_EVENT=post-build sh "$H/post-build-pagefind" >/dev/null && no "pagefind missing did not fail"

# ---- pre-publish-image-sizes
if command -v magick >/dev/null 2>&1; then IM="magick"; ID="magick identify"
elif command -v convert >/dev/null 2>&1; then IM="convert"; ID="identify"
else IM=; fi
if [ -z "$IM" ]; then
	echo "hooksamplestest: image sizes skipped: ImageMagick is not installed"
else
	$IM -size 2000x1000 xc:red -set comment "GPS secret" assets/p/ab12-big.jpg
	$IM -size 900x450 xc:blue assets/p/ab12-small.png
	echo "%PDF" > assets/p/ab12-doc.pdf
	printf -- '---\ntitle: P\n---\n![](/assets/p/ab12-big.jpg) ![](/assets/p/ab12-small.png) [a pdf](/assets/p/ab12-doc.pdf)\n' > drafts/p.md
	sizes() { SCRIBE_EVENT=pre-publish SCRIBE_PAGE=drafts/p.md sh "$H/pre-publish-image-sizes"; }
	out=$(sizes 2>&1) || no "image sizes failed: $out"
	for w in 600 1200 1800; do
		[ "$($ID -format %w "assets/p/ab12-big-${w}w.jpg" 2>/dev/null)" = $w ] || no "big at $w"
	done
	[ "$($ID -format %w assets/p/ab12-small-600w.png 2>/dev/null)" = 600 ] || no "small at 600"
	[ -f assets/p/ab12-small-1200w.png ] && no "a size wider than the original"
	$ID -format '%c' assets/p/ab12-big.jpg | grep -q secret && no "the original kept its metadata"
	$ID -format '%c' assets/p/ab12-big-600w.jpg | grep -q secret && no "a size kept the metadata"
	# Sized once: a second run makes nothing.
	before=$(ls -l assets/p | md5sum 2>/dev/null || ls -l assets/p | md5)
	out=$(sizes 2>&1) || no "second run failed: $out"
	[ -z "$out" ] || no "second run said $out"
	after=$(ls -l assets/p | md5sum 2>/dev/null || ls -l assets/p | md5)
	[ "$before" = "$after" ] || no "second run changed the files"
	# A file that is not an image refuses, saying which.
	echo junk > assets/p/ab12-bad.jpg
	printf -- '---\ntitle: P\n---\n![](/assets/p/ab12-bad.jpg)\n' > drafts/p.md
	out=$(sizes 2>&1) && no "a bad image did not refuse"
	case $out in "image sizes: ab12-bad.jpg: "*) ;; *) no "bad image said: $out" ;; esac
fi

[ $fail = 0 ] && echo "hooksamplestest: ok"
exit $fail
