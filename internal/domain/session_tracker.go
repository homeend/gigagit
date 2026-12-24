package domain

import (
	"fmt"
	"slices"
	"time"

	"github.com/homeend/gigagit/internal/agentsession"
	"github.com/homeend/gigagit/internal/agentstate"
)

// stateTiming is one snapshot of the timing rules (session_states.go).
type stateTiming struct{ grace, stall, spinStall, idleSettle, titleSettle time.Duration }

func currentTiming() stateTiming {
	statesMu.Lock()
	defer statesMu.Unlock()
	return stateTiming{grace: stateGrace, stall: stallAfter, spinStall: spinStallAfter, idleSettle: idleSettle, titleSettle: titleSettle}
}

// stallMark: the session's tail without its spinner (agentstate.StallKey)
// and since when it has read so.
type stallMark struct {
	key   string
	since time.Time
}

// sessionTracker folds one session's readings into its activity over time:
// the trust its idle hint needs, the idle hold, the grace after a start, the
// question that opened inside it, both stall rules. One per running session,
// owned by the watcher (under its mu).
type sessionTracker struct {
	act         SessionActivity // the last published activity
	pendingIdle time.Time       // the first idle read while working (zero: none)
	pendingQ    bool            // a question seen inside the grace, not yet announced
	stall       stallMark       // the spinner-only stall clock
	animated    bool            // a non-screen source has said working: its idle hint is trusted
	arbiter     reportArbiter   // the agent's own report against its screen
	ask         string          // the reported dialog the question state stands for ("": read off the screen)
}

// Step folds one reading in. It returns the new activity, the notices to
// post (unnumbered), whether anything a subscriber shows changed, and how
// soon a pending idle wants another look (0: none). An Unknown reading
// changes nothing (output lands mid-redraw often enough that acting on it
// would flap) and keeps a pending idle: every screen change wakes the
// watcher, so the redraw's end is read and a Waiting read re-arms the
// re-check (an Unknown one needs none). A working session that reads idle
// shows idle only once that has held — titleSettle when a trusted idle hint
// agrees or the agent said so itself, else idleSettle — and then from when it
// began. A dialog the agent reports needs no grace: that exists because
// start-up screens mislead.
func (t *sessionTracker) Step(rd agentstate.Reading, info agentsession.Info, lastOut, now time.Time, tm stateTiming) (SessionActivity, []ActivityNotice, bool, time.Duration) {
	var notes []ActivityNotice
	changed := false
	var recheck time.Duration
	if rd.Spinning {
		t.animated = true
	}
	d := t.arbiter.decide(rd, now)
	prev := t.act
	next := prev
	st := d.State
	switch st {
	case agentstate.Question:
		next.Options = d.Options
	case agentstate.Unknown:
	default:
		next.Options = nil
	}
	note := func(kind string, quiet time.Duration, spinning bool) {
		notes = append(notes, ActivityNotice{ID: info.ID, Kind: kind, Label: info.Title(), Dir: info.Dir, Quiet: quiet, Spinning: spinning,
			AgentSaid: d.AgentSaid})
		changed = true
	}
	trusted := now.Sub(info.Started) >= tm.grace || (st == agentstate.Question && d.sure)
	since := now
	hold := tm.idleSettle
	if d.sure || (rd.IdleHint && t.animated) {
		hold = tm.titleSettle
	}
	switch {
	case st == agentstate.Waiting && prev.State == agentstate.Working:
		if t.pendingIdle.IsZero() {
			t.pendingIdle = now
		}
		if held := now.Sub(t.pendingIdle); held < hold {
			st = agentstate.Unknown // not yet: the session stays working
			recheck = hold - held
		} else {
			since, t.pendingIdle = t.pendingIdle, time.Time{}
		}
	case st != agentstate.Unknown:
		t.pendingIdle = time.Time{} // working again, or a question
	}
	if st != agentstate.Unknown {
		next.AgentSaid = d.AgentSaid
	}
	ask := ""
	if st == agentstate.Question && d.sure {
		ask = fmt.Sprint(rd.Program.AskSeq, d.Asks, " ", d.Message)
	}
	// One dialog answered and the next one up, with nothing seen in between.
	another := st == agentstate.Question && prev.State == st && t.ask != "" && ask != "" && ask != t.ask
	if st != agentstate.Unknown && (ask != "" || st != agentstate.Question) {
		t.ask = ask
	}
	if st != agentstate.Unknown && (st != prev.State || another) {
		next.State, next.Since, next.ReadyAt = st, since, since
		switch {
		case st == agentstate.Waiting && d.sure && prev.State != agentstate.Working:
			// Not after work: an agent that starts up says idle before it
			// takes the prompt it was started with.
			next.ReadyAt = since.Add(tm.idleSettle)
		case st == agentstate.Waiting:
			next.ReadyAt = since.Add(hold)
		case st == agentstate.Question && d.sure:
			next.ReadyAt = since.Add(tm.titleSettle) // the dialog may not be drawn yet
		}
		changed = true
		switch {
		case st == agentstate.Question && trusted:
			note("question", 0, false)
		case st == agentstate.Question:
			t.pendingQ = true
		case st == agentstate.Waiting && prev.State == agentstate.Working && since.Sub(info.Started) >= tm.grace:
			note("idle", 0, false)
		}
	} else if st == agentstate.Waiting && prev.Background > 0 && next.Background == 0 {
		// Its last background task ended and it did not go on: only now is
		// there nothing left to wait for.
		next.ReadyAt = now.Add(tm.idleSettle)
	} else if t.pendingQ && trusted {
		// The question that opened inside the grace is still up: the user
		// must hear about it (a trust dialog at start).
		t.pendingQ = false
		if next.State == agentstate.Question {
			note("question", 0, false)
		}
	}
	if next.State != agentstate.Question {
		t.pendingQ = false
	}
	next.StepFor = rd.StepFor
	stalled := !lastOut.IsZero() && now.Sub(lastOut) > tm.stall &&
		(next.State == agentstate.Working || (next.State == agentstate.Unknown && rd.Dedicated))
	quiet, spinning := now.Sub(lastOut), false
	if rd.StallKey != t.stall.key || t.stall.since.IsZero() {
		t.stall = stallMark{key: rd.StallKey, since: now}
	}
	if !stalled && next.State == agentstate.Working && now.Sub(t.stall.since) >= tm.spinStall {
		stalled, quiet, spinning = true, now.Sub(t.stall.since), true
	}
	if stalled != prev.Stalled {
		changed = true
		if stalled {
			note("stalled", quiet, spinning)
		}
	}
	next.Stalled = stalled
	if !slices.Equal(prev.Options, next.Options) || prev.AgentSaid != next.AgentSaid {
		changed = true
	}
	t.act = next
	return next, notes, changed, recheck
}
