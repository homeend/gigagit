package web

import (
	"regexp"
	"strings"
	"testing"
)

// A rule whose selector line was deleted leaves its declarations at the top
// level, and a CSS parser then reads them — and the stray "}" — into the NEXT
// rule's selector, silently dropping that rule (it happened: removing the
// park chip's selector took the disabled pull/push/refresh dimming with it).
// The stylesheet's top level holds selectors and at-rules only.
func TestStylesheetHasNoOrphanDeclarations(t *testing.T) {
	t.Parallel()
	comments := regexp.MustCompile(`(?s)/\*.*?\*/`)
	src := comments.ReplaceAllString(readStatic(t, "style.css"), "")
	depth, top := 0, strings.Builder{}
	for _, c := range src {
		switch c {
		case '{':
			if depth == 0 {
				if pre := top.String(); strings.Contains(pre, ";") && !strings.Contains(pre, "@") {
					t.Errorf("declarations outside any rule before %q", strings.TrimSpace(pre[strings.LastIndex(pre, ";")+1:]))
				}
				top.Reset()
			}
			depth++
		case '}':
			depth--
			if depth < 0 {
				t.Fatalf("a stray }")
			}
		default:
			if depth == 0 {
				top.WriteRune(c)
			}
		}
	}
}

// Every icon the stylesheet draws is defined, and style.css itself holds no
// url(): an exported overview page inlines it and must load nothing.
func TestIconsLiveInTheirOwnSheet(t *testing.T) {
	t.Parallel()
	style, icons := readStatic(t, "style.css"), readStatic(t, "icons.css")
	if strings.Contains(style, "url(") {
		t.Error("style.css holds a url()")
	}
	if !strings.Contains(readStatic(t, "index.html"), `href="/static/icons.css"`) {
		t.Error("the page does not load icons.css")
	}
	used := regexp.MustCompile(`var\((--i-[a-z]+)\)`).FindAllStringSubmatch(style, -1)
	if len(used) < 13 {
		t.Fatalf("%d icons used, want the sidebar's and the top bar's", len(used))
	}
	for _, m := range used {
		if !strings.Contains(icons, m[1]+":") {
			t.Errorf("icons.css lacks %s", m[1])
		}
	}
}
