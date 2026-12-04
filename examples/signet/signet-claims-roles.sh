#!/bin/sh
# Copyright (c) 2026 Obtuse Networking LLC
# SPDX-License-Identifier: MIT
#
# A signet claims hook that gives scribe's role from a CSV file.
#
# signet runs it at sign-in with one line on standard input,
#   {"type":"claim_request","email":"a@example.com"}
# and stores the claims it answers with in the session; scribe reads
# claims.role from the validate answer (scribe-serve(8), "Roles").
#
# The file, /etc/signet/scribe-roles.csv unless SCRIBE_ROLES names
# another, has one "email,role" line per user, and a third field of
# more claims, "key=value" words apart: members=admin for one who
# manages the site's members (populi(8)'s panel asks for it),
# comments=moderate for one who moderates the comments (scholia's).
# "admin" alone is members=admin, as before scribe 0.32.0:
#
#   # who,role[,claims]
#   alice@example.com,publisher,members=admin comments=moderate
#   bob@example.com,editor,comments=moderate
#   *,contributor
#
# The address is matched without regard to case, and spaces around
# either field are ignored.  The first line for an address wins.  A "*"
# line is the role of everyone not listed; with none, an address not
# listed gets no role claim, and scribe makes them a publisher.  Lines
# starting with "#" and blank lines are skipped.
#
# The file must be readable by the user signet runs as (_signet on
# OpenBSD): /etc/scribe is not.  A missing or unreadable file is a
# failure, so signet's on_failure decides: fail-closed refuses the
# sign-in, fail-open signs in with no claims.
#
# A role is passed through as written, and scribe makes a name it does
# not know a contributor.  A role with characters other than letters,
# digits, "-" and "_" is sent as "invalid", which is also a contributor.
# The third field is taken from an address's own line only: on the "*"
# line it would give everyone the claims, so it is ignored there.  A
# key and a value are letters, digits, "-" and "_"; a word that is not
# key=value of those, or whose key is "role", is left out, and the
# first word for a key wins.

roles=${SCRIBE_ROLES:-/etc/signet/scribe-roles.csv}

if [ ! -r "$roles" ]; then
	echo "signet-claims-roles: cannot read $roles" >&2
	exit 1
fi

IFS= read -r request
email=$(printf '%s\n' "$request" |
    sed -n 's/.*"email"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p')

# The fields after the address on the first line for $1 (an address,
# or "*"), or nothing.
line_of() {
	# $1 as a literal in a basic regular expression.
	pat=$(printf '%s\n' "$1" | sed 's/[][\.*^$/]/\\&/g')
	grep -i "^[[:space:]]*$pat[[:space:]]*," "$roles" | head -n 1 |
	    sed 's/^[^,]*,//'
}
# field N LINE: the Nth comma-separated field of LINE, trimmed (of a
# CRLF line's CR too: it is space to [[:space:]]).
field() {
	printf '%s\n' "$2" | cut -d, -f"$1" | sed 's/^[[:space:]]*//; s/[[:space:]]*$//'
}

role= words=
if [ -n "$email" ]; then
	rest=$(line_of "$email")
	role=$(field 1 "$rest")
	case $rest in *,*) words=$(field 2 "$rest") ;; esac
fi
if [ -z "$role" ]; then
	role=$(field 1 "$(line_of '*')")
fi

# The third field's claims, as JSON members, each after a comma.
claims= seen=' role '
set -f
for w in $words; do
	case $w in
	admin)	k=members v=admin ;;
	?*=?*)	k=${w%%=*} v=${w#*=} ;;
	*)	k= v= ;;
	esac
	case $k in ''|*[!A-Za-z0-9_-]*) k= ;; esac
	case $v in ''|*[!A-Za-z0-9_-]*) k= ;; esac
	case $seen in *" $k "*) k= ;; esac
	if [ -z "$k" ]; then
		echo "signet-claims-roles: $email: \"$w\" is not a claim (key=value): left out" >&2
		continue
	fi
	seen="$seen$k "
	claims="$claims,\"$k\":\"$v\""
done
set +f

if [ -z "$role" ]; then
	printf '{"type":"claim_response","claims":{%s}}\n' "${claims#,}"
	exit 0
fi
case $role in
*[!A-Za-z0-9_-]*)
	echo "signet-claims-roles: $email: role \"$role\" is not a plain name: invalid" >&2
	role=invalid
	;;
esac
printf '{"type":"claim_response","claims":{"role":"%s"%s}}\n' "$role" "$claims"
