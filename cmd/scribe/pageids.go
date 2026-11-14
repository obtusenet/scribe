// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// `scribe page-ids`: give an ID to every page that lacks one, for the
// pages from before scribe gave them.

package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/obtusenet/scribe/internal/gitrepo"
)

// pageIDs runs the command and returns the exit status.
func pageIDs(argv []string) int {
	return runPageIDs(argv, os.Stdout, os.Stderr)
}

func runPageIDs(argv []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("page-ids", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintf(stderr, "usage: scribe page-ids [flags] [dir]\n\n")
		fmt.Fprintf(stderr, "Give an ID to every page in pages/ and drafts/ that has none, in one\n")
		fmt.Fprintf(stderr, "commit, and print \"slug id\" for each.  A page's working copy and live\n")
		fmt.Fprintf(stderr, "file get the same ID.  An ID a page has is never changed.\n\n")
		fs.PrintDefaults()
	}
	content := fs.String("content", "", "content repo directory (default: "+defaultContentDir+")")
	dryRun := fs.Bool("dry-run", false, "print what would be given, and write nothing")
	if err := fs.Parse(argv); err != nil {
		return 2
	}
	given := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "content" {
			given = true
		}
	})
	dir, err := contentDirArg("page-ids", *content, given, fs.Args())
	if err != nil {
		fmt.Fprintln(stderr, "scribe", err)
		return 2
	}
	repo, err := gitrepo.Open(dir)
	if err != nil {
		fmt.Fprintln(stderr, "scribe page-ids:", err)
		return 1
	}
	user := os.Getenv("USER")
	if user == "" {
		user = "scribe"
	}
	assigned, err := repo.GiveIDs(user, *dryRun)
	if err != nil {
		fmt.Fprintln(stderr, "scribe page-ids:", err)
		return 1
	}
	for _, a := range assigned {
		fmt.Fprintf(stdout, "%s %s\n", a.Slug, a.ID)
	}
	return 0
}
