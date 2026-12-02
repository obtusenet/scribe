// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package build

import (
	"html/template"
	"path/filepath"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// A page's picture: the first of its own images (one in
// assets/<slug>/), for a list to show beside the page's title.  A
// members page's files are behind the web server with it, but its
// picture is written public as well, at /assets/<slug>/ with its sizes,
// so a list shows it to everyone (scribe-membership(7)).

// firstImage answers the name of the first image of the page's own
// files in the body, "" when it has none.
func firstImage(body, slug string) string {
	src := []byte(body)
	doc := md.Parser().Parse(text.NewReader(src))
	prefix := "/assets/" + slug + "/"
	name := ""
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering || name != "" {
			return ast.WalkContinue, nil
		}
		if img, ok := n.(*ast.Image); ok {
			dest := string(img.Destination)
			if rest, ok := strings.CutPrefix(dest, prefix); ok && rest != "" && !strings.ContainsAny(rest, "/?#") {
				name = rest
				return ast.WalkStop, nil
			}
		}
		return ast.WalkContinue, nil
	})
	return name
}

// picture answers the public address of the page's picture and its
// srcset ("" for each when it has none), and the HTML that refers to
// the files, for the copier to put them on the public site.
func picture(body, contentDir, slug string) (url, srcset string, refs template.HTML) {
	name := firstImage(body, slug)
	if name == "" {
		return "", "", ""
	}
	prefix := "/assets/" + slug + "/"
	set := imageSizes(assetsDir(contentDir, slug), prefix, name)
	srcset = strings.Join(set, ", ")
	return prefix + name, srcset, template.HTML(prefix + name + " " + srcset)
}

// assetsDir is where a page's files are in the content repository.
func assetsDir(contentDir, slug string) string {
	return filepath.Join(contentDir, "assets", slug)
}
