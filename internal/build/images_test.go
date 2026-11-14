// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package build

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writePNG(t *testing.T, path string, w int) {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, w, 1))); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// An image with sizes beside it gets a srcset, narrowest first, with the
// original at its own width, and the sizes from site.yaml.
func TestAnImageWithSizesGetsASrcset(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "assets", "p")
	writePNG(t, filepath.Join(a, "ab12-cat.png"), 2400)
	for _, n := range []string{"ab12-cat-1200w.png", "ab12-cat-600w.png"} {
		writePNG(t, filepath.Join(a, n), 10)
	}
	// Not sizes of it: another extension, another image, no width, junk.
	for _, n := range []string{"ab12-cat-300w.webp", "ab12-catx-300w.png", "ab12-cat-w.png", "ab12-cat-0w.png", "ab12-cat-big.png"} {
		os.WriteFile(filepath.Join(a, n), []byte("x"), 0o644)
	}
	got := renderPage("![a cat](/assets/p/ab12-cat.png \"Tom\")\n", dir, "p", "(max-width: 760px) 100vw, 760px")
	want := `<img src="/assets/p/ab12-cat.png" alt="a cat" title="Tom" ` +
		`srcset="/assets/p/ab12-cat-600w.png 600w, /assets/p/ab12-cat-1200w.png 1200w, /assets/p/ab12-cat.png 2400w" ` +
		`sizes="(max-width: 760px) 100vw, 760px">`
	if !strings.Contains(got, want) {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// An original whose width cannot be read is left out of the srcset; it
// is still the src.  With no sizes set, sizes is 100vw.
func TestAnOriginalOfUnknownWidth(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "assets", "p")
	os.MkdirAll(a, 0o755)
	os.WriteFile(filepath.Join(a, "ab12-cat.webp"), []byte("not decodable here"), 0o644)
	os.WriteFile(filepath.Join(a, "ab12-cat-600w.webp"), []byte("x"), 0o644)
	got := renderPage("![](/assets/p/ab12-cat.webp)\n", dir, "p", "")
	if !strings.Contains(got, `srcset="/assets/p/ab12-cat-600w.webp 600w" sizes="100vw"`) {
		t.Errorf("got %s", got)
	}
}

// Without sizes, or for an image that is not the page's, the page is
// exactly what renderMD makes: the editor and the site agree.
func TestNoSizesChangesNothing(t *testing.T) {
	dir := t.TempDir()
	writePNG(t, filepath.Join(dir, "assets", "p", "ab12-cat.png"), 100)
	writePNG(t, filepath.Join(dir, "assets", "q", "ab12-dog.png"), 100)
	writePNG(t, filepath.Join(dir, "assets", "q", "ab12-dog-50w.png"), 50)
	for _, body := range []string{
		"![a](/assets/p/ab12-cat.png)\n",
		"![a](/assets/q/ab12-dog.png)\n", // another page's
		"![a](https://elsewhere.test/assets/p/ab12-cat.png)\n",
		"![a](/assets/p/ab12-cat-600w.png)\n", // a size itself
		"![a](/assets/p/../q/ab12-dog.png)\n",
		"# Title\n\ntext and `code`\n\n| a | b |\n|---|---|\n| 1 | 2 |\n",
	} {
		if got, want := renderPage(body, dir, "p", "1px"), renderMD(body); got != want {
			t.Errorf("%q:\n got  %s\n want %s", body, got, want)
		}
	}
}

// The sizes are referred to by the page, so the build copies them with
// it, and only them.
func TestTheBuildCopiesTheSizes(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "site.yaml"), []byte("title: T\nbase_url: https://t.test\ntheme: test\nimages:\n  sizes: 50vw\n"), 0o644)
	os.MkdirAll(filepath.Join(dir, "pages"), 0o755)
	os.WriteFile(filepath.Join(dir, "pages", "p.md"),
		[]byte("---\ntitle: P\npublished: true\n---\n![c](/assets/p/ab12-cat.png)\n"), 0o644)
	copyTree(t, filepath.Join("testdata", "site", "themes"), filepath.Join(dir, "themes"))
	a := filepath.Join(dir, "assets", "p")
	writePNG(t, filepath.Join(a, "ab12-cat.png"), 1000)
	writePNG(t, filepath.Join(a, "ab12-cat-600w.png"), 600)
	writePNG(t, filepath.Join(a, "ab12-draft-only.png"), 10)
	out := filepath.Join(t.TempDir(), "site")
	if err := Run(dir, out); err != nil {
		t.Fatal(err)
	}
	if html := read(t, out, "p.html"); !strings.Contains(html, `sizes="50vw"`) {
		t.Errorf("p.html: %s", html)
	}
	for _, n := range []string{"ab12-cat.png", "ab12-cat-600w.png"} {
		if _, err := os.Stat(filepath.Join(out, "assets", "p", n)); err != nil {
			t.Errorf("%s not copied: %v", n, err)
		}
	}
	if _, err := os.Stat(filepath.Join(out, "assets", "p", "ab12-draft-only.png")); err == nil {
		t.Error("an asset the page does not use was copied")
	}
}
