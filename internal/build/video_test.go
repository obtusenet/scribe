// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package build

import (
	"strings"
	"testing"
)

func TestParseVideo(t *testing.T) {
	yt := "dQw4w9WgXcQ"
	for _, c := range []struct {
		in           string
		embed, watch string
	}{
		{"https://youtu.be/" + yt, "https://www.youtube-nocookie.com/embed/" + yt, "https://www.youtube.com/watch?v=" + yt},
		{"https://www.youtube.com/watch?v=" + yt + "&list=x", "https://www.youtube-nocookie.com/embed/" + yt, "https://www.youtube.com/watch?v=" + yt},
		{"https://m.youtube.com/watch?v=" + yt + "&t=1m30s", "https://www.youtube-nocookie.com/embed/" + yt + "?start=90", "https://www.youtube.com/watch?v=" + yt + "&t=90s"},
		{"https://youtu.be/" + yt + "?t=42", "https://www.youtube-nocookie.com/embed/" + yt + "?start=42", "https://www.youtube.com/watch?v=" + yt + "&t=42s"},
		{"https://www.youtube.com/shorts/" + yt, "https://www.youtube-nocookie.com/embed/" + yt, "https://www.youtube.com/watch?v=" + yt},
		{"https://www.youtube-nocookie.com/embed/" + yt + "?start=5", "https://www.youtube-nocookie.com/embed/" + yt + "?start=5", "https://www.youtube.com/watch?v=" + yt + "&t=5s"},
		{"https://vimeo.com/76979871", "https://player.vimeo.com/video/76979871?dnt=1", "https://vimeo.com/76979871"},
		{"https://vimeo.com/76979871/abc123def0#t=1m", "https://player.vimeo.com/video/76979871?dnt=1&h=abc123def0#t=60s", "https://vimeo.com/76979871/abc123def0#t=60s"},
		{"https://player.vimeo.com/video/76979871?h=abc123def0", "https://player.vimeo.com/video/76979871?dnt=1&h=abc123def0", "https://vimeo.com/76979871/abc123def0"},
	} {
		v, ok := parseVideo(c.in)
		if !ok {
			t.Errorf("%s: not a video", c.in)
			continue
		}
		if v.embedURL() != c.embed || v.watchURL() != c.watch {
			t.Errorf("%s:\n embed %s, want %s\n watch %s, want %s", c.in, v.embedURL(), c.embed, v.watchURL(), c.watch)
		}
	}
	for _, in := range []string{
		"/assets/p/cat.png",
		"https://example.com/watch?v=" + yt,
		"https://youtu.be/short",
		"https://youtu.be/" + yt + "x",
		"https://www.youtube.com/watch?v=" + yt[:10] + "\"",
		"https://www.youtube.com/channel/" + yt,
		"javascript:alert(1)//youtu.be/" + yt,
		"https://user@youtu.be/" + yt,
		"https://vimeo.com/channels/staff",
		"https://vimeo.com/123/NOT-HEX",
		"ftp://youtu.be/" + yt,
	} {
		if v, ok := parseVideo(in); ok {
			t.Errorf("%s: read as %+v", in, v)
		}
	}
}

func TestVideoIsWrittenAsAFigureOrALink(t *testing.T) {
	all := []string{"youtube", "vimeo"}
	render := func(body string, allowed []string) string {
		return renderIn(body, t.TempDir(), "p", "", allowed, nil)
	}

	got := render("Before.\n\n![A walk & \"the\" quay](https://youtu.be/dQw4w9WgXcQ?t=30)\n\nAfter.\n", all)
	want := `<figure class="video" data-video="youtube" data-video-embed="https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ?start=30">` + "\n" +
		`<a href="https://www.youtube.com/watch?v=dQw4w9WgXcQ&amp;t=30s">A walk &amp; &#34;the&#34; quay</a>` + "\n</figure>\n"
	if !strings.Contains(got, want) || !strings.Contains(got, "<p>Before.</p>") || !strings.Contains(got, "<p>After.</p>") {
		t.Errorf("alone in its paragraph:\n%s\nwant it to contain\n%s", got, want)
	}
	if strings.Contains(got, "<img") || strings.Contains(got, "<p><figure") {
		t.Errorf("an img, or a figure in a p:\n%s", got)
	}

	got = render("Watch ![the *quay*](https://vimeo.com/76979871) now.\n", all)
	if !strings.Contains(got, `<p>Watch <a href="https://vimeo.com/76979871">the <em>quay</em></a> now.</p>`) {
		t.Errorf("in a sentence:\n%s", got)
	}

	// The editor writes "&" in an address as "\&"; an entity is the
	// same character.
	for _, body := range []string{"![q](https://www.youtube.com/watch?v=dQw4w9WgXcQ\\&t=65)\n", "![q](https://www.youtube.com/watch?v=dQw4w9WgXcQ&amp;t=65)\n"} {
		if got := render(body, all); !strings.Contains(got, `data-video-embed="https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ?start=65"`) {
			t.Errorf("%q:\n%s", body, got)
		}
	}

	got = render("![](https://youtu.be/dQw4w9WgXcQ)\n", all)
	if !strings.Contains(got, `>Video on YouTube</a>`) {
		t.Errorf("no title:\n%s", got)
	}

	// A provider the site does not allow: the image is left as it is.
	got = render("![x](https://vimeo.com/76979871)\n", []string{"youtube"})
	if !strings.Contains(got, `<img src="https://vimeo.com/76979871" alt="x">`) {
		t.Errorf("a provider not allowed:\n%s", got)
	}
	// Not a video: an image.
	got = render("![x](https://example.com/a.png)\n", all)
	if !strings.Contains(got, `<img src="https://example.com/a.png"`) {
		t.Errorf("an ordinary image:\n%s", got)
	}
}
