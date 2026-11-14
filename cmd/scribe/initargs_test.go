// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package main

import "testing"

// The directory that `scribe init` creates can be named three ways:
// with --content, as the one argument, or not at all.  Which one wins,
// and what happens when two of them are used, is pinned here.
func TestInitDir(t *testing.T) {
	cases := []struct {
		name string
		// flagDir is what --content holds; flagGiven says whether it
		// was given at all.
		flagDir   string
		flagGiven bool
		args      []string
		want      string
		wantErr   bool
	}{
		{
			name: "nothing given",
			want: "content",
		},
		{
			name:      "the flag",
			flagDir:   "site",
			flagGiven: true,
			want:      "site",
		},
		{
			name: "the argument",
			args: []string{"site"},
			want: "site",
		},
		{
			name:      "the flag, and the argument saying the same thing",
			flagDir:   "site",
			flagGiven: true,
			args:      []string{"site"},
			want:      "site",
		},
		{
			name:      "the flag, and the argument saying something else",
			flagDir:   "site",
			flagGiven: true,
			args:      []string{"other"},
			wantErr:   true,
		},
		{
			name:      "an empty flag",
			flagDir:   "",
			flagGiven: true,
			wantErr:   true,
		},
		{
			name:    "two arguments",
			args:    []string{"one", "two"},
			wantErr: true,
		},
		{
			name:    "a flag after the directory",
			args:    []string{"site", "--force"},
			wantErr: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := initDir(tc.flagDir, tc.flagGiven, tc.args)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("initDir(%q, %v, %v) = %q, want an error",
						tc.flagDir, tc.flagGiven, tc.args, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("initDir(%q, %v, %v): %v", tc.flagDir, tc.flagGiven, tc.args, err)
			}
			if got != tc.want {
				t.Errorf("initDir(%q, %v, %v) = %q, want %q",
					tc.flagDir, tc.flagGiven, tc.args, got, tc.want)
			}
		})
	}
}
