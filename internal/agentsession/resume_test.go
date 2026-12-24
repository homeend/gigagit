package agentsession

import (
	"slices"
	"strings"
	"testing"

	"github.com/homeend/gigagit/internal/progresume"
)

// reporter is a shell function that signs and prints a resume report as the
// protocol asks: r <time> <pairs>.
const reporter = `r() { b="pid=$$:time=$1:$2"; m=$(printf '%s:%s' "$b" "$OSC7577_TOKEN" | { sha256sum 2>/dev/null || shasum -a 256; } | cut -d' ' -f1); printf '\033]7577;%s:mac=%s\033\\' "$b" "$m"; }; `

func TestResumeReportOfTheChild(t *testing.T) {
	t.Parallel()
	needSh(t)
	// argv: "pi --session a" then "… b"; then one older, one unsigned, a clear.
	s := startSh(t, reporter+`r 100 argv=cGk=,LS1zZXNzaW9u,YQ==; r 101 argv=cGk=,LS1zZXNzaW9u,Yg==; r 99 argv=cGk=; `+
		`printf '\033]7577;pid=1:time=200:argv=cGk=:mac=00\033\\'; r 102 clear=1; r 101 argv=cGk=; echo done; sleep 30`)
	eventually(t, "the reports are read", func() bool { return strings.Contains(s.screenText(), "done") && s.Signals().ResumeGone.Time == 102 })
	if c := s.Signals().Resume; !slices.Equal(c.Argv, []string{"pi", "--session", "b"}) || c.PID != s.PID() {
		t.Errorf("%+v, the program is %d", c, s.PID())
	}
	back := startSh(t, reporter+`r 100 clear=1; r 100 argv=cGk=; echo done; sleep 30`)
	eventually(t, "it is back", func() bool { return len(back.Signals().Resume.Argv) == 1 })
	if g := back.Signals().ResumeGone; g.PID != 0 {
		t.Errorf("still taken back: %+v", g)
	}
	if strings.Contains(s.screenText(), "7577") {
		t.Error("a report was printed")
	}
}

func TestResumeTokenIsTheSessionsOwn(t *testing.T) {
	t.Parallel()
	if env := childEnv([]string{"A=1", progresume.TokenEnv + "=host"}); !slices.Equal(env, []string{"A=1"}) {
		t.Errorf("the host's token goes on: %q", env)
	}
	needSh(t)
	a, b := startSh(t, "sleep 30"), startSh(t, "sleep 30")
	if a.token == "" || a.token == b.token {
		t.Errorf("tokens %q and %q", a.token, b.token)
	}
}

func TestOSCFilterResumeSplitAndLong(t *testing.T) {
	t.Parallel()
	in := []byte("x\x1b]7577;pid=1:time=2\x07y\x1b]7577;" + strings.Repeat("z", 9000) + "\x07")
	for _, cut := range []int{1, 4, 8, 12, len(in) - 3} {
		var f oscFilter
		f.filter(in[:cut])
		f.filter(in[cut:])
		if len(f.resumes) != 2 || f.resumes[0] != "pid=1:time=2" || len(f.resumes[1]) != progresume.MaxPayload+1 {
			t.Fatalf("cut at %d: %d reports, %.40q", cut, len(f.resumes), f.resumes)
		}
	}
}
