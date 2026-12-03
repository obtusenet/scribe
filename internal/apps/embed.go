// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package apps

import "embed"

// Bar is the bar's script and style, which every app loads from
// scribe: bar/bar.js and bar/bar.css.
//
//go:embed bar
var Bar embed.FS
