#!/bin/sh
# Copyright (c) 2026 Obtuse Networking LLC
# SPDX-License-Identifier: MIT
#
# Every tracked file we wrote carries the license line.
# Other projects' files keep their own licenses and are listed in
# sbom.spdx.json and THIRD-PARTY-NOTICES instead; files that cannot hold
# a comment, generated files, and test fixtures whose bytes a test
# compares are exempt too.  New files are checked as soon as git knows
# them (git add), so one cannot be committed without the line.
set -eu
cd "$(dirname "$0")/.."

exempt='^(vendor/|internal/webui/dist/|references/|internal/build/testdata/(golden|canonical)/|internal/build/testdata/(site|sample)/pages/|examples/membership/pages/|internal/members/skeleton/pages/|internal/members/testdata/bounces/)'
exempt_files='^(LICENSE|internal/scaffold/scribe.yaml.sample|THIRD-PARTY-NOTICES|packaging/openbsd/pkg/DESCR|packaging/openbsd/pkg/README|packaging/openbsd/pkg/PLIST|packaging/openbsd/distinfo|packaging/freebsd/distinfo|packaging/freebsd/pkg-plist|packaging/freebsd/pkg-descr|packaging/debian/source/format|packaging/debian/copyright|packaging/debian/README.Debian)$'
exempt_types='\.(json|png|jpg|gif|ico|sum|mod|gitkeep)$'

missing=$(git ls-files --cached --others --exclude-standard |
	grep -v -E "$exempt" | grep -v -E "$exempt_files" | grep -v -E "$exempt_types" |
	while read -r f; do
		[ -f "$f" ] || continue
		grep -q 'SPDX-License-Identifier: MIT' "$f" || echo "$f"
	done)
if [ -n "$missing" ]; then
	echo "licensecheck: these files lack the license line (SPDX-License-Identifier: MIT):" >&2
	echo "$missing" | sed 's/^/  /' >&2
	exit 1
fi
echo "licensecheck: ok"
