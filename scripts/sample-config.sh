#!/bin/sh
# Copyright (c) 2026 Obtuse Networking LLC
# SPDX-License-Identifier: MIT
#
# Print the server configuration sample with a system's paths in it,
# for a package to install as its sample configuration:
#
#   sh scripts/sample-config.sh LISTEN CONTENT OUT > scribe.yaml
#
# The sample is the one scribe init writes
# (internal/scaffold/scribe.yaml.sample), so there is one text to keep
# up to date.  Only the listen, content and out settings change.
set -eu
if [ $# -ne 3 ]; then
	echo "usage: $0 listen content out" >&2
	exit 2
fi
here=$(dirname "$0")
sample="$here/../internal/scaffold/scribe.yaml.sample"
out=$(sed \
	-e "s|^listen: 127.0.0.1:8080\$|listen: $1|" \
	-e "s|^content: \\.\$|content: $2|" \
	-e "s|^# out: \\.\\./site-out\$|out: $3|" "$sample")
# Each setting must have been found, or the sample has changed under
# this script and the package would install the wrong thing.
for want in "listen: $1" "content: $2" "out: $3"; do
	printf '%s\n' "$out" | grep -qxF "$want" || {
		echo "sample-config: \"$want\" was not set; has $sample changed?" >&2
		exit 1
	}
done
printf '%s\n' "$out"
