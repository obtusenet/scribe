// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// The command line flags of `scribe serve`.
//
// The settings live in a file, and a flag overrides one of them.  The
// rule lives here, away from the flag parsing, so it can be pinned by
// tests.
//
// There is one address setting.  Its shape decides the protocol -- a
// host and a port is HTTP, a path that starts with a slash is a
// FastCGI Unix socket -- so a flag cannot put the server on a
// different protocol from the one the address names.

package main

import (
	"github.com/obtusenet/scribe/internal/config"
)

// applyServeFlags overrides the configuration with what the flags said.
//
// An empty flag is not the same thing as one that was given: a flag
// that was not given does not clear the file.
func applyServeFlags(cfg *config.Server, flags serveFlags) error {
	if flags.listen != "" {
		cfg.Listen = flags.listen
	}
	if flags.content != "" {
		cfg.Content = flags.content
	}
	if flags.out != "" {
		cfg.Out = flags.out
	}
	if flags.devUser != "" {
		cfg.DevUser = flags.devUser
	}
	if flags.authRedirect != "" {
		cfg.Auth.Redirect = flags.authRedirect
	}
	return nil
}

// serveFlags are the flags of the serve subcommand that override the
// configuration.
type serveFlags struct {
	listen       string
	content      string
	out          string
	devUser      string
	authRedirect string
}
