// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package page

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

var slugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// idRe is a version 4 UUID in lowercase canonical form, the only form
// scribe writes.  Anything else is refused rather than normalised.
var idRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// ValidID says whether s is a page ID scribe would have written.
func ValidID(s string) bool { return idRe.MatchString(s) }

// NewID makes a page ID: a random (version 4) UUID.
func NewID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// crypto/rand does not fail on the systems scribe runs on;
		// an ID that is not random would be worse than stopping.
		panic("page: no randomness for an ID: " + err.Error())
	}
	b[6] = b[6]&0x0f | 0x40 // version 4
	b[8] = b[8]&0x3f | 0x80 // the RFC 9562 variant
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

// Frontmatter is the YAML header of a content file. Field order here is
// the canonical render order. Unknown keys are rejected on parse so
// hand-authored typos surface as errors instead of being silently dropped
// on the next save. JSON tags mirror the API payload shape.
type Frontmatter struct {
	Title     string    `yaml:"title" json:"title"`
	Published bool      `yaml:"published" json:"published"`
	Date      time.Time `yaml:"date" json:"date"`
	Updated   time.Time `yaml:"updated" json:"updated"`
	// ID is the page's stable identity, a version 4 UUID that scribe
	// gives a page once and never changes.  Add-ons
	// such as comments key on it: it survives renames, restores and
	// republishing.  Empty for a page that has not been given one yet.
	ID          string `yaml:"id,omitempty" json:"id,omitempty"`
	Description string `yaml:"description,omitempty" json:"description,omitempty"`
	Author      string `yaml:"author,omitempty" json:"author,omitempty"`
	Template    string `yaml:"template,omitempty" json:"template,omitempty"`
	// Access names the membership levels of site.yaml the page is for.
	// Absent is a public page.  Which names are levels is the site's
	// business (config.Site.CheckAccess); the page checks only their
	// shape, so a mistake never quietly makes a page public.
	Access []string `yaml:"access,omitempty" json:"access,omitempty"`
	Tags   []string `yaml:"tags,omitempty" json:"tags,omitempty"`
	// Flags mark a page for the theme: a template can ask whether a page
	// has one (scribe-themes(5)).  Unlike a tag, a flag makes no tag
	// page, link or feed category.  A tag written "#name" is a flag.
	Flags []string `yaml:"flags,omitempty" json:"flags,omitempty"`
	// Addons are the add-ons' blocks, by add-on name (scribe-addons(5),
	// FRONT MATTER): a key scribe does not know whose value is a
	// mapping.  Whether the site has the add-on, and whether it declares
	// the keys, is the site's business (addons.Set.CheckPage); the page
	// keeps the blocks, and writes them after its own keys.
	Addons map[string]map[string]any `yaml:"-" json:"addons,omitempty"`
}

// ownKeys are the front matter's keys, which no add-on block may take.
var ownKeys = map[string]bool{
	"title": true, "published": true, "date": true, "updated": true, "id": true,
	"description": true, "author": true, "template": true, "access": true,
	"tags": true, "flags": true,
}

// OwnKey reports whether name is one of the front matter's own keys.
func OwnKey(name string) bool { return ownKeys[name] }

// blockName is the shape of an add-on's name, and of its block's key.
var blockName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)

// CheckAccess checks the shape of a page's access: nil is a public page;
// an empty list, a name that cannot be a level, or a name given twice is
// an error.  An empty list is refused rather than read as public, since
// Render would drop it and the page would reach the public site.
func CheckAccess(names []string) error {
	if names == nil {
		return nil
	}
	if len(names) == 0 {
		return errors.New("access is empty: leave it out for a public page, or name a level")
	}
	seen := make(map[string]bool, len(names))
	for _, n := range names {
		if !ValidSlug(n) {
			return fmt.Errorf("access names %q, which cannot be a level: lowercase letters, digits and dashes", n)
		}
		if seen[n] {
			return fmt.Errorf("access names %q twice", n)
		}
		seen[n] = true
	}
	return nil
}

// Page is a parsed content file.
type Page struct {
	Slug        string
	Frontmatter Frontmatter
	Body        string // raw markdown, always ends with exactly one \n (or is empty)
	Etag        string // first 12 hex of sha256 over the raw file bytes
}

var (
	ErrNoFrontmatter = errors.New("page: missing opening --- line")
	ErrNoCloser      = errors.New("page: missing closing --- line")
)

// Parse reads a content file. CRLF input is normalized to LF. The body is
// preserved verbatim except for that normalization and exactly one leading
// blank line after the closing delimiter (added by Render).
func Parse(slug string, raw []byte) (*Page, error) {
	s := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if !strings.HasPrefix(s, "---\n") && s != "---" {
		return nil, ErrNoFrontmatter
	}
	lines := strings.Split(strings.TrimPrefix(s, "---\n"), "\n")
	closer := -1
	for i, l := range lines {
		if l == "---" {
			closer = i
			break
		}
	}
	if closer == -1 {
		return nil, ErrNoCloser
	}
	var fm Frontmatter
	own, blocks, err := splitBlocks(strings.Join(lines[:closer], "\n"))
	if err != nil {
		return nil, fmt.Errorf("page: front matter: %w", err)
	}
	if err := decodeStrict(own, &fm); err != nil {
		return nil, fmt.Errorf("page: front matter: %w", err)
	}
	fm.Addons = blocks
	if fm.ID != "" && !ValidID(fm.ID) {
		return nil, fmt.Errorf("page: front matter: id %q is not a page ID (a lowercase version 4 UUID); scribe writes it, it is not edited by hand", fm.ID)
	}
	if err := CheckAccess(fm.Access); err != nil {
		return nil, fmt.Errorf("page: front matter: %w", err)
	}
	if err := checkEntries(strings.Join(lines[:closer], "\n")); err != nil {
		return nil, fmt.Errorf("page: front matter: %w", err)
	}
	body := strings.Join(lines[closer+1:], "\n")
	body = strings.TrimPrefix(body, "\n") // Render adds exactly one
	fm.Tags, fm.Flags = SplitFlags(fm.Tags, fm.Flags)
	return &Page{Slug: slug, Frontmatter: fm, Body: body, Etag: Etag(raw)}, nil
}

// Render assembles a canonical content file: normalized front matter block
// plus the body verbatim, ending with exactly one trailing newline.
func Render(fm Frontmatter, body string) ([]byte, error) {
	fm.Tags, fm.Flags = SplitFlags(fm.Tags, fm.Flags)
	b := strings.TrimRight(body, "\n")
	if b != "" {
		b += "\n"
	}
	y, err := yaml.Marshal(fm)
	if err != nil {
		return nil, fmt.Errorf("page: front matter: %w", err)
	}
	var sb strings.Builder
	sb.WriteString("---\n")
	sb.Write(y)
	if len(fm.Addons) > 0 {
		// After scribe's own keys, by add-on name (a map marshals
		// sorted).
		for name := range fm.Addons {
			if ownKeys[name] || !blockName.MatchString(name) {
				return nil, fmt.Errorf("page: front matter: %q cannot be an add-on's block", name)
			}
		}
		a, err := yaml.Marshal(fm.Addons)
		if err != nil {
			return nil, fmt.Errorf("page: front matter: %w", err)
		}
		sb.Write(a)
	}
	sb.WriteString("---\n\n")
	sb.WriteString(b)
	return []byte(sb.String()), nil
}

// splitBlocks takes the add-ons' blocks out of the front matter: a key
// that is not scribe's, has an add-on's name, and holds a mapping.  It
// answers the rest, for decodeStrict, which still refuses any other
// unknown key (a misspelt "acess: [basic]" is a list, not a block), and
// the blocks.
func splitBlocks(data string) (string, map[string]map[string]any, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(data), &doc); err != nil || len(doc.Content) == 0 {
		return data, nil, nil // decodeStrict says what is wrong
	}
	m := doc.Content[0]
	if m.Kind != yaml.MappingNode {
		return data, nil, nil
	}
	var blocks map[string]map[string]any
	kept := m.Content[:0:0]
	for i := 0; i+1 < len(m.Content); i += 2 {
		k, v := m.Content[i], m.Content[i+1]
		if ownKeys[k.Value] || !blockName.MatchString(k.Value) || v.Kind != yaml.MappingNode {
			kept = append(kept, k, v)
			continue
		}
		var b map[string]any
		if err := v.Decode(&b); err != nil {
			return "", nil, fmt.Errorf("%s: %w", k.Value, err)
		}
		if blocks == nil {
			blocks = map[string]map[string]any{}
		}
		if b == nil {
			b = map[string]any{}
		}
		blocks[k.Value] = b
	}
	if blocks == nil {
		return data, nil, nil
	}
	m.Content = kept
	out, err := yaml.Marshal(&doc)
	if err != nil {
		return "", nil, err
	}
	if len(kept) == 0 {
		out = nil
	}
	return string(out), blocks, nil
}

// decodeStrict unmarshals YAML, rejecting unknown keys. An empty document
// (zero front matter lines) decodes to the zero value.
func decodeStrict(data string, v any) error {
	dec := yaml.NewDecoder(strings.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(v); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

// ValidSlug enforces the immutable-slug rule: ^[a-z0-9][a-z0-9-]{0,63}$.
func ValidSlug(s string) bool {
	return slugRe.MatchString(s)
}

// NormalizeTags canonicalizes a tag list: lowercased, dash-separated and
// de-duplicated, so "Web Dev" and "web-dev" are the same tag. Characters
// that cannot appear in a tag are dropped rather than rejected — a tag
// must never be able to break a page. Tags that normalize to nothing are
// removed. The result always satisfies ValidSlug.
func NormalizeTags(tags []string) []string {
	out := make([]string, 0, len(tags))
	seen := make(map[string]bool, len(tags))
	for _, t := range tags {
		n := normalizeTag(t)
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// checkEntries refuses an empty entry in tags or flags.  It is almost
// always a flag written by hand as "- #name": in YAML a "#" after a space
// starts a comment, so the entry is null, and decoding drops it, so the
// flag would be lost without a word.  data is the front matter.
func checkEntries(data string) error {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(data), &doc); err != nil || len(doc.Content) == 0 {
		return nil // decodeStrict has already said what is wrong
	}
	m := doc.Content[0]
	if m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		key, val := m.Content[i].Value, m.Content[i+1]
		if (key != "tags" && key != "flags") || val.Kind != yaml.SequenceNode {
			continue
		}
		for _, e := range val.Content {
			if e.Tag == "!!null" || (e.Kind == yaml.ScalarNode && strings.TrimSpace(e.Value) == "") {
				return fmt.Errorf(`%s has an empty entry (line %d of the file): a "#" after a space starts a YAML comment, so write a flag in flags: (flags: [featured]) or quoted ("#featured")`, key, e.Line+1)
			}
		}
	}
	return nil
}

// SplitFlags takes the flags out of a tag list: a tag that starts with
// "#" is a flag, which is how the editor's Tags field and a hand-written
// "#name" give one.  It answers the tags and the flags, each normalized
// like tags (NormalizeTags), the flags given first.
func SplitFlags(tags, flags []string) ([]string, []string) {
	var plain []string
	all := append([]string(nil), flags...)
	for _, t := range tags {
		if s := strings.TrimSpace(t); strings.HasPrefix(s, "#") {
			all = append(all, strings.TrimPrefix(s, "#"))
		} else {
			plain = append(plain, t)
		}
	}
	return NormalizeTags(plain), NormalizeTags(all)
}

// NormalizeFlag is a flag as it is kept: the form NormalizeTags gives,
// without a leading "#".  A template's question about a flag goes
// through it, so "Featured" and "#featured" ask for "featured".
func NormalizeFlag(f string) string {
	return normalizeTag(strings.TrimPrefix(strings.TrimSpace(f), "#"))
}

func normalizeTag(t string) string {
	var b strings.Builder
	prevDash := true
	for _, r := range strings.ToLower(strings.TrimSpace(t)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			prevDash = false
		default:
			if !prevDash {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 64 {
		out = strings.Trim(out[:64], "-")
	}
	return out
}

// Etag computes the content hash used for If-Match concurrency checks.
func Etag(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:6])
}
