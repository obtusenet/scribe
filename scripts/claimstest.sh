#!/bin/sh
# Copyright (c) 2026 Obtuse Networking LLC
# SPDX-License-Identifier: MIT
# Tests examples/signet/signet-claims-roles.sh: what it answers for each line of
# a roles file, as signet would ask it.
set -u
cd "$(dirname "$0")/.."
HOOK=${HOOK:-examples/signet/signet-claims-roles.sh}
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
fail=0

printf '%s\r\n' '# a comment, CRLF line ends' > "$T/roles.csv"
cat >> "$T/roles.csv" <<'CSV'
alice@example.com,publisher, admin 
  Bob@Example.COM , editor  
carol@example.com,contributor
carol@example.com,publisher
dave+x@example.com,editor
d.ve@example.com,contributer
evil@example.com,edi"tor
alicexexample.com,editor
#mallory@example.com,publisher

CSV
printf 'frank@example.com,editor\r\n' >> "$T/roles.csv"
printf '*,contributor,admin\n' > "$T/star.csv"
printf 'gina@example.com,editor,reader\nhal@example.com,,admin\n' >> "$T/roles.csv"
cat >> "$T/roles.csv" <<'CSV'
ivy@example.com,editor,members=admin  comments=moderate
jon@example.com,editor,comments=moderate admin
kim@example.com,editor,role=publisher comments=x"y members=a=b =x y= comments=moderate
lee@example.com,editor,comments=moderate comments=none
max@example.com,,comments=moderate
ned@example.com,editor,*=*
CSV
printf '*,contributor,comments=moderate\n' >> "$T/star.csv"
cat "$T/roles.csv" "$T/star.csv" > "$T/both.csv"

# check FILE EMAIL WANT: the hook's answer for EMAIL is WANT.
check() {
	got=$(printf '{"type":"claim_request","email":"%s"}\n' "$2" |
	    SCRIBE_ROLES=$1 sh "$HOOK" 2>/dev/null)
	if [ "$got" != "{\"type\":\"claim_response\",\"claims\":$3}" ]; then
		echo "FAIL: $(basename "$1") $2: got $got, want claims $3"
		fail=1
	fi
}

f=$T/roles.csv
check "$f" alice@example.com '{"role":"publisher","members":"admin"}'
check "$f" bob@example.com '{"role":"editor"}'             # case, spaces
check "$f" carol@example.com '{"role":"contributor"}'      # the first line wins
check "$f" dave+x@example.com '{"role":"editor"}'          # + is literal
check "$f" d.ve@example.com '{"role":"contributer"}'       # passed through: scribe makes it a contributor
check "$f" dxve@example.com '{}'                           # . is literal
check "$f" evil@example.com '{"role":"invalid"}'           # cannot break the JSON

check "$f" frank@example.com '{"role":"editor"}'           # CRLF
check "$f" mallory@example.com '{}'                        # a comment is not a line
check "$f" nobody@example.com '{}'                         # not listed: no claim
check "$f" '' '{}'
check "$T/both.csv" nobody@example.com '{"role":"contributor"}'
check "$T/both.csv" alice@example.com '{"role":"publisher","members":"admin"}'
check "$T/star.csv" alice@example.com '{"role":"contributor"}'  # admin on "*" is ignored
check "$f" gina@example.com '{"role":"editor"}'            # a members value that is not admin
check "$f" hal@example.com '{"members":"admin"}'           # admin, and no role: a publisher to scribe
check "$f" ivy@example.com '{"role":"editor","members":"admin","comments":"moderate"}'
check "$f" jon@example.com '{"role":"editor","comments":"moderate","members":"admin"}'  # admin is members=admin
check "$f" kim@example.com '{"role":"editor","comments":"moderate"}'  # role is not one; others not plain
check "$f" lee@example.com '{"role":"editor","comments":"moderate"}'  # the first for a key wins
check "$f" max@example.com '{"comments":"moderate"}'
check "$f" ned@example.com '{"role":"editor"}'             # not globbed

# The address is matched whole, not as a prefix or a suffix.
check "$f" ice@example.com '{}'
check "$f" alice@example.co '{}'

# Without a readable file it fails, and signet's on_failure decides.
if printf '{"type":"claim_request","email":"a@b"}\n' |
    SCRIBE_ROLES=$T/missing.csv sh "$HOOK" >/dev/null 2>&1; then
	echo "FAIL: a missing roles file did not fail"
	fail=1
fi

# The sample file shipped beside the hook.
check examples/signet/scribe-roles.csv bob@example.com '{"role":"editor","comments":"moderate"}'
check examples/signet/scribe-roles.csv alice@example.com '{"role":"publisher","members":"admin","comments":"moderate"}'
check examples/signet/scribe-roles.csv zed@example.com '{"role":"contributor"}'

[ $fail = 0 ] && echo "claimstest: ok"
exit $fail
