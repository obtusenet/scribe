// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package build

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"html/template"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	texttmpl "text/template"
	"time"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"

	"github.com/obtusenet/scribe/internal/config"
	"github.com/obtusenet/scribe/internal/page"
	"github.com/obtusenet/scribe/internal/theme"
)

// md implements the markdown subset in docs/DESIGN.md: CommonMark plus GFM
// table/strikethrough/tasklist. Footnotes, auto-links and typography are
// deliberately OFF so the Milkdown client and the SSG never disagree.
// Goldmark escapes raw HTML by default (no renderer.WithUnsafe) — matches the
// editor, which never emits raw HTML.
var md = goldmark.New(
	goldmark.WithExtensions(
		extension.Table,
		extension.Strikethrough,
		extension.TaskList,
	),
	goldmark.WithParserOptions(parser.WithAutoHeadingID()),
)

const feedMaxItems = 20

// PageView is the template-facing view of a page.
type PageView struct {
	page.Frontmatter
	Slug    string
	Content template.HTML
}

// tmplExec abstracts html/template and text/template execution.
type tmplExec interface {
	ExecuteTemplate(w io.Writer, name string, data any) error
}

// Warn reports what a build found wrong but not fatal, such as a key of
// site.yaml scribe does not know.  The standard logger: stderr for
// scribe build, the server's log under scribe serve.
var Warn = log.Printf

// Run builds the static site from contentDir into outDir. An empty outDir
// falls back to output_dir in site.yaml. Output is written to a temp tree
// and swapped atomically over outDir.
func Run(contentDir, outDir string) error {
	site, err := config.Load(contentDir)
	if err != nil {
		return err
	}
	for _, w := range site.Warnings {
		Warn("scribe: %s", w)
	}
	if outDir == "" {
		outDir = site.OutputPath(contentDir)
	}
	if outDir == "" {
		return fmt.Errorf("build: no output dir (--out or output_dir in site.yaml)")
	}

	if err := checkOutDir(contentDir, outDir); err != nil {
		return err
	}

	th, err := theme.Load(contentDir, site.Theme)
	if err != nil {
		return fmt.Errorf("build: %w", err)
	}

	pages, err := loadPages(contentDir)
	if err != nil {
		return err
	}
	if err := checkIDs(pages); err != nil {
		return err
	}
	bySlug := map[string]page.Page{}
	for _, p := range pages {
		bySlug[p.Slug] = p
	}

	// Published pages, newest first.
	var published []PageView
	for _, p := range pages {
		if !p.Frontmatter.Published {
			continue
		}
		published = append(published, toView(p, contentDir, site))
	}
	sort.SliceStable(published, func(i, j int) bool {
		return published[i].Date.After(published[j].Date)
	})

	// Tag index pages: one page per tag, listing the pages that carry it.
	byTag := map[string][]PageView{}
	for _, pv := range published {
		for _, t := range pv.Tags {
			byTag[t] = append(byTag[t], pv)
		}
	}
	tags := make([]string, 0, len(byTag))
	for t := range byTag {
		tags = append(tags, t)
	}
	sort.Strings(tags)

	tplHTML, err := loadHTMLTemplates(th.Templates())
	if err != nil {
		return err
	}
	tplXML, err := loadXMLTemplates(th.Templates())
	if err != nil {
		return err
	}

	// Nav slugs must reference an existing page; unpublished ones are skipped.
	var nav []PageView
	for _, slug := range site.Nav {
		p, ok := bySlug[slug]
		if !ok {
			return fmt.Errorf("build: nav slug %q has no page", slug)
		}
		if !p.Frontmatter.Published {
			continue
		}
		nav = append(nav, toView(p, contentDir, site))
	}

	tmp := outDir + ".tmp"
	if err := os.RemoveAll(tmp); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(outDir), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return err
	}

	data := struct {
		Site  config.Site
		Pages []PageView
		Nav   []PageView
		Tags  []string
	}{site, published, nav, tags}

	for _, pv := range published {
		name := pv.Frontmatter.Template
		if name == "" {
			name = "page"
		}
		if !th.HasType(name) {
			return fmt.Errorf("build: page %q: theme %s has no page type %q", pv.Slug, th.Dir, name)
		}
		pd := struct {
			Site config.Site
			Page PageView
			Nav  []PageView
			Tags []string
		}{site, pv, nav, tags}
		if err := execTo(tplHTML, name, filepath.Join(tmp, pv.Slug+".html"), pd); err != nil {
			return err
		}
		if err := copyAssetDir(contentDir, tmp, pv.Slug, pv.Content); err != nil {
			return err
		}
	}

	// Tag pages are optional: without a "tags" template they are skipped.
	if len(tags) > 0 && tplHTML.Lookup("tags") != nil {
		if err := os.MkdirAll(filepath.Join(tmp, "tags"), 0o755); err != nil {
			return err
		}
		for _, tag := range tags {
			td := struct {
				Site  config.Site
				Tag   string
				Pages []PageView
				Tags  []string
				Nav   []PageView
			}{site, tag, byTag[tag], tags, nav}
			if err := execTo(tplHTML, "tags", filepath.Join(tmp, "tags", tag+".html"), td); err != nil {
				return err
			}
		}
	}

	if err := execTo(tplHTML, "index", filepath.Join(tmp, "index.html"), data); err != nil {
		return err
	}

	feedData := struct {
		Site  config.Site
		Items []PageView
	}{site, published}
	if len(feedData.Items) > feedMaxItems {
		feedData.Items = feedData.Items[:feedMaxItems]
	}
	if err := execTo(tplXML, "feed.xml.tmpl", filepath.Join(tmp, "feed.xml"), feedData); err != nil {
		return err
	}

	if err := execTo(tplXML, "sitemap.xml.tmpl", filepath.Join(tmp, "sitemap.xml"), data); err != nil {
		return err
	}

	// The theme's static files (css, js, images) are copied to the
	// output root, and then the site's own static/ over them: a file the
	// site has (robots.txt, a favicon) wins.
	if err := copyDir(th.Static(), tmp); err != nil {
		return err
	}
	if err := copyDir(filepath.Join(contentDir, "static"), tmp); err != nil {
		return err
	}

	return swap(outDir, tmp)
}

// toView renders a page for the templates; its images get the sizes
// there are of them in contentDir (images.go).
func toView(p page.Page, contentDir string, site config.Site) PageView {
	return PageView{
		Frontmatter: p.Frontmatter,
		Slug:        p.Slug,
		Content:     template.HTML(renderPage(p.Body, contentDir, p.Slug, site.Images.Sizes)),
	}
}

// checkIDs refuses two live pages with one ID: an add-on keyed on it
// (comments, ...) would show one page's data on the other.
func checkIDs(pages []page.Page) error {
	owner := map[string]string{}
	for _, p := range pages {
		id := p.Frontmatter.ID
		if id == "" {
			continue
		}
		if other, ok := owner[id]; ok {
			return fmt.Errorf("build: pages/%s.md and pages/%s.md have the same id %s; give one of them a new id by hand", other, p.Slug, id)
		}
		owner[id] = p.Slug
	}
	return nil
}

func loadPages(contentDir string) ([]page.Page, error) {
	names, err := filepath.Glob(filepath.Join(contentDir, "pages", "*.md"))
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	var out []page.Page
	for _, f := range names {
		slug := strings.TrimSuffix(filepath.Base(f), ".md")
		if !page.ValidSlug(slug) {
			return nil, fmt.Errorf("build: invalid slug in filename %q", f)
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			return nil, fmt.Errorf("build: %w", err)
		}
		p, err := page.Parse(slug, raw)
		if err != nil {
			return nil, fmt.Errorf("build: pages/%s.md: %w", slug, err)
		}
		out = append(out, *p)
	}
	return out, nil
}

func renderMD(body string) string {
	var buf bytes.Buffer
	if err := md.Convert([]byte(body), &buf); err != nil {
		// Conversion with the default renderer only fails on internal bugs;
		// fail loud rather than emit a half-rendered page.
		panic(fmt.Sprintf("build: markdown convert: %v", err))
	}
	return buf.String()
}

func fmtDate(t time.Time) string { return t.Format("2006-01-02") }

func fmtRFC822(t time.Time) string {
	return t.UTC().Format("Mon, 02 Jan 2006 15:04:05 GMT")
}

func xmlEsc(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// cdata wraps content in an XML CDATA section, escaping any embedded terminator.
func cdata(v any) string {
	s := fmt.Sprint(v)
	return "<![CDATA[" + strings.ReplaceAll(s, "]]>", "]]]]><![CDATA[>") + "]]>"
}

func loadHTMLTemplates(dir string) (*template.Template, error) {
	t := template.New("").Funcs(template.FuncMap{"date": fmtDate})
	pat := filepath.Join(dir, "*.html")
	matches, err := filepath.Glob(pat)
	if err != nil {
		return nil, err
	}
	if len(matches) == 0 {
		return nil, fmt.Errorf("build: no page templates in %s", filepath.Dir(pat))
	}
	for _, f := range matches {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, fmt.Errorf("build: %w", err)
		}
		name := strings.TrimSuffix(filepath.Base(f), ".html")
		if _, err := t.New(name).Parse(string(b)); err != nil {
			return nil, fmt.Errorf("build: template %s: %w", name, err)
		}
	}
	return t, nil
}

func loadXMLTemplates(dir string) (*texttmpl.Template, error) {
	t := texttmpl.New("").Funcs(texttmpl.FuncMap{
		"date":   fmtDate,
		"rfc822": fmtRFC822,
		"esc":    xmlEsc,
		"cdata":  cdata,
	})
	for _, name := range []string{"feed.xml.tmpl", "sitemap.xml.tmpl"} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, fmt.Errorf("build: %w", err)
		}
		if _, err := t.New(name).Parse(string(b)); err != nil {
			return nil, fmt.Errorf("build: template %s: %w", name, err)
		}
	}
	return t, nil
}

func execTo(t tmplExec, name, path string, data any) error {
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, name, data); err != nil {
		return fmt.Errorf("build: execute %s: %w", name, err)
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

// copyAssetDir copies the files of a page's assets directory that the
// page actually refers to.
//
// The assets of a page are shared with its draft: a file uploaded while
// the page is being written lives in the same directory.  Copying the
// whole directory would put a draft's uploads on the published site, so
// only what the published page refers to is copied.
func copyAssetDir(contentDir, tmp, slug string, content template.HTML) error {
	src := filepath.Join(contentDir, "assets", slug)
	st, err := os.Stat(src)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !st.IsDir() {
		return nil
	}
	ref := regexp.MustCompile(`/assets/` + regexp.QuoteMeta(slug) + `/([A-Za-z0-9._-]+)`)
	seen := map[string]bool{}
	for _, m := range ref.FindAllStringSubmatch(string(content), -1) {
		name := m[1]
		if seen[name] {
			continue
		}
		seen[name] = true
		from := filepath.Join(src, name)
		if _, err := os.Stat(from); err != nil {
			// A reference to a file that is not there: the site shows a
			// broken image, as it would have without the draft.
			continue
		}
		to := filepath.Join(tmp, "assets", slug, name)
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		if err := copyFile(from, to); err != nil {
			return err
		}
	}
	return nil
}

// copyDir copies a directory tree recursively. A missing source is a no-op.
func copyDir(src, dst string) error {
	st, err := os.Stat(src)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !st.IsDir() {
		return copyFile(src, dst)
	}
	return filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		// A .gitkeep only keeps an empty directory in git; the site
		// has no use for it.  Other dot files (.well-known/) are copied.
		if info.Name() == ".gitkeep" {
			return nil
		}
		return copyFile(p, target)
	})
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// checkOutDir refuses an output directory that the build would destroy
// something by replacing.  The build swaps the whole directory out and
// deletes the old one, so the target must not be the content repository,
// must not hold it, and must not be a git repository of its own.
//
// The builder checks this itself rather than trusting its caller: a
// wrong path in a configuration file once made it delete the content
// repository on publish.
func checkOutDir(contentDir, outDir string) error {
	content, err := realPath(contentDir)
	if err != nil {
		return fmt.Errorf("build: content dir: %w", err)
	}
	out, err := realPath(outDir)
	if err != nil {
		return fmt.Errorf("build: output dir: %w", err)
	}
	if rel, err := filepath.Rel(out, content); err == nil &&
		(rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))) {
		return fmt.Errorf("build: output dir %s would replace the content repository %s; set out or output_dir to a directory of its own", outDir, contentDir)
	}
	if _, err := os.Lstat(filepath.Join(out, ".git")); err == nil {
		return fmt.Errorf("build: output dir %s is a git repository; refusing to replace it", outDir)
	}
	return nil
}

// realPath is the absolute path with symbolic links resolved, as far as
// the path exists: an output directory that is not there yet is fine.
func realPath(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	existing, rest := abs, ""
	for {
		if r, err := filepath.EvalSymlinks(existing); err == nil {
			return filepath.Join(r, rest), nil
		}
		parent := filepath.Dir(existing)
		if parent == existing {
			return abs, nil
		}
		rest = filepath.Join(filepath.Base(existing), rest)
		existing = parent
	}
}

// swap renames tmp over out atomically (same filesystem assumed), keeping the
// old tree only long enough to clean up.
func swap(out, tmp string) error {
	old := out + ".old"
	_ = os.RemoveAll(old)
	if _, err := os.Stat(out); err == nil {
		if err := os.Rename(out, old); err != nil {
			return fmt.Errorf("build: swap aside: %w", err)
		}
	}
	if err := os.Rename(tmp, out); err != nil {
		_ = os.Rename(old, out) // best-effort restore
		return fmt.Errorf("build: swap in: %w", err)
	}
	return os.RemoveAll(old)
}
