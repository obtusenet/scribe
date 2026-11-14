#!/bin/sh
# Copyright (c) 2026 Obtuse Networking LLC
# SPDX-License-Identifier: MIT
# Build the sample site with every theme that ships, and look at each in
# a headless browser (scripts/themes-check.mjs says what is checked).
#
#   SHOTS=dir   keep a screenshot of every page, width and scheme
#   SITES=dir   keep the built sites
#   PLAYWRIGHT  the path of Playwright's index.mjs, when node cannot
#               import it by name
set -eu
cd "$(dirname "$0")/.."
SITES=${SITES:-$(mktemp -d)}
go test ./internal/build -run TestExampleThemes -count=1 -themes-out "$SITES"
node scripts/themes-check.mjs "$SITES" ${SHOTS:-}
