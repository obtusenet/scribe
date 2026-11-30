// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package build

import (
	"fmt"
	"html"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/util"
)

// A video is written as an image whose address is a video of a provider
// scribe knows: ![A walk along the quay](https://youtu.be/…).  The alt
// text is its title.  Alone in its paragraph it becomes a figure that
// is a plain link, with the player's address beside it for the theme's
// script; in a sentence it is a link (scribe-content(5)).
//
// The address is parsed, the ID checked strictly, and every address the
// page gets is built here from the ID: nothing the writer typed reaches
// the page but the ID and a start time in seconds.

type video struct {
	Provider string // "youtube" or "vimeo"
	ID       string
	Hash     string // a Vimeo unlisted video's hash, else empty
	Start    int    // seconds, 0 for the start
}

var (
	youtubeID = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	vimeoID   = regexp.MustCompile(`^[0-9]{1,12}$`)
	vimeoHash = regexp.MustCompile(`^[0-9a-f]{6,20}$`)
	// 90, 90s, 1m30s, 1h2m3s
	startTime = regexp.MustCompile(`^(?:(\d+)h)?(?:(\d+)m)?(?:(\d+)s?)?$`)
)

// parseVideo is the video an address names, and whether it names one.
func parseVideo(raw string) (video, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil {
		return video{}, false
	}
	host := strings.ToLower(u.Hostname())
	host = strings.TrimPrefix(strings.TrimPrefix(host, "www."), "m.")
	parts := strings.Split(strings.Trim(u.EscapedPath(), "/"), "/")
	q := u.Query()
	var v video
	switch host {
	case "youtu.be":
		v = video{Provider: "youtube", ID: parts[0]}
	case "youtube.com", "music.youtube.com":
		switch {
		case len(parts) == 1 && parts[0] == "watch":
			v = video{Provider: "youtube", ID: q.Get("v")}
		case len(parts) == 2 && (parts[0] == "shorts" || parts[0] == "embed" || parts[0] == "live"):
			v = video{Provider: "youtube", ID: parts[1]}
		}
	case "youtube-nocookie.com":
		if len(parts) == 2 && parts[0] == "embed" {
			v = video{Provider: "youtube", ID: parts[1]}
		}
	case "vimeo.com":
		if len(parts) >= 1 && len(parts) <= 2 {
			v = video{Provider: "vimeo", ID: parts[0]}
			if len(parts) == 2 {
				v.Hash = parts[1]
			}
		}
	case "player.vimeo.com":
		if len(parts) == 2 && parts[0] == "video" {
			v = video{Provider: "vimeo", ID: parts[1], Hash: q.Get("h")}
		}
	}
	switch v.Provider {
	case "youtube":
		if !youtubeID.MatchString(v.ID) {
			return video{}, false
		}
		t := q.Get("t")
		if t == "" {
			t = q.Get("start")
		}
		v.Start = seconds(t)
	case "vimeo":
		if !vimeoID.MatchString(v.ID) || (v.Hash != "" && !vimeoHash.MatchString(v.Hash)) {
			return video{}, false
		}
		v.Start = seconds(strings.TrimPrefix(u.Fragment, "t="))
	default:
		return video{}, false
	}
	return v, true
}

// seconds reads a start time (90, 90s, 1m30s, 1h2m3s); 0 for none or a
// time it cannot read.
func seconds(t string) int {
	m := startTime.FindStringSubmatch(strings.ToLower(strings.TrimSpace(t)))
	if t == "" || m == nil {
		return 0
	}
	n := 0
	for i, unit := range []int{3600, 60, 1} {
		if m[i+1] != "" {
			v, err := strconv.Atoi(m[i+1])
			if err != nil || v > 1_000_000 {
				return 0
			}
			n += v * unit
		}
	}
	return n
}

// providerName is how a provider is named to a reader.
func providerName(p string) string {
	switch p {
	case "youtube":
		return "YouTube"
	case "vimeo":
		return "Vimeo"
	}
	return p
}

// embedURL is the player's address: YouTube without its cookies, Vimeo
// asked not to track.
func (v video) embedURL() string {
	switch v.Provider {
	case "youtube":
		u := "https://www.youtube-nocookie.com/embed/" + v.ID
		if v.Start > 0 {
			u += "?start=" + strconv.Itoa(v.Start)
		}
		return u
	case "vimeo":
		u := "https://player.vimeo.com/video/" + v.ID + "?dnt=1"
		if v.Hash != "" {
			u += "&h=" + v.Hash
		}
		if v.Start > 0 {
			u += "#t=" + strconv.Itoa(v.Start) + "s"
		}
		return u
	}
	return ""
}

// watchURL is the video's own page at the provider.
func (v video) watchURL() string {
	switch v.Provider {
	case "youtube":
		u := "https://www.youtube.com/watch?v=" + v.ID
		if v.Start > 0 {
			u += "&t=" + strconv.Itoa(v.Start) + "s"
		}
		return u
	case "vimeo":
		u := "https://vimeo.com/" + v.ID
		if v.Hash != "" {
			u += "/" + v.Hash
		}
		if v.Start > 0 {
			u += "#t=" + strconv.Itoa(v.Start) + "s"
		}
		return u
	}
	return ""
}

// videoNode is a video alone in its paragraph, in place of it.
type videoNode struct {
	ast.BaseBlock
	v     video
	title string
}

var kindVideo = ast.NewNodeKind("Video")

func (n *videoNode) Kind() ast.NodeKind { return kindVideo }

func (n *videoNode) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{"Provider": n.v.Provider, "ID": n.v.ID}, nil)
}

// videoRenderer writes a videoNode: a figure that is a link to the
// video, with the player's address for the theme's script.
type videoRenderer struct{}

func (videoRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(kindVideo, func(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		n := node.(*videoNode)
		title := n.title
		if title == "" {
			title = "Video on " + providerName(n.v.Provider)
		}
		fmt.Fprintf(w, "<figure class=\"video\" data-video=\"%s\" data-video-embed=\"%s\">\n<a href=\"%s\">%s</a>\n</figure>\n",
			n.v.Provider, html.EscapeString(n.v.embedURL()), html.EscapeString(n.v.watchURL()), html.EscapeString(title))
		return ast.WalkSkipChildren, nil
	})
}

var videoNodeRenderer = util.Prioritized(videoRenderer{}, 500)

// videos turns the images of doc that are videos of an allowed provider
// into videos: a figure when alone in a paragraph, a link otherwise.
func videos(doc ast.Node, src []byte, allowed []string) {
	type found struct {
		img *ast.Image
		v   video
	}
	var all []found
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if img, ok := n.(*ast.Image); ok && entering {
			if v, ok := parseVideo(destination(img.Destination)); ok && slices.Contains(allowed, v.Provider) {
				all = append(all, found{img, v})
			}
		}
		return ast.WalkContinue, nil
	})
	for _, f := range all {
		title := strings.TrimSpace(plainText(f.img, src))
		p := f.img.Parent()
		if p != nil && p.Kind() == ast.KindParagraph && p.ChildCount() == 1 && p.Parent() != nil {
			p.Parent().ReplaceChild(p.Parent(), p, &videoNode{v: f.v, title: title})
			continue
		}
		// In a sentence: a link to the video, with the alt text as its
		// text.
		link := ast.NewLink()
		link.Destination = []byte(f.v.watchURL())
		for c := f.img.FirstChild(); c != nil; {
			next := c.NextSibling()
			link.AppendChild(link, c)
			c = next
		}
		if link.ChildCount() == 0 {
			link.AppendChild(link, ast.NewString([]byte("Video on "+providerName(f.v.Provider))))
		}
		p.ReplaceChild(p, f.img, link)
	}
}

// destination is an address as the Markdown means it: goldmark keeps a
// destination as written, backslash escapes and entities included
// (the editor writes "&" as "\&"), and resolves them only when it writes
// the HTML.
func destination(d []byte) string {
	d = util.UnescapePunctuations(d)
	d = util.ResolveNumericReferences(d)
	d = util.ResolveEntityNames(d)
	return string(d)
}

// plainText is the text of a node's inline children, as an alt
// attribute would have it.
func plainText(n ast.Node, src []byte) string {
	var b strings.Builder
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch t := c.(type) {
		case *ast.Text:
			b.Write(t.Segment.Value(src))
			if t.SoftLineBreak() || t.HardLineBreak() {
				b.WriteByte(' ')
			}
		case *ast.String:
			b.Write(t.Value)
		}
		return ast.WalkContinue, nil
	})
	return b.String()
}
