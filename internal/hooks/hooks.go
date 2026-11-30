// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package hooks

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// DefaultTimeout bounds how long a post-* hook may run.
const DefaultTimeout = 5 * time.Minute

// DefaultPreTimeout bounds how long a pre-* hook may run: the user is
// waiting on it.
const DefaultPreTimeout = time.Minute

// maxOutput is how much of a hook's output is kept for a refusal or a
// warning; all of it goes to the log.
const maxOutput = 4096

// Runner executes content/hooks/<event> executables per the hook contract
// (scribe-hooks(8)): cwd = content repo, context via SCRIBE_* env vars,
// combined output to the app log.
//
// A post-* hook observes and extends: one that fails or hangs cannot
// undo or block the operation that fired it beyond its timeout; its
// failure is logged and reported to the caller, which tells the user.
// A pre-* hook decides: Run's error is the refusal.
type Runner struct {
	contentDir string
	out        string
	log        *log.Logger
	// Timeout bounds a post-* hook; PreTimeout a pre-* hook.
	Timeout    time.Duration
	PreTimeout time.Duration
}

// New makes a runner for the hooks of contentDir.  Both paths are made
// absolute here: a hook runs in the content directory, so a relative
// path (scribe serve --content content) would name neither the hook nor,
// in SCRIBE_CONTENT and SCRIBE_OUT, the directories from there.
func New(contentDir, out string, logger *log.Logger) *Runner {
	return &Runner{contentDir: absolute(contentDir), out: absolute(out), log: logger,
		Timeout: DefaultTimeout, PreTimeout: DefaultPreTimeout}
}

// absolute is p made absolute, or p as it is if that fails or p is empty.
func absolute(p string) string {
	if p == "" {
		return p
	}
	if a, err := filepath.Abs(p); err == nil {
		return a
	}
	return p
}

// Event is what a hook is told about.
type Event struct {
	// Name is the event: "pre-publish", "post-save", ...
	Name string
	// Slug is the page, empty for a build.
	Slug string
	// User and Role are who caused the event.
	User string
	Role string
	// Env is what this event adds (SCRIBE_PAGE, SCRIBE_ASSET, ...):
	// names to values.  An empty value is left out.
	Env map[string]string
}

// IsPre says whether the event is one whose hook may refuse.
func IsPre(name string) bool { return strings.HasPrefix(name, "pre-") }

// Failure is a hook that did not succeed.
type Failure struct {
	Event string
	// Reason is why: "exit status 1", "killed after 1m0s", "not
	// executable", ...
	Reason string
	// Output is what it printed, trimmed, at most maxOutput bytes.
	Output string
}

func (f *Failure) Error() string {
	if f.Output != "" {
		return f.Event + ": " + f.Output
	}
	return f.Event + " failed: " + f.Reason
}

// Warning is the failure told to the user after a post-* hook: short,
// since the output is in the log.
func (f *Failure) Warning() string { return f.Event + " failed: " + f.Reason }

// Exists says whether there is a file for the event in the hooks
// directory, runnable or not.
func (r *Runner) Exists(name string) bool {
	_, err := os.Stat(filepath.Join(r.contentDir, "hooks", name))
	return err == nil
}

// Run runs content/hooks/<event> if it exists.  No hook is a success.
// Anything else that does not exit 0 — not a regular executable file,
// a non-zero exit, killed at its timeout — is a *Failure, and logged.
func (r *Runner) Run(e Event) error {
	path := filepath.Join(r.contentDir, "hooks", e.Name)
	st, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return r.failed(e, err.Error(), nil)
	}
	if !st.Mode().IsRegular() || st.Mode()&0o111 == 0 {
		return r.failed(e, "not executable", nil)
	}

	timeout := r.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	if IsPre(e.Name) {
		timeout = r.PreTimeout
		if timeout <= 0 {
			timeout = DefaultPreTimeout
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, path)
	// Killed shells can leave children holding the output pipes open;
	// WaitDelay guarantees Run itself never exceeds timeout+2s.
	cmd.WaitDelay = 2 * time.Second
	cmd.Dir = r.contentDir
	cmd.Env = append(inherited(),
		"SCRIBE_EVENT="+e.Name,
		"SCRIBE_SLUG="+e.Slug,
		"SCRIBE_USER="+e.User,
		"SCRIBE_ROLE="+e.Role,
		"SCRIBE_CONTENT="+r.contentDir,
		"SCRIBE_OUT="+r.out,
	)
	names := make([]string, 0, len(e.Env))
	for k := range e.Env {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		if v := e.Env[k]; v != "" {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}
	out, err := cmd.CombinedOutput()
	out = bytes.TrimSpace(out)
	if err != nil {
		reason := err.Error()
		if ctx.Err() == context.DeadlineExceeded {
			reason = fmt.Sprintf("killed after %v", timeout)
		}
		return r.failed(e, reason, out)
	}
	if len(out) > 0 {
		r.log.Printf("hooks: %s: %s", e.Name, out)
	}
	return nil
}

func (r *Runner) failed(e Event, reason string, out []byte) error {
	if len(out) > 0 {
		r.log.Printf("hooks: %s: %s", e.Name, out)
	}
	what := "failed (the operation went on)"
	if IsPre(e.Name) {
		what = "refused"
	}
	r.log.Printf("hooks: %s %s: %s, for %s (%s), page %q", e.Name, what, reason, e.User, e.Role, e.Slug)
	f := &Failure{Event: e.Name, Reason: reason, Output: string(out)}
	if len(out) > maxOutput {
		f.Output = strings.ToValidUTF8(string(out[:maxOutput]), "") + "…"
	}
	return f
}

// Fire runs a post-* hook and returns what to tell the user if it
// failed, or "".
func (r *Runner) Fire(e Event) string {
	if err := r.Run(e); err != nil {
		if f, ok := err.(*Failure); ok {
			return f.Warning()
		}
		return e.Name + " failed: " + err.Error()
	}
	return ""
}

// inherited is scribe's environment for a hook, less any SCRIBE_*
// variable: those are the event's, and one unset (SCRIBE_ACCESS for a
// public page) must not be found set by scribe's own environment.
func inherited() []string {
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "SCRIBE_") {
			env = append(env, kv)
		}
	}
	return env
}
