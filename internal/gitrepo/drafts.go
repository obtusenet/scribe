// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package gitrepo

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/obtusenet/scribe/internal/addons"
	"github.com/obtusenet/scribe/internal/config"
	"github.com/obtusenet/scribe/internal/page"
)

// The draft store.
//
// A page has two possible homes:
//
//	pages/<slug>.md    the live version — what the builder reads
//	drafts/<slug>.md   the working copy — what the editor writes
//
// A page in drafts/ only is a draft; one in pages/ only is published; one
// in both has changes that are not published yet.  The editor always
// works on the working copy, so a published page keeps serving its old
// version until it is published again, and the builder — which reads
// pages/ and nothing else — can never publish a draft by accident.
//
// The assets are shared: they live in assets/<slug>/ whichever version of
// the page refers to them.  Uploads are named with a hash, so a
// replacement never overwrites the file a published page is using.

// State is where a page's content lives.
type State string

const (
	// StateDraft is a page that has never been published.
	StateDraft State = "draft"
	// StatePublished is a live page with nothing waiting.
	StatePublished State = "published"
	// StateModified is a live page with changes that are not published.
	StateModified State = "modified"
)

// draftPath is where the working copy of a page lives.
func (r *Repo) draftPath(slug string) string {
	return filepath.Join(r.dir, "drafts", slug+".md")
}

// State reports where a page's content lives.  It is empty for a page
// that does not exist.
func (r *Repo) State(slug string) State {
	if !page.ValidSlug(slug) {
		return ""
	}
	live, liveErr := os.ReadFile(r.pagePath(slug))
	draft, draftErr := os.ReadFile(r.draftPath(slug))
	switch {
	case liveErr == nil && draftErr == nil:
		if bytes.Equal(live, draft) {
			return StatePublished
		}
		return StateModified
	case liveErr == nil:
		return StatePublished
	case draftErr == nil:
		return StateDraft
	}
	return ""
}

// List returns the slugs of every page, live or draft, in lexical order.
func (r *Repo) listAll() ([]string, error) {
	seen := map[string]bool{}
	var slugs []string
	for _, dir := range []string{"pages", "drafts"} {
		names, err := filepath.Glob(filepath.Join(r.dir, dir, "*.md"))
		if err != nil {
			return nil, err
		}
		for _, f := range names {
			slug := strings.TrimSuffix(filepath.Base(f), ".md")
			if page.ValidSlug(slug) && !seen[slug] {
				seen[slug] = true
				slugs = append(slugs, slug)
			}
		}
	}
	return slugs, nil
}

// ReadWorking returns the working copy of a page: the draft if there is
// one, otherwise the live file (fs.ErrNotExist passthrough for 404).
func (r *Repo) ReadWorking(slug string) ([]byte, error) {
	if !page.ValidSlug(slug) {
		return nil, fmt.Errorf("gitrepo: invalid slug %q", slug)
	}
	if data, err := os.ReadFile(r.draftPath(slug)); err == nil {
		return data, nil
	}
	return os.ReadFile(r.pagePath(slug))
}

// ReadLive returns the live file of a page.
func (r *Repo) ReadLive(slug string) ([]byte, error) {
	if !page.ValidSlug(slug) {
		return nil, fmt.Errorf("gitrepo: invalid slug %q", slug)
	}
	return os.ReadFile(r.pagePath(slug))
}

// Etag returns a tag over the live file and the draft, so that a change
// to either is noticed by a client that holds the old one.
func (r *Repo) Etag(slug string) (string, error) {
	if !page.ValidSlug(slug) {
		return "", fmt.Errorf("gitrepo: invalid slug %q", slug)
	}
	h := sha256.New()
	live, _ := os.ReadFile(r.pagePath(slug))
	draft, _ := os.ReadFile(r.draftPath(slug))
	h.Write(live)
	h.Write([]byte{0})
	h.Write(draft)
	return hex.EncodeToString(h.Sum(nil))[:12], nil
}

// WriteDraft stores the working copy of a page, without committing it.
// An autosave writes the file and leaves the commit for a deliberate
// save, so that typing does not fill the history with commits.
//
// If the draft ends up identical to the live file there is nothing
// pending, and the draft is removed: the page is published, not modified.
func (r *Repo) WriteDraft(slug string, data []byte) error {
	if !page.ValidSlug(slug) {
		return fmt.Errorf("gitrepo: invalid slug %q", slug)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.writeDraft(slug, data)
}

// ErrStale is returned when a write names an etag that is no longer the
// page's: somebody else changed it in the meantime.
var ErrStale = errors.New("gitrepo: the page changed since it was read")

// WriteDraftIf is WriteDraft, made only if the page's etag is still
// etag.  The check and the write are made under the one lock, so two
// writers holding the same etag cannot both pass the check.
func (r *Repo) WriteDraftIf(slug, etag string, data []byte) error {
	if !page.ValidSlug(slug) {
		return fmt.Errorf("gitrepo: invalid slug %q", slug)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if cur, _ := r.Etag(slug); cur != etag {
		return ErrStale
	}
	return r.writeDraft(slug, data)
}

// writeDraft is WriteDraft with the lock held.
func (r *Repo) writeDraft(slug string, data []byte) error {
	if live, err := os.ReadFile(r.pagePath(slug)); err == nil && bytes.Equal(live, data) {
		// Nothing pending: drop the draft so the page reads as published.
		if err := os.Remove(r.draftPath(slug)); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Join(r.dir, "drafts"), 0o755); err != nil {
		return err
	}
	return writeFileAtomic(r.draftPath(slug), data)
}

// Commit records the working copy of a page, so that the history holds
// the drafts as well as the published versions.
func (r *Repo) Commit(slug, action, user string) error {
	if !page.ValidSlug(slug) {
		return fmt.Errorf("gitrepo: invalid slug %q", slug)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	paths := []string{}
	if _, err := os.Stat(r.draftPath(slug)); err == nil {
		paths = append(paths, "drafts/"+slug+".md")
	}
	if _, err := os.Stat(r.pagePath(slug)); err == nil {
		paths = append(paths, "pages/"+slug+".md")
	}
	if len(paths) == 0 {
		return nil
	}
	return r.commitPaths(user, commitMsg(slug, action, user), paths...)
}

// Publish promotes the working copy of a page to the live version: the
// draft becomes the live file, the draft is removed, and the published
// tag moves to the commit that holds it.  A page that has no draft keeps
// the live file it has, and is only rebuilt and tagged.
func (r *Repo) Publish(slug, user string) error {
	if !page.ValidSlug(slug) {
		return fmt.Errorf("gitrepo: invalid slug %q", slug)
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	draft, err := os.ReadFile(r.draftPath(slug))
	if err == nil {
		// The live version is the draft, with the published flag set.
		p, perr := page.Parse(slug, draft)
		if perr != nil {
			return perr
		}
		p.Frontmatter.Published = true
		// A page goes live with an ID: the one it has, the live
		// file's, or a new one.
		if p.Frontmatter.ID == "" {
			p.Frontmatter.ID = r.liveID(slug)
		}
		if p.Frontmatter.ID == "" {
			p.Frontmatter.ID = page.NewID()
		}
		data, rerr := page.Render(p.Frontmatter, p.Body)
		if rerr != nil {
			return rerr
		}
		if err := writeFileAtomic(r.pagePath(slug), data); err != nil {
			return err
		}
		if err := os.Remove(r.draftPath(slug)); err != nil && !os.IsNotExist(err) {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	} else {
		// No draft: the live file is what gets published, so make sure
		// the flag says so.
		live, lerr := os.ReadFile(r.pagePath(slug))
		if lerr != nil {
			return lerr
		}
		p, perr := page.Parse(slug, live)
		if perr != nil {
			return perr
		}
		if !p.Frontmatter.Published || p.Frontmatter.ID == "" {
			p.Frontmatter.Published = true
			if p.Frontmatter.ID == "" {
				p.Frontmatter.ID = page.NewID()
			}
			data, rerr := page.Render(p.Frontmatter, p.Body)
			if rerr != nil {
				return rerr
			}
			if err := writeFileAtomic(r.pagePath(slug), data); err != nil {
				return err
			}
		}
	}

	if _, err := r.git("add", "--", "pages/"+slug+".md"); err != nil {
		return err
	}
	if _, err := r.git("rm", "-q", "--cached", "--ignore-unmatch", "--", "drafts/"+slug+".md"); err != nil {
		return err
	}
	if err := r.commit(user, commitMsg(slug, "publish", user),
		"pages/"+slug+".md", "drafts/"+slug+".md"); err != nil {
		return err
	}
	return r.tagPublished(slug)
}

// liveID is the ID in the live file of a page, or "".
func (r *Repo) liveID(slug string) string {
	raw, err := os.ReadFile(r.pagePath(slug))
	if err != nil {
		return ""
	}
	p, err := page.Parse(slug, raw)
	if err != nil {
		return ""
	}
	return p.Frontmatter.ID
}

// Unpublish takes a page off the site.  The working copy is kept, so the
// work is not lost, and the published tag is dropped.
func (r *Repo) Unpublish(slug, user string) error {
	if !page.ValidSlug(slug) {
		return fmt.Errorf("gitrepo: invalid slug %q", slug)
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, err := os.Stat(r.pagePath(slug)); err != nil {
		if os.IsNotExist(err) {
			return err
		}
		return err
	}
	// The page comes off the site, but the work is not lost: what was
	// live becomes the working copy, unless there is one already.
	_, draftStatErr := os.Stat(r.draftPath(slug))
	live, liveErr := os.ReadFile(r.pagePath(slug))
	if os.IsNotExist(draftStatErr) && liveErr == nil {
		if err := writeFileAtomic(r.draftPath(slug), live); err != nil {
			return err
		}
	}
	if _, err := r.git("rm", "-r", "-q", "--ignore-unmatch", "--", "pages/"+slug+".md"); err != nil {
		return err
	}
	if err := os.Remove(r.pagePath(slug)); err != nil && !os.IsNotExist(err) {
		return err
	}
	// The working copy says that the page is not published.
	if draft, err := os.ReadFile(r.draftPath(slug)); err == nil {
		p, perr := page.Parse(slug, draft)
		if perr == nil && p.Frontmatter.Published {
			p.Frontmatter.Published = false
			if data, rerr := page.Render(p.Frontmatter, p.Body); rerr == nil {
				if werr := writeFileAtomic(r.draftPath(slug), data); werr != nil {
					return werr
				}
				if _, err := r.git("add", "--", "drafts/"+slug+".md"); err != nil {
					return err
				}
			}
		}
	}
	if err := r.commit(user, commitMsg(slug, "unpublish", user),
		"pages/"+slug+".md", "drafts/"+slug+".md"); err != nil {
		return err
	}
	return r.untagPublished(slug)
}

// tagPublished records the commit at which a page was published, under
// the name published/<slug>.  The tag is a record of what was live and
// when; nothing is built from it.
func (r *Repo) tagPublished(slug string) error {
	hash, err := r.git("rev-parse", "HEAD")
	if err != nil {
		return err
	}
	_, err = r.git("tag", "-f", publishedTag(slug), strings.TrimSpace(hash))
	return err
}

// untagPublished drops the record of a page that is no longer published.
func (r *Repo) untagPublished(slug string) error {
	out, err := r.git("tag", "-d", publishedTag(slug))
	if err != nil && !strings.Contains(out, "not found") {
		return err
	}
	return nil
}

// PublishedTag returns the name of the tag that records the commit at
// which a page was published.
func PublishedTag(slug string) string {
	return publishedTag(slug)
}

func publishedTag(slug string) string {
	return "published/" + slug
}

// Delete removes a page: the working copy, the live version, the assets
// and the published tag.
func (r *Repo) Delete(slug, user string) error {
	if !page.ValidSlug(slug) {
		return fmt.Errorf("gitrepo: invalid slug %q", slug)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, err := os.Stat(r.pagePath(slug)); err != nil {
		if os.IsNotExist(err) {
			if _, derr := os.Stat(r.draftPath(slug)); derr != nil {
				return err
			}
		} else {
			return err
		}
	}
	if _, err := r.git("rm", "-r", "-q", "--ignore-unmatch", "--",
		"pages/"+slug+".md", "drafts/"+slug+".md", "assets/"+slug); err != nil {
		return err
	}
	for _, p := range []string{r.pagePath(slug), r.draftPath(slug)} {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	if err := os.RemoveAll(filepath.Join(r.dir, "assets", slug)); err != nil {
		return err
	}
	// A nav entry that names no page would stop the whole build.
	navChanged, err := config.RemoveNavSlug(r.dir, slug)
	if err != nil {
		return err
	}
	if navChanged {
		if _, err := r.git("add", "--", "site.yaml"); err != nil {
			return err
		}
	}
	if err := r.commit(user, commitMsg(slug, "delete", user),
		"pages/"+slug+".md", "drafts/"+slug+".md", "assets/"+slug, "site.yaml"); err != nil {
		return err
	}
	return r.untagPublished(slug)
}

// WriteAs writes the working copy of a page under a new slug.  When the
// slug changes, the live file, the working copy and the assets all move
// to the new slug in the same commit, and the published tag follows.
func (r *Repo) WriteAs(slug, newSlug string, data []byte, action, user string) error {
	if !page.ValidSlug(slug) {
		return fmt.Errorf("gitrepo: invalid slug %q", slug)
	}
	if !page.ValidSlug(newSlug) {
		return fmt.Errorf("gitrepo: invalid slug %q", newSlug)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.writeAs(slug, newSlug, data, action, user)
}

// WriteAsIf is WriteAs, made only if the page's etag is still etag; see
// WriteDraftIf.
func (r *Repo) WriteAsIf(slug, newSlug, etag string, data []byte, action, user string) error {
	if !page.ValidSlug(slug) {
		return fmt.Errorf("gitrepo: invalid slug %q", slug)
	}
	if !page.ValidSlug(newSlug) {
		return fmt.Errorf("gitrepo: invalid slug %q", newSlug)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if cur, _ := r.Etag(slug); cur != etag {
		return ErrStale
	}
	return r.writeAs(slug, newSlug, data, action, user)
}

// writeAs is WriteAs with the lock held.
func (r *Repo) writeAs(slug, newSlug string, data []byte, action, user string) error {
	// The add-ons' files a rename changed, which go in its commit.
	var addonFiles []string
	if newSlug != slug {
		for _, p := range []string{r.pagePath(newSlug), r.draftPath(newSlug)} {
			if _, err := os.Stat(p); err == nil {
				return ErrSlugTaken
			} else if !os.IsNotExist(err) {
				return err
			}
		}
		for _, mv := range [][2]string{
			{r.pagePath(slug), r.pagePath(newSlug)},
			{r.draftPath(slug), r.draftPath(newSlug)},
		} {
			if _, err := os.Stat(mv[0]); err == nil {
				if err := os.Rename(mv[0], mv[1]); err != nil {
					return err
				}
			}
		}
		// The live file is not the draft, so the API's rewrite of the
		// asset paths has not reached it: it is done here, so the
		// published page keeps its images once the assets have moved.
		// "/assets/<old>/" only ever refers to this page's assets.
		if live, err := os.ReadFile(r.pagePath(newSlug)); err == nil {
			moved := bytes.ReplaceAll(live, []byte("/assets/"+slug+"/"), []byte("/assets/"+newSlug+"/"))
			if !bytes.Equal(moved, live) {
				if err := writeFileAtomic(r.pagePath(newSlug), moved); err != nil {
					return err
				}
			}
		} else if !os.IsNotExist(err) {
			return err
		}
		oldAssets := filepath.Join(r.dir, "assets", slug)
		newAssets := filepath.Join(r.dir, "assets", newSlug)
		if _, err := os.Stat(oldAssets); err == nil {
			if err := os.Rename(oldAssets, newAssets); err != nil {
				return err
			}
		}
		if _, err := r.git("rm", "-r", "-q", "--cached", "--ignore-unmatch", "--",
			"pages/"+slug+".md", "drafts/"+slug+".md", "assets/"+slug); err != nil {
			return err
		}
		// site.yaml refers to pages by slug; a nav entry pointing at the
		// old slug would break the whole build.
		navChanged, err := config.RenameNavSlug(r.dir, slug, newSlug)
		if err != nil {
			return err
		}
		if navChanged {
			if _, err := r.git("add", "--", "site.yaml"); err != nil {
				return err
			}
		}
		// The pages add-ons supply are named by slug too; renamed, the
		// build would stop on a page that is not there.
		addonFiles, err = addons.RenamePageSlug(r.dir, slug, newSlug)
		if err != nil {
			return err
		}
		for _, f := range addonFiles {
			if _, err := r.git("add", "--", f); err != nil {
				return err
			}
		}
	}

	if err := os.MkdirAll(filepath.Join(r.dir, "drafts"), 0o755); err != nil {
		return err
	}
	if err := writeFileAtomic(r.draftPath(newSlug), data); err != nil {
		return err
	}
	if _, err := r.git("add", "--", "drafts/"+newSlug+".md"); err != nil {
		return err
	}
	// A published page's live file moved too, and it goes in the same
	// commit: leaving it out would record the page as deleted.
	if _, err := os.Stat(r.pagePath(newSlug)); err == nil {
		if _, err := r.git("add", "--", "pages/"+newSlug+".md"); err != nil {
			return err
		}
	}
	if _, err := os.Stat(filepath.Join(r.dir, "assets", newSlug)); err == nil {
		if _, err := r.git("add", "--", "assets/"+newSlug); err != nil {
			return err
		}
	}

	msg := commitMsg(newSlug, action, user)
	if newSlug != slug {
		msg = fmt.Sprintf("%s -> %s: %s by %s", slug, newSlug, action, displayUser(user))
	}
	paths := append([]string{
		"pages/" + slug + ".md", "drafts/" + slug + ".md", "assets/" + slug,
		"pages/" + newSlug + ".md", "drafts/" + newSlug + ".md", "assets/" + newSlug,
		"site.yaml"}, addonFiles...)
	if err := r.commit(user, msg, paths...); err != nil {
		return err
	}
	if newSlug != slug {
		// The record of what was published follows the page.
		if err := r.untagPublished(slug); err != nil {
			return err
		}
		if _, err := os.Stat(r.pagePath(newSlug)); err == nil {
			return r.tagPublished(newSlug)
		}
	}
	return nil
}

// ReadAsset returns the bytes of an uploaded file.
func (r *Repo) ReadAsset(slug, filename string) ([]byte, error) {
	if !page.ValidSlug(slug) {
		return nil, fmt.Errorf("gitrepo: invalid slug %q", slug)
	}
	if !assetNameRe.MatchString(filename) {
		return nil, fmt.Errorf("gitrepo: invalid asset filename %q", filename)
	}
	return os.ReadFile(filepath.Join(r.dir, "assets", slug, filename))
}

// ErrNoPage is returned when a page does not exist.
var ErrNoPage = errors.New("gitrepo: no such page")

// Version is one entry in the history of a page.
type Version struct {
	// Hash is the full commit hash.
	Hash string `json:"hash"`
	// Short is the abbreviated hash, as it is shown.
	Short string `json:"short"`
	// Date is when the commit was made.
	Date time.Time `json:"date"`
	// Author is who made it.
	Author string `json:"author"`
	// Message is the commit message.
	Message string `json:"message"`
}

// hashRe is what a commit hash may look like.  The hash comes from the
// client, and it is used as an argument to git, so it is checked before
// it goes anywhere near a command line.
var hashRe = regexp.MustCompile(`^[0-9a-f]{7,40}$`)

// History returns the commits that touched a page, newest first.  Both
// its files are looked at, so the history covers the live version and
// the working copy.
func (r *Repo) History(slug string) ([]Version, error) {
	if !page.ValidSlug(slug) {
		return nil, fmt.Errorf("gitrepo: invalid slug %q", slug)
	}
	// NUL separated, so that a message with spaces in it cannot confuse
	// the parsing.
	out, err := r.git("log", "--format=%H%x00%h%x00%aI%x00%an%x00%s",
		"--", "pages/"+slug+".md", "drafts/"+slug+".md")
	if err != nil {
		return nil, err
	}
	var versions []Version
	for _, line := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
		if line == "" {
			continue
		}
		fields := strings.SplitN(line, "\x00", 5)
		if len(fields) != 5 {
			continue
		}
		date, derr := time.Parse(time.RFC3339, fields[2])
		if derr != nil {
			// A commit with an odd date is still worth listing.
			date = time.Time{}
		}
		versions = append(versions, Version{
			Hash:    fields[0],
			Short:   fields[1],
			Date:    date,
			Author:  fields[3],
			Message: fields[4],
		})
	}
	return versions, nil
}

// ReadVersion returns the content of a page as of a commit.
func (r *Repo) ReadVersion(slug, hash string) ([]byte, error) {
	if !page.ValidSlug(slug) {
		return nil, fmt.Errorf("gitrepo: invalid slug %q", slug)
	}
	if !hashRe.MatchString(hash) {
		return nil, fmt.Errorf("gitrepo: invalid commit hash %q", hash)
	}
	// At any commit, the working copy is the draft when there is one
	// and the live file when there is not: a save of a published page
	// commits the draft while the old live file is still there, and the
	// version of that save is what was saved.  A publish removes the
	// draft, so its version is the live file.
	for _, path := range []string{"drafts/" + slug + ".md", "pages/" + slug + ".md"} {
		out, err := r.git("show", hash+":"+path)
		if err == nil {
			return []byte(out), nil
		}
	}
	return nil, fs.ErrNotExist
}

// Restore writes an earlier version of a page into its working copy, so
// that it can be looked at and published.  The live version is left
// alone: a restore is an edit, not a change to what is on the site.
//
// id is the page's ID to keep: the restored version is given it, whatever
// ID it had, so an ID never changes.  With id empty, the
// version keeps its own.
func (r *Repo) Restore(slug, hash, user, id string) error {
	if !page.ValidSlug(slug) {
		return fmt.Errorf("gitrepo: invalid slug %q", slug)
	}
	if !hashRe.MatchString(hash) {
		return fmt.Errorf("gitrepo: invalid commit hash %q", hash)
	}
	data, err := r.ReadVersion(slug, hash)
	if err != nil {
		return err
	}
	if id != "" {
		p, err := page.Parse(slug, data)
		if err != nil {
			return fmt.Errorf("gitrepo: the version to restore: %w", err)
		}
		if p.Frontmatter.ID != id {
			p.Frontmatter.ID = id
			if data, err = page.Render(p.Frontmatter, p.Body); err != nil {
				return err
			}
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := os.MkdirAll(filepath.Join(r.dir, "drafts"), 0o755); err != nil {
		return err
	}
	if err := writeFileAtomic(r.draftPath(slug), data); err != nil {
		return err
	}
	if _, err := r.git("add", "--", "drafts/"+slug+".md"); err != nil {
		return err
	}
	short := hash
	if len(short) > 7 {
		short = short[:7]
	}
	return r.commit(user, fmt.Sprintf("%s: restore %s by %s", slug, short, displayUser(user)),
		"drafts/"+slug+".md")
}
