// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/obtusenet/scribe/internal/addons"
	"github.com/obtusenet/scribe/internal/apps"
	"github.com/obtusenet/scribe/internal/auth"
	"github.com/obtusenet/scribe/internal/config"
	"github.com/obtusenet/scribe/internal/gitrepo"
	"github.com/obtusenet/scribe/internal/hooks"
	"github.com/obtusenet/scribe/internal/page"
	"github.com/obtusenet/scribe/internal/theme"
	"github.com/obtusenet/scribe/internal/version"
)

const (
	maxPutBytes   = 2 << 20  // page save payload
	maxAssetBytes = 10 << 20 // asset upload
	maxJSONBytes  = 1 << 20  // create requests
)

type ctxKey int

const userKey ctxKey = 1

// externalURIKey holds the request URI as the visitor sent it, before a
// base path was stripped.  The login redirect has to send the visitor
// back to the prefixed address.
const externalURIKey ctxKey = 2

var allowedAssetExt = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true,
	".webp": true, ".svg": true, ".pdf": true, ".mp3": true,
}

// Server is the editor API. Identity comes exclusively from the
// X-Forwarded-User header set by the authenticating reverse proxy; the app
// must only ever listen on localhost (see examples/web-servers/Caddyfile).
type Server struct {
	repo *gitrepo.Repo
	log  *log.Logger

	// Hooks, when set, fires advisory content/hooks/<event> executables.
	Hooks *hooks.Runner
	// Rebuild, when set, regenerates the static site after publish/unpublish.
	// The endpoint still reports success with a "warning" field if it fails:
	// the git commit is the source of truth; the site can always be rebuilt.
	Rebuild func(slug, user string) error
	// UI, when set, serves the embedded editor client.
	UI http.Handler
	// DevUser, when set, is used as the identity for requests that carry no
	// X-Forwarded-User header. DEVELOPMENT ONLY: it bypasses authentication
	// entirely and must never be set on a reachable host.
	DevUser string
	// authLogMu and authLogged keep a refused API key from filling the
	// log: every request would report it.
	authLogMu  sync.Mutex
	authLogged time.Time
	// rebuildMu serialises the site builds.
	rebuildMu sync.Mutex
	// index holds the text of the pages, for the editor's search.
	index *searchIndex
	// Apps is the apps bar's drop-in directory (scribe-serve(8), APPS);
	// nil: no apps.
	Apps *apps.Dir
	// Validator, when set, checks the session cookie of the requests
	// that matter: the first load of the editor, and publishing.
	Validator *auth.Validator
	// AuthRedirect, when set, is where a request that carries no
	// X-Forwarded-User header is sent, instead of being refused.  The
	// administrator points it at their login page, so that a visitor
	// without a session lands there rather than on an error.
	//
	// DevUser takes precedence over it: in development there is an
	// identity for every request, so nothing is ever redirected.
	AuthRedirect string
	// BasePath, when set, is the URL path prefix the editor is mounted
	// under, like "/scribe".  The handler strips it before routing, and
	// the client's asset and API paths carry it.  Empty means the root.
	BasePath string
}

// hookEvent is what a hook is told about an event on a page: who, in
// what role, and for a page event the page's file, title and address
// (scribe-hooks(8)): its levels, the levels it reaches and its addresses
// on the site, and for post-build the site's levels.  env adds or
// overrides.
func (s *Server) hookEvent(r *http.Request, name, slug string, env map[string]string) hooks.Event {
	e := hooks.Event{Name: name, Slug: slug, User: userFrom(r), Role: string(roleFrom(r)),
		Env: map[string]string{}}
	site, siteErr := config.Load(s.repo.Dir())
	if v := site.MembershipEnv(); siteErr == nil && v != "" {
		e.Env["SCRIBE_MEMBERSHIP"] = v
	}
	if v := site.MembersDirEnv(); siteErr == nil && v != "" {
		e.Env["SCRIBE_MEMBERS"] = v
		e.Env["SCRIBE_RESTRICTED"] = v
	}
	// The add-on that serves the restricted pages (scribe-addons(5))
	// names their directory.
	restricted := s.restrictedAddon()
	if restricted != nil {
		e.Env["SCRIBE_RESTRICTED"] = restricted.Restricted.Dir
	}
	if name == "post-build" && siteErr == nil {
		e.Env["SCRIBE_LEVELS"] = site.LevelsEnv()
	}
	if slug != "" && name != "post-build" {
		e.Env["SCRIBE_PAGE"] = s.repo.WorkingFile(slug)
		var access []string
		if raw, err := s.repo.ReadWorking(slug); err == nil {
			if p, err := page.Parse(slug, raw); err == nil {
				e.Env["SCRIBE_TITLE"] = p.Frontmatter.Title
				e.Env["SCRIBE_DESCRIPTION"] = p.Frontmatter.Description
				e.Env["SCRIBE_PAGE_ID"] = p.Frontmatter.ID
				access = p.Frontmatter.Access
				e.Env["SCRIBE_ACCESS"] = strings.Join(access, " ")
			}
		}
		if siteErr == nil {
			// A level the site lacks reaches nothing: the page has no
			// address until it is fixed, and the publish refuses it.
			if access != nil && restricted != nil {
				u := site.BaseURL + "/" + restricted.Restricted.Dir + "/" + slug + ".html"
				e.Env["SCRIBE_URL"], e.Env["SCRIBE_URLS"] = u, u
			} else if urls := site.PageURLs(slug, access); len(urls) > 0 {
				e.Env["SCRIBE_URL"] = urls[0]
				e.Env["SCRIBE_URLS"] = strings.Join(urls, " ")
			}
			if access != nil && site.MembershipOn() {
				e.Env["SCRIBE_REACH"] = strings.Join(config.LevelNames(site.Reach(access)), " ")
			}
		}
	}
	for k, v := range env {
		e.Env[k] = v
	}
	return e
}

// fire runs a post-* hook.  It cannot undo what was done, but what to
// tell the user when it fails is returned.
func (s *Server) fire(r *http.Request, name, slug string, env map[string]string) string {
	if s.Hooks == nil {
		return ""
	}
	return s.Hooks.Fire(s.hookEvent(r, name, slug, env))
}

// check runs a pre-* hook.  Its error is a refusal: the hook said no,
// or could not say (D1).  What it changed under the page's assets is
// committed either way, so the tree is never left dirty.
func (s *Server) check(r *http.Request, name, slug string, env map[string]string) error {
	if s.Hooks == nil {
		return nil
	}
	err := s.Hooks.Run(s.hookEvent(r, name, slug, env))
	s.commitAssets(slug, name, userFrom(r))
	return err
}

// commitAssets commits what a hook changed under assets/<slug>/.
func (s *Server) commitAssets(slug, event, user string) {
	if err := s.repo.CommitAssets(slug, event, user); err != nil {
		s.log.Printf("api: committing what %s changed in the assets of %s: %v", event, slug, err)
	}
}

// joinWarnings puts the warnings that are not empty together.
func joinWarnings(ws ...string) string {
	var out []string
	for _, w := range ws {
		if w != "" {
			out = append(out, w)
		}
	}
	return strings.Join(out, "; ")
}

// handleUI serves the embedded editor client.  Like every route, it is
// reached only with an identity: a visitor without one is sent to the
// login page (or refused) before routing.
func (s *Server) handleUI() http.Handler {
	if s.UI != nil {
		return s.UI
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, http.StatusNotFound, "not found")
	})
}

func New(repo *gitrepo.Repo, logger *log.Logger) *Server {
	return &Server{repo: repo, log: logger, index: &searchIndex{}}
}

func (s *Server) Handler() http.Handler {
	api := http.NewServeMux()
	api.HandleFunc("GET /api/version", s.handleServerVersion)
	api.HandleFunc("GET /api/me", s.handleMe)
	api.HandleFunc("GET /api/theme", s.handleTheme)
	api.HandleFunc("GET /api/site", s.handleSite)
	api.HandleFunc("GET /api/search", s.handleSearch)
	api.HandleFunc("GET /api/apps", s.handleApps)
	api.HandleFunc("GET /api/addons", s.handleAddons)
	// Every request's session is checked (see identify), with a good
	// answer trusted for auth.cache.  The page list, which the editor
	// asks for when it loads, and publishing check it again with no
	// cache: a revoked session must not be able to publish.
	api.HandleFunc("GET /api/pages", s.requireSession(s.handleList))
	api.HandleFunc("POST /api/pages", s.handleCreate)
	api.HandleFunc("GET /api/pages/{slug}", s.handleGet)
	api.HandleFunc("PUT /api/pages/{slug}", s.handlePut)
	api.HandleFunc("DELETE /api/pages/{slug}", s.handleDelete)
	api.HandleFunc("POST /api/pages/{slug}/publish", s.requireSession(s.handleSetPublished(true)))
	api.HandleFunc("POST /api/pages/{slug}/unpublish", s.requireSession(s.handleSetPublished(false)))
	api.Handle("POST /api/assets", http.HandlerFunc(s.handleAsset))
	api.HandleFunc("GET /api/pages/{slug}/history", s.handleHistory)
	api.HandleFunc("GET /api/pages/{slug}/history/{hash}", s.handleVersion)
	api.HandleFunc("POST /api/pages/{slug}/restore", s.handleRestore)

	mux := http.NewServeMux()
	mux.Handle("/api/", api)
	// The assets of the content repository: a page refers to them by
	// their address, so they have to be served for the editor to show
	// the images.  They are behind the proxy's authentication, like the
	// rest of the editor.
	mux.Handle("/assets/", s.handleAssets())
	// The apps bar: its script and style, and the apps' icons.
	mux.HandleFunc("GET /apps/{id}/icon", s.handleAppIcon)
	mux.HandleFunc("GET /apps/{file}", s.handleAppBar)
	mux.Handle("/", s.handleUI())

	// Every request is answered by somebody.  A visitor without a
	// session is sent to the login page, because they can sign in
	// there; a request for the API is refused with 401 instead, and the
	// answer carries the login page, so that a program can send the
	// browser there rather than follow a redirect into a page of HTML.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// No other site may show the editor in a frame, where a click
		// on Publish or Delete could be tricked out of the user.
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")

		// A mounted editor sees its own prefix on every path.  It is
		// stripped before routing, but the external form is kept for
		// the login redirect, which has to send the visitor back to
		// the address they used.
		if s.BasePath != "" {
			p := r.URL.Path
			if p == s.BasePath {
				target := s.BasePath + "/"
				if r.URL.RawQuery != "" {
					target += "?" + r.URL.RawQuery
				}
				http.Redirect(w, r, target, http.StatusPermanentRedirect)
				return
			}
			if !strings.HasPrefix(p, s.BasePath+"/") {
				http.NotFound(w, r)
				return
			}
			external := r.URL.RequestURI()
			r = r.Clone(context.WithValue(r.Context(), externalURIKey, external))
			r.URL.Path = strings.TrimPrefix(p, s.BasePath)
			r.URL.RawPath = ""
		}

		if crossOrigin(r) {
			s.log.Printf("api: %s %s: refused a request from another site (Origin %q, Sec-Fetch-Site %q)",
				r.Method, r.URL.Path, r.Header.Get("Origin"), r.Header.Get("Sec-Fetch-Site"))
			writeErr(w, http.StatusForbidden, "a request from another site is refused")
			return
		}

		user, role, claims, err := s.identify(r)
		if err != nil {
			if s.checkFailed(w, r, err) {
				return
			}
			if s.AuthRedirect != "" && !isAPIPath(r.URL.Path) {
				s.redirectAnonymous(w, r)
				return
			}
			s.log.Printf("api: %s %s: %v", r.Method, r.URL.Path, err)
			writeJSON(w, http.StatusUnauthorized, map[string]string{
				"error": "the session is not valid",
				"login": s.AuthRedirect,
			})
			return
		}
		r = withRole(r, role)
		r = r.WithContext(context.WithValue(r.Context(), claimsKey, claims))
		mux.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey, user)))
	})
}

// checkFailed answers a request whose session could not be checked —
// signet refused this server's key, could not be reached, or is
// rate-limiting it — and reports whether it did.
//
// That is a 503, for a page as for the API, and never the login page:
// signing in again cannot fix the server's key or signet's availability,
// so a redirect would send the visitor round in a loop.  A refused key
// is logged at most once a minute, because every request hits it.
func (s *Server) checkFailed(w http.ResponseWriter, r *http.Request, err error) bool {
	misconfigured := errors.Is(err, auth.ErrMisconfigured)
	if !misconfigured && !errors.Is(err, auth.ErrUnavailable) {
		return false
	}
	if misconfigured {
		s.authLogMu.Lock()
		if time.Since(s.authLogged) >= time.Minute {
			s.authLogged = time.Now()
			s.log.Printf("api: SIGNET REFUSED THIS SERVER'S API KEY: %v; check auth.api_key_file and `signet client-list`", err)
		}
		s.authLogMu.Unlock()
	} else {
		s.log.Printf("api: %s %s: %v", r.Method, r.URL.Path, err)
	}
	w.Header().Set("Retry-After", "10")
	msg := "the sign-in service cannot be reached; try again shortly"
	if misconfigured {
		msg = "the sign-in service refused this server; tell the administrator"
	}
	if isAPIPath(r.URL.Path) {
		writeErr(w, http.StatusServiceUnavailable, msg)
	} else {
		http.Error(w, msg, http.StatusServiceUnavailable)
	}
	return true
}

// redirectAnonymous sends a request that carries no identity to the
// administrator's login page.  It reports whether it did.
//
// In development the identity comes from DevUser, so there is nothing to
// redirect: the flag that overrides this one wins.
func (s *Server) redirectAnonymous(w http.ResponseWriter, r *http.Request) bool {
	if s.AuthRedirect == "" {
		return false
	}

	// The authentication service has to know where to send the visitor
	// back to once they have signed in, so the address of this request
	// goes along in the query.
	target := s.AuthRedirect
	if back := fullURL(r); back != "" {
		sep := "?"
		if strings.Contains(target, "?") {
			sep = "&"
		}
		target += sep + "referrer=" + url.QueryEscape(back)
	}

	http.Redirect(w, r, target, http.StatusFound)
	return true
}

// isAPIPath says whether a path belongs to the API.
func isAPIPath(path string) bool {
	return strings.HasPrefix(path, "/api/")
}

// fullURL is the address of the request, as the visitor sees it.  The
// scheme comes from the proxy, which is what the visitor used.
func fullURL(r *http.Request) string {
	scheme := r.Header.Get("X-Forwarded-Proto")
	if scheme == "" {
		if r.TLS != nil {
			scheme = "https"
		} else {
			scheme = "http"
		}
	}
	host := r.Host
	if host == "" {
		return ""
	}
	return scheme + "://" + host + requestURI(r)
}

// requestURI is the URI as the visitor sent it.  When a base path has
// been stripped, the original is in the context; otherwise the request's
// own URI is already the visitor's.
func requestURI(r *http.Request) string {
	if v, ok := r.Context().Value(externalURIKey).(string); ok && v != "" {
		return v
	}
	return r.URL.RequestURI()
}

// ValidateRedirect checks that a redirect target is an absolute http or
// https URL.  A relative one would send the visitor nowhere useful, and
// another scheme would be a surprise.
func ValidateRedirect(target string) error {
	parsed, err := url.Parse(target)
	if err != nil {
		return fmt.Errorf("not a URL: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf("the scheme must be http or https, not %q", parsed.Scheme)
	}
	if parsed.Host == "" {
		return errors.New("no host in the URL")
	}
	return nil
}

// handleAssets serves the uploaded files of the content repository.  The
// names carry a hash, so a file never changes under a name, and it can
// be cached for good.
//
// The editor's own bundle is served from /assets as well, so the two
// have to be told apart: a page asset is /assets/<slug>/<name>, and the
// bundle is /assets/<name>.  Anything that is not a page asset is left
// to the client handler.
func (s *Server) handleAssets() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rest := strings.TrimPrefix(r.URL.Path, "/assets/")
		parts := strings.SplitN(rest, "/", 2)
		if len(parts) != 2 || parts[1] == "" {
			s.handleUI().ServeHTTP(w, r)
			return
		}
		data, err := s.repo.ReadAsset(parts[0], parts[1])
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				writeErr(w, 404, "not found")
			} else {
				writeErr(w, 400, "bad request")
			}
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		// An upload is served on the editor's own origin, and an SVG can
		// carry script.  The sandbox lets an <img> show it but runs
		// nothing when the file is opened directly; nosniff keeps a
		// browser from reading any file as something more active.
		w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; img-src 'self' data:; style-src 'unsafe-inline'; frame-ancestors 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeContent(w, r, parts[1], time.Time{}, bytes.NewReader(data))
	})
}

// identify works out who a request is from.
//
// The session cookie is checked against the authentication service, and
// the answer names the user.  A proxy may send the name in
// X-Forwarded-User as well; when it does, the two have to agree, or the
// request is refused: one of them is stale or forged.
//
// With no authentication service configured the proxy's header is all
// there is.
// identify works out who the request is from, and their role.  Only
// signet says anything about roles: a --dev-user or a proxy's
// X-Forwarded-User alone is a publisher.
// identify answers who the request is from, their role, and the claims
// their session carries (nil without signet).
func (s *Server) identify(r *http.Request) (string, auth.Role, map[string]any, error) {
	if s.DevUser != "" {
		return s.DevUser, auth.RolePublisher, nil, nil
	}
	header := strings.TrimSpace(r.Header.Get("X-Forwarded-User"))

	if !s.Validator.Enabled() {
		if header == "" {
			return "", "", nil, auth.ErrNoCookie
		}
		return header, auth.RolePublisher, nil, nil
	}

	session, err := s.Validator.Validate(r)
	if err != nil {
		return "", "", nil, err
	}
	if header != "" && session.User != "" && header != session.User {
		return "", "", nil, auth.ErrMismatch
	}
	if header != "" {
		return header, session.Role, session.Claims, nil
	}
	if session.User == "" {
		return "", "", nil, auth.ErrNoCookie
	}
	return session.User, session.Role, session.Claims, nil
}

// claimsKey carries the claims of the request's session.
const claimsKey ctxKey = 4

// claimsFrom are the claims of the request's session; nil without
// signet.
func claimsFrom(r *http.Request) map[string]any {
	c, _ := r.Context().Value(claimsKey).(map[string]any)
	return c
}

func userFrom(r *http.Request) string {
	u, _ := r.Context().Value(userKey).(string)
	return u
}

type pageSummary struct {
	Slug      string    `json:"slug"`
	Title     string    `json:"title"`
	Published bool      `json:"published"`
	Date      time.Time `json:"date"`
	Updated   time.Time `json:"updated"`
	// State is where the page's content lives: "draft" (never published),
	// "published" (live, nothing waiting) or "modified" (live, with
	// changes that are not published yet).
	State string `json:"state"`
	// ID is the page's stable ID, when it has one.
	ID string `json:"id,omitempty"`
	// Author, Tags and Flags are what the editor's list filters by.
	Author string   `json:"author,omitempty"`
	Tags   []string `json:"tags,omitempty"`
	Flags  []string `json:"flags,omitempty"`
	// Access is the page's membership levels, absent for a public page:
	// the list marks a members page and can be filtered by level.
	Access []string `json:"access,omitempty"`
}

type pageDoc struct {
	Slug        string           `json:"slug"`
	Frontmatter page.Frontmatter `json:"frontmatter"`
	Body        string           `json:"body"`
	Etag        string           `json:"etag"`
	// State is the page's state, as in the listing.
	State string `json:"state"`
	// Warning says the site could not be rebuilt after a change that
	// moved a live page.  The change itself is made.
	Warning string `json:"warning,omitempty"`
}

func docOf(p *page.Page) pageDoc {
	return pageDoc{Slug: p.Slug, Frontmatter: p.Frontmatter, Body: p.Body, Etag: p.Etag}
}

// doc is docOf with the etag and the state of the page as the server
// sees them: the etag covers the live file and the working copy, so a
// change to either is noticed.
func (s *Server) doc(p *page.Page) pageDoc {
	d := docOf(p)
	d.Etag, _ = s.repo.Etag(p.Slug)
	d.State = string(s.repo.State(p.Slug))
	// Published is whether the page is on the site.  The working copy's
	// flag can say otherwise after a restore of a version from when the
	// page was live.
	d.Frontmatter.Published = s.isLive(p.Slug)
	return d
}

// handleMe says who the request is from.  The editor shows it at the
// foot of the sidebar, so that it is always clear whose changes are
// being committed.
func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{
		"user": userFrom(r),
		"role": roleFrom(r),
		"may":  mayFrom(r),
	})
}

// handleTheme answers the site's theme and its page types, which the
// editor offers in its Page type menu.  A theme that does not load is a
// 500 carrying the reason, which the editor shows: the site will not
// build either.
func (s *Server) handleTheme(w http.ResponseWriter, r *http.Request) {
	site, err := config.Load(s.repo.Dir())
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	th, err := theme.Load(s.repo.Dir(), site.Theme)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, th)
}

// handleSite answers what the editor needs of site.yaml: the membership
// levels, which the page details offer as Access, the subscribe page's
// slug, and whether membership is on with the pages it names, each
// with builtin: true when the site has no published page of its slug,
// so the build writes scribe's own words.  A site.yaml that does not
// load is a 500 carrying the reason, as for the theme: the site will
// not build either.
func (s *Server) handleSite(w http.ResponseWriter, r *http.Request) {
	site, err := config.Load(s.repo.Dir())
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	levels := site.Access
	if levels == nil {
		levels = []config.Level{}
	}
	// The page types whose first publish is mailed to the members.
	mailTypes := []string{}
	if site.MembershipOn() && site.Membership.Mail != nil {
		mailTypes = append(mailTypes, site.Membership.Mail.Types...)
	}
	pages := []config.MemberPage{}
	for _, p := range site.MemberPages() {
		st := s.repo.State(p.Slug)
		p.Builtin = p.CanBeBuiltin() && st != gitrepo.StatePublished && st != gitrepo.StateModified
		pages = append(pages, p)
	}
	writeJSON(w, 200, map[string]any{
		"levels":    levels,
		"subscribe": site.SubscribeSlug(),
		"membership": map[string]any{
			"enabled": site.MembershipOn(),
			"dir":     site.MembersDirEnv(),
			"pages":   pages,
			"mail":    map[string]any{"types": mailTypes},
		},
		"video": site.Videos(),
	})
}

// handleServerVersion reports the version of the server, which the
// editor shows at the foot of the sidebar.
func (s *Server) handleServerVersion(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]string{"version": version.Version})
}

// handleHistory lists the commits that touched a page, newest first.
func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	if !page.ValidSlug(slug) {
		writeErr(w, 400, "invalid slug")
		return
	}
	versions, err := s.repo.History(slug)
	if err != nil {
		s.log.Printf("api: history %s: %v", slug, err)
		writeErr(w, 500, "history failed")
		return
	}
	writeJSON(w, 200, versions)
}

// handleVersion returns the content of a page as of one commit.
func (s *Server) handleVersion(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	hash := r.PathValue("hash")
	raw, err := s.repo.ReadVersion(slug, hash)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			writeErr(w, 404, "no such version")
		} else {
			writeErr(w, 400, "bad request: "+err.Error())
		}
		return
	}
	p, err := page.Parse(slug, raw)
	if err != nil {
		writeErr(w, 500, fmt.Sprintf("page %s is broken: %v", slug, err))
		return
	}
	writeJSON(w, 200, map[string]any{
		"hash": hash, "slug": slug,
		"frontmatter": p.Frontmatter, "body": p.Body,
	})
}

// handleRestore puts an earlier version of a page into its working
// copy.  The live version is left alone: a restore is an edit, and it is
// published like any other.
func (s *Server) handleRestore(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	var in struct {
		Hash string `json:"hash"`
	}
	if err := decodeJSON(r, &in, maxJSONBytes); err != nil {
		writeErr(w, 400, "bad request: "+err.Error())
		return
	}
	if strings.TrimSpace(in.Hash) == "" {
		writeErr(w, 400, "hash is required")
		return
	}
	if _, err := s.repo.ReadVersion(slug, in.Hash); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			writeErr(w, 404, "no such version")
		} else {
			writeErr(w, 400, "bad request: "+err.Error())
		}
		return
	}
	user := userFrom(r)
	// The page keeps its ID, whatever the version had.
	if err := s.repo.Restore(slug, in.Hash, user, s.storedID(slug)); err != nil {
		s.log.Printf("api: restore %s: %v", slug, err)
		writeErr(w, 500, "restore failed")
		return
	}
	s.changed()
	warning := s.fire(r, "post-save", slug, nil)
	raw, err := s.repo.ReadWorking(slug)
	if err != nil {
		writeErr(w, 500, "read failed")
		return
	}
	p, err := page.Parse(slug, raw)
	if err != nil {
		writeErr(w, 500, "internal: restored page unparseable")
		return
	}
	d := s.doc(p)
	d.Warning = warning
	writeJSON(w, 200, d)
}

func (s *Server) handleList(w http.ResponseWriter, r *http.Request) {
	slugs, err := s.repo.List()
	if err != nil {
		writeErr(w, 500, "list failed")
		return
	}
	items := []pageSummary{}
	for _, slug := range slugs {
		raw, err := s.repo.Read(slug)
		if err != nil {
			continue
		}
		p, err := page.Parse(slug, raw)
		if err != nil {
			// Keep the editor usable even if one hand-edited file is broken.
			s.log.Printf("api: skipping unparseable page %s: %v", slug, err)
			continue
		}
		items = append(items, pageSummary{
			Slug: p.Slug, Title: p.Frontmatter.Title,
			Published: s.isLive(slug),
			Date:      p.Frontmatter.Date, Updated: p.Frontmatter.Updated,
			State:  string(s.repo.State(slug)),
			ID:     p.Frontmatter.ID,
			Author: strings.TrimSpace(p.Frontmatter.Author),
			Tags:   p.Frontmatter.Tags,
			Flags:  p.Frontmatter.Flags,
			Access: p.Frontmatter.Access,
		})
	}
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].Updated.After(items[j].Updated)
	})
	writeJSON(w, 200, items)
}

// load validates the slug from the path and returns the parsed page.
// It writes the error response itself; ok=false means already handled.
func (s *Server) load(w http.ResponseWriter, r *http.Request, slug string) (*page.Page, bool) {
	if !page.ValidSlug(slug) {
		writeErr(w, 400, "invalid slug")
		return nil, false
	}
	raw, err := s.repo.Read(slug)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			writeErr(w, 404, "no such page")
		} else {
			s.log.Printf("api: read %s: %v", slug, err)
			writeErr(w, 500, "read failed")
		}
		return nil, false
	}
	p, err := page.Parse(slug, raw)
	if err != nil {
		writeErr(w, 500, fmt.Sprintf("page %s is broken: %v", slug, err))
		return nil, false
	}
	return p, true
}

func (s *Server) handleGet(w http.ResponseWriter, r *http.Request) {
	p, ok := s.load(w, r, r.PathValue("slug"))
	if !ok {
		return
	}
	writeJSON(w, 200, s.doc(p))
}

func (s *Server) handleCreate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title string `json:"title"`
		Slug  string `json:"slug"`
	}
	if err := decodeJSON(r, &in, maxJSONBytes); err != nil {
		writeErr(w, 400, "bad request: "+err.Error())
		return
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		writeErr(w, 400, "title is required")
		return
	}
	// The slug defaults to the title, but the caller may override it.
	base := slugify(in.Slug)
	if base == "" {
		base = slugify(title)
	}
	if base == "" {
		base = "page"
	}
	slug := base
	for n := 2; n <= 1000; n++ {
		_, err := s.repo.Read(slug)
		if errors.Is(err, fs.ErrNotExist) {
			break
		}
		if err != nil {
			writeErr(w, 500, "lookup failed")
			return
		}
		slug = fmt.Sprintf("%s-%d", base, n)
		if n == 1000 {
			writeErr(w, 409, "slug collision limit reached")
			return
		}
	}
	id, err := s.newID()
	if err != nil {
		s.log.Printf("api: create: %v", err)
		writeErr(w, 500, "lookup failed")
		return
	}
	now := time.Now().UTC()
	fm := page.Frontmatter{Title: title, Date: now, Updated: now, ID: id}
	data, err := page.Render(fm, "")
	if err != nil {
		writeErr(w, 500, "render failed")
		return
	}
	if err := s.repo.WriteDraft(slug, data); err != nil {
		s.log.Printf("api: create %s: %v", slug, err)
		writeErr(w, 500, "write failed")
		return
	}
	if err := s.repo.Commit(slug, "create", userFrom(r)); err != nil {
		s.log.Printf("api: create %s: %v", slug, err)
		writeErr(w, 500, "write failed")
		return
	}
	s.changed()
	p, err := page.Parse(slug, data)
	if err != nil {
		writeErr(w, 500, "internal: rendered page unparseable")
		return
	}
	writeJSON(w, 201, s.doc(p))
}

func (s *Server) handlePut(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	cur, ok := s.load(w, r, slug)
	if !ok {
		return
	}
	var in struct {
		Frontmatter page.Frontmatter `json:"frontmatter"`
		Body        string           `json:"body"`
		Slug        string           `json:"slug"`
		// Commit asks for the working copy to be committed as well.
		// An autosave leaves that out: it writes the file and leaves the
		// history for a deliberate save.
		Commit *bool `json:"commit"`
	}
	if err := decodeJSON(r, &in, maxPutBytes); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeErr(w, 413, "payload too large")
		} else {
			writeErr(w, 400, "bad request: "+err.Error())
		}
		return
	}
	if strings.TrimSpace(in.Frontmatter.Title) == "" {
		writeErr(w, 400, "title is required")
		return
	}
	// The levels are kept as sent, like the page type; whether the site
	// has them is checked when the page is published.  Their shape is
	// checked now: an empty list would be dropped and the page made
	// public.
	if err := page.CheckAccess(in.Frontmatter.Access); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	ifMatch := strings.Trim(r.Header.Get("If-Match"), `"`)
	if ifMatch == "" {
		writeErr(w, 428, "If-Match with current etag is required")
		return
	}
	// The etag is checked here, so a stale save is refused before any
	// work, and again under the repository's lock when it is written,
	// so two saves holding the same etag cannot both be accepted.
	curEtag, _ := s.repo.Etag(slug)
	if ifMatch != curEtag {
		writeJSON(w, 412, map[string]any{"error": "conflict", "current": s.doc(cur)})
		return
	}
	fm := in.Frontmatter
	// The add-ons' blocks are kept as the page has them, unless the
	// request gives them: an editor that knows nothing of an add-on
	// must not drop its keys.  Whether the site has the add-on, and
	// it declares the keys, is checked now, as an unknown key is.
	if fm.Addons == nil {
		fm.Addons = cur.Frontmatter.Addons
	}
	if set, err := addons.Load(s.repo.Dir()); err != nil {
		writeErr(w, 500, err.Error())
		return
	} else if err := set.CheckBlocks(fm); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	// The published flag is the live file's business: it changes only
	// through the publish and unpublish endpoints, and it says whether
	// the page is on the site.
	fm.Published = s.isLive(slug)
	// So is the ID: scribe gives it, and a save never changes it,
	// whatever the request says.
	fm.ID = s.storedID(slug)
	fm.Updated = time.Now().UTC()
	if fm.Date.IsZero() {
		fm.Date = cur.Frontmatter.Date
	}
	// A changed slug renames the page (and its assets) in the same commit.
	target := slug
	if s := strings.TrimSpace(in.Slug); s != "" {
		target = s
	}
	if target != slug && !page.ValidSlug(target) {
		writeErr(w, 400, "invalid slug")
		return
	}
	if target != slug {
		may := mayFrom(r)
		switch {
		case !may.Rename:
			s.forbid(w, r, "this role may not rename a page")
			return
		case !may.RenameLive && s.isLive(slug):
			s.forbid(w, r, "the page is on the site: renaming it moves it there, which a publisher must do")
			return
		}
	}
	body := in.Body
	if target != slug {
		// The assets move with the page, so the references to them have to
		// follow. "/assets/<old>/" only ever refers to this page's assets.
		body = strings.ReplaceAll(body, "/assets/"+slug+"/", "/assets/"+target+"/")
	}
	data, err := page.Render(fm, body)
	if err != nil {
		writeErr(w, 500, "render failed")
		return
	}
	commit := true
	if in.Commit != nil {
		commit = *in.Commit
	}
	// A live page that is renamed moves on the site as well.
	renamedLive := target != slug && s.isLive(slug)
	if target != slug {
		// A rename moves the live file, the working copy and the assets
		// together, and is a deliberate act, so it is always committed.
		if err := s.repo.WriteAsIf(slug, target, ifMatch, data, "save", userFrom(r)); err != nil {
			if errors.Is(err, gitrepo.ErrStale) {
				s.conflict(w, slug)
				return
			}
			if errors.Is(err, gitrepo.ErrSlugTaken) {
				writeErr(w, 409, "slug already in use")
				return
			}
			s.log.Printf("api: save %s: %v", slug, err)
			writeErr(w, 500, "write failed")
			return
		}
	} else {
		if err := s.repo.WriteDraftIf(target, ifMatch, data); err != nil {
			if errors.Is(err, gitrepo.ErrStale) {
				s.conflict(w, slug)
				return
			}
			s.log.Printf("api: save %s: %v", slug, err)
			writeErr(w, 500, "write failed")
			return
		}
		if commit {
			if err := s.repo.Commit(target, "save", userFrom(r)); err != nil {
				s.log.Printf("api: commit %s: %v", slug, err)
				writeErr(w, 500, "write failed")
				return
			}
		}
	}
	s.changed()
	warning := s.fire(r, "post-save", target, nil)
	p, _ := page.Parse(target, data)
	d := s.doc(p)
	if renamedLive {
		warning = joinWarnings(warning, s.rebuild(r, target))
	}
	d.Warning = warning
	writeJSON(w, 200, d)
}

// conflict answers a save whose etag is stale with 412 and the page as
// it is now, so the client can offer "reload theirs / overwrite with
// mine".
func (s *Server) conflict(w http.ResponseWriter, slug string) {
	raw, err := s.repo.Read(slug)
	if err != nil {
		writeErr(w, 412, "conflict")
		return
	}
	cur, err := page.Parse(slug, raw)
	if err != nil {
		writeErr(w, 412, "conflict")
		return
	}
	writeJSON(w, 412, map[string]any{"error": "conflict", "current": s.doc(cur)})
}

func (s *Server) handleDelete(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	if !page.ValidSlug(slug) {
		writeErr(w, 400, "invalid slug")
		return
	}
	// A page that was on the site has to come off it.
	wasLive := s.isLive(slug)
	may := mayFrom(r)
	switch {
	case !may.Delete:
		s.forbid(w, r, "this role may not delete a page")
		return
	case wasLive && !may.DeleteLive:
		s.forbid(w, r, "the page is on the site: deleting it takes it off, which a publisher must do")
		return
	}
	if msg := s.memberPageInUse(slug, "deleted"); msg != "" {
		writeErr(w, 409, msg)
		return
	}
	if err := s.repo.Delete(slug, userFrom(r)); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			writeErr(w, 404, "no such page")
			return
		}
		s.log.Printf("api: delete %s: %v", slug, err)
		writeErr(w, 500, "delete failed")
		return
	}
	s.changed()
	resp := map[string]any{"ok": true}
	if wasLive {
		if w := s.rebuild(r, slug); w != "" {
			resp["warning"] = w
		}
	}
	writeJSON(w, 200, resp)
}

// storedID is the ID a page has: its working copy's, or the live file's
// when the working copy has none.  "" for a page without one.
func (s *Server) storedID(slug string) string {
	for _, read := range []func(string) ([]byte, error){s.repo.ReadWorking, s.repo.ReadLive} {
		raw, err := read(slug)
		if err != nil {
			continue
		}
		if p, err := page.Parse(slug, raw); err == nil && p.Frontmatter.ID != "" {
			return p.Frontmatter.ID
		}
	}
	return ""
}

// idTakenBy names another page that carries id, or "".
func (s *Server) idTakenBy(id, slug string) (string, error) {
	if id == "" {
		return "", nil
	}
	ids, err := s.repo.IDs()
	if err != nil {
		return "", err
	}
	for _, other := range ids[id] {
		if other != slug {
			return other, nil
		}
	}
	return "", nil
}

// newID makes an ID no page has.  A collision of random UUIDs does not
// happen in practice; checking costs one look at the pages.
func (s *Server) newID() (string, error) {
	ids, err := s.repo.IDs()
	if err != nil {
		return "", err
	}
	for {
		if id := page.NewID(); len(ids[id]) == 0 {
			return id, nil
		}
	}
}

// isLive says whether a page is on the site: whether it has a live file.
func (s *Server) isLive(slug string) bool {
	st := s.repo.State(slug)
	return st == gitrepo.StatePublished || st == gitrepo.StateModified
}

// rebuild regenerates the site after a change to what is live, and fires
// post-build when that worked.  It answers the warning for the response,
// empty when the build worked or there is nothing to build: the git
// commit is the source of truth, and the site can always be rebuilt.
func (s *Server) rebuild(r *http.Request, slug string) string {
	if s.Rebuild == nil {
		return ""
	}
	user := userFrom(r)
	// The builds share a temporary directory next to the output, so
	// they take turns.
	s.rebuildMu.Lock()
	err := s.Rebuild(slug, user)
	s.rebuildMu.Unlock()
	if err != nil {
		s.log.Printf("api: rebuild after %s: %v", slug, err)
		return "site build failed: " + err.Error()
	}
	return s.fire(r, "post-build", slug, nil)
}

// accessProblem says why a page with these levels cannot be published,
// and the status to answer with; "" when it can.  The levels must be
// the site's, and the subscribe page must be public, since the web
// server sends a reader without a level there.
func (s *Server) accessProblem(slug string, access []string) (string, int) {
	if access == nil {
		// A public page needs nothing of site.yaml.
		return "", 0
	}
	site, err := config.Load(s.repo.Dir())
	if err != nil {
		return err.Error(), 500
	}
	// An add-on serves the restricted pages: the names are its own, and
	// its pre-publish hook says whether it knows them (scribe-addons(5)).
	// Its own pages, which visitors who are not signed in are sent to,
	// must be public.
	if a := s.restrictedAddon(); a != nil {
		for _, p := range a.Pages {
			if p.Slug == slug {
				return "this is the " + p.Role + " page of " + a.Name + ", which visitors who are not signed in are sent to: it must be public", 400
			}
		}
		return "", 0
	}
	if err := site.CheckAccess(access); err != nil {
		return err.Error(), 400
	}
	if role := site.MemberPageRole(slug); role != "" {
		return "this is the " + role + " page (site.yaml membership), which readers who are not signed in are sent to: it must be public", 400
	}
	return "", 0
}

// memberPageInUse says why a page membership names may not be taken
// off the site (done: "deleted", "unpublished"), or "" when it may.
// Only the license page is kept: the build needs it while membership
// is on, since scribe has no words for the agreement.  The others may
// go, and the build writes scribe's own words in their place.  A
// site.yaml that does not load is left to the build to report.
func (s *Server) memberPageInUse(slug, done string) string {
	site, err := config.Load(s.repo.Dir())
	if err != nil {
		return ""
	}
	for _, p := range site.MemberPages() {
		if p.Slug == slug && !p.CanBeBuiltin() {
			return "this is the " + p.Role + " page (site.yaml membership), which the site needs while membership is on: name another page there before this one is " + done
		}
	}
	return ""
}

func (s *Server) handleSetPublished(want bool) http.HandlerFunc {
	action := "publish"
	if !want {
		action = "unpublish"
	}
	return func(w http.ResponseWriter, r *http.Request) {
		if !mayFrom(r).Publish {
			s.forbid(w, r, "this role may not "+action+" a page")
			return
		}
		slug := r.PathValue("slug")
		cur, ok := s.load(w, r, slug)
		if !ok {
			return
		}
		// A level the site does not have would stop the build after the
		// publish was made: refuse it first, with the reason.  So would
		// an add-on's block the site cannot take.
		if want {
			if msg, code := s.addonProblem(slug, cur.Frontmatter); msg != "" {
				writeErr(w, code, msg)
				return
			}
			if msg, code := s.accessProblem(slug, cur.Frontmatter.Access); msg != "" {
				writeErr(w, code, msg)
				return
			}
		}
		// Two pages with one ID would share what add-ons keep for it:
		// a page copied by hand is not published until it has its own.
		if want {
			if other, err := s.idTakenBy(s.storedID(slug), slug); err != nil {
				s.log.Printf("api: publish %s: %v", slug, err)
				writeErr(w, 500, "lookup failed")
				return
			} else if other != "" {
				writeErr(w, 409, fmt.Sprintf("page %s has the same id as this one; give one of them a new id by hand", other))
				return
			}
		}
		if !want {
			if msg := s.memberPageInUse(slug, "unpublished"); msg != "" {
				writeErr(w, 409, msg)
				return
			}
		}
		user := userFrom(r)
		// The state before, for the hooks: a first publish is from
		// "draft".
		was := map[string]string{"SCRIBE_WAS": string(s.repo.State(slug))}
		if err := s.check(r, "pre-"+action, slug, was); err != nil {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
			return
		}
		// Publishing promotes the working copy to the live version;
		// unpublishing takes the live version off the site and keeps the
		// working copy.
		var err error
		if want {
			err = s.repo.Publish(slug, user)
		} else {
			err = s.repo.Unpublish(slug, user)
		}
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				writeErr(w, 404, "no such page")
				return
			}
			s.log.Printf("api: %s %s: %v", action, slug, err)
			writeErr(w, 500, "write failed")
			return
		}
		s.changed()
		etag, _ := s.repo.Etag(slug)
		resp := map[string]any{
			"slug": slug, "published": want, "etag": etag,
			"state": string(s.repo.State(slug)),
		}
		// A publish may have given the page its ID.
		if id := s.storedID(slug); id != "" {
			resp["id"] = id
		}
		warning := joinWarnings(s.rebuild(r, slug), s.fire(r, "post-"+action, slug, was))
		if warning != "" {
			resp["warning"] = warning
		}
		writeJSON(w, 200, resp)
	}
}

func (s *Server) handleAsset(w http.ResponseWriter, r *http.Request) {
	slug := r.URL.Query().Get("slug")
	if !page.ValidSlug(slug) {
		writeErr(w, 400, "invalid slug")
		return
	}
	if _, err := s.repo.Read(slug); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			writeErr(w, 404, "no such page")
		} else {
			writeErr(w, 500, "lookup failed")
		}
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxAssetBytes)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeErr(w, 413, "upload too large (max 10 MB)")
		} else {
			writeErr(w, 400, "multipart form with 'file' field required")
		}
		return
	}
	defer func() {
		if r.MultipartForm != nil {
			r.MultipartForm.RemoveAll()
		}
	}()
	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeErr(w, 400, "missing file field")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxAssetBytes+1))
	if err != nil || len(data) > maxAssetBytes {
		writeErr(w, 413, "upload too large (max 10 MB)")
		return
	}
	if len(data) == 0 {
		writeErr(w, 400, "empty file")
		return
	}
	ext := strings.ToLower(filepath.Ext(hdr.Filename))
	if !allowedAssetExt[ext] {
		writeErr(w, 400, "file type not allowed: "+ext)
		return
	}
	base := slugify(strings.TrimSuffix(hdr.Filename, filepath.Ext(hdr.Filename)))
	if len(base) > 40 {
		base = base[:40]
	}
	if base == "" {
		base = "image"
	}
	sum := sha256.Sum256(data)
	hash8 := hex.EncodeToString(sum[:4])
	name := hash8 + "-" + base + ext
	if err := s.repo.WriteAsset(slug, name, data, "asset", userFrom(r)); err != nil {
		s.log.Printf("api: asset %s/%s: %v", slug, name, err)
		writeErr(w, 500, "write failed")
		return
	}
	warning := s.fire(r, "post-asset-upload", slug,
		map[string]string{"SCRIBE_ASSET": "assets/" + slug + "/" + name})
	s.commitAssets(slug, "post-asset-upload", userFrom(r))
	resp := map[string]string{"path": "/assets/" + slug + "/" + name}
	if warning != "" {
		resp["warning"] = warning
	}
	writeJSON(w, 200, resp)
}

func decodeJSON(r *http.Request, v any, limit int64) error {
	if !isJSON(r) {
		return errors.New("the body must be sent as application/json")
	}
	r.Body = http.MaxBytesReader(nil, r.Body, limit)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(v); err != nil {
		if errors.Is(err, io.EOF) {
			return errors.New("empty body")
		}
		return err
	}
	return nil
}

// slugify lowercases and reduces a title to ^[a-z0-9-]+$ for slug generation.
func slugify(s string) string {
	var b strings.Builder
	prevDash := true
	for _, r := range strings.ToLower(s) {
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
	if len(out) > 55 { // leave room for -N uniquification within the 64 cap
		out = strings.Trim(out[:55], "-")
	}
	return out
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		// headers already sent; nothing useful left to do
		return
	}
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

// restrictedAddon answers the site's add-on that serves the restricted
// pages, nil when none does or the add-ons cannot be read (which the
// publish and the build refuse, through addonProblem).
func (s *Server) restrictedAddon() *addons.Addon {
	set, err := addons.Load(s.repo.Dir())
	if err != nil {
		return nil
	}
	return set.Restricted()
}

// addonProblem says why a page cannot be published for its add-ons
// (scribe-addons(5)): the add-ons cannot be read, one serves the
// restricted pages while site.yaml membership is on, or the page has a
// block the site cannot take.  Each would stop the build after it.
func (s *Server) addonProblem(slug string, fm page.Frontmatter) (string, int) {
	set, err := addons.Load(s.repo.Dir())
	if err != nil {
		return err.Error(), 500
	}
	if a := set.Restricted(); a != nil {
		if site, err := config.Load(s.repo.Dir()); err == nil && site.MembershipOn() {
			return "addons/" + a.Name + " serves the restricted pages, and site.yaml membership is on: one of the two", 500
		}
	}
	if err := set.CheckBlocks(fm); err != nil {
		return "pages/" + slug + ".md: " + err.Error(), 400
	}
	return "", 0
}
