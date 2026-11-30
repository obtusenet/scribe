// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package hooks

import (
	"bytes"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func TestFireEnvAndStdout(t *testing.T) {
	dir := t.TempDir()
	art := filepath.Join(dir, "art.txt")
	writeFile(t, filepath.Join(dir, "hooks", "post-publish"),
		"#!/bin/sh\n"+
			"echo \"event=$SCRIBE_EVENT slug=$SCRIBE_SLUG user=$SCRIBE_USER role=$SCRIBE_ROLE out=$SCRIBE_OUT was=$SCRIBE_WAS empty=${SCRIBE_EMPTY-unset}\" >> "+art+"\n"+
			"echo hello-from-hook\n", 0o755)
	var logBuf bytes.Buffer
	r := New(dir, "/tmp/out", log.New(&logBuf, "", 0))
	if w := r.Fire(Event{Name: "post-publish", Slug: "my-page", User: "alice", Role: "editor",
		Env: map[string]string{"SCRIBE_WAS": "draft", "SCRIBE_EMPTY": ""}}); w != "" {
		t.Errorf("warning %q for a hook that succeeded", w)
	}

	got, err := os.ReadFile(art)
	if err != nil {
		t.Fatalf("hook did not run: %v", err)
	}
	want := "event=post-publish slug=my-page user=alice role=editor out=/tmp/out was=draft empty=unset"
	if strings.TrimSpace(string(got)) != want {
		t.Errorf("env dump = %q, want %q", got, want)
	}
	if !strings.Contains(logBuf.String(), "hello-from-hook") {
		t.Errorf("hook stdout must land in app log: %q", logBuf.String())
	}
}

func TestFireMissingIsSilent(t *testing.T) {
	dir := t.TempDir()
	var logBuf bytes.Buffer
	r := New(dir, "", log.New(&logBuf, "", 0))
	for _, name := range []string{"post-save", "pre-publish"} {
		if err := r.Run(Event{Name: name, Slug: "s", User: "u"}); err != nil {
			t.Errorf("%s: no hook is a success, got %v", name, err)
		}
	}
	if logBuf.Len() != 0 {
		t.Errorf("missing hook should be a no-op, logged %q", logBuf.String())
	}
}

func TestFireNotExecutableWarns(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "hooks", "post-save"), "#!/bin/sh\ntrue\n", 0o644)
	var logBuf bytes.Buffer
	w := New(dir, "", log.New(&logBuf, "", 0)).Fire(Event{Name: "post-save", Slug: "s", User: "u"})
	if !strings.Contains(logBuf.String(), "not executable") {
		t.Errorf("expected it logged, got %q", logBuf.String())
	}
	if w != "post-save failed: not executable" {
		t.Errorf("warning = %q", w)
	}
}

// A post-* hook that fails cannot undo the operation, but the user is
// told, in short: the output is in the log.
func TestFireFailureIsToldAndLogged(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "hooks", "post-publish"), "#!/bin/sh\necho mail server down\nexit 3\n", 0o755)
	var logBuf bytes.Buffer
	w := New(dir, "", log.New(&logBuf, "", 0)).Fire(Event{Name: "post-publish", Slug: "s", User: "u"})
	if !strings.Contains(logBuf.String(), "exit status 3") || !strings.Contains(logBuf.String(), "mail server down") {
		t.Errorf("failing hook must be logged with its output: %q", logBuf.String())
	}
	if w != "post-publish failed: exit status 3" {
		t.Errorf("warning = %q", w)
	}
}

func TestFireTimeout(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "hooks", "post-publish"), "#!/bin/sh\nsleep 30\n", 0o755)
	var logBuf bytes.Buffer
	r := New(dir, "", log.New(&logBuf, "", 0))
	r.Timeout = 200 * time.Millisecond
	done := make(chan string)
	go func() { done <- r.Fire(Event{Name: "post-publish", Slug: "s", User: "u"}) }()
	select {
	case w := <-done:
		if w != "post-publish failed: killed after 200ms" {
			t.Errorf("warning = %q", w)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Fire ignored timeout")
	}
	if !strings.Contains(logBuf.String(), "killed after 200ms") {
		t.Errorf("timeout must be logged: %q", logBuf.String())
	}
}

// A pre-* hook decides: exit 0 goes on, anything else is a refusal
// whose message is what the hook printed.
func TestPreHookRefuses(t *testing.T) {
	for _, c := range []struct {
		name   string
		script string
		mode   os.FileMode
		want   string // "" for no refusal
	}{
		{"exit 0", "#!/bin/sh\necho fine\n", 0o755, ""},
		{"exit 1 says why", "#!/bin/sh\necho 'no description' >&2\nexit 1\n", 0o755, "pre-publish: no description"},
		{"exit 1 silent", "#!/bin/sh\nexit 1\n", 0o755, "pre-publish failed: exit status 1"},
		// D1: the admin chose to have it; its not running is a refusal.
		{"not executable", "#!/bin/sh\nexit 0\n", 0o644, "pre-publish failed: not executable"},
		{"no interpreter", "#!/nonexistent/sh\nexit 0\n", 0o755, "pre-publish failed: "},
	} {
		dir := t.TempDir()
		writeFile(t, filepath.Join(dir, "hooks", "pre-publish"), c.script, c.mode)
		var logBuf bytes.Buffer
		err := New(dir, "", log.New(&logBuf, "", 0)).Run(Event{Name: "pre-publish", Slug: "s", User: "u", Role: "publisher"})
		if c.want == "" {
			if err != nil {
				t.Errorf("%s: refused: %v", c.name, err)
			}
			continue
		}
		var f *Failure
		if !errors.As(err, &f) {
			t.Errorf("%s: err = %v, want a refusal", c.name, err)
			continue
		}
		if !strings.HasPrefix(err.Error(), c.want) {
			t.Errorf("%s: refusal %q, want %q", c.name, err.Error(), c.want)
		}
		if !strings.Contains(logBuf.String(), "pre-publish refused") || !strings.Contains(logBuf.String(), "u (publisher)") {
			t.Errorf("%s: the refusal must be logged with the user and role: %q", c.name, logBuf.String())
		}
	}
}

// A pre-* hook is killed at its own, shorter, timeout, and that refuses.
func TestPreHookTimeout(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "hooks", "pre-unpublish"), "#!/bin/sh\nsleep 30\n", 0o755)
	writeFile(t, filepath.Join(dir, "hooks", "post-unpublish"), "#!/bin/sh\nsleep 0.5\n", 0o755)
	r := New(dir, "", log.New(&bytes.Buffer{}, "", 0))
	r.PreTimeout = 200 * time.Millisecond
	r.Timeout = 5 * time.Second
	start := time.Now()
	err := r.Run(Event{Name: "pre-unpublish", Slug: "s"})
	if err == nil || err.Error() != "pre-unpublish failed: killed after 200ms" {
		t.Errorf("err = %v", err)
	}
	if time.Since(start) > 4*time.Second {
		t.Errorf("the pre-* timeout was not used")
	}
	if w := r.Fire(Event{Name: "post-unpublish", Slug: "s"}); w != "" {
		t.Errorf("a post-* hook was given the pre-* timeout: %q", w)
	}
}

// What a refusal carries is bounded; the log has all of it.
func TestPreHookOutputIsBounded(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "hooks", "pre-publish"),
		"#!/bin/sh\ni=0\nwhile [ $i -lt 2000 ]; do printf 'é-bad '; i=$((i+1)); done\nexit 1\n", 0o755)
	err := New(dir, "", log.New(&bytes.Buffer{}, "", 0)).Run(Event{Name: "pre-publish"})
	if err == nil {
		t.Fatal("not refused")
	}
	if n := len(err.Error()); n > maxOutput+64 {
		t.Errorf("refusal is %d bytes", n)
	}
	if !strings.HasSuffix(err.Error(), "…") || !strings.Contains(err.Error(), "é-bad") {
		t.Errorf("refusal = %.80q…", err.Error())
	}
}

// A SCRIBE_* variable in scribe's own environment is not passed on: a
// hook finds only the event's.
func TestInheritedScribeVarsAreDropped(t *testing.T) {
	t.Setenv("SCRIBE_ACCESS", "vip")
	t.Setenv("OTHER_HOOK_TEST", "kept")
	dir := t.TempDir()
	art := filepath.Join(dir, "art.txt")
	writeFile(t, filepath.Join(dir, "hooks", "post-publish"),
		"#!/bin/sh\necho \"${SCRIBE_ACCESS-unset} $OTHER_HOOK_TEST\" > "+art+"\n", 0o755)
	r := New(dir, "", log.New(&bytes.Buffer{}, "", 0))
	if w := r.Fire(Event{Name: "post-publish", Slug: "p"}); w != "" {
		t.Fatal(w)
	}
	got, _ := os.ReadFile(art)
	if strings.TrimSpace(string(got)) != "unset kept" {
		t.Errorf("hook saw %q", got)
	}
}

// A content directory given relative to where scribe was started
// (scribe serve --content content) still runs its hooks: the hook runs
// in the content directory, so the paths it is given are absolute.
func TestRelativeContentDir(t *testing.T) {
	parent := t.TempDir()
	art := filepath.Join(parent, "art.txt")
	writeFile(t, filepath.Join(parent, "content", "hooks", "pre-publish"),
		"#!/bin/sh\necho \"$SCRIBE_CONTENT $SCRIBE_OUT\" > "+art+"\n", 0o755)
	t.Chdir(parent)
	r := New("content", "site", log.New(&bytes.Buffer{}, "", 0))
	if err := r.Run(Event{Name: "pre-publish", Slug: "p"}); err != nil {
		t.Fatalf("pre-publish with a relative content dir: %v", err)
	}
	got, err := os.ReadFile(art)
	if err != nil {
		t.Fatal(err)
	}
	real, _ := filepath.EvalSymlinks(parent)
	want := []string{filepath.Join(parent, "content") + " " + filepath.Join(parent, "site"),
		filepath.Join(real, "content") + " " + filepath.Join(real, "site")}
	if s := strings.TrimSpace(string(got)); s != want[0] && s != want[1] {
		t.Errorf("SCRIBE_CONTENT SCRIBE_OUT = %q, want %q", s, want[0])
	}
}
