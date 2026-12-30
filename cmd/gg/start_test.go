package main

import (
	"errors"
	"testing"
)

func TestPickStart(t *testing.T) {
	outside := errors.New("fatal: not a git repository (or any of the parent directories): .git")
	boom := errors.New("boom")
	tests := []struct {
		name    string
		ws      string
		tty     bool
		top     error
		picked  string
		runErr  error
		wantRun bool
		dir     string
		quit    bool
	}{
		{name: "in a repository", tty: true},
		{name: "outside, picked", tty: true, top: outside, picked: "/r", wantRun: true, dir: "/r"},
		{name: "outside, quit", tty: true, top: outside, wantRun: true, quit: true},
		{name: "outside, screen failed", tty: true, top: outside, runErr: boom, wantRun: true, quit: true},
		{name: "no terminal", top: outside, picked: "/r"},
		{name: "--workspace", ws: "shop", tty: true, top: outside, picked: "/r"},
		{name: "broken worktree", tty: true, top: errors.New("fatal: not a git repository: /x/.git/worktrees/y"), picked: "/r"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ran := false
			dir, quit, err := pickStart(tt.ws, tt.tty, func() error { return tt.top },
				func() (string, error) { ran = true; return tt.picked, tt.runErr })
			if ran != tt.wantRun || dir != tt.dir || quit != tt.quit || !errors.Is(err, tt.runErr) {
				t.Errorf("ran %v, dir %q, quit %v, err %v", ran, dir, quit, err)
			}
		})
	}
}
