// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package gitrepo

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/obtusenet/scribe/internal/page"
)

// Repo is a content repository managed through the system git CLI.
// Deliberately no Go git library: git itself is a reused, well-tested
// component. All mutating operations serialize on a per-repo mutex and
// stage ONLY their own paths, so hand-committed work in the tree is never
// swept into editor commits.
type Repo struct {
	dir string
	mu  sync.Mutex
}

var assetNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

// Init creates dir (with parents) and git-inits it.
func Init(dir string) (*Repo, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if err := plainGit(dir, "-c", "init.defaultBranch=main", "init", "-q"); err != nil {
		return nil, err
	}
	return Open(dir)
}

// Open binds to an existing content repo.
func Open(dir string) (*Repo, error) {
	if st, err := os.Stat(filepath.Join(dir, ".git")); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("gitrepo: %s is not a git repo", dir)
	}
	return &Repo{dir: dir}, nil
}

// Dir returns the content repo root path.
func (r *Repo) Dir() string { return r.dir }

// List returns the slugs of every page, live or draft, in lexical order.
func (r *Repo) List() ([]string, error) {
	return r.listAll()
}

// Read returns the working copy of a page: the draft if there is one,
// otherwise the live file (fs.ErrNotExist passthrough for 404 mapping).
func (r *Repo) Read(slug string) ([]byte, error) {
	return r.ReadWorking(slug)
}

// WriteAsset stores data at assets/<slug>/<filename> and commits.
func (r *Repo) WriteAsset(slug, filename string, data []byte, action, user string) error {
	if !page.ValidSlug(slug) {
		return fmt.Errorf("gitrepo: invalid slug %q", slug)
	}
	if !assetNameRe.MatchString(filename) {
		return fmt.Errorf("gitrepo: invalid asset filename %q", filename)
	}
	rel := "assets/" + slug + "/" + filename
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := writeFileAtomic(filepath.Join(r.dir, filepath.FromSlash(rel)), data); err != nil {
		return err
	}
	return r.commitPaths(user, commitMsg(slug, action, user), rel)
}

// ErrSlugTaken is returned when a rename would overwrite an existing page.
var ErrSlugTaken = errors.New("gitrepo: slug already taken")

// HeadHash returns the commit hash of the last commit touching the page.
func (r *Repo) HeadHash(slug string) (string, error) {
	if !page.ValidSlug(slug) {
		return "", fmt.Errorf("gitrepo: invalid slug %q", slug)
	}
	out, err := r.git("log", "-1", "--format=%H", "--",
		"pages/"+slug+".md", "drafts/"+slug+".md")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

func (r *Repo) pagePath(slug string) string {
	return filepath.Join(r.dir, "pages", slug+".md")
}

func commitMsg(slug, action, user string) string {
	return fmt.Sprintf("%s: %s by %s", slug, action, displayUser(user))
}

func displayUser(user string) string {
	if user == "" {
		return "unknown"
	}
	return user
}

// commitPaths stages exactly the given repo-relative slash paths, then commits.
func (r *Repo) commitPaths(user, msg string, paths ...string) error {
	if _, err := r.git(append([]string{"add", "--"}, paths...)...); err != nil {
		return err
	}
	return r.commit(user, msg, paths...)
}

// nothingToCommit reports whether git said there was nothing to do.
// The wording differs: "nothing to commit" when there is nothing staged,
// "no changes added to commit" when what is staged is already there.
// Only CommitAll, which commits the whole tree, still goes by it.
func nothingToCommit(out string) bool {
	return strings.Contains(out, "nothing to commit") ||
		strings.Contains(out, "no changes added to commit")
}

// commit records the staged changes to the given repo-relative paths
// under the editor's identity, and nothing else: a file staged by hand
// stays staged and out of the commit.
//
// Whether there is anything to record is read from the index, not from
// git's wording, which changes with what else is in the tree.  Nothing
// staged among the paths (an identical save) is a success with no
// commit.
func (r *Repo) commit(user, msg string, paths ...string) error {
	// --no-renames: with rename detection, a moved file is listed by
	// its new name only, and the removal of the old one would be left
	// staged and out of the commit.
	out, err := r.git(append([]string{"diff", "--cached", "--no-renames", "--name-only", "-z", "--"}, paths...)...)
	if err != nil {
		return fmt.Errorf("gitrepo: %w", err)
	}
	var staged []string
	for _, p := range strings.Split(out, "\x00") {
		if p != "" {
			staged = append(staged, p)
		}
	}
	if len(staged) == 0 {
		return nil
	}
	args := []string{"-c", "user.name=" + displayUser(user),
		"-c", "user.email=" + displayUser(user) + "@scribe",
		"commit", "-q", "-m", msg, "--"}
	if _, err := r.git(append(args, staged...)...); err != nil {
		return fmt.Errorf("gitrepo: %w", err)
	}
	return nil
}

// CommitAll stages every change in the work tree and commits it. Used for
// repository initialization, where the whole tree is new by definition.
// allowEmpty permits a commit even when nothing changed.
func (r *Repo) CommitAll(user, msg string, allowEmpty bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, err := r.git("add", "-A", "--"); err != nil {
		return err
	}
	args := []string{"-c", "user.name=" + displayUser(user),
		"-c", "user.email=" + displayUser(user) + "@scribe", "commit", "-m", msg}
	if allowEmpty {
		args = append(args, "--allow-empty")
	}
	out, err := r.git(args...)
	if err != nil && nothingToCommit(out) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("gitrepo: %w", err)
	}
	return nil
}

func (r *Repo) git(args ...string) (string, error) {
	full := append([]string{"--literal-pathspecs", "-c", "core.autocrlf=false", "-c", "commit.gpgsign=false", "-C", r.dir}, args...)
	cmd := exec.Command("git", full...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, out)
	}
	return string(out), nil
}

func plainGit(dir string, args ...string) error {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, out)
	}
	return nil
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after successful rename
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// WorkingFile is the repo-relative path of a page's working copy: the
// draft if there is one, otherwise the live file.  It is what a hook
// is pointed at (SCRIBE_PAGE).
func (r *Repo) WorkingFile(slug string) string {
	if _, err := os.Stat(r.draftPath(slug)); err == nil {
		return "drafts/" + slug + ".md"
	}
	return "pages/" + slug + ".md"
}

// CommitAssets commits whatever has changed under assets/<slug>/ —
// files added, changed or removed — as changed by the hook for event.
// A hook may write there (pre-publish making the sizes of an image,
// post-asset-upload cleaning an upload); this keeps the tree clean and
// the history saying what the hook did.  Nothing changed is no commit.
func (r *Repo) CommitAssets(slug, event, user string) error {
	if !page.ValidSlug(slug) {
		return fmt.Errorf("gitrepo: invalid slug %q", slug)
	}
	rel := "assets/" + slug
	r.mu.Lock()
	defer r.mu.Unlock()
	// add -A stages removals as well; a directory that is gone and was
	// never tracked has nothing to stage, and git refuses the pathspec.
	if _, err := os.Stat(filepath.Join(r.dir, rel)); err != nil {
		out, lerr := r.git("ls-files", "--", rel)
		if lerr != nil || strings.TrimSpace(out) == "" {
			return nil
		}
	}
	if _, err := r.git("add", "-A", "--", rel); err != nil {
		return err
	}
	return r.commit(user, fmt.Sprintf("%s: assets changed by %s", slug, event), rel)
}
