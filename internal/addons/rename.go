// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package addons

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// RenamePageSlug rewrites the slug of a page the add-ons supply (their
// addon.yaml's pages) when the page is renamed, in place: the rest of
// each file, comments included, is left as it is, and the build does not
// stop on a page that is not there.  It answers the files it changed,
// relative to contentDir.
func RenamePageSlug(contentDir, oldSlug, newSlug string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(contentDir, Dir))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// slug: <old>, in a flow mapping or a block one, quoted or not, and
	// followed by the end of the line, a comment, a comma or a brace.
	re := regexp.MustCompile(`(^|[\s{,])(slug:[ \t]*)(["']?)` + regexp.QuoteMeta(oldSlug) + `(["']?)([ \t]*(?:[,}#]|$))`)
	var changed []string
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		rel := filepath.Join(Dir, e.Name(), "addon.yaml")
		p := filepath.Join(contentDir, rel)
		b, err := os.ReadFile(p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return changed, err
		}
		lines := strings.Split(string(b), "\n")
		any := false
		for i, line := range lines {
			if strings.HasPrefix(strings.TrimSpace(line), "#") {
				continue
			}
			out := re.ReplaceAllString(line, "${1}${2}${3}"+newSlug+"${4}${5}")
			if out != line {
				lines[i], any = out, true
			}
		}
		if !any {
			continue
		}
		if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
			return changed, err
		}
		changed = append(changed, filepath.ToSlash(rel))
	}
	return changed, nil
}
