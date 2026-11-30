// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package build

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"  // the width of a GIF original
	_ "image/jpeg" // ... a JPEG
	_ "image/png"  // ... a PNG
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"

	"github.com/obtusenet/scribe/internal/config"
)

// The sizes of an image.
//
// A hook makes them (the policy: which widths, how): beside
// assets/<slug>/<name>.<ext> it writes <name>-<N>w.<ext>, N being the
// width in pixels.  The builder advertises what is there (the fact):
// an image of the page that has sizes gets a srcset listing each, with
// its width, and the original with its own when it can be read, and
// the sizes attribute from site.yaml, so the browser fetches the one it
// needs.  An image with no sizes is left as it is.

// DefaultImageSizes is the sizes attribute when site.yaml has none:
// the image is as wide as the window.
const DefaultImageSizes = "100vw"

var widthSuffix = regexp.MustCompile(`^-([1-9][0-9]{0,4})w$`)

// imageSizes lists the sizes of assets/<slug>/<name> in dir (the
// page's assets directory), narrowest first: "<url> <N>w".
func imageSizes(dir, urlPrefix, name string) []string {
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	if base == "" || widthSuffix.MatchString(base[max(0, strings.LastIndex(base, "-")):]) {
		// Not an image, or a size itself.
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	type size struct {
		w    int
		name string
	}
	var sizes []size
	for _, e := range entries {
		n := e.Name()
		if !e.Type().IsRegular() || filepath.Ext(n) != ext || !strings.HasPrefix(n, base+"-") {
			continue
		}
		m := widthSuffix.FindStringSubmatch(strings.TrimSuffix(n[len(base):], ext))
		if m == nil {
			continue
		}
		w, _ := strconv.Atoi(m[1])
		sizes = append(sizes, size{w, n})
	}
	if len(sizes) == 0 {
		return nil
	}
	if f, err := os.Open(filepath.Join(dir, name)); err == nil {
		cfg, _, err := image.DecodeConfig(f)
		f.Close()
		if err == nil && cfg.Width > 0 {
			sizes = append(sizes, size{cfg.Width, name})
		}
	}
	sort.SliceStable(sizes, func(i, j int) bool { return sizes[i].w < sizes[j].w })
	out := make([]string, 0, len(sizes))
	seen := map[int]bool{}
	for _, s := range sizes {
		if seen[s.w] {
			continue
		}
		seen[s.w] = true
		out = append(out, fmt.Sprintf("%s%s %dw", urlPrefix, s.name, s.w))
	}
	return out
}

// renderPage renders a page's Markdown as renderMD does, with srcset
// and sizes on each of its images that has sizes in contentDir.
func renderPage(body, contentDir, slug, sizesAttr string) string {
	return renderIn(body, contentDir, slug, sizesAttr, config.VideoProviders, nil)
}

// renderIn renders a page as seen from a tree of the site (levels.go):
// links to the site's pages go to their address there, and the page's
// own files are addressed where that tree has them, so a members page's
// images are in its level's directory and never at the root.  A nil
// view leaves the links and the files' addresses as they are written.
// The Markdown is never changed; only the HTML that is written.
//
// An image that is a video of a provider in videos is written as a video
// (video.go).
func renderIn(body, contentDir, slug, sizesAttr string, allowed []string, v *view) string {
	src := []byte(body)
	doc := md.Parser().Parse(text.NewReader(src))
	prefix := "/assets/" + slug + "/"
	to := prefix
	if v != nil {
		to = v.assets(slug)
	}
	dir := filepath.Join(contentDir, "assets", slug)
	if sizesAttr == "" {
		sizesAttr = DefaultImageSizes
	}
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.Link:
			dest := string(n.Destination)
			if strings.HasPrefix(dest, prefix) {
				n.Destination = []byte(to + strings.TrimPrefix(dest, prefix))
			} else if v != nil {
				n.Destination = []byte(v.link(dest))
			}
		case *ast.Image:
			dest := string(n.Destination)
			name := strings.TrimPrefix(dest, prefix)
			if name == dest || strings.ContainsAny(name, "/?#") {
				return ast.WalkContinue, nil
			}
			n.Destination = []byte(to + name)
			if set := imageSizes(dir, to, name); len(set) > 0 {
				n.SetAttributeString("srcset", []byte(strings.Join(set, ", ")))
				n.SetAttributeString("sizes", []byte(sizesAttr))
			}
		}
		return ast.WalkContinue, nil
	})
	videos(doc, src, allowed)
	var buf bytes.Buffer
	if err := md.Renderer().Render(&buf, src, doc); err != nil {
		panic(fmt.Sprintf("build: markdown render: %v", err))
	}
	return buf.String()
}
