#!/bin/sh
# Copyright (c) 2026 Obtuse Networking LLC
# SPDX-License-Identifier: MIT
# Rename the Go module.
#
#	scripts/rename-module.sh <new-module-path>
#
# The module path appears in three places: the module line in go.mod, the
# imports of it in the tree, and the -X flag the port stamps the version
# with.  The script changes exactly those three, and nothing else.
#
# That precision matters: the module path is often the same word as the
# application ("scribe"), and a blanket search and replace would rename
# the application in the documentation, the templates and the commit
# messages as well.
#
# The tree must be clean, and the build and the tests must pass before
# the script gives its blessing: a rename touches a lot of files at once,
# and one that breaks something is much easier to undo when it was never
# committed.

set -eu

usage() {
	echo "usage: $0 <new-module-path>" >&2
	echo "  for example: $0 example.com/scribe" >&2
	exit 2
}

[ $# -eq 1 ] || usage
new=$1

if [ ! -f go.mod ]; then
	echo "this does not look like the scribe repository" >&2
	exit 1
fi

old=$(sed -n 's/^module //p' go.mod | head -1)
if [ -z "$old" ]; then
	echo "no module line in go.mod" >&2
	exit 1
fi
if [ "$old" = "$new" ]; then
	echo "the module is already $new" >&2
	exit 1
fi

# A module path is a path: letters, digits and a little punctuation, with
# the parts separated by slashes.  A path that Go will not accept makes
# the build fail in a way that is hard to read.
case "$new" in
*[!A-Za-z0-9._/-]*)
	echo "that is not a module path: $new" >&2
	exit 1
	;;
esac
case "$new" in
/*|*/|*//*|*/.*|.*/*)
	echo "that is not a module path: $new" >&2
	exit 1
	;;
esac

if [ -n "$(git status --porcelain)" ]; then
	echo "the tree has uncommitted changes; commit them first" >&2
	exit 1
fi

echo "renaming the module: $old -> $new"

# 1. The module line.
sed -i.bak "s|^module .*|module $new|" go.mod
rm -f go.mod.bak

# 2. The imports in the tree.  The vendored dependencies are not ours.
changed=0
for f in $(grep -rl "\"$old/" --include="*.go" . | grep -v '/vendor/' | grep -v '^vendor/'); do
	sed -i.bak "s|\"$old/|\"$new/|g" "$f"
	rm -f "$f.bak"
	# A longer path can change the order of the imports, so the file is
	# formatted again.  That also settles any formatting the file was
	# missing before, which is a small extra change in the diff.
	gofmt -w "$f"
	changed=$((changed + 1))
done
echo "  $changed Go files"

# 3. The port stamps the version with the module path.
if [ -f packaging/openbsd/Makefile ]; then
	sed -i.bak "s|-X $old/|-X $new/|g" packaging/openbsd/Makefile
	rm -f packaging/openbsd/Makefile.bak
	echo "  the port"
fi

# The build has to agree.
go build ./...
go vet ./...
go test ./...

echo "done. The build and the tests pass; review the diff before committing."
