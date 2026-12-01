#!/bin/sh
# Copyright (c) 2026 Obtuse Networking LLC
# SPDX-License-Identifier: MIT
#
# Print scribe-members' sample configuration with a system's paths in
# it, for a package to install:
#
#   sh scripts/sample-members-config.sh LISTEN CONTENT DATABASE ETCDIR > members.yaml
#
# The sample is examples/membership/members.yaml, so there is one text
# to keep up to date.  Only the listen, content and database settings,
# and the directory of the two key files, change.
set -eu
if [ $# -ne 4 ]; then
	echo "usage: $0 listen content database etcdir" >&2
	exit 2
fi
here=$(dirname "$0")
sample="$here/../examples/membership/members.yaml"
out=$(sed \
	-e "s|^listen: \"127.0.0.1:9095\"\$|listen: \"$1\"|" \
	-e "s|^content: /var/www/scribe/content\$|content: $2|" \
	-e "s|^database: /var/db/scribe/db/members.db\$|database: $3|" \
	-e "s|/etc/scribe/members-signet.key|$4/members-signet.key|" \
	-e "s|/etc/scribe/members-admin.key|$4/members-admin.key|" "$sample")
# Each setting must have been found, or the sample has changed under
# this script and the package would install the wrong thing.
for want in "listen: \"$1\"" "content: $2" "database: $3"; do
	printf '%s\n' "$out" | grep -qxF "$want" || {
		echo "sample-members-config: \"$want\" was not set; has $sample changed?" >&2
		exit 1
	}
done
for key in members-signet.key members-admin.key; do
	printf '%s\n' "$out" | grep -qF "$4/$key" || {
		echo "sample-members-config: $key is not in $4; has $sample changed?" >&2
		exit 1
	}
done
printf '%s\n' "$out"
