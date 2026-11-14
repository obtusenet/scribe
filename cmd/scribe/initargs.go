// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// The arguments of `scribe init`.
//
// The content repository can be named three ways: with --content, as
// the one argument, or not at all — in which case it is "content" in
// the current directory, which is what the other commands assume too.
//
// The rule lives here, away from the flag parsing, so it can be pinned
// by tests.

package main

import (
	"fmt"
	"strings"
)

// defaultContentDir is where the content repository goes when nothing
// says otherwise.  It is the same default the server configuration
// uses, so `scribe init` and `scribe serve` agree without being told.
const defaultContentDir = "content"

// initDir works out which directory the content repository is created
// in.
//
// flagDir is what --content holds, and flagGiven says whether it was
// given at all: the flag has an empty default, so an unset flag and a
// flag given as "" are not the same thing.
//
// args are the arguments left after the flags.  There can be at most
// one: the directory.
func initDir(flagDir string, flagGiven bool, args []string) (string, error) {
	return contentDirArg("init", flagDir, flagGiven, args)
}

// contentDirArg is initDir's rule for any command that takes the content
// directory as --content or as its one argument; cmd names it in errors.
func contentDirArg(cmd, flagDir string, flagGiven bool, args []string) (string, error) {
	dir := ""
	switch {
	case flagGiven && len(args) > 0:
		// Both ways of naming it.  They may agree, but they must not
		// disagree: one of them would be silently ignored, and the
		// repository would be somewhere the caller did not ask for.
		if args[0] != flagDir {
			return "", fmt.Errorf("%s: the content directory is named twice: %q and %q", cmd, flagDir, args[0])
		}
		dir = flagDir
	case flagGiven:
		dir = flagDir
	case len(args) == 1:
		dir = args[0]
	case len(args) > 1:
		// A flag after the directory is never read: the flag package
		// stops at the first thing that is not a flag.  Say so, rather
		// than counting the leftovers.
		for _, a := range args {
			if strings.HasPrefix(a, "-") {
				return "", fmt.Errorf("%s: the flags must come before the directory: %s", cmd, a)
			}
		}
		return "", fmt.Errorf("%s: expected one directory, got %d", cmd, len(args))
	default:
		dir = defaultContentDir
	}

	if dir == "" {
		return "", fmt.Errorf("%s: the content directory cannot be empty", cmd)
	}
	return dir, nil
}
