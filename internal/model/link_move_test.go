package model

import (
	"strings"
	"testing"
)

func TestMoveLinkText(t *testing.T) {
	t.Parallel()
	mv := func(p string) (string, bool) {
		if p == "/old" || strings.HasPrefix(p, "/old/") {
			return "/new" + p[len("/old"):], true
		}
		return "", false
	}
	link := func(abs, name, path string) string {
		return Link{Repo: LinkRepo{Abs: abs, Name: name}, Path: path, Target: LinkTarget{State: StateUnstaged}, Line: 7}.String()
	}
	for in, want := range map[string]string{
		link("/old", "", "a/b.go"):      link("/new", "", "a/b.go"),
		link("/old/wt", "", "a/b.go"):   link("/new/wt", "", "a/b.go"),
		link("/older", "", "a/b.go"):    link("/older", "", "a/b.go"),
		link("", "gigagit", "old/b.go"): link("", "gigagit", "old/b.go"),
		"0123456789abcdef":              "0123456789abcdef",
		"":                              "",
	} {
		if got := MoveLinkText(in, mv); got != want {
			t.Errorf("%q = %q, want %q", in, got, want)
		}
	}
}
