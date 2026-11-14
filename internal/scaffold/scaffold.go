// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// Package scaffold creates a new content repository: the layout, the
// basic theme, a sample page, and an initial git commit.  The theme is
// embedded in the binary so `scribe init` needs nothing else.
package scaffold

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/obtusenet/scribe/internal/gitrepo"
)

//go:embed themes
var themeFS embed.FS

// Theme is the theme a new site is given.
const Theme = "basic"

// Run scaffolds a content repo at dir. It refuses to touch a non-empty
// directory unless force is true.
func Run(dir string, force bool) error {
	if dir == "" {
		return fmt.Errorf("scaffold: no directory given")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("scaffold: %w", err)
	}
	if !force {
		if entries, err := os.ReadDir(abs); err == nil && len(entries) > 0 {
			return fmt.Errorf("scaffold: %s is not empty; refusing to overwrite (use --force)", abs)
		}
	}
	for _, sub := range []string{"pages", "themes", "hooks", "assets", "static"} {
		if err := os.MkdirAll(filepath.Join(abs, sub), 0o755); err != nil {
			return fmt.Errorf("scaffold: %w", err)
		}
	}
	if err := copyEmbedded(themeFS, "themes/"+Theme, filepath.Join(abs, "themes", Theme)); err != nil {
		return err
	}
	if err := writeFile(filepath.Join(abs, "scribe.yaml.sample"), serverConfigSample); err != nil {
		return err
	}
	if err := writeFile(filepath.Join(abs, "site.yaml"), siteYAML); err != nil {
		return err
	}
	if err := writeFile(filepath.Join(abs, ".gitignore"), gitignore); err != nil {
		return err
	}
	if err := writeFile(filepath.Join(abs, "pages", "hello.md"), samplePage(time.Now().UTC())); err != nil {
		return err
	}
	// Keep otherwise-empty dirs in git.
	for _, keeper := range []string{"hooks/.gitkeep", "assets/.gitkeep", "static/.gitkeep"} {
		if err := writeFile(filepath.Join(abs, keeper), ""); err != nil {
			return err
		}
	}

	repo, err := gitrepo.Init(abs)
	if err != nil {
		return fmt.Errorf("scaffold: %w", err)
	}
	if err := repo.CommitAll("scribe", "scaffold content repo", true); err != nil {
		return fmt.Errorf("scaffold: %w", err)
	}
	return nil
}

func copyEmbedded(fsys embed.FS, root, dst string) error {
	entries, err := fsys.ReadDir(root)
	if err != nil {
		return fmt.Errorf("scaffold: %w", err)
	}
	for _, e := range entries {
		if e.IsDir() {
			if err := copyEmbedded(fsys, root+"/"+e.Name(), filepath.Join(dst, e.Name())); err != nil {
				return err
			}
			continue
		}
		b, err := fsys.ReadFile(root + "/" + e.Name())
		if err != nil {
			return fmt.Errorf("scaffold: %w", err)
		}
		if err := writeFile(filepath.Join(dst, e.Name()), string(b)); err != nil {
			return err
		}
	}
	return nil
}

func writeFile(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("scaffold: %w", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return fmt.Errorf("scaffold: %w", err)
	}
	return nil
}

const siteYAML = `# Site configuration for scribe. See scribe-content(5).
title: My Site
base_url: https://example.com
author: Your Name

# The theme: a directory in themes/.  To use another, copy it into
# themes/ and name it here.  See scribe-themes(5).
theme: basic

# Where the generated site is written. A relative path is resolved
# against this content repo (so ../site-out keeps it outside git).
output_dir: ../site-out

# Navigation: page slugs in display order. Unpublished pages are skipped.
nav:
  - hello
`

// The server configuration sample, written beside site.yaml.  The
// packages install the same file as their sample configuration, with
// the system's paths put in (scripts/sample-config.sh).
//
//go:embed scribe.yaml.sample
var serverConfigSample string

const gitignore = `# Generated site output (usually outside the repo, but be safe).
out/
site-out/
*.tmp
.DS_Store

# The server configuration belongs to the machine, not to the content.
scribe.yaml
`

func samplePage(now time.Time) string {
	stamp := now.Format(time.RFC3339)
	return `---
title: Hello, world
published: true
date: ` + stamp + `
updated: ` + stamp + `
description: Your first page.
tags:
  - getting-started
---

Welcome! This page was created by ` + "`scribe init`" + `.

Edit it in the browser editor, or edit the Markdown files in ` + "`pages/`" + `
directly — the editor and the file format are the same thing.

## What works here

- **Bold**, *italic*, ~~strikethrough~~ and ` + "`code`" + `
- Lists, including [task lists](https://commonmark.org)
- Tables, quotes, images and fenced code blocks

| Feature | Status |
|---------|--------|
| Editor  | working |
| Publish | working |

> Pages are stored as Markdown in a git repository, so every edit is
> a commit you can inspect, revert or share.

Press **Publish** to build the site, or run ` + "`scribe build`" + ` by hand.
`
}
