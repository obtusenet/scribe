// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// Command scribe is a combined WYSIWYG editor API server (serve), static
// site builder (build), and content-repo scaffolder (init).
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/obtusenet/scribe/internal/api"
	"github.com/obtusenet/scribe/internal/apps"
	"github.com/obtusenet/scribe/internal/auth"
	"github.com/obtusenet/scribe/internal/build"
	"github.com/obtusenet/scribe/internal/config"
	"github.com/obtusenet/scribe/internal/gitrepo"
	"github.com/obtusenet/scribe/internal/hooks"
	"github.com/obtusenet/scribe/internal/scaffold"
	"github.com/obtusenet/scribe/internal/serve"
	"github.com/obtusenet/scribe/internal/version"
	"github.com/obtusenet/scribe/internal/webui"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	// The server stops when this is cancelled, which is what a signal
	// does.  Without it the only way out is to kill the process, and
	// the socket it is listening on is left behind.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	switch os.Args[1] {
	case "version", "--version", "-V":
		fmt.Println("scribe " + version.Version)
	case "build":
		fs := flag.NewFlagSet("build", flag.ExitOnError)
		content := fs.String("content", "content", "content repo directory")
		out := fs.String("out", "", "output directory (default: output_dir in site.yaml, relative to the content repo)")
		fs.Parse(os.Args[2:])
		resolved := resolveOut(*content, *out)
		if err := build.Run(*content, resolved); err != nil {
			fmt.Fprintln(os.Stderr, "scribe build:", err)
			os.Exit(1)
		}
		ev := hooks.Event{Name: "post-build", Env: map[string]string{}}
		if site, err := config.Load(*content); err == nil {
			ev.Env["SCRIBE_LEVELS"] = site.LevelsEnv()
			if v := site.MembershipEnv(); v != "" {
				ev.Env["SCRIBE_MEMBERSHIP"] = v
			}
			if v := site.MembersDirEnv(); v != "" {
				ev.Env["SCRIBE_MEMBERS"] = v
			}
		}
		if w := hooks.New(*content, resolved, log.Default()).Fire(ev); w != "" {
			// The site is built: a hook that failed is told, not fatal.
			fmt.Fprintln(os.Stderr, "scribe build:", w)
		}
	case "serve":
		fs := flag.NewFlagSet("serve", flag.ExitOnError)
		fs.Usage = func() {
			fmt.Fprintf(fs.Output(), "usage: scribe serve [flags]\n\n")
			fmt.Fprintf(fs.Output(), "Serve the editor and the API.  The proxy in front of it authenticates\n")
			fmt.Fprintf(fs.Output(), "the user and sends the name in X-Forwarded-User.\n\n")
			fmt.Fprintf(fs.Output(), "The listen address decides the protocol: a host and a port answers HTTP,\n")
			fmt.Fprintf(fs.Output(), "and a path that starts with a slash is a Unix socket answering FastCGI.\n\n")
			fmt.Fprintf(fs.Output(), "The settings live in %s; a flag overrides one of them.\n\n", config.ServerConfigName)
			fs.PrintDefaults()
		}
		configPath := fs.String("config", "", "the server configuration file (default: "+config.ServerConfigName+" in the content directory)")
		content := fs.String("content", "", "content repo directory")
		listen := fs.String("listen", "", "address to serve on: host:port for HTTP, /path for a FastCGI Unix socket (keep a TCP address on localhost; auth happens at the proxy)")
		out := fs.String("out", "", "site output dir for publish builds (default: output_dir in site.yaml)")
		devUser := fs.String("dev-user", "", "DEVELOPMENT ONLY: identity to use when the proxy sends no X-Forwarded-User header")
		authRedirect := fs.String("auth-redirect", "", "where to send a request that has no X-Forwarded-User header (your login page)")
		fs.Parse(os.Args[2:])

		// The file holds the settings; a flag overrides one of them.
		cfg, configAt, err := config.LoadServerAt(*content, *configPath)
		if err != nil {
			log.Fatalf("scribe serve: %v", err)
		}
		// A path in the file that is not absolute is taken to be
		// relative to the file itself, so a configuration and the
		// things it names can be moved together.
		cfg.ResolvePaths(configAt)
		// The flags override the file.
		if err := applyServeFlags(&cfg, serveFlags{
			listen:       *listen,
			content:      *content,
			out:          *out,
			devUser:      *devUser,
			authRedirect: *authRedirect,
		}); err != nil {
			log.Fatalf("%v", err)
		}
		if err := cfg.Validate(); err != nil {
			log.Fatalf("scribe serve: %v", err)
		}

		repo, err := gitrepo.Open(cfg.Content)
		if err != nil {
			log.Fatalf("scribe serve: %v (create one with: scribe init <dir>)", err)
		}
		srv := api.New(repo, log.Default())
		srv.BasePath = cfg.BasePath
		// The apps bar's drop-ins, read now and when they change; what
		// is wrong with one is logged, and it is left out.
		srv.Apps = apps.NewDir(cfg.Apps, func(m string) { log.Printf("scribe serve: %s", m) })
		if n := len(srv.Apps.Apps()); n > 0 {
			log.Printf("scribe serve: %d app(s) in the bar, from %s", n, cfg.Apps)
		}
		if cfg.DevUser != "" {
			log.Printf("WARNING: --dev-user %q is set: every request is treated as that user, "+
				"authentication is bypassed. NEVER use this on a reachable host.", cfg.DevUser)
			srv.DevUser = cfg.DevUser
		}
		if cfg.Auth.Redirect != "" {
			if err := api.ValidateRedirect(cfg.Auth.Redirect); err != nil {
				log.Fatalf("scribe serve: auth.redirect %q: %v", cfg.Auth.Redirect, err)
			}
			srv.AuthRedirect = cfg.Auth.Redirect
		}
		if cfg.Auth.ValidateURL != "" {
			key, err := cfg.Auth.APIKey()
			if err != nil {
				log.Fatalf("scribe serve: %v", err)
			}
			srv.Validator = auth.New(cfg.Auth.ValidateURL, cfg.Auth.Cookie, key,
				cfg.Auth.ValidateTimeout, cfg.Auth.Cache, cfg.Auth.VerifiesTLS())
			srv.Validator.Log = log.Printf
			log.Printf("scribe serve: the session cookie %q is checked against %s, as the client whose key is in %s",
				cfg.Auth.Cookie, cfg.Auth.ValidateURL, cfg.Auth.APIKeyFile)
			if !cfg.Auth.VerifiesTLS() {
				log.Printf("scribe serve: auth.verify_tls is no: the certificate of the backend is taken on trust")
			}
		}
		resolved := resolveOut(cfg.Content, cfg.Out)
		// Said at the start as well as on every build, so a key that is
		// ignored shows before the first publish.
		if site, err := config.Load(cfg.Content); err == nil {
			for _, w := range site.Warnings {
				log.Printf("scribe serve: %s", w)
			}
		}
		srv.Hooks = hooks.New(cfg.Content, resolved, log.Default())
		srv.Hooks.PreTimeout = cfg.Hooks.PreTimeout
		if resolved != "" {
			srv.Rebuild = func(slug, user string) error {
				return build.Run(cfg.Content, resolved)
			}
		}
		// The account page is signet's: without signet there is none
		// to link to.
		account := ""
		if cfg.Auth.ValidateURL != "" {
			account = cfg.Auth.Account
		}
		if ui, err := webui.HandlerWith(webui.Options{Base: cfg.BasePath, Logout: cfg.Auth.Logout, Account: account}); err != nil {
			log.Printf("scribe serve: editor client unavailable: %v", err)
		} else {
			srv.UI = ui
		}
		// The address decides the protocol: a TCP address is the HTTP
		// server, and a path that starts with a slash is a FastCGI
		// Unix socket.  There is no second setting to disagree with it.
		log.Printf("scribe serve: %s on %s (%s) (base %q, site out: %q, publish rebuild %v)",
			cfg.Content, cfg.Listen, cfg.Protocol(), cfg.BasePath, resolved, srv.Rebuild != nil)
		if err := serve.Run(ctx, cfg.Listen, srv.Handler()); err != nil {
			log.Fatalf("scribe serve: %v", err)
		}
	case "init":
		fs := flag.NewFlagSet("init", flag.ExitOnError)
		fs.Usage = func() {
			fmt.Fprintf(fs.Output(), "usage: scribe init [flags] [dir]\n\n")
			fmt.Fprintf(fs.Output(), "Create a content repository: the layout, the basic theme, a\n")
			fmt.Fprintf(fs.Output(), "sample page and an initial git commit.\n\n")
			fmt.Fprintf(fs.Output(), "The directory can be named with --content, or given as the one\n")
			fmt.Fprintf(fs.Output(), "argument.  Without either, it is %q in the current directory.\n\n", defaultContentDir)
			fs.PrintDefaults()
		}
		force := fs.Bool("force", false, "overwrite a non-empty directory")
		content := fs.String("content", "", "content repo directory (default: "+defaultContentDir+")")
		fs.Parse(os.Args[2:])
		// An empty flag and an unset flag are not the same thing, so
		// ask whether it was given at all.
		flagGiven := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "content" {
				flagGiven = true
			}
		})
		dir, err := initDir(*content, flagGiven, fs.Args())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := scaffold.Run(dir, *force); err != nil {
			fmt.Fprintln(os.Stderr, "scribe init:", err)
			os.Exit(1)
		}
		fmt.Printf("scaffolded content repo at %s\n", dir)
		fmt.Printf("the theme %q was installed; to use another, copy it into themes/ and set theme: in site.yaml (see scribe-themes(5))\n", scaffold.Theme)
	case "page-ids":
		os.Exit(pageIDs(os.Args[2:]))
	default:
		usage()
	}
}

// resolveOut mirrors build.Run's fallback: explicit --out wins (relative to
// the current directory), then output_dir from site.yaml (relative to the
// content repo), else empty (no site building configured).
func resolveOut(contentDir, flagOut string) string {
	if flagOut != "" {
		return flagOut
	}
	if cfg, err := config.Load(contentDir); err == nil {
		return cfg.OutputPath(contentDir)
	}
	return ""
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: scribe <serve|build|init|page-ids|version>")
	os.Exit(2)
}
