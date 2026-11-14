// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package scaffold

import (
	"github.com/obtusenet/scribe/internal/config"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/obtusenet/scribe/internal/build"
)

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestScaffoldCreatesRepo(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "content")
	if err := Run(dir, false); err != nil {
		t.Fatalf("Run: %v", err)
	}

	for _, rel := range []string{
		"site.yaml",
		"pages/hello.md",
		"themes/basic/theme.yaml",
		"themes/basic/templates/page.html",
		"themes/basic/templates/index.html",
		"themes/basic/templates/feed.xml.tmpl",
		"themes/basic/templates/sitemap.xml.tmpl",
		"themes/basic/static/basic.css",
		"static",
		"hooks",
		"assets",
		".gitignore",
	} {
		if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
			t.Errorf("missing %s: %v", rel, err)
		}
	}

	// It is a git repo with exactly one commit and a clean tree.
	log := gitOut(t, dir, "log", "--oneline")
	if n := strings.Count(log, "\n") + 1; n != 1 {
		t.Errorf("want 1 commit, got %d:\n%s", n, log)
	}
	if status := gitOut(t, dir, "status", "--porcelain"); status != "" {
		t.Errorf("scaffolded repo should be clean:\n%s", status)
	}
	// Tracked files include the sample page and templates.
	files := gitOut(t, dir, "ls-files")
	for _, want := range []string{"pages/hello.md", "themes/basic/templates/page.html", "site.yaml"} {
		if !strings.Contains(files, want) {
			t.Errorf("not tracked: %s\n%s", want, files)
		}
	}
}

func TestScaffoldThenBuild(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "content")
	if err := Run(dir, false); err != nil {
		t.Fatal(err)
	}
	// No --out: the builder must resolve output_dir from site.yaml,
	// relative to the content repo.
	if err := build.Run(dir, ""); err != nil {
		t.Fatalf("build of scaffolded repo: %v", err)
	}
	out := filepath.Join(dir, "..", "site-out")
	for _, f := range []string{"index.html", "hello.html", "feed.xml", "sitemap.xml", "basic.css"} {
		if _, err := os.Stat(filepath.Join(out, f)); err != nil {
			t.Errorf("missing build output %s: %v", f, err)
		}
	}
	if _, err := os.Stat(filepath.Join(out, ".gitkeep")); err == nil {
		t.Errorf("static/.gitkeep was copied to the site")
	}
	// The sample page is published and linked from the index.
	idx, err := os.ReadFile(filepath.Join(out, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(idx), "hello.html") {
		t.Errorf("index does not link the sample page:\n%s", idx)
	}
	// The sample page carries a tag, so the build produces a tag page and
	// the feed lists the tag as a category.
	if _, err := os.Stat(filepath.Join(out, "tags", "getting-started.html")); err != nil {
		t.Errorf("no tag page for the sample tag: %v", err)
	}
	feed, err := os.ReadFile(filepath.Join(out, "feed.xml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(feed), "<category>getting-started</category>") {
		t.Errorf("feed has no tag category:\n%s", feed)
	}
}

func TestScaffoldRefusesToClobber(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "content")
	if err := Run(dir, false); err != nil {
		t.Fatal(err)
	}
	// A second run must not silently overwrite a populated repo.
	err := Run(dir, false)
	if err == nil {
		t.Fatal("second Run should fail without force")
	}
	if !strings.Contains(err.Error(), "force") {
		t.Errorf("error should mention --force: %v", err)
	}
	// With force it succeeds and leaves one commit per run.
	if err := Run(dir, true); err != nil {
		t.Fatalf("forced Run: %v", err)
	}
	if n := strings.Count(gitOut(t, dir, "log", "--oneline"), "\n") + 1; n != 2 {
		t.Errorf("want 2 commits after forced re-run, got %d", n)
	}
}

func TestScaffoldSamplePageParses(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "content")
	if err := Run(dir, false); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "pages", "hello.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(raw), "---\n") {
		t.Errorf("sample page must start with front matter:\n%s", raw)
	}
}

// The sample server configuration is meant to be copied to scribe.yaml
// as it is, so it has to load through the real loader and validate.
func TestTheSampleConfigLoads(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "content")
	if err := Run(dir, false); err != nil {
		t.Fatal(err)
	}
	sample, err := os.ReadFile(filepath.Join(dir, "scribe.yaml.sample"))
	if err != nil {
		t.Fatal(err)
	}
	at := filepath.Join(dir, config.ServerConfigName)
	if err := os.WriteFile(at, sample, 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, found, err := config.LoadServerAt("", at)
	if err != nil {
		t.Fatalf("the sample does not load: %v", err)
	}
	cfg.ResolvePaths(found)
	if err := cfg.Validate(); err != nil {
		t.Fatalf("the sample does not validate: %v", err)
	}
	if cfg.Content != dir {
		t.Errorf("content = %q, want %q", cfg.Content, dir)
	}
	if cfg.Out != "" {
		t.Errorf("out = %q, want empty: the sample leaves it to site.yaml", cfg.Out)
	}
	// The copy belongs to the machine: git does not see it.
	if status := gitOut(t, dir, "status", "--porcelain"); status != "" {
		t.Errorf("scribe.yaml is not ignored:\n%s", status)
	}
}
