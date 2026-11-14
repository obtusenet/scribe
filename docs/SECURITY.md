# Security policy

Scribe writes to a git repository and to the files a web server serves,
on behalf of whoever it believes is signed in.  A flaw in it can let
someone change a website.  Please report a suspected vulnerability
privately.

## Reporting

Send mail to **code@obtusenet.com** with "scribe security" in the
subject.  Include:

- the version (`scribe version`) and how it is deployed: the proxy, the
  transport (HTTP or FastCGI), and whether Signet checks the sessions;
- what an attacker can do, and the steps or a test that shows it;
- whether you want to be credited, and how.

Don't open a public issue or pull request for a vulnerability until a
fix is released.

GitHub's private vulnerability reporting ("Report a vulnerability" on
the Security tab), if the repository has it switched on, works too.

## What to expect

- An acknowledgement within 7 days.
- An assessment within 30 days: whether it is a vulnerability, how
  severe it is, and the plan for it.
- A fix in a new release.  The release notes describe the problem, with
  credit if you want it, once the fix is out.

A coordinated disclosure date can be agreed.  Without one, details are
published when the fix is released, or 90 days after the report,
whichever is first.

## Supported versions

Only the latest release gets security fixes.  Scribe is pre-1.0 and has
no long-term branches.

## Go and its standard library

The Go that compiles scribe decides which standard-library fixes a
binary has, and a binary keeps the library it was built with.  The
minimum is the `go` line in `go.mod`; the OpenBSD, FreeBSD and Debian
packages are built with their system's Go, and the Docker image with
the Go of its build stage.  Building from source with a current Go is
the way to get a fix before the packages are rebuilt.

## In scope

- Scribe's code, the editor's client, and the packaging in
  `packaging/`.
- The example configurations in `examples/web-servers/` and `packaging/docker/`, the
  example hooks in `examples/hooks/` and the claims hook in
  `examples/signet/`, where a deployment that follows them would be
  exposed.
- The shipped themes in `examples/themes/`, for anything that would let
  a page's content run script on the published site.

## Out of scope

- A deployment that ignores the documentation.  For example:
  - a TCP `listen` address reachable by anyone but the proxy: scribe
    trusts `X-Forwarded-User` completely (`scribe-serve(8)`);
  - `--dev-user` on a reachable host;
  - a proxy that passes a client's own `X-Forwarded-User` through;
  - a readable Signet API key file (scribe refuses to start with one).
- Hooks and themes written by the site's administrator: they run with
  scribe's rights by design.
- Vulnerabilities in Go, its standard library, git or a dependency,
  unless scribe uses it in a way that makes it exploitable.  Report
  those upstream.

## The code was written by AI

Scribe was written by an AI model under a person's direction (see
`README.md`).  Review it accordingly.  Reports are welcome even when
they're uncertain.

<!-- Copyright (c) 2026 Obtuse Networking LLC
     SPDX-License-Identifier: MIT -->
