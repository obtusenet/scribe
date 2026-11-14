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
# another, has one "email,role" line per user:
#
#   # who,role
#   alice@example.com,publisher
#   bob@example.com,editor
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

roles=${SCRIBE_ROLES:-/etc/signet/scribe-roles.csv}

if [ ! -r "$roles" ]; then
	echo "signet-claims-roles: cannot read $roles" >&2
	exit 1
fi

IFS= read -r request
email=$(printf '%s\n' "$request" |
    sed -n 's/.*"email"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p')

# The role on the first line for $1 (an address, or "*"), or nothing.
role_of() {
	# $1 as a literal in a basic regular expression.
	pat=$(printf '%s\n' "$1" | sed 's/[][\.*^$/]/\\&/g')
	grep -i "^[[:space:]]*$pat[[:space:]]*," "$roles" | head -n 1 |
	    sed 's/^[^,]*,[[:space:]]*//; s/[[:space:]]*$//'
}

role=
if [ -n "$email" ]; then
	role=$(role_of "$email")
fi
if [ -z "$role" ]; then
	role=$(role_of '*')
fi

if [ -z "$role" ]; then
	printf '{"type":"claim_response","claims":{}}\n'
	exit 0
fi
case $role in
*[!A-Za-z0-9_-]*)
	echo "signet-claims-roles: $email: role \"$role\" is not a plain name: invalid" >&2
	role=invalid
	;;
esac
printf '{"type":"claim_response","claims":{"role":"%s"}}\n' "$role"
