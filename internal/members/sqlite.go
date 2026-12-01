// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package members

// The member database is SQLite through mattn/go-sqlite3, as signet's
// is (cgo).  Only scribe-members links it; scribe itself stays without
// cgo.
import _ "github.com/mattn/go-sqlite3"
