// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package members

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/obtusenet/scribe/internal/addons"
)

// The add-on's directory as init writes it (skeleton/): addon.yaml,
// populi.yaml, the pages' words and the add-on's templates.
//
//go:embed skeleton
var skeleton embed.FS

// Init writes the add-on's directory, addons/populi, into the content
// repository at content, for the administrator to change and commit.
// It writes nothing over a directory that is there, and commits nothing.
// It answers the files it wrote, relative to content.
func Init(content string) ([]string, error) {
	if st, err := os.Stat(filepath.Join(content, "site.yaml")); err != nil || st.IsDir() {
		return nil, fmt.Errorf("%s has no site.yaml: give the site's content repository", content)
	}
	dir := filepath.Join(content, addons.Dir, AddonName)
	if _, err := os.Stat(dir); err == nil {
		return nil, fmt.Errorf("%s is there already: init writes nothing over it", dir)
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	var wrote []string
	err := fs.WalkDir(skeleton, "skeleton", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel("skeleton", p)
		b, err := skeleton.ReadFile(p)
		if err != nil {
			return err
		}
		dst := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, b, 0o644); err != nil {
			return err
		}
		wrote = append(wrote, filepath.Join(addons.Dir, AddonName, rel))
		return nil
	})
	return wrote, err
}
