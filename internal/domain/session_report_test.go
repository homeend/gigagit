package domain

import (
	"context"
	"encoding/base64"
	"fmt"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/homeend/gigagit/internal/agentsession"
	"github.com/homeend/gigagit/internal/agentstate"
	"github.com/homeend/gigagit/internal/progstatus"
)

// agentRun plays a session: what it reported, what its screen shows, what gg
// makes of it.
type agentRun struct {
	t       *testing.T
	profile agentstate.Profile
	records progstatus.Records
	tr      sessionTracker
	now     time.Time
	notes   string
	last    []ActivityNotice
}

func newRun(t *testing.T, agent string) *agentRun {
	return &agentRun{t: t, profile: agentstate.ForAgent(agent), now: actT0.Add(time.Minute)}
}

func (r *agentRun) report(payloads ...string) *agentRun {
	r.t.Helper()
	for _, p := range payloads {
		rep, ok := progstatus.Parse(p)
		if !ok {
			r.t.Fatalf("report %q refused", p)
		}
		r.records.Apply(rep)
	}
	return r
}

// see lets d pass and reads the screen.
func (r *agentRun) see(d time.Duration, screen string) SessionActivity {
	r.now = r.now.Add(d)
	rd := r.profile.Read(agentstate.Observation{Text: screen, Lines: agentstate.Tail(screen, stateTailLines), Progress: -1, Program: programOf(r.records.Set())})
	act, notes, _, _ := r.tr.Step(rd, trkInfo, r.now, r.now, trkTiming)
	for _, n := range notes {
		r.notes += n.Kind + ","
		r.last = append(r.last, n)
	}
	return act
}

// want lets an idle settle first.
func (r *agentRun) want(screen string, state ActivityState) SessionActivity {
	r.t.Helper()
	r.see(100*time.Millisecond, screen)
	act := r.see(time.Second, screen)
	if act.State != state {
		r.t.Fatalf("state %q, want %q", act.State, state)
	}
	return act
}

func msg64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

const (
	claudeBase = "app=claude-code"
	// A turn streaming its text shows the idle prompt and no spinner.
	actStreaming = "Once upon a time\n────────────────────\n❯ \n────────────────────\n"
	actModel     = " Select model\n   1. Default\n ❯ 2. Fable\n   3. Haiku\n Enter to set as default · esc to exit\n"
	actTyped     = "done\n────────────────────\n❯ and then\n────────────────────\n"
)

func spinning(sec int) string {
	return fmt.Sprintf("✻ Cogitating… (%ds · ↓ 1.5k tokens)\n────────────────────\n❯ \n", sec)
}

// The sequences below were captured live on 2026-12-24 (Claude Code 2.1.357,
// Codex 0.180.0).

func TestReportedClaudeTurn(t *testing.T) {
	t.Parallel()
	r := newRun(t, "claude").report("state=idle:" + claudeBase)
	r.want(actIdle, ActivityIdle)
	r.report("state=working:"+claudeBase, "state=working:"+claudeBase+":msg="+msg64("Sleeping for 5 seconds"))
	if act := r.want(actWorking, ActivityWorking); act.Message != "Sleeping for 5 seconds" {
		t.Fatalf("%+v", act)
	}
	r.want(actStreaming, ActivityWorking) // the screen alone says idle
	r.see(3*time.Second, actStreaming)
	r.want(actStreaming, ActivityWorking)
	r.report("state=done:" + claudeBase)
	at := r.now
	r.see(100*time.Millisecond, actIdle)
	if act := r.see(700*time.Millisecond, actIdle); act.State != ActivityIdle || !act.Since.Equal(at.Add(100*time.Millisecond)) {
		t.Fatalf("a reported idle holds 700 ms: %+v", act)
	}
	r.report("state=done:" + claudeBase + ":msg=" + msg64("ran sleep 5 via Bash; replied ok"))
	if act := r.want(actIdle, ActivityIdle); act.Message != "ran sleep 5 via Bash; replied ok" || act.Failed {
		t.Fatalf("%+v", act)
	}
	if r.notes != "idle," {
		t.Fatalf("notices %q, want one idle", r.notes)
	}
}

func TestReportedPermission(t *testing.T) {
	t.Parallel()
	r := newRun(t, "claude").report("state=working:" + claudeBase)
	r.want(actWorking, ActivityWorking)
	r.report("state=blocked:" + claudeBase + ":kind=permission:msg=" + msg64("approve Bash: touch /tmp/x"))
	act := r.want(actQuestion, ActivityQuestion)
	if act.Asks != "permission" || act.Message != "approve Bash: touch /tmp/x" || len(act.Options) != 3 {
		t.Fatalf("%+v", act)
	}
	if len(r.last) != 1 || r.last[0].Asks != "permission" || r.last[0].Message != "approve Bash: touch /tmp/x" {
		t.Fatalf("notices %+v", r.last)
	}
	r.report("state=idle:" + claudeBase) // esc
	if act := r.see(100*time.Millisecond, actIdle); act.State != ActivityIdle || act.Asks != "" || act.Message != "" || act.Options != nil {
		t.Fatalf("%+v", act)
	}
}

// Codex reports its folder trust as a part of itself, before its own state.
func TestReportedByAPart(t *testing.T) {
	t.Parallel()
	r := newRun(t, "codex").report("state=blocked:app=codex:kind=permission:id=startup/trust")
	if act := r.want("whatever is on screen", ActivityQuestion); act.Asks != "permission" {
		t.Fatalf("%+v", act)
	}
	r.report("state=clear:id=startup/trust", "state=idle:app=codex")
	r.want("whatever is on screen", ActivityIdle)
	r.report("state=working:app=codex", "state=error:app=codex:msg="+msg64("stream disconnected"))
	if act := r.want("whatever is on screen", ActivityIdle); !act.Failed || act.Message != "stream disconnected" {
		t.Fatalf("%+v", act)
	}
}

func TestReportedFailedTurn(t *testing.T) {
	t.Parallel()
	r := newRun(t, "codex").report("state=working:app=codex")
	r.want("", ActivityWorking)
	r.report("state=error:app=codex")
	if act := r.want("", ActivityIdle); !act.Failed || act.Name() != "idle" {
		t.Fatalf("%+v", act)
	}
	if r.notes != "idle," || !r.last[0].Failed {
		t.Fatalf("notices %+v", r.last)
	}
	r.report("state=idle:app=codex") // the user types
	if act := r.want("", ActivityIdle); act.Failed {
		t.Fatalf("%+v", act)
	}
}

// background plays a turn that ends with a task still running: the agent
// goes on saying "working".
func background(t *testing.T) *agentRun {
	r := newRun(t, "claude").report("state=working:"+claudeBase,
		"state=working:"+claudeBase+":id=banlehsdx:title="+msg64("Sleep 25 seconds"),
		"state=working:"+claudeBase+":msg="+msg64("1 shell still running"))
	r.want(actWorking, ActivityWorking)
	r.want(actIdle, ActivityWorking) // may still be a text being written
	r.see(4*time.Second, actIdle)
	if act := r.want(actIdle, ActivityIdle); act.Background != 1 {
		t.Fatalf("%+v", act)
	}
	return r
}

func TestBackgroundTaskEndsTheTurn(t *testing.T) {
	t.Parallel()
	r := background(t)
	for range 100 { // for hours, and never "stalled"
		if act := r.see(time.Minute, actIdle); act.State != ActivityIdle || act.Stalled {
			t.Fatalf("%+v", act)
		}
	}
	// It ends: the agent works on with the result.
	r.report("state=working:" + claudeBase)
	r.want(actStreaming, ActivityWorking)
	r.report("state=clear:id=banlehsdx", "state=done:"+claudeBase)
	if act := r.want(actIdle, ActivityIdle); act.Background != 0 {
		t.Fatalf("%+v", act)
	}
	if r.notes != "idle,idle," {
		t.Fatalf("notices %q", r.notes)
	}
}

func TestBackgroundIdleSurvivesTyping(t *testing.T) {
	t.Parallel()
	r := background(t)
	for i := range 20 {
		if act := r.see(300*time.Millisecond, strings.Replace(actTyped, "then", strings.Repeat("x", i), 1)); act.State != ActivityIdle {
			t.Fatalf("typing made it %q", act.State)
		}
	}
	if act := r.see(300*time.Millisecond, actNoise); act.State != ActivityIdle {
		t.Fatalf("a redraw made it %q", act.State)
	}
	r.want(spinning(1), ActivityWorking) // a new prompt was sent
	if r.notes != "idle," {
		t.Fatalf("notices %q", r.notes)
	}
}

// A dev server keeps a part "working" all session: no reason to call a
// finished agent busy, or to wait before calling it finished.
func TestBackgroundTaskOfAFinishedTurn(t *testing.T) {
	t.Parallel()
	r := newRun(t, "claude").report("state=working:"+claudeBase, "state=working:id=server")
	r.want(actWorking, ActivityWorking)
	r.report("state=done:" + claudeBase)
	if act := r.want(actIdle, ActivityIdle); act.Background != 1 {
		t.Fatalf("%+v", act)
	}
}

// Without a background task the agent's "working" stands, however long the
// screen looks idle.
func TestReportedWorkingBeatsAnIdleScreen(t *testing.T) {
	t.Parallel()
	r := newRun(t, "claude").report("state=working:" + claudeBase)
	for range 20 {
		if act := r.see(5*time.Second, actStreaming); act.State != ActivityWorking {
			t.Fatalf("%+v", act)
		}
	}
}

func TestUnreportedDialog(t *testing.T) {
	t.Parallel()
	r := newRun(t, "claude").report("state=working:" + claudeBase)
	r.want(actWorking, ActivityWorking)
	r.want(actQuestion, ActivityWorking)
	act := r.see(5*time.Second, actQuestion)
	if act.State != ActivityQuestion || len(act.Options) != 3 || act.Asks != "" {
		t.Fatalf("%+v", act)
	}
	moved := strings.Replace(strings.Replace(actQuestion, "❯ 1", "  1", 1), "  2", "❯ 2", 1)
	if act := r.see(time.Second, moved); act.State != ActivityQuestion {
		t.Fatalf("moving in the dialog made it %q", act.State)
	}
	r.want(actWorking, ActivityWorking)
	if r.notes != "question," {
		t.Fatalf("notices %q", r.notes)
	}
}

// Claude's /model list looks like a dialog; the agent says it is idle.
func TestReportedIdleIsNeverAQuestion(t *testing.T) {
	t.Parallel()
	if newRun(t, "claude").want(actModel, ActivityQuestion).Options == nil {
		t.Fatal("the fixture must read as a question without a report")
	}
	r := newRun(t, "claude").report("state=idle:" + claudeBase)
	r.want(actIdle, ActivityIdle)
	for range 10 {
		if act := r.see(5*time.Second, actModel); act.State != ActivityIdle || act.Options != nil {
			t.Fatalf("%+v", act)
		}
	}
}

// An agent reopened from its own list may never report again.
func TestReportsThatStopped(t *testing.T) {
	t.Parallel()
	r := newRun(t, "claude").report("state=done:" + claudeBase)
	r.want(actIdle, ActivityIdle)
	for i := range 5 {
		if act := r.see(time.Second, spinning(1+i)); act.State != ActivityIdle {
			t.Fatalf("after %d s: %+v", i, act)
		}
	}
	if act := r.see(time.Second, spinning(6)); act.State != ActivityWorking {
		t.Fatalf("%+v", act)
	}
	r.see(time.Second, actIdle) // the screen decides now, with its longer hold
	if act := r.see(time.Second, actIdle); act.State != ActivityWorking {
		t.Fatalf("%+v", act)
	}
	r.see(time.Second, actIdle)
	r.want(actQuestion, ActivityQuestion)
	r.report("state=idle:" + claudeBase)
	r.want(actQuestion, ActivityIdle) // it reports again: believed again
}

// A spinner line left on the screen does not count.
func TestAFrozenSpinnerIsNoWork(t *testing.T) {
	t.Parallel()
	r := newRun(t, "claude").report("state=done:" + claudeBase)
	for range 20 {
		if act := r.see(time.Second, spinning(27)); act.State != ActivityIdle {
			t.Fatalf("%+v", act)
		}
	}
}

func TestReportedQuestionSkipsTheStartGrace(t *testing.T) {
	t.Parallel()
	r := newRun(t, "claude").report("state=blocked:" + claudeBase + ":kind=permission:msg=" + msg64("trust this folder"))
	r.now = actT0.Add(time.Second)
	r.see(0, actQuestion)
	if r.notes != "question," {
		t.Fatalf("notices %q", r.notes)
	}
	r.now = actT0.Add(time.Minute)
	r.see(0, actQuestion)
	if r.notes != "question," {
		t.Fatalf("announced twice: %q", r.notes)
	}
}

// Two dialogs in a row, nothing seen in between: a waiting parent must hear
// about the second one too.
func TestSecondReportedDialogIsNew(t *testing.T) {
	t.Parallel()
	ask := func(what string) string {
		return "state=blocked:" + claudeBase + ":kind=permission:msg=" + msg64(what)
	}
	r := newRun(t, "claude").report(ask("approve Bash: ls"))
	first := r.want(actQuestion, ActivityQuestion)
	r.report(ask("approve Bash: ls"))
	if act := r.want(actQuestion, ActivityQuestion); !act.Since.Equal(first.Since) {
		t.Fatal("the same dialog reported again is not a new one")
	}
	r.report(ask("approve Bash: rm x"))
	if act := r.want(actQuestion, ActivityQuestion); !act.Since.After(first.Since) || act.Message != "approve Bash: rm x" {
		t.Fatalf("%+v", act)
	}
	if r.notes != "question,question," {
		t.Fatalf("notices %q", r.notes)
	}
}

// Also when both read the same, or say nothing at all.
func TestSecondDialogOfTheSameText(t *testing.T) {
	t.Parallel()
	r := newRun(t, "codex").report("state=blocked:app=codex:kind=permission")
	first := r.want(actStreaming, ActivityQuestion)
	r.report("state=working:app=codex", "state=blocked:app=codex:kind=permission")
	if act := r.want(actStreaming, ActivityQuestion); !act.Since.After(first.Since) {
		t.Fatalf("%+v", act)
	}
	if r.notes != "question,question," {
		t.Fatalf("notices %q", r.notes)
	}
}

// A list the agent wrote is not the choices of a dialog that is not drawn yet,
// or that has none: a parent would press a key for something else.
func TestTranscriptListIsNoChoice(t *testing.T) {
	t.Parallel()
	r := newRun(t, "claude").report("state=blocked:" + claudeBase + ":kind=permission:msg=" + msg64("approve Bash: rm x"))
	act := r.see(0, "1. Delete the branch\n2. Keep it\n────────────────────\n")
	if act.State != ActivityQuestion || len(act.Options) != 0 {
		t.Fatalf("%+v", act)
	}
	if !act.ReadyAt.Equal(act.Since.Add(trkTiming.titleSettle)) {
		t.Fatal("a parent must not be told before the dialog can be drawn")
	}
	if act = r.see(100*time.Millisecond, actQuestion); len(act.Options) == 0 {
		t.Fatal("the drawn dialog has choices")
	}
}

// What the agent just said is believed over a screen that stood still before.
func TestNewReportBeatsAnOldScreen(t *testing.T) {
	t.Parallel()
	r := newRun(t, "claude").report("state=working:"+claudeBase, "state=working:id=server")
	r.want(actWorking, ActivityWorking)
	r.report("state=done:" + claudeBase)
	r.want(actIdle, ActivityIdle)
	r.see(time.Minute, actIdle)
	r.report("state=working:" + claudeBase)
	if act := r.see(0, actIdle); act.State != ActivityWorking {
		t.Fatalf("a new turn: %+v", act)
	}

	r = newRun(t, "claude").report("state=blocked:" + claudeBase + ":kind=permission")
	r.want(actQuestion, ActivityQuestion)
	r.see(time.Minute, actQuestion)
	r.report("state=working:" + claudeBase)
	if act := r.see(0, actQuestion); act.State != ActivityWorking {
		t.Fatalf("an approved dialog: %+v", act)
	}
}

// Repeating itself is no news: the idle beside a background task stands.
func TestRepeatedReportIsNoNews(t *testing.T) {
	t.Parallel()
	r := background(t)
	r.report("state=working:" + claudeBase + ":msg=" + msg64("1 shell still running"))
	if act := r.see(0, actIdle); act.State != ActivityIdle || r.notes != "idle," {
		t.Fatalf("%+v, notices %q", act, r.notes)
	}
}

func TestIdleSettles(t *testing.T) {
	t.Parallel()
	r := newRun(t, "claude").report("state=idle:" + claudeBase)
	if act := r.see(0, actIdle); !act.ReadyAt.Equal(act.Since.Add(trkTiming.idleSettle)) {
		t.Fatalf("before any work: %+v", act)
	}
	r.report("state=working:"+claudeBase, "state=working:id=server")
	r.want(actWorking, ActivityWorking)
	r.report("state=done:" + claudeBase)
	idle := r.want(actIdle, ActivityIdle)
	if !idle.ReadyAt.Equal(idle.Since.Add(trkTiming.titleSettle)) {
		t.Fatalf("after work: %+v", idle)
	}
	r.report("state=clear:id=server")
	act := r.see(time.Minute, actIdle)
	if !act.Since.Equal(idle.Since) || !act.ReadyAt.Equal(r.now.Add(trkTiming.idleSettle)) {
		t.Fatalf("its last background task ended: %+v", act)
	}
}

// Reports taken back: the screen decides again.
func TestClearedReports(t *testing.T) {
	t.Parallel()
	r := newRun(t, "claude").report("state=working:" + claudeBase)
	r.want(actStreaming, ActivityWorking)
	r.report("state=clear")
	r.see(time.Second, actIdle)
	r.see(2*time.Second, actIdle)
	r.want(actQuestion, ActivityQuestion)
}

func reports(payloads ...string) agentsession.Signals {
	var r progstatus.Records
	for _, p := range payloads {
		rep, _ := progstatus.Parse(p)
		r.Apply(rep)
	}
	return agentsession.Signals{Progress: -1, Status: r.Set()}
}

// A program gg has no rules for — a custom command, one typed into a gg
// terminal — has a state for as long as it reports one.
func TestUnknownProgramGetsAState(t *testing.T) {
	t.Parallel()
	w, f := oneSession("")
	f.infos = append(f.infos, agentsession.Info{ID: "s2", Label: "Terminal", Terminal: true, Started: actT0})
	f.text["s1"], f.text["s2"] = "any", "any"
	f.sig["s1"] = reports("state=blocked:app=opencode:kind=permission")
	late := actT0.Add(time.Minute)
	w.observe(late)
	if a, ok := w.Get("s1"); !ok || a.State != ActivityQuestion || a.Asks != "permission" {
		t.Fatalf("custom command: %+v %v", a, ok)
	}
	if _, ok := w.Get("s2"); ok {
		t.Fatal("a silent terminal was classified")
	}
	f.sig["s2"] = reports("state=working:app=terraform")
	w.observe(late.Add(time.Second))
	if a, ok := w.Get("s2"); !ok || a.State != ActivityWorking {
		t.Fatalf("terminal: %+v %v", a, ok)
	}
	ch, cancel := w.Subscribe()
	defer cancel()
	f.sig["s2"] = reports()
	w.observe(late.Add(2 * time.Second))
	if a, ok := w.Get("s2"); ok || !woken(ch) {
		t.Fatalf("its report is gone, its state is not: %+v", a)
	}
	f.sig["s2"] = reports("state=idle:app=x")
	w.observe(late.Add(3 * time.Second))
	if n := w.Notices(0); len(n) != 1 || n[0].ID != "s1" {
		t.Fatalf("the next program inherited the last one's state: %+v", n)
	}
}

// An agent typed into a terminal is read by its own rules, by the name it
// reports: here a dialog it does not report.
func TestTypedAgentIsReadByItsOwnRules(t *testing.T) {
	t.Parallel()
	for app, want := range map[string]ActivityState{"antigravity": ActivityQuestion, "someone-else": ActivityWorking} {
		w, f := oneSession("")
		f.infos[0].Terminal = true
		f.sig["s1"] = reports("state=working:app=" + app)
		f.text["s1"] = "Do you trust the contents of this project?\n"
		late := actT0.Add(time.Minute)
		w.observe(late)
		w.observe(late.Add(6 * time.Second))
		if a, _ := w.Get("s1"); a.State != want {
			t.Errorf("%s: %q, want %q", app, a.State, want)
		}
	}
	for app, id := range map[string]string{"claude-code": "claude", "kimi-code": "kimi", "codex": "codex", "junie": "junie", "pi": "pi"} {
		if !reflect.DeepEqual(agentstate.ForApp(app), agentstate.ForAgent(id)) {
			t.Errorf("%s is not read as %s", app, id)
		}
	}
}

// An agent that was killed never takes its report back.
func TestTerminalReportGoesWithTheProgram(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("needs termprocs")
	}
	m := agentsession.NewManager()
	defer m.KillAll(context.Background())
	sess, err := m.Start(agentsession.StartSpec{Terminal: true, Dir: t.TempDir(), Argv: []string{"sh", "-i"}, Env: []string{"PS1=$ "}, Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	go dropGoneStatus(sess, 50*time.Millisecond)
	any := func() bool { return sess.Signals().Status.Any() }
	sess.SendText("sh -c 'printf \"\\033]7501;state=working\\007\"; sleep 77; :'\r")
	eventually(t, "the report", any)
	time.Sleep(400 * time.Millisecond)
	if !any() {
		t.Fatal("dropped while its program runs")
	}
	sess.SendText("\x03")
	eventually(t, "the report to go", func() bool { return !any() })
}

// The shell replaced by the agent is the agent.
func TestReportOfAReplacedShell(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("needs termprocs")
	}
	m := agentsession.NewManager()
	defer m.KillAll(context.Background())
	sess, err := m.Start(agentsession.StartSpec{Terminal: true, Dir: t.TempDir(), Argv: []string{"sh", "-i"}, Env: []string{"PS1=$ "}, Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	go dropGoneStatus(sess, 50*time.Millisecond)
	time.Sleep(300 * time.Millisecond) // the first look
	sess.SendText("exec sh -c 'printf \"\\033]7501;state=working\\007\"; while :; do read x; done'\r")
	any := func() bool { return sess.Signals().Status.Any() }
	eventually(t, "the report", any)
	time.Sleep(400 * time.Millisecond)
	if !any() {
		t.Fatal("dropped while its program runs")
	}
}

func TestProgramOf(t *testing.T) {
	t.Parallel()
	r := newRun(t, "claude").report("state=working:msg="+msg64("root"), "state=blocked:id=a:kind=auth:app=x:msg="+msg64("a"),
		"state=blocked:id=b:kind=permission:msg="+msg64("b"), "state=working:id=c", "state=done:id=d")
	if got, want := programOf(r.records.Set()), (agentstate.Program{Any: true, Root: "working", RootSeq: 1, AskSeq: 2, Blocked: true, Kind: "permission", Msg: "b", Background: 1, App: "x"}); got != want {
		t.Fatalf("got %+v", got)
	}
	r.report("state=blocked:kind=question:msg=" + msg64("root asks"))
	if got := programOf(r.records.Set()); got.Kind != "question" || got.Msg != "root asks" {
		t.Fatalf("got %+v", got)
	}
}

func TestCleanStatusMessage(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"approve Bash: ls":       "approve Bash: ls",
		"a\u202egnp.exe":         "agnp.exe",
		" a \u00a0 b\t\nc ":      "a b c",
		"x\x1b[31my":             "x[31my",
		"\u200b\u2066":           "",
		strings.Repeat("é", 121): strings.Repeat("é", 119) + "…",
		strings.Repeat("é", 120): strings.Repeat("é", 120),
	} {
		if got := cleanStatusMessage(in); got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
}
