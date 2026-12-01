// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// Command scribe-members is the member service of a scribe site
// (scribe-members(8)): who is a member, at which level, and what they
// have agreed to and asked for.  Signet authenticates; this decides.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/obtusenet/scribe/internal/auth"
	"github.com/obtusenet/scribe/internal/config"
	"github.com/obtusenet/scribe/internal/members"
	"github.com/obtusenet/scribe/internal/serve"
	"github.com/obtusenet/scribe/internal/version"
)

func usage() {
	fmt.Fprintf(os.Stderr, `usage: scribe-members <command> [options]

commands:
  serve [--config FILE]   answer the web server and the site's pages
  check [--config FILE]   read the configuration, site.yaml and the database, and say what is wrong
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
		if err := serve.Run(ctx, listen, svc); err != nil {
			svc.Log.Fatalf("scribe-members: %v", err)
		}
	default:
		usage()
	}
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
	return &members.Service{Content: cfg.Content, Out: cfg.Out, Store: store, Signet: v, Log: logger}, cfg.Listen, nil
}
