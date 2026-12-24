package progresume

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"reflect"
	"strings"
	"testing"
)

const token = "tok123"

func sign(body string) string {
	sum := sha256.Sum256([]byte(body + ":" + token))
	return body + ":mac=" + hex.EncodeToString(sum[:])
}

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

// The protocol's own example, and one captured from pi 1.11.0.
func TestParse(t *testing.T) {
	t.Parallel()
	pi := "pid=657663:time=1798104107:argv=cGk=,LS1zZXNzaW9u,MDFhMmE3NWItNDYyYy03NzM0LWFmODUtMzU2YTIzMjU5NWI3:cwd=" + b64("/tmp/h1")
	want := Command{PID: 657663, Time: 1798104107, Argv: []string{"pi", "--session", "01a2a75b-462c-7734-af85-356a232595b7"}, Cwd: "/tmp/h1"}
	for name, c := range map[string]struct {
		body string
		want Command
		ok   bool
	}{
		"pi":                {sign(pi), want, true},
		"clear":             {sign("pid=7:time=9:clear=1"), Command{PID: 7, Time: 9}, true},
		"an unknown key":    {sign("pid=7:time=9:new=1:argv=" + b64("x")), Command{PID: 7, Time: 9, Argv: []string{"x"}}, true},
		"no padding":        {sign("pid=7:time=9:argv=cGk"), Command{PID: 7, Time: 9, Argv: []string{"pi"}}, true},
		"another token":     {strings.Replace(sign(pi), ":mac=", ":mac=0", 1), Command{}, false},
		"changed":           {strings.Replace(sign(pi), "pid=6", "pid=5", 1), Command{}, false},
		"no mac":            {pi, Command{}, false},
		"mac not last":      {sign(pi) + ":x=1", Command{}, false},
		"question":          {"?", Command{}, false},
		"empty":             {"", Command{}, false},
		"needs a new key":   {sign("pid=7:time=9:need=x:argv=" + b64("x")), Command{}, false},
		"twice":             {sign("pid=7:pid=7:time=9:argv=" + b64("x")), Command{}, false},
		"no pid":            {sign("time=9:argv=" + b64("x")), Command{}, false},
		"no time":           {sign("pid=7:argv=" + b64("x")), Command{}, false},
		"a bad pid":         {sign("pid=-7:time=9:argv=" + b64("x")), Command{}, false},
		"neither":           {sign("pid=7:time=9"), Command{}, false},
		"both":              {sign("pid=7:time=9:clear=1:argv=" + b64("x")), Command{}, false},
		"not base64":        {sign("pid=7:time=9:argv=%%"), Command{}, false},
		"a control char":    {sign("pid=7:time=9:argv=" + b64("x\n")), Command{}, false},
		"not UTF-8":         {sign("pid=7:time=9:argv=" + b64("\xff")), Command{}, false},
		"no program":        {sign("pid=7:time=9:argv=" + b64("") + "," + b64("x")), Command{}, false},
		"not a pair":        {sign("pid=7:time=9:argv:clear=1"), Command{}, false},
		"longer than a cap": {sign("pid=7:time=9:argv=" + strings.Repeat("A", MaxPayload)), Command{}, false},
	} {
		got, ok := Parse(c.body, token)
		if ok != c.ok || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v %v", name, got, ok)
		}
	}
	if _, ok := Parse(sign(pi), ""); ok {
		t.Error("no token, and a report was believed")
	}
}

func FuzzParse(f *testing.F) {
	f.Add("pid=7:time=9:argv=cGk=")
	f.Fuzz(func(t *testing.T, s string) {
		Parse(s, token)
		Parse(sign(s), token)
	})
}
