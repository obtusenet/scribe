// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// Command scribe-members is the member service of a scribe site
// (scribe-members(8)): who is a member, at which level, and what they
// have agreed to and asked for.  Signet authenticates; this decides.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/obtusenet/scribe/internal/auth"
	"github.com/obtusenet/scribe/internal/config"
	"github.com/obtusenet/scribe/internal/members"
	"github.com/obtusenet/scribe/internal/page"
	"github.com/obtusenet/scribe/internal/serve"
	"github.com/obtusenet/scribe/internal/version"
)

func usage() {
	fmt.Fprintf(os.Stderr, `usage: scribe-members <command> [options]

commands:
  serve [--config FILE]   answer the web server and the site's pages
  check [--config FILE]   read the configuration, site.yaml and the database, and say what is wrong
  mail-publish [--config FILE]
                          mail the members about the page a post-publish hook is told of
  version                 print the version

The configuration is %s unless --config names another
(scribe-members(8)).
`, members.DefaultConfig)
	os.Exit(2)
}

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	switch os.Args[1] {
	case "version", "--version", "-V":
		fmt.Println("scribe-members " + version.Version)
	case "serve", "check":
		fs := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
		path := fs.String("config", members.DefaultConfig, "the configuration file")
		fs.Parse(os.Args[2:])
		svc, listen, err := setup(*path)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		defer svc.Store.Close()
		if os.Args[1] == "check" {
			fmt.Println("scribe-members: the configuration, site.yaml and the database are good")
			return
		}
		svc.Log.Printf("scribe-members %s: %s on %s (%s)", version.Version, svc.Content, listen, serve.ProtocolFor(listen))
		go svc.RunMail(ctx, mailEvery)
		if err := serve.Run(ctx, listen, svc); err != nil {
			svc.Log.Fatalf("scribe-members: %v", err)
		}
	case "mail-publish":
		fs := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
		path := fs.String("config", members.DefaultConfig, "the configuration file")
		fs.Parse(os.Args[2:])
		os.Exit(mailPublish(ctx, *path))
	default:
		usage()
	}
}

// mailEvery is how often the service sends what the mail queue has
// due: messages to send again, and any mail-publish left.
const mailEvery = 30 * time.Second

// mailPublish mails the members about the page in a post-publish hook's
// environment (scribe-hooks(8)): SCRIBE_SLUG, SCRIBE_TITLE,
// SCRIBE_DESCRIPTION, SCRIBE_URL and SCRIBE_REACH, when the page's type
// is one site.yaml's membership: mail: types names and it has no nomail
// flag.  It queues the messages and sends them, and says what became of
// them; one that failed for good is told on the standard error, and the
// exit status is 1.  One that may go later is left to the service.
func mailPublish(ctx context.Context, path string) int {
	cfg, err := members.LoadConfig(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	site, err := config.Load(cfg.Content)
	if err != nil {
		fmt.Fprintf(os.Stderr, "scribe-members: %v\n", err)
		return 1
	}
	if !site.MembershipOn() {
		fmt.Println("scribe-members: membership is off: nobody mailed")
		return 0
	}
	slug := os.Getenv("SCRIBE_SLUG")
	if slug == "" {
		fmt.Fprintln(os.Stderr, "scribe-members: mail-publish: SCRIBE_SLUG is not set: run it from a post-publish hook")
		return 1
	}
	// What is mailed is the page as it is published.
	raw, err := os.ReadFile(filepath.Join(cfg.Content, "pages", slug+".md"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "scribe-members: mail-publish: %v\n", err)
		return 1
	}
	pg, err := page.Parse(slug, raw)
	if err != nil {
		fmt.Fprintf(os.Stderr, "scribe-members: mail-publish: %v\n", err)
		return 1
	}
	typ := pg.Frontmatter.Template
	if typ == "" {
		typ = "page"
	}
	switch {
	case !site.MailsType(typ):
		fmt.Printf("scribe-members: %s is not mailed: its type %q is not in site.yaml's membership: mail: types\n", slug, typ)
		return 0
	case slices.Contains(pg.Frontmatter.Flags, config.NoMailFlag):
		fmt.Printf("scribe-members: %s is not mailed: it has the flag %s\n", slug, config.NoMailFlag)
		return 0
	}
	prov, err := members.NewProvider(cfg.Mail)
	if err != nil {
		fmt.Fprintf(os.Stderr, "scribe-members: %v\n", err)
		return 1
	}
	store, err := members.Open(cfg.Database)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer store.Close()
	// The publish: the page and the text it was published with, so
	// that a hook run twice mails nobody twice.
	sum := sha256.Sum256(raw)
	key := slug + ":" + hex.EncodeToString(sum[:16])
	p := members.Published{
		Slug:        slug,
		Title:       os.Getenv("SCRIBE_TITLE"),
		Description: os.Getenv("SCRIBE_DESCRIPTION"),
		URL:         os.Getenv("SCRIBE_URL"),
		Reach:       strings.Fields(os.Getenv("SCRIBE_REACH")),
	}
	d := members.MailPublished(ctx, store, cfg.Content, site, cfg.Mail, prov, key, p, time.Now())
	for _, e := range d.Errors {
		fmt.Fprintln(os.Stderr, "scribe-members:", e)
	}
	fmt.Printf("scribe-members: %s: queued %d, sent %d, to send again %d, failed %d (%s)\n",
		slug, d.Queued, d.Sent, d.Retrying, d.Failed, prov.Name())
	if d.Failed > 0 || len(d.Errors) > d.Retrying {
		return 1
	}
	return 0
}

// setup reads the configuration, opens the database and checks site.yaml,
// so that a mistake shows when the service starts, not on the first
// request.
func setup(path string) (*members.Service, string, error) {
	cfg, err := members.LoadConfig(path)
	if err != nil {
		return nil, "", err
	}
	site, err := config.Load(cfg.Content)
	if err != nil {
		return nil, "", fmt.Errorf("scribe-members: %w", err)
	}
	logger := log.New(os.Stderr, "", log.LstdFlags)
	for _, w := range site.Warnings {
		logger.Printf("scribe-members: %s", w)
	}
	if !site.MembershipOn() {
		logger.Printf("scribe-members: membership is off in %s/site.yaml: every request is refused until it is on", cfg.Content)
	}
	key, err := cfg.Signet.APIKey()
	if err != nil {
		return nil, "", fmt.Errorf("scribe-members: %w", err)
	}
	store, err := members.Open(cfg.Database)
	if err != nil {
		return nil, "", err
	}
	v := auth.New(cfg.Signet.ValidateURL, cfg.Signet.Cookie, key, cfg.Signet.Timeout, cfg.Signet.CacheFor(), cfg.Signet.VerifiesTLS())
	prov, err := members.NewProvider(cfg.Mail)
	if err != nil {
		store.Close()
		return nil, "", fmt.Errorf("scribe-members: %w", err)
	}
	svc := &members.Service{Content: cfg.Content, Out: cfg.Out, Store: store, Signet: v, Log: logger,
		Mail: cfg.Mail, Provider: prov}
	if a := cfg.Admin; a != nil {
		akey, err := a.APIKey()
		if err != nil {
			store.Close()
			return nil, "", fmt.Errorf("scribe-members: %w", err)
		}
		svc.Admins = auth.New(a.ValidateURL, a.Cookie, akey, a.Timeout, a.CacheFor(), a.VerifiesTLS())
		svc.AdminLogin = a.Login
	}
	return svc, cfg.Listen, nil
}
