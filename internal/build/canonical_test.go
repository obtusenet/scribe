// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package build

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The editor (Milkdown) rewrites markdown into a canonical form: bullets
// become "*", thematic breaks become "***", table delimiter rows become
// "| - | - |". These fixtures are that canonical form. The SSG must render
// canonical and hand-written equivalents identically, otherwise a page would
// look different before and after its first save in the editor.
//
// The canonical fixtures are produced by the web client; see
// web/src/roundtrip.test.ts and scripts/sync-canonical.sh.

const canonicalDir = "testdata/canonical"

func TestCanonicalFixturesRender(t *testing.T) {
	entries, err := os.ReadDir(canonicalDir)
	if err != nil {
		t.Fatalf("read canonical dir: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("no canonical fixtures found")
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		t.Run(e.Name(), func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(canonicalDir, e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			html := renderMD(string(raw))
			if strings.TrimSpace(html) == "" {
				t.Errorf("canonical fixture rendered to nothing:\n%s", raw)
			}
		})
	}
}

// TestCanonicalMatchesHandWritten is the real contract: a hand-written page
// and its canonical twin must produce byte-identical HTML.
func TestCanonicalMatchesHandWritten(t *testing.T) {
	pairs := map[string][2]string{
		"bullets": {
			"- one\n- two\n",
			"* one\n* two\n",
		},
		"thematic-break": {
			"before\n\n---\n\nafter\n",
			"before\n\n***\n\nafter\n",
		},
		"table": {
			"| A | B |\n|---|---|\n| 1 | 2 |\n",
			"| A | B |\n| - | - |\n| 1 | 2 |\n",
		},
		"table-padded": {
			"| A | B |\n|---|---|\n| 1 | 2 |\n",
			"| A | B   |\n| --- | --- |\n| 1 | 2   |\n",
		},
	}
	for name, pair := range pairs {
		t.Run(name, func(t *testing.T) {
			handWritten := renderMD(pair[0])
			canonical := renderMD(pair[1])
			if handWritten != canonical {
				t.Errorf("rendering differs:\nhand-written:\n%s\ncanonical:\n%s", handWritten, canonical)
			}
		})
	}
}

// TestCanonicalStillSupportsEveryFeature guards against the canonical form
// dropping a feature the SSG supports.
func TestCanonicalStillSupportsEveryFeature(t *testing.T) {
	md := `* one
  * nested
* [ ] todo
* [x] done

| A | B |
| - | - |
| 1 | 2 |

> quoted

` + "```" + `
code
` + "```" + `

***

~~struck~~
`
	html := renderMD(md)
	for _, want := range []string{
		"<ul>", "<li>one", "nested",
		`type="checkbox"`, "checked",
		"<table>", "<td>1</td>",
		"<blockquote>",
		"<pre><code>code",
		"<hr>",
		"<del>struck</del>",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("canonical rendering missing %q:\n%s", want, html)
		}
	}
}
