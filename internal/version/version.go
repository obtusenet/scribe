// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// Package version holds the release version of scribe.
//
// It is a variable so that a packager can stamp it at build time:
//
//	go build -ldflags "-X scribe/internal/version.Version=0.5" ./cmd/scribe
package version

// Version is the release version of this build.
var Version = "0.25.2"
