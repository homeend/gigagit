package markdown

import (
	"encoding/json"
	"testing"
)

var soft = Options{SoftBreaks: true}

func countBreaks(in []Inline) int {
	n := 0
	for _, x := range in {
		if x.Kind == InBreak {
			n++
		}
		n += countBreaks(x.In)
	}
	return n
}

func TestSoftBreaksJoinParagraphLines(t *testing.T) {
	t.Parallel()
	d := ParseWith("one\ntwo\n  three", soft)
	if len(d.Blocks) != 1 || d.Blocks[0].Kind != KindPara {
		t.Fatalf("blocks = %+v", d.Blocks)
	}
	in := d.Blocks[0].Inline
	if countBreaks(in) != 0 || flatText(in) != "one two three" {
		t.Fatalf("breaks=%d text=%q", countBreaks(in), flatText(in))
	}
}

func TestSoftBreaksKeepHardBreaks(t *testing.T) {
	t.Parallel()
	for _, src := range []string{"one  \ntwo", "one\\\ntwo"} {
		in := ParseWith(src, soft).Blocks[0].Inline
		if countBreaks(in) != 1 || len(in) == 0 || in[0].Text != "one" {
			t.Errorf("%q: breaks=%d inline=%+v", src, countBreaks(in), in)
		}
	}
}

func TestSoftBreaksSameTreeForRewrap(t *testing.T) {
	t.Parallel()
	for _, pair := range [][2]string{
		{"a b c d", "a b\nc d"},
		{"- item one two\n- next", "- item one\n  two\n- next"},
		{"> quoted text here", "> quoted\n> text here"},
		{"a **bold** c", "a **bold**\nc"},
	} {
		a, _ := json.Marshal(ParseWith(pair[0], soft))
		b, _ := json.Marshal(ParseWith(pair[1], soft))
		if string(a) != string(b) {
			t.Errorf("%q vs %q:\n%s\n%s", pair[0], pair[1], a, b)
		}
	}
}

func TestParseDefaultStillBreaks(t *testing.T) {
	t.Parallel()
	if n := countBreaks(Parse("one\ntwo").Blocks[0].Inline); n != 1 {
		t.Fatalf("breaks = %d, want 1", n)
	}
}
