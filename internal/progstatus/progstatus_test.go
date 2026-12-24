package progstatus

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
	"unicode"
)

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

func TestParse(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]Report{
		// Captured live, 2026-12-24.
		"state=idle:app=claude-code": {State: Idle, App: "claude-code", Progress: -1},
		"state=blocked:app=claude-code:kind=permission:msg=dHJ1c3QgdGhpcyBmb2xkZXI=":                       {State: Blocked, App: "claude-code", Kind: Permission, Msg: "trust this folder", Progress: -1},
		"state=blocked:app=claude-code:kind=question:msg=YW5zd2VyOiBSZWQgb3IgYmx1ZT8gKFJlZCDCtyBCbHVlKQ==": {State: Blocked, App: "claude-code", Kind: Question, Msg: "answer: Red or blue? (Red · Blue)", Progress: -1},
		"state=working:app=claude-code:id=a4b5bed545b457610:title=U2xlZXAgMjAgc2Vjb25kcw==":                {State: Working, App: "claude-code", ID: "a4b5bed545b457610", Title: "Sleep 20 seconds", Progress: -1},
		"state=blocked:app=codex:kind=permission:id=startup/trust":                                         {State: Blocked, App: "codex", Kind: Permission, ID: "startup/trust", Progress: -1},
		"state=clear:id=startup/trust":                                         {State: cleared, ID: "startup/trust", Progress: -1},
		"state=blocked:kind=auth:app=antigravity:msg=U2lnbiBpbiByZXF1aXJlZA==": {State: Blocked, Kind: Auth, App: "antigravity", Msg: "Sign in required", Progress: -1},
		// The protocol's own rules.
		"state=working:progress=40":                         {State: Working, Progress: 40},
		"state=working:progress=101":                        {State: Working, Progress: -1},
		"state=idle:progress=40:kind=auth":                  {State: Idle, Progress: -1},
		"state=blocked:kind=later":                          {State: Blocked, Progress: -1},
		"state=idle:msg=%x":                                 {State: Idle, Progress: -1}, // a byte outside the value set: the pair is skipped
		"state=idle:app=a b":                                {State: Idle, Progress: -1},
		"state=idle:state=error":                            {State: Failed, Progress: -1},
		"state=done:nonsense:=x:future=1:msg=b2s":           {State: Done, Msg: "ok", Progress: -1},
		" state = done : app = pi ":                         {State: Done, App: "pi", Progress: -1},
		"state=done:title=" + b64(strings.Repeat("x", 192)): {State: Done, Title: strings.Repeat("x", 192), Progress: -1},
	} {
		if got, ok := Parse(in); !ok || got != want {
			t.Errorf("Parse(%q)\n got %+v %v\nwant %+v", in, got, ok, want)
		}
	}
	for _, in := range []string{
		"", "?", "app=claude-code", "state=", "state=paused", "state=Working",
		"state=idle:id=", "state=idle:id=a//b", "state=idle:id=a/", "state=idle:id=" + strings.Repeat("x", 33),
		"state=idle:id=1/2/3/4/5/6/7/8/9",
		"state=idle:msg=A", "state=idle:msg=" + b64("a\nb"), "state=idle:msg=" + b64("a\x1b[31mb"),
		"state=idle:msg=" + b64("a\u009bb"), "state=idle:msg=" + b64("\xff\xfe"),
		"state=idle:msg=" + b64(strings.Repeat("x", 2049)), "state=idle:title=" + b64(strings.Repeat("x", 193)),
		"state=idle:app=" + strings.Repeat("x", 33), "state=idle:" + strings.Repeat("k", 17) + "=1",
		"state=idle:x=" + strings.Repeat("y", MaxPayload),
	} {
		if got, ok := Parse(in); ok {
			t.Errorf("Parse(%.60q) accepted: %+v", in, got)
		}
	}
}

func apply(t *testing.T, r *Records, payloads ...string) {
	t.Helper()
	for _, p := range payloads {
		rep, ok := Parse(p)
		if !ok {
			t.Fatalf("Parse(%q) refused", p)
		}
		r.Apply(rep)
	}
}

func ids(s Set) string {
	out := "root:" + s.Root.State
	for _, c := range s.Children {
		out += " " + c.ID + ":" + c.State
	}
	return out
}

func TestRecordsReplaceAndClear(t *testing.T) {
	t.Parallel()
	var r Records
	if r.Set().Any() {
		t.Fatal("the zero value has records")
	}
	apply(t, &r, "state=working:app=deploy:msg="+b64("one"), "state=working:id=build", "state=blocked:kind=auth:id=build/test", "state=idle:id=builder")
	if got := ids(r.Set()); got != "root:working build:working build/test:blocked builder:idle" {
		t.Fatal(got)
	}
	apply(t, &r, "state=done") // replaced whole: no app, no msg left
	if s := r.Set(); s.Root != (Report{State: Done, Progress: -1}) || s.RootSeq != 2 {
		t.Fatalf("%+v", s)
	}
	apply(t, &r, "state=clear:id=build")
	if got := ids(r.Set()); got != "root:done builder:idle" {
		t.Fatal(got)
	}
	was := r.Set()
	apply(t, &r, "state=clear")
	if s := r.Set(); s.Any() || s.RootSeq != 3 {
		t.Fatalf("%+v", s)
	}
	if ids(was) != "root:done builder:idle" {
		t.Fatal("a snapshot changed with the records")
	}
}

func TestRecordsReset(t *testing.T) {
	t.Parallel()
	var r Records
	r.Reset()
	if r.Set().RootSeq != 0 {
		t.Fatal("a reset of nothing is no news")
	}
	apply(t, &r, "state=working:id=a")
	r.Reset()
	if s := r.Set(); s.Any() || s.RootSeq != 1 {
		t.Fatalf("%+v", s)
	}
}

func TestRecordsCap(t *testing.T) {
	t.Parallel()
	var r Records
	for i := range maxRecords {
		apply(t, &r, fmt.Sprintf("state=working:id=r%d", i))
	}
	apply(t, &r, "state=idle:id=r0", "state=working:id=more") // r0 is fresh now: r1 makes room
	s := r.Set()
	if len(s.Children) != maxRecords || s.Children[0].ID != "r2" || s.Children[maxRecords-1].ID != "more" || s.Children[maxRecords-2].ID != "r0" {
		t.Fatalf("%d records, first %s", len(s.Children), s.Children[0].ID)
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{"?", "state=idle", "state=blocked:kind=permission:id=a/b:msg=b2s=", "state=clear", "state=:=::", "state=done:msg=%"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		r, ok := Parse(s)
		if !ok {
			return
		}
		if strings.ContainsFunc(r.Msg+r.Title+r.App+r.ID, unicode.IsControl) {
			t.Fatalf("a control character passed: %+v", r)
		}
		var recs Records
		recs.Apply(r)
		recs.Set()
	})
}
