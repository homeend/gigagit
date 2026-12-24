package agentsession

import (
	"slices"
	"strings"
	"testing"

	"github.com/homeend/gigagit/internal/progstatus"
)

// statusOf runs chunks through a filter and applies what it queued.
func statusOf(chunks ...[]byte) progstatus.Set {
	var f oscFilter
	var s Session
	for _, c := range chunks {
		f.filter(c)
	}
	s.applyStatus(f.reports)
	return s.Signals().Status
}

func TestOSCFilterStatus(t *testing.T) {
	t.Parallel()
	// One read may carry a dialog's report and the end of another record.
	in := []byte("x\x1b]7501;state=blocked:app=codex:kind=permission:id=startup/trust\x1b\\\x1b]0;✳ t\x07" +
		"\x1b]7501;state=working:app=codex\x07y\x1b]7501;state=clear:id=startup/trust\x1b\\")
	for cut := range in {
		got := statusOf(in[:cut], in[cut:])
		if got.Root.State != progstatus.Working || got.Root.App != "codex" || len(got.Children) != 0 {
			t.Fatalf("cut at %d: %+v", cut, got)
		}
	}
	report := "\x1b]7501;state=working\x07"
	for name, c := range map[string]struct {
		in  string
		any bool
	}{
		"report":               {report, true},
		"support question":     {"\x1b]7501;?\x07", false},
		"reset":                {report + "\x1bc", false},
		"soft reset":           {report + "\x1b[!p", true},
		"alternate screen":     {report + "\x1b[?1049h\x1b[?1049l", true},
		"new shell prompt":     {report + "\x1b]133;A\x07", false},
		"prompt with a flag":   {report + "\x1b]133;A;k=i\x1b\\", false},
		"command starts":       {report + "\x1b]133;C\x07", true},
		"too long":             {"\x1b]7501;state=working:x=" + strings.Repeat("y", 5000) + "\x07", false},
		"longest":              {"\x1b]7501;state=working:x=" + strings.Repeat("y", progstatus.MaxPayload-len("state=working:x=")) + "\x07", true},
		"cancelled":            {"\x1b]7501;state=working\x18\x07", false},
		"inside a DCS":         {"\x1bP7501;state=working\x1b\\", false},
		"report after a reset": {"\x1bc" + report, true},
	} {
		if got := statusOf([]byte(c.in)); got.Any() != c.any {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestStatusEnvKeepsTheUsersValue(t *testing.T) {
	t.Parallel()
	got := statusEnv([]string{"PATH=/bin", "AGY_CLI_OSC7501=off"})
	if !slices.Equal(got, []string{"PATH=/bin", "AGY_CLI_OSC7501=off", "PI_PROGRAM_STATUS=1"}) {
		t.Fatal(got)
	}
}

// A program asks whether the terminal reads reports, then asks for the
// device attributes: the answers must come back in that order.
func TestStatusAnswerPrecedesDA1(t *testing.T) {
	t.Parallel()
	needSh(t)
	for _, end := range []string{`\033\\`, `\007`} {
		s := startSh(t, `stty raw -echo; printf '\033]7501;?`+end+`\033[c'; head -c 90 | cat -v; sleep 30`)
		eventually(t, "both answers", func() bool {
			got := strings.Join(strings.Fields(s.screenText()), "")
			status, da1 := strings.Index(got, "]7501;?:states=idle,working,done,blocked,error:kinds=permission,question,auth"), strings.Index(got, "[?")
			return status >= 0 && da1 > status
		})
	}
}

func TestSessionStatus(t *testing.T) {
	t.Parallel()
	needSh(t)
	s := startSh(t, `printf '\033]7501;state=working:app=x\007'; sleep 30`)
	eventually(t, "a report", func() bool { return s.Signals().Status.Root.State == progstatus.Working })
	s.DropStatus()
	if s.Signals().Status.Any() {
		t.Fatal("DropStatus kept a record")
	}
}
