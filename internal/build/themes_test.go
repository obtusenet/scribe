// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package build

import (
	"flag"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/obtusenet/scribe/internal/theme"
)

// themesOut keeps the sites the example themes build, for the browser
// check (scripts/themes-check.sh): go test -run TestExampleThemes
// -themes-out DIR.
var themesOut = flag.String("themes-out", "", "write the sites the example themes build here")

// The themes that ship: the one scribe init installs, and the examples.
var themeDirs = map[string]string{
	"basic": filepath.Join("..", "scaffold", "themes", "basic"),
	"blog":  filepath.Join("..", "..", "examples", "themes", "blog"),
	"news":  filepath.Join("..", "..", "examples", "themes", "news"),
	"docs":  filepath.Join("..", "..", "examples", "themes", "docs"),
}

// Every theme that ships builds the sample site: pages with and without
// a title, a date, a description, an author, tags and an image, and one
// page of each of its types.  A theme copes with what a page lacks; this
// is where that is held to.
func TestExampleThemes(t *testing.T) {
	for name, src := range themeDirs {
		t.Run(name, func(t *testing.T) {
			dir := sampleSite(t, name, src)
			out := filepath.Join(t.TempDir(), "site")
			if *themesOut != "" {
				out = filepath.Join(*themesOut, name)
				os.RemoveAll(out)
			}
			if err := Run(dir, out); err != nil {
				t.Fatal(err)
			}
			for _, f := range []string{"index.html", "feed.xml", "sitemap.xml", "bare.html", "untitled-note.html", "harbour-survey.html"} {
				b := read(t, out, f)
				// A missing value printed as Go prints it.
				for _, bad := range []string{"0001-01-01", "<no value>", "%!", "<h1></h1>", "Mon, 01 Jan 0001"} {
					if strings.Contains(b, bad) {
						t.Errorf("%s holds %q", f, bad)
					}
				}
			}
			// Nothing is fetched from anywhere else.
			for _, f := range []string{"index.html", "harbour-survey.html"} {
				// The survey's video is a link to the provider, which is
				// not fetched; the player is fetched only when pressed,
				// which themes-check holds to.
				b := strings.ReplaceAll(read(t, out, f), `<a href="https://www.youtube.com/watch?v=dQw4w9WgXcQ&amp;t=12s">`, "")
				if f == "harbour-survey.html" && !strings.Contains(b, `<figure class="video" data-video="youtube"`) {
					t.Errorf("%s: the video is not a figure", f)
				}
				for _, ext := range []string{`src="http`, `href="http`, `src="//`, `href="//`, "@import", "fonts.googleapis"} {
					if strings.Contains(b, ext) && !strings.Contains(b, `href="https://sample.test`) {
						t.Errorf("%s refers to another site (%s)", f, ext)
					}
				}
			}
			// A page with no title still has one in the tab.
			if !strings.Contains(read(t, out, "bare.html"), "<title>bare") {
				t.Errorf("bare.html: the slug is not in <title>")
			}
		})
	}
}

// sampleSite copies testdata/sample and the theme into a directory, sets
// theme:, gives the survey its image, and adds a page of each type.
func sampleSite(t *testing.T, name, src string) string {
	t.Helper()
	dir := t.TempDir()
	copyTree(t, filepath.Join("testdata", "sample"), dir)
	copyTree(t, src, filepath.Join(dir, "themes", name))
	site, err := os.ReadFile(filepath.Join(dir, "site.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "site.yaml"), append(site, []byte("theme: "+name+"\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	th, err := theme.Load(dir, name)
	if err != nil {
		t.Fatal(err)
	}
	survey, err := os.ReadFile(filepath.Join(dir, "pages", "harbour-survey.md"))
	if err != nil {
		t.Fatal(err)
	}
	writeQuay(t, filepath.Join(dir, "assets", "harbour-survey", "1a2b3c4d-quay.png"))
	for _, ty := range th.Types {
		slug := "type-" + ty.Name
		raw := strings.Replace(string(survey), "title: What the harbour survey found",
			"title: \""+ty.Label+": what the harbour survey found\"\ntemplate: "+ty.Name, 1)
		raw = strings.ReplaceAll(raw, "/assets/harbour-survey/", "/assets/"+slug+"/")
		if err := os.WriteFile(filepath.Join(dir, "pages", slug+".md"), []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
		writeQuay(t, filepath.Join(dir, "assets", slug, "1a2b3c4d-quay.png"))
	}
	return dir
}

// writeQuay draws the survey's picture: water, a quay and the sky.
func writeQuay(t *testing.T, path string) {
	t.Helper()
	// Wider than any width themes-check looks at, so a theme that lets an
	// image overflow the page shows it.
	const w, h = 2400, 1350
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var c color.RGBA
			switch {
			case y < h*5/12:
				c = color.RGBA{uint8(150 + y/8), uint8(180 + y/10), 215, 255}
			case y < h*7/12 && x > w/3:
				c = color.RGBA{96, 92, 86, 255}
			default:
				c = color.RGBA{30, uint8(70 + (x+y)%23), uint8(95 + y/20), 255}
			}
			img.Set(x, y, c)
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// Every shipped theme carries the video script, the basic theme's,
// unchanged.
func TestThemesCarryTheVideoScript(t *testing.T) {
	sameAsBasic(t, "site-video.js")
}

func sameAsBasic(t *testing.T, file string) {
	t.Helper()
	want, err := os.ReadFile(filepath.Join("..", "scaffold", "themes", "basic", "static", file))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"blog", "news", "docs"} {
		got, err := os.ReadFile(filepath.Join(themeDirs[name], "static", file))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(want) {
			t.Errorf("themes/%s/static/%s differs from the basic theme's", name, file)
		}
	}
}

// The example themes carry a copy of the site search script; the copies
// are the example's, unchanged.
func TestThemesCarryTheSearchScript(t *testing.T) {
	want, err := os.ReadFile(filepath.Join("..", "..", "examples", "hooks", "site-search.js"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"blog", "news", "docs"} {
		got, err := os.ReadFile(filepath.Join(themeDirs[name], "static", "site-search.js"))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(want) {
			t.Errorf("themes/%s/static/site-search.js differs from examples/hooks/site-search.js", name)
		}
	}
}

// The themes with the colour scheme button carry the same theme-init.js,
// and no theme writes an inline script: a site may send
// Content-Security-Policy: script-src 'self' (scribe-themes(5)).
func TestThemesNoInlineScript(t *testing.T) {
	want, err := os.ReadFile(filepath.Join(themeDirs["blog"], "static", "theme-init.js"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"news", "docs"} {
		got, err := os.ReadFile(filepath.Join(themeDirs[name], "static", "theme-init.js"))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(want) {
			t.Errorf("themes/%s/static/theme-init.js differs from blog's", name)
		}
	}
	inline := regexp.MustCompile(`<script(\s[^>]*)?>`)
	for name, dir := range themeDirs {
		_ = filepath.WalkDir(filepath.Join(dir, "templates"), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			b, _ := os.ReadFile(p)
			for _, tag := range inline.FindAllString(string(b), -1) {
				if !strings.Contains(tag, " src=") {
					t.Errorf("%s: %s: an inline script, %s", name, filepath.Base(p), tag)
				}
			}
			return nil
		})
	}
}
