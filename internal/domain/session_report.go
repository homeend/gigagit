package domain

import (
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/homeend/gigagit/internal/agentstate"
	"github.com/homeend/gigagit/internal/progstatus"
	"github.com/homeend/gigagit/internal/termprocs"
)

// What an agent says about itself (OSC 7501) and when gg believes it.

// statusMessageMax bounds an agent's own line about its state, in runes.
const statusMessageMax = 120

// cleanStatusMessage makes an agent's line safe to put into a row: one line,
// no control or invisible formatting characters (a direction override would
// reverse the rest of the row), cut to size.
func cleanStatusMessage(s string) string {
	s = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case unicode.IsControl(r), unicode.Is(unicode.Cf, r), r == unicode.ReplacementChar:
			return -1
		}
		return r
	}, s)), " ")
	if r := []rune(s); len(r) > statusMessageMax {
		s = strings.TrimRight(string(r[:statusMessageMax-1]), " ") + "…"
	}
	return s
}

// programOf reduces a session's records to what state detection reads.
func programOf(set progstatus.Set) agentstate.Program {
	p := agentstate.Program{Any: set.Any(), Root: set.Root.State, RootSeq: set.RootSeq, AskSeq: set.AskSeq, App: set.Root.App, Msg: set.Root.Msg}
	var ask *progstatus.Report
	for i, c := range set.Children {
		switch c.State {
		case progstatus.Working:
			p.Background++
		case progstatus.Blocked:
			ask = &set.Children[i] // the last one updated
		}
		if p.App == "" {
			p.App = c.App
		}
	}
	if set.Root.State == progstatus.Blocked {
		ask = &set.Root
	}
	if ask != nil {
		p.Blocked, p.Kind, p.Msg = true, ask.Kind, ask.Msg
	}
	p.Msg = cleanStatusMessage(p.Msg)
	return p
}

// dropGoneStatus forgets what a terminal's program reported once the program
// is gone: one that was killed never takes its report back, and few shells
// announce their prompt. Two looks in a row must find no program on the
// terminal; where the system cannot tell, the report stands.
//
// The shell itself is never such a program, unless it was replaced (`exec
// claude`): its command line is no longer the one of the first look, by when
// a start file that replaces the shell has run.
func dropGoneStatus(sess *AgentSession, every time.Duration) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	gone := 0
	var shell []string
	for {
		select {
		case <-sess.Done():
			return
		case <-tick.C:
		}
		if shell == nil {
			shell, _ = termprocs.Args(sess.PID())
		}
		if !sess.Signals().Status.Any() {
			gone = 0
			continue
		}
		ps, err := termprocs.List(sess.PID())
		switch {
		case errors.Is(err, termprocs.ErrUnsupported):
			return
		case err != nil || slices.ContainsFunc(ps, func(p termprocs.Proc) bool { return p.Foreground }):
			gone = 0
		default:
			gone++
			if now, err := termprocs.Args(sess.PID()); err == nil && shell != nil && !slices.Equal(now, shell) {
				gone = 0
			}
		}
		if gone >= 2 {
			sess.DropStatus()
			gone = 0
		}
	}
}

const (
	// reportDoubt: how long the screen must contradict a report, unchanged,
	// before gg believes the screen.
	reportDoubt = 5 * time.Second
	// deadStep: how much the spinner's own timer must have grown over
	// reportDoubt for a "finished" agent to count as working after all.
	deadStep = 3 * time.Second
)

// decision is a reading weighed against the agent's own report.
type decision struct {
	agentstate.Reading // State is the decided one
	AgentSaid
	// sure: the agent said so itself, or its idle screen has stood still for
	// reportDoubt. Such an idle is held only briefly, such a question needs
	// no start grace.
	sure bool
}

// reportArbiter weighs a session's report against its screen over time. The
// report wins, with three exceptions where it is known to be wrong or of no
// use: an agent that finished its turn stays "working" for as long as a
// background task runs, some dialogs are not reported, and an agent that was
// reopened may never report again.
type reportArbiter struct {
	tail      string // the screen without its spinner, and since when it reads so
	tailSince time.Time

	said      said // what the agent says, and since when
	saidSince time.Time

	over    agentstate.State // the screen's state that is believed over a "working" report
	overSeq uint64           // the root report it was decided under

	step      time.Duration // a spinner still counting under a "finished" report: its timer
	stepSince time.Time     // and when it was first seen (zero: none)
	dead      bool          // the reports stopped: the screen decides until the next one
	deadSeq   uint64
}

// said is what makes an agent's report a new one: repeating it is no news.
type said struct {
	root, msg string
	blocked   bool
	askSeq    uint64
}

func (a *reportArbiter) decide(rd agentstate.Reading, now time.Time) decision {
	if rd.StallKey != a.tail || a.tailSince.IsZero() {
		a.tail, a.tailSince = rd.StallKey, now
	}
	p := rd.Program
	if s := (said{p.Root, p.Msg, p.Blocked, p.AskSeq}); s != a.said || a.saidSince.IsZero() {
		a.said, a.saidSince = s, now
	}
	d := decision{Reading: rd, AgentSaid: AgentSaid{Background: p.Background}}
	if a.dead && p.RootSeq == a.deadSeq {
		return d
	}
	a.dead = false
	if p.Root != progstatus.Working || p.Blocked {
		a.over = agentstate.Unknown
	}
	if p.Root == "" || p.Root == progstatus.Working || p.Blocked {
		a.stepSince = time.Time{}
	}
	switch {
	case p.Blocked:
		d.State, d.sure, d.Asks, d.Message = agentstate.Question, true, p.Kind, p.Msg
	case p.Root == progstatus.Working:
		a.weighWorking(rd, now)
		switch d.State = a.over; a.over {
		case agentstate.Unknown:
			d.State, d.sure, d.Message = agentstate.Working, true, p.Msg
		case agentstate.Waiting:
			d.sure = true
		}
	case p.Root != "":
		if a.stillCounting(rd, now) {
			a.dead, a.deadSeq = true, p.RootSeq
			return d
		}
		d.State, d.sure, d.Message, d.Failed = agentstate.Waiting, true, p.Msg, p.Root == progstatus.Failed
	}
	if d.State != agentstate.Question {
		d.Options = nil
	}
	return d
}

// weighWorking decides whether the screen is believed over "working": it
// shows a dialog, or an idle prompt beside a background task, and nothing on
// it has moved for reportDoubt since the agent last said something new (its
// next screen may not be drawn yet). Once believed it holds while the screen
// reads the same (typing into the prompt changes the screen, not the state)
// and the agent says nothing new.
func (a *reportArbiter) weighWorking(rd agentstate.Reading, now time.Time) {
	p := rd.Program
	if a.over != agentstate.Unknown {
		same := rd.State == a.over || rd.State == agentstate.Unknown
		if !same || a.overSeq != p.RootSeq || (a.over == agentstate.Waiting && p.Background == 0) {
			a.over = agentstate.Unknown
		}
	}
	if a.over != agentstate.Unknown || now.Sub(a.tailSince) < reportDoubt || now.Sub(a.saidSince) < reportDoubt {
		return
	}
	if rd.State == agentstate.Question || (rd.State == agentstate.Waiting && p.Background > 0) {
		a.over, a.overSeq = rd.State, p.RootSeq
	}
}

// stillCounting: the spinner's own timer keeps growing although the agent
// said it is finished.
func (a *reportArbiter) stillCounting(rd agentstate.Reading, now time.Time) bool {
	switch {
	case rd.State == agentstate.Unknown: // mid-redraw: no evidence either way
		return false
	case rd.State != agentstate.Working || rd.StepFor == 0:
		a.stepSince = time.Time{}
		return false
	case a.stepSince.IsZero() || rd.StepFor < a.step:
		a.step, a.stepSince = rd.StepFor, now
		return false
	}
	return now.Sub(a.stepSince) >= reportDoubt && rd.StepFor-a.step >= deadStep
}
