// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package main

import (
	"testing"

	"github.com/obtusenet/scribe/internal/config"
	"github.com/obtusenet/scribe/internal/serve"
)

func TestServeFlagsLeaveTheFileAlone(t *testing.T) {
	cfg := config.Server{Listen: "127.0.0.1:8080", Content: "content"}
	if err := applyServeFlags(&cfg, serveFlags{}); err != nil {
		t.Fatal(err)
	}
	if cfg.Listen != "127.0.0.1:8080" {
		t.Errorf("listen = %q, want the one from the file", cfg.Listen)
	}
	if cfg.Content != "content" {
		t.Errorf("content = %q", cfg.Content)
	}
}

// The listen flag is the only address flag, and its shape decides the
// protocol: a socket path is FastCGI.
func TestServeFlagsListenToASocketIsFastCGI(t *testing.T) {
	cfg := config.Server{Listen: "127.0.0.1:8080"}
	if err := applyServeFlags(&cfg, serveFlags{listen: "/var/run/scribe/fcgi.sock"}); err != nil {
		t.Fatal(err)
	}
	if cfg.Listen != "/var/run/scribe/fcgi.sock" {
		t.Errorf("listen = %q", cfg.Listen)
	}
	if cfg.Protocol() != serve.ProtocolFastCGI {
		t.Errorf("the protocol is %v, want FastCGI", cfg.Protocol())
	}
}

// And a TCP address is HTTP.
func TestServeFlagsListenToAnAddressIsHTTP(t *testing.T) {
	cfg := config.Server{Listen: "/var/run/scribe/fcgi.sock"}
	if err := applyServeFlags(&cfg, serveFlags{listen: "127.0.0.1:9090"}); err != nil {
		t.Fatal(err)
	}
	if cfg.Listen != "127.0.0.1:9090" {
		t.Errorf("listen = %q", cfg.Listen)
	}
	if cfg.Protocol() != serve.ProtocolHTTP {
		t.Errorf("the protocol is %v, want HTTP", cfg.Protocol())
	}
}

// The other flags override the file the way they always did.
func TestServeFlagsOverrideTheOtherSettings(t *testing.T) {
	cfg := config.Server{Content: "content", Out: "out", DevUser: "alice"}
	err := applyServeFlags(&cfg, serveFlags{
		content:      "elsewhere",
		out:          "site-out",
		devUser:      "bob",
		authRedirect: "https://login.example.com/signin",
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Content != "elsewhere" {
		t.Errorf("content = %q", cfg.Content)
	}
	if cfg.Out != "site-out" {
		t.Errorf("out = %q", cfg.Out)
	}
	if cfg.DevUser != "bob" {
		t.Errorf("dev_user = %q", cfg.DevUser)
	}
	if cfg.Auth.Redirect != "https://login.example.com/signin" {
		t.Errorf("auth.redirect = %q", cfg.Auth.Redirect)
	}
}

// An empty flag is not the same thing as one that was given, so a flag
// that was not given does not clear the file.
func TestServeFlagsLeaveTheFileAloneWhenTheFlagIsEmpty(t *testing.T) {
	cfg := config.Server{Listen: "/var/run/scribe/fcgi.sock", Content: "content"}
	if err := applyServeFlags(&cfg, serveFlags{listen: ""}); err != nil {
		t.Fatal(err)
	}
	if cfg.Listen != "/var/run/scribe/fcgi.sock" {
		t.Errorf("listen = %q, want the one from the file", cfg.Listen)
	}
}
